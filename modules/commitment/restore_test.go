package commitment

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

var fixedZone = time.FixedZone("plus-one", 3600)

type memory struct {
	mu     sync.Mutex
	bodies [][]byte
	refuse error
	calls  int
}

func (m *memory) Record(ops []Op) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls++
	if m.refuse != nil {
		return m.refuse
	}
	for _, op := range ops {
		body, err := json.Marshal(op)
		if err != nil {
			return err
		}
		m.bodies = append(m.bodies, body)
	}
	return nil
}

func (m *memory) ops(t testing.TB) []Op {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Op{}
	for _, body := range m.bodies {
		op, err := DecodeOp(body)
		if err != nil {
			t.Fatalf("decode %s: %v", body, err)
		}
		out = append(out, op)
	}
	return out
}

func (m *memory) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.bodies)
}

func journaled(t *testing.T) (*world, *memory) {
	t.Helper()
	w := bareWorld(t)
	rec := &memory{}
	if err := w.r.Restore(nil, rec); err != nil {
		t.Fatal(err)
	}
	return w, rec
}

func freshLike(t testing.TB) *Registry {
	t.Helper()
	limits := testLimits()
	limits.Commitments, limits.Lines = 12, 12
	r, err := NewRegistry(testProfile(t), limits, (&testClock{now: start}).read)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func restoredFrom(t testing.TB, ops []Op) (*Registry, error) {
	t.Helper()
	r := freshLike(t)
	return r, r.Restore(ops, &memory{})
}

func encoded(t testing.TB, value any) string {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func dump(t testing.TB, r *Registry) string {
	t.Helper()
	var b strings.Builder
	line := func(parts ...any) {
		for _, part := range parts {
			b.WriteString(encoded(t, part))
			b.WriteByte(' ')
		}
		b.WriteByte('\n')
	}
	r.mu.Lock()
	names := []string{}
	for name := range r.workspaces {
		names = append(names, name)
	}
	r.mu.Unlock()
	sort.Strings(names)
	for _, ws := range names {
		s := r.workspaces[ws]
		s.mu.Lock()
		ids := sortedIDs(s.commitments)
		months := map[string][]string{}
		for _, id := range ids {
			for month := range s.commitments[id].periods {
				months[id] = append(months[id], month)
			}
			sort.Strings(months[id])
		}
		inputs := []inputKey{}
		for key := range s.inputs {
			inputs = append(inputs, key)
		}
		sort.Slice(inputs, func(a, b int) bool { return fmt.Sprint(inputs[a]) < fmt.Sprint(inputs[b]) })
		keys := []SnapshotKey{}
		for key := range s.snapshots {
			keys = append(keys, key)
		}
		sort.Slice(keys, func(a, b int) bool { return keyLess(keys[a], keys[b]) })
		dismissals := []SnapshotKey{}
		for key := range s.dismissals {
			dismissals = append(dismissals, SnapshotKey{Provider: key.provider, Payer: key.payer, Month: key.month})
		}
		sort.Slice(dismissals, func(a, b int) bool { return keyLess(dismissals[a], dismissals[b]) })
		internal := []string{}
		for _, key := range keys {
			for _, snap := range s.snapshots[key] {
				internal = append(internal, fmt.Sprint(key, snap.number, snap.state, sortedSet(snap.portKeys), sortedSet(snap.unknown), s.released[key] == snap))
			}
		}
		s.mu.Unlock()
		line(ws, internal)
		for _, id := range ids {
			c, err := r.Commitment(ws, id)
			versions, errV := r.Versions(ws, id)
			ledger, errL := r.Recovery(ws, id)
			prepaid, errP := r.PrepaidBalance(ws, id)
			line(id, c, err, versions, errV, ledger, errL, prepaid, errP)
			for _, month := range months[id] {
				revisions, errR := r.Revisions(ws, id, month)
				current, errC := r.Current(ws, id, month)
				line(month, revisions, errR, current, errC)
				for _, rev := range revisions {
					p, err := r.Revision(ws, id, month, rev.Revision)
					line(p.digest, p.facts, p.versions, p.recovered, p.allRecover, err)
				}
			}
		}
		for _, key := range inputs {
			views, err := r.InputVersions(ws, key.kind, key.provider, key.payer)
			line(key.kind, views, err)
		}
		for _, key := range dismissals {
			views, err := r.Dismissals(ws, key.Provider, key.Payer, key.Month)
			line(key, views, err)
		}
		for _, key := range keys {
			views, err := r.Snapshots(ws, key)
			month, errM := r.PayerMonth(ws, key)
			line(key, views, err, month, errM)
			for _, view := range views {
				for _, a := range view.StoredAllocations() {
					line(a.View())
				}
			}
		}
	}
	return b.String()
}

func sortedSet(set map[string]bool) []string {
	out := []string{}
	for key := range set {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

func kindsIn(ops []Op) map[string]int {
	out := map[string]int{}
	for _, op := range ops {
		out[op.Kind]++
	}
	return out
}

func journey(t *testing.T) (*world, *memory) {
	t.Helper()
	w, rec := journaled(t)
	record(t, w.r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
	if state := w.period("c1", "2026-03", 1, factsOf(baseLines())); state.State != StateSealed {
		t.Fatalf("base seal: %v", state.Reasons)
	}
	w.inputs("payer-1", InputAttribution, InputAllocation, InputSale)
	rejected := attributionInput(2, "2027-01", "2027-12")
	if _, err := w.r.ProposeInput("ws", rejected, w.ports); err != nil {
		t.Fatal(err)
	}
	if _, err := w.r.RejectInput("ws", InputAttribution, "aws", "payer-1", 2, "the mapping is <wrong> & \"old\"", "bob", w.ports); err != nil {
		t.Fatal(err)
	}
	withdrawn := attributionInput(3, "2027-01", "2027-12")
	if _, err := w.r.ProposeInput("ws", withdrawn, w.ports); err != nil {
		t.Fatal(err)
	}
	if _, err := w.r.WithdrawInput("ws", InputAttribution, "aws", "payer-1", 3, "alice"); err != nil {
		t.Fatal(err)
	}
	recovered := commitmentOf("g1", PaymentAll, "1200", RecoveryRecovered)
	recovered.Provider = "gcp"
	record(t, w.r, recovered)
	approved(t, w.r, "ws", "g1", Version{Number: 2, From: "2026-02-01", Payer: "payer-1", Scope: ScopeAccounts, Accounts: []string{"acct-b", "acct-a"}, End: "2026-12-31",
		State: TermActive, Author: "alice", RecoveredCustomers: []string{"A"}})
	if _, err := w.r.ProposeVersion("ws", "g1", move(3, "2026-05-01", "payer-1")); err != nil {
		t.Fatal(err)
	}
	if _, err := w.r.WithdrawVersion("ws", "g1", 3, "alice"); err != nil {
		t.Fatal(err)
	}
	for _, step := range []func() (RecoveryView, error){
		func() (RecoveryView, error) { return w.r.RecordRecovery("ws", "g1", entry("e1", "A", "100"), "alice") },
		func() (RecoveryView, error) { return w.r.ApproveRecovery("ws", "g1", "e1", "bob") },
		func() (RecoveryView, error) { return w.r.ReverseRecovery("ws", "g1", "e1", "alice") },
		func() (RecoveryView, error) { return w.r.ApproveReversal("ws", "g1", "e1", "bob") },
	} {
		if _, err := step(); err != nil {
			t.Fatal(err)
		}
	}
	w.rows("payer-1", UsageRow{Key: "u1", ListCost: "100", Commitment: "c1"}, UsageRow{Key: "u2", ListCost: "50", Commitment: "c1"}, UsageRow{Key: "u9", ListCost: "1", Commitment: "zz"})
	d := Dismissal{Provider: "aws", Payer: "payer-1", Month: "2026-03", Finding: HoldUnknownCommitment, Key: "u9", Code: CodeOutsidePlatform, Author: "alice"}
	view, err := w.r.DismissFinding("ws", d, w.ports)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.r.ApproveDismissal("ws", d, view.Digest, "bob", w.ports); err != nil {
		t.Fatal(err)
	}
	w.released("carol")
	spare := w.prepare(march)
	if _, err := w.r.WithdrawSnapshot("ws", march, spare.Number, "oscar", w.ports); err != nil {
		t.Fatal(err)
	}
	w.prepare(march)
	if marked, err := w.r.Restale("ws", "count-1", "normalize_superseded"); err != nil || len(marked) != 1 {
		t.Fatalf("restale: %v %v", marked, err)
	}
	return w, rec
}

func TestEveryOpKindRestoresToEqualReads(t *testing.T) {
	w, rec := journey(t)
	ops := rec.ops(t)
	kinds := kindsIn(ops)
	for _, want := range []string{OpCommitment, OpVersion, OpVersionApproval, OpVersionWithdrawal, OpPeriod, OpSeal, OpInput, OpInputApproval, OpInputRejection,
		OpInputWithdrawal, OpRecovery, OpRecoveryApproval, OpRecoveryReversal, OpReversalApproval, OpDismissal, OpDismissalApproval, OpSnapshotPrepare,
		OpSnapshotRelease, OpSnapshotWithdraw, OpRestale, OpPart} {
		if kinds[want] == 0 {
			t.Errorf("no %s op", want)
		}
	}
	asked := len(w.usage.asked) + len(w.comp.asked) + len(w.rec.asked)
	restored, err := restoredFrom(t, ops)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := dump(t, restored), dump(t, w.r); got != want {
		t.Fatalf("restored reads differ:\n%s\nlive:\n%s", got, want)
	}
	if len(w.usage.asked)+len(w.comp.asked)+len(w.rec.asked) != asked {
		t.Fatal("replay asked a port again")
	}
	if restored.Failed() || !restored.restored || restored.replaying {
		t.Fatal("a restored registry is open")
	}
	if _, err := restored.RecordCommitment("ws", commitmentOf("c7", PaymentNone, "0", RecoveryCharged)); err != nil {
		t.Fatalf("a restored registry takes writes: %v", err)
	}
	if again := restored.Restore(nil, &memory{}); !errors.Is(again, ErrConflict) {
		t.Fatalf("a second restore: %v", again)
	}
}

func TestRestoreNeedsAFreshRegistryAndARecorder(t *testing.T) {
	r := freshLike(t)
	var none *memory
	if err := r.Restore(nil, nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("no recorder: %v", err)
	}
	if err := r.Restore(nil, none); !errors.Is(err, ErrInvalid) {
		t.Fatalf("a nil recorder: %v", err)
	}
	record(t, r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
	if err := r.Restore(nil, &memory{}); !errors.Is(err, ErrConflict) {
		t.Fatalf("a used registry: %v", err)
	}
	failed := freshLike(t)
	failed.failed.Store(true)
	if err := failed.Restore(nil, &memory{}); !errors.Is(err, ErrConflict) {
		t.Fatalf("a failed registry: %v", err)
	}
	recorded := freshLike(t)
	recorded.recorder = &memory{}
	if err := recorded.Restore(nil, &memory{}); !errors.Is(err, ErrConflict) {
		t.Fatalf("a registry with a recorder: %v", err)
	}
}

func TestARecorderRefusalIsCleanAndAFailureCloses(t *testing.T) {
	w, rec := journaled(t)
	rec.refuse = fmt.Errorf("full: %w", ErrNotRecorded)
	if _, err := w.r.RecordCommitment("ws", commitmentOf("c1", PaymentNone, "0", RecoveryCharged)); !errors.Is(err, ErrNotRecorded) {
		t.Fatalf("a refused record: %v", err)
	}
	if _, err := w.r.Commitment("ws", "c1"); kind(err) != "not_found" || w.r.Failed() {
		t.Fatalf("a refused write is not applied: %v", err)
	}
	rec.refuse = nil
	record(t, w.r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
	before := dump(t, w.r)
	rec.refuse = errors.New("disk gone")
	if _, err := w.r.RecordPeriod("ws", "c1", "2026-03", 1, factsOf(baseLines())); !errors.Is(err, ErrJournal) || !w.r.Failed() {
		t.Fatalf("a failed record: %v", err)
	}
	rec.refuse = nil
	calls := rec.calls
	if got := dump(t, w.r); got != before {
		t.Fatal("a failed write changed a read")
	}
	d := Dismissal{Provider: "aws", Payer: "payer-1", Month: "2026-03", Finding: HoldUnknownCommitment, Key: "u9", Code: CodeOutsidePlatform, Author: "alice"}
	for name, write := range map[string]func() error{
		"commitment": func() error {
			_, err := w.r.RecordCommitment("ws", commitmentOf("c2", PaymentNone, "0", RecoveryCharged))
			return err
		},
		"period":     func() error { _, err := w.r.RecordPeriod("ws", "c1", "2026-03", 1, factsOf(baseLines())); return err },
		"seal":       func() error { _, err := w.r.Seal("ws", "c1", "2026-03", 1); return err },
		"version":    func() error { _, err := w.r.ProposeVersion("ws", "c1", move(2, "2026-05-01", "payer-1")); return err },
		"approval":   func() error { _, err := w.r.ApproveVersion("ws", "c1", 2, "bob"); return err },
		"withdrawal": func() error { _, err := w.r.WithdrawVersion("ws", "c1", 2, "alice"); return err },
		"input": func() error {
			_, err := w.r.ProposeInput("ws", attributionInput(1, "2026-01", "2026-12"), w.ports)
			return err
		},
		"input approval": func() error {
			_, err := w.r.ApproveInput("ws", InputAttribution, "aws", "payer-1", 1, "d", "bob", w.ports)
			return err
		},
		"input rejection": func() error {
			_, err := w.r.RejectInput("ws", InputAttribution, "aws", "payer-1", 1, "no", "bob", w.ports)
			return err
		},
		"input withdrawal": func() error {
			_, err := w.r.WithdrawInput("ws", InputAttribution, "aws", "payer-1", 1, "alice")
			return err
		},
		"recovery": func() error { _, err := w.r.RecordRecovery("ws", "c1", entry("e1", "A", "1"), "alice"); return err },
		"recovery approval": func() error {
			_, err := w.r.ApproveRecovery("ws", "c1", "e1", "bob")
			return err
		},
		"dismissal":          func() error { _, err := w.r.DismissFinding("ws", d, w.ports); return err },
		"dismissal approval": func() error { _, err := w.r.ApproveDismissal("ws", d, "x", "bob", w.ports); return err },
		"prepare":            func() error { _, err := w.r.PrepareSnapshot("ws", march, "olga", w.ports); return err },
		"release":            func() error { _, err := w.r.ReleaseSnapshot("ws", march, 1, "x", "carol", false, w.ports); return err },
		"withdraw":           func() error { _, err := w.r.WithdrawSnapshot("ws", march, 1, "oscar", w.ports); return err },
		"restale":            func() error { _, err := w.r.Restale("ws", "count-1", "later"); return err },
	} {
		if err := write(); !errors.Is(err, ErrJournal) {
			t.Errorf("%s after a failure: %v", name, err)
		}
	}
	if rec.calls != calls {
		t.Fatal("a closed registry recorded")
	}
}

func TestAnOversizedRecordIsRefusedBeforeTheAppend(t *testing.T) {
	w, rec := journaled(t)
	at := start
	op := Op{Kind: OpRestale, At: at, Workspace: "ws", Reason: strings.Repeat("a", recordBound)}
	if err := w.r.note(op); !errors.Is(err, ErrNotRecorded) || rec.calls != 0 || w.r.Failed() {
		t.Fatalf("an oversized record: %v %d", err, rec.calls)
	}
	base, _ := json.Marshal(Op{Kind: OpRestale, At: at, Workspace: "ws", Reason: "x"})
	op.Reason = strings.Repeat("a", recordBound-len(base)+1)
	if err := w.r.note(op); err != nil || rec.calls != 1 {
		t.Fatalf("a record at the bound: %v", err)
	}
	op.Reason += "a"
	if err := w.r.note(op); !errors.Is(err, ErrNotRecorded) || rec.calls != 1 {
		t.Fatalf("one byte over the bound: %v", err)
	}
	unrecorded := bareWorld(t)
	if err := unrecorded.r.note(op); !errors.Is(err, ErrNotRecorded) {
		t.Fatalf("the bound holds without a recorder: %v", err)
	}
}

func TestTheLargestRecordsFitTheBound(t *testing.T) {
	id := strings.Repeat("i", maxIDBytes)
	number := "1" + strings.Repeat("0", maxNumberBytes-1)
	lines := []PartLine{}
	for index := 0; index < PartSize; index++ {
		lines = append(lines, PartLine{Line: &LineRecord{Source: id, Kind: LineUsed, Commitment: id, Account: id, Recurring: number, Amortized: number, List: number, Usage: id}})
	}
	ops := split(Op{Kind: OpPeriod, At: start, Workspace: id, Actor: id, ID: id, Month: "2026-03", Number: 1000, Facts: &FactsRecord{Recurring: number, Amortized: number,
		Remaining: number, Source: SourceRecord{CountKey: id, Run: id, Manifest: id}}, Result: &ResultRecord{Digest: strings.Repeat("f", 64)}}, lines)
	ops = append(ops, Op{Kind: OpInputRejection, At: start, Workspace: id, Actor: id, InputKind: InputAttribution, Provider: id, Payer: id, Number: 1000,
		Reason: strings.Repeat(" <", maxReasonBytes/4)})
	for _, op := range ops {
		body, _ := json.Marshal(op)
		if len(body) > recordBound {
			t.Fatalf("a %s record of %d bytes is over the bound %d", op.Kind, len(body), recordBound)
		}
	}
	if len(ops) != 3 || ops[0].Parts != 1 || ops[1].Part.Index != 1 || len(ops[1].Part.Lines) != PartSize {
		t.Fatalf("parts: %d", len(ops))
	}
	if more := split(Op{Kind: OpPeriod}, append(lines, lines[0])); len(more) != 3 || more[0].Parts != 2 || len(more[2].Part.Lines) != 1 || more[2].Part.Index != 2 {
		t.Fatal("a 251st line opens a second part")
	}
	if none := split(Op{Kind: OpSeal}, nil); len(none) != 1 || none[0].Parts != 0 {
		t.Fatal("an op without lines has no part")
	}
}

func TestDecodeOpIsStrict(t *testing.T) {
	if _, err := DecodeOp([]byte(`{"kind":"seal","at":"2026-11-13T03:00:00Z","workspace":"ws","actor":"","extra":1}`)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("an unknown member: %v", err)
	}
	if _, err := DecodeOp([]byte(`{"kind":"seal","at":"2026-11-13T03:00:00Z","workspace":"ws","actor":""} {}`)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("trailing data: %v", err)
	}
	if op, err := DecodeOp([]byte(`{"kind":"seal","at":"2026-11-13T03:00:00Z","workspace":"ws","actor":""}`)); err != nil || op.Kind != OpSeal {
		t.Fatalf("a record: %+v %v", op, err)
	}
}

func headerIndex(t *testing.T, ops []Op, kind string, nth int) int {
	t.Helper()
	for index, op := range ops {
		if op.Kind == kind {
			if nth == 0 {
				return index
			}
			nth--
		}
	}
	t.Fatalf("no %s", kind)
	return -1
}

func TestACorruptJournalFailsWithErrConfig(t *testing.T) {
	_, rec := journey(t)
	clean := func() []Op { return rec.ops(t) }
	prepare := headerIndex(t, clean(), OpSnapshotPrepare, 0)
	for name, corrupt := range map[string]func([]Op) []Op{
		"a missing part":       func(ops []Op) []Op { return append(ops[:prepare+1:prepare+1], ops[prepare+2:]...) },
		"a cut journal":        func(ops []Op) []Op { return ops[:prepare+1] },
		"a part without lines": func(ops []Op) []Op { ops[prepare+1].Part = nil; return ops },
		"a part out of order":  func(ops []Op) []Op { ops[prepare+1].Part.Index = 2; return ops },
		"a part as a header":   func(ops []Op) []Op { return append([]Op{ops[prepare+1]}, ops...) },
		"a header with a part": func(ops []Op) []Op { ops[0].Part = &Part{Index: 1}; return ops },
		"negative parts":       func(ops []Op) []Op { ops[0].Parts = -1; return ops },
		"a changed digest": func(ops []Op) []Op {
			ops[headerIndex(t, ops, OpPeriod, 0)].Result.Digest = strings.Repeat("0", 64)
			return ops
		},
		"a changed seal": func(ops []Op) []Op {
			ops[headerIndex(t, ops, OpSeal, 0)].Result.State = StateHeld
			return ops
		},
		"a changed usage row": func(ops []Op) []Op {
			for index := range ops[prepare+1].Part.Lines {
				if row := ops[prepare+1].Part.Lines[index].Row; row != nil {
					row.ListCost = "99"
				}
			}
			return ops
		},
		"a revoked right": func(ops []Op) []Op {
			ops[prepare+1].Part.Lines[0].Answer.Held = false
			return ops
		},
		"another port question": func(ops []Op) []Op {
			ops[prepare+1].Part.Lines[0].Answer.Args = []string{"mallory", RightOperate}
			return ops
		},
		"an unasked answer": func(ops []Op) []Op {
			lines := &ops[prepare+1].Part.Lines
			*lines = append(*lines, PartLine{Answer: &AnswerRecord{Port: portRights, Args: []string{"x", "y"}, Held: true}})
			return ops
		},
		"another workspace's answer": func(ops []Op) []Op { ops[prepare+1].Workspace = "other"; return ops },
		"a repeated write":           func(ops []Op) []Op { return append(ops[:1:1], ops...) },
		"an approval first": func(ops []Op) []Op {
			index := headerIndex(t, ops, OpVersionApproval, 0)
			return append([]Op{ops[index]}, ops...)
		},
		"an unknown kind":   func(ops []Op) []Op { ops[0].Kind = "rename"; return ops },
		"a missing payload": func(ops []Op) []Op { ops[0].Commitment = nil; return ops },
		"no time":           func(ops []Op) []Op { ops[0].At = time.Time{}; return ops },
		"a time going back": func(ops []Op) []Op {
			index := headerIndex(t, ops, OpSeal, 0)
			ops[index].At = ops[index-1].At.Add(-1)
			return ops
		},
		"a missing answer": func(ops []Op) []Op {
			lines := &ops[prepare+1].Part.Lines
			*lines = (*lines)[:len(*lines)-1]
			for len(*lines) > 0 && (*lines)[len(*lines)-1].Answer == nil {
				*lines = (*lines)[:len(*lines)-1]
			}
			*lines = (*lines)[:len(*lines)-1]
			return ops
		},
		"a payload line after an answer": func(ops []Op) []Op {
			lines := &ops[prepare+1].Part.Lines
			*lines = append(*lines, PartLine{Account: "acct-a"})
			return ops
		},
		"a version without its payload": func(ops []Op) []Op { ops[headerIndex(t, ops, OpVersion, 0)].Version = nil; return ops },
		"a period without its payload":  func(ops []Op) []Op { ops[headerIndex(t, ops, OpPeriod, 0)].Facts = nil; return ops },
		"an input without its payload":  func(ops []Op) []Op { ops[headerIndex(t, ops, OpInput, 0)].Input = nil; return ops },
		"a recovery without its payload": func(ops []Op) []Op {
			ops[headerIndex(t, ops, OpRecovery, 0)].Recovery = nil
			return ops
		},
		"a dismissal without its payload": func(ops []Op) []Op {
			ops[headerIndex(t, ops, OpDismissal, 0)].Dismissal = nil
			return ops
		},
		"a dismissal approval without its payload": func(ops []Op) []Op {
			ops[headerIndex(t, ops, OpDismissalApproval, 0)].Dismissal = nil
			return ops
		},
		"a local time":        func(ops []Op) []Op { ops[0].At = ops[0].At.In(fixedZone); return ops },
		"another actor":       func(ops []Op) []Op { ops[headerIndex(t, ops, OpSnapshotRelease, 0)].Actor = "olga"; return ops },
		"an unpaired version": func(ops []Op) []Op { ops[headerIndex(t, ops, OpVersion, 0)].Version.Author = "bob"; return ops },
		"a payload in a part": func(ops []Op) []Op { ops[prepare+1].Facts = &FactsRecord{}; return ops },
	} {
		ops := corrupt(clean())
		r, err := restoredFrom(t, ops)
		if !errors.Is(err, ErrConfig) {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !r.Failed() {
			t.Errorf("%s: a failed restore leaves the registry open", name)
		}
		if _, err := r.RecordCommitment("fresh", commitmentOf("c1", PaymentNone, "0", RecoveryCharged)); !errors.Is(err, ErrJournal) {
			t.Errorf("%s: a write after a failed restore: %v", name, err)
		}
	}
}

func randomStep(w *world, rec *memory, random *rand.Rand) {
	ids := []string{"c1", "c2", "c3", "g1"}
	id := ids[random.Intn(len(ids))]
	months := []string{"2026-02", "2026-03"}
	month := months[random.Intn(len(months))]
	payers := []string{"payer-1", "payer-2"}
	payer := payers[random.Intn(len(payers))]
	key := SnapshotKey{Provider: "aws", Payer: payer, Month: "2026-03"}
	if random.Intn(12) == 0 {
		rec.refuse = ErrNotRecorded
		defer func() { rec.refuse = nil }()
	}
	switch random.Intn(13) {
	case 0:
		c := commitmentOf(id, PaymentAll, "300", []string{RecoveryCharged, RecoveryRecovered}[random.Intn(2)])
		c.PayerAccount = payer
		w.r.RecordCommitment("ws", c)
	case 1:
		revisions, _ := w.r.Revisions("ws", id, month)
		lines := []Line{}
		for index, account := range []string{"acct-a", "acct-b"} {
			if random.Intn(3) > 0 {
				usage := []string{"u1", "u2", ""}[random.Intn(3)]
				lines = append(lines, usedOn(id, fmt.Sprintf("%s-%s-%d", id, month, index), account, "1", fmt.Sprint(random.Intn(120)), "100", usage))
			}
		}
		w.r.RecordPeriod("ws", id, month, len(revisions)+1, factsOf(lines))
		if random.Intn(2) == 0 {
			w.r.Seal("ws", id, month, len(revisions)+1)
		}
	case 2:
		w.r.Seal("ws", id, month, 1+random.Intn(3))
	case 3:
		versions, err := w.r.Versions("ws", id)
		if err != nil {
			return
		}
		number := 1
		for _, view := range versions.Versions {
			if view.Status == VersionEffective {
				number++
			}
		}
		v := move(number, fmt.Sprintf("2026-%02d-%02d", 3+number, 1+random.Intn(28)), payers[random.Intn(2)])
		if random.Intn(2) == 0 {
			v.RecoveredCustomers = []string{"A"}
		}
		w.r.ProposeVersion("ws", id, v)
		switch random.Intn(3) {
		case 0:
			w.r.ApproveVersion("ws", id, number, "bob")
		case 1:
			w.r.WithdrawVersion("ws", id, number, "alice")
		}
	case 4:
		kinds := []string{InputAttribution, InputAllocation, InputSale}
		kindOf := kinds[random.Intn(3)]
		log, _ := w.r.InputVersions("ws", kindOf, "aws", payer)
		var in Input
		switch kindOf {
		case InputAttribution:
			in = attributionInput(len(log)+1, "2026-01", "2026-12")
		case InputAllocation:
			in = allocationInput(len(log)+1, "2026-01", "2026-12")
		default:
			in = saleInput(len(log)+1, "2026-01", "2026-12")
		}
		in.Payer = payer
		view, err := w.r.ProposeInput("ws", in, w.ports)
		if err != nil {
			return
		}
		switch random.Intn(4) {
		case 0, 1:
			approveInput(w.r, w.ports, view, "bob")
		case 2:
			w.r.RejectInput("ws", kindOf, "aws", payer, view.Number, "not this one", "bob", w.ports)
		default:
			w.r.WithdrawInput("ws", kindOf, "aws", payer, view.Number, "alice")
		}
	case 5:
		d := Dismissal{Provider: "aws", Payer: payer, Month: "2026-03", Finding: HoldUnknownCommitment, Key: "u9", Code: CodeOutsidePlatform, Author: "alice"}
		if random.Intn(2) == 0 {
			d.Finding, d.Key, d.Code = HoldUsageUnlinked, "u8", CodeKnownGap
		}
		if view, err := w.r.DismissFinding("ws", d, w.ports); err == nil && random.Intn(3) > 0 {
			w.r.ApproveDismissal("ws", d, view.Digest, "bob", w.ports)
		}
	case 6, 7:
		w.r.PrepareSnapshot("ws", key, "olga", w.ports)
	case 8:
		views, _ := w.r.Snapshots("ws", key)
		if len(views) > 0 {
			view := views[len(views)-1]
			w.r.ReleaseSnapshot("ws", key, view.Number, view.Digest, []string{"carol", "dave"}[random.Intn(2)], random.Intn(2) == 0, w.ports)
		}
	case 9:
		views, _ := w.r.Snapshots("ws", key)
		if len(views) > 0 {
			w.r.WithdrawSnapshot("ws", key, 1+random.Intn(len(views)), "oscar", w.ports)
		}
	case 10:
		w.r.Restale("ws", []string{"count-1", "rc-payer-1", "usage-payer-2", "ur-1", "u1"}[random.Intn(5)], "port_changed")
	case 11:
		rows := []UsageRow{}
		for _, row := range []UsageRow{{Key: "u1", ListCost: "100", Commitment: "c1"}, {Key: "u2", ListCost: "50", Commitment: "c2"}, {Key: "u8", ListCost: "1", Commitment: "c1"},
			{Key: "u9", ListCost: "1", Commitment: "zz"}, {Key: "u7", ListCost: "", Commitment: ""}} {
			if random.Intn(2) == 0 {
				rows = append(rows, row)
			}
		}
		w.rows(payer, rows...)
		w.comp.answers["ws/count-1"] = CompletenessAnswer{Found: true, Counted: true, Usable: random.Intn(4) > 0, Run: "run-1", Manifest: "m-1"}
	default:
		entryID := fmt.Sprintf("e%d", random.Intn(3))
		status := ""
		if ledger, err := w.r.Recovery("ws", "g1"); err == nil {
			for _, view := range ledger.Entries {
				if view.Entry.ID == entryID {
					status = view.Status
				}
			}
		}
		switch status {
		case "":
			w.r.RecordRecovery("ws", "g1", entry(entryID, "A", fmt.Sprint(1+random.Intn(200))), "alice")
		case RecoveryPending:
			w.r.ApproveRecovery("ws", "g1", entryID, "bob")
		case RecoveryApproved:
			w.r.ReverseRecovery("ws", "g1", entryID, "alice")
		default:
			w.r.ApproveReversal("ws", "g1", entryID, "bob")
		}
	}
}

func TestReplayEqualsLiveOnRandomHistories(t *testing.T) {
	random := rand.New(rand.NewSource(6211))
	kinds := map[string]int{}
	for round := 0; round < 30; round++ {
		w, rec := journaled(t)
		record(t, w.r, onPayer("anchor", "payer-2"))
		record(t, w.r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
		w.period("c1", "2026-03", 1, factsOf(baseLines()))
		w.inputs("payer-1", InputAttribution, InputAllocation, InputSale)
		recovered := commitmentOf("g1", PaymentAll, "1200", RecoveryRecovered)
		recovered.Provider = "gcp"
		record(t, w.r, recovered)
		approved(t, w.r, "ws", "g1", Version{Number: 2, From: "2026-02-01", Payer: "payer-1", Scope: ScopePayerShared, End: "2026-12-31", State: TermActive, Author: "alice",
			RecoveredCustomers: []string{"A"}})
		dumps := map[int]string{rec.count(): dump(t, w.r)}
		for step := 0; step < 45; step++ {
			before := rec.count()
			randomStep(w, rec, random)
			if after := rec.count(); after != before {
				dumps[after] = dump(t, w.r)
			} else if got := dump(t, w.r); got != dumps[before] {
				t.Fatalf("round %d step %d: a write changed a read without a record", round, step)
			}
		}
		ops := rec.ops(t)
		for kind, count := range kindsIn(ops) {
			kinds[kind] += count
		}
		restored, err := restoredFrom(t, ops)
		if err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		if dump(t, restored) != dump(t, w.r) {
			t.Fatalf("round %d: restored reads differ", round)
		}
		boundaries := []int{}
		for boundary := range dumps {
			boundaries = append(boundaries, boundary)
		}
		sort.Ints(boundaries)
		for _, boundary := range []int{boundaries[random.Intn(len(boundaries))], boundaries[len(boundaries)/2]} {
			prefix, err := restoredFrom(t, ops[:boundary])
			if err != nil {
				t.Fatalf("round %d prefix %d: %v", round, boundary, err)
			}
			if dump(t, prefix) != dumps[boundary] {
				t.Fatalf("round %d prefix %d: reads differ from the live registry at that point", round, boundary)
			}
		}
	}
	for _, want := range []string{OpSnapshotRelease, OpRestale, OpSnapshotWithdraw, OpDismissalApproval, OpRecoveryApproval, OpRecoveryReversal, OpReversalApproval, OpVersionApproval, OpInputRejection} {
		if kinds[want] == 0 {
			t.Errorf("the random histories never wrote %s", want)
		}
	}
	t.Logf("kinds: %v", kinds)
}

func journalOf(t *testing.T, build func(r *Registry)) []Op {
	t.Helper()
	r := freshLike(t)
	rec := &memory{}
	if err := r.Restore(nil, rec); err != nil {
		t.Fatal(err)
	}
	build(r)
	return rec.ops(t)
}

func batchOf(ops []Op, index int) []Op { return ops[index : index+1+ops[index].Parts] }

func TestAForgedSequenceFailsWithErrConfig(t *testing.T) {
	prepaid := func(march string) func(r *Registry) {
		return func(r *Registry) {
			record(t, r, commitmentOf("c1", PaymentAll, "100", RecoveryCharged))
			for _, month := range []struct{ name, amortized string }{{"2026-02", "60"}, {"2026-03", march}} {
				if _, err := r.RecordPeriod("ws", "c1", month.name, 1, monthly("c1", "s-"+month.name, month.amortized, "")); err != nil {
					t.Fatal(err)
				}
				r.Seal("ws", "c1", month.name, 1)
			}
		}
	}
	within, over := journalOf(t, prepaid("40")), journalOf(t, prepaid("50"))
	forged := append([]Op{}, within[:headerIndex(t, within, OpPeriod, 1)]...)
	forged = append(forged, batchOf(over, headerIndex(t, over, OpPeriod, 1))...)
	forged = append(forged, within[headerIndex(t, within, OpSeal, 1)])
	for name, ops := range map[string][]Op{"within": within, "over": over} {
		if _, err := restoredFrom(t, ops); err != nil {
			t.Fatalf("the %s journal: %v", name, err)
		}
	}
	if _, err := restoredFrom(t, forged); !errors.Is(err, ErrConfig) {
		t.Fatalf("a seal past the prepaid amount: %v", err)
	}
	held := append([]Op{}, over...)
	seal := headerIndex(t, held, OpSeal, 1)
	if held[seal].Result.State != StateHeld || strings.Join(held[seal].Result.Reasons, ",") != ReasonPrepaidExceeded {
		t.Fatalf("the over journal seals: %+v", held[seal].Result)
	}
	held[seal].Result = &ResultRecord{State: StateHeld, Reasons: []string{ReasonDuplicateSource}}
	if _, err := restoredFrom(t, held); !errors.Is(err, ErrConfig) {
		t.Fatalf("a held seal with other reasons: %v", err)
	}

	recovery := journalOf(t, func(r *Registry) {
		record(t, r, commitmentOf("g1", PaymentAll, "100", RecoveryRecovered))
		approved(t, r, "ws", "g1", Version{Number: 2, From: "2026-03-01", Payer: "payer-1", Scope: ScopePayerShared, End: "2026-12-31", State: TermActive, Author: "alice",
			RecoveredCustomers: []string{"A"}})
		r.RecordRecovery("ws", "g1", entry("e1", "A", "100"), "alice")
		if _, err := r.ApproveRecovery("ws", "g1", "e1", "bob"); err != nil {
			t.Fatal(err)
		}
	})
	recovery[headerIndex(t, recovery, OpRecovery, 0)].Recovery.Amount = "150"
	if _, err := restoredFrom(t, recovery); !errors.Is(err, ErrConfig) {
		t.Fatalf("an over-recovery: %v", err)
	}

	exchange := journalOf(t, func(r *Registry) {
		record(t, r, commitmentOf("c1", PaymentAll, "1200", RecoveryCharged))
		record(t, r, commitmentOf("c2", PaymentAll, "100", RecoveryCharged))
		approved(t, r, "ws", "c1", exchangeOf(2, "c2"))
		put(t, r, "c1", "2026-06", 1, monthly("c1", "o", "100", "", swap(AdjustExchangeOut, "x", "300", "c2")))
		put(t, r, "c2", "2026-06", 1, monthly("c2", "i", "400", "", swap(AdjustExchangeIn, "x", "300", "c1")))
		if got := put(t, r, "c1", "2026-06", 2, monthly("c1", "o", "100", "", swap(AdjustExchangeOut, "x", "300", "c2"))); len(got.Reasons) != 0 {
			t.Fatalf("paired: %v", got.Reasons)
		}
	})
	if _, err := restoredFrom(t, exchange); err != nil {
		t.Fatal(err)
	}
	in := headerIndex(t, exchange, OpPeriod, 1)
	unpaired := append(append([]Op{}, exchange[:in]...), exchange[in+1+exchange[in].Parts+1:]...)
	if _, err := restoredFrom(t, unpaired); !errors.Is(err, ErrConfig) {
		t.Fatalf("an exchange left unpaired: %v", err)
	}

	_, rec := journey(t)
	ops := rec.ops(t)
	ops[headerIndex(t, ops, OpSnapshotPrepare, 0)].Result.Digest = strings.Repeat("1", 64)
	if _, err := restoredFrom(t, ops); !errors.Is(err, ErrConfig) {
		t.Fatalf("a snapshot digest that the recomputed allocation does not give: %v", err)
	}
}

func TestTheAuditRefusesBrokenInvariants(t *testing.T) {
	_, rec := journey(t)
	ops := rec.ops(t)
	for name, broken := range map[string]func(s *space){
		"two releases": func(s *space) { s.snapshots[march][len(s.snapshots[march])-1].state = SnapshotReleased },
		"a stale release index": func(s *space) {
			s.released[march] = s.snapshots[march][1]
		},
		"a release outside the index": func(s *space) {
			for _, snap := range s.snapshots[march] {
				if snap.state == SnapshotStale {
					snap.state = SnapshotReleased
				}
			}
		},
		"an allocation twice": func(s *space) {
			first := s.snapshots[march][0]
			first.state = SnapshotReleased
			copied := *first
			other := SnapshotKey{Provider: "aws", Payer: "payer-2", Month: "2026-03"}
			copied.key = other
			s.snapshots[other], s.released[other], s.released[march] = []*snapshot{&copied}, &copied, first
		},
		"a changed allocation digest": func(s *space) {
			first := s.snapshots[march][0]
			first.state, s.released[march] = SnapshotReleased, first
			first.view.Allocations = append([]AllocationView{}, first.view.Allocations...)
			first.view.Allocations[0].Digest = "x"
		},
		"a lost allocation": func(s *space) {
			first := s.snapshots[march][0]
			first.state, s.released[march] = SnapshotReleased, first
			first.view.allocations = first.view.allocations[:0]
		},
		"a release under another key": func(s *space) {
			first := s.snapshots[march][0]
			first.state = SnapshotReleased
			s.released[march] = first
			s.released[SnapshotKey{Provider: "aws", Payer: "payer-2", Month: "2026-03"}] = first
		},
		"P2": func(s *space) {
			s.commitments["c1"].periods["2026-03"].revisions[0].facts.Amortized = "1"
		},
		"P5": func(s *space) {
			rev := s.commitments["c1"].periods["2026-03"].revisions[0]
			rev.facts.Adjustments = append(rev.facts.Adjustments, swap(AdjustExchangeOut, "x", "1", "g1"))
		},
		"P3 self approval": func(s *space) {
			record := s.commitments["g1"].recoveries[0]
			record.approver = record.author
		},
		"P3 currency": func(s *space) { s.commitments["g1"].recoveries[0].entry.Currency = "EUR" },
		"a lost source index": func(s *space) {
			for key := range s.sources {
				delete(s.sources, key)
				return
			}
		},
		"a lost usage index": func(s *space) {
			for key := range s.usages {
				delete(s.usages, key)
				return
			}
		},
		"a moved source holder": func(s *space) {
			for key := range s.sources {
				s.sources[key] = map[*period]struct{}{{}: {}}
				return
			}
		},
		"a moved usage holder": func(s *space) {
			for key := range s.usages {
				s.usages[key] = map[*period]struct{}{{}: {}}
				return
			}
		},
		"an extra source holder": func(s *space) {
			for key := range s.sources {
				s.sources[key][&period{}] = struct{}{}
				return
			}
		},
		"an extra source key": func(s *space) {
			s.sources[sourceKey{}] = map[*period]struct{}{{}: {}}
		},
		"an extra usage key": func(s *space) {
			s.usages[usageKey{}] = map[*period]struct{}{{}: {}}
		},
		"an extra usage holder": func(s *space) {
			for key := range s.usages {
				s.usages[key][&period{}] = struct{}{}
				return
			}
		},
	} {
		r, err := restoredFrom(t, ops)
		if err != nil {
			t.Fatal(err)
		}
		if err := r.audit(); err != nil {
			t.Fatalf("a clean registry: %v", err)
		}
		broken(r.workspaces["ws"])
		if err := r.audit(); err == nil {
			t.Errorf("%s passes the audit", name)
		}
	}
}

func TestAnUnknownCommitmentMarksItsCitersStale(t *testing.T) {
	w := ready(t)
	w.rows("payer-1", UsageRow{Key: "u1", ListCost: "100", Commitment: "c1"}, UsageRow{Key: "u2", ListCost: "50", Commitment: "c1"}, UsageRow{Key: "u9", ListCost: "1", Commitment: "zz"})
	d := Dismissal{Provider: "aws", Payer: "payer-1", Month: "2026-03", Finding: HoldUnknownCommitment, Key: "u9", Code: CodeOutsidePlatform, Author: "alice"}
	view, err := w.r.DismissFinding("ws", d, w.ports)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.r.ApproveDismissal("ws", d, view.Digest, "bob", w.ports); err != nil {
		t.Fatal(err)
	}
	released := w.released("carol")
	prepared := w.prepare(march)
	if got := sortedSet(w.r.workspaces["ws"].snapshotOf(march, prepared.Number).unknown); strings.Join(got, ",") != "zz" {
		t.Fatalf("the unknown commitments of a snapshot: %v", got)
	}
	record(t, w.r, onPayer("yy", "payer-2"))
	if got := w.state(march, released.Number); got.State != SnapshotReleased {
		t.Fatalf("a commitment no row names: %s", got.State)
	}
	record(t, w.r, onPayer("zz", "payer-2"))
	w.staleBy(released, StaleCommitment)
	w.staleBy(prepared, StaleCommitment)
	if _, err := w.release(prepared, "carol", false); kind(err) != "rejected" {
		t.Fatalf("a prepared snapshot citing the unknown commitment: %v", err)
	}
	if view := w.prepare(march); !strings.Contains(reasonsIn(view), HoldUsageUnlinked) {
		t.Fatalf("a fresh judgement: %s", reasonsIn(view))
	}
}

func TestAUsageKeyNamingALinkedSourceIsRefused(t *testing.T) {
	w := ready(t)
	w.rows("payer-1", UsageRow{Key: "u1", ListCost: "100", Commitment: "c1"}, UsageRow{Key: "u2", ListCost: "50", Commitment: "c1"}, UsageRow{Key: "l1", ListCost: "1", Commitment: "c1"})
	before, _ := w.r.Snapshots("ws", march)
	if _, err := w.r.PrepareSnapshot("ws", march, "olga", w.ports); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("a usage key equal to a linked line's source: %v", err)
	}
	if after, _ := w.r.Snapshots("ws", march); len(after) != len(before) {
		t.Fatal("a refused prepare stored a snapshot")
	}
}

func TestRecoveryBalancesTakeOnlyReleasedAllocations(t *testing.T) {
	w := ready(t)
	prepared := w.prepare(march)
	if _, err := w.r.RecoveryBalances("ws", "c1", prepared.StoredAllocations()...); kind(err) != "conflict" {
		t.Fatalf("a prepared allocation: %v", err)
	}
	released, err := w.release(prepared, "carol", false)
	if err != nil {
		t.Fatal(err)
	}
	if balances, err := w.r.RecoveryBalances("ws", "c1", released.StoredAllocations()...); err != nil || !balances.Complete {
		t.Fatalf("a released allocation: %+v %v", balances, err)
	}
	changed := released.StoredAllocations()[0]
	changed.view.Digest = strings.Repeat("0", 64)
	if _, err := w.r.RecoveryBalances("ws", "c1", changed); kind(err) != "conflict" {
		t.Fatalf("an allocation that no release holds: %v", err)
	}
	w.r.Restale("ws", "count-1", "normalize_superseded")
	if _, err := w.r.RecoveryBalances("ws", "c1", released.StoredAllocations()...); kind(err) != "conflict" {
		t.Fatalf("a stale allocation: %v", err)
	}
}

func TestConcurrentWritersReplayToEqualReads(t *testing.T) {
	w, rec := journaled(t)
	safe := &locked{inner: w.ports}
	guarded := Ports{Rights: safe, Accounts: safe, Completeness: safe, Reconciliation: safe, Usage: safe}
	var group sync.WaitGroup
	for worker := 0; worker < 4; worker++ {
		group.Add(1)
		go func(worker int) {
			defer group.Done()
			for index := 0; index < 3; index++ {
				for _, ws := range []string{"ws", fmt.Sprintf("w%d", worker)} {
					id := fmt.Sprintf("c%d-%d", worker, index)
					w.r.RecordCommitment(ws, commitmentOf(id, PaymentAll, "100", RecoveryCharged))
					w.r.RecordPeriod(ws, id, "2026-03", 1, monthly(id, "s-"+id, "10", ""))
					w.r.Seal(ws, id, "2026-03", 1)
					w.r.PrepareSnapshot("ws", march, "olga", guarded)
				}
			}
		}(worker)
	}
	group.Wait()
	restored, err := restoredFrom(t, rec.ops(t))
	if err != nil {
		t.Fatal(err)
	}
	if dump(t, restored) != dump(t, w.r) {
		t.Fatal("concurrent writers replay to other reads")
	}
}

type locked struct {
	mu    sync.Mutex
	inner Ports
}

func (l *locked) Holds(workspace, actor, right string) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.inner.Rights.Holds(workspace, actor, right)
}

func (l *locked) Customer(workspace, account, day string) (string, bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.inner.Accounts.Customer(workspace, account, day)
}

func (l *locked) Effective(workspace, countKey string) (CompletenessAnswer, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.inner.Completeness.Effective(workspace, countKey)
}

func (l *locked) Ready(workspace, provider, payer, month, currency string) (ReconcileAnswer, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.inner.Reconciliation.Ready(workspace, provider, payer, month, currency)
}

func (l *locked) Rows(workspace, provider, payer, month string, limit int) (UsageAnswer, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.inner.Usage.Rows(workspace, provider, payer, month, limit)
}

func TestAnInvalidCustomerAnswerIsRecordedEmpty(t *testing.T) {
	w, rec := journaled(t)
	record(t, w.r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
	w.period("c1", "2026-03", 1, factsOf(baseLines()))
	w.inputs("payer-1", InputAttribution, InputAllocation, InputSale)
	w.accts.mu.Lock()
	w.accts.moved["ws/acct-a/2026-03-01"] = "bad \xff customer"
	w.accts.mu.Unlock()
	if view := w.prepare(march); !strings.Contains(reasonsIn(view), HoldAttributionMismatch) {
		t.Fatalf("an invalid customer does not match: %s", reasonsIn(view))
	}
	ops := rec.ops(t)
	found := false
	for _, op := range ops {
		if op.Part == nil {
			continue
		}
		for _, line := range op.Part.Lines {
			if line.Answer != nil && line.Answer.Port == portAccounts && equalStrings(line.Answer.Args, []string{"acct-a", "2026-03-01"}) {
				found = line.Answer.Customer == "" && line.Answer.Found
			}
		}
	}
	if !found {
		t.Fatal("the invalid customer is not recorded empty")
	}
	restored, err := restoredFrom(t, ops)
	if err != nil || dump(t, restored) != dump(t, w.r) {
		t.Fatalf("restore: %v", err)
	}
}

func TestPurchaseLinesReplay(t *testing.T) {
	w, rec := journaled(t)
	record(t, w.r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
	w.period("c1", "2026-03", 1, factsOf(baseLines()))
	w.inputs("payer-1", InputAttribution, InputAllocation, InputSale)
	w.rec.answers["ws/aws/payer-1/2026-03/USD"] = ReconcileAnswer{Ready: true, Runs: []ReconcileRun{{ID: "rc-1", Verdict: "matched"}},
		PurchaseLines: []PurchaseLine{{Category: PurchaseCategory, Amount: "10.50", Currency: "USD"}, {Category: "other", Amount: "1", Currency: "USD"}}}
	view := w.prepare(march)
	if len(view.Reconcile) != 1 || len(view.Reconcile[0].Answer.PurchaseLines) != 2 {
		t.Fatalf("purchase lines: %+v", view.Reconcile)
	}
	restored, err := restoredFrom(t, rec.ops(t))
	if err != nil || dump(t, restored) != dump(t, w.r) {
		t.Fatalf("restore: %v", err)
	}
}

func TestARestoredClockDoesNotGoBack(t *testing.T) {
	_, rec := journey(t)
	r, err := NewRegistry(testProfile(t), Limits{Commitments: 12, Revisions: 3, Lines: 12, Customers: 4, Digits: 60}, (&testClock{now: start.Add(-time.Hour)}).read)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Restore(rec.ops(t), &memory{}); err != nil {
		t.Fatal(err)
	}
	written, err := r.RecordPeriod("ws", "c1", "2026-04", 1, factsOf(baseLines()))
	if err != nil || !written.WrittenAt.Equal(start) {
		t.Fatalf("a write after restore is dated %v, before the journal: %v", written.WrittenAt, err)
	}
}
