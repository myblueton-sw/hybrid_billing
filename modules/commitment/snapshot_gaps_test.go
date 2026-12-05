package commitment

import (
	"testing"
)

func TestTheCompletenessAnswerIsCheckedField(t *testing.T) {
	for _, answer := range []CompletenessAnswer{
		{Found: false},
		{Found: true, Counted: false, Usable: true, Run: "run-1", Manifest: "m-1"},
		{Found: true, Counted: true, Usable: false, Run: "run-1", Manifest: "m-1"},
		{Found: true, Counted: true, Usable: true, Run: "run-2", Manifest: "m-1"},
		{Found: true, Counted: true, Usable: true, Run: "run-1", Manifest: "m-2"},
	} {
		w := ready(t)
		w.comp.answers["ws/count-1"] = answer
		if view := w.prepare(march); reasonsIn(view) != HoldSourceIncomplete {
			t.Fatalf("%+v: %s", answer, reasonsIn(view))
		}
	}
}

func TestMoreHoldsAndTheirLimits(t *testing.T) {
	w := ready(t)
	w.period("c1", "2026-03", 2, factsOf(baseLines(), credit("cr-1", PartRecurring, "5", "l1")))
	if view := w.prepare(march); !view.Complete {
		t.Fatalf("a lined credit is attributed: %s", reasonsIn(view))
	}
	w = ready(t)
	w.period("c1", "2026-03", 2, factsOf(append(baseLines(), usedOn("c1", "l3", "acct-z", "5", "0", "5", "u3"))))
	w.rows("payer-1", UsageRow{Key: "u1", ListCost: "100", Commitment: "c1"}, UsageRow{Key: "u2", ListCost: "50", Commitment: "c1"}, UsageRow{Key: "u3", ListCost: "5", Commitment: "c1"})
	if view := w.prepare(march); reasonsIn(view) != HoldAccountNotAttributed || holdKeys(view, HoldAccountNotAttributed) != "c1" {
		t.Fatalf("an unattributed account: %s", reasonsIn(view))
	}
	w = bareWorld(t)
	record(t, w.r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
	w.period("c1", "2026-03", 1, factsOf(baseLines()))
	w.inputs("payer-1", InputAttribution, InputAllocation)
	w.input(Input{Kind: InputSale, Provider: "aws", Payer: "payer-1", Number: 1, From: "2026-01", To: "2026-12", Sales: []SalePolicy{costPlus("A", "0.1", false)}, Author: "alice"})
	if view := w.prepare(march); reasonsIn(view) != HoldNoSalePolicy {
		t.Fatalf("a customer without a sale policy: %s", reasonsIn(view))
	}
	w = ready(t)
	g := commitmentOf("g1", PaymentNone, "0", RecoveryCharged)
	g.Provider = "gcp"
	record(t, w.r, g)
	w.rows("payer-1", UsageRow{Key: "u1", ListCost: "100", Commitment: "c1"}, UsageRow{Key: "u2", ListCost: "50", Commitment: "c1"}, UsageRow{Key: "u7", ListCost: "1", Commitment: "g1"})
	if view := w.prepare(march); reasonsIn(view) != HoldUnknownCommitment {
		t.Fatalf("a commitment of another provider: %s", reasonsIn(view))
	}
	w = ready(t)
	w.rows("payer-1", UsageRow{Key: "u1", ListCost: "100", Commitment: "c1"}, UsageRow{Key: "u2", ListCost: "50", Commitment: "c1"}, UsageRow{Key: "u8", ListCost: "1", Commitment: "c1"})
	wrong := Dismissal{Provider: "aws", Payer: "payer-1", Month: "2026-03", Finding: HoldUnknownCommitment, Key: "u8", Code: CodeKnownGap, Author: "alice"}
	view, _ := w.r.DismissFinding("ws", wrong, w.ports)
	w.r.ApproveDismissal("ws", wrong, view.Digest, "dave", w.ports)
	if held := w.prepare(march); reasonsIn(held) != HoldUsageUnlinked {
		t.Fatalf("a dismissal of another finding: %s", reasonsIn(held))
	}
	w.rows("payer-1", UsageRow{Key: "u1", ListCost: "100", Commitment: "c1"})
	gap := Dismissal{Provider: "aws", Payer: "payer-1", Month: "2026-03", Finding: HoldBenefitWithoutUsage, Key: "u2", Code: CodeOutsidePlatform, Author: "alice"}
	view, _ = w.r.DismissFinding("ws", gap, w.ports)
	w.r.ApproveDismissal("ws", gap, view.Digest, "dave", w.ports)
	if done := w.prepare(march); !done.Complete {
		t.Fatalf("a dismissed benefit: %s", reasonsIn(done))
	}
	bad := gap
	bad.Code = CodeAssignToPayer
	if _, err := w.r.DismissFinding("ws", bad, w.ports); kind(err) != "invalid" {
		t.Fatalf("an assignment code on a usage finding: %v", err)
	}
	w = ready(t)
	w.rows("payer-1", UsageRow{Key: "u1", ListCost: "100", Commitment: "c1"}, UsageRow{Key: "u2", ListCost: "50", Commitment: "c1"}, UsageRow{Key: "u0", ListCost: "1"})
	first := w.prepare(march)
	w.rows("payer-1", UsageRow{Key: "u1", ListCost: "100", Commitment: "c1"}, UsageRow{Key: "u2", ListCost: "50", Commitment: "c1"}, UsageRow{Key: "u0", ListCost: "2"})
	if second := w.prepare(march); second.Digest == first.Digest || !second.Complete {
		t.Fatal("a row's list cost is printed")
	}
}

func TestEndMonthsWithoutPrepaidAndPurchaseLinesWithout(t *testing.T) {
	w := bareWorld(t)
	c := commitmentOf("c1", PaymentNone, "0", RecoveryCharged)
	c.Last = "2026-03"
	record(t, w.r, c)
	w.period("c1", "2026-03", 1, factsOf(baseLines()))
	w.inputs("payer-1", InputAttribution, InputAllocation, InputSale)
	if view := w.prepare(march); !view.Complete {
		t.Fatalf("no prepaid to amortize: %s", reasonsIn(view))
	}
	w = bareWorld(t)
	c.Last, c.First = "2026-12", "2026-03"
	record(t, w.r, c)
	w.period("c1", "2026-03", 1, factsOf(baseLines()))
	w.inputs("payer-1", InputAttribution, InputAllocation, InputSale)
	answer := w.rec.answers["ws/aws/payer-1/2026-03/USD"]
	answer.PurchaseLines = []PurchaseLine{{Category: PurchaseCategory, Amount: "5", Currency: "USD"}}
	w.rec.answers["ws/aws/payer-1/2026-03/USD"] = answer
	if view := w.prepare(march); reasonsIn(view) != HoldPurchaseUnreconciled {
		t.Fatalf("a purchase line without a prepaid purchase: %s", reasonsIn(view))
	}
}

func TestABelowCostSaleNeedsAcknowledgement(t *testing.T) {
	w := bareWorld(t)
	record(t, w.r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
	lines := append(baseLines(), Line{Source: "l3", Kind: LineUnused, Commitment: "c1", Recurring: "15", Amortized: "0"})
	w.period("c1", "2026-03", 1, factsOf(lines))
	w.inputs("payer-1", InputAttribution, InputAllocation, InputSale)
	view := w.prepare(march)
	if !view.Complete || !view.Sales[0].BelowCost || !view.LossToAcknowledge {
		t.Fatalf("below cost: %s %+v", reasonsIn(view), view.Sales)
	}
	if _, err := w.release(view, "carol", false); refusal(err) != ReasonAcknowledgeLoss {
		t.Fatalf("release: %v", err)
	}
}

func TestEveryCitedPersonIsKeptFromRelease(t *testing.T) {
	w := ready(t)
	for _, person := range []string{"victor", "dina"} {
		w.rights.set("ws", person, RightApprove, true)
	}
	if _, err := w.r.ProposeVersion("ws", "c1", Version{Number: 2, From: "2026-03-01", Payer: "payer-1", Scope: ScopePayerShared, End: "2026-12-31", State: TermActive, Author: "alice"}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.r.ApproveVersion("ws", "c1", 2, "victor"); err != nil {
		t.Fatal(err)
	}
	w.period("c1", "2026-03", 2, factsOf(baseLines()))
	d := Dismissal{Provider: "aws", Payer: "payer-1", Month: "2026-03", Finding: HoldUsageUnlinked, Key: "u7", Code: CodeKnownGap, Author: "alice"}
	pending, _ := w.r.DismissFinding("ws", d, w.ports)
	if _, err := w.r.ApproveDismissal("ws", d, pending.Digest, "dina", w.ports); err != nil {
		t.Fatal(err)
	}
	view := w.prepare(march)
	for _, person := range []string{"victor", "dina"} {
		if _, err := w.release(view, person, false); refusal(err) != ReasonSelfApproval {
			t.Fatalf("%s releases: %v", person, err)
		}
	}
}

func TestAMovedRevisionHeldForAnotherReasonIsNotSettled(t *testing.T) {
	w := bareWorld(t)
	record(t, w.r, commitmentOf("c1", PaymentAll, "50", RecoveryCharged))
	record(t, w.r, onPayer("c9", "payer-2"))
	record(t, w.r, onPayer("c8", "payer-3"))
	approved(t, w.r, "ws", "c1", move(2, "2026-03-10", "payer-2"))
	state := w.period("c1", "2026-03", 1, factsOf([]Line{usedOn("c1", "l1", "acct-a", "0", "60", "100", "u1")}))
	if !hasReason(state, ReasonPrepaidExceeded) || !hasReason(state, ReasonPayerMovedInMonth) {
		t.Fatalf("seal: %v", state.Reasons)
	}
	w.inputs("payer-1", InputAttribution, InputAllocation, InputSale)
	if view := w.prepare(march); reasonsIn(view) != HoldCommitmentNotSealed {
		t.Fatalf("a move with another reason: %s", reasonsIn(view))
	}
	single := Dismissal{Provider: "aws", Payer: "payer-2", Month: "2026-02", Finding: HoldPayerMoved, Key: "c9", Code: CodeAssignToPayer, AssignTo: "payer-2", Author: "alice"}
	if _, err := w.r.DismissFinding("ws", single, w.ports); kind(err) != "rejected" {
		t.Fatalf("an assignment without a move: %v", err)
	}
	stranger := Dismissal{Provider: "aws", Payer: "payer-3", Month: "2026-03", Finding: HoldPayerMoved, Key: "c1", Code: CodeAssignToPayer, AssignTo: "payer-2", Author: "alice"}
	if _, err := w.r.DismissFinding("ws", stranger, w.ports); kind(err) != "rejected" {
		t.Fatalf("an assignment filed by a payer not in force: %v", err)
	}
	d := Dismissal{Provider: "aws", Payer: "payer-1", Month: "2026-03", Finding: HoldPayerMoved, Key: "c1", Code: CodeAssignToPayer, AssignTo: "payer-1", Author: "alice"}
	view, _ := w.r.DismissFinding("ws", d, w.ports)
	if _, err := w.r.ApproveDismissal("ws", d, view.Digest, "dave", w.ports); err != nil {
		t.Fatal(err)
	}
	if held := w.prepare(march); reasonsIn(held) != HoldCommitmentNotSealed {
		t.Fatalf("an assigned move with another reason: %s", reasonsIn(held))
	}
	if balances, err := w.r.RecoveryBalances("ws", "c1"); err != nil || !balances.Complete {
		t.Fatalf("the month is not settled: %+v %v", balances, err)
	}
}

func TestAnAssignedPayerOutsideTheScopeIsNotSealed(t *testing.T) {
	w := bareWorld(t)
	record(t, w.r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
	record(t, w.r, onPayer("c9", "payer-2"))
	v := move(2, "2026-03-10", "payer-2")
	v.Scope, v.Accounts = ScopeAccounts, []string{"acct-z"}
	approved(t, w.r, "ws", "c1", v)
	w.period("c1", "2026-03", 1, factsOf(baseLines()))
	w.period("c9", "2026-03", 1, factsOf([]Line{usedOn("c9", "l9", "acct-b", "5", "0", "5", "u9")}))
	w.inputs("payer-2", InputAttribution, InputAllocation, InputSale)
	w.rows("payer-2", UsageRow{Key: "u9", ListCost: "5", Commitment: "c9"})
	d := Dismissal{Provider: "aws", Payer: "payer-1", Month: "2026-03", Finding: HoldPayerMoved, Key: "c1", Code: CodeAssignToPayer, AssignTo: "payer-2", Author: "alice"}
	view, _ := w.r.DismissFinding("ws", d, w.ports)
	if _, err := w.r.ApproveDismissal("ws", d, view.Digest, "dave", w.ports); err != nil {
		t.Fatal(err)
	}
	second := SnapshotKey{Provider: "aws", Payer: "payer-2", Month: "2026-03"}
	if held := w.prepare(second); reasonsIn(held) != HoldCommitmentNotSealed || holdKeys(held, HoldCommitmentNotSealed) != "c1" {
		t.Fatalf("outside the assigned payer's scope: %s", reasonsIn(held))
	}
	if balances, err := w.r.RecoveryBalances("ws", "c1"); err != nil || !balances.Complete {
		t.Fatalf("not settled: %+v %v", balances, err)
	}
	w.rows("payer-1", UsageRow{Key: "u1", ListCost: "100", Commitment: "c1"})
	w.inputs("payer-1", InputAttribution, InputAllocation, InputSale)
	if first := w.prepare(march); reasonsIn(first) != HoldUsageUnlinked || len(first.Dismissals) != 0 {
		t.Fatalf("a row naming a commitment assigned elsewhere: %s %d", reasonsIn(first), len(first.Dismissals))
	}
}

func TestInterleavedApprovalsAndPendingEntries(t *testing.T) {
	w := ready(t)
	w.rows("payer-1", UsageRow{Key: "u1", ListCost: "100", Commitment: "c1"}, UsageRow{Key: "u2", ListCost: "50", Commitment: "c1"}, UsageRow{Key: "u8", ListCost: "1", Commitment: "c1"})
	d := Dismissal{Provider: "aws", Payer: "payer-1", Month: "2026-03", Finding: HoldUsageUnlinked, Key: "u8", Code: CodeKnownGap, Author: "alice"}
	view, _ := w.r.DismissFinding("ws", d, w.ports)
	w.rights.during = func() {
		if _, err := w.r.ApproveDismissal("ws", d, view.Digest, "dave", w.ports); err != nil {
			t.Error(err)
		}
	}
	if _, err := w.r.ApproveDismissal("ws", d, view.Digest, "carol", w.ports); refusal(err) != ReasonEvidenceStale {
		t.Fatalf("approved while the right was asked: %v", err)
	}
	r := bareWorld(t)
	record(t, r.r, commitmentOf("c1", PaymentAll, "1200", RecoveryRecovered))
	approved(t, r.r, "ws", "c1", Version{Number: 2, From: "2026-03-01", Payer: "payer-1", Scope: ScopePayerShared, End: "2026-12-31", State: TermActive, Author: "alice", RecoveredCustomers: []string{"A"}})
	r.period("c1", "2026-03", 1, factsOf([]Line{usedOn("c1", "l1", "acct-a", "0", "100", "100", "u1"), usedOn("c1", "l2", "acct-b", "0", "25", "50", "u2")}))
	r.inputs("payer-1", InputAttribution, InputAllocation, InputSale)
	prepared := r.prepare(march)
	if _, err := r.r.RecordRecovery("ws", "c1", entry("e1", "A", "50"), "erin"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.release(prepared, "carol", false); err != nil {
		t.Fatalf("a pending entry is not cited: %v", err)
	}
	r.r.ApproveRecovery("ws", "c1", "e1", "frank")
	after := r.prepare(march)
	if after.Digest == prepared.Digest || after.EvidenceDigest == prepared.EvidenceDigest {
		t.Fatal("an approved entry changes the snapshot digest")
	}
	if _, err := r.r.RecoveryBalances("ws", "c1", ready(t).prepare(march).StoredAllocations()...); kind(err) != "conflict" && kind(err) != "invalid" {
		t.Fatalf("an allocation of another registry: %v", err)
	}
	w2 := ready(t)
	record(t, w2.r, commitmentOf("c2", PaymentNone, "0", RecoveryCharged))
	w2.period("c2", "2026-03", 1, factsOf([]Line{usedOn("c2", "m1", "acct-a", "1", "0", "1", "u5")}))
	w2.rows("payer-1", UsageRow{Key: "u1", ListCost: "100", Commitment: "c1"}, UsageRow{Key: "u2", ListCost: "50", Commitment: "c1"}, UsageRow{Key: "u5", ListCost: "1", Commitment: "c2"})
	both := w2.prepare(march)
	if _, err := w2.r.RecoveryBalances("ws", "c1", both.StoredAllocations()[1]); kind(err) != "invalid" {
		t.Fatalf("an allocation of another commitment: %v", err)
	}
	pending := w2.prepare(march)
	if done, err := w2.r.WithdrawSnapshot("ws", march, pending.Number, "oscar", w2.ports); err != nil || done.State != SnapshotWithdrawn {
		t.Fatalf("withdraw a prepared snapshot: %v", err)
	}
}

func TestReviewCorrections(t *testing.T) {
	w := ready(t)
	view := w.released("carol")
	g := commitmentOf("g9", PaymentNone, "0", RecoveryCharged)
	g.Provider = "gcp"
	record(t, w.r, g)
	if got := w.state(march, view.Number); got.State != SnapshotReleased {
		t.Fatal("another provider's commitment is not cited")
	}
	record(t, w.r, commitmentOf("c9", PaymentNone, "0", RecoveryCharged))
	w.staleBy(view, StaleCommitment)

	w = ready(t)
	prepared := w.prepare(march)
	marked, err := w.r.Restale("ws", "count-1", "normalize_superseded")
	if err != nil || len(marked) != 1 || marked[0] != march {
		t.Fatalf("restale of a prepared snapshot: %v %v", marked, err)
	}
	if got := w.state(march, prepared.Number); got.State != SnapshotStale || got.StaleCause != "normalize_superseded" {
		t.Fatalf("prepared: %s", got.State)
	}
	if _, err := w.release(prepared, "carol", false); kind(err) != "rejected" {
		t.Fatalf("release after restale: %v", err)
	}
	released := w.released("carol")
	again := w.prepare(march)
	marked, _ = w.r.Restale("ws", "count-1", "normalize_superseded")
	if len(marked) != 1 || w.state(march, released.Number).State != SnapshotStale || w.state(march, again.Number).State != SnapshotStale {
		t.Fatal("released and prepared snapshots of one payer-month are marked once")
	}
	replaced := w.prepare(march)
	w.prepare(march)
	withdrawn := w.prepare(march)
	w.r.WithdrawSnapshot("ws", march, withdrawn.Number, "oscar", w.ports)
	w.r.Restale("ws", "count-1", "later_change")
	if w.state(march, replaced.Number).State != SnapshotReplaced || w.state(march, withdrawn.Number).State != SnapshotWithdrawn {
		t.Fatal("a replaced or withdrawn snapshot keeps its state")
	}
	w.released("carol")
	if got := w.state(march, released.Number); got.StaleCause != "normalize_superseded" {
		t.Fatalf("a restaled release is not released any more: %s", got.StaleCause)
	}

	w = ready(t)
	plain := Facts{Recurring: "85", Amortized: "0", Lines: []Line{usedOn("c1", "u1", "acct-a", "60", "0", "100", ""), usedOn("c1", "u2", "acct-b", "25", "0", "50", "")}}
	w.period("c1", "2026-03", 2, plain)
	if view := w.prepare(march); !view.Complete {
		t.Fatalf("a line without a usage key is found by its source: %s", reasonsIn(view))
	}
	w.rows("payer-1", UsageRow{Key: "u1", ListCost: "100", Commitment: "c1"})
	if view := w.prepare(march); reasonsIn(view) != HoldBenefitWithoutUsage || holdKeys(view, HoldBenefitWithoutUsage) != "u2" {
		t.Fatalf("a missing source row: %s", reasonsIn(view))
	}
	w.period("c1", "2026-03", 3, Facts{Recurring: "85", Amortized: "0", Lines: []Line{usedOn("c1", "u1", "acct-a", "85", "0", "100", ""), {Source: "u2", Kind: LineUnused, Commitment: "c1", Recurring: "0", Amortized: "0"}}})
	w.rows("payer-1", UsageRow{Key: "u1", ListCost: "100", Commitment: "c1"}, UsageRow{Key: "u2", ListCost: "1", Commitment: "c1"})
	if view := w.prepare(march); reasonsIn(view) != HoldUsageUnlinked {
		t.Fatalf("an unused line does not link a row: %s", reasonsIn(view))
	}
}

func TestAMovedMonthOutsideEveryScopeDoesNotCount(t *testing.T) {
	w := bareWorld(t)
	record(t, w.r, commitmentOf("c1", PaymentAll, "300", RecoveryCharged))
	record(t, w.r, onPayer("c9", "payer-2"))
	narrow := move(2, "2026-01-15", "payer-1")
	narrow.Scope, narrow.Accounts = ScopeAccounts, []string{"acct-a"}
	approved(t, w.r, "ws", "c1", narrow)
	v := move(3, "2026-02-10", "payer-2")
	v.Scope, v.Accounts = ScopeAccounts, []string{"acct-z"}
	approved(t, w.r, "ws", "c1", v)
	feb := func(account string) Facts {
		f := factsOf([]Line{usedOn("c1", "s-feb-"+account, account, "0", "100", "100", "u1")})
		f.Remaining = "100"
		return f
	}
	jan := factsOf([]Line{usedOn("c1", "s-jan", "acct-a", "0", "100", "100", "u1")})
	jan.Remaining = "200"
	w.period("c1", "2026-01", 1, jan)
	first := w.period("c1", "2026-02", 1, feb("acct-q"))
	if !hasReason(first, ReasonScopeMismatch) || !hasReason(first, ReasonPayerMovedInMonth) {
		t.Fatalf("feb: %v", first.Reasons)
	}
	march := factsOf([]Line{usedOn("c1", "s-mar", "acct-z", "0", "100", "100", "u3")})
	march.Remaining = "0"
	if state := w.period("c1", "2026-03", 1, march); !hasReason(state, ReasonPrepaidBalanceDiffers) {
		t.Fatalf("a month after a move outside every scope: %v", state.Reasons)
	}
	if state := w.period("c1", "2026-02", 2, feb("acct-a")); !hasReason(state, ReasonScopeMismatch) {
		t.Fatalf("feb inside one payer's scope: %v", state.Reasons)
	}
	if state := w.period("c1", "2026-03", 2, march); hasReason(state, ReasonPrepaidBalanceDiffers) {
		t.Fatalf("a month after a move inside a scope: %v", state.Reasons)
	}
}
