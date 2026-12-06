package server

import (
	"encoding/json"
	"net/http"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
)

func bindingRequest(t *testing.T, f world, contract, from, to string, accounts ...string) chargeBindingRequest {
	t.Helper()
	revision, err := f.s.orgs.ContractRevision(SampleWorkspace, "sample-contract-01", 2)
	f.must(err)
	return chargeBindingRequest{Customer: "sample-le-north", Entity: "sample-le-seller", Contract: contract, BillingProfile: "sample-profile-north", From: from, To: to,
		Provider: revision.ProviderRef, SourceVersion: syntheticSources, MappingRevision: "1", Accounts: accounts, Fields: map[string]string{"class": "class"},
		Classes: map[string]string{"compute": "csp_usage"}}
}

func bindingText(t *testing.T, in chargeBindingRequest) string {
	t.Helper()
	body, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func bindingRead(f world, a actor, kind, id string, fields map[string]string) reply {
	if fields == nil {
		fields = map[string]string{}
	}
	body, _ := json.Marshal(map[string]any{"request_id": "binding-read", "target_id": id, "body": fields})
	return f.call("charge_binding."+kind, string(body), a.cookie, a.csrf)
}

func bindingMutate(f world, a actor, kind, id string, fields map[string]string) reply {
	return f.runWith(a, f.s.Revision(), "charge_binding."+kind, id, fields)
}

func proposeBinding(f world, maker actor, id, text string, extra map[string]string) reply {
	prepared := bindingRead(f, maker, "prepare", id, map[string]string{"binding": text})
	if prepared.status != 200 {
		return prepared
	}
	fields := map[string]string{"binding": text, "preparation_digest": field(prepared, "preparation_digest")}
	for name, value := range extra {
		fields[name] = value
	}
	return bindingMutate(f, maker, "propose", id, fields)
}

func approvedBinding(t *testing.T, f world, maker, checker actor, id string, in chargeBindingRequest, extra map[string]string) string {
	t.Helper()
	proposed := proposeBinding(f, maker, id, bindingText(t, in), extra)
	f.ok(t, id+" proposed", proposed, pricingpolicy.Pending, "")
	f.ok(t, id+" approved", bindingMutate(f, checker, "approve", id, map[string]string{"digest": field(proposed, "digest")}), pricingpolicy.Approved, "")
	return field(proposed, "digest")
}

func linkRecord(f world, a actor, mapping, run, period string) reply {
	return f.runWith(a, f.s.Revision(), "charge_link.record", mapping, map[string]string{"run": run, "period": period})
}

func bindingRun(t *testing.T, f world, id, account, period, from, to string) {
	t.Helper()
	bindingRunWith(t, f, id, account, period, from, to, "15")
}

func bindingRunWith(t *testing.T, f world, id, account, period, from, to, expected string) {
	t.Helper()
	p := f.s.chargeProducer
	revision, err := f.s.orgs.ContractRevision(SampleWorkspace, "sample-contract-01", 2)
	f.must(err)
	start, end := pricingDay(from), pricingDay(to)
	key := normalize.MappingKey{Provider: revision.ProviderRef, SourceVersion: syntheticSources, Target: p.target.ID}
	var rows []normalize.Row
	for i, amount := range []string{"10.25", "4.75"} {
		rows = append(rows, normalize.Row{Key: normalize.RowKey{Kind: normalize.EventKeys, Key: id + []string{"-a", "-b"}[i]}, Cells: map[string]normalize.Cell{
			"billed": {Text: amount}, "currency": {Text: "USD"}, "start": {Text: start.Format(time.RFC3339)}, "end": {Text: end.Format(time.RFC3339)}, "class": {Text: "compute"}, "service": {Text: "virtual-machine"},
		}})
	}
	f.s.domain.Lock()
	defer f.s.domain.Unlock()
	_, err = p.assembleSourceLocked(sourcePacket{Mode: "synthetic", CostField: "billed", CurrencyField: "currency", Run: normalize.RunSpec{WorkspaceID: SampleWorkspace, ID: id, Mapping: key, Revision: 1,
		Input: normalize.Input{Scope: account, Period: period}, Window: &normalize.Window{From: start, To: end}, Expected: map[string]map[string]string{"billed": {"USD": expected}}},
		Artifacts: []sourceArtifact{{ID: id + "-source", Document: id + "-document", Revision: 1, Kind: intake.EventKeys, Sums: map[string]string{"USD": "15"}, Rows: rows}}})
	if err != nil {
		t.Fatalf("run %s: %v", id, err)
	}
}

func openBindingRun(t *testing.T, f world, like, id string) {
	t.Helper()
	p := f.s.chargeProducer
	f.s.domain.Lock()
	defer f.s.domain.Unlock()
	view, err := p.normal.Run(SampleWorkspace, like)
	f.must(err)
	spec := view.Spec
	spec.ID = id
	state, err := p.normal.Open(spec)
	if err != nil || state != normalize.Open {
		t.Fatalf("open run %s: %v %v", id, state, err)
	}
}

func bindingWorld(t *testing.T) (world, actor, actor) {
	t.Helper()
	f, maker, checker, _, _ := policyHTTPWorld(t)
	provisionPricingCapability(t, f, "use", SampleMember)
	return f, maker, checker
}

func TestChargeBindingCommandsLinksAndRestart(t *testing.T) {
	f, maker, checker := bindingWorld(t)
	base := bindingRequest(t, f, "sample-contract-01", "2026-12-01", "2027-03-01", "acct-b", "acct-a")
	text := bindingText(t, base)
	for name, raw := range map[string]string{
		"a duplicate key":             strings.Replace(text, `{"customer":"sample-le-north",`, `{"customer":"sample-le-north","customer":"sample-le-north",`, 1),
		"a case-folded duplicate key": strings.Replace(text, `{"customer":"sample-le-north",`, `{"customer":"sample-le-north","CUSTOMER":"sample-le-north",`, 1),
		"an unknown field":            strings.Replace(text, `{"customer"`, `{"extra":"x","customer"`, 1),
		"an unknown class":            strings.Replace(text, `"csp_usage"`, `"pool_share"`, 1),
		"no account":                  strings.Replace(text, `["acct-b","acct-a"]`, `[]`, 1),
		"a repeated account":          strings.Replace(text, `["acct-b","acct-a"]`, `["acct-a","acct-a"]`, 1),
		"a trailing value":            text + "{}",
		"an empty window":             strings.Replace(text, `"to":"2027-03-01"`, `"to":"2026-12-01"`, 1),
		"another customer":            strings.Replace(text, `"customer":"sample-le-north"`, `"customer":"sample-le-south"`, 1),
	} {
		f.code(t, name, bindingRead(f, maker, "prepare", "refused-binding", map[string]string{"binding": raw}), 422, string(commands.InvalidRequest))
	}
	f.code(t, "another billing profile", bindingRead(f, maker, "prepare", "refused-binding", map[string]string{"binding": strings.Replace(text, "sample-profile-north", "sample-profile-south", 1)}), 403, string(commands.PermissionDenied))
	f.code(t, "a stale preparation", bindingMutate(f, maker, "propose", "m1", map[string]string{"binding": text, "preparation_digest": strings.Repeat("0", 64)}), 409, string(commands.EvidenceStale))
	proposed := proposeBinding(f, maker, "m1", text, nil)
	f.ok(t, "m1 proposed", proposed, pricingpolicy.Pending, "")
	m1 := field(proposed, "digest")
	self := pricingPolicyCommand{s: f.s, kind: "approve", binding: true}
	err := inputAuthorityAs(f, maker, func() error {
		_, err := self.decide(commands.Context{Workspace: SampleWorkspace, User: SampleMember, Client: ConsoleClient, Target: "m1", Rationale: "r", Fields: map[string]string{"digest": m1}},
			f.s.chargeProducer.pricingPolicies, chargeBindingRecord)
		return err
	})
	if failure, ok := err.(*commands.Failure); !ok || failure.Code != commands.SelfApprovalDenied {
		t.Fatalf("a binding approved by its proposer: %v", err)
	}
	f.code(t, "the proposer has no approval right", bindingMutate(f, maker, "approve", "m1", map[string]string{"digest": m1}), 403, string(commands.PermissionDenied))
	f.ok(t, "m1 approved", bindingMutate(f, checker, "approve", "m1", map[string]string{"digest": m1}), pricingpolicy.Approved, "")
	inspected := bindingRead(f, maker, "inspect", "m1", nil)
	if field(inspected, "binding") != "m1" || field(inspected, "kind") != pricingpolicy.KindBinding || field(inspected, "approval_by") != SampleAdmin3 ||
		!strings.Contains(field(inspected, "mapping"), `"accounts":["acct-a","acct-b"]`) {
		t.Fatalf("inspect %s", inspected.raw)
	}
	second := proposeBinding(f, maker, "m2", bindingText(t, bindingRequest(t, f, "sample-contract-01", "2027-01-01", "2027-02-01", "acct-c")), nil)
	f.code(t, "a second mapping of the contract", bindingMutate(f, checker, "approve", "m2", map[string]string{"digest": field(second, "digest")}), 409, string(commands.EvidenceStale))
	claim := proposeBinding(f, maker, "m3", bindingText(t, bindingRequest(t, f, "sample-contract-02", "2027-01-01", "2027-02-01", "acct-a")), nil)
	f.code(t, "another contract claiming the account", bindingMutate(f, checker, "approve", "m3", map[string]string{"digest": field(claim, "digest")}), 409, string(commands.EvidenceStale))
	successor := base
	successor.MappingRevision, successor.From = "2", "2027-02-01"
	approvedBinding(t, f, maker, checker, "m1-v2", successor, map[string]string{"supersedes": "m1", "supersedes_digest": m1})

	bindingRun(t, f, "run-dec-a", "acct-a", "2026-12", "2026-12-01", "2027-01-01")
	bindingRun(t, f, "run-dec-b", "acct-b", "2026-12", "2026-12-01", "2027-01-01")
	bindingRun(t, f, "run-dec-z", "acct-z", "2026-12", "2026-12-01", "2027-01-01")
	bindingRun(t, f, "run-half", "acct-a", "2026-12-h", "2026-12-01", "2026-12-15")
	bindingRun(t, f, "run-jan-a", "acct-a", "2027-01", "2027-01-01", "2027-02-01")
	bindingRun(t, f, "run-feb-a", "acct-a", "2027-02", "2027-02-01", "2027-03-01")
	bindingRunWith(t, f, "run-old", "acct-b", "2027-01", "2027-01-01", "2027-02-01", "16")
	openBindingRun(t, f, "run-dec-z", "run-open")
	f.code(t, "an account the mapping does not hold", linkRecord(f, maker, "m1", "run-dec-z", "2026-12-01"), 409, string(commands.RevisionConflict))
	f.code(t, "a window that is not one period", linkRecord(f, maker, "m1", "run-half", "2026-12-01"), 422, string(commands.PrerequisiteFailed))
	f.code(t, "a run that is not closed", linkRecord(f, maker, "m1", "run-open", "2026-12-01"), 422, string(commands.PrerequisiteFailed))
	f.code(t, "a run that is not counted", linkRecord(f, maker, "m1", "run-old", "2027-01-01"), 422, string(commands.PrerequisiteFailed))
	f.code(t, "another period", linkRecord(f, maker, "m1", "run-dec-a", "2027-01-01"), 409, string(commands.EvidenceStale))
	f.code(t, "the approver has no use right", linkRecord(f, checker, "m1", "run-dec-a", "2026-12-01"), 403, string(commands.PermissionDenied))
	linked := linkRecord(f, maker, "m1", "run-dec-a", "2026-12-01")
	f.ok(t, "linked", linked, "linked", "")
	if field(linked, "binding") != "m1" || field(linked, "binding_version") != "1" || field(linked, "to") != "2027-01-01" || field(linked, "account") != "acct-a" {
		t.Fatalf("link %s", linked.raw)
	}
	f.ok(t, "the same link again", linkRecord(f, maker, "m1", "run-dec-a", "2026-12-01"), "linked", "")
	f.ok(t, "a second run without a live candidate", linkRecord(f, maker, "m1-v2", "run-dec-b", "2026-12-01"), "linked", "")
	if got := linkRecord(f, maker, "m1-v2", "run-jan-a", "2027-01-01"); field(got, "binding") != "m1" || field(got, "binding_version") != "1" {
		t.Fatalf("January resolves the first version %s", got.raw)
	}
	f.code(t, "February resolves the successor's mapping revision", linkRecord(f, maker, "m1", "run-feb-a", "2027-02-01"), 409, string(commands.RevisionConflict))

	plain := proposeVersion(f, maker, "live-policy", policySpecText(t, policyHTTPSpec()), nil)
	f.ok(t, "policy approved", policyMutate(f, checker, "approve", "live-policy", map[string]string{"digest": field(plain, "digest")}), pricingpolicy.Approved, "")
	f.s.domain.Lock()
	f.s.chargeProducer.candidates.mu.Lock()
	f.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "other-run-candidate"}] = chargeRecord{use: candidateUse{contract: "sample-contract-01", profile: "sample-profile-north", from: "2026-12-01", to: "2026-12-31", run: "run-dec-z"}}
	f.s.chargeProducer.candidates.mu.Unlock()
	f.s.domain.Unlock()
	if live, err := f.s.chargeProducer.candidates.live(SampleWorkspace, "sample-contract-01", "sample-profile-north", "2026-12-01", "2026-12-31", nil, map[string]bool{"run-dec-a": true}, f.s.chargeProducer.pricingPolicies); live || err != nil {
		t.Fatalf("a candidate of a run that is not linked is live: %v", err)
	}
	f.s.domain.Lock()
	f.s.chargeProducer.candidates.mu.Lock()
	f.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "live-candidate"}] = chargeRecord{use: candidateUse{contract: "sample-contract-01", profile: "sample-profile-north", from: "2026-12-01", to: "2026-12-31", run: "run-dec-a", policy: "live-policy", priced: true}}
	f.s.chargeProducer.candidates.mu.Unlock()
	f.s.domain.Unlock()
	bindingRun(t, f, "run-relink", "acct-a", "2026-12-r", "2026-12-01", "2027-01-01")
	f.code(t, "a relink while a candidate is live", linkRecord(f, maker, "m1", "run-relink", "2026-12-01"), 409, string(commands.RevisionConflict))
	f.ok(t, "policy revoked", policyMutate(f, checker, "revoke", "live-policy", map[string]string{"digest": field(plain, "digest")}), pricingpolicy.Revoked, "")
	f.ok(t, "a relink after the revocation", linkRecord(f, maker, "m1", "run-relink", "2026-12-01"), "linked", "")

	f.ok(t, "m1 revoked", bindingMutate(f, checker, "revoke", "m1", map[string]string{"digest": m1}), pricingpolicy.Revoked, "")
	other := bindingRequest(t, f, "sample-contract-02", "2026-12-01", "2027-02-01", "acct-a")
	other.SourceVersion = "other-source"
	approvedBinding(t, f, maker, checker, "m4", other, nil)
	f.code(t, "one run for two contracts", linkRecord(f, maker, "m4", "run-dec-a", "2026-12-01"), 409, string(commands.RevisionConflict))
	bindingRun(t, f, "run-source", "acct-a", "2026-12-s", "2026-12-01", "2027-01-01")
	f.code(t, "another source version", linkRecord(f, maker, "m4", "run-source", "2026-12-01"), 409, string(commands.RevisionConflict))

	missing := linkRecord(f, maker, "ghost-binding", "run-dec-a", "2026-12-01")
	asPolicy := linkRecord(f, maker, "live-policy", "run-dec-a", "2026-12-01")
	ghostRun := linkRecord(f, maker, "m4", "ghost-run", "2026-12-01")
	if missing.status != 403 || refusalBody(missing) != refusalBody(asPolicy) || refusalBody(missing) != refusalBody(ghostRun) || bindingRead(f, maker, "inspect", "live-policy", nil).raw != bindingRead(f, maker, "inspect", "ghost-binding", nil).raw {
		t.Fatalf("not found bodies differ\n%s\n%s\n%s", missing.raw, asPolicy.raw, ghostRun.raw)
	}
	if _, found := (pricingPolicyCommand{s: f.s, kind: "link", binding: true}).Resolve("elsewhere-ws", "m4"); found != commands.NotFound {
		t.Fatal("another workspace resolved")
	}

	chargeBindingReads(t, f, maker)
	registry := f.s.chargeProducer.pricingPolicies
	links, err := registry.Links(SampleWorkspace)
	f.must(err)
	records, err := registry.Records(SampleWorkspace)
	f.must(err)
	if len(links) != 4 {
		t.Fatalf("links %+v", links)
	}
	dir := f.s.cfg.Data
	f.s.Close()
	before := pricingEntries(t, dir)
	for boot := 1; boot <= 2; boot++ {
		f = f.restart(nil)
		registry = f.s.chargeProducer.pricingPolicies
		again, err := registry.Links(SampleWorkspace)
		f.must(err)
		restored, err := registry.Records(SampleWorkspace)
		f.must(err)
		if !reflect.DeepEqual(again, links) || !reflect.DeepEqual(restored, records) {
			t.Fatalf("boot %d changed the links or records", boot)
		}
		f.s.Close()
		if after := pricingEntries(t, dir); !reflect.DeepEqual(after, before) {
			t.Fatalf("boot %d wrote the pricing journal", boot)
		}
	}
}

func refusalBody(got reply) string {
	return regexp.MustCompile(`"request_id":"[^"]*"`).ReplaceAllString(got.raw, "")
}

func pricingGet(f world, a actor, path string) reply {
	return f.do("GET", "/api/v1"+path, "", func(r *http.Request) {
		r.AddCookie(a.cookie)
		r.Header.Set(csrfHeader, a.csrf)
	})
}

func chargeBindingReads(t *testing.T, f world, reader actor) {
	t.Helper()
	list := pricingGet(f, reader, "/charge-bindings")
	rows, _ := list.body["records"].([]any)
	if list.status != 200 || len(rows) != 5 || rows[0].(map[string]any)["id"] != "m1" || list.body["read_only"] != true {
		t.Fatalf("bindings %s", list.raw)
	}
	page := pricingGet(f, reader, "/charge-bindings?limit=2")
	if len(page.body["records"].([]any)) != 2 || page.body["next"] != "m1-v2" {
		t.Fatalf("a page %s", page.raw)
	}
	if after := pricingGet(f, reader, "/charge-bindings?after=m3"); len(after.body["records"].([]any)) != 1 {
		t.Fatalf("after %s", after.raw)
	}
	detail := pricingGet(f, reader, "/charge-bindings/m1")
	record := detail.body["record"].(map[string]any)
	if detail.status != 200 || record["state"] != pricingpolicy.Revoked || record["to"] != "2027-02-01" || len(record["versions"].([]any)) != 2 || len(record["links"].([]any)) != 4 ||
		record["mapping"].(map[string]any)["mapping_revision"] != "1" || record["scope"].(map[string]any)["contract"] != "sample-contract-01" {
		t.Fatalf("detail %s", detail.raw)
	}
	if successor := pricingGet(f, reader, "/charge-bindings/m1-v2").body["record"].(map[string]any); len(successor["links"].([]any)) != 0 || successor["version"] != 2.0 {
		t.Fatalf("the successor's links %v", successor)
	}
	policy := pricingGet(f, reader, "/pricing-policies/live-policy")
	target := policy.body["record"].(map[string]any)["target"].(map[string]any)
	if policy.status != 200 || target["current"] != "matched" || policy.body["record"].(map[string]any)["rules"].([]any)[0].(map[string]any)["id"] != "pass" {
		t.Fatalf("policy %s", policy.raw)
	}
	if templates := pricingGet(f, reader, "/pricing-templates"); templates.status != 200 || templates.body["count"] != 0.0 {
		t.Fatalf("templates %s", templates.raw)
	}
	missing := pricingGet(f, reader, "/charge-bindings/ghost")
	for _, path := range []string{"/charge-bindings/live-policy", "/pricing-policies/m1", "/pricing-templates/m1"} {
		if got := pricingGet(f, reader, path); got.status != 404 || refusalBody(got) != refusalBody(missing) {
			t.Fatalf("%s %s", path, got.raw)
		}
	}
	for _, path := range []string{"/charge-bindings?workspace=x", "/charge-bindings/m1?after=a", "/charge-bindings?limit=0", "/charge-bindings?limit=1001", "/charge-bindings?limit=1&limit=2"} {
		f.code(t, path, pricingGet(f, reader, path), 422, string(commands.InvalidRequest))
	}
	f.code(t, "a non-grantee", pricingGet(f, f.as(AdminLogin), "/charge-bindings"), 403, string(commands.PermissionDenied))
	f.code(t, "no session", f.do("GET", "/api/v1/charge-bindings", "", nil), 401, string(commands.Unauthenticated))
	doc, err := f.s.Document()
	f.must(err)
	var listed map[string]any
	f.must(json.Unmarshal(doc, &listed))
	documented := pricingReadPaths()
	if len(documented) != 6 {
		t.Fatalf("paths %d", len(documented))
	}
	for path := range documented {
		if listed["x-reads"].(map[string]any)[path] == nil {
			t.Errorf("%s is not in x-reads", path)
		}
	}
}

func TestChargeLinkQuarterlyBoundary(t *testing.T) {
	f, maker, checker := bindingWorld(t)
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	proposed := ok(t, "quarterly propose", f.proposeContractPolicy(root, "sample-contract-01", nil))
	ok(t, "quarterly approve", f.decideAmend(second, policyApprove, "sample-contract-01", proposed["digest"].(string)))
	in := bindingRequest(t, f, "sample-contract-01", "2026-12-01", "2027-07-01", "acct-q")
	approvedBinding(t, f, maker, checker, "mq", in, nil)
	bindingRun(t, f, "run-q-dec", "acct-q", "2026-12", "2026-12-01", "2027-01-01")
	bindingRun(t, f, "run-q-jan", "acct-q", "2027-01", "2027-01-01", "2027-02-01")
	bindingRun(t, f, "run-q-off", "acct-q", "2027-Q1-off", "2027-02-01", "2027-05-01")
	bindingRun(t, f, "run-q1", "acct-q", "2027-Q1", "2027-01-01", "2027-04-01")
	f.ok(t, "a monthly period before the change", linkRecord(f, maker, "mq", "run-q-dec", "2026-12-01"), "linked", "")
	f.code(t, "one month of a quarter", linkRecord(f, maker, "mq", "run-q-jan", "2027-01-01"), 422, string(commands.PrerequisiteFailed))
	f.code(t, "a quarter off its start", linkRecord(f, maker, "mq", "run-q-off", "2027-02-01"), 422, string(commands.PrerequisiteFailed))
	if got := linkRecord(f, maker, "mq", "run-q1", "2027-01-01"); got.status != 200 || field(got, "to") != "2027-04-01" {
		t.Fatalf("a quarter %s", got.raw)
	}
	f.s.domain.Lock()
	f.s.chargeProducer.candidates.mu.Lock()
	f.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "unpriced-candidate"}] = chargeRecord{use: candidateUse{contract: "sample-contract-01", profile: "sample-profile-north", from: "2026-12-01", to: "2026-12-31", run: "run-q-dec"}}
	f.s.chargeProducer.candidates.mu.Unlock()
	f.s.domain.Unlock()
	bindingRun(t, f, "run-q-dec-2", "acct-q", "2026-12-x", "2026-12-01", "2027-01-01")
	f.code(t, "a candidate without a pricing record stays live", linkRecord(f, maker, "mq", "run-q-dec-2", "2026-12-01"), 409, string(commands.RevisionConflict))
	if read := pricingGet(f, maker, "/charge-bindings/mq"); read.status != 200 {
		t.Fatalf("a read before the failure %s", read.raw)
	}
	bindingRun(t, f, "run-q2", "acct-q", "2027-Q2", "2027-04-01", "2027-07-01")
	f.s.fault = func(step string) bool { return step == "pricing-append" }
	f.code(t, "a failed append", linkRecord(f, maker, "mq", "run-q2", "2027-04-01"), 503, string(commands.DependencyUnavailable))
	f.s.fault = nil
	for _, path := range []string{"/charge-bindings", "/charge-bindings/mq", "/pricing-policies", "/pricing-templates/x"} {
		f.code(t, "a read after the failure "+path, pricingGet(f, maker, path), 503, string(commands.DependencyUnavailable))
	}
}
