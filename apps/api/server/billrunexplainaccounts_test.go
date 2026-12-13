package server

import (
	"fmt"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
)

func explainWithCap(cap *int, value int, run func()) {
	prior := *cap
	*cap = value
	defer func() { *cap = prior }()
	run()
}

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

	explainWithCap(&explainRunMax, 0, func() {
		accounts = explainAccounts(t, explainOK(t, explainGet(f, f.as(AdminLogin), "2026-12", "sample-contract-01", "")))
	})
	explainWantAccount(t, accounts, "acct-b", explainFromBinding, explainUnknown, explainDataUnknown, "")
	explainWantAccount(t, accounts, "acct-c", explainFromBinding, explainUnknown, explainDataUnknown, "")
	explainWantAccount(t, accounts, "acct-a", explainFromBinding, explainNotCalculated, explainDataReceived, "")

	var trimmed map[string]any
	explainWithCap(&explainAccountMax, 2, func() {
		trimmed = explainOK(t, explainGet(f, f.as(AdminLogin), "2026-12", "sample-contract-01", ""))
	})
	if len(explainList(t, trimmed["accounts_not_charged"])) != 2 || readObject(t, trimmed["bounds"])["accounts_truncated"] != true {
		t.Fatalf("account trim %v", trimmed["bounds"])
	}

	viewer := f.as(Admin3Login)
	request := httptest.NewRequest("GET", "/api/v1/bill-runs", nil)
	request.AddCookie(viewer.cookie)
	f.s.domain.Lock()
	found, ok := f.s.lookup(request)
	answer, code := f.s.access(found)
	scan := &explainAccountScan{s: f.s, viewer: explainViewer{workspace: SampleWorkspace, answer: answer}}
	own, ownErr := scan.action(explainLinkPending, "m2", SampleAdmin3)
	other, otherErr := scan.action(explainLinkPending, "m2", SampleMember)
	f.s.domain.Unlock()
	if !ok || code != "" || ownErr != nil || otherErr != nil || own != nil || other == nil || other.Command != "charge_binding.approve" {
		t.Fatalf("the proposal's author is offered the approval: %v %v %v %v", own, other, ownErr, otherErr)
	}
}

func TestBillRunExplainSkipsAccountsBoundUnderAnotherContract(t *testing.T) {
	f, maker, checker := bindingWorld(t)
	approvedBinding(t, f, maker, checker, "m1", bindingRequest(t, f, "sample-contract-01", "2026-12-01", "2027-01-01", "acct-a"), nil)
	approvedBinding(t, f, maker, checker, "other-contract-binding", bindingRequest(t, f, "sample-contract-02", "2026-12-01", "2027-01-01", "acct-x"), nil)
	f.s.plans.impact = computedImpact
	for _, member := range []string{"acct-x", "acct-y"} {
		plan := planID(t, f.run(f.as(AdminLogin), "relationship.attribute_account", relationshipsTarget, attributeFields(member, "sample-le-north", "2026-12-01")))
		f.mustOK(t, "activate", f.run(f.as(Admin2Login), "relationship.activate", plan, nil))
	}
	closingCalendar(t, f)
	closingCycle(t, f, "2026-12", "sample-contract-01")
	accounts := explainAccounts(t, explainOK(t, explainGet(f, f.as(AdminLogin), "2026-12", "sample-contract-01", "")))
	explainWantAccount(t, accounts, "acct-y", explainFromAttribution, explainNoLink, explainDataUnknown, "")
	if accounts["acct-x"] != nil {
		t.Fatalf("an account bound under another contract is listed %v", accounts["acct-x"])
	}
}

func TestBillRunExplainEvaluatesTheApprovedBindingBeforeASupersededOne(t *testing.T) {
	f := setup(t, SeedSample).ready()
	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }
	scope := pricingpolicy.Scope{Workspace: SampleWorkspace, Customer: "sample-le-north", Entity: "sample-le-seller", Contract: "sample-contract-01", BillingProfile: "sample-profile-north"}
	binding := func(id, state string, from time.Time, until time.Time) pricingpolicy.Record {
		return pricingpolicy.Record{State: state, Until: until, Proposal: pricingpolicy.Proposal{ID: id, Kind: pricingpolicy.KindBinding,
			Spec: pricingpolicy.Spec{Scope: scope, From: from, To: day(1).AddDate(0, 3, 0)}, Binding: &pricingpolicy.BindingMapping{Provider: "p", SourceVersion: syntheticSources, Accounts: []string{"acct-a", "acct-b"}}}}
	}
	scan := &explainAccountScan{s: f.s, viewer: explainViewer{workspace: SampleWorkspace}, period: explainPeriod{from: day(1), to: day(1).AddDate(0, 1, 0)}, label: "2026-12", contract: scope.Contract, profile: scope.BillingProfile,
		records: []pricingpolicy.Record{binding("a-old", pricingpolicy.Superseded, day(1), day(15)), binding("z-new", pricingpolicy.Approved, day(15), time.Time{})},
		links:   []pricingpolicy.BindingLink{{Scope: scope, Binding: pricingpolicy.Ref{ID: "z-new"}, Account: "acct-a", From: day(1), To: day(1).AddDate(0, 1, 0)}}}
	scan.runsRead, scan.runsOK, scan.runs = true, true, map[normalize.CountKey]normalize.Standing{}
	entries := scan.bindingEntries(map[[2]string]bool{}, map[string]bool{})
	if len(entries) != 4 || entries[0].account.Binding != "z-new" || entries[1].account.Binding != "z-new" {
		t.Fatalf("the approved binding is not first %+v", entries)
	}
	if entries[0].account.Account != "acct-a" || entries[0].account.Reason != explainNoPricing || entries[1].account.Reason != explainNoData {
		t.Fatalf("reasons %+v", entries)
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

func TestBillRunExplainNamesAccountsBoundToAnotherCustomerWithoutNamingIt(t *testing.T) {
	f := setup(t, SeedSample).ready()
	day := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	binding := func(id, customer, contract string, accounts ...string) pricingpolicy.Record {
		scope := pricingpolicy.Scope{Workspace: SampleWorkspace, Customer: customer, Entity: "sample-le-seller", Contract: contract, BillingProfile: "profile-" + customer}
		return pricingpolicy.Record{State: pricingpolicy.Approved, Proposal: pricingpolicy.Proposal{ID: id, Kind: pricingpolicy.KindBinding,
			Spec: pricingpolicy.Spec{Scope: scope, From: day, To: day.AddDate(0, 1, 0)}, Binding: &pricingpolicy.BindingMapping{Provider: "p", Accounts: accounts}}}
	}
	scan := &explainAccountScan{s: f.s, viewer: explainViewer{workspace: SampleWorkspace}, period: explainPeriod{from: day, to: day.AddDate(0, 1, 0)},
		records: []pricingpolicy.Record{binding("same", "sample-le-north", "north-other-contract", "acct-s"), binding("other", "sample-le-south", "south-contract", "acct-o")}}
	entries := scan.attributionEntries([]string{"acct-n", "acct-named", "acct-o", "acct-s"}, "sample-le-north", map[string]bool{"acct-named": true})
	if len(entries) != 2 || entries[0].Account != "acct-n" || entries[0].Reason != explainNoLink || entries[1].Account != "acct-o" || entries[1].Reason != explainOtherCustomer {
		t.Fatalf("entries %+v", entries)
	}
	if entries[1].Binding != "" || entries[1].Provider != "" || entries[1].Action != nil || fmt.Sprint(entries[1]) != fmt.Sprint(explainAccount{Account: "acct-o", Source: explainFromAttribution, Reason: explainOtherCustomer, Data: explainDataUnknown}) {
		t.Fatalf("the other customer leaks %+v", entries[1])
	}
	if _, offered := explainActions[explainOtherCustomer]; offered {
		t.Fatal("an action is offered for another customer's account")
	}
}
