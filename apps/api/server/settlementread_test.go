package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/receivables"
	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
	"github.com/myblueton-sw/hybrid_billing/modules/termsauthority"
)

func settlementGet(f world, a actor, query string) reply {
	return pricingGet(f, a, "/settlement/summary"+query)
}

func settlementOK(t *testing.T, got reply) map[string]any {
	t.Helper()
	if got.status != 200 {
		t.Fatalf("settlement summary %d %s", got.status, got.raw)
	}
	return got.body
}

func settlementActionsOf(t *testing.T, body map[string]any) map[string]map[string]any {
	t.Helper()
	out := map[string]map[string]any{}
	for _, raw := range body["actions"].([]any) {
		item := readObject(t, raw)
		out[item["kind"].(string)] = item
	}
	return out
}

func settlementPriorCandidate(t *testing.T, f world, period, total string) {
	t.Helper()
	store := &f.s.chargeProducer.candidates
	store.mu.Lock()
	defer store.mu.Unlock()
	base := store.records[[2]string{SampleWorkspace, "subject-candidate"}]
	v, err := decodeCandidate(base)
	if err != nil {
		t.Fatal(err)
	}
	prior := billRunPrior(period)
	envelope := v.Envelope
	envelope.Input.Normalized.Binding.Period = prior
	envelope.Result.Total = total
	raw, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	copied := base
	copied.envelope, copied.digest = raw, strings.Repeat("d", 64)
	copied.use.from, copied.use.to = prior+"-01", prior+"-28"
	store.records[[2]string{SampleWorkspace, "prior-candidate"}] = copied
}

func settlementGrantTerms(t *testing.T, f world, subject string) {
	t.Helper()
	terms, err := termAuthorityTerms(SampleWorkspace, termsauthority.Inspect)
	f.must(err)
	f.s.domain.Lock()
	defer f.s.domain.Unlock()
	valid := gate.Validity{NotBefore: f.s.clock().Add(-time.Minute), NotAfter: f.s.clock().Add(time.Hour)}
	for _, grant := range []gate.Grant{{ID: "settlement-terms-client-" + subject, ClientID: ConsoleClient, Terms: terms, Validity: valid}, {ID: "settlement-terms-" + subject, SubjectID: subject, Terms: terms, Validity: valid}} {
		f.must(f.s.admin.AddGrant(grant))
	}
}

func TestSettlementMoneyMatchesTheBillRunReadAndChangesAgainstThePreviousPeriod(t *testing.T) {
	f, contract, period := approvedChargeWorld(t)
	settlementPriorCandidate(t, f, period, "10")
	closingCalendar(t, f)
	closingCycle(t, f, billRunPrior(period), contract)
	closingCycle(t, f, period, contract)
	a := f.as(AdminLogin)
	for _, p := range []string{period, billRunPrior(period)} {
		run := billRunRun(t, billRunGet(f, a, "/"+p))
		body := settlementOK(t, settlementGet(f, a, "?period="+p))
		money := readObject(t, body["money"])
		charges, margins := money["charge"].([]any), money["margin"].([]any)
		runCharges, runMargins := run["charge"].([]any), run["margin"].([]any)
		if body["period"] != p || body["period_source"] != settlementFromQuery || len(charges) != len(runCharges) || len(margins) != len(runMargins) || money["state"] != settlementMoneyOK {
			t.Fatalf("%s: %s", p, fmt.Sprint(body))
		}
		for index := range runCharges {
			c, r := readObject(t, charges[index]), readObject(t, runCharges[index])
			if c["currency"] != r["currency"] || c["charge"] != r["amount"] {
				t.Fatalf("%s charge %v against %v", p, c, r)
			}
			if fmt.Sprint(readObject(t, margins[index])["current"]) != fmt.Sprint(runMargins[index]) {
				t.Fatalf("%s margin %v against %v", p, margins[index], runMargins[index])
			}
		}
		if fmt.Sprint(money["waived"]) != fmt.Sprint(run["waived"]) || whole(money["customers"]) != whole(run["customers"]) {
			t.Fatalf("%s counts %v", p, money)
		}
	}
	body := settlementOK(t, settlementGet(f, a, "?period="+period))
	money := readObject(t, body["money"])
	charge := readObject(t, money["charge"].([]any)[0])
	if charge["charge"] != "15" || charge["previous_charge"] != "10" || charge["change"] != "5" || charge["change_percent"] != "50" || charge["change_absent_reason"] != nil || money["previous_state"] != settlementMoneyOK {
		t.Fatalf("change %v", charge)
	}
	margin := readObject(t, money["margin"].([]any)[0])
	previous := readObject(t, margin["previous"])
	if previous["charge"] != "10" || margin["charge_change"] != "5" || margin["cost_change"] != "0" || margin["margin_change"] != "5" || previous["margin_percent"] != "-50" {
		t.Fatalf("margin change %v", margin)
	}
	run := readObject(t, body["bill_run"])
	prior := readObject(t, run["previous"])
	if run["status"] != billRunApproved || whole(run["ready"]) != 1 || whole(run["customers"]) != 1 || prior["status"] != billRunCalculated || prior["period"] != billRunPrior(period) {
		t.Fatalf("bill run %v", run)
	}
	first := settlementOK(t, settlementGet(f, a, "?period="+billRunPrior(period)))
	firstCharge := readObject(t, readObject(t, first["money"])["charge"].([]any)[0])
	if firstCharge["change_absent_reason"] != settlementNoPrevious || firstCharge["change"] != nil || readObject(t, first["money"])["previous_state"] != settlementMoneyNoRun ||
		readObject(t, readObject(t, first["bill_run"])["previous"])["counts"] != nil {
		t.Fatalf("no previous run %v", first["money"])
	}
	next := settlementOK(t, settlementGet(f, a, "?period="+nextPeriod(period)))
	nextMoney := readObject(t, next["money"])
	if nextMoney["state"] != settlementMoneyNoRun || fmt.Sprint(nextMoney["charge"]) != "[]" || readObject(t, next["bill_run"])["status"] != billRunNoRun || readObject(t, next["bill_run"])["counts"] != nil {
		t.Fatalf("no run is not zero money %v", next)
	}
}

func TestSettlementDefaultPeriodIsTheOldestOpenRun(t *testing.T) {
	f := setup(t, SeedSample).ready()
	a := f.as(AdminLogin)
	empty := settlementOK(t, settlementGet(f, a, ""))
	actions := settlementActionsOf(t, empty)
	if empty["period"] != f.s.clock().UTC().Format("2006-01") || empty["period_source"] != settlementFromClock || readObject(t, empty["bill_run"])["status"] != billRunNoRun ||
		actions[settlementNotCalculated]["state"] != settlementStateNotApplicable || actions[settlementNotCalculated]["count"] != nil || actions[settlementCloseDeadline]["reason"] != settlementNoRun {
		t.Fatalf("no cycles %v", empty)
	}
	closingCalendar(t, f)
	closingCycle(t, f, "2026-09", "sample-contract-01")
	closingCycle(t, f, closingPeriod, "sample-contract-01")
	if got := settlementOK(t, settlementGet(f, a, "")); got["period"] != "2026-09" || got["period_source"] != settlementFromOpenRun {
		t.Fatalf("oldest open %v %v", got["period"], got["period_source"])
	}
	closeOf := func(period string) {
		closingDirect(t, f, func(c *closingHost) error {
			id := closingCyclePrefix + period
			c.closes[[2]string{SampleWorkspace, id}] = &billRunClose{Cycle: id, Period: period, State: closingCloseClosed, Proposer: SampleAdmin, Approver: SampleAdmin2, Digest: strings.Repeat("c", 64)}
			return nil
		})
	}
	closeOf("2026-09")
	got := settlementOK(t, settlementGet(f, a, ""))
	if got["period"] != closingPeriod || got["period_source"] != settlementFromOpenRun || readObject(t, readObject(t, got["bill_run"])["previous"])["status"] != billRunClosed {
		t.Fatalf("after the first close %v", got)
	}
	closeOf(closingPeriod)
	got = settlementOK(t, settlementGet(f, a, ""))
	if got["period"] != closingPeriod || got["period_source"] != settlementFromNewest || settlementActionsOf(t, got)[settlementCloseDeadline]["reason"] != settlementRunClosed {
		t.Fatalf("every run closed %v", got)
	}
}

func TestSettlementActionsTellUnavailableFromZero(t *testing.T) {
	f, contract, period := approvedChargeWorld(t)
	closingCalendar(t, f)
	closingCycle(t, f, period, contract, otherSampleContract(contract))
	a := f.as(AdminLogin)
	body := settlementOK(t, settlementGet(f, a, ""))
	actions := settlementActionsOf(t, body)
	order := []string{}
	for _, raw := range body["actions"].([]any) {
		order = append(order, readObject(t, raw)["kind"].(string))
	}
	if strings.Join(order, ",") != strings.Join([]string{settlementApprovals, settlementAccountsNoCharge, settlementNotCalculated, settlementReconciliations, settlementInquiries, settlementCloseDeadline, settlementDataNotReceived}, ",") {
		t.Fatalf("order %v", order)
	}
	for _, kind := range []string{settlementAccountsNoCharge, settlementInquiries, settlementDataNotReceived} {
		if item := actions[kind]; item["state"] != settlementStateUnavailable || item["reason"] != settlementNotWired {
			t.Fatalf("%s %v", kind, item)
		} else if _, has := item["count"]; has {
			t.Fatalf("%s carries a count %v", kind, item)
		}
	}
	for kind, want := range map[string]int{settlementApprovals: 0, settlementReconciliations: 0, settlementNotCalculated: 1} {
		if item := actions[kind]; item["state"] != settlementStateOK || item["count"] == nil || whole(item["count"]) != want {
			t.Fatalf("%s %v", kind, item)
		}
	}
	money := readObject(t, body["money"])
	if whole(money["customers_not_calculated"]) != 1 || len(money["charge"].([]any)) != 1 || readObject(t, money["charge"].([]any)[0])["charge"] != "15" {
		t.Fatalf("not calculated is a count next to the money %v", money)
	}
	deadline := actions[settlementCloseDeadline]
	if deadline["state"] != settlementStateOK || deadline["due_at"] == nil || deadline["past_due"] != true || whole(deadline["count"]) > 0 || readObject(t, deadline["target"])["screen"] != "U02" {
		t.Fatalf("deadline %v", deadline)
	}
	target := readObject(t, actions[settlementNotCalculated]["target"])
	if target["screen"] != "B08" || fmt.Sprint(target["filters"]) != fmt.Sprint(map[string]any{"period": period, "status": billRunNotCalculated}) {
		t.Fatalf("target %v", target)
	}

	f2, requester, decider, digest := chargeWorld(t)
	idle := settlementActionsOf(t, settlementOK(t, settlementGet(f2, decider, "")))[settlementApprovals]
	if idle["state"] != settlementStateOK || idle["count"] == nil || whole(idle["count"]) != 0 {
		t.Fatalf("an approver with nothing pending %v", idle)
	}
	p := chargeRequest(f2, requester, "charge-one", digest)
	f2.ok(t, "request", p, approvals.StatePending, "")
	waiting := settlementActionsOf(t, settlementOK(t, settlementGet(f2, decider, "")))
	if whole(waiting[settlementApprovals]["count"]) != 1 {
		t.Fatalf("waiting %v", waiting[settlementApprovals])
	}
	for _, login := range []string{Admin2Login, Admin3Login} {
		if item, ok := settlementActionsOf(t, settlementOK(t, settlementGet(f2, f2.as(login), "")))[settlementApprovals]; ok {
			t.Fatalf("%s can never approve but sees %v", login, item)
		}
	}

	held := f.s.reconciliation
	f.s.reconciliation = nil
	f.s.fault = func(at string) bool { return at == "approvals" }
	outage := settlementActionsOf(t, settlementOK(t, settlementGet(f, a, "")))
	f.s.reconciliation, f.s.fault = held, nil
	for _, kind := range []string{settlementReconciliations, settlementApprovals} {
		if item := outage[kind]; item["state"] != settlementStateUnavailable || item["reason"] != settlementDependency || item["count"] != nil {
			t.Fatalf("%s outage %v", kind, item)
		}
	}
	f.s.pricing.failed = true
	f.code(t, "the money cannot be computed", settlementGet(f, a, ""), 503, string(commands.DependencyUnavailable))
	f.s.pricing.failed = false
	f.s.closing.failed = true
	f.code(t, "the closing journal failed", settlementGet(f, a, ""), 503, string(commands.DependencyUnavailable))
	f.s.closing.failed = false
}

func TestSettlementOmitsItemsTheViewerMayNotRead(t *testing.T) {
	f, _ := closeFlowWorld(t)
	admin := settlementActionsOf(t, settlementOK(t, settlementGet(f, f.as(AdminLogin), "")))
	limited := settlementOK(t, settlementGet(f, f.as(Admin3Login), ""))
	actions := settlementActionsOf(t, limited)
	if _, ok := admin[settlementReconciliations]; !ok {
		t.Fatalf("the reconciliation reader sees the item %v", admin)
	}
	for _, kind := range []string{settlementReconciliations, settlementDataNotReceived, settlementNotIssued} {
		if item, ok := actions[kind]; ok {
			t.Fatalf("%s is shown without the right: %v", kind, item)
		}
	}
	if _, ok := limited["due_dates"]; ok {
		t.Fatalf("due dates without the terms right %v", limited["due_dates"])
	}
	if _, ok := actions[settlementNotCalculated]; !ok {
		t.Fatalf("the bill-run items stay %v", actions)
	}
	settlementGrantTerms(t, f, SampleAdmin)
	granted := settlementOK(t, settlementGet(f, f.as(AdminLogin), ""))
	dues := readObject(t, granted["due_dates"])
	if dues["state"] != settlementStateOK || fmt.Sprint(dues["currencies"]) != "[]" {
		t.Fatalf("granted dues %v", dues)
	}
	held := f.s.financialIssuance
	f.s.financialIssuance = nil
	absent := readObject(t, settlementOK(t, settlementGet(f, f.as(AdminLogin), ""))["due_dates"])
	f.s.financialIssuance = held
	if absent["state"] != settlementStateUnavailable || absent["reason"] != settlementNotWired {
		t.Fatalf("absent source %v", absent)
	}
	if got := settlementGet(f, f.as(MemberLogin), ""); got.status != 401 && got.status != 403 || got.body["code"] != string(commands.Unauthenticated) && got.body["code"] != string(commands.PermissionDenied) {
		t.Fatalf("member %s", got.raw)
	}
}

func TestSettlementDueDatesKeepUnknownSeparate(t *testing.T) {
	f := setup(t, SeedSample).ready()
	settlementGrantTerms(t, f, SampleAdmin)
	terms := f.s.financialIssuance.terms
	now := f.s.clock().UTC()
	f.s.domain.Lock()
	settlementReceivable(t, f, SampleWorkspace, "late-known", "en-a", "40", now.AddDate(0, 0, -45))
	settlementReceivable(t, f, SampleWorkspace, "late-unknown", "en-b", "7.5", now.AddDate(0, 0, -45))
	settlementReceivable(t, f, SampleWorkspace, "future", "en-a", "100", now.AddDate(0, 0, -5))
	_, err := terms.Confirm(SampleWorkspace, "en-a", "USD", now, "sync")
	f.must(err)
	f.s.domain.Unlock()
	dues := readObject(t, settlementOK(t, settlementGet(f, f.as(AdminLogin), ""))["due_dates"])
	currencies := dues["currencies"].([]any)
	if dues["state"] != settlementStateOK || len(currencies) != 1 {
		t.Fatalf("dues %v", dues)
	}
	usd := readObject(t, currencies[0])
	notDue, overdue, unknown := readObject(t, usd["not_due"]), readObject(t, usd["overdue"]), readObject(t, usd["unknown"])
	if whole(notDue["count"]) != 1 || notDue["amount"] != "100" || whole(overdue["count"]) != 1 || overdue["amount"] != "40" || whole(unknown["count"]) != 1 || unknown["amount"] != "7.5" ||
		whole(unknown["stale_count"]) != 1 || usd["total"] != "147.5" || whole(usd["count"]) != 3 || readObject(t, readObject(t, usd["overdue_buckets"])[receivables.Bucket1to30])["amount"] != "40" {
		t.Fatalf("buckets %v", usd)
	}
}

func TestSettlementSummaryIsBoundToTheSessionWorkspace(t *testing.T) {
	f, contract, period := approvedChargeWorld(t)
	closingCalendar(t, f)
	closingCycle(t, f, period, contract)
	a := f.as(AdminLogin)
	before := settlementOK(t, settlementGet(f, a, "?period="+period))
	closingOtherCycle(t, f, closingCyclePrefix+period, "other-workspace-digest")
	closingOtherCycle2 := func(id string) {
		closingDirect(t, f, func(c *closingHost) error {
			_, err := c.registry.OpenCycle(closingReadOther, closing.Cycle{ID: id, Period: strings.TrimPrefix(id, closingCyclePrefix), Calendar: "cal-x", Revision: 1,
				Stages: []closing.StageSpec{{Stage: closing.StageApprove, Rule: closing.Rule{Days: 3}, Basis: closing.BasisInternal}}}, closing.Actor{ID: "x", Kind: closing.KindHuman})
			return err
		})
	}
	closingOtherCycle2(closingCyclePrefix + billRunPrior(period))
	closingOtherCycle2(closingCyclePrefix + "2027-03")
	store := &f.s.chargeProducer.candidates
	store.mu.Lock()
	record := store.records[[2]string{SampleWorkspace, "subject-candidate"}]
	store.records[[2]string{closingReadOther, "subject-candidate"}] = record
	store.records[[2]string{closingReadOther, "other-candidate"}] = record
	store.mu.Unlock()
	f.s.financialCharges["other-charge"] = financialChargeBinding{Workspace: closingReadOther, Candidate: "other-candidate", CandidateDigest: record.digest, Requester: "x"}
	held := f.s.reconciliation
	f.s.reconciliation = settlementReconcileRegistry(t, f, closingReadOther)
	settlementGrantTerms(t, f, SampleAdmin)
	f.s.domain.Lock()
	settlementReceivable(t, f, closingReadOther, "other-doc", "en", "9", f.s.clock().AddDate(0, 0, -45))
	f.s.domain.Unlock()
	after := settlementOK(t, settlementGet(f, a, "?period="+period))
	f.s.reconciliation = held
	delete(f.s.financialCharges, "other-charge")
	if item := settlementActionsOf(t, after)[settlementReconciliations]; item["state"] != settlementStateOK || whole(item["count"]) != 0 {
		t.Fatalf("a foreign reconciliation run contributed %v", item)
	}
	if dues := readObject(t, after["due_dates"]); dues["state"] != settlementStateOK || fmt.Sprint(dues["currencies"]) != "[]" {
		t.Fatalf("a foreign receivable contributed %v", dues)
	}
	delete(after, "due_dates")
	for _, key := range []string{"money", "bill_run"} {
		if fmt.Sprint(before[key]) != fmt.Sprint(after[key]) {
			t.Fatalf("%s changed with another workspace's data:\n%v\n%v", key, before[key], after[key])
		}
	}
	beforeActions, afterActions := settlementActionsOf(t, before), settlementActionsOf(t, after)
	if fmt.Sprint(beforeActions[settlementReconciliations]["count"]) != fmt.Sprint(afterActions[settlementReconciliations]["count"]) {
		t.Fatalf("reconciliations %v %v", beforeActions, afterActions)
	}
	delete(beforeActions, settlementCloseDeadline)
	delete(afterActions, settlementCloseDeadline)
	if fmt.Sprint(beforeActions) != fmt.Sprint(afterActions) || readObject(t, readObject(t, after["bill_run"])["previous"])["status"] != billRunNoRun {
		t.Fatalf("actions or previous changed %v", after)
	}
	run := billRunRun(t, billRunGet(f, a, "/"+period))
	if fmt.Sprint(readObject(t, readObject(t, after["money"])["charge"].([]any)[0])["charge"]) != fmt.Sprint(readObject(t, run["charge"].([]any)[0])["amount"]) {
		t.Fatalf("money against the bill run %v", after["money"])
	}
	foreign := settlementOK(t, settlementGet(f, a, "?period=2027-03"))
	if readObject(t, foreign["bill_run"])["status"] != billRunNoRun || readObject(t, foreign["money"])["state"] != settlementMoneyNoRun || strings.Contains(fmt.Sprint(foreign), "other-workspace") {
		t.Fatalf("another workspace's period %v", foreign)
	}
	if got := settlementOK(t, settlementGet(f, a, "")); got["period"] != period {
		t.Fatalf("the default ignores another workspace's runs %v", got["period"])
	}
}

func TestSettlementSummaryRefusesBadRequests(t *testing.T) {
	f, _ := closeFlowWorld(t)
	a := f.as(AdminLogin)
	for _, query := range []string{"?period=2026-13", "?period=", "?period=2026-1", "?period=2026-10&period=2026-11", "?x=1", "?period=2026-10&after=a"} {
		f.code(t, "query "+query, settlementGet(f, a, query), 422, string(commands.InvalidRequest))
	}
	f.code(t, "unauthenticated", f.do("GET", settlementSummaryPath, "", nil), 401, string(commands.Unauthenticated))
	f.code(t, "csrf", f.do("GET", settlementSummaryPath, "", func(r *http.Request) { r.AddCookie(a.cookie) }), 403, CodeCSRF)
	held := f.s.closing
	f.s.closing = nil
	f.code(t, "no closing host", settlementGet(f, a, ""), 503, string(commands.DependencyUnavailable))
	f.s.closing = held
}

func TestSettlementSummaryIsPinnedInTheDocument(t *testing.T) {
	f := setup(t, SeedSample).ready()
	doc, err := f.s.Document()
	f.must(err)
	var listed map[string]any
	f.must(json.Unmarshal(doc, &listed))
	entry, ok := listed["x-reads"].(map[string]any)[settlementSummaryDocPath].(map[string]any)
	if !ok || len(settlementReadPaths()) != 1 {
		t.Fatal("the summary is not in x-reads")
	}
	get := entry["get"].(map[string]any)
	if get["operationId"] != "settlement.summary" || fmt.Sprint(get["x-admission"]) != fmt.Sprint([]any{string(gate.OperateClosing), string(gate.ApproveClosing), string(gate.AdministerInstallation)}) ||
		get["x-session"] != true || get["x-csrf"] != true || len(get["responses"].(map[string]any)) != 5 {
		t.Fatalf("entry %v", get)
	}
	for key, want := range map[string]string{"x-actions": settlementNotWired, "x-due-dates": "unknown is never added", "x-money": settlementNoPrevious, "x-query": settlementFromOpenRun, "x-cost-rule": "did not sell"} {
		if !strings.Contains(get[key].(string), want) {
			t.Errorf("%s lacks %q", key, want)
		}
	}
}

func settlementReconcileRegistry(t *testing.T, f world, foreign string) *reconcile.Registry {
	t.Helper()
	r, err := reconcile.NewRegistry(reconcile.Limits{Runs: 10, Parts: 10, Lines: 10, Page: 10, Listed: 10, Workspaces: 4, TotalRuns: 10}, nil, f.s.chargeProducer.sourceProfile, f.s.clock)
	if err == nil {
		_, err = r.InstallProfile(reconcile.DefaultProfile())
	}
	if err == nil {
		err = r.UseDocuments(fixedDocument{total: "10"})
	}
	f.must(err)
	spec := documentRun("foreign-run", "aws", "inv-foreign", 1)
	spec.WorkspaceID = foreign
	if state, err := r.OpenDocument(spec, "2026-10"); err != nil || state != reconcile.Open {
		t.Fatal(state, err)
	}
	if ids, err := r.RunIDs(foreign); err != nil || len(ids) != 1 {
		t.Fatal("the foreign run", ids, err)
	}
	return r
}

func TestSettlementRowsMergeCurrenciesAndStateWhyAChangeIsAbsent(t *testing.T) {
	current := []billRunMoney{{Currency: "EUR", Amount: "801"}, {Currency: "JPY", Amount: "5"}, {Currency: "KRW", Amount: "200.27"}, {Currency: "USD", Amount: "3"}}
	previous := []billRunMoney{{Currency: "EUR", Amount: "800"}, {Currency: "GBP", Amount: "4"}, {Currency: "KRW", Amount: "200"}, {Currency: "USD", Amount: "0"}}
	rows, err := settlementCharges(current, previous, true)
	if err != nil {
		t.Fatal(err)
	}
	byCurrency := map[string]settlementCharge{}
	order := []string{}
	for _, row := range rows {
		byCurrency[row.Currency] = row
		order = append(order, row.Currency)
	}
	want := map[string]settlementCharge{
		"EUR": {Currency: "EUR", Charge: "801", Previous: "800", Change: "1", ChangePercent: "0.12"},
		"GBP": {Currency: "GBP", Previous: "4", ChangeAbsent: settlementNotInCurrent},
		"JPY": {Currency: "JPY", Charge: "5", ChangeAbsent: settlementNotInPrevious},
		"KRW": {Currency: "KRW", Charge: "200.27", Previous: "200", Change: "0.27", ChangePercent: "0.14"},
		"USD": {Currency: "USD", Charge: "3", Previous: "0", Change: "3", PercentAbsent: settlementPreviousZero},
	}
	if strings.Join(order, ",") != "EUR,GBP,JPY,KRW,USD" || fmt.Sprint(byCurrency) != fmt.Sprint(want) {
		t.Fatalf("rows %+v", rows)
	}
	encoded, err := json.Marshal(byCurrency["USD"])
	f := string(encoded)
	if err != nil || strings.Contains(f, "change_absent_reason") || !strings.Contains(f, `"change_percent_absent_reason":"previous_charge_zero"`) || !strings.Contains(f, `"change":"3"`) {
		t.Fatalf("zero previous %s", f)
	}
	none, err := settlementCharges(current[:1], nil, false)
	if err != nil || len(none) != 1 || none[0].ChangeAbsent != settlementNoPrevious || none[0].Change != "" {
		t.Fatalf("no previous run %+v", none)
	}
	margins, err := settlementMargins(
		[]billRunMargin{{Currency: "EUR", CostBasis: "billed", Charge: "801", Cost: "700", Margin: "101", Percent: "12.61"}, {Currency: "USD", CostBasis: "billed", Charge: "3", Absent: billRunMarginAbsent}},
		[]billRunMargin{{Currency: "EUR", CostBasis: "billed", Charge: "800", Cost: "650", Margin: "150", Percent: "18.75"}, {Currency: "USD", CostBasis: "billed", Charge: "1", Cost: "1", Margin: "0", Percent: "0"}, {Currency: "GBP", CostBasis: "list", Charge: "4", Cost: "1", Margin: "3", Percent: "75"}},
		true)
	if err != nil || len(margins) != 3 {
		t.Fatal(margins, err)
	}
	eur, gbp, usd := margins[0], margins[1], margins[2]
	if eur.ChargeChange != "1" || eur.CostChange != "50" || eur.MarginChange != "-49" || eur.ChangeAbsent != "" ||
		gbp.Current != nil || gbp.ChangeAbsent != settlementNotInCurrent || usd.ChargeChange != "2" || usd.MarginChange != "" || usd.ChangeAbsent != settlementMarginNotBoth {
		t.Fatalf("margins %+v %+v %+v", eur, gbp, usd)
	}
}

func TestSettlementMoneyReportsAWaivedRowSeparately(t *testing.T) {
	f, id := closeFlowWorld(t)
	a := f.as(AdminLogin)
	_, rows := billRunWant(t, "before", f, closingPeriod, billRunOpen, nil)
	charged := ""
	for contract, row := range rows {
		if fmt.Sprint(row["charge"]) != "[]" {
			charged = contract
		}
	}
	if charged == "" {
		t.Fatal("a charged row")
	}
	closingWaive(t, f, id, charged)
	run := billRunRun(t, billRunGet(f, a, "/"+closingPeriod))
	money := readObject(t, settlementOK(t, settlementGet(f, a, "?period="+closingPeriod))["money"])
	if fmt.Sprint(money["charge"], money["margin"]) != "[] []" || fmt.Sprint(money["waived"]) != fmt.Sprint(run["waived"]) || fmt.Sprint(money["waived"]) == "[]" || whole(money["customers_waived"]) != 1 || whole(money["customers"]) != 2 {
		t.Fatalf("waived %v against %v", money, run)
	}
}

func settlementReceivable(t *testing.T, f world, workspace, document, entity, amount string, at time.Time) {
	t.Helper()
	terms := f.s.financialIssuance.terms
	if _, err := terms.BindingOf(workspace, "k-b"); err != nil {
		_, err := terms.RecordTerm(workspace, receivables.Term{ID: "net30", Revision: 1, NetDays: 30, Mode: receivables.ModeCalendar}, "clerk")
		f.must(err)
		_, err = terms.ApproveTerm(workspace, "net30", 1, "lead")
		f.must(err)
		_, err = terms.Bind(workspace, receivables.Binding{ID: "k-b", Contract: "k", Term: "net30", Revision: 1, Zone: "UTC", From: "2026-01-01", Reason: "initial"}, "clerk")
		f.must(err)
		_, err = terms.ApproveBinding(workspace, "k-b", "lead")
		f.must(err)
	}
	_, err := terms.Issue(workspace, receivables.Receivable{Document: document, Customer: "cu", Entity: entity, Currency: "USD", Contract: "k", Amount: amount, IssuedAt: at, Obligation: receivables.ObligationPayable}, "clerk")
	f.must(err)
}

func TestReleasedChargeAcrossHomeAndCustomers(t *testing.T) {
	period := func(amount string, blocked bool) (settlementRun, customerPeriodRows) {
		original := []billRunFigure{{currency: "USD", basis: "billed", charge: "1048.63", cost: "1030.77", costable: true}}
		adjusted := []billRunFigure{{currency: "USD", basis: "billed", charge: amount, cost: "1030.77", costable: true}}
		money, margin, err := billRunFigures(adjusted)
		if err != nil {
			t.Fatal(err)
		}
		row := customerRunRow{row: billRunRowRead{Status: billRunApproved, adjustedFigures: adjusted, AdjustmentBlocked: blocked}, figures: original}
		return settlementRun{found: true, summary: billRunSummaryRead{AdjustmentBlocked: blocked, Charge: []billRunMoney{{Currency: "USD", Amount: "1048.63"}}, Adjusted: money, Margin: margin}}, customerPeriodRows{exists: true, rows: map[string][]customerRunRow{"media": {row}}}
	}
	for _, v := range [][2]bool{{false, false}, {false, true}, {true, false}} {
		now, c := period("1083.63", v[0])
		prev, p := period("1058.63", v[1])
		h, err := settlementMoneyOf("2027-01", now, prev)
		if err != nil {
			t.Fatal(err)
		}
		r, err := customerMoneyOf(c, p, "media")
		if err != nil {
			t.Fatal(err)
		}
		if v[0] {
			if h.State != adjustmentUnavailable || len(h.Charge)+len(h.Margin) != 0 || r.chargeAbsent != adjustmentUnavailable || len(*r.charge)+len(*r.margin) != 0 {
				t.Fatal("blocked totals visible")
			}
			continue
		}
		if h.Charge[0].Charge != "1083.63" || (*r.charge)[0].Amount != "1083.63" || (*r.margin)[0].Margin != "52.86" {
			t.Fatalf("wrong net or margin %+v", h)
		}
		if v[1] {
			if h.Charge[0].Change != "" || h.Charge[0].ChangeAbsent != adjustmentUnavailable || r.changeAbsent != adjustmentUnavailable {
				t.Fatal("blocked comparison")
			}
		} else if h.Charge[0].Change != "25" || (*r.charge)[0].Change != "25" {
			t.Fatalf("wrong delta %+v", h)
		}
	}
}
