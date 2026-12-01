package normalize

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
)

var countKey = CountKey{Provider: "aws", Scope: "payer-1", Period: "2026-10", Target: "t1"}

func expectTwo(s *RunSpec) {
	s.Expected = map[string]map[string]string{"billed": {"USD": "2"}}
}

func (h *harness) eligible(id string) {
	h.t.Helper()
	s := spec(id, 1, 2)
	s.Revision = uint64(len(h.r.mappings[mapping]))
	expectTwo(&s)
	h.open(s)
	h.check(id, 1, good("a", "1", "USD"), good("b", "1", "USD"))
	if view := h.close(id); verdicts(view) != "conformant[] ready[]" {
		h.t.Fatal(verdicts(view))
	}
}

func (h *harness) effective() EffectiveView {
	h.t.Helper()
	view, err := h.r.Effective("ws1", countKey)
	if err != nil {
		h.t.Fatal(err)
	}
	return view
}

func (h *harness) standing(id string) Standing {
	h.t.Helper()
	standing, err := h.r.Standing("ws1", id)
	if err != nil {
		h.t.Fatal(err)
	}
	return standing
}

func TestCheckMatchesEveryRowToAManifestRecord(t *testing.T) {
	h := newHarness(t, nil)
	h.declare(fullEntries())
	h.inputs.set(func(_ Subject, s *ManifestState) error {
		s.Holds = func(key RowKey, digest string) bool {
			return key.Key == "a" && digest == "da" || key.Key == "b" && digest == "db"
		}
		return nil
	})
	s := spec("r1", 1, 2)
	expectTwo(&s)
	h.open(s)
	before := h.r.dump()
	for name, rows := range map[string][]Row{
		"a row the manifest does not hold": {withDigest(good("a", "1", "USD"), "da"), withDigest(good("z", "1", "USD"), "dz")},
		"a row with another digest":        {withDigest(good("a", "1", "USD"), "da"), withDigest(good("b", "1", "USD"), "da")},
		"a row without a digest":           {withDigest(good("a", "1", "USD"), "da"), good("b", "1", "USD")},
	} {
		_, err := h.r.Check("ws1", "r1", 1, rows)
		wantErr(t, err, ErrRecordMismatch, name)
		h.unchanged(before, name)
	}
	h.check("r1", 1, withDigest(good("a", "1", "USD"), "da"), withDigest(good("b", "1", "USD"), "db"))
	if view := h.close("r1"); verdicts(view) != "conformant[] ready[]" || h.standing("r1") != Counted {
		t.Fatal(verdicts(view), h.standing("r1"))
	}
	h.open(func() RunSpec { s := spec("r2", 1, 2); expectTwo(&s); return s }())
	h.check("r2", 1, withDigest(good("a", "1", "USD"), "da"), withDigest(good("a", "1", "USD"), "da"))
	view := h.close("r2")
	if verdicts(view) != "nonconformant[rows_quarantined] not_ready[rows_quarantined totals_differ records_not_covered]" || counts(view) != "2=0+0+2" || h.standing("r2") != StandingNotReady {
		t.Fatal("a record no row covers", verdicts(view), counts(view))
	}
}

func withDigest(row Row, digest string) Row {
	row.Digest = digest
	return row
}

func TestOneCountedRunPerSubjectAndTarget(t *testing.T) {
	h := newHarness(t, nil)
	h.declare(testEntries())
	partial := spec("partial", 1, 2)
	expectTwo(&partial)
	h.open(partial)
	h.check("partial", 1, good("a", "1", "USD"), good("b", "1", "USD"))
	if view := h.close("partial"); verdicts(view) != "partial[mapping_partial] ready[]" || h.standing("partial") != StandingPartial || h.effective().Standing != StandingNone {
		t.Fatal("a partial run counts", verdicts(view), h.standing("partial"), h.effective())
	}
	h.declare(fullEntries())
	duplicate := spec("dup", 1, 2)
	duplicate.Revision = 2
	expectTwo(&duplicate)
	h.open(duplicate)
	h.check("dup", 1, good("a", "1", "USD"), good("a", "1", "USD"))
	h.close("dup")
	if h.standing("dup") != StandingNotReady || h.effective().Standing != StandingNone {
		t.Fatal("a run with a duplicate key counts")
	}
	h.eligible("r1")
	h.eligible("r2")
	if view := h.effective(); view != (EffectiveView{Run: "r1", Manifest: 2, Standing: Counted, Usable: true}) {
		t.Fatalf("%+v", view)
	}
	if h.standing("r1") != Counted || h.standing("r2") != Candidate {
		t.Fatal(h.standing("r1"), h.standing("r2"))
	}
	if view, err := h.r.Effective("ws2", countKey); err != nil || view.Standing != StandingNone || view.Run != "" {
		t.Fatal("another workspace sees the counted run", view, err)
	}
	other := countKey
	other.Target = "t2"
	if view := func() EffectiveView { v, _ := h.r.Effective("ws1", other); return v }(); view.Run != "" {
		t.Fatal("another target", view)
	}
	wantErr(t, h.r.ProposeReplacement("ws1", countKey, "r1", "alice"), ErrRejected, "replacing the counted run by itself")
	wantErr(t, h.r.ProposeReplacement("ws1", countKey, "partial", "alice"), ErrRejected, "replacing by a partial run")
	wantErr(t, h.r.ProposeReplacement("ws1", countKey, "dup", "alice"), ErrRejected, "replacing by a run that is not ready")
	if err := h.r.ProposeReplacement("ws1", countKey, "r2", "alice"); err != nil {
		t.Fatal(err)
	}
	wantErr(t, h.r.ProposeReplacement("ws1", countKey, "r2", "carol"), ErrConflict, "a second proposal")
	wantErr(t, h.r.ApproveReplacement("ws1", countKey, "r2", "alice", allowed), ErrRejected, "self-approval")
	wantErr(t, h.r.ApproveReplacement("ws1", countKey, "r2", "bob", func(a string) bool { return a != "alice" }), ErrRejected, "a proposer who lost the right")
	wantErr(t, h.r.ApproveReplacement("ws1", countKey, "r1", "bob", allowed), ErrConflict, "another run")
	if h.effective().Run != "r1" {
		t.Fatal("a refused approval moved the pointer")
	}
	if err := h.r.ApproveReplacement("ws1", countKey, "r2", "bob", allowed); err != nil {
		t.Fatal(err)
	}
	if view := h.effective(); view.Run != "r2" || !view.Usable || h.standing("r1") != Candidate {
		t.Fatalf("a whole replacement: %+v %s", view, h.standing("r1"))
	}
	if err := h.r.ProposeReplacement("ws1", countKey, "r1", "carol"); err != nil {
		t.Fatal(err)
	}
	wantErr(t, h.r.WithdrawReplacement("ws1", countKey, "r1", "dave"), ErrRejected, "another person withdraws")
	if err := h.r.WithdrawReplacement("ws1", countKey, "r1", "carol"); err != nil {
		t.Fatal(err)
	}
	wantErr(t, h.r.ApproveReplacement("ws1", countKey, "r1", "bob", allowed), ErrNotFound, "a withdrawn proposal")
	if err := h.r.Discard("ws1", "r2", WrongInput); err != nil {
		t.Fatal(err)
	}
	if view := h.effective(); view.Standing != StandingNone || view.Run != "" {
		t.Fatal("a discarded run stays counted", view)
	}
}

func TestANewerManifestSupersedesForGood(t *testing.T) {
	h := newHarness(t, nil)
	h.declare(fullEntries())
	h.eligible("r1")
	h.eligible("r2")
	h.inputs.set(func(_ Subject, s *ManifestState) error { s.Latest = s.Number + 1; return nil })
	if view := h.effective(); view != (EffectiveView{Standing: InputSuperseded, Superseded: "r1"}) {
		t.Fatalf("%+v", view)
	}
	h.inputs.set(nil)
	if view := h.effective(); view.Standing != StandingNone || view.Run != "" {
		t.Fatal("the pointer came back", view)
	}
	if h.standing("r1") != InputSuperseded || h.standing("r2") != Candidate {
		t.Fatal(h.standing("r1"), h.standing("r2"))
	}
	wantErr(t, h.r.ProposeReplacement("ws1", countKey, "r2", "alice"), ErrRejected, "no fallback to another run")
	newer := spec("r3", 1, 3)
	newer.Expected = map[string]map[string]string{"billed": {"USD": "3"}}
	h.open(newer)
	h.check("r3", 1, good("a", "1", "USD"), good("b", "1", "USD"), good("c", "1", "USD"))
	h.close("r3")
	if view := h.effective(); view.Run != "r3" || view.Manifest != 3 || !view.Usable {
		t.Fatalf("the latest manifest counts: %+v", view)
	}
	h.eligible("r4")
	if view := h.effective(); view.Run != "r3" || h.standing("r4") != Candidate {
		t.Fatalf("an older manifest never takes over: %+v %s", view, h.standing("r4"))
	}
}

func TestATemporaryLossKeepsThePointer(t *testing.T) {
	for name, c := range map[string]struct {
		loss func(Subject, *ManifestState) error
		want Standing
	}{
		"unavailable originals": {func(_ Subject, s *ManifestState) error { s.OriginalsUnavailable = true; return nil }, StandingUnavailable},
		"a link that stops counting": {func(_ Subject, s *ManifestState) error {
			s.Links = []LinkState{{Collection: "c", Effective: true}}
			return nil
		}, StandingNotCountable},
		"intake cannot be read": {func(Subject, *ManifestState) error { return fmt.Errorf("down") }, StandingInputsUnreadable},
	} {
		h := newHarness(t, nil)
		h.declare(fullEntries())
		h.eligible("r1")
		h.inputs.set(c.loss)
		for round := 0; round < 3; round++ {
			if view := h.effective(); view != (EffectiveView{Run: "r1", Manifest: 2, Standing: c.want}) {
				t.Fatalf("%s: %+v", name, view)
			}
		}
		if h.standing("r1") != Counted {
			t.Fatal(name, h.standing("r1"))
		}
		h.inputs.set(nil)
		if view := h.effective(); view != (EffectiveView{Run: "r1", Manifest: 2, Standing: Counted, Usable: true}) {
			t.Fatalf("%s after recovery: %+v", name, view)
		}
	}
}

func TestConcurrentClosesCountOneRun(t *testing.T) {
	for round := 0; round < 10; round++ {
		h := newHarness(t, nil)
		h.declare(fullEntries())
		for worker := 0; worker < 8; worker++ {
			s := spec(fmt.Sprintf("r%d", worker), 1, 2)
			expectTwo(&s)
			h.open(s)
			h.check(s.ID, 1, good("a", "1", "USD"), good("b", "1", "USD"))
		}
		var wait sync.WaitGroup
		var failures atomic.Int64
		for worker := 0; worker < 8; worker++ {
			wait.Add(1)
			go func(worker int) {
				defer wait.Done()
				if _, _, err := h.r.Close("ws1", fmt.Sprintf("r%d", worker)); err != nil {
					failures.Add(1)
				}
				if _, err := h.r.Effective("ws1", countKey); err != nil {
					failures.Add(1)
				}
			}(worker)
		}
		wait.Wait()
		counted := 0
		for worker := 0; worker < 8; worker++ {
			if h.standing(fmt.Sprintf("r%d", worker)) == Counted {
				counted++
			}
		}
		if failures.Load() != 0 || counted != 1 || !h.effective().Usable {
			t.Fatal(failures.Load(), counted)
		}
	}
}

func TestDifferentContentOnTheCountedManifestIsAConflict(t *testing.T) {
	h := newHarness(t, nil)
	h.declare(fullEntries())
	h.eligible("r1")
	h.eligible("same")
	if view := h.effective(); view != (EffectiveView{Run: "r1", Manifest: 2, Standing: Counted, Usable: true}) {
		t.Fatalf("identical content: %+v", view)
	}
	other := func(id string) {
		t.Helper()
		s := spec(id, 1, 2)
		s.Revision = uint64(len(h.r.mappings[mapping]))
		expectTwo(&s)
		h.open(s)
		h.check(id, 1, good("a", "1.5", "USD"), good("b", "0.5", "USD"))
		if view := h.close(id); verdicts(view) != "conformant[] ready[]" {
			t.Fatal(verdicts(view))
		}
	}
	other("r2")
	other("r3")
	conflict := EffectiveView{Run: "r1", Manifest: 2, Standing: CountedConflict}
	if view := h.effective(); view != conflict {
		t.Fatalf("%+v", view)
	}
	if err := h.r.Discard("ws1", "r2", WrongInput); err != nil {
		t.Fatal(err)
	}
	if view := h.effective(); view != conflict {
		t.Fatal("one of two conflicting runs remains", view)
	}
	if err := h.r.Discard("ws1", "r3", WrongInput); err != nil {
		t.Fatal(err)
	}
	if view := h.effective(); !view.Usable || view.Run != "r1" {
		t.Fatal("discarding every conflicting run resolves it", view)
	}
	other("r4")
	if view := h.effective(); view != conflict {
		t.Fatal(view)
	}
	if err := h.r.ProposeReplacement("ws1", countKey, "r4", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := h.r.ApproveReplacement("ws1", countKey, "r4", "bob", allowed); err != nil {
		t.Fatal(err)
	}
	if view := h.effective(); view != (EffectiveView{Run: "r4", Manifest: 2, Standing: Counted, Usable: true}) {
		t.Fatalf("a replacement picks one: %+v", view)
	}
	other("r5")
	if view := h.effective(); !view.Usable {
		t.Fatal("the same content as the replacement", view)
	}
	h.eligible("r6")
	if view := h.effective(); view.Standing != CountedConflict {
		t.Fatal("the first content now differs from the counted run", view)
	}
	if err := h.r.Discard("ws1", "r4", WrongInput); err != nil {
		t.Fatal(err)
	}
	if view := h.effective(); view.Standing != StandingNone {
		t.Fatal("discarding the counted run clears the pointer and its conflict", view)
	}
}
