package commitment

import (
	"errors"
	"strings"
	"testing"
)

func (w *world) released(releaser string) SnapshotView {
	w.t.Helper()
	view := w.prepare(march)
	if !view.Complete {
		w.t.Fatalf("not complete: %s", reasonsIn(view))
	}
	done, err := w.release(view, releaser, false)
	if err != nil {
		w.t.Fatalf("release: %v", err)
	}
	return done
}

func (w *world) staleBy(view SnapshotView, cause string) {
	w.t.Helper()
	got := w.state(view.SnapshotKey, view.Number)
	if got.State != SnapshotStale || got.StaleCause != cause {
		w.t.Fatalf("want stale by %s: %s %s", cause, got.State, got.StaleCause)
	}
}

func TestWritesMarkAReleasedSnapshotStaleInTheSameCall(t *testing.T) {
	w := ready(t)
	view := w.released("carol")
	if _, err := w.r.RecordPeriod("ws", "c1", "2026-02", 1, factsOf([]Line{usedOn("c1", "f1", "acct-a", "1", "0", "1", "uf")})); err != nil {
		t.Fatal(err)
	}
	w.staleBy(view, StaleRevision)
	view = w.released("carol")
	if _, err := w.r.Seal("ws", "c1", "2026-02", 1); err != nil {
		t.Fatal(err)
	}
	w.staleBy(view, StaleSeal)
	view = w.released("carol")
	if _, err := w.r.RecordPeriod("ws", "c1", "2026-04", 1, factsOf([]Line{usedOn("c1", "a1", "acct-a", "1", "0", "1", "ua")})); err != nil {
		t.Fatal(err)
	}
	if got := w.state(march, view.Number); got.State != SnapshotReleased {
		t.Fatalf("a later month is not cited: %s", got.State)
	}
	in := attributionInput(2, "2026-01", "2026-12")
	in.Supersedes = 1
	w.input(in)
	w.staleBy(view, StaleInput)
	view = w.released("carol")
	d := Dismissal{Provider: "aws", Payer: "payer-1", Month: "2026-03", Finding: HoldUsageUnlinked, Key: "u7", Code: CodeKnownGap, Author: "alice"}
	pending, _ := w.r.DismissFinding("ws", d, w.ports)
	if got := w.state(march, view.Number); got.State != SnapshotReleased {
		t.Fatal("a pending dismissal is not cited")
	}
	if _, err := w.r.ApproveDismissal("ws", d, pending.Digest, "dave", w.ports); err != nil {
		t.Fatal(err)
	}
	w.staleBy(view, StaleDismissal)
	view = w.released("carol")
	marked, err := w.r.Restale("ws", "count-1", "normalize_superseded")
	if err != nil || len(marked) != 1 || marked[0] != march {
		t.Fatalf("restale: %v %v", marked, err)
	}
	w.staleBy(view, "normalize_superseded")
	view = w.released("carol")
	if marked, _ := w.r.Restale("ws", "count-9", "normalize_superseded"); len(marked) != 0 {
		t.Fatal("an uncited key marks nothing")
	}
	for _, key := range []string{"rc-payer-1", "usage-payer-1", "ur-1"} {
		if marked, _ := w.r.Restale("ws", key, "reconcile_changed"); len(marked) != 1 {
			t.Fatalf("restale by %s", key)
		}
		view = w.released("carol")
	}
	approved(t, w.r, "ws", "c1", Version{Number: 2, From: "2026-03-01", Payer: "payer-1", Scope: ScopePayerShared, End: "2026-12-31", State: TermActive, Author: "alice"})
	w.staleBy(view, StaleVersion)
	w.period("c1", "2026-03", 2, factsOf(baseLines()))
	view = w.released("carol")
	approved(t, w.r, "ws", "c1", Version{Number: 3, From: "2026-04-01", Payer: "payer-1", Scope: ScopePayerShared, End: "2026-12-31", State: TermActive, Author: "alice"})
	if got := w.state(march, view.Number); got.State != SnapshotReleased {
		t.Fatal("a version that does not change the month is not stale")
	}
	if _, err := w.r.Restale("ws", "bad key", "x"); kind(err) != "invalid" {
		t.Fatalf("restale form: %v", err)
	}
}

func TestARecoveryEntryMarksStaleAndSeparatesTheReleaser(t *testing.T) {
	w := bareWorld(t)
	record(t, w.r, commitmentOf("c1", PaymentAll, "1200", RecoveryRecovered))
	approved(t, w.r, "ws", "c1", Version{Number: 2, From: "2026-03-01", Payer: "payer-1", Scope: ScopePayerShared, End: "2026-12-31", State: TermActive, Author: "alice", RecoveredCustomers: []string{"A"}})
	w.period("c1", "2026-03", 1, factsOf([]Line{usedOn("c1", "l1", "acct-a", "0", "100", "100", "u1"), usedOn("c1", "l2", "acct-b", "0", "25", "50", "u2")}))
	w.inputs("payer-1", InputAttribution, InputAllocation, InputSale)
	view := w.released("carol")
	if _, err := w.r.RecordRecovery("ws", "c1", entry("e1", "A", "50"), "erin"); err != nil {
		t.Fatal(err)
	}
	if got := w.state(march, view.Number); got.State != SnapshotReleased {
		t.Fatal("a pending entry is not cited")
	}
	if _, err := w.r.ApproveRecovery("ws", "c1", "e1", "frank"); err != nil {
		t.Fatal(err)
	}
	w.staleBy(view, StaleRecovery)
	w.rights.set("ws", "frank", RightApprove, true)
	next := w.prepare(march)
	if _, err := w.release(next, "frank", false); refusal(err) != ReasonSelfApproval {
		t.Fatalf("the recovery approver releases: %v", err)
	}
	view, err := w.release(next, "carol", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.r.ReverseRecovery("ws", "c1", "e1", "erin"); err != nil {
		t.Fatal(err)
	}
	w.staleBy(view, StaleRecovery)
	view = w.released("carol")
	if _, err := w.r.ApproveReversal("ws", "c1", "e1", "frank"); err != nil {
		t.Fatal(err)
	}
	w.staleBy(view, StaleRecovery)
	view = w.released("carol")
	stored := view.StoredAllocations()
	balances, err := w.r.RecoveryBalances("ws", "c1", stored...)
	if err != nil || !balances.Complete || len(balances.Customers) != 1 || balances.Customers[0].Share != "100" || balances.Customers[0].Unrecovered != "100" {
		t.Fatalf("balances: %+v %v", balances, err)
	}
	if got, err := w.r.RecoveryBalances("ws", "c1"); err != nil || got.Complete || got.Customers[0].Share != "0" {
		t.Fatalf("no allocation is incomplete, never zero by default: %+v %v", got, err)
	}
	w.period("c1", "2026-04", 1, factsOf([]Line{usedOn("c1", "a1", "acct-a", "0", "100", "100", "u1")}))
	if got, _ := w.r.RecoveryBalances("ws", "c1", stored...); got.Complete {
		t.Fatal("a sealed month left out is incomplete")
	}
	w.period("c1", "2026-03", 2, factsOf([]Line{usedOn("c1", "l1", "acct-a", "0", "90", "100", "u1"), usedOn("c1", "l2", "acct-b", "0", "25", "50", "u2")}))
	if _, err := w.r.RecoveryBalances("ws", "c1", stored...); kind(err) != "conflict" {
		t.Fatalf("an allocation of an older revision: %v", err)
	}
	if _, err := w.r.RecoveryBalances("ws", "c9", stored...); kind(err) != "not_found" {
		t.Fatalf("another commitment: %v", err)
	}
	if _, err := w.r.RecoveryBalances("ws", "c1", Allocation{}); kind(err) != "invalid" {
		t.Fatalf("an unmade allocation: %v", err)
	}
}

func TestAChangeBetweenPrepareAndReleaseIsStale(t *testing.T) {
	w := ready(t)
	view := w.prepare(march)
	if _, err := w.r.RecordPeriod("ws", "c1", "2026-03", 2, factsOf(baseLines())); err != nil {
		t.Fatal(err)
	}
	if _, err := w.release(view, "carol", false); refusal(err) != ReasonEvidenceStale {
		t.Fatalf("a changed revision: %v", err)
	}
	w.r.Seal("ws", "c1", "2026-03", 2)
	view = w.prepare(march)
	in := saleInput(1, "2026-01", "2026-12")
	in.Number, in.Supersedes = 2, 1
	in.Sales = []SalePolicy{costPlus("A", "0.2", false), costPlus("B", "0.1", false)}
	w.input(in)
	if _, err := w.release(view, "carol", false); refusal(err) != ReasonEvidenceStale {
		t.Fatalf("a superseded input: %v", err)
	}
	w.usage.during = func() {
		if _, err := w.r.RecordPeriod("ws", "c1", "2026-03", 3, factsOf(baseLines())); err != nil {
			t.Error(err)
		}
	}
	before, _ := w.r.Snapshots("ws", march)
	if _, err := w.r.PrepareSnapshot("ws", march, "olga", w.ports); refusal(err) != ReasonEvidenceStale {
		t.Fatalf("a revision moved while the ports were asked: %v", err)
	}
	if after, _ := w.r.Snapshots("ws", march); len(after) != len(before) {
		t.Fatal("a stale prepare writes nothing")
	}
}

func TestPortsAndRightsGatePrepare(t *testing.T) {
	w := ready(t)
	w.comp.fail = true
	if _, err := w.r.PrepareSnapshot("ws", march, "olga", w.ports); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("completeness down: %v", err)
	}
	w.comp.fail = false
	w.rec.fail = true
	if _, err := w.r.PrepareSnapshot("ws", march, "olga", w.ports); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("reconciliation down: %v", err)
	}
	w.rec.fail = false
	w.accts.fail = true
	if _, err := w.r.PrepareSnapshot("ws", march, "olga", w.ports); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("accounts down: %v", err)
	}
	w.accts.fail = false
	w.usage.fail = true
	if _, err := w.r.PrepareSnapshot("ws", march, "olga", w.ports); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("usage down: %v", err)
	}
	w.usage.fail = false
	if _, err := w.r.PrepareSnapshot("ws", march, "carol", w.ports); refusal(err) != ReasonRightMissing {
		t.Fatalf("a preparer without operate: %v", err)
	}
	if list, _ := w.r.Snapshots("ws", march); len(list) != 0 {
		t.Fatal("a refused prepare writes nothing")
	}
	if _, err := w.r.PrepareSnapshot("ws", SnapshotKey{Provider: "aws", Payer: "payer-1", Month: "2027-03"}, "olga", w.ports); kind(err) != "not_found" {
		t.Fatalf("a month without commitments: %v", err)
	}
	w.rights.set("other", "olga", RightOperate, true)
	if _, err := w.r.PrepareSnapshot("other", march, "olga", w.ports); kind(err) != "not_found" {
		t.Fatalf("another workspace: %v", err)
	}
	if _, err := w.r.PrepareSnapshot("ws", SnapshotKey{Provider: "aws", Payer: "payer-1", Month: "2026-13"}, "olga", w.ports); kind(err) != "invalid" {
		t.Fatalf("form: %v", err)
	}
	for _, asked := range append(append(w.comp.asked, w.rec.asked...), w.usage.asked...) {
		if !strings.HasPrefix(asked, "ws/") {
			t.Fatalf("asked outside the workspace: %s", asked)
		}
	}
}

func TestALossNeedsAcknowledgement(t *testing.T) {
	w := bareWorld(t)
	record(t, w.r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
	w.period("c1", "2026-03", 1, factsOf([]Line{usedOn("c1", "l1", "acct-a", "60", "0", "50", "u1"), usedOn("c1", "l2", "acct-b", "25", "0", "50", "u2")}))
	w.inputs("payer-1", InputAttribution, InputAllocation)
	w.input(Input{Kind: InputSale, Provider: "aws", Payer: "payer-1", Number: 1, From: "2026-01", To: "2026-12", Sales: []SalePolicy{share("A", "0.5"), share("B", "0.5")}, Author: "alice"})
	w.rows("payer-1", UsageRow{Key: "u1", ListCost: "50", Commitment: "c1"}, UsageRow{Key: "u2", ListCost: "50", Commitment: "c1"})
	view := w.prepare(march)
	if !view.Complete || !view.LossToAcknowledge {
		t.Fatalf("loss: %s %+v", reasonsIn(view), view.Sales)
	}
	if _, err := w.release(view, "carol", false); refusal(err) != ReasonAcknowledgeLoss {
		t.Fatalf("release without acknowledgement: %v", err)
	}
	done, err := w.release(view, "carol", true)
	if err != nil || !done.AcknowledgedLoss {
		t.Fatalf("acknowledged: %+v %v", done, err)
	}
}

func TestWithdrawAndTheSnapshotLimit(t *testing.T) {
	w := ready(t)
	view := w.released("carol")
	if _, err := w.r.WithdrawSnapshot("ws", march, view.Number, "carol", w.ports); refusal(err) != ReasonRightMissing {
		t.Fatalf("withdraw without operate: %v", err)
	}
	done, err := w.r.WithdrawSnapshot("ws", march, view.Number, "oscar", w.ports)
	if err != nil || done.State != SnapshotWithdrawn {
		t.Fatalf("withdraw: %+v %v", done, err)
	}
	if again, err := w.r.WithdrawSnapshot("ws", march, view.Number, "oscar", w.ports); err != nil || again.State != SnapshotWithdrawn {
		t.Fatalf("repeat: %v", err)
	}
	next := w.released("carol")
	if got := w.state(march, view.Number); got.State != SnapshotWithdrawn || next.State != SnapshotReleased {
		t.Fatal("a withdrawn snapshot is not marked stale by a newer release")
	}
	replaced := w.prepare(march)
	w.prepare(march)
	if _, err := w.r.WithdrawSnapshot("ws", march, replaced.Number, "oscar", w.ports); kind(err) != "rejected" {
		t.Fatalf("withdraw a replaced snapshot: %v", err)
	}
	if _, err := w.r.WithdrawSnapshot("ws", march, 99, "oscar", w.ports); kind(err) != "not_found" {
		t.Fatalf("withdraw nothing: %v", err)
	}
	limits := testLimits()
	limits.Snapshots = 2
	small := ready(t)
	small.r.limits.Snapshots = 2
	small.prepare(march)
	small.prepare(march)
	if _, err := small.r.PrepareSnapshot("ws", march, "olga", small.ports); kind(err) != "limit" {
		t.Fatalf("over the limit: %v", err)
	}
	limits.Snapshots = -1
	if _, err := NewRegistry(testProfile(t), limits, (&testClock{now: start}).read); err == nil {
		t.Fatal("a negative snapshot limit")
	}
}
