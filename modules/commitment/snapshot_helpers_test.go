package commitment

import (
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

var testProfileValue = func() decimal.Profile {
	made, _ := decimal.NewProfile(decimal.ProfileSpec{ID: "commit-test", Revision: "1", InputIntegerDigits: 14, InputScale: 8, ResultIntegerDigits: 16, ResultScale: 8, IntermediateDigits: 80})
	return made
}()

var march = SnapshotKey{Provider: "aws", Payer: "payer-1", Month: "2026-03"}

type world struct {
	t      *testing.T
	r      *Registry
	ports  Ports
	rights *fakeRights
	accts  *fakeAccounts
	comp   *fakeCompleteness
	rec    *fakeReconciliation
	usage  *fakeUsage
}

func bareWorld(t *testing.T) *world {
	t.Helper()
	limits := testLimits()
	limits.Commitments, limits.Lines = 12, 12
	r, err := NewRegistry(testProfile(t), limits, (&testClock{now: start}).read)
	if err != nil {
		t.Fatal(err)
	}
	ports, rights, accts := portsFor("ws")
	for _, actor := range []string{"olga", "oscar"} {
		rights.set("ws", actor, RightOperate, true)
	}
	for _, actor := range []string{"olga", "carol", "dave"} {
		rights.set("ws", actor, RightApprove, true)
	}
	w := &world{t: t, r: r, ports: ports, rights: rights, accts: accts,
		comp:  &fakeCompleteness{answers: map[string]CompletenessAnswer{}},
		rec:   &fakeReconciliation{answers: map[string]ReconcileAnswer{}},
		usage: &fakeUsage{answers: map[string]UsageAnswer{}}}
	w.ports.Completeness, w.ports.Reconciliation, w.ports.Usage = w.comp, w.rec, w.usage
	w.comp.answers["ws/count-1"] = CompletenessAnswer{Found: true, Counted: true, Usable: true, Run: "run-1", Manifest: "m-1"}
	for _, payer := range []string{"payer-1", "payer-2"} {
		w.rec.answers["ws/aws/"+payer+"/2026-03/USD"] = ReconcileAnswer{Ready: true, Runs: []ReconcileRun{{ID: "rc-" + payer, Verdict: "matched"}}}
		w.usage.answers["ws/aws/"+payer+"/2026-03"] = UsageAnswer{CountKey: "usage-" + payer, Run: "ur-1", Manifest: "um-1"}
	}
	w.rows("payer-1", UsageRow{Key: "u1", ListCost: "100", Commitment: "c1"}, UsageRow{Key: "u2", ListCost: "50", Commitment: "c1"})
	return w
}

func (w *world) rows(payer string, rows ...UsageRow) {
	key := "ws/aws/" + payer + "/2026-03"
	answer := w.usage.answers[key]
	answer.Rows = rows
	w.usage.answers[key] = answer
}

func usedOn(id, source, account, recurring, amortized, list, usage string) Line {
	return Line{Source: source, Kind: LineUsed, Commitment: id, Account: account, Recurring: recurring, Amortized: amortized, List: list, Usage: usage}
}

func factsOf(lines []Line, adjustments ...Adjustment) Facts {
	recurring, amortized := []string{}, []string{}
	for _, line := range lines {
		recurring, amortized = append(recurring, line.Recurring), append(amortized, line.Amortized)
	}
	rec, _ := format(sumOf(testProfileValue, recurring...))
	am, _ := format(sumOf(testProfileValue, amortized...))
	return Facts{Recurring: rec, Amortized: am, Lines: lines, Adjustments: adjustments, Source: SourceRef{CountKey: "count-1", Run: "run-1", Manifest: "m-1"}}
}

func baseLines() []Line {
	return []Line{usedOn("c1", "l1", "acct-a", "60", "0", "100", "u1"), usedOn("c1", "l2", "acct-b", "25", "0", "50", "u2")}
}

func (w *world) period(id, month string, number int, f Facts) RevisionState {
	w.t.Helper()
	if _, err := w.r.RecordPeriod("ws", id, month, number, f); err != nil {
		w.t.Fatalf("period %s %s %d: %v", id, month, number, err)
	}
	state, err := w.r.Seal("ws", id, month, number)
	if err != nil {
		w.t.Fatalf("seal %s %s %d: %v", id, month, number, err)
	}
	return state
}

func (w *world) input(in Input) InputView {
	w.t.Helper()
	view, err := w.r.ProposeInput("ws", in, w.ports)
	if err != nil {
		w.t.Fatalf("propose %s: %v", in.Kind, err)
	}
	done, err := approveInput(w.r, w.ports, view, "bob")
	if err != nil {
		w.t.Fatalf("approve %s: %v", in.Kind, err)
	}
	return done
}

func (w *world) inputs(payer string, kinds ...string) {
	w.t.Helper()
	for _, kind := range kinds {
		var in Input
		switch kind {
		case InputAttribution:
			in = attributionInput(1, "2026-01", "2026-12")
		case InputAllocation:
			in = allocationInput(1, "2026-01", "2026-12")
			in.Allocation = bear(BearMSP, "")
		default:
			in = Input{Kind: InputSale, Number: 1, From: "2026-01", To: "2026-12", Sales: []SalePolicy{costPlus("A", "0.1", false), costPlus("B", "0.1", false)}, Author: "alice"}
		}
		in.Provider, in.Payer = "aws", payer
		w.input(in)
	}
}

func ready(t *testing.T) *world {
	t.Helper()
	w := bareWorld(t)
	record(t, w.r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
	if state := w.period("c1", "2026-03", 1, factsOf(baseLines())); state.State != StateSealed {
		t.Fatalf("base seal: %v", state.Reasons)
	}
	w.inputs("payer-1", InputAttribution, InputAllocation, InputSale)
	return w
}

func (w *world) prepare(key SnapshotKey) SnapshotView {
	w.t.Helper()
	view, err := w.r.PrepareSnapshot("ws", key, "olga", w.ports)
	if err != nil {
		w.t.Fatalf("prepare %+v: %v", key, err)
	}
	return view
}

func (w *world) release(view SnapshotView, releaser string, acknowledge bool) (SnapshotView, error) {
	return w.r.ReleaseSnapshot("ws", view.SnapshotKey, view.Number, view.Digest, releaser, acknowledge, w.ports)
}

func reasonsIn(view SnapshotView) string {
	out := []string{}
	for _, hold := range view.Holds {
		out = append(out, hold.Reason)
	}
	return strings.Join(out, ",")
}

func holdKeys(view SnapshotView, reason string) string {
	for _, hold := range view.Holds {
		if hold.Reason == reason {
			return strings.Join(hold.Keys, ",")
		}
	}
	return ""
}

func (w *world) state(key SnapshotKey, number int) SnapshotView {
	w.t.Helper()
	view, err := w.r.Snapshot("ws", key, number)
	if err != nil {
		w.t.Fatal(err)
	}
	return view
}
