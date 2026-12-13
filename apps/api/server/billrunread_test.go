package server

import (
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
)

func billRunGet(f world, a actor, path string) reply {
	return pricingGet(f, a, "/bill-runs"+path)
}

func billRunRun(t *testing.T, got reply) map[string]any {
	t.Helper()
	if got.status != 200 {
		t.Fatalf("bill run read %s", got.raw)
	}
	return readObject(t, got.body["run"])
}

func billRunRows(t *testing.T, got reply) map[string]map[string]any {
	t.Helper()
	out := map[string]map[string]any{}
	for _, row := range got.body["rows"].([]any) {
		m := readObject(t, row)
		out[m["contract"].(string)] = m
	}
	return out
}

func billRunWant(t *testing.T, label string, f world, period, status string, rows map[string]string) (map[string]any, map[string]map[string]any) {
	t.Helper()
	got := billRunGet(f, f.as(AdminLogin), "/"+period)
	run, byContract := billRunRun(t, got), billRunRows(t, got)
	if run["status"] != status {
		t.Fatalf("%s: run %v, want %s: %s", label, run["status"], status, got.raw)
	}
	for contract, want := range rows {
		if byContract[contract]["status"] != want {
			t.Fatalf("%s: %s is %v, want %s", label, contract, byContract[contract]["status"], want)
		}
	}
	return run, byContract
}

func billRunBlockers(row map[string]any) string {
	return fmt.Sprint(row["blockers"])
}

func otherSampleContract(contract string) string {
	if contract == "sample-contract-01" {
		return "sample-contract-03"
	}
	return "sample-contract-01"
}

func TestBillRunReadFollowsTheStatusRuleThroughCloseAndLateData(t *testing.T) {
	f, contract, period := approvedChargeWorld(t)
	other := otherSampleContract(contract)
	closingCalendar(t, f)
	id := closingCycle(t, f, period, contract, other)

	run, rows := billRunWant(t, "approved and not calculated", f, period, billRunOpen, map[string]string{contract: billRunApproved, other: billRunNotCalculated})
	counts := readObject(t, run["counts"])
	if len(counts) != len(billRunRowStatuses) || whole(counts[billRunApproved]) != 1 || whole(counts[billRunNotCalculated]) != 1 || whole(counts[billRunHeld]) != 0 || whole(run["customers"]) != 2 ||
		run["close_ready"] != false || run["close_refusal"] != reasonNotReady || run["close"] != nil {
		t.Fatalf("summary %v", run)
	}
	candidates := rows[contract]["candidates"].([]any)
	candidate := readObject(t, candidates[0])
	if len(candidates) != 1 || candidate["id"] != "subject-candidate" || candidate["approval_state"] != billRunApprovalApproved || candidate["approval"] != "charge-one" || candidate["rating_total"] != "15" || candidate["currency"] != "USD" {
		t.Fatalf("candidate %v", candidate)
	}
	record := f.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "subject-candidate"}]
	v, err := decodeCandidate(record)
	if err != nil {
		t.Fatal(err)
	}
	cost := new(big.Rat)
	for _, line := range v.Envelope.Input.Lines {
		cost.Add(cost, billRunRat(t, line.Cost))
	}
	margin := readObject(t, rows[contract]["margin"].([]any)[0])
	if billRunRat(t, margin["cost"].(string)).Cmp(cost) != 0 || billRunRat(t, margin["margin"].(string)).Cmp(new(big.Rat).Sub(big.NewRat(15, 1), cost)) != 0 || margin["cost_basis"] != string(v.Envelope.Result.CostBasis) || margin["absent_reason"] != nil {
		t.Fatalf("margin %v, cost %s", margin, cost.RatString())
	}
	if billRunBlockers(rows[contract]) != "["+blockerApprovalNotRecord+"]" || margin["margin_percent"] == nil && billRunRat(t, margin["margin"].(string)).Sign() != 0 {
		t.Fatalf("the approve item is open %v", rows[contract])
	}
	if fmt.Sprint(run["charge"]) != fmt.Sprint(rows[contract]["charge"]) || fmt.Sprint(run["margin"]) != fmt.Sprint(rows[contract]["margin"]) || fmt.Sprint(rows[other]["charge"]) != "[]" || fmt.Sprint(run["waived"]) != "[]" {
		t.Fatalf("run totals %v %v", run["charge"], run["margin"])
	}

	closingWaive(t, f, id, other)
	run, _ = billRunWant(t, "approved and waived", f, period, billRunApproved, map[string]string{other: billRunWaived})
	if run["close_ready"] != false || run["close_refusal"] != reasonNotReady {
		t.Fatalf("the approve item is not complete %v", run)
	}
	complete := item(contract, closing.StageApprove)
	complete["approval"] = "charge-one"
	f.ok(t, "complete", closingRun(f, f.as(AdminLogin), closingOpItemComplete, id, complete), closing.ItemDone, "")
	if run, rows = billRunWant(t, "ready", f, period, billRunApproved, nil); run["close_ready"] != true || run["close_refusal"] != nil || billRunBlockers(rows[contract]) != "[]" {
		t.Fatalf("ready %v %v", run, rows[contract])
	}

	hold := item(other, closing.StageIssue)
	hold["reason"] = "dispute"
	f.ok(t, "hold", closingRun(f, f.as(AdminLogin), closingOpItemHold, id, hold), closing.ItemHeld, "")
	run, rows = billRunWant(t, "approved and held", f, period, billRunOpen, map[string]string{other: billRunHeld})
	held := readObject(t, rows[other]["held"])
	if held["stage"] != closing.StageIssue || held["reason"] != "dispute" || run["close_ready"] != false || run["close_refusal"] != reasonCustomerHeld || whole(readObject(t, run["counts"])[billRunHeld]) != 1 {
		t.Fatalf("held %v %v", held, run)
	}
	f.ok(t, "release", closingRun(f, f.as(AdminLogin), closingOpItemRelease, id, item(other, closing.StageIssue)), closing.ItemOpen, "")

	issued := coveredDraftFixture(t, f, "issued-document-1", "subject-candidate")
	closingDirect(t, f, func(c *closingHost) error {
		_, err := c.registry.Complete(SampleWorkspace, id, contract, closing.StageIssue, closing.Evidence{Kind: closing.EvidenceInternal, Reference: issued}, closing.Actor{ID: SampleAdmin, Kind: closing.KindHuman})
		return err
	})
	billRunWant(t, "invoiced and waived", f, period, billRunApproved, map[string]string{contract: billRunInvoiced, other: billRunWaived})

	p := closingRun(f, f.as(AdminLogin), billRunOpPropose, id, nil)
	f.ok(t, "propose", p, closingClosePending, "")
	run, _ = billRunWant(t, "a pending close keeps the rank status", f, period, billRunApproved, nil)
	if readObject(t, run["close"])["state"] != closingClosePending {
		t.Fatalf("pending close %v", run["close"])
	}
	f.ok(t, "approve close", closingRun(f, f.as(Admin2Login), billRunOpApprove, id, map[string]string{"digest": field(p, "digest")}), closingCloseClosed, "")
	run, rows = billRunWant(t, "closed", f, period, billRunClosed, map[string]string{contract: billRunInvoiced, other: billRunWaived})
	if whole(readObject(t, run["counts"])[billRunInvoiced]) != 1 || whole(run["customers"]) != 2 || run["close_ready"] != false || run["close_refusal"] != reasonRunClosed || billRunBlockers(rows[contract]) != "[]" {
		t.Fatalf("closed %v %v", run, rows[contract])
	}

	next := closingCycle(t, f, nextPeriod(period), contract)
	run, _ = billRunWant(t, "next month before late data", f, nextPeriod(period), billRunOpen, map[string]string{contract: billRunNotCalculated})
	if fmt.Sprint(run["blockers"]) != "[]" {
		t.Fatalf("blockers before late data %v", run["blockers"])
	}
	store := &f.s.chargeProducer.candidates
	store.mu.Lock()
	store.records[[2]string{SampleWorkspace, "late-candidate"}] = record
	store.mu.Unlock()
	run, rows = billRunWant(t, "late data after close", f, period, billRunClosed, map[string]string{contract: billRunInvoiced})
	if !strings.Contains(billRunBlockers(rows[contract]), blockerChangedAfterClose) || len(rows[contract]["candidates"].([]any)) != 2 {
		t.Fatalf("late row %v", rows[contract])
	}
	run, _ = billRunWant(t, "next month after late data", f, nextPeriod(period), billRunOpen, nil)
	blockers := run["blockers"].([]any)
	if len(blockers) != 1 || readObject(t, blockers[0])["code"] != blockerLateAfterClose || readObject(t, blockers[0])["period"] != period {
		t.Fatalf("next month blockers %v", blockers)
	}

	list := billRunGet(f, f.as(AdminLogin), "")
	runs := list.body["runs"].([]any)
	if list.status != 200 || len(runs) != 2 || readObject(t, runs[0])["cycle"] != next || readObject(t, runs[1])["status"] != billRunClosed || list.body["next"] != nil || list.body["amount_basis"] != billRunAmountRule {
		t.Fatalf("list %s", list.raw)
	}
}

func TestBillRunReadShowsReviewRejectionAndStaleCandidates(t *testing.T) {
	f, _, _, digest := chargeWorld(t)
	record := f.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "subject-candidate"}]
	v, err := decodeCandidate(record)
	if err != nil {
		t.Fatal(err)
	}
	contract, period := record.use.contract, v.Envelope.Input.Normalized.Binding.Period
	other := otherSampleContract(contract)
	closingCalendar(t, f)
	id := closingCycle(t, f, period, contract, other)
	billRunWant(t, "calculated", f, period, billRunOpen, map[string]string{contract: billRunCalculated})
	closingWaive(t, f, id, other)
	billRunWant(t, "calculated and waived", f, period, billRunCalculated, map[string]string{contract: billRunCalculated, other: billRunWaived})

	p := chargeRequest(f, f.as(Admin3Login), "charge-one", digest)
	f.ok(t, "request", p, approvals.StatePending, "")
	run, rows := billRunWant(t, "in review and waived", f, period, billRunInReview, map[string]string{contract: billRunInReview})
	candidate := readObject(t, rows[contract]["candidates"].([]any)[0])
	if whole(run["approvals_pending"]) != 1 || candidate["approval_state"] != billRunApprovalPending || candidate["approval"] != "charge-one" {
		t.Fatalf("pending %v %v", run, candidate)
	}
	f.ok(t, "reject", f.run(f.as(AdminLogin), "financial_charge.reject", "charge-one", map[string]string{"digest": field(p, "digest"), "reason": "other"}), approvals.StateRejected, "")
	_, rows = billRunWant(t, "rejected and waived", f, period, billRunCalculated, map[string]string{contract: billRunCalculated})
	candidate = readObject(t, rows[contract]["candidates"].([]any)[0])
	if billRunBlockers(rows[contract]) != "["+blockerApprovalRejected+"]" || candidate["rejected_request"] != true || candidate["approval_state"] != billRunApprovalNone {
		t.Fatalf("rejected %v", rows[contract])
	}

	q := chargeRequest(f, f.as(Admin3Login), "charge-two", digest)
	f.ok(t, "second request", q, approvals.StatePending, "")
	billRunWant(t, "a new request after a rejection", f, period, billRunInReview, map[string]string{contract: billRunInReview})
	f.ok(t, "policy revoked", policyMutate(f, f.as(Admin3Login), "revoke", record.use.policy, map[string]string{"digest": v.Envelope.Input.Normalized.Pricing.Digest}), pricingpolicy.Revoked, "")
	run, rows = billRunWant(t, "stale candidate with a pending request", f, period, billRunOpen, map[string]string{contract: billRunNotCalculated})
	if billRunBlockers(rows[contract]) != "["+blockerChangedAfterCalc+"]" || whole(run["approvals_pending"]) != 0 || fmt.Sprint(rows[contract]["charge"]) != "[]" || len(rows[contract]["candidates"].([]any)) != 0 {
		t.Fatalf("stale %v %v", rows[contract], run)
	}
	f.code(t, "the stale request cannot be approved", f.run(f.as(AdminLogin), "financial_charge.approve", "charge-two", map[string]string{"digest": field(q, "digest")}), 409, string(commands.EvidenceStale))
}

func TestBillRunReadMarksAnApprovalThatIsNoLongerCurrent(t *testing.T) {
	f, contract, period := approvedChargeWorld(t)
	closingCalendar(t, f)
	closingCycle(t, f, period, contract)
	billRunWant(t, "approved", f, period, billRunApproved, map[string]string{contract: billRunApproved})
	f.s.pricing.failed = true
	for _, path := range []string{"", "/" + period} {
		f.code(t, "a pricing outage "+path, billRunGet(f, f.as(AdminLogin), path), 503, string(commands.DependencyUnavailable))
	}
	f.s.pricing.failed = false
	billRunWant(t, "after the outage", f, period, billRunApproved, map[string]string{contract: billRunApproved})
	subjectPolicy(t, f, "subject-policy-3", "3", "attribution,input,mapping,result,rule")
	_, rows := billRunWant(t, "a new financial policy revision", f, period, billRunCalculated, map[string]string{contract: billRunCalculated})
	candidate := readObject(t, rows[contract]["candidates"].([]any)[0])
	if billRunBlockers(rows[contract]) != "["+blockerApprovalStale+"]" || candidate["approval_state"] != billRunApprovalNone || candidate["approval"] != nil {
		t.Fatalf("stale approval %v", rows[contract])
	}
}

func TestBillRunTotalsKeepHeldRowsAndSeparateWaivedRows(t *testing.T) {
	f, id := closeFlowWorld(t)
	run, rows := billRunWant(t, "before", f, closingPeriod, billRunOpen, nil)
	charged := ""
	for contract, row := range rows {
		if fmt.Sprint(row["charge"]) != "[]" {
			charged = contract
		}
	}
	if charged == "" || fmt.Sprint(run["charge"]) != fmt.Sprint(rows[charged]["charge"]) {
		t.Fatalf("a charged row %v", run)
	}
	hold := item(charged, closing.StageIssue)
	hold["reason"] = "dispute"
	f.ok(t, "hold", closingRun(f, f.as(AdminLogin), closingOpItemHold, id, hold), closing.ItemHeld, "")
	held, _ := billRunWant(t, "held stays billed", f, closingPeriod, billRunOpen, map[string]string{charged: billRunHeld})
	if fmt.Sprint(held["charge"], held["margin"]) != fmt.Sprint(run["charge"], run["margin"]) || fmt.Sprint(held["waived"]) != "[]" {
		t.Fatalf("held totals %v", held)
	}
	f.ok(t, "release", closingRun(f, f.as(AdminLogin), closingOpItemRelease, id, item(charged, closing.StageIssue)), closing.ItemOpen, "")
	closingWaive(t, f, id, charged)
	waived, rows := billRunWant(t, "waived leaves the totals", f, closingPeriod, billRunOpen, map[string]string{charged: billRunWaived})
	if fmt.Sprint(waived["charge"], waived["margin"]) != "[] []" || fmt.Sprint(waived["waived"]) != fmt.Sprint(run["charge"]) || fmt.Sprint(rows[charged]["charge"]) != fmt.Sprint(run["charge"]) {
		t.Fatalf("waived totals %v", waived)
	}
}

func TestBillRunReadsAreSessionBoundAndRefuseOthers(t *testing.T) {
	f, id := closeFlowWorld(t)
	a1 := f.as(AdminLogin)
	closingOtherCycle(t, f, "bill-run-2026-11", "other-workspace-digest")
	if got := billRunGet(f, a1, ""); got.status != 200 || len(got.body["runs"].([]any)) != 1 || strings.Contains(got.raw, "bill-run-2026-11") {
		t.Fatalf("list %s", got.raw)
	}
	run := billRunRun(t, billRunGet(f, a1, "/"+closingPeriod))
	if run["cycle"] != id || whole(run["customers"]) != 2 {
		t.Fatalf("run %v", run)
	}
	foreign := billRunGet(f, a1, "/2026-11")
	missing := billRunGet(f, a1, "/2026-12")
	closingMissing := closingGet(f, a1, "/cycles/bill-run-2026-12")
	for _, got := range []reply{foreign, missing, billRunGet(f, a1, "/2026-13"), billRunGet(f, a1, "/bad%20id"), closingMissing} {
		if got.status != 404 || got.body["code"] != string(commands.UnsupportedCommand) || fmt.Sprint(got.body["fields"], got.body["next_action"]) != fmt.Sprint(missing.body["fields"], missing.body["next_action"]) ||
			strings.Contains(got.raw, "other-workspace-digest") {
			t.Fatalf("not found answers differ: %s", got.raw)
		}
	}
	for _, path := range []string{"", "/" + closingPeriod} {
		f.code(t, "unauthenticated "+path, f.do("GET", "/api/v1/bill-runs"+path, "", nil), 401, string(commands.Unauthenticated))
		f.code(t, "csrf "+path, f.do("GET", "/api/v1/bill-runs"+path, "", func(r *http.Request) { r.AddCookie(a1.cookie) }), 403, CodeCSRF)
		if got := billRunGet(f, f.as(MemberLogin), path); got.status != 401 && got.status != 403 || got.body["code"] != string(commands.Unauthenticated) && got.body["code"] != string(commands.PermissionDenied) {
			t.Fatalf("member %s", got.raw)
		}
		if got := billRunGet(f, f.as(Admin3Login), path); got.status != 200 {
			t.Fatalf("administrator %s", got.raw)
		}
		for _, query := range []string{"?x=1", "?after=nope", "?after=", "?after=a&after=b"} {
			f.code(t, "query "+path+query, billRunGet(f, a1, path+query), 422, string(commands.InvalidRequest))
		}
	}
	f.must(f.s.admin.RevokeGrant("installation-"+SampleAdmin3, 1))
	for _, path := range []string{"", "/" + closingPeriod} {
		f.code(t, "revoked "+path, billRunGet(f, f.as(Admin3Login), path), 403, string(commands.PermissionDenied))
	}
	f.s.closing.failed = true
	f.code(t, "failed journal", billRunGet(f, a1, ""), 503, string(commands.DependencyUnavailable))
	f.s.closing.failed = false
	held := f.s.closing
	f.s.closing = nil
	f.code(t, "no host", billRunGet(f, a1, "/"+closingPeriod), 503, string(commands.DependencyUnavailable))
	f.s.closing = held
}

func TestBillRunReadsArePagedWithWholeRunTotals(t *testing.T) {
	f := setup(t, SeedSample).ready()
	a1 := f.as(AdminLogin)
	targets := []string{}
	for index := range billRunRowPage + 20 {
		targets = append(targets, fmt.Sprintf("c-%03d", index))
	}
	closingDirect(t, f, func(c *closingHost) error {
		opener := closing.Actor{ID: SampleAdmin, Kind: closing.KindHuman}
		cal := closing.Calendar{ID: "cal-1", Zone: "UTC", Close: 60, Covers: closing.Range{From: "2000-01-01", To: "2030-12-31"}}
		if _, err := c.registry.ProposeCalendar(SampleWorkspace, cal, opener); err != nil {
			return err
		}
		if _, err := c.registry.ApproveCalendar(SampleWorkspace, "cal-1", 1, closing.Actor{ID: SampleAdmin2, Kind: closing.KindHuman}); err != nil {
			return err
		}
		for index := range billRunListPage + 3 {
			period := fmt.Sprintf("%04d-%02d", 2000+index/12, index%12+1)
			if _, err := c.registry.OpenCycle(SampleWorkspace, closing.Cycle{ID: closingCyclePrefix + period, Period: period, Calendar: "cal-1", Revision: 1,
				Stages: []closing.StageSpec{{Stage: closing.StageApprove, Rule: closing.Rule{Days: 3}, Basis: closing.BasisInternal}}}, opener); err != nil {
				return err
			}
		}
		_, err := c.registry.AddTargets(SampleWorkspace, "bill-run-2000-01", closing.Addition{Targets: targets, Reason: "monthly"}, opener)
		return err
	})
	first := billRunGet(f, a1, "")
	runs := first.body["runs"].([]any)
	if first.status != 200 || len(runs) != billRunListPage || readObject(t, runs[0])["period"] != "2002-03" || first.body["next"] != readObject(t, runs[billRunListPage-1])["period"] {
		t.Fatalf("first page %d %v", first.status, first.body["next"])
	}
	empty := readObject(t, runs[0])
	if empty["status"] != billRunOpen || fmt.Sprint(empty["blockers"]) != "[map[code:"+blockerNoCustomers+"]]" || empty["close_refusal"] != reasonNoCustomers {
		t.Fatalf("an empty run %v", empty)
	}
	second := billRunGet(f, a1, "?after="+fmt.Sprint(first.body["next"]))
	if runs := second.body["runs"].([]any); second.status != 200 || len(runs) != 3 || readObject(t, runs[2])["period"] != "2000-01" || second.body["next"] != nil {
		t.Fatalf("second page %s", second.raw)
	}
	detail := billRunGet(f, a1, "/2000-01")
	run := billRunRun(t, detail)
	if len(detail.body["rows"].([]any)) != billRunRowPage || detail.body["next"] != "c-099" || whole(run["customers"]) != billRunRowPage+20 || whole(readObject(t, run["counts"])[billRunNotCalculated]) != billRunRowPage+20 {
		t.Fatalf("detail page %v %v", detail.body["next"], run)
	}
	rest := billRunGet(f, a1, "/2000-01?after=c-099")
	if rows := rest.body["rows"].([]any); rest.status != 200 || len(rows) != 20 || rest.body["next"] != nil || readObject(t, rows[0])["contract"] != "c-100" || fmt.Sprint(rest.body["run"]) != fmt.Sprint(detail.body["run"]) {
		t.Fatalf("detail rest %s", rest.raw)
	}
}

func TestBillRunReadsArePinnedInTheDocument(t *testing.T) {
	f := setup(t, SeedSample).ready()
	doc, err := f.s.Document()
	f.must(err)
	var listed map[string]any
	f.must(json.Unmarshal(doc, &listed))
	want := map[string]string{"/bill-runs": "bill_runs.list", "/bill-runs/{period}": "bill_runs.detail"}
	if len(billRunReadPaths()) != len(want) {
		t.Fatal("paths")
	}
	for path, operation := range want {
		entry, ok := listed["x-reads"].(map[string]any)[path].(map[string]any)
		if !ok {
			t.Fatalf("%s is not in x-reads", path)
		}
		get := entry["get"].(map[string]any)
		if get["operationId"] != operation || fmt.Sprint(get["x-admission"]) != fmt.Sprint([]any{string(gate.OperateClosing), string(gate.ApproveClosing), string(gate.AdministerInstallation)}) ||
			get["x-session"] != true || get["x-csrf"] != true || !strings.Contains(get["x-scope"].(string), "same 404 body") || !strings.Contains(get["x-row-status"].(string), "first match wins") ||
			!strings.Contains(get["x-money"].(string), billRunMarginAbsent) || !strings.Contains(get["x-cost-rule"].(string), "did not sell") || len(get["responses"].(map[string]any)) != 6 {
			t.Errorf("%s: %v", path, get)
		}
	}
}
