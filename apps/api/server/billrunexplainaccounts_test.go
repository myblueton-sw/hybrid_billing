package server

import (
	"fmt"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
)

func explainAccounts(t *testing.T, body map[string]any) map[string]map[string]any {
	t.Helper()
	out := map[string]map[string]any{}
	for _, entry := range explainList(t, body["accounts_not_charged"]) {
		out[entry["account"].(string)] = entry
	}
	return out
}

func explainWantAccount(t *testing.T, accounts map[string]map[string]any, account, source, reason, data, command string) {
	t.Helper()
	entry := accounts[account]
	if entry == nil || entry["source"] != source || entry["reason"] != reason || entry["data"] != data {
		t.Fatalf("%s: %v, want %s %s %s", account, entry, source, reason, data)
	}
	action, _ := entry["action"].(map[string]any)
	if command == "" && entry["action"] != nil || command != "" && (action == nil || action["command"] != command) {
		t.Fatalf("%s action %v, want %q", account, entry["action"], command)
	}
}

func TestBillRunExplainListsAccountsNotChargedWithReasonsAndRights(t *testing.T) {
	f, maker, checker := bindingWorld(t)
	approvedBinding(t, f, maker, checker, "m1", bindingRequest(t, f, "sample-contract-01", "2026-12-01", "2027-01-01", "acct-a", "acct-b", "acct-c"), nil)
	f.ok(t, "m2 pending", proposeBinding(f, maker, "m2", bindingText(t, bindingRequest(t, f, "sample-contract-01", "2026-12-01", "2027-01-01", "acct-e")), nil), pricingpolicy.Pending, "")
	bindingRun(t, f, "run-dec-a", "acct-a", "2026-12", "2026-12-01", "2027-01-01")
	bindingRun(t, f, "run-dec-b", "acct-b", "2026-12", "2026-12-01", "2027-01-01")
	f.ok(t, "linked", linkRecord(f, maker, "m1", "run-dec-a", "2026-12-01"), "linked", "")
	f.s.plans.impact = computedImpact
	plan := planID(t, f.run(f.as(AdminLogin), "relationship.attribute_account", relationshipsTarget, attributeFields("acct-x", "sample-le-north", "2026-12-01")))
	f.mustOK(t, "activate", f.run(f.as(Admin2Login), "relationship.activate", plan, nil))
	closingCalendar(t, f)
	closingCycle(t, f, "2026-12", "sample-contract-01")

	admin := f.as(AdminLogin)
	body := explainOK(t, explainGet(f, admin, "2026-12", "sample-contract-01", ""))
	accounts := explainAccounts(t, body)
	explainWantAccount(t, accounts, "acct-a", explainFromBinding, explainNoPricing, explainDataReceived, "")
	explainWantAccount(t, accounts, "acct-b", explainFromBinding, explainNotLinked, explainDataReceived, "")
	explainWantAccount(t, accounts, "acct-c", explainFromBinding, explainNoData, explainDataNone, normalizeCommand+normalizationRunKind)
	explainWantAccount(t, accounts, "acct-e", explainFromPending, explainLinkPending, explainDataUnknown, "")
	explainWantAccount(t, accounts, "acct-x", explainFromAttribution, explainNoLink, explainDataUnknown, "")
	if accounts["acct-a"]["binding"] != "m1" || accounts["acct-e"]["binding"] != "m2" || accounts["acct-x"]["provider"] != "" {
		t.Fatalf("binding and provider %v", accounts)
	}
	top := readObject(t, body["top"])
	if top["status"] != billRunNotCalculated || len(explainList(t, body["layers"])) != 0 || whole(readObject(t, readObject(t, body["lines"])["totals"])["count"]) != 0 {
		t.Fatalf("no candidate yet %v", top)
	}

	member := f.as(MemberLogin)
	f.code(t, "the pricing maker has no bill-run read", explainGet(f, member, "2026-12", "sample-contract-01", ""), 403, "permission_denied")
	approver := f.as(Admin3Login)
	accounts = explainAccounts(t, explainOK(t, explainGet(f, approver, "2026-12", "sample-contract-01", "")))
	explainWantAccount(t, accounts, "acct-e", explainFromPending, explainLinkPending, explainDataUnknown, "charge_binding.approve")
	if action := readObject(t, accounts["acct-e"]["action"]); action["target"] != "m2" {
		t.Fatalf("approve target %v", action)
	}
	explainWantAccount(t, accounts, "acct-b", explainFromBinding, explainNotLinked, explainDataReceived, "")

	spec := policyHTTPSpec()
	spec.From, spec.To = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	maker = f.as(MemberLogin)
	proposed := proposeVersion(f, maker, "dec-policy", policySpecText(t, spec), nil)
	f.ok(t, "policy proposed", proposed, pricingpolicy.Pending, "")
	checker = f.as(Admin3Login)
	f.ok(t, "policy approved", policyMutate(f, checker, "approve", "dec-policy", map[string]string{"digest": field(proposed, "digest")}), pricingpolicy.Approved, "")
	accounts = explainAccounts(t, explainOK(t, explainGet(f, f.as(AdminLogin), "2026-12", "sample-contract-01", "")))
	explainWantAccount(t, accounts, "acct-a", explainFromBinding, explainNotCalculated, explainDataReceived, "")
	for _, seeded := range []string{"sample-acct-01", "sample-acct-02", "sample-acct-03"} {
		explainWantAccount(t, accounts, seeded, explainFromAttribution, explainNoLink, explainDataUnknown, "")
	}
	if len(accounts) != 8 {
		t.Fatalf("accounts %v", fmt.Sprint(accounts))
	}
}

func TestBillRunExplainBoundsCandidatesAndNamesStaleAccounts(t *testing.T) {
	f, contract, period := approvedChargeWorld(t)
	closingCalendar(t, f)
	closingCycle(t, f, period, contract)
	base, v := explainCandidate(t, f, "subject-candidate")
	for index := range explainCandidateMax {
		explainPut(t, f, fmt.Sprintf("c%02d-candidate", index), fmt.Sprintf("acct-%02d", index), base, 1)
	}
	a := f.as(AdminLogin)
	body := explainOK(t, explainGet(f, a, period, contract, ""))
	explainTopMatchesRow(t, f, a, period, contract, body)
	bounds := readObject(t, body["bounds"])
	if bounds["truncated"] != true || whole(bounds["candidates"]) != explainCandidateMax+1 || whole(bounds["candidates_listed"]) != explainCandidateMax ||
		len(explainList(t, body["layers"])) != explainCandidateMax || readObject(t, readObject(t, body["lines"])["totals"])["complete"] != false {
		t.Fatalf("bounds %v", bounds)
	}
	if got := len(readObject(t, body["top"])["candidates"].([]any)); got != explainCandidateMax+1 {
		t.Fatalf("top covers %d candidates", got)
	}
	store := &f.s.chargeProducer.candidates
	store.mu.Lock()
	for index := range explainCandidateMax {
		delete(store.records, [2]string{SampleWorkspace, fmt.Sprintf("c%02d-candidate", index)})
	}
	store.mu.Unlock()
	f.ok(t, "policy revoked", policyMutate(f, f.as(Admin3Login), "revoke", base.use.policy, map[string]string{"digest": v.Envelope.Input.Normalized.Pricing.Digest}), pricingpolicy.Revoked, "")
	a = f.as(AdminLogin)
	body = explainOK(t, explainGet(f, a, period, contract, ""))
	explainTopMatchesRow(t, f, a, period, contract, body)
	accounts := explainAccounts(t, body)
	explainWantAccount(t, accounts, v.Envelope.Input.Normalized.Binding.Scope, explainFromStale, explainChangedCalc, explainDataReceived, "")
	if readObject(t, body["top"])["status"] != billRunNotCalculated || len(explainList(t, body["layers"])) != 0 {
		t.Fatalf("stale %v", body["top"])
	}
}
