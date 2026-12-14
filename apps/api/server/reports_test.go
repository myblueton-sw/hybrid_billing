package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
)

func reportGet(f world, a actor, query string) reply {
	return pricingGet(f, a, reportPath+"?"+query)
}

func reportOK(t *testing.T, label string, got reply) map[string]any {
	t.Helper()
	if got.status != 200 {
		t.Fatalf("%s: %s", label, got.raw)
	}
	return got.body
}

func reportMonth(t *testing.T, body map[string]any, period string) map[string]any {
	t.Helper()
	for _, m := range body["months"].([]any) {
		if month := readObject(t, m); month["period"] == period {
			return month
		}
	}
	t.Fatalf("no month %s", period)
	return nil
}

func reportTotals(t *testing.T, body map[string]any, basis string) map[string]any {
	t.Helper()
	return readObject(t, readObject(t, body["totals"])[basis])
}

func reportComparable(t *testing.T, got reply) string {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal([]byte(got.raw), &body); err != nil {
		t.Fatal(err)
	}
	delete(body, "as_of")
	delete(body, "request_id")
	text, _ := json.Marshal(body)
	return string(text)
}

func TestReportKeepsFinalAndProvisionalApartAndMatchesTheBillRun(t *testing.T) {
	f, contract, period := approvedChargeWorld(t)
	other := otherSampleContract(contract)
	closingCalendar(t, f)
	id := closingCycle(t, f, period, contract, other)
	a1 := f.as(AdminLogin)
	from := billRunPrior(period)
	query := "from=" + from + "&to=" + period + "&by=month"

	open := reportOK(t, "provisional", reportGet(f, a1, query))
	if m := reportMonth(t, open, from); m["state"] != reportNoBillRun || m["customers"] != nil {
		t.Fatalf("no bill run %v", m)
	}
	month := reportMonth(t, open, period)
	run := billRunRun(t, billRunGet(f, a1, "/"+period))
	provisional := reportTotals(t, open, reportProvisional)
	margin := readObject(t, provisional["margin"].([]any)[0])
	bill := readObject(t, run["margin"].([]any)[0])
	if month["state"] != reportProvisional || whole(month["customers"]) != 1 || whole(month["waived_customers"]) != 0 || fmt.Sprint(month["waived_live"]) != "[]" ||
		margin["charge"] != bill["charge"] || margin["cost"] != bill["cost"] || margin["margin"] != bill["margin"] || margin["margin_percent"] != bill["margin_percent"] ||
		margin["kind"] != reportKindSale || margin["path"] != reportPathResale || whole(reportTotals(t, open, reportFinal)["candidates"]) != 0 {
		t.Fatalf("provisional %v %v %v", month, margin, bill)
	}
	billed := readObject(t, provisional["billed"].([]any)[0])
	if billed["currency"] != "USD" || billed["not_converted"] != bill["charge"] || fmt.Sprint(provisional["fx"]) != "[]" {
		t.Fatalf("billed %v", provisional)
	}
	rows := open["rows"].([]any)
	if len(rows) != 1 || readObject(t, rows[0])["month"] != period || readObject(t, rows[0])["basis"] != reportProvisional {
		t.Fatalf("rows %v", rows)
	}

	closingWaive(t, f, id, other)
	waived := reportMonth(t, reportOK(t, "waived", reportGet(f, a1, query)), period)
	if whole(waived["waived_customers"]) != 1 {
		t.Fatalf("waived %v", waived)
	}
	complete := item(contract, closing.StageApprove)
	complete["approval"] = "charge-one"
	f.ok(t, "complete", closingRun(f, a1, closingOpItemComplete, id, complete), closing.ItemDone, "")
	p := closingRun(f, a1, billRunOpPropose, id, nil)
	f.ok(t, "propose", p, closingClosePending, "")
	if m := reportMonth(t, reportOK(t, "pending", reportGet(f, a1, query)), period); m["state"] != reportProvisional {
		t.Fatalf("a pending close stays provisional %v", m)
	}
	f.ok(t, "approve close", closingRun(f, f.as(Admin2Login), billRunOpApprove, id, map[string]string{"digest": field(p, "digest")}), closingCloseClosed, "")

	closed := reportOK(t, "final", reportGet(f, a1, query))
	final := reportMonth(t, closed, period)
	finalTotals := reportTotals(t, closed, reportFinal)
	if final["state"] != reportFinal || whole(final["waived_customers"]) != 1 || final["waived_live"] != nil || fmt.Sprint(finalTotals["margin"]) != fmt.Sprint(provisional["margin"]) ||
		whole(reportTotals(t, closed, reportProvisional)["candidates"]) != 0 {
		t.Fatalf("final %v %v", final, finalTotals)
	}

	record := f.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "subject-candidate"}]
	store := &f.s.chargeProducer.candidates
	store.mu.Lock()
	store.records[[2]string{SampleWorkspace, "late-candidate"}] = record
	store.mu.Unlock()
	if _, rows := billRunWant(t, "late", f, period, billRunClosed, nil); !strings.Contains(billRunBlockers(rows[contract]), blockerChangedAfterClose) {
		t.Fatalf("the bill run shows the change %v", rows[contract])
	}
	after := reportOK(t, "frozen", reportGet(f, a1, query))
	if fmt.Sprint(reportTotals(t, after, reportFinal)) != fmt.Sprint(finalTotals) {
		t.Fatalf("a final month changed after close %v", reportTotals(t, after, reportFinal))
	}

	meta := f.s.contracts.get(SampleWorkspace, contract)
	before := meta.profile
	if _, err := f.s.orgs.PutBillingProfile(organizations.BillingProfile{ID: "profile-north-cb", WorkspaceID: SampleWorkspace, IssuerID: "sample-unit-north-ops", BuyerID: "sample-unit-north-data",
		Currency: "USD", Path: organizations.InternalChargeback, State: organizations.Active}, 0); err != nil {
		t.Fatal(err)
	}
	meta.profile = "profile-north-cb"
	if got := reportOK(t, "path change", reportGet(f, a1, query)); fmt.Sprint(reportTotals(t, got, reportFinal)) != fmt.Sprint(finalTotals) {
		t.Fatalf("a chargeback profile revision after close changed the final month %v", reportTotals(t, got, reportFinal))
	}
	meta.profile = before

	changed := record
	changed.digest = strings.Repeat("f", 64)
	store.mu.Lock()
	store.records[[2]string{SampleWorkspace, "subject-candidate"}] = changed
	store.mu.Unlock()
	if m := reportMonth(t, reportOK(t, "other digest", reportGet(f, a1, query)), period); m["state"] != reportUnavailable || m["reason"] != reportNotRetained {
		t.Fatalf("a held record with another digest %v", m)
	}
	store.mu.Lock()
	store.records[[2]string{SampleWorkspace, "subject-candidate"}] = record
	store.mu.Unlock()

	c := f.s.closing.closes[[2]string{SampleWorkspace, id}]
	digest := c.Digest
	c.Digest = strings.Repeat("0", 64)
	tampered := reportOK(t, "tampered", reportGet(f, a1, query))
	if m := reportMonth(t, tampered, period); m["state"] != reportUnavailable || m["reason"] != reportCloseMismatch || whole(reportTotals(t, tampered, reportFinal)["candidates"]) != 0 {
		t.Fatalf("close digest %v", m)
	}
	c.Digest = digest

	two := c.Customers
	extended := append([]billRunCustomer(nil), two...)
	for index := range extended {
		if extended[index].State != closingCustomerWaived {
			refs := append([]billRunCandidate(nil), extended[index].Candidates...)
			extra := refs[0]
			extra.Candidate = "late-candidate"
			extended[index].Candidates = append(refs, extra)
		}
	}
	c.Customers, c.Digest = extended, billRunDigest(extended)
	if got := reportOK(t, "two refs", reportGet(f, a1, query)); whole(reportTotals(t, got, reportFinal)["candidates"]) != 2 {
		t.Fatalf("two refs %v", reportTotals(t, got, reportFinal))
	}
	store.mu.Lock()
	delete(store.records, [2]string{SampleWorkspace, "late-candidate"})
	store.mu.Unlock()
	if got := reportOK(t, "one of two missing", reportGet(f, a1, query)); reportMonth(t, got, period)["reason"] != reportNotRetained || whole(reportTotals(t, got, reportFinal)["candidates"]) != 0 {
		t.Fatalf("a month missing one of two refs is partly summed %v", reportTotals(t, got, reportFinal))
	}
	c.Customers, c.Digest = two, digest

	store.mu.Lock()
	delete(store.records, [2]string{SampleWorkspace, "subject-candidate"})
	store.mu.Unlock()
	gone := reportOK(t, "not retained", reportGet(f, a1, query))
	if m := reportMonth(t, gone, period); m["state"] != reportUnavailable || m["reason"] != reportNotRetained || m["customers"] != nil || len(gone["rows"].([]any)) != 0 {
		t.Fatalf("not retained %v %v", m, gone["rows"])
	}
}

func TestReportFiltersAndRefusalsRevealNothing(t *testing.T) {
	f, _ := closeFlowWorld(t)
	a1 := f.as(AdminLogin)
	closingOtherCycle(t, f, "bill-run-2026-11", "other-workspace-digest")
	base := "from=2026-09&to=2026-11&by="
	for _, by := range []string{reportByMonth, reportByCustomer, reportByProvider} {
		body := reportOK(t, by, reportGet(f, a1, base+by))
		if len(body["months"].([]any)) != 3 || reportMonth(t, body, "2026-11")["state"] != reportNoBillRun || reportMonth(t, body, closingPeriod)["state"] != reportProvisional {
			t.Fatalf("%s months %v", by, body["months"])
		}
		if strings.Contains(fmt.Sprint(body), "other-workspace") {
			t.Fatalf("another workspace leaked %v", body)
		}
	}
	customers := reportOK(t, "customers", reportGet(f, a1, base+reportByCustomer))
	for _, row := range customers["rows"].([]any) {
		if r := readObject(t, row); r["customer_name"] == nil || r["customer"] == nil {
			t.Fatalf("customer row %v", r)
		}
	}
	providers := reportOK(t, "providers", reportGet(f, a1, base+reportByProvider))
	if rows := providers["rows"].([]any); len(rows) == 0 || readObject(t, rows[0])["provider_recorded"] != true {
		t.Fatalf("provider rows %v", rows)
	}
	provider := readObject(t, providers["rows"].([]any)[0])["provider"].(string)
	only := reportOK(t, "one provider", reportGet(f, a1, base+reportByMonth+"&provider="+provider))
	if m := reportMonth(t, only, closingPeriod); m["waived_customers"] != nil || m["waived_live"] != nil || whole(m["customers"]) == 0 {
		t.Fatalf("a provider filter omits waived counts %v", m)
	}
	if named := reportOK(t, "named none", reportGet(f, a1, base+reportByProvider+"&provider=none")); len(named["rows"].([]any)) != 0 {
		t.Fatalf("a provider named none is an ordinary ID %v", named["rows"])
	}
	if none := reportOK(t, "none", reportGet(f, a1, base+reportByProvider+"&provider="+reportProviderNone)); len(none["rows"].([]any)) != 0 {
		t.Fatalf("no candidate lacks a provider %v", none["rows"])
	}
	foreign := reportGet(f, a1, base+reportByCustomer+"&customer=other-customer")
	missing := reportGet(f, a1, base+reportByCustomer+"&customer=nobody")
	if foreign.status != 200 || reportComparable(t, foreign) != reportComparable(t, missing) || len(foreign.body["rows"].([]any)) != 0 || reportMonth(t, foreign.body, closingPeriod)["customers"] != nil {
		t.Fatalf("foreign and unknown filters differ\n%s\n%s", foreign.raw, missing.raw)
	}

	for _, q := range []string{"", "from=2026-09&to=2026-11", "from=2026-09&by=month", "to=2026-11&by=month", "from=&to=2026-11&by=month", "from=2026-9&to=2026-11&by=month",
		"from=2026-11&to=2026-09&by=month", "from=2025-11&to=2026-11&by=month", "from=2026-09&to=2026-11&by=year", "from=2026-09&to=2026-11&by=month&by=month",
		"from=2026-09&to=2026-11&by=month&x=1", "from=2026-09&to=2026-11&by=month&after=!!", "from=2026-09&to=2026-11&by=month&provider=a~none", "from=2026-09&to=2026-11&by=month&customer=bad%20id",
		"from=2026-09&to=2026-11&by=month&after=" + reportCursorText(reportCursor{by: reportByCustomer, basis: reportFinal, key: "a", id: "a"})} {
		f.code(t, "query "+q, reportGet(f, a1, q), 422, string(commands.InvalidRequest))
	}
	if got := reportGet(f, a1, "from=2025-12&to=2026-11&by=month"); got.status != 200 || len(got.body["months"].([]any)) != reportMonths {
		t.Fatalf("twelve months %s", got.raw)
	}
	f.code(t, "unauthenticated before the query", f.do("GET", "/api/v1"+reportPath+"?x=1", "", nil), 401, string(commands.Unauthenticated))
	f.code(t, "csrf before the query", f.do("GET", "/api/v1"+reportPath+"?x=1", "", func(r *http.Request) { r.AddCookie(a1.cookie) }), 403, CodeCSRF)
	if got := reportGet(f, f.as(MemberLogin), "x=1"); got.status != 401 && got.status != 403 || got.body["code"] != string(commands.Unauthenticated) && got.body["code"] != string(commands.PermissionDenied) {
		t.Fatalf("a member is refused before the query %s", got.raw)
	}
	f.s.closing.failed = true
	f.code(t, "the query before the journal", reportGet(f, a1, "x=1"), 422, string(commands.InvalidRequest))
	f.code(t, "failed journal", reportGet(f, a1, base+reportByMonth), 503, string(commands.DependencyUnavailable))
	f.s.closing.failed = false
	f.must(f.s.admin.RevokeGrant("installation-"+SampleAdmin3, 1))
	f.code(t, "revoked", reportGet(f, f.as(Admin3Login), base+reportByMonth), 403, string(commands.PermissionDenied))
}

func TestReportCountsARealConvertedCharge(t *testing.T) {
	v := fxV10World(t, "1350")
	v.release(t, "snap-dec")
	candidate := v.captured(t, "c-dec")
	parts, reason := reportFXCheck(candidate)
	if reason != "" || parts.billed.String() != candidate.Envelope.FXResult.Total {
		t.Fatalf("a recorded conversion fails the checks: %s %+v", reason, parts)
	}
	closingCalendar(t, v.world)
	closingCycle(t, v.world, "2026-12", "sample-contract-01")
	body := reportOK(t, "fx", reportGet(v.world, v.as(AdminLogin), "from=2026-12&to=2026-12&by=provider"))
	totals := reportTotals(t, body, reportProvisional)
	pairs := totals["fx"].([]any)
	if len(pairs) != 1 {
		t.Fatalf("pairs %v", totals)
	}
	pair := readObject(t, pairs[0])
	if pair["source_currency"] != "USD" || pair["currency"] != "KRW" || pair["billed"] != "20250" || pair["source_total"] != "15" || pair["absent_reason"] != nil || fmt.Sprint(pair["snapshots"]) != "[snap-dec]" {
		t.Fatalf("pair %v", pair)
	}
	billed := readObject(t, totals["billed"].([]any)[0])
	if billed["currency"] != "KRW" || billed["converted"] != "20250" || billed["total"] != "20250" {
		t.Fatalf("billed %v", billed)
	}
	margin := readObject(t, totals["margin"].([]any)[0])
	if margin["currency"] != "USD" || margin["charge"] != "15" {
		t.Fatalf("margin stays in the source currency %v", margin)
	}
}

func TestReportReadIsPinnedInTheDocument(t *testing.T) {
	f := setup(t, SeedSample).ready()
	doc, err := f.s.Document()
	f.must(err)
	var listed map[string]any
	f.must(json.Unmarshal(doc, &listed))
	entry, ok := listed["x-reads"].(map[string]any)[reportPath].(map[string]any)
	if !ok {
		t.Fatal("the report is not in x-reads")
	}
	get := entry["get"].(map[string]any)
	if get["operationId"] != "reports.margin" || fmt.Sprint(get["x-admission"]) != fmt.Sprint([]any{string(gate.OperateClosing), string(gate.ApproveClosing), string(gate.AdministerInstallation)}) ||
		get["x-session"] != true || get["x-csrf"] != true || len(get["parameters"].([]any)) != 6 || len(get["responses"].(map[string]any)) != 5 {
		t.Fatalf("entry %v", get)
	}
	for member, want := range map[string]string{"x-money": "whole billed entry", "x-fx": "never added again", "x-months": "never partly summed", "x-scope": "same body", "x-detail-bounds": "strictly after", "x-query": reportProviderNone, "x-cost-rule": "did not sell"} {
		if text, _ := get[member].(string); !strings.Contains(text, want) {
			t.Errorf("%s lacks %q: %v", member, want, get[member])
		}
	}
}

func TestReportProvisionalWaivedMatchesTheBillRun(t *testing.T) {
	f, id := closeFlowWorld(t)
	a1 := f.as(AdminLogin)
	_, rows := billRunWant(t, "before", f, closingPeriod, billRunOpen, nil)
	charged := ""
	for contract, row := range rows {
		if fmt.Sprint(row["charge"]) != "[]" {
			charged = contract
		}
	}
	query := "from=" + closingPeriod + "&to=" + closingPeriod + "&by=customer"
	closingWaive(t, f, id, charged)
	run, _ := billRunWant(t, "waived", f, closingPeriod, billRunOpen, map[string]string{charged: billRunWaived})
	body := reportOK(t, "waived", reportGet(f, a1, query))
	month := reportMonth(t, body, closingPeriod)
	if whole(month["waived_customers"]) != 1 || fmt.Sprint(month["waived_live"]) != fmt.Sprint(run["waived"]) || fmt.Sprint(month["waived_live"]) == "[]" ||
		whole(reportTotals(t, body, reportProvisional)["candidates"]) != 0 {
		t.Fatalf("waived %v, bill run %v", month, run["waived"])
	}
	hold := item(charged, closing.StageIssue)
	hold["reason"] = "dispute"
	f.ok(t, "hold", closingRun(f, a1, closingOpItemHold, id, hold), closing.ItemHeld, "")
	run, _ = billRunWant(t, "held and waived", f, closingPeriod, billRunOpen, map[string]string{charged: billRunHeld})
	body = reportOK(t, "held and waived", reportGet(f, a1, query))
	month = reportMonth(t, body, closingPeriod)
	totals := reportTotals(t, body, reportProvisional)
	if whole(month["waived_customers"]) != 0 || fmt.Sprint(month["waived_live"]) != fmt.Sprint(run["waived"]) || fmt.Sprint(run["waived"]) != "[]" ||
		fmt.Sprint(totals["margin"]) == "[]" {
		t.Fatalf("held first: %v %v, bill run %v", month, totals, run)
	}
	margin, bill := readObject(t, totals["margin"].([]any)[0]), readObject(t, run["margin"].([]any)[0])
	charge := readObject(t, run["charge"].([]any)[0])
	if margin["charge"] != bill["charge"] || margin["charge"] != charge["amount"] || margin["cost"] != bill["cost"] || margin["margin"] != bill["margin"] {
		t.Fatalf("held row figures %v, bill run %v", margin, run)
	}
}
