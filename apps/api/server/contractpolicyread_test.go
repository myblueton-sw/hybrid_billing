package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
)

func versionsOf(page reply) []map[string]any {
	out := []map[string]any{}
	for _, row := range page.body["versions"].([]any) {
		out = append(out, row.(map[string]any))
	}
	return out
}

func refusedRead(t *testing.T, name string, got reply, status int, code string, field string) {
	t.Helper()
	if got.status != status || got.body["code"] != code || fmt.Sprint(got.body["fields"]) != "["+field+"]" {
		t.Errorf("%s: %d %s", name, got.status, got.raw)
	}
}

func TestTheContractPolicyReadPagesItsVersions(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second, reader := f.as(AdminLogin), f.as(Admin2Login), f.as(Admin3Login)
	digest := ok(t, "propose", f.proposeContractPolicy(root, "sample-contract-01", nil))["digest"].(string)
	ok(t, "approve", f.decideAmend(second, policyApprove, "sample-contract-01", digest))
	whole := f.contractsRead(reader, "/sample-contract-01/policy?limit=100")
	rows := versionsOf(whole)
	if whole.status != http.StatusOK || whole.body["next"] != "" || fmt.Sprint(whole.body["count"]) != "2" || len(rows) != 2 || whole.body["voided"] != false ||
		fmt.Sprint(whole.body["contract_sequence"]) != "2" || whole.body["at"] != whole.body["today"] {
		t.Fatalf("whole %s", whole.raw)
	}
	if rows[0]["from"] != "" || rows[0]["until"] != "2027-01-01" || rows[0]["in_force"] != true || rows[0]["billing_cycle"] != "monthly" ||
		rows[1]["from"] != "2027-01-01" || rows[1]["until"] != "" || rows[1]["in_force"] != false || rows[1]["billing_cycle"] != "quarterly" ||
		whole.body["in_force"].(map[string]any)["billing_cycle"] != "monthly" {
		t.Fatalf("versions %s", whole.raw)
	}
	later := f.contractsRead(reader, "/sample-contract-01/policy?at=2027-01-01")
	if r := versionsOf(later); later.status != http.StatusOK || r[0]["in_force"] != false || r[1]["in_force"] != true || later.body["in_force"].(map[string]any)["from"] != "2027-01-01" {
		t.Fatalf("at the second version %s", later.raw)
	}
	if day := f.contractsRead(reader, "/sample-contract-01/policy?at=2026-12-31"); day.body["in_force"].(map[string]any)["billing_cycle"] != "monthly" {
		t.Fatalf("the day before %s", day.raw)
	}
	first := f.contractsRead(reader, "/sample-contract-01/policy?limit=1")
	next, _ := first.body["next"].(string)
	if first.status != http.StatusOK || len(versionsOf(first)) != 1 || !strings.HasSuffix(next, ".1") || versionsOf(first)[0]["from"] != "" {
		t.Fatalf("first page %s", first.raw)
	}
	rest := f.contractsRead(reader, "/sample-contract-01/policy?limit=1&after="+next)
	if rest.status != http.StatusOK || len(versionsOf(rest)) != 1 || rest.body["next"] != "" || versionsOf(rest)[0]["from"] != "2027-01-01" {
		t.Fatalf("second page %s", rest.raw)
	}
	refusedRead(t, "another at", f.contractsRead(reader, "/sample-contract-01/policy?limit=1&at=2027-01-01&after="+next), http.StatusConflict, string(commands.RevisionConflict), "after")
	refusedRead(t, "past the rows", f.contractsRead(reader, "/sample-contract-01/policy?after="+strings.TrimSuffix(next, "1")+"3"), http.StatusConflict, string(commands.RevisionConflict), "after")
	for query, field := range map[string]string{"limit=0": "limit", "limit=101": "limit", "limit=01": "limit", "after=x": "after", "after=" + strings.TrimSuffix(next, "1") + "0": "after",
		"at=2027-02-30": "at", "on=2026-11-16": "on", "limit=1&limit=2": "limit", "zeta=1&limit=0&beta=2": "beta", "until=1&at=x": "until", "limit=0&after=x": "limit", "limit=": "limit"} {
		refusedRead(t, query, f.contractsRead(reader, "/sample-contract-01/policy?"+query), http.StatusUnprocessableEntity, string(commands.InvalidRequest), field)
	}
	ok(t, "a later write", f.run(root, "contract.suspend", "sample-contract-01", map[string]string{"from": "2026-12-01"}))
	refusedRead(t, "after a write", f.contractsRead(reader, "/sample-contract-01/policy?limit=1&after="+next), http.StatusConflict, string(commands.RevisionConflict), "after")
	other := f.contractsRead(reader, "/sample-contract-02/policy?limit=1")
	if other.status != http.StatusOK || fmt.Sprint(other.body["count"]) == "0" {
		t.Fatalf("another contract %s", other.raw)
	}
	fresh := f.contractsRead(reader, "/sample-contract-01/policy?limit=1")
	refusedRead(t, "a cursor of another contract", f.contractsRead(reader, "/sample-contract-02/policy?after="+fresh.body["next"].(string)), http.StatusConflict, string(commands.RevisionConflict), "after")
	missing, theirs := f.contractsRead(reader, "/never-contract/policy"), f.contractsRead(reader, "/sample-contract-01/policy")
	if missing.status != http.StatusNotFound || theirs.status != http.StatusOK {
		t.Fatalf("missing %s", missing.raw)
	}
	if anonymous := f.contractsRead(actor{}, "/sample-contract-01/policy"); anonymous.status != http.StatusUnauthorized {
		t.Fatalf("anonymous %s", anonymous.raw)
	}
}

func TestTheContractProposalsReadPagesThePendingProposals(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, reader := f.as(AdminLogin), f.as(Admin3Login)
	ok(t, "terms", f.proposeTerms(root, "sample-contract-01", "sample-contract-01", nil))
	ok(t, "a policy", f.proposeContractPolicy(root, "sample-contract-01", nil))
	whole := f.contractsRead(reader, "/sample-contract-01/proposals?limit=100")
	if whole.status != http.StatusOK || len(proposalsOf(whole)) != 2 || fmt.Sprint(whole.body["count"]) != "2" || whole.body["next"] != "" {
		t.Fatalf("whole %s", whole.raw)
	}
	first := f.contractsRead(reader, "/sample-contract-01/proposals?limit=1")
	next, _ := first.body["next"].(string)
	if first.status != http.StatusOK || len(proposalsOf(first)) != 1 || next == "" || fmt.Sprint(first.body["count"]) != "2" {
		t.Fatalf("first page %s", first.raw)
	}
	rest := f.contractsRead(reader, "/sample-contract-01/proposals?after="+next)
	if rest.status != http.StatusOK || len(proposalsOf(rest)) != 1 || rest.body["next"] != "" || proposalsOf(rest)[0]["kind"] == proposalsOf(first)[0]["kind"] {
		t.Fatalf("second page %s", rest.raw)
	}
	for query, field := range map[string]string{"limit=0": "limit", "limit=101": "limit", "after=abc.1": "after", "at=2026-11-16": "at"} {
		refusedRead(t, query, f.contractsRead(reader, "/sample-contract-01/proposals?"+query), http.StatusUnprocessableEntity, string(commands.InvalidRequest), field)
	}
	ok(t, "a later write", f.run(root, "contract.suspend", "sample-contract-01", map[string]string{"from": "2026-12-01"}))
	refusedRead(t, "after a write", f.contractsRead(reader, "/sample-contract-01/proposals?after="+next), http.StatusConflict, string(commands.RevisionConflict), "after")
}
