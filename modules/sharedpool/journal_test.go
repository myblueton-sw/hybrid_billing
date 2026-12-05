package sharedpool

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

var proposed = Consumer{Kind: ChargeBasis, ID: "proposed-1"}

type tape struct {
	t      testing.TB
	ops    []Op
	refuse error
}

func (k *tape) Record(op Op) error {
	if k.refuse != nil {
		return k.refuse
	}
	body, err := json.Marshal(op)
	if err != nil {
		k.t.Fatal(err)
	}
	back, err := DecodeOp(body)
	if err != nil {
		k.t.Fatalf("%s: %v", body, err)
	}
	k.ops = append(k.ops, back)
	return nil
}

func (h *harness) attach() *tape {
	h.t.Helper()
	recorder := &tape{t: h.t}
	if err := h.r.Restore(nil, recorder); err != nil {
		h.t.Fatal(err)
	}
	return recorder
}

func restored(t testing.TB, ops []Op, change func(*Limits)) (*Registry, *tape, error) {
	t.Helper()
	limits := testLimits()
	if change != nil {
		change(&limits)
	}
	read := false
	r, err := NewRegistry(limits, profileOf(t, 12, 4, 40), func() time.Time {
		read = true
		return start.Add(1000 * day)
	})
	if err != nil {
		t.Fatal(err)
	}
	recorder := &tape{t: t}
	err = r.Restore(ops, recorder)
	if read {
		t.Fatal("restore read the clock")
	}
	return r, recorder, err
}

func everyKind(t *testing.T) (*harness, *tape) {
	t.Helper()
	h := newHarness(t, nil)
	recorder := h.attach()
	step := func() { h.clock.advance(7 * time.Minute) }
	h.pool(alter(capped(1, 10, "100", ""), func(s *Spec) { s.Inputs = Inputs{CountKey: "count-1", Revision: "rev-1"} }))
	h.pool(capped(2, 10, "200", ""))
	step()
	h.sealedRun(1, "c1", Chargeback, w("a", Organization, "1"), w("b", Organization, "1"), w("m", MSP, "1"))
	h.publish(1, "c1")
	step()
	h.run(2, "zero", Showback, 1)
	h.stage(2, "zero", 1, w("a", Organization, "0"))
	if state := h.seal(2, "zero"); state != Held {
		t.Fatal(state)
	}
	if state, err := h.settled(2, "zero", Settlement{Bearer: Unattributed, Reference: "decision-1", Deviation: true}); err != nil || state != Sealed {
		t.Fatal(state, err)
	}
	if err := h.r.Withdraw("ws1", "shared-1", 2, "zero", EnteredInError, "operator-1"); err != nil {
		t.Fatal(err)
	}
	step()
	h.pool(alter(stepped("300", weighed(Direct, "200"), Step{Kind: Common, Amount: "100", ResidualBearer: MSP}), func(s *Spec) { s.Version = 3 }))
	h.stepRun(3, "sim", StepChunks{Direct, 1}, StepChunks{Common, 0})
	if _, err := h.r.StageStep("ws1", "shared-1", 3, "sim", Direct, 1, []Weight{w("z", Organization, "1"), w("a", Organization, "3")}, "stager"); err != nil {
		t.Fatal(err)
	}
	h.seal(3, "sim")
	step()
	h.take(first, charge, "b", "a")
	if err := h.r.ProposeRelease("ws1", charge, gone, "proposer-1"); err != nil {
		t.Fatal(err)
	}
	if err := h.r.CancelRelease("ws1", charge, "proposer-1"); err != nil {
		t.Fatal(err)
	}
	if err := h.r.ProposeRelease("ws1", charge, gone, "proposer-2"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ApproveRelease("ws1", charge, gone, "approver-2"); err != nil {
		t.Fatal(err)
	}
	step()
	h.take(first, balance)
	if _, err := h.r.ReleaseShares("ws1", balance, "server"); err != nil {
		t.Fatal(err)
	}
	step()
	h.sealedRun(2, "c2", Chargeback, w("a", Organization, "3"), w("b", Organization, "1"))
	approval := h.approved(2, "c2")
	approval.Supersedes = first
	if _, err := h.r.Publish("ws1", "shared-1", 2, "c2", approval); err != nil {
		t.Fatal(err)
	}
	h.take(RunRef{Version: 2, Run: "c2"}, sale, "a")
	return h, recorder
}

func TestEveryOpKindRestoresTheSameState(t *testing.T) {
	h, recorder := everyKind(t)
	kinds := map[string]bool{}
	for _, op := range recorder.ops {
		kinds[op.Kind] = true
	}
	for _, kind := range []string{OpOpen, OpApproveVersion, OpStart, OpStage, OpSeal, OpSettleProposal, OpSettleApproval, OpReview, OpPublish, OpWithdraw, OpUse, OpRelease, OpReleaseProposal, OpReleaseApproval, OpReleaseCancel} {
		if !kinds[kind] {
			t.Errorf("no %s op", kind)
		}
	}
	r, again, err := restored(t, recorder.ops, nil)
	if err != nil {
		t.Fatal(err)
	}
	if live, back := h.r.dump(), r.dump(); live != back {
		t.Fatalf("live:\n%s\nrestored:\n%s", live, back)
	}
	if len(again.ops) != 0 {
		t.Fatal("restore recorded its replay")
	}
	before, _, err := h.r.UseOf("ws1", sale)
	after, _, other := r.UseOf("ws1", sale)
	if err != nil || other != nil || len(before) != 1 || before[0] != after[0] || before[0].Sequence == 0 {
		t.Fatalf("the taken sequence across a restart: %+v %+v", before, after)
	}
	if _, err := r.UseShares("ws1", "shared-1", RunRef{Version: 2, Run: "c2"}, []string{"b"}, charge, false, "operator-1"); err != nil || len(again.ops) != 1 {
		t.Fatal("the restored registry records new writes", err)
	}
}

func TestRestoreNeedsAFreshRegistryAndARecorder(t *testing.T) {
	h, recorder := everyKind(t)
	wantErr(t, h.r.Restore(nil, &tape{t: t}), ErrConflict, "a registry with a recorder")
	var nothing *tape
	fresh := newHarness(t, nil)
	wantErr(t, fresh.r.Restore(nil, nil), ErrInvalid, "no recorder")
	wantErr(t, fresh.r.Restore(nil, nothing), ErrInvalid, "a nil recorder")
	var none *Registry
	wantErr(t, none.Restore(nil, recorder), ErrInvalid, "no registry")
	if none.Failed() {
		t.Fatal("a missing registry reports a failure")
	}
	wantErr(t, (&Registry{}).Restore(nil, recorder), ErrConflict, "a registry not built")
	attached := newHarness(t, nil)
	attached.attach()
	wantErr(t, attached.r.Restore(nil, recorder), ErrConflict, "a registry with a recorder and no state")
	broken := newHarness(t, nil)
	wantErr(t, broken.r.Restore([]Op{{Kind: "x", At: start}}, recorder), ErrConfig, "an unknown record")
	wantErr(t, broken.r.Restore(nil, recorder), ErrConflict, "a registry whose restore failed")
	if _, err := fresh.r.Pool("ws1", "shared-1", 1); err != ErrNotFound {
		t.Fatal(err)
	}
	wantErr(t, fresh.r.Restore(nil, recorder), ErrConflict, "a registry that has read the clock")
}

func TestAFailedNoteChangesNothing(t *testing.T) {
	writes := map[string]func(h *harness) error{
		"open":    func(h *harness) error { return h.r.OpenPool(capped(4, 11, "100", ""), "opener") },
		"approve": func(h *harness) error { return h.r.ApproveVersion("ws1", "shared-1", 5, "approver") },
		"start": func(h *harness) error {
			return second(h.r.StartRun("ws1", "shared-1", 2, RunSpec{ID: "r9", Purpose: Chargeback, Chunks: 1}, "starter"))
		},
		"stage": func(h *harness) error {
			return second(h.r.StageChunk("ws1", "shared-1", 2, "open", 1, []Weight{w("a", Organization, "1")}, "starter"))
		},
		"seal":   func(h *harness) error { return second(h.r.Seal("ws1", "shared-1", 2, "staged", "starter")) },
		"settle": func(h *harness) error { return second(h.r.ApproveSettle("ws1", "shared-1", 2, "zero", "checker")) },
		"propose settle": func(h *harness) error {
			return second(h.r.ProposeSettle("ws1", "shared-1", 2, "zero2", Settlement{Bearer: MSP, Reference: "d"}, "proposer"))
		},
		"review":   func(h *harness) error { return second(h.r.Review("ws1", "shared-1", 2, "c2", "reviewer")) },
		"publish":  func(h *harness) error { return second(h.r.Publish("ws1", "shared-1", 2, "s2", shown)) },
		"withdraw": func(h *harness) error { return h.r.Withdraw("ws1", "shared-1", 2, "s3", ByOperator, "operator-1") },
		"first use": func(h *harness) error {
			return second(h.r.UseShares("ws1", "shared-1", first, []string{"c"}, charge, false, "operator-1"))
		},
		"release":         func(h *harness) error { return second(h.r.ReleaseShares("ws1", sale, "server")) },
		"propose release": func(h *harness) error { return h.r.ProposeRelease("ws1", sale, gone, "a") },
		"cancel release":  func(h *harness) error { return h.r.CancelRelease("ws1", proposed, "a") },
		"approve release": func(h *harness) error { return second(h.r.ApproveRelease("ws1", proposed, gone, "b")) },
	}
	for name, write := range writes {
		for _, refusal := range []error{ErrNotRecorded, errors.New("disk full")} {
			h, recorder := failing(t)
			before := h.r.dump()
			recorder.refuse = refusal
			err := write(h)
			want := ErrJournal
			if refusal == ErrNotRecorded {
				want = ErrNotRecorded
			}
			if err != want {
				t.Fatalf("%s with %v: %v", name, refusal, err)
			}
			h.r.mu.Lock()
			failed := h.r.failed
			h.r.failed = false
			h.r.mu.Unlock()
			h.unchanged(before, name)
			h.r.mu.Lock()
			h.r.failed = failed
			h.r.mu.Unlock()
			if failed != (refusal != ErrNotRecorded) || h.r.Failed() != failed {
				t.Fatalf("%s with %v: failed %v", name, refusal, failed)
			}
			recorder.refuse = nil
			if err := write(h); failed && err != ErrJournal {
				t.Fatalf("%s after a failed append: %v", name, err)
			}
		}
	}
}

func failing(t *testing.T) (*harness, *tape) {
	t.Helper()
	h := newHarness(t, nil)
	recorder := h.attach()
	h.pool(capped(1, 10, "100", ""))
	h.pool(capped(2, 10, "200", ""))
	if err := h.r.OpenPool(capped(5, 12, "100", ""), "opener"); err != nil {
		t.Fatal(err)
	}
	h.sealedRun(1, "c1", Chargeback, w("a", Organization, "1"), w("b", Organization, "1"), w("c", Organization, "1"))
	h.publish(1, "c1")
	h.run(2, "open", Showback, 1)
	h.run(2, "staged", Showback, 1)
	h.stage(2, "staged", 1, w("a", Organization, "1"))
	h.run(2, "zero", Showback, 1)
	h.stage(2, "zero", 1, w("a", Organization, "0"))
	h.seal(2, "zero")
	if _, err := h.r.ProposeSettle("ws1", "shared-1", 2, "zero", Settlement{Bearer: MSP, Reference: "d"}, "proposer"); err != nil {
		t.Fatal(err)
	}
	h.run(2, "zero2", Showback, 1)
	h.stage(2, "zero2", 1, w("a", Organization, "0"))
	h.seal(2, "zero2")
	h.sealedRun(2, "c2", Chargeback, w("a", Organization, "1"))
	h.sealedRun(2, "s2", Showback, w("a", Organization, "1"))
	h.whole(2, "s3", Showback, w("a", Organization, "1"))
	h.take(first, sale, "b")
	h.take(first, proposed, "a")
	if err := h.r.ProposeRelease("ws1", proposed, gone, "a"); err != nil {
		t.Fatal(err)
	}
	return h, recorder
}

func TestAFailedFirstUseMakesNoBook(t *testing.T) {
	for _, refusal := range []error{ErrNotRecorded, errors.New("disk full")} {
		h := newHarness(t, nil)
		recorder := h.attach()
		h.pool(capped(1, 10, "100", ""))
		h.sealedRun(1, "c1", Chargeback, w("a", Organization, "1"))
		h.publish(1, "c1")
		before := h.r.dump()
		recorder.refuse = refusal
		if _, err := h.r.UseShares("ws1", "shared-1", first, []string{"a"}, charge, false, "operator-1"); err == nil {
			t.Fatal("a use without its note")
		}
		h.r.mu.Lock()
		_, booked := h.r.uses["ws1"]
		active := h.r.lookup("ws1", "shared-1", 1, "c1").active
		h.r.failed = false
		h.r.mu.Unlock()
		if booked || active != 0 {
			t.Fatal("a refused use made a book or counted", booked, active)
		}
		h.unchanged(before, "a refused first use")
	}
}

func TestNoOpIsWrittenWhenNothingChanges(t *testing.T) {
	h, recorder := everyKind(t)
	if err := h.r.ProposeRelease("ws1", sale, gone, "a"); err != nil {
		t.Fatal(err)
	}
	count := len(recorder.ops)
	for name, write := range map[string]func() error{
		"a proposal repeated by its proposer": func() error { return h.r.ProposeRelease("ws1", sale, gone, "a") },
		"a release without uses":              func() error { return second(h.r.ReleaseShares("ws1", charge, "server")) },
		"a repeated use": func() error {
			return second(h.r.UseShares("ws1", "shared-1", RunRef{Version: 2, Run: "c2"}, []string{"a"}, sale, false, "operator-1"))
		},
		"a repeated open":     func() error { return h.r.OpenPool(capped(2, 10, "200", ""), "opener") },
		"a repeated approval": func() error { return h.r.ApproveVersion("ws1", "shared-1", 2, "approver") },
		"a repeated start": func() error {
			return second(h.r.StartRun("ws1", "shared-1", 2, RunSpec{ID: "c2", Purpose: Chargeback, Chunks: 1}, "starter"))
		},
		"a repeated chunk": func() error {
			return second(h.r.StageChunk("ws1", "shared-1", 2, "c2", 1, []Weight{w("b", Organization, "1"), w("a", Organization, "3")}, "starter"))
		},
		"a repeated seal":       func() error { return second(h.r.Seal("ws1", "shared-1", 2, "c2", "starter")) },
		"a repeated withdrawal": func() error { return h.r.Withdraw("ws1", "shared-1", 2, "zero", EnteredInError, "operator-1") },
		"a repeated settlement": func() error { return second(h.r.ApproveSettle("ws1", "shared-1", 2, "zero", "checker")) },
	} {
		if err := write(); err != nil || len(recorder.ops) != count {
			t.Fatalf("%s: %v, %d ops after %d", name, err, len(recorder.ops), count)
		}
	}
	if err := h.r.CancelRelease("ws1", sale, "a"); err != nil || len(recorder.ops) != count+1 {
		t.Fatal(err)
	}
	if err := h.r.CancelRelease("ws1", sale, "a"); err != nil || len(recorder.ops) != count+1 {
		t.Fatal("a cancel without a proposal", err)
	}
}

func TestDecodeOpIsStrict(t *testing.T) {
	for _, body := range []string{`{"kind":"open","extra":1}`, `{"kind":"open"} {}`, `[`, `{"kind":"use","consumer":{"kind":"charge_basis","id":"c","x":1}}`} {
		if _, err := DecodeOp([]byte(body)); err != ErrInvalid {
			t.Fatalf("%s: %v", body, err)
		}
	}
	if op, err := DecodeOp([]byte(`{"kind":"open","at":"2026-11-13T09:00:00Z","workspace":"ws1","actor":"a"}`)); err != nil || op.Kind != OpOpen || !strings.HasPrefix(op.At.String(), "2026-11-13") {
		t.Fatal(op, err)
	}
}

func indexOf(ops []Op, kind string, nth int) int {
	for index, op := range ops {
		if op.Kind == kind {
			if nth == 0 {
				return index
			}
			nth--
		}
	}
	panic(kind)
}

func TestRestoreRefusesABrokenJournal(t *testing.T) {
	_, recorder := everyKind(t)
	ops := recorder.ops
	edit := func(index int, change func(*Op)) []Op {
		out := append([]Op(nil), ops...)
		copied := out[index]
		change(&copied)
		out[index] = copied
		return out
	}
	insert := func(index int, op Op) []Op {
		out := append([]Op(nil), ops[:index]...)
		out = append(out, op)
		return append(out, ops[index:]...)
	}
	remove := func(index int) []Op {
		return append(append([]Op(nil), ops[:index]...), ops[index+1:]...)
	}
	use := indexOf(ops, OpUse, 0)
	at := ops[use].At
	for name, broken := range map[string][]Op{
		"a seal digest":                      edit(indexOf(ops, OpSeal, 0), func(op *Op) { op.Digest = strings.Repeat("0", 64) }),
		"a seal state":                       edit(indexOf(ops, OpSeal, 1), func(op *Op) { op.State = Sealed }),
		"a settlement digest":                edit(indexOf(ops, OpSettleApproval, 0), func(op *Op) { op.Digest = "x" }),
		"a settlement without its proposal":  remove(indexOf(ops, OpSettleProposal, 0)),
		"a use sequence":                     edit(use, func(op *Op) { op.Sequence++ }),
		"a use period":                       edit(use, func(op *Op) { op.PeriodEnd = op.PeriodEnd.Add(day) }),
		"a use target":                       edit(use, func(op *Op) { op.Targets = []string{"a", "m"} }),
		"a balance's stated targets":         edit(indexOf(ops, OpUse, 1), func(op *Op) { op.Targets = []string{"a"} }),
		"a use taken at another time":        edit(use, func(op *Op) { op.At = op.At.Add(time.Second) }),
		"a withdrawal while used":            insert(use+1, Op{Kind: OpWithdraw, At: at, Workspace: "ws1", Actor: "operator-1", Pool: "shared-1", Number: 1, Run: "c1", Reason: ByOperator}),
		"a supersede while used":             remove(indexOf(ops, OpRelease, 0)),
		"a release approved by its proposer": edit(indexOf(ops, OpReleaseApproval, 0), func(op *Op) { op.Actor = "proposer-2" }),
		"a release that changes nothing":     insert(use, Op{Kind: OpRelease, At: at, Workspace: "ws1", Actor: "server", Consumer: &charge}),
		"a cancel that changes nothing":      insert(use+1, Op{Kind: OpReleaseCancel, At: at, Workspace: "ws1", Actor: "proposer-1", Consumer: &charge}),
		"a review by the starter":            edit(indexOf(ops, OpReview, 0), func(op *Op) { op.Actor = "starter" }),
		"a review by a stager": func() []Op {
			out := edit(indexOf(ops, OpReview, 1), func(op *Op) { op.Actor = "stager" })
			out[indexOf(ops, OpStage, 3)].Actor = "stager"
			return out
		}(),
		"a publisher who staged": edit(indexOf(ops, OpPublish, 0), func(op *Op) {
			approval := *op.Approval
			approval.Approver = "starter"
			op.Actor, op.Approval = "starter", &approval
		}),
		"a version approved by its opener":      edit(indexOf(ops, OpApproveVersion, 0), func(op *Op) { op.Actor = "opener" }),
		"a settlement approved by its proposer": edit(indexOf(ops, OpSettleApproval, 0), func(op *Op) { op.Actor = "proposer" }),
		"a duplicated record":                   insert(use, ops[use-1]),
		"an earlier time":                       edit(use, func(op *Op) { op.At = ops[0].At.Add(-time.Second) }),
		"a time in another zone":                edit(use, func(op *Op) { op.At = op.At.In(time.FixedZone("x", 3600)) }),
		"no time":                               edit(0, func(op *Op) { op.At = time.Time{} }),
		"an unknown kind":                       edit(1, func(op *Op) { op.Kind = "approve" }),
		"an open without its spec":              edit(0, func(op *Op) { op.Spec = nil }),
		"a start without its run":               edit(indexOf(ops, OpStart, 0), func(op *Op) { op.RunSpec = nil }),
		"a proposal without its settlement":     edit(indexOf(ops, OpSettleProposal, 0), func(op *Op) { op.Settlement = nil }),
		"a publication without its approval":    edit(indexOf(ops, OpPublish, 0), func(op *Op) { op.Approval = nil }),
		"a use without its consumer":            edit(use, func(op *Op) { op.Consumer = nil }),
		"a release without its consumer":        edit(indexOf(ops, OpRelease, 0), func(op *Op) { op.Consumer = nil }),
		"a proposal without its facts":          edit(indexOf(ops, OpReleaseProposal, 0), func(op *Op) { op.Stranded = nil }),
		"a cancel without its consumer":         edit(indexOf(ops, OpReleaseCancel, 0), func(op *Op) { op.Consumer = nil }),
		"a chunk of another workspace":          edit(indexOf(ops, OpStage, 0), func(op *Op) { op.Workspace = "ws2" }),
		"a stage beyond the limits":             ops,
	} {
		if _, _, err := restored(t, ops, nil); err != nil {
			t.Fatalf("%s: the unchanged history no longer restores: %v", name, err)
		}
		change := func(*Limits) {}
		if name == "a stage beyond the limits" {
			change = func(l *Limits) { l.ChunkWeights = 2 }
		}
		r, _, err := restored(t, broken, change)
		if !errors.Is(err, ErrConfig) || !r.Failed() {
			t.Errorf("%s: %v", name, err)
			continue
		}
		wantErr(t, r.OpenPool(capped(9, 12, "100", ""), "opener"), ErrJournal, name+": a write after a failed restore")
	}
}

func TestTheRestoreAuditFindsEachBrokenRule(t *testing.T) {
	for name, breakIt := range map[string]func(r *Registry){
		"a superseded run back on the list": func(r *Registry) {
			home := r.workspaces["ws1"]["shared-1"]
			home.charged = append(home.charged, r.lookup("ws1", "shared-1", 1, "c1"))
		},
		"two published chargebacks of a period": func(r *Registry) {
			old := r.lookup("ws1", "shared-1", 1, "c1")
			old.state, old.reason = Published, ""
			home := r.workspaces["ws1"]["shared-1"]
			home.charged = append(home.charged, old)
		},
		"a published chargeback off the list": func(r *Registry) { r.workspaces["ws1"]["shared-1"].charged = nil },
		"a superseded run named by none":      func(r *Registry) { r.lookup("ws1", "shared-1", 2, "c2").approval.Supersedes = RunRef{} },
		"a superseded run named twice": func(r *Registry) {
			other := r.lookup("ws1", "shared-1", 2, "zero")
			other.published, other.approval.Supersedes = true, first
		},
		"a supersede of another period": func(r *Registry) {
			r.find("ws1", "shared-1", 1).spec.PeriodEnd = r.find("ws1", "shared-1", 1).spec.PeriodEnd.Add(day)
		},
		"a run withdrawn as superseded by none": func(r *Registry) { r.lookup("ws1", "shared-1", 2, "zero").reason = Superseded },
		"a missing chunk": func(r *Registry) {
			delete(r.lookup("ws1", "shared-1", 2, "c2").chunks, place{"", 1})
		},
		"a target staged twice": func(r *Registry) {
			part := r.lookup("ws1", "shared-1", 2, "c2").chunks[place{"", 1}]
			part.weights = append(part.weights, part.weights[0])
		},
		"a review of another digest":       func(r *Registry) { r.lookup("ws1", "shared-1", 2, "c2").review.Digest = "x" },
		"a review of another run":          func(r *Registry) { r.lookup("ws1", "shared-1", 2, "c2").review.Run = "c1" },
		"a reviewer who staged":            func(r *Registry) { r.lookup("ws1", "shared-1", 2, "c2").writers["reviewer"] = true },
		"a publisher who opened":           func(r *Registry) { r.lookup("ws1", "shared-1", 2, "c2").approval.Approver = "opener" },
		"a version approved by its opener": func(r *Registry) { r.find("ws1", "shared-1", 1).approver = "opener" },
		"a settlement approved by its proposer": func(r *Registry) {
			r.lookup("ws1", "shared-1", 2, "zero").order[0].Approver = "proposer"
		},
		"a settlement without an approver": func(r *Registry) { r.lookup("ws1", "shared-1", 2, "zero").order[0].Approver = "" },
		"I7, a target total":               func(r *Registry) { r.lookup("ws1", "shared-1", 2, "c2").totals[0].Amount = "999" },
		"I7, a missing total": func(r *Registry) {
			held := r.lookup("ws1", "shared-1", 3, "sim")
			held.totals = held.totals[1:]
		},
		"I7, an extra total": func(r *Registry) {
			held := r.lookup("ws1", "shared-1", 3, "sim")
			held.totals = append(held.totals, held.totals[len(held.totals)-1])
		},
		"I7, a bearer sum":                func(r *Registry) { r.lookup("ws1", "shared-1", 1, "c1").byBearer[MSP] = "0" },
		"I7, a share that does not parse": func(r *Registry) { r.lookup("ws1", "shared-1", 2, "c2").shares[0].Amount = "x" },
		"a use of a withdrawn run":        func(r *Registry) { r.lookup("ws1", "shared-1", 2, "c2").state = Withdrawn },
		"an active count off the book":    func(r *Registry) { r.lookup("ws1", "shared-1", 2, "c2").active++ },
	} {
		h, _ := everyKind(t)
		h.r.mu.Lock()
		if err := h.r.audit(); err != nil {
			t.Fatal(err)
		}
		breakIt(h.r)
		err := h.r.audit()
		h.r.mu.Unlock()
		if err == nil {
			t.Errorf("%s: the audit passed", name)
		}
	}
}

func TestTheLargestRunJournalIsBoundedByLimits(t *testing.T) {
	const chunks, weights = 8, 500
	h := newHarness(t, func(l *Limits) { l.Chunks, l.ChunkWeights, l.Targets = chunks, weights, chunks*weights })
	recorder := h.attach()
	h.pool(capped(1, 10, "999999999999", ""))
	if _, err := h.r.StartRun("ws1", "shared-1", 1, RunSpec{ID: "big", Purpose: Chargeback, Chunks: chunks}, "starter"); err != nil {
		t.Fatal(err)
	}
	for position := 1; position <= chunks; position++ {
		staged := make([]Weight, weights)
		for index := range staged {
			id := strings.Repeat("t", maxIDBytes-9) + fmt.Sprintf("%09d", position*weights+index)
			staged[index] = w(id, Organization, "99999999.9999")
		}
		if _, err := h.r.StageChunk("ws1", "shared-1", 1, "big", position, staged, "starter"); err != nil {
			t.Fatal(err)
		}
	}
	if state := h.seal(1, "big"); state != Sealed {
		t.Fatal(state)
	}
	h.publish(1, "big")
	total, largest := 0, 0
	for _, op := range recorder.ops {
		body, err := json.Marshal(op)
		if err != nil {
			t.Fatal(err)
		}
		total += len(body)
		if op.Kind == OpStage {
			largest = max(largest, len(body))
		}
	}
	one, _ := json.Marshal(w(strings.Repeat("t", maxIDBytes), Organization, "99999999.9999"))
	if bound := 512 + weights*(len(one)+1); largest > bound {
		t.Fatalf("a stage record of %d bytes exceeds %d", largest, bound)
	}
	t.Logf("%d ops, %d bytes in all, largest stage record %d bytes, %d bytes per weight", len(recorder.ops), total, largest, len(one)+1)
	r, _, err := restored(t, recorder.ops, func(l *Limits) { l.Chunks, l.ChunkWeights, l.Targets = chunks, weights, chunks*weights })
	if err != nil || r.dump() != h.r.dump() {
		t.Fatal("the largest run does not restore", err)
	}
	_, _, err = restored(t, recorder.ops, nil)
	if !errors.Is(err, ErrConfig) {
		t.Fatal("the largest run restored under smaller limits", err)
	}
}
