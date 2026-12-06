package marketplace

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func feeLimits() Limits {
	limits := testLimits()
	limits.Policies = 20
	return limits
}

func feeRegistry(t testing.TB) *Registry {
	t.Helper()
	r, err := NewRegistry(testProfile(t), feeLimits(), (&testClock{now: start}).read, WithQuanta(testQuanta(t)))
	if err != nil {
		t.Fatal(err)
	}
	record(t, r, deal("tx-1", RoleReseller, ChannelMarketplace, TypePrivate, CollectorMSP))
	return r
}

func schedule(id, version, agreement, product, region, rate, fixed string) FeeSchedule {
	return FeeSchedule{ID: id, Version: version, Provider: "aws", Agreement: agreement, Product: product, Channel: ChannelMarketplace, Region: region,
		First: "2026-01", Last: "2026-12", Rate: rate, Fixed: fixed, Currency: "USD", Evidence: evidenceA}
}

func approveFee(t testing.TB, r *Registry, f FeeSchedule) {
	t.Helper()
	if _, err := r.ProposeFee("ws", f, "author-1"); err != nil {
		t.Fatalf("propose %s/%s: %v", f.ID, f.Version, err)
	}
	if _, err := r.ApproveFee("ws", f.ID, f.Version, "approver-1"); err != nil {
		t.Fatalf("approve %s/%s: %v", f.ID, f.Version, err)
	}
}

func settleIn(t testing.TB, r *Registry, id string, number int, month, gross, fee, net string) {
	t.Helper()
	f := SettlementFacts{Month: month, State: SettlementReported, Currency: "USD", Gross: gross, Fee: fee, Refund: "0", Tax: "0", Hold: "0", Net: net, Report: "rep"}
	if _, err := r.RecordSettlement("ws", "tx-1", id, number, f); err != nil {
		t.Fatalf("settlement %s %d: %v", id, number, err)
	}
}

func settle(t testing.TB, r *Registry, number int, gross, fee, net string) {
	t.Helper()
	settleIn(t, r, "s1", number, "2026-03", gross, fee, net)
}

func check(t testing.TB, r *Registry, month string) FeeCheck {
	t.Helper()
	id := "s1"
	if month != "2026-03" {
		id = "s" + month
		settleIn(t, r, id, 1, month, "800", "24", "776")
	}
	c, err := r.CheckFee("ws", "tx-1", id)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	return c
}

func expected(t testing.TB, r *Registry, month, gross string) FeeExpectation {
	t.Helper()
	e, err := r.ExpectedFee("ws", "tx-1", month, "USD", gross)
	if err != nil {
		t.Fatalf("expected: %v", err)
	}
	return e
}

func TestTheSourceExampleFee(t *testing.T) {
	r := feeRegistry(t)
	approveFee(t, r, schedule("fee-1", "1", FeeAny, FeeAny, FeeAny, "0.03", "0"))
	settle(t, r, 1, "800", "24", "776")
	c := check(t, r, "2026-03")
	state, _ := r.FeeState("ws", "fee-1", "1")
	want := FeeExpectation{Transaction: "tx-1", Month: "2026-03", Currency: "USD", Gross: "800", Schedule: "fee-1", Version: "1", Digest: state.Digest, Quantum: "0.01", Expected: "24", Findings: []string{}}
	if !reflect.DeepEqual(c.Expectation, want) || c.Reported != "24" || c.Revision != 1 || c.Settlement != "s1" || len(c.Findings) != 0 {
		t.Fatalf("source example: %+v", c)
	}
	settle(t, r, 2, "800", "25", "775")
	c = check(t, r, "2026-03")
	if !reflect.DeepEqual(c.Findings, []string{FindingFeeDiffers}) || c.Expectation.Expected != "24" || c.Reported != "25" || c.Revision != 2 {
		t.Fatalf("fee differs: %+v", c)
	}
	if v, _ := r.Settlement("ws", "tx-1", "s1"); v.Judged != JudgedConsistent || len(v.Reasons) != 0 {
		t.Fatalf("a fee finding does not judge the settlement: %+v", v)
	}
}

func TestExpectedFeesRoundTowardZeroOnBothSigns(t *testing.T) {
	r := feeRegistry(t)
	approveFee(t, r, schedule("fee-1", "1", FeeAny, FeeAny, FeeAny, "0.033", "0.5"))
	for gross, want := range map[string]string{"800": "26.9", "-800": "-26.9", "10.009": "0.83", "-10.009": "-0.83", "0": "0.5", "0.3": "0.5"} {
		if got := expected(t, r, "2026-03", gross); got.Expected != want || got.Gross != canonicalText(t, r, gross) {
			t.Errorf("%s: %+v want %s", gross, got, want)
		}
	}
	for _, bad := range []string{"", "x", "1e3", strings.Repeat("0", 64) + "1"} {
		if _, err := r.ExpectedFee("ws", "tx-1", "2026-03", "USD", bad); kind(err) != "invalid" {
			t.Errorf("gross %q: %v", bad, err)
		}
	}
}

func canonicalText(t testing.TB, r *Registry, text string) string {
	t.Helper()
	_, canonical, ok := r.signedAmount(text)
	if !ok {
		t.Fatalf("parse %s", text)
	}
	return canonical
}

func TestFeeForms(t *testing.T) {
	r := feeRegistry(t)
	good := schedule("fee-1", "1", FeeAny, FeeAny, FeeAny, "0.03", "0")
	variants := []func(*FeeSchedule){
		func(f *FeeSchedule) { f.ID = "" }, func(f *FeeSchedule) { f.Version = "a b" }, func(f *FeeSchedule) { f.Provider = FeeAny },
		func(f *FeeSchedule) { f.Agreement = "" }, func(f *FeeSchedule) { f.Product = "a b" }, func(f *FeeSchedule) { f.Channel = FeeAny },
		func(f *FeeSchedule) { f.Region = "" }, func(f *FeeSchedule) { f.First = "2026-00" }, func(f *FeeSchedule) { f.Last = "2026-13" },
		func(f *FeeSchedule) { f.First, f.Last = "2026-05", "2026-04" }, func(f *FeeSchedule) { f.Rate = "1" }, func(f *FeeSchedule) { f.Rate = "-0.1" },
		func(f *FeeSchedule) { f.Rate = "0.123456789" }, func(f *FeeSchedule) { f.Rate = "" }, func(f *FeeSchedule) { f.Fixed = "-1" },
		func(f *FeeSchedule) { f.Fixed = "" }, func(f *FeeSchedule) { f.Currency = "usd" }, func(f *FeeSchedule) { f.Evidence = "" },
	}
	for index, change := range variants {
		f := good
		change(&f)
		if _, err := r.ProposeFee("ws", f, "author-1"); kind(err) != "invalid" {
			t.Errorf("variant %d: %v", index, err)
		}
	}
	if _, err := r.ProposeFee("", good, "author-1"); kind(err) != "invalid" {
		t.Error("workspace")
	}
	if _, err := r.ProposeFee("ws", good, ""); kind(err) != "invalid" {
		t.Error("author")
	}
	edge := good
	edge.Rate, edge.Fixed = "0.99999999", "1.50"
	state, err := r.ProposeFee("ws", edge, "author-1")
	if err != nil || state.Schedule.Fixed != "1.5" || state.Approver != "" || state.EffectiveLast != "2026-12" || state.Digest != feeDigest("ws", state.Schedule, "author-1") {
		t.Fatalf("canonical: %+v %v", state, err)
	}
	if again, err := r.ProposeFee("ws", edge, "author-1"); err != nil || again != state {
		t.Fatalf("repeat: %v", err)
	}
	if _, err := r.ProposeFee("ws", edge, "author-2"); kind(err) != "conflict" {
		t.Fatalf("another author: %v", err)
	}
	if _, err := r.ProposeFee("ws", good, "author-1"); kind(err) != "conflict" {
		t.Fatalf("another schedule under the same version: %v", err)
	}
	if _, err := r.ApproveFee("ws", "fee-1", "1", "author-1"); kind(err) != "rejected" {
		t.Fatalf("self-approval: %v", err)
	}
	approved, err := r.ApproveFee("ws", "fee-1", "1", "approver-1")
	if err != nil || approved.Approver != "approver-1" || !approved.ApprovedAt.Equal(start) {
		t.Fatalf("approve: %+v %v", approved, err)
	}
	if again, err := r.ApproveFee("ws", "fee-1", "1", "approver-1"); err != nil || again != approved {
		t.Fatalf("repeat approval: %v", err)
	}
	if _, err := r.ApproveFee("ws", "fee-1", "1", "approver-2"); kind(err) != "conflict" {
		t.Fatalf("another approver: %v", err)
	}
	for _, call := range []func() error{
		func() error { _, err := r.ApproveFee("", "fee-1", "1", "a"); return err },
		func() error { _, err := r.ApproveFee("ws", "", "1", "a"); return err },
		func() error { _, err := r.ApproveFee("ws", "fee-1", "", "a"); return err },
		func() error { _, err := r.ApproveFee("ws", "fee-1", "1", ""); return err },
		func() error { _, err := r.FeeState("", "fee-1", "1"); return err },
		func() error { _, err := r.FeeState("ws", "", "1"); return err },
		func() error { _, err := r.FeeState("ws", "fee-1", ""); return err },
		func() error { _, err := r.ExpectedFee("", "tx-1", "2026-03", "USD", "1"); return err },
		func() error { _, err := r.ExpectedFee("ws", "", "2026-03", "USD", "1"); return err },
		func() error { _, err := r.ExpectedFee("ws", "tx-1", "2026-3", "USD", "1"); return err },
		func() error { _, err := r.ExpectedFee("ws", "tx-1", "2026-03", "us", "1"); return err },
		func() error { _, err := r.CheckFee("", "tx-1", "s1"); return err },
		func() error { _, err := r.CheckFee("ws", "", "s1"); return err },
		func() error { _, err := r.CheckFee("ws", "tx-1", ""); return err },
	} {
		if err := call(); kind(err) != "invalid" {
			t.Errorf("invalid: %v", err)
		}
	}
	for index := 2; index <= feeLimits().Policies; index++ {
		f := good
		f.Version = fmt.Sprintf("v%d", index)
		if _, err := r.ProposeFee("ws", f, "author-1"); err != nil {
			t.Fatal(err)
		}
	}
	over := good
	over.Version = "x"
	if _, err := r.ProposeFee("ws", over, "author-1"); kind(err) != "limit" {
		t.Fatalf("limit: %v", err)
	}
	if _, err := r.ProposeFee("ws", edge, "author-1"); err != nil {
		t.Fatalf("a repeat at the limit: %v", err)
	}
}

func TestTheMostSpecificScheduleWins(t *testing.T) {
	r := feeRegistry(t)
	tx := deal("tx-1", RoleReseller, ChannelMarketplace, TypePrivate, CollectorMSP)
	steps := []struct {
		f    FeeSchedule
		want string
	}{
		{schedule("any", "1", FeeAny, FeeAny, FeeAny, "0.01", "0"), "any"},
		{schedule("region", "1", FeeAny, FeeAny, "eu-west", "0.02", "0"), "any"},
		{schedule("product", "1", FeeAny, "prod-1", FeeAny, "0.03", "0"), "product"},
		{schedule("other-agreement", "1", "agr-2", FeeAny, FeeAny, "0.04", "0"), "product"},
		{schedule("agreement", "1", "agr-1", FeeAny, FeeAny, "0.05", "0"), "agreement"},
		{schedule("agreement-product", "1", "agr-1", "prod-1", FeeAny, "0.06", "0"), "agreement-product"},
		{schedule("all-other-region", "1", "agr-1", "prod-1", "us-east", "0.07", "0"), "agreement-product"},
	}
	for index, step := range steps {
		approveFee(t, r, step.f)
		if got := expected(t, r, "2026-03", "100").Schedule; got != step.want {
			t.Errorf("step %d: %s want %s", index, got, step.want)
		}
	}
	v := nextVersion(tx, 2, "2026-05")
	v.Region = "us-east"
	approveVersion(t, r, v)
	if got := expected(t, r, "2026-05", "100"); got.Schedule != "all-other-region" || got.Expected != "7" {
		t.Fatalf("the region of the version in force: %+v", got)
	}
	if got := expected(t, r, "2026-04", "100").Schedule; got != "agreement-product" {
		t.Fatalf("before the version: %s", got)
	}
	v = nextVersion(tx, 3, "2026-06")
	v.Channel, v.Collector, v.Region = ChannelDistributor, CollectorDistributor, "us-east"
	approveVersion(t, r, v)
	if got := expected(t, r, "2026-06", "100"); !reflect.DeepEqual(got.Findings, []string{FindingFeeScheduleMissing}) || got.Schedule != "" || got.Expected != "" {
		t.Fatalf("the channel of the version in force: %+v", got)
	}
}

func TestSchedulesThatDoNotApply(t *testing.T) {
	r := feeRegistry(t)
	settle(t, r, 1, "800", "24", "776")
	missing := func(month string) {
		t.Helper()
		c := check(t, r, month)
		if !reflect.DeepEqual(c.Findings, []string{FindingFeeScheduleMissing}) || c.Expectation.Schedule != "" || c.Expectation.Expected != "" || c.Reported != "24" {
			t.Fatalf("%s: %+v", month, c)
		}
	}
	missing("2026-03")
	pending := schedule("pending", "1", FeeAny, FeeAny, FeeAny, "0.03", "0")
	r.ProposeFee("ws", pending, "author-1")
	missing("2026-03")
	euro := schedule("euro", "1", FeeAny, FeeAny, FeeAny, "0.03", "0")
	euro.Currency = "EUR"
	approveFee(t, r, euro)
	other := schedule("other", "1", FeeAny, FeeAny, FeeAny, "0.03", "0")
	other.Provider = "gcp"
	approveFee(t, r, other)
	late := schedule("late", "1", FeeAny, FeeAny, FeeAny, "0.03", "0")
	late.First = "2026-04"
	approveFee(t, r, late)
	early := schedule("early", "1", FeeAny, FeeAny, FeeAny, "0.03", "0")
	early.First, early.Last = "2026-01", "2026-02"
	approveFee(t, r, early)
	product := schedule("product", "1", FeeAny, "prod-2", FeeAny, "0.03", "0")
	approveFee(t, r, product)
	direct := schedule("direct", "1", FeeAny, FeeAny, FeeAny, "0.03", "0")
	direct.Channel = ChannelDirect
	approveFee(t, r, direct)
	missing("2026-03")
	if c := check(t, r, "2026-04"); c.Expectation.Schedule != "late" || len(c.Findings) != 0 {
		t.Fatalf("late: %+v", c)
	}
	if c := check(t, r, "2026-02"); c.Expectation.Schedule != "early" {
		t.Fatalf("early: %+v", c)
	}
	before := schedule("before", "1", FeeAny, FeeAny, FeeAny, "0.03", "0")
	before.First, before.Last = "2025-06", "2025-12"
	approveFee(t, r, before)
	if got := expected(t, r, "2025-12", "800"); !reflect.DeepEqual(got.Findings, []string{FindingFeeScheduleMissing}) {
		t.Fatalf("a month before the term: %+v", got)
	}
	plain, err := NewRegistry(testProfile(t), testLimits(), (&testClock{now: start}).read)
	if err != nil {
		t.Fatal(err)
	}
	record(t, plain, deal("tx-1", RoleReseller, ChannelMarketplace, TypePrivate, CollectorMSP))
	approveFee(t, plain, schedule("fee-1", "1", FeeAny, FeeAny, FeeAny, "0.03", "0"))
	settle(t, plain, 1, "800", "25", "775")
	if c := check(t, plain, "2026-03"); !reflect.DeepEqual(c.Findings, []string{HoldCurrencyQuantumUnknown}) || c.Expectation.Schedule != "fee-1" || c.Expectation.Expected != "" {
		t.Fatalf("no quantum: %+v", c)
	}
}

func TestEqualSpecificityOverlapIsRefusedAtApproval(t *testing.T) {
	r := feeRegistry(t)
	approveFee(t, r, schedule("a", "1", "agr-1", FeeAny, FeeAny, "0.03", "0"))
	twin := schedule("b", "1", "agr-1", FeeAny, FeeAny, "0.04", "0")
	twin.First = "2026-12"
	r.ProposeFee("ws", twin, "author-1")
	if _, err := r.ApproveFee("ws", "b", "1", "approver-1"); kind(err) != "rejected" {
		t.Fatalf("overlap: %v", err)
	}
	for index, change := range []func(*FeeSchedule){
		func(f *FeeSchedule) { f.ID, f.Agreement = "c", "agr-2" }, func(f *FeeSchedule) { f.ID, f.Product = "d", "prod-2" },
		func(f *FeeSchedule) { f.ID, f.Currency = "e", "EUR" }, func(f *FeeSchedule) { f.ID, f.Channel = "f", ChannelDirect },
		func(f *FeeSchedule) { f.ID, f.Provider = "g", "gcp" }, func(f *FeeSchedule) { f.ID, f.Region = "h", "eu" },
		func(f *FeeSchedule) { f.ID, f.First, f.Last = "i", "2027-01", "2027-02" },
	} {
		f := schedule("x", "1", "agr-1", FeeAny, FeeAny, "0.04", "0")
		change(&f)
		r.ProposeFee("ws", f, "author-1")
		if _, err := r.ApproveFee("ws", f.ID, "1", "approver-1"); err != nil {
			t.Errorf("variant %d: %v", index, err)
		}
	}
	same := schedule("a", "2", "agr-1", FeeAny, FeeAny, "0.04", "0")
	r.ProposeFee("ws", same, "author-1")
	if _, err := r.ApproveFee("ws", "a", "2", "approver-1"); kind(err) != "rejected" {
		t.Fatalf("a new version must start later: %v", err)
	}
	later := schedule("a", "3", "agr-1", FeeAny, FeeAny, "0.04", "0")
	later.First, later.Last = "2026-06", "2026-11"
	r.ProposeFee("ws", later, "author-1")
	if _, err := r.ApproveFee("ws", "a", "3", "approver-1"); kind(err) != "rejected" {
		t.Fatalf("a superseding version may not end earlier: %v", err)
	}
	later.Version, later.Last = "4", "2026-12"
	approveFee(t, r, later)
	if state, _ := r.FeeState("ws", "a", "1"); state.EffectiveLast != "2026-05" || state.Schedule.Last != "2026-12" {
		t.Fatalf("superseded: %+v", state)
	}
	if got := expected(t, r, "2026-05", "100"); got.Version != "1" || got.Expected != "3" {
		t.Fatalf("before: %+v", got)
	}
	if got := expected(t, r, "2026-06", "100"); got.Version != "4" || got.Expected != "4" {
		t.Fatalf("after: %+v", got)
	}
	if got := expected(t, r, "2026-12", "100"); got.Version != "4" {
		t.Fatalf("after the superseded version's end: %+v", got)
	}
}

func TestFeesKeepTheTenantBoundary(t *testing.T) {
	r := feeRegistry(t)
	approveFee(t, r, schedule("fee-1", "1", FeeAny, FeeAny, FeeAny, "0.03", "0"))
	settle(t, r, 1, "800", "24", "776")
	if _, err := r.RecordTransaction("ws2", deal("tx-1", RoleReseller, ChannelMarketplace, TypePrivate, CollectorMSP)); err != nil {
		t.Fatal(err)
	}
	if got, err := r.ExpectedFee("ws2", "tx-1", "2026-03", "USD", "800"); err != nil || !reflect.DeepEqual(got.Findings, []string{FindingFeeScheduleMissing}) {
		t.Fatalf("another workspace's schedule is not used: %+v %v", got, err)
	}
	for _, ws := range []string{"ws2", "ws3"} {
		calls := map[string]func() error{
			"approve": func() error { _, err := r.ApproveFee(ws, "fee-1", "1", "approver-2"); return err },
			"state":   func() error { _, err := r.FeeState(ws, "fee-1", "1"); return err },
			"check":   func() error { _, err := r.CheckFee(ws, "tx-1", "s1"); return err },
		}
		if ws == "ws3" {
			calls["expected"] = func() error { _, err := r.ExpectedFee(ws, "tx-1", "2026-03", "USD", "1"); return err }
		}
		for name, call := range calls {
			if err := call(); kind(err) != "not_found" {
				t.Errorf("%s %s: %v", ws, name, err)
			}
		}
	}
	for _, call := range []func() error{
		func() error { _, err := r.CheckFee("ws", "tx-1", "s2"); return err },
		func() error { _, err := r.CheckFee("ws", "tx-9", "s1"); return err },
		func() error { _, err := r.ExpectedFee("ws", "tx-9", "2026-03", "USD", "1"); return err },
		func() error { _, err := r.ApproveFee("ws", "fee-1", "2", "approver-1"); return err },
		func() error { _, err := r.FeeState("ws", "fee-2", "1"); return err },
	} {
		if err := call(); kind(err) != "not_found" {
			t.Errorf("missing: %v", err)
		}
	}
	if _, err := r.ProposeFee("ws3", schedule("fee-1", "1", FeeAny, FeeAny, FeeAny, "0.05", "0"), "author-1"); err != nil {
		t.Fatalf("an ID is per workspace: %v", err)
	}
	if state, _ := r.FeeState("ws", "fee-1", "1"); state.Schedule.Rate != "0.03" {
		t.Fatal("another workspace wrote")
	}
}

func TestTheFeeDigestIsPinnedAndEveryFieldChangesIt(t *testing.T) {
	r := feeRegistry(t)
	base := schedule("fee-1", "1", FeeAny, "prod-1", "eu", "0.03", "1.5")
	state, err := r.ProposeFee("ws", base, "author-1")
	if err != nil {
		t.Fatal(err)
	}
	want := printed("marketplace_fee_v1", "ws", "fee-1", "1", "aws", FeeAny, "prod-1", ChannelMarketplace, "eu", "2026-01", "2026-12", "0.03", "1.5", "USD", evidenceA, "author-1")
	if state.Digest != want {
		t.Fatalf("fee digest %s", state.Digest)
	}
	seen := map[string]bool{want: true, feeDigest("ws2", base, "author-1"): true, feeDigest("ws", base, "author-2"): true}
	variants := []func(*FeeSchedule){
		func(f *FeeSchedule) { f.ID = "fee-2" }, func(f *FeeSchedule) { f.Version = "2" }, func(f *FeeSchedule) { f.Provider = "gcp" },
		func(f *FeeSchedule) { f.Agreement = "agr-1" }, func(f *FeeSchedule) { f.Product = FeeAny }, func(f *FeeSchedule) { f.Channel = ChannelDirect },
		func(f *FeeSchedule) { f.Region = FeeAny }, func(f *FeeSchedule) { f.First = "2026-02" }, func(f *FeeSchedule) { f.Last = "2026-11" },
		func(f *FeeSchedule) { f.Rate = "0.04" }, func(f *FeeSchedule) { f.Fixed = "1.6" }, func(f *FeeSchedule) { f.Currency = "EUR" },
		func(f *FeeSchedule) { f.Evidence = evidenceB },
	}
	for index, change := range variants {
		f := base
		change(&f)
		d := feeDigest("ws", f, "author-1")
		if seen[d] {
			t.Errorf("variant %d", index)
		}
		seen[d] = true
	}
	if len(seen) != 16 {
		t.Fatal("workspace or author")
	}
}

func TestFeesNeverTouchACharge(t *testing.T) {
	r, s := example(t)
	approve(t, r, terms("pol", "1", "tx-1", "0.2", []string{KindSoftware}, Excluded))
	before := compute(t, s, policyFor(t, r, "tx-1", "2026-03"))
	approveFee(t, r, schedule("fee-1", "1", FeeAny, FeeAny, FeeAny, "0.03", "0"))
	if after := compute(t, s, policyFor(t, r, "tx-1", "2026-03")); !reflect.DeepEqual(before, after) {
		t.Fatal("a fee schedule changed a charge")
	}
}
