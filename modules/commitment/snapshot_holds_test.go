package commitment

import (
	"strings"
	"testing"
)

func TestEveryHoldTogetherInOrder(t *testing.T) {
	w := bareWorld(t)
	for _, c := range []Commitment{commitmentOf("c1", PaymentNone, "0", RecoveryCharged), commitmentOf("c2", PaymentNone, "0", RecoveryCharged),
		commitmentOf("c4", PaymentNone, "0", RecoveryCharged), commitmentOf("c6", PaymentAll, "1200", RecoveryCharged), commitmentOf("c7", PaymentAll, "100", RecoveryCharged),
		onPayer("c9", "payer-2")} {
		record(t, w.r, c)
	}
	c3 := commitmentOf("c3", PaymentAll, "300", RecoveryCharged)
	c3.Last = "2026-03"
	c5 := commitmentOf("c5", PaymentAll, "1200", RecoveryCharged)
	c5.First = "2026-03"
	record(t, w.r, c3)
	record(t, w.r, c5)
	w.period("c1", "2026-03", 1, factsOf([]Line{usedOn("c1", "l1", "acct-a", "60", "0", "100", "u1"), usedOn("c1", "l2", "acct-b", "25", "0", "50", "u2")}, credit("cr-1", PartRecurring, "5", "")))
	for index, month := range []string{"2026-01", "2026-02", "2026-03"} {
		f := factsOf([]Line{usedOn("c3", "s"+month, "acct-a", "0", "100", "100", "u3")})
		f.Remaining = []string{"200", "100", "0"}[index]
		w.period("c3", month, 1, f)
	}
	corrected := factsOf([]Line{usedOn("c3", "s-jan", "acct-a", "0", "90", "100", "u3")})
	corrected.Remaining = "210"
	w.period("c3", "2026-01", 2, corrected)
	approved(t, w.r, "ws", "c4", move(2, "2026-03-10", "payer-2"))
	if state := w.period("c4", "2026-03", 1, factsOf([]Line{usedOn("c4", "l4", "acct-a", "10", "0", "10", "u4")})); strings.Join(state.Reasons, ",") != ReasonPayerMovedInMonth {
		t.Fatalf("move: %v", state.Reasons)
	}
	w.period("c5", "2026-03", 1, factsOf([]Line{usedOn("c5", "l5", "acct-a", "0", "100", "100", "u5")}))
	approved(t, w.r, "ws", "c6", Version{Number: 2, From: "2026-03-15", Payer: "payer-1", Scope: ScopePayerShared, End: "2026-03-15", State: TermExchanged, Exchange: "c7", Author: "alice"})
	if _, err := w.r.RecordPeriod("ws", "c6", "2026-03", 1, exchangeFacts("c6", AdjustExchangeOut, "300", "c7")); err != nil {
		t.Fatal(err)
	}
	w.period("c7", "2026-03", 1, exchangeFacts("c7", AdjustExchangeIn, "300", "c6"))
	if state, _ := w.r.Seal("ws", "c6", "2026-03", 1); state.State != StateSealed {
		t.Fatalf("exchange: %v", state.Reasons)
	}
	if _, err := w.r.RecordPeriod("ws", "c7", "2026-03", 2, exchangeFacts("c7", AdjustExchangeIn, "250", "c6")); err != nil {
		t.Fatal(err)
	}
	w.inputs("payer-1", InputAttribution, InputAllocation)
	w.comp.answers["ws/count-1"] = CompletenessAnswer{Found: true, Counted: false, Usable: false, Run: "run-1", Manifest: "m-1"}
	w.accts.moved["ws/acct-a/2026-03-01"] = "C"
	w.rec.answers["ws/aws/payer-1/2026-03/USD"] = ReconcileAnswer{}
	w.rows("payer-1", UsageRow{Key: "u1", ListCost: "90", Commitment: "c1"}, UsageRow{Key: "u3", ListCost: "100", Commitment: "c3"},
		UsageRow{Key: "u4", ListCost: "10", Commitment: "c4"}, UsageRow{Key: "u5", ListCost: "120", Commitment: "c5"},
		UsageRow{Key: "u-c6", ListCost: "100", Commitment: "c6"}, UsageRow{Key: "u8", ListCost: "1", Commitment: "c1"}, UsageRow{Key: "u9", ListCost: "1", Commitment: "zz"})
	view := w.prepare(march)
	want := []string{HoldCommitmentNotSealed, HoldSourceIncomplete, HoldNoApprovedInput, HoldAttributionMismatch, HoldReconcileNotReady, HoldPurchaseUnreconciled,
		HoldUnknownCommitment, HoldUsageUnlinked, HoldBenefitWithoutUsage, HoldOverCovered, HoldPartialCoverage, HoldExchangeUnpaired, HoldBalanceDiffers,
		HoldAmortizationOpen, HoldCreditUnattributed, HoldPayerMoved}
	if reasonsIn(view) != strings.Join(want, ",") {
		t.Fatalf("all holds:\n got %s\nwant %s", reasonsIn(view), strings.Join(want, ","))
	}
	keys := map[string]string{HoldCommitmentNotSealed: "c2,c7", HoldNoApprovedInput: InputSale, HoldPurchaseUnreconciled: "USD", HoldUsageUnlinked: "u8",
		HoldBenefitWithoutUsage: "u2", HoldOverCovered: "u1", HoldPartialCoverage: "u5", HoldExchangeUnpaired: "c6", HoldBalanceDiffers: "c3",
		HoldAmortizationOpen: "c3,c6", HoldCreditUnattributed: "c1", HoldPayerMoved: "c4", HoldAttributionMismatch: "acct-a", HoldUnknownCommitment: "u9"}
	for reason, want := range keys {
		if got := holdKeys(view, reason); got != want {
			t.Errorf("%s keys %s, want %s", reason, got, want)
		}
	}
	if view.Complete || len(view.Allocations) != 0 {
		t.Fatal("a held snapshot stores no allocation")
	}
}

func TestAMoveWithinTheMonthIsAssignedByTwoPeople(t *testing.T) {
	w := bareWorld(t)
	record(t, w.r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
	record(t, w.r, onPayer("c9", "payer-2"))
	approved(t, w.r, "ws", "c1", move(2, "2026-03-10", "payer-2"))
	w.period("c1", "2026-03", 1, factsOf(baseLines()))
	w.period("c9", "2026-03", 1, factsOf([]Line{usedOn("c9", "l9", "acct-b", "5", "0", "5", "u9")}))
	w.inputs("payer-1", InputAttribution, InputAllocation, InputSale)
	w.inputs("payer-2", InputAttribution, InputAllocation, InputSale)
	w.rows("payer-1")
	w.rows("payer-2", UsageRow{Key: "u1", ListCost: "100", Commitment: "c1"}, UsageRow{Key: "u2", ListCost: "50", Commitment: "c1"}, UsageRow{Key: "u9", ListCost: "5", Commitment: "c9"})
	second := SnapshotKey{Provider: "aws", Payer: "payer-2", Month: "2026-03"}
	for _, key := range []SnapshotKey{march, second} {
		if view := w.prepare(key); reasonsIn(view) != HoldPayerMoved || holdKeys(view, HoldPayerMoved) != "c1" {
			t.Fatalf("%s holds the move: %s", key.Payer, reasonsIn(view))
		}
	}
	moved := Dismissal{Provider: "aws", Payer: "payer-1", Month: "2026-03", Finding: HoldPayerMoved, Key: "c1", Code: CodeAssignToPayer, AssignTo: "payer-2", Author: "alice"}
	for _, bad := range []Dismissal{
		func() Dismissal { d := moved; d.AssignTo = "payer-3"; return d }(),
		func() Dismissal { d := moved; d.Key = "c9"; return d }(),
	} {
		if _, err := w.r.DismissFinding("ws", bad, w.ports); kind(err) != "rejected" {
			t.Fatalf("an assignment outside the payers in force: %v", err)
		}
	}
	for _, bad := range []Dismissal{
		func() Dismissal { d := moved; d.Code = CodeKnownGap; return d }(),
		func() Dismissal { d := moved; d.AssignTo = ""; return d }(),
		func() Dismissal { d := moved; d.Finding = HoldOverCovered; return d }(),
		func() Dismissal { d := moved; d.Finding, d.Code = HoldUsageUnlinked, CodeKnownGap; return d }(),
	} {
		if _, err := w.r.DismissFinding("ws", bad, w.ports); kind(err) != "invalid" {
			t.Fatalf("a form: %+v %v", bad, err)
		}
	}
	view, err := w.r.DismissFinding("ws", moved, w.ports)
	if err != nil || view.Status != DismissalPending {
		t.Fatalf("dismiss: %+v %v", view, err)
	}
	if _, err := w.r.ApproveDismissal("ws", moved, view.Digest, "alice", w.ports); kind(err) != "rejected" {
		t.Fatalf("a dismissal by one person: %v", err)
	}
	if held := w.prepare(march); reasonsIn(held) != HoldPayerMoved {
		t.Fatalf("a pending dismissal clears nothing: %s", reasonsIn(held))
	}
	w.rights.set("ws", "andy", RightApprove, true)
	if _, err := w.r.ApproveDismissal("ws", moved, view.Digest, "andy", w.ports); err != nil {
		t.Fatal(err)
	}
	first := w.prepare(march)
	other := w.prepare(second)
	if !first.Complete || !other.Complete || len(first.Allocations) != 0 || len(other.Allocations) != 2 || !first.Commitments[0].Excluded || first.Commitments[0].AssignedTo != "payer-2" {
		t.Fatalf("assigned: %s / %s %+v", reasonsIn(first), reasonsIn(other), first.Commitments)
	}
	for _, view := range []SnapshotView{first, other} {
		if _, err := w.release(view, "andy", false); refusal(err) != ReasonSelfApproval {
			t.Fatalf("the assignment approver releases %s: %v", view.Payer, err)
		}
	}
	for _, view := range []SnapshotView{first, other} {
		if _, err := w.release(view, "carol", false); err != nil {
			t.Fatal(err)
		}
	}
	if got := allocatedTwice(w); got != "" {
		t.Fatalf("P4: %s", got)
	}
	balances, err := w.r.RecoveryBalances("ws", "c1", w.state(second, other.Number).StoredAllocations()[0])
	if err != nil || !balances.Complete {
		t.Fatalf("an assigned month is settled: %+v %v", balances, err)
	}
}

func allocatedTwice(w *world) string {
	s := w.r.workspaces["ws"]
	seen := map[string]bool{}
	for _, snap := range s.released {
		for _, a := range snap.view.Allocations {
			key := a.Commitment + "/" + a.Month
			if seen[key] {
				return key
			}
			seen[key] = true
		}
	}
	return ""
}

func TestUsageFindingsAreDismissedPerKey(t *testing.T) {
	w := ready(t)
	w.rows("payer-1", UsageRow{Key: "u1", ListCost: "100", Commitment: "c1"}, UsageRow{Key: "u2", ListCost: "50", Commitment: "c1"},
		UsageRow{Key: "u8", ListCost: "1", Commitment: "c1"}, UsageRow{Key: "u9", ListCost: "1", Commitment: "zz"})
	if view := w.prepare(march); reasonsIn(view) != HoldUnknownCommitment+","+HoldUsageUnlinked {
		t.Fatalf("held: %s", reasonsIn(view))
	}
	for _, d := range []Dismissal{
		{Provider: "aws", Payer: "payer-1", Month: "2026-03", Finding: HoldUsageUnlinked, Key: "u8", Code: CodeKnownGap, Author: "alice"},
		{Provider: "aws", Payer: "payer-1", Month: "2026-03", Finding: HoldUnknownCommitment, Key: "u9", Code: CodeOutsidePlatform, Author: "alice"},
	} {
		view, err := w.r.DismissFinding("ws", d, w.ports)
		if err != nil {
			t.Fatal(err)
		}
		if again, err := w.r.DismissFinding("ws", d, w.ports); err != nil || again.Digest != view.Digest {
			t.Fatalf("repeat: %v", err)
		}
		changed := d
		changed.Code = CodeKnownGap
		if d.Code == CodeKnownGap {
			changed.Code = CodeOutsidePlatform
		}
		if _, err := w.r.DismissFinding("ws", changed, w.ports); kind(err) != "conflict" {
			t.Fatalf("a changed dismissal: %v", err)
		}
		if _, err := w.r.ApproveDismissal("ws", d, view.Digest, "bob", w.ports); err != nil {
			t.Fatal(err)
		}
		if again, err := w.r.ApproveDismissal("ws", d, view.Digest, "bob", w.ports); err != nil || again.Status != DismissalApproved {
			t.Fatalf("repeat approval: %v", err)
		}
		if _, err := w.r.ApproveDismissal("ws", d, view.Digest, "dave", w.ports); kind(err) != "conflict" {
			t.Fatalf("a second approver: %v", err)
		}
	}
	view := w.prepare(march)
	if !view.Complete || len(view.Dismissals) != 2 {
		t.Fatalf("dismissed: %s %d", reasonsIn(view), len(view.Dismissals))
	}
	listed, err := w.r.Dismissals("ws", "aws", "payer-1", "2026-03")
	if err != nil || len(listed) != 2 || listed[0].Finding != HoldUnknownCommitment {
		t.Fatalf("list: %+v %v", listed, err)
	}
	if _, err := w.r.Dismissals("other", "aws", "payer-1", "2026-03"); kind(err) != "not_found" {
		t.Fatalf("another workspace: %v", err)
	}
	other := Dismissal{Provider: "aws", Payer: "payer-1", Month: "2026-03", Finding: HoldUsageUnlinked, Key: "u7", Code: CodeKnownGap, Author: "alice"}
	pending, _ := w.r.DismissFinding("ws", other, w.ports)
	w.rights.set("ws", "bob", RightApprove, false)
	if _, err := w.r.ApproveDismissal("ws", other, pending.Digest, "bob", w.ports); refusal(err) != ReasonRightMissing {
		t.Fatalf("approval without the right: %v", err)
	}
	if _, err := w.r.ApproveDismissal("ws", other, strings.Repeat("0", 64), "dave", w.ports); refusal(err) != ReasonEvidenceStale {
		t.Fatalf("approval of other content: %v", err)
	}
	missing := other
	missing.Key = "u6"
	if _, err := w.r.ApproveDismissal("ws", missing, pending.Digest, "dave", w.ports); kind(err) != "not_found" {
		t.Fatalf("approval of nothing: %v", err)
	}
	w.rights.set("ws", "alice", RightAuthor, false)
	if _, err := w.r.DismissFinding("ws", missing, w.ports); refusal(err) != ReasonRightMissing {
		t.Fatalf("dismissal without the right: %v", err)
	}
}
