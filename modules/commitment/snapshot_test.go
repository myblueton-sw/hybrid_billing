package commitment

import (
	"strings"
	"testing"
)

func TestACompleteSnapshotIsReleasedByASeparatePerson(t *testing.T) {
	w := ready(t)
	view := w.prepare(march)
	if !view.Complete || len(view.Holds) != 0 || view.State != SnapshotPrepared || len(view.Allocations) != 1 || len(view.Sales) != 1 {
		t.Fatalf("complete: %s %+v", reasonsIn(view), view)
	}
	if len(view.StoredAllocations()) != 1 || view.LossToAcknowledge {
		t.Fatalf("stored allocations: %+v", view)
	}
	rights := w.rights
	rights.set("ws", "alice", RightApprove, true)
	for _, person := range []string{"olga", "alice", "bob"} {
		if _, err := w.release(view, person, false); refusal(err) != ReasonSelfApproval {
			t.Fatalf("release by %s: %v", person, err)
		}
	}
	if _, err := w.release(view, "oscar", false); refusal(err) != ReasonRightMissing {
		t.Fatalf("release without the right: %v", err)
	}
	stale := view
	stale.Digest = strings.Repeat("0", 64)
	if _, err := w.release(stale, "carol", false); refusal(err) != ReasonEvidenceStale {
		t.Fatalf("release of other content: %v", err)
	}
	done, err := w.release(view, "carol", false)
	if err != nil || done.State != SnapshotReleased || done.Releaser != "carol" {
		t.Fatalf("release: %+v %v", done, err)
	}
	if again, err := w.release(view, "carol", false); err != nil || again.ReleasedAt != done.ReleasedAt {
		t.Fatalf("repeat: %v", err)
	}
	if _, err := w.release(view, "dave", false); kind(err) != "rejected" {
		t.Fatalf("a second release: %v", err)
	}
	newer := w.prepare(march)
	if newer.Number != 2 || newer.Digest != view.Digest {
		t.Fatalf("an equal prepare has an equal digest: %d %s %s", newer.Number, newer.Digest, view.Digest)
	}
	if _, err := w.release(newer, "dave", false); err != nil {
		t.Fatal(err)
	}
	older := w.state(march, 1)
	if older.State != SnapshotStale || older.StaleCause != StaleNewerRelease {
		t.Fatalf("the older release is stale: %+v", older)
	}
	third := w.prepare(march)
	fourth := w.prepare(march)
	if w.state(march, third.Number).State != SnapshotReplaced || fourth.State != SnapshotPrepared {
		t.Fatal("an unreleased prepare is replaced by a newer prepare")
	}
	if _, err := w.release(third, "carol", false); kind(err) != "rejected" {
		t.Fatalf("release of a replaced snapshot: %v", err)
	}
}

func TestTheTraceNamesEveryDigest(t *testing.T) {
	w := ready(t)
	view := w.prepare(march)
	names := []string{}
	seen := map[string]bool{}
	for _, step := range view.Trace.Steps {
		names = append(names, step.Name)
		seen[step.OutputDigest] = true
		for _, digest := range step.InputDigests {
			seen[digest] = true
		}
	}
	if strings.Join(names, ",") != "facts,seal,snapshot,allocation,sale" {
		t.Fatalf("steps: %v", names)
	}
	want := []string{view.EvidenceDigest, view.Commitments[0].PeriodDigest, view.Commitments[0].Versions[0].Digest, view.Allocations[0].Digest, view.Sales[0].Digest}
	for _, in := range view.Inputs {
		want = append(want, in.Digest)
	}
	for _, digest := range want {
		if !seen[digest] {
			t.Fatalf("trace misses %s", digest)
		}
	}
	if view.Sales[0].AllocationDigest != view.Allocations[0].Digest || view.Allocations[0].PeriodDigest != view.Commitments[0].PeriodDigest {
		t.Fatal("each step names its input")
	}
}

func TestEachHoldAlone(t *testing.T) {
	cases := []struct {
		hold  string
		keys  string
		setup func(w *world)
	}{
		{HoldCommitmentNotSealed, "c2", func(w *world) { record(t, w.r, commitmentOf("c2", PaymentNone, "0", RecoveryCharged)) }},
		{HoldSourceIncomplete, "count-1", func(w *world) {
			w.comp.answers["ws/count-1"] = CompletenessAnswer{Found: true, Counted: true, Usable: true, Run: "run-2", Manifest: "m-2"}
		}},
		{HoldAttributionMismatch, "acct-a", func(w *world) { w.accts.moved["ws/acct-a/2026-03-31"] = "C" }},
		{HoldReconcileNotReady, "USD", func(w *world) { w.rec.answers["ws/aws/payer-1/2026-03/USD"] = ReconcileAnswer{} }},
		{HoldUnknownCommitment, "u9", func(w *world) {
			w.rows("payer-1", UsageRow{Key: "u1", ListCost: "100", Commitment: "c1"}, UsageRow{Key: "u2", ListCost: "50", Commitment: "c1"}, UsageRow{Key: "u9", ListCost: "5", Commitment: "zz"})
		}},
		{HoldUsageUnlinked, "u9", func(w *world) {
			w.rows("payer-1", UsageRow{Key: "u1", ListCost: "100", Commitment: "c1"}, UsageRow{Key: "u2", ListCost: "50", Commitment: "c1"}, UsageRow{Key: "u9", ListCost: "5", Commitment: "c1"})
		}},
		{HoldBenefitWithoutUsage, "u2", func(w *world) { w.rows("payer-1", UsageRow{Key: "u1", ListCost: "100", Commitment: "c1"}) }},
		{HoldOverCovered, "u1", func(w *world) {
			w.rows("payer-1", UsageRow{Key: "u1", ListCost: "90", Commitment: "c1"}, UsageRow{Key: "u2", ListCost: "50", Commitment: "c1"})
		}},
		{HoldPartialCoverage, "u1", func(w *world) {
			w.rows("payer-1", UsageRow{Key: "u1", ListCost: "120", Commitment: "c1"}, UsageRow{Key: "u2", ListCost: "50", Commitment: "c1"})
		}},
		{HoldPartialCoverage, "u2", func(w *world) {
			w.rows("payer-1", UsageRow{Key: "u1", ListCost: "100", Commitment: "c1"}, UsageRow{Key: "u2", Commitment: "c1"})
		}},
		{HoldCreditUnattributed, "c1", func(w *world) {
			w.period("c1", "2026-03", 2, factsOf(baseLines(), credit("cr-1", PartRecurring, "5", "")))
		}},
	}
	for _, c := range cases {
		w := ready(t)
		c.setup(w)
		view := w.prepare(march)
		if reasonsIn(view) != c.hold || holdKeys(view, c.hold) != c.keys || view.Complete || len(view.Allocations) != 0 {
			t.Fatalf("%s alone: %s [%s]", c.hold, reasonsIn(view), holdKeys(view, c.hold))
		}
		if _, err := w.release(view, "carol", false); kind(err) != "rejected" {
			t.Fatalf("%s: a held snapshot is released: %v", c.hold, err)
		}
	}
	w := bareWorld(t)
	record(t, w.r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
	w.period("c1", "2026-03", 1, factsOf(baseLines()))
	w.inputs("payer-1", InputAttribution, InputAllocation)
	view := w.prepare(march)
	if reasonsIn(view) != HoldNoApprovedInput || holdKeys(view, HoldNoApprovedInput) != InputSale {
		t.Fatalf("no approved input alone: %s", reasonsIn(view))
	}
}

func TestThePurchaseLineIsReconciledInThePurchaseMonth(t *testing.T) {
	for _, c := range []struct{ amount, want string }{{"1199.99", HoldPurchaseUnreconciled}, {"1200", ""}, {"", HoldPurchaseUnreconciled}} {
		w := bareWorld(t)
		c5 := commitmentOf("c5", PaymentAll, "1200", RecoveryCharged)
		c5.First = "2026-03"
		record(t, w.r, c5)
		w.period("c5", "2026-03", 1, factsOf([]Line{usedOn("c5", "l5", "acct-a", "0", "100", "100", "u5")}))
		w.inputs("payer-1", InputAttribution, InputAllocation, InputSale)
		w.rows("payer-1", UsageRow{Key: "u5", ListCost: "100", Commitment: "c5"})
		answer := w.rec.answers["ws/aws/payer-1/2026-03/USD"]
		if c.amount != "" {
			answer.PurchaseLines = []PurchaseLine{{Category: PurchaseCategory, Amount: c.amount, Currency: "USD"}, {Category: "other", Amount: "0.01", Currency: "USD"}}
		}
		w.rec.answers["ws/aws/payer-1/2026-03/USD"] = answer
		if view := w.prepare(march); reasonsIn(view) != c.want {
			t.Fatalf("purchase %q: %s", c.amount, reasonsIn(view))
		}
	}
}

func TestSnapshotRejudgesPrepaidAndExchanges(t *testing.T) {
	w := bareWorld(t)
	c3 := commitmentOf("c3", PaymentAll, "300", RecoveryCharged)
	c3.Last = "2026-03"
	record(t, w.r, c3)
	months := []string{"2026-01", "2026-02", "2026-03"}
	for index, month := range months {
		remaining := []string{"200", "100", "0"}[index]
		f := factsOf([]Line{usedOn("c3", "s"+month, "acct-a", "0", "100", "100", "u3")})
		f.Remaining = remaining
		if state := w.period("c3", month, 1, f); state.State != StateSealed {
			t.Fatalf("%s: %v", month, state.Reasons)
		}
	}
	w.inputs("payer-1", InputAttribution, InputAllocation, InputSale)
	w.rows("payer-1", UsageRow{Key: "u3", ListCost: "100", Commitment: "c3"})
	if view := w.prepare(march); reasonsIn(view) != "" {
		t.Fatalf("a full amortization: %s", reasonsIn(view))
	}
	f := factsOf([]Line{usedOn("c3", "s2026-01b", "acct-a", "0", "90", "100", "u3")})
	f.Remaining = "210"
	if state := w.period("c3", "2026-01", 2, f); state.State != StateSealed {
		t.Fatalf("correction: %v", state.Reasons)
	}
	view := w.prepare(march)
	if reasonsIn(view) != HoldBalanceDiffers+","+HoldAmortizationOpen {
		t.Fatalf("a corrected earlier month: %s", reasonsIn(view))
	}
	x := exchangedWorld(t)
	if view := x.prepare(SnapshotKey{Provider: "aws", Payer: "payer-1", Month: "2026-06"}); reasonsIn(view) != HoldAmortizationOpen || holdKeys(view, HoldAmortizationOpen) != "c1" {
		t.Fatalf("a paired exchange in the exchange end month with earlier months missing: %s", reasonsIn(view))
	}
	if _, err := x.r.RecordPeriod("ws", "c2", "2026-06", 2, exchangeFacts("c2", AdjustExchangeIn, "250", "c1")); err != nil {
		t.Fatal(err)
	}
	view = x.prepare(SnapshotKey{Provider: "aws", Payer: "payer-1", Month: "2026-06"})
	if reasonsIn(view) != HoldCommitmentNotSealed+","+HoldExchangeUnpaired+","+HoldAmortizationOpen || holdKeys(view, HoldExchangeUnpaired) != "c1" {
		t.Fatalf("a changed counterpart: %s [%s]", reasonsIn(view), holdKeys(view, HoldExchangeUnpaired))
	}
}

func exchangeFacts(id, kind, amount, counterpart string) Facts {
	f := factsOf([]Line{usedOn(id, "e-"+id, "acct-a", "0", "100", "100", "u-"+id)}, swap(kind, "x", amount, counterpart))
	f.Source = SourceRef{}
	return f
}

func exchangedWorld(t *testing.T) *world {
	t.Helper()
	w := bareWorld(t)
	record(t, w.r, commitmentOf("c1", PaymentAll, "1200", RecoveryCharged))
	record(t, w.r, commitmentOf("c2", PaymentAll, "100", RecoveryCharged))
	approved(t, w.r, "ws", "c1", exchangeOf(2, "c2"))
	w.period("c1", "2026-06", 1, exchangeFacts("c1", AdjustExchangeOut, "300", "c2"))
	w.period("c2", "2026-06", 1, exchangeFacts("c2", AdjustExchangeIn, "300", "c1"))
	w.period("c1", "2026-06", 2, exchangeFacts("c1", AdjustExchangeOut, "300", "c2"))
	w.inputs("payer-1", InputAttribution, InputAllocation, InputSale)
	w.rec.answers["ws/aws/payer-1/2026-06/USD"] = ReconcileAnswer{Ready: true, Runs: []ReconcileRun{{ID: "rc-6", Verdict: "matched"}}}
	w.usage.answers["ws/aws/payer-1/2026-06"] = UsageAnswer{CountKey: "usage-6", Run: "ur-6", Manifest: "um-6",
		Rows: []UsageRow{{Key: "u-c1", ListCost: "100", Commitment: "c1"}, {Key: "u-c2", ListCost: "100", Commitment: "c2"}}}
	return w
}
