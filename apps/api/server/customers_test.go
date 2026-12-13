package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
)

func customersGet(f world, login, path string) reply {
	return pricingGet(f, f.as(login), "/customers"+path)
}

func sessionRead(f world, login string) reply {
	a := f.as(login)
	return f.do("GET", "/api/v1/session", "", func(r *http.Request) {
		r.Header.Set(clientHeader, ConsoleClient)
		r.AddCookie(a.cookie)
	})
}

func customerIDs(t *testing.T, got reply) []string {
	t.Helper()
	if got.status != 200 {
		t.Fatalf("customer list %s", got.raw)
	}
	out := []string{}
	for _, row := range got.body["customers"].([]any) {
		out = append(out, readObject(t, row)["id"].(string))
	}
	return out
}

func customerRow(t *testing.T, got reply, id string) map[string]any {
	t.Helper()
	if got.status != 200 {
		t.Fatalf("customer list %s", got.raw)
	}
	for _, row := range got.body["customers"].([]any) {
		if m := readObject(t, row); m["id"] == id {
			return m
		}
	}
	t.Fatalf("no row %s in %s", id, got.raw)
	return nil
}

func setWorkspaceProfile(t *testing.T, f world, ws string, profile organizations.OperatingProfile) {
	t.Helper()
	_, version, err := f.s.orgs.Workspace(ws)
	if err != nil {
		version = 0
	}
	if _, err := f.s.orgs.PutWorkspace(organizations.Workspace{ID: ws, Profile: profile, State: organizations.Active}, version); err != nil {
		t.Fatal(err)
	}
}

func otherCustomerWorkspace(t *testing.T, f world, period string) {
	t.Helper()
	setWorkspaceProfile(t, f, closingReadOther, organizations.ProfileGroup)
	for _, p := range []organizations.Party{
		{ID: "theirs-le", WorkspaceID: closingReadOther, Kind: organizations.LegalEntity, State: organizations.Active},
		{ID: "theirs-unit", WorkspaceID: closingReadOther, Kind: organizations.InternalUnit, ParentID: "theirs-le", State: organizations.Active},
	} {
		if _, err := f.s.orgs.PutParty(p, 0); err != nil {
			t.Fatal(err)
		}
	}
	f.s.contracts.byKey[planKey(closingReadOther, "theirs-contract")] = &contractMeta{workspace: closingReadOther, id: "theirs-contract", name: "theirs", profile: "theirs-profile"}
	closingOtherCycle(t, f, closingCyclePrefix+period, "theirs-digest")
}

func TestSessionCarriesTheWorkspaceProfileFromTheRegistry(t *testing.T) {
	f := setup(t, SeedSample).ready()
	a := AdminLogin
	got := sessionRead(f, a)
	if got.status != 200 || got.body["workspace_profile"] != "msp" || got.body["workspace"] != SampleWorkspace || got.body["csrf_token"] == nil {
		t.Fatalf("session %s", got.raw)
	}
	setWorkspaceProfile(t, f, closingReadOther, organizations.ProfileGroup)
	if got := sessionRead(f, a); got.body["workspace_profile"] != "msp" {
		t.Fatalf("another workspace's profile reached the session %s", got.raw)
	}
	closingCalendar(t, f)
	closingCycle(t, f, "2026-11")
	closingCycle(t, f, "2026-10")
	if got := customersGet(f, a, ""); got.body["period"] != "2026-10" || got.body["period_source"] != settlementFromOpenRun || readObject(t, got.body["run"])["cycle"] != closingCyclePrefix+"2026-10" {
		t.Fatalf("the oldest open run is the default period %s", got.raw)
	}
	if got := customersGet(f, a, "/sample-le-north?period=2026-11"); got.body["period"] != "2026-11" || got.body["period_source"] != settlementFromQuery {
		t.Fatalf("query period %s", got.raw)
	}
	setWorkspaceProfile(t, f, SampleWorkspace, organizations.ProfileSingleEnterprise)
	if got := sessionRead(f, a); got.body["workspace_profile"] != "single_enterprise" {
		t.Fatalf("changed profile %s", got.raw)
	}
	f.s.fault = func(step string) bool { return step == "organizations" }
	got = sessionRead(f, a)
	if value, present := got.body["workspace_profile"]; got.status != 200 || !present || value != nil {
		t.Fatalf("an unreadable profile is null %s", got.raw)
	}
	f.s.fault = nil
	if f.s.workspaceProfile("never-workspace") != nil || f.s.workspaceProfile(closingReadOther) == nil || *f.s.workspaceProfile(closingReadOther) != "group" {
		t.Fatal("profile lookup")
	}
}

func TestCustomerReadsStayInsideTheSessionWorkspace(t *testing.T) {
	f, contract, period := approvedChargeWorld(t)
	closingCalendar(t, f)
	closingCycle(t, f, period, contract, otherSampleContract(contract))
	otherCustomerWorkspace(t, f, period)
	a := AdminLogin
	for _, path := range []string{"", "?type=all", "?type=group_entity", "?type=internal_unit", "?q=theirs&type=all", "?period=" + period} {
		got := customersGet(f, a, path)
		if got.status != 200 || strings.Contains(got.raw, "theirs") || got.body["profile"] != "msp" {
			t.Fatalf("list %s: %s", path, got.raw)
		}
	}
	if ids := customerIDs(t, customersGet(f, a, "?type=all")); len(ids) != 6 {
		t.Fatalf("all parties of the session workspace %v", ids)
	}
	theirs, missing := customersGet(f, a, "/theirs-le"), customersGet(f, a, "/never-customer")
	for _, got := range []reply{theirs, customersGet(f, a, "/theirs-unit"), customersGet(f, a, "/theirs-le?period="+period), customersGet(f, a, "/bad%20id"), missing} {
		if got.status != 404 || got.body["code"] != string(commands.UnsupportedCommand) || refusalBody(got) != refusalBody(missing) || strings.Contains(got.raw, "theirs") {
			t.Fatalf("not found answers differ: %s", got.raw)
		}
	}
	detail := customersGet(f, a, "/sample-le-north")
	if detail.status != 200 || strings.Contains(detail.raw, "theirs") || detail.body["profile"] != "msp" {
		t.Fatalf("detail %s", detail.raw)
	}
	if got := sessionRead(f, a); got.body["workspace_profile"] != "msp" {
		t.Fatalf("session %s", got.raw)
	}
}

func TestCustomerMoneyIsTheBillRunMoneyForTheSameCustomerAndPeriod(t *testing.T) {
	f, contract, period := approvedChargeWorld(t)
	other := otherSampleContract(contract)
	closingCalendar(t, f)
	closingCycle(t, f, period, contract, other)
	a := AdminLogin
	_, rows := billRunWant(t, "bill run", f, period, billRunOpen, map[string]string{contract: billRunApproved, other: billRunNotCalculated})
	customer, otherCustomer := rows[contract]["customer"].(string), rows[other]["customer"].(string)
	list := customersGet(f, a, "")
	if list.body["period"] != period || list.body["period_source"] != settlementFromOpenRun || fmt.Sprint(list.body["run"]) != fmt.Sprint(map[string]any{"cycle": closingCyclePrefix + period, "status": billRunOpen}) {
		t.Fatalf("list header %s", list.raw)
	}
	row := customerRow(t, list, customer)
	if fmt.Sprint(row["charge"]) != fmt.Sprint(rows[contract]["charge"]) || row["status"] != billRunApproved || row["change_absent"] != absentNoPreviousRun {
		t.Fatalf("list money %v, bill run %v", row, rows[contract]["charge"])
	}
	if next := readObject(t, row["next_action"]); next["code"] != nextRecordApproval || readObject(t, next["target"])["id"] != contract {
		t.Fatalf("next action %v", next)
	}
	south := customerRow(t, list, otherCustomer)
	if south["charge"] != nil || south["charge_absent"] != absentNotCalculated || south["status"] != billRunNotCalculated || readObject(t, south["next_action"])["code"] != nextCalculate {
		t.Fatalf("an uncalculated customer is never zero %v", south)
	}
	accounts := readObject(t, row["accounts"])
	if whole(accounts["charged"]) != 1 || whole(accounts["total"]) < 1 || accounts["truncated"] != false {
		t.Fatalf("accounts %v", accounts)
	}
	detail := customersGet(f, a, "/"+customer)
	summary := readObject(t, detail.body["summary"])
	margins := []any{}
	for _, m := range summary["margin"].([]any) {
		kept := map[string]any{}
		for key, value := range readObject(t, m) {
			if !strings.HasPrefix(key, "previous_") && !strings.HasSuffix(key, "_change") {
				kept[key] = value
			}
		}
		margins = append(margins, kept)
	}
	if fmt.Sprint(summary["charge"]) != fmt.Sprint(rows[contract]["charge"]) || fmt.Sprint(margins) != fmt.Sprint(rows[contract]["margin"]) || summary["status"] != billRunApproved {
		t.Fatalf("summary %v, bill run %v %v", summary, rows[contract]["charge"], rows[contract]["margin"])
	}
	charges := readObject(t, detail.body["charges"])
	month := readObject(t, charges["rows"].([]any)[0])
	if len(charges["rows"].([]any)) != 1 || month["period"] != period || fmt.Sprint(month["charge"]) != fmt.Sprint(rows[contract]["charge"]) || fmt.Sprint(month["margin"]) != fmt.Sprint(rows[contract]["margin"]) || month["status"] != billRunApproved {
		t.Fatalf("charges %v", charges)
	}
	approvalRows := detail.body["approvals"].([]any)
	if len(approvalRows) != 1 || readObject(t, approvalRows[0])["id"] != "charge-one" || fmt.Sprint(readObject(t, approvalRows[0])["amount"]) != fmt.Sprint(rows[contract]["charge"]) {
		t.Fatalf("approvals %v", approvalRows)
	}
	if got := customersGet(f, a, "/"+otherCustomer); fmt.Sprint(got.body["approvals"]) != "[]" {
		t.Fatalf("another customer's approvals %s", got.raw)
	}
	if invoices := readObject(t, detail.body["invoices"]); invoices["state"] != customerUnavailable || readObject(t, detail.body["inquiries"])["state"] != customerUnavailable {
		t.Fatalf("unwired sections %s", detail.raw)
	}
}

func TestCustomerChangeIsExactAgainstThePreviousPeriod(t *testing.T) {
	period := func(name string, exists bool, figures ...billRunFigure) customerPeriodRows {
		p := customerPeriodRows{period: name, exists: exists, rows: map[string][]customerRunRow{}}
		if len(figures) > 0 {
			p.rows["c"] = []customerRunRow{{row: billRunRowRead{Status: billRunCalculated}, figures: figures}}
		}
		return p
	}
	current := period("2026-10", true, billRunFigure{currency: "USD", basis: "billed", charge: "15.10", cost: "10.005", costable: true}, billRunFigure{currency: "EUR", basis: "billed", charge: "3", costable: false})
	prior := period("2026-09", true, billRunFigure{currency: "USD", basis: "billed", charge: "12.6", cost: "10.0", costable: true})
	got, err := customerMoneyOf(current, prior, "c")
	if err != nil || got.changeAbsent != "" || got.chargeAbsent != "" {
		t.Fatal(err, got)
	}
	money := map[string]customerMoney{}
	for _, m := range *got.charge {
		money[m.Currency] = m
	}
	if money["USD"] != (customerMoney{Currency: "USD", Amount: "15.1", Previous: "12.6", Change: "2.5"}) || money["EUR"] != (customerMoney{Currency: "EUR", Amount: "3", ChangeAbsent: absentNotInPrevPer}) {
		t.Fatalf("charge change %+v", money)
	}
	for _, m := range *got.margin {
		switch m.Currency {
		case "USD":
			if m.Margin != "5.095" || m.PreviousMargin != "2.6" || m.MarginChange != "2.495" || m.CostChange != "0.005" || m.ChargeChange != "2.5" {
				t.Fatalf("usd margin %+v", m)
			}
		case "EUR":
			if m.Absent != billRunMarginAbsent || m.MarginChange != "" || m.PreviousCharge != "" {
				t.Fatalf("eur margin %+v", m)
			}
		}
	}
	onlyBefore, err := customerMoneyOf(period("2026-10", true, billRunFigure{currency: "USD", basis: "billed", charge: "1", cost: "1", costable: true}),
		period("2026-09", true, billRunFigure{currency: "USD", basis: "billed", charge: "2", cost: "1", costable: true}, billRunFigure{currency: "JPY", basis: "billed", charge: "7", cost: "7", costable: true}), "c")
	if err != nil || fmt.Sprint(*onlyBefore.charge) != fmt.Sprint([]customerMoney{{Currency: "JPY", Previous: "7", ChangeAbsent: absentNotInCurPer}, {Currency: "USD", Amount: "1", Previous: "2", Change: "-1"}}) {
		t.Fatalf("a currency only in the previous period %+v %v", onlyBefore.charge, err)
	}
	mixed := customerPeriodRows{period: "2026-10", exists: true, rows: map[string][]customerRunRow{"c": {
		{row: billRunRowRead{Status: billRunApproved}, figures: []billRunFigure{{currency: "USD", basis: "billed", charge: "100", cost: "60", costable: true}}},
		{row: billRunRowRead{Status: billRunWaived}, figures: []billRunFigure{{currency: "USD", basis: "billed", charge: "50", cost: "30", costable: true}}},
		{row: billRunRowRead{Status: billRunHeld}, figures: []billRunFigure{{currency: "USD", basis: "billed", charge: "5", cost: "5", costable: true}}},
		{row: billRunRowRead{Status: billRunNotCalculated}},
	}}}
	got, err = customerMoneyOf(mixed, prior, "c")
	if err != nil || fmt.Sprint(*got.charge) != fmt.Sprint([]customerMoney{{Currency: "USD", Amount: "105", Previous: "12.6", Change: "92.4"}}) || fmt.Sprint(*got.waived) != "[{USD 50}]" ||
		fmt.Sprint(got.partial) != "[held not_calculated]" || (*got.margin)[0].Cost != "65" {
		t.Fatalf("waived rows leave the charge, partial rows are named %+v %+v %v", got, got.charge, err)
	}
	waivedOnly := func(name string, charge string) customerPeriodRows {
		return customerPeriodRows{period: name, exists: true, rows: map[string][]customerRunRow{"c": {{row: billRunRowRead{Status: billRunWaived}, figures: []billRunFigure{{currency: "USD", basis: "billed", charge: charge, cost: "1", costable: true}}}}}}
	}
	got, err = customerMoneyOf(waivedOnly("2026-10", "40"), prior, "c")
	if err != nil || got.chargeAbsent != absentWaived || fmt.Sprint(*got.waived) != "[{USD 40}]" || fmt.Sprint(*got.charge) != fmt.Sprint([]customerMoney{{Currency: "USD", Previous: "12.6", ChangeAbsent: absentWaived}}) {
		t.Fatalf("a fully waived period %+v %+v %v", got, got.charge, err)
	}
	got, err = customerMoneyOf(current, waivedOnly("2026-09", "40"), "c")
	if err != nil || got.changeAbsent != "" || got.chargeAbsent != "" || (*got.charge)[0].ChangeAbsent != absentWaived || (*got.charge)[1].ChangeAbsent != absentWaived || (*got.margin)[0].ChangeAbsent != absentWaived {
		t.Fatalf("a fully waived previous period %+v %+v %v", got, got.charge, err)
	}
	cases := map[string]struct {
		current, prior customerPeriodRows
		charge, change string
	}{
		"no run":                {period("2026-10", false), prior, absentNoRun, ""},
		"not in run":            {period("2026-10", true), prior, absentNotInRun, ""},
		"no previous run":       {current, period("2026-09", false), "", absentNoPreviousRun},
		"not in previous run":   {current, period("2026-09", true), "", absentNotInPrevious},
		"previous uncalculated": {current, customerPeriodRows{exists: true, rows: map[string][]customerRunRow{"c": {{row: billRunRowRead{Status: billRunNotCalculated}}}}}, "", absentPreviousNoCalc},
		"uncalculated":          {customerPeriodRows{exists: true, rows: map[string][]customerRunRow{"c": {{row: billRunRowRead{Status: billRunNotCalculated}}}}}, prior, absentNotCalculated, ""},
	}
	for name, c := range cases {
		got, err := customerMoneyOf(c.current, c.prior, "c")
		if err != nil || got.chargeAbsent != c.charge || got.changeAbsent != c.change || c.charge != "" && got.charge != nil {
			t.Fatalf("%s: %+v %v", name, got, err)
		}
		if got.charge != nil {
			for _, m := range *got.charge {
				if m.Change != "" || m.Previous != "" {
					t.Fatalf("%s: a change without a comparable previous %+v", name, m)
				}
			}
		}
	}
}

func TestCustomerStatusAndNextActionFollowTheRowStatus(t *testing.T) {
	open := customerPeriodRows{period: "2026-10", exists: true}
	rows := func(statuses ...string) []customerRunRow {
		out := []customerRunRow{}
		for index, status := range statuses {
			out = append(out, customerRunRow{row: billRunRowRead{Contract: fmt.Sprint("k", index), Status: status}})
		}
		return out
	}
	for _, c := range []struct {
		rows []customerRunRow
		want string
	}{
		{rows(billRunApproved, billRunHeld), billRunHeld},
		{rows(billRunNotCalculated, billRunHeld), billRunHeld},
		{rows(billRunInvoiced, billRunWaived), billRunWaived},
		{rows(billRunInReview, billRunCalculated), billRunCalculated},
		{nil, customerNotInRun},
	} {
		if got := customerStatusOf(open, c.rows); got != c.want {
			t.Fatalf("%v: %s, want %s", c.rows, got, c.want)
		}
	}
	if customerStatusOf(customerPeriodRows{}, nil) != billRunNoRun {
		t.Fatal("no run")
	}
	if got := customerNextOf(open, "c", standingNone, nil); got.Code != nextStartContract || got.Target.ID != "c" {
		t.Fatalf("no contract %+v", got)
	}
	if got := customerNextOf(open, "c", standingInForce, nil); got.Code != nextAddToRun {
		t.Fatalf("not in run %+v", got)
	}
	if got := customerNextOf(open, "c", standingDormant, nil); got != nil {
		t.Fatalf("a suspended contract is not a missing contract %+v", got)
	}
	if got := customerNextOf(customerPeriodRows{}, "c", standingDormant, nil); got != nil {
		t.Fatalf("suspended without a run %+v", got)
	}
	closed := customerPeriodRows{period: "2026-10", exists: true, closed: true}
	for _, standing := range []customerStanding{standingNone, standingDormant, standingInForce} {
		if got := customerNextOf(closed, "c", standing, nil); got != nil {
			t.Fatalf("a closed run is history %d %+v", standing, got)
		}
	}
	if got := customerNextOf(customerPeriodRows{}, "c", standingNone, nil); got.Code != nextStartContract {
		t.Fatalf("no run and no contract %+v", got)
	}
	day := func(y, m, d int) contracts.Day {
		out, err := contracts.NewDay(y, m, d)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	month, err := contracts.Between(day(2026, 11, 1), day(2026, 12, 1))
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		events []contracts.Event
		want   customerStanding
	}{
		"lapsed for the whole month": {[]contracts.Event{{ID: "s", Kind: contracts.Start, From: day(2026, 1, 1), Revision: 1, TermEnd: day(2026, 6, 1)}}, standingDormant},
		"lapses within the month":    {[]contracts.Event{{ID: "s", Kind: contracts.Start, From: day(2026, 1, 1), Revision: 1, TermEnd: day(2026, 11, 15)}}, standingInForce},
		"ended":                      {[]contracts.Event{{ID: "s", Kind: contracts.Start, From: day(2026, 1, 1), Revision: 1}, {ID: "e", Kind: contracts.End, From: day(2026, 6, 1)}}, standingNone},
	} {
		segments, err := contracts.Segments(c.events, month)
		if err != nil {
			t.Fatal(err)
		}
		standing := customerStandingOfSegments(segments)
		if standing != c.want {
			t.Fatalf("%s: %d, want %d", name, standing, c.want)
		}
		if standing == standingDormant {
			if got := customerNextOf(open, "c", standing, nil); got != nil {
				t.Fatalf("%s has no next action %+v", name, got)
			}
		}
	}
	if got := customerNextOf(customerPeriodRows{exists: true, closed: true}, "c", standingInForce, rows(billRunHeld)); got != nil {
		t.Fatalf("a closed run has no action %+v", got)
	}
	review := rows(billRunInReview)
	review[0].row.Candidates = []billRunCandidateRead{{ID: "cand", ApprovalState: billRunApprovalPending, Approval: "req-1"}}
	if got := customerNextOf(open, "c", standingInForce, review); got.Code != nextDecide || got.Target.ID != "req-1" {
		t.Fatalf("in review %+v", got)
	}
	calculated := rows(billRunCalculated)
	calculated[0].row.Candidates = []billRunCandidateRead{{ID: "cand", ApprovalState: billRunApprovalNone}}
	if got := customerNextOf(open, "c", standingInForce, calculated); got.Code != nextRequest || got.Target.ID != "cand" {
		t.Fatalf("calculated %+v", got)
	}
	if got := customerNextOf(open, "c", standingInForce, rows(billRunApproved, billRunHeld)); got.Code != nextReleaseHold || got.Target.ID != "k1" {
		t.Fatalf("held first %+v", got)
	}
	if got := customerNextOf(open, "c", standingInForce, rows(billRunInvoiced)); got != nil {
		t.Fatalf("invoiced %+v", got)
	}
}

func TestCustomerNextActionCountsOnlyContractsInForceInThePeriod(t *testing.T) {
	f := setup(t, SeedSample).ready()
	ws := f.s.Workspace()
	meta := func(ids ...string) []*contractMeta {
		out := []*contractMeta{}
		for _, id := range ids {
			out = append(out, f.s.contracts.get(ws, id))
		}
		return out
	}
	for _, c := range []struct {
		name, period string
		ids          []string
		want         customerStanding
	}{
		{"ended before the period", "2026-11", []string{"sample-contract-03", "sample-contract-04"}, standingNone},
		{"ended on the first day of the period", "2026-10", []string{"sample-contract-03"}, standingNone},
		{"in force in the last month before the end", "2026-09", []string{"sample-contract-03"}, standingInForce},
		{"starts after the period", "2026-12", []string{"sample-contract-05"}, standingNone},
		{"starts on the first day of the period", "2027-01", []string{"sample-contract-05"}, standingInForce},
		{"suspended for the whole period", "2026-11", []string{"sample-contract-02"}, standingDormant},
		{"suspended and ended", "2026-11", []string{"sample-contract-03", "sample-contract-02"}, standingDormant},
		{"suspended and in force", "2026-11", []string{"sample-contract-02", "sample-contract-01"}, standingInForce},
		{"one ended and one in force", "2026-11", []string{"sample-contract-03", "sample-contract-01"}, standingInForce},
		{"no contract", "2026-11", nil, standingNone},
	} {
		got, err := f.s.customerStandingOf(ws, c.period, meta(c.ids...))
		if err != nil || got != c.want {
			t.Fatalf("%s: %v %v, want %v", c.name, got, err, c.want)
		}
	}
	closingCalendar(t, f)
	period := "2026-11"
	closingCycle(t, f, period)
	a := AdminLogin
	list := customersGet(f, a, "?period="+period)
	if next := readObject(t, customerRow(t, list, "sample-le-south")["next_action"]); next["code"] != nextStartContract || readObject(t, next["target"])["id"] != "sample-le-south" {
		t.Fatalf("ended contracts only %v", next)
	}
	if next := readObject(t, customerRow(t, list, "sample-le-north")["next_action"]); next["code"] != nextAddToRun || readObject(t, next["target"])["period"] != period {
		t.Fatalf("in force and not in the run %v", next)
	}
	for customer, want := range map[string]string{"sample-le-south": nextStartContract, "sample-le-north": nextAddToRun} {
		detail := customersGet(f, a, "/"+customer+"?period="+period)
		if detail.status != 200 || readObject(t, readObject(t, detail.body["summary"])["next_action"])["code"] != want {
			t.Fatalf("detail %s agrees with the list: %s", customer, detail.raw)
		}
	}
}

func TestCustomerAccountsDeriveChargedFromCandidatesAndLinks(t *testing.T) {
	f, contract, period := approvedChargeWorld(t)
	closingCalendar(t, f)
	closingCycle(t, f, period, contract, otherSampleContract(contract))
	a := AdminLogin
	detail := customersGet(f, a, "/sample-le-north")
	byID := map[string]map[string]any{}
	for _, row := range readObject(t, detail.body["accounts"])["rows"].([]any) {
		m := readObject(t, row)
		byID[m["id"].(string)] = m
	}
	charged := byID["sample-acct-01"]
	if charged["charged"] != chargedYes || charged["charged_reason"] != reasonCurrentCandidate || fmt.Sprint(charged["candidates"]) != "[subject-candidate]" || charged["attributed_in_period"] != true {
		t.Fatalf("charged account %v", charged)
	}
	if data := readObject(t, charged["data"].([]any)[0]); data["period"] != period || data["state"] != dataReceived {
		t.Fatalf("data %v", charged["data"])
	}
	moved := byID["sample-acct-02"]
	if moved["charged"] != chargedNo || moved["charged_reason"] != reasonNoChargeLink || len(moved["attribution"].([]any)) != 2 || readObject(t, moved["attribution"].([]any)[0])["until"] != "2026-10-01" {
		t.Fatalf("moved account %v", moved)
	}
	if readObject(t, moved["data"].([]any)[0])["state"] != dataNotReceived {
		t.Fatalf("no run is not received %v", moved["data"])
	}
	if _, south := byID["sample-acct-04"]; south || len(byID) != 3 {
		t.Fatalf("accounts of the customer only %v", byID)
	}
	facts := customerChargeFacts{current: map[string][]string{"a": {"c1"}}, stale: map[string]bool{"s": true}, links: map[string]bool{"l": true}, linksKnown: true}
	for _, c := range []struct {
		facts            customerChargeFacts
		account          string
		inPeriod         bool
		charged, because string
	}{
		{facts, "a", false, chargedYes, reasonCurrentCandidate},
		{facts, "x", false, chargedNo, reasonNotAttributed},
		{facts, "s", true, chargedNo, reasonChangedAfterCalc},
		{facts, "l", true, chargedNo, reasonLinkedNotCalc},
		{facts, "x", true, chargedNo, reasonNoChargeLink},
		{customerChargeFacts{current: map[string][]string{}, unattributed: true, linksKnown: true}, "x", true, chargedUnknown, reasonAccountNotRecorded},
		{customerChargeFacts{current: map[string][]string{}}, "x", true, chargedUnknown, reasonLinksUnavailable},
	} {
		if charged, because := c.facts.charged(c.account, c.inPeriod); charged != c.charged || because != c.because {
			t.Fatalf("%s: %s %s, want %s %s", c.account, charged, because, c.charged, c.because)
		}
	}
	index := customerDataIndex{}
	if index.state("sample-acct-01", period) != dataUnknown {
		t.Fatal("unreadable runs are unknown")
	}
}

func TestCustomerSectionsAreOmittedWithoutTheirRight(t *testing.T) {
	f, contract, period := approvedChargeWorld(t)
	closingCalendar(t, f)
	closingCycle(t, f, period, contract)
	detail := customersGet(f, AdminLogin, "/sample-le-north")
	if _, present := detail.body["pricing"]; present || fmt.Sprint(detail.body["omitted_sections"]) != "["+sectionPricing+"]" {
		t.Fatalf("pricing without view_cost %s", detail.raw)
	}
	pricing, err := f.s.customerPricingOf(SampleWorkspace, period, []*contractMeta{f.s.contracts.get(SampleWorkspace, contract)})
	if err != nil || len(pricing) != 1 || pricing[0].Candidate != "subject-candidate" || len(pricing[0].Layers) == 0 {
		t.Fatalf("pricing panel %+v %v", pricing, err)
	}
	levels := []string{}
	for _, layer := range pricing[0].Layers {
		levels = append(levels, layer.Level)
	}
	order := []string{"sku", "service", "contract", "group", "default"}
	for index := 1; index < len(levels); index++ {
		if slices.Index(order, levels[index]) < slices.Index(order, levels[index-1]) {
			t.Fatalf("layers out of match order %v", levels)
		}
	}
	if got := (customerRights{money: true, data: true, pricing: true, approvals: true}).omitted(); len(got) != 0 {
		t.Fatal(got)
	}
	if got := (customerRights{}).omitted(); fmt.Sprint(got) != fmt.Sprint([]string{sectionMoney, sectionData, sectionPricing, sectionApprovals}) {
		t.Fatal(got)
	}
	demo := setupDemo(t, SeedSample, true).demoReady()
	if got := customersGet(demo, AdminLogin, "/sample-le-north"); got.status != 200 || got.body["pricing"] == nil || fmt.Sprint(got.body["omitted_sections"]) != "[]" {
		t.Fatalf("pricing with view_cost %s", got.raw)
	}
}

func TestCustomerListDefaultsSearchPagingAndRefusals(t *testing.T) {
	f := setup(t, SeedSample).ready()
	a := AdminLogin
	list := customersGet(f, a, "")
	if fmt.Sprint(customerIDs(t, list)) != "[sample-le-north sample-le-south]" || list.body["type_source"] != typeFromProfile || list.body["period_source"] != settlementFromClock || list.body["period"] != start.Format("2006-01") || list.body["run"] != nil {
		t.Fatalf("msp default %s", list.raw)
	}
	if row := customerRow(t, list, "sample-le-north"); row["status"] != billRunNoRun || row["charge_absent"] != absentNoRun || row["next_action"] != nil {
		t.Fatalf("no bill run %v", row)
	}
	if fmt.Sprint(customerIDs(t, customersGet(f, a, "?type=internal_unit"))) != "[sample-unit-north-data sample-unit-north-ops sample-unit-south-web]" {
		t.Fatal("internal units")
	}
	all := customersGet(f, a, "?type=all")
	if len(customerIDs(t, all)) != 6 || customerRow(t, all, "sample-le-seller")["type"] != customerGroup || customerRow(t, all, "sample-unit-north-ops")["parent"] != "sample-le-north" {
		t.Fatalf("all %s", all.raw)
	}
	if fmt.Sprint(customerIDs(t, customersGet(f, a, "?q=NORTH&type=all"))) != "[sample-unit-north-data sample-le-north sample-unit-north-ops]" {
		t.Fatal("search by name or id, ordered by name")
	}
	setWorkspaceProfile(t, f, SampleWorkspace, organizations.ProfileSingleEnterprise)
	if got := customersGet(f, a, ""); len(customerIDs(t, got)) != 3 || got.body["profile"] != "single_enterprise" || customerRow(t, got, "sample-unit-south-web")["type"] != customerInternal {
		t.Fatalf("single enterprise %s", got.raw)
	}
	setWorkspaceProfile(t, f, SampleWorkspace, organizations.ProfileGroup)
	if got := customersGet(f, a, ""); len(customerIDs(t, got)) != 6 {
		t.Fatalf("group %s", got.raw)
	}
	for index := range 57 {
		if _, err := f.s.orgs.PutParty(organizations.Party{ID: fmt.Sprintf("bulk-unit-%02d", index), WorkspaceID: SampleWorkspace, Kind: organizations.InternalUnit, ParentID: "sample-le-north", State: organizations.Active}, 0); err != nil {
			t.Fatal(err)
		}
	}
	first := customersGet(f, a, "?type=internal_unit")
	next, _ := first.body["next"].(string)
	if len(customerIDs(t, first)) != customerPage || next == "" || whole(first.body["matched"]) != 60 {
		t.Fatalf("first page %d %v", len(customerIDs(t, first)), first.body["next"])
	}
	second := customersGet(f, a, "?type=internal_unit&after="+url.QueryEscape(next))
	if ids := customerIDs(t, second); len(ids) != 10 || second.body["next"] != nil || slices.Contains(customerIDs(t, first), ids[0]) {
		t.Fatalf("second page %s", second.raw)
	}
	for _, path := range []string{"?type=all&after=" + url.QueryEscape(next), "?type=internal_unit&q=bulk&after=" + url.QueryEscape(next), "?type=internal_unit&period=2026-01&after=" + url.QueryEscape(next),
		"?after=forged", "?after=", "?x=1", "?period=2026-13", "?period=2026-1", "?type=bad", "?q=a&q=b", "?q=" + strings.Repeat("a", orgSearchBytes+1), "/sample-le-north?q=x", "/sample-le-north?type=all"} {
		f.code(t, "query "+path, customersGet(f, a, path), 422, string(commands.InvalidRequest))
	}
	for _, path := range []string{"", "/sample-le-north"} {
		f.code(t, "unauthenticated "+path, f.do("GET", "/api/v1/customers"+path, "", nil), 401, string(commands.Unauthenticated))
		f.code(t, "csrf "+path, f.do("GET", "/api/v1/customers"+path, "", func(r *http.Request) { r.AddCookie(f.as(a).cookie) }), 403, CodeCSRF)
		if got := customersGet(f, MemberLogin, path); got.status != 401 && got.status != 403 || got.body["code"] != string(commands.Unauthenticated) && got.body["code"] != string(commands.PermissionDenied) {
			t.Fatalf("member %s", got.raw)
		}
	}
	f.s.fault = func(step string) bool { return step == "organizations" }
	f.code(t, "organizations unavailable", customersGet(f, a, ""), 503, string(commands.DependencyUnavailable))
}

func cloneCandidate(t *testing.T, f world, from, id, contract, total string) {
	t.Helper()
	store := &f.s.chargeProducer.candidates
	f.s.domain.Lock()
	defer f.s.domain.Unlock()
	store.mu.Lock()
	defer store.mu.Unlock()
	record := store.records[[2]string{SampleWorkspace, from}]
	v, err := decodeCandidate(record)
	if err != nil {
		t.Fatal(err)
	}
	v.Envelope.Result.Total = total
	for index := range v.Envelope.Input.Lines {
		v.Envelope.Input.Lines[index].Cost = "0"
	}
	envelope, err := json.Marshal(v.Envelope)
	if err != nil {
		t.Fatal(err)
	}
	record.envelope, record.use.contract, record.digest = envelope, contract, strings.Repeat("c", 64)
	store.records[[2]string{SampleWorkspace, id}] = record
}

func TestCustomerChargeLeavesWaivedRowsOutAndNamesPartialSums(t *testing.T) {
	f, contract, period := approvedChargeWorld(t)
	second := "sample-contract-02"
	closingCalendar(t, f)
	id := closingCycle(t, f, period, contract, second)
	a := AdminLogin
	partial := customerRow(t, customersGet(f, a, ""), "sample-le-north")
	if fmt.Sprint(partial["charge"]) != "[map[amount:15 currency:USD]]" || fmt.Sprint(partial["charge_partial"]) != "["+billRunNotCalculated+"]" || partial["status"] != billRunNotCalculated {
		t.Fatalf("a partial sum is marked %v", partial)
	}
	cloneCandidate(t, f, "subject-candidate", "waived-candidate", second, "50")
	closingWaive(t, f, id, second)
	run, rows := billRunWant(t, "approved and waived", f, period, billRunApproved, map[string]string{contract: billRunApproved, second: billRunWaived})
	if fmt.Sprint(rows[second]["charge"]) != "[map[amount:50 currency:USD]]" || fmt.Sprint(run["waived"]) != "[map[amount:50 currency:USD]]" {
		t.Fatalf("bill run fixture %v %v", run, rows[second])
	}
	row := customerRow(t, customersGet(f, a, ""), "sample-le-north")
	if fmt.Sprint(row["charge"]) != fmt.Sprint(run["charge"]) || fmt.Sprint(row["waived"]) != fmt.Sprint(run["waived"]) || row["charge_partial"] != nil || fmt.Sprint(row["charge"]) != "[map[amount:15 currency:USD]]" {
		t.Fatalf("list charge %v waived %v, bill run %v %v", row["charge"], row["waived"], run["charge"], run["waived"])
	}
	detail := customersGet(f, a, "/sample-le-north")
	summary := readObject(t, detail.body["summary"])
	month := readObject(t, readObject(t, detail.body["charges"])["rows"].([]any)[0])
	if fmt.Sprint(summary["charge"]) != fmt.Sprint(run["charge"]) || fmt.Sprint(summary["waived"]) != fmt.Sprint(run["waived"]) || fmt.Sprint(month["charge"]) != fmt.Sprint(run["charge"]) ||
		fmt.Sprint(month["margin"]) != fmt.Sprint(run["margin"]) || fmt.Sprint(month["waived"]) != fmt.Sprint(run["waived"]) || len(summary["contracts"].([]any)) != 2 {
		t.Fatalf("detail %v %v, bill run %v", summary, month, run)
	}
}

func TestCustomerAccountDataAndApprovalsAreOmittedWithoutTheirRight(t *testing.T) {
	f, contract, period := approvedChargeWorld(t)
	closingCalendar(t, f)
	closingCycle(t, f, period, contract)
	full := customersGet(f, AdminLogin, "/sample-le-north")
	if full.body["approvals"] == nil || !strings.Contains(full.raw, `"data":[`) {
		t.Fatalf("full view %s", full.raw)
	}
	noData := customersGet(f, Admin3Login, "/sample-le-north")
	if noData.status != 200 || strings.Contains(noData.raw, `"data":`) || !strings.Contains(fmt.Sprint(noData.body["omitted_sections"]), sectionData) || noData.body["accounts"] == nil || noData.body["approvals"] == nil {
		t.Fatalf("no normalization right %s", noData.raw)
	}
	f.must(f.s.admin.RevokeGrant("approval-"+SampleAdmin3, 1))
	noApprovals := customersGet(f, Admin3Login, "/sample-le-north")
	if _, present := noApprovals.body["approvals"]; present || fmt.Sprint(noApprovals.body["omitted_sections"]) != fmt.Sprint([]string{sectionData, sectionPricing, sectionApprovals}) {
		t.Fatalf("no approval view %s", noApprovals.raw)
	}
	if list := customersGet(f, Admin3Login, ""); list.status != 200 || fmt.Sprint(list.body["omitted_sections"]) != fmt.Sprint([]string{sectionData, sectionPricing, sectionApprovals}) {
		t.Fatalf("list %s", list.raw)
	}
}
