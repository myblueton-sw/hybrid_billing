package normalize

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func countable(collections ...string) func(Subject, *ManifestState) error {
	return func(_ Subject, state *ManifestState) error {
		for _, collection := range collections {
			state.Links = append(state.Links, LinkState{Collection: collection, Effective: true, Countable: true})
		}
		return nil
	}
}

func TestOpenChecksTheManifestItself(t *testing.T) {
	cases := map[string]struct {
		change func(Subject, *ManifestState) error
		want   error
	}{
		"another workspace":       {func(Subject, *ManifestState) error { return ErrManifestMissing }, ErrSubjectMismatch},
		"another number":          {func(_ Subject, s *ManifestState) error { s.Number++; return nil }, ErrSubjectMismatch},
		"a superseded manifest":   {func(_ Subject, s *ManifestState) error { s.Latest++; return nil }, ErrManifestNotLatest},
		"unavailable originals":   {func(_ Subject, s *ManifestState) error { s.OriginalsUnavailable = true; return nil }, ErrOriginalsUnavailable},
		"fewer records than rows": {func(_ Subject, s *ManifestState) error { s.Records--; return nil }, ErrRecordMismatch},
		"a collection not countable": {func(_ Subject, s *ManifestState) error {
			s.Links = []LinkState{{Collection: "c", Effective: true}}
			return nil
		}, ErrCollectionNotCountable},
		"a stale collection": {func(_ Subject, s *ManifestState) error {
			s.Links = []LinkState{{Collection: "c", Effective: true, Countable: true, Stale: true}}
			return nil
		}, ErrCollectionNotCountable},
		"a collection not effective": {func(_ Subject, s *ManifestState) error {
			s.Links = []LinkState{{Collection: "c", Countable: true}}
			return nil
		}, ErrCollectionNotCountable},
		"one of two links refused": {func(_ Subject, s *ManifestState) error {
			s.Links = []LinkState{{Collection: "a", Effective: true, Countable: true}, {Collection: "b"}}
			return nil
		}, ErrCollectionNotCountable},
		"intake cannot be read": {func(Subject, *ManifestState) error { return errors.New("down") }, ErrInputsUnavailable},
	}
	for name, c := range cases {
		h := newHarness(t, nil)
		h.declare(fullEntries())
		h.inputs.set(c.change)
		before := h.r.dump()
		_, err := h.r.Open(spec("r1", 1, 2))
		wantErr(t, err, c.want, name)
		wantErr(t, err, ErrRejected, name)
		h.unchanged(before, name)
	}
	h := newHarness(t, nil)
	h.declare(fullEntries())
	var seen Subject
	h.inputs.set(func(at Subject, s *ManifestState) error { seen = at; return countable("col-1")(at, s) })
	h.open(spec("r1", 1, 2))
	if seen != (Subject{WorkspaceID: "ws1", Provider: "aws", Scope: "payer-1", Period: "2026-10"}) {
		t.Fatalf("%+v", seen)
	}
	opened, closed, err := h.r.Recorded("ws1", "r1")
	if err != nil || closed != nil || opened.Number != 2 || len(opened.Links) != 1 || opened.Links[0].Collection != "col-1" {
		t.Fatalf("%+v %+v %v", opened, closed, err)
	}
	h.inputs.set(func(Subject, *ManifestState) error { return ErrManifestMissing })
	calls := h.inputs.calls
	if state, err := h.r.Open(spec("r1", 1, 2)); err != nil || state != Open || h.inputs.calls != calls {
		t.Fatal("an identical repeat needs no input check", state, err)
	}
	unset, err := NewRegistry(testLimits(), testProfile(t), (&testClock{at: start}).read)
	if err != nil {
		t.Fatal(err)
	}
	wantErr(t, unset.UseInputs(nil), ErrInvalid, "no inputs")
	if err := unset.DeclareTarget(testTarget()); err != nil {
		t.Fatal(err)
	}
	if _, err := unset.DeclareMapping(mapping, 0, fullEntries()); err != nil {
		t.Fatal(err)
	}
	if _, err := unset.ProposeAdoption("ws1", mapping, 1, "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := unset.ApproveAdoption("ws1", mapping, 1, "b", allowed); err != nil {
		t.Fatal(err)
	}
	_, err = unset.Open(spec("r1", 1, 2))
	wantErr(t, err, ErrInputsUnavailable, "a registry without inputs")
	if err := unset.UseInputs(&fakeInputs{}); err != nil {
		t.Fatal(err)
	}
	wantErr(t, unset.UseInputs(&fakeInputs{}), ErrConflict, "inputs twice")
}

func TestACollectionThatStopsCountingBlocksCloseAndUse(t *testing.T) {
	h := newHarness(t, nil)
	h.declare(fullEntries())
	h.inputs.set(countable("col-1"))
	h.open(spec("r1", 1, 2))
	h.check("r1", 1, good("a", "1", "USD"), good("b", "1", "USD"))
	h.inputs.set(func(_ Subject, s *ManifestState) error {
		s.Links = []LinkState{{Collection: "col-1", Effective: true, Countable: false}}
		return nil
	})
	before := h.r.dump()
	state, reasons, err := h.r.Close("ws1", "r1")
	if state != "" || len(reasons) != 1 || reasons[0] != CollectionNotCountable || !errors.Is(err, ErrCollectionNotCountable) {
		t.Fatal(state, reasons, err)
	}
	h.unchanged(before, "a refused close")
	h.inputs.set(func(_ Subject, s *ManifestState) error { s.Latest++; return nil })
	if _, reasons, err := h.r.Close("ws1", "r1"); !errors.Is(err, ErrManifestNotLatest) || reasons[0] != ManifestNotLatest {
		t.Fatal(reasons, err)
	}
	h.inputs.set(countable("col-1"))
	h.close("r1")
	if _, closed, err := h.r.Recorded("ws1", "r1"); err != nil || closed == nil || len(closed.Links) != 1 || !closed.Links[0].Countable {
		t.Fatal(closed, err)
	}
	if _, err := h.r.Recheck("ws1", "r1"); err != nil {
		t.Fatal(err)
	}
	h.inputs.set(func(_ Subject, s *ManifestState) error {
		s.Links = []LinkState{{Collection: "col-1", Effective: true, Countable: true, Stale: true}}
		return nil
	})
	_, err = h.r.Recheck("ws1", "r1")
	wantErr(t, err, ErrCollectionNotCountable, "use after the collection went stale")
	if state, reasons, err := h.r.Close("ws1", "r1"); state != Closed || reasons != nil || err != nil {
		t.Fatal("a closed run repeats without a check", state, reasons, err)
	}
	_, err = h.r.Recheck("ws2", "r1")
	wantErr(t, err, ErrNotFound, "another workspace")
}

func TestInputsAreReadWithoutANormalizeLock(t *testing.T) {
	h := newHarness(t, nil)
	h.declare(fullEntries())
	h.open(spec("r0", 1, 1))
	h.inputs.set(func(at Subject, _ *ManifestState) error {
		if _, err := h.r.Run(at.WorkspaceID, "r0"); err != nil {
			return err
		}
		if _, err := h.r.Latest(mapping); err != nil {
			return err
		}
		return nil
	})
	done := make(chan error, 1)
	go func() {
		if _, err := h.r.Open(spec("r1", 1, 1)); err != nil {
			done <- err
			return
		}
		if _, err := h.r.Check("ws1", "r1", 1, []Row{good("a", "1", "USD")}); err != nil {
			done <- err
			return
		}
		if _, _, err := h.r.Close("ws1", "r1"); err != nil {
			done <- err
			return
		}
		_, err := h.r.Recheck("ws1", "r1")
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("an input read waited on a normalize lock")
	}
}

func TestConcurrentClosesFollowTheLiveLink(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.Runs = 1000 })
	h.declare(fullEntries())
	for _, space := range []string{"ws0", "ws2", "ws3"} {
		h.adopt(space, mapping, 1)
	}
	var flip atomic.Bool
	h.inputs.set(func(_ Subject, s *ManifestState) error {
		s.Links = []LinkState{{Collection: "col-1", Effective: true, Countable: !flip.Load()}}
		return nil
	})
	stop := make(chan struct{})
	var toggler sync.WaitGroup
	toggler.Add(1)
	go func() {
		defer toggler.Done()
		for {
			select {
			case <-stop:
				return
			default:
				flip.Store(!flip.Load())
			}
		}
	}()
	var wait sync.WaitGroup
	var closed, refused, wrong atomic.Int64
	for worker := 0; worker < 8; worker++ {
		wait.Add(1)
		go func(worker int) {
			defer wait.Done()
			workspace := fmt.Sprintf("ws%d", worker%4)
			for round := 0; round < 25; round++ {
				id := fmt.Sprintf("r%d-%d", worker, round)
				s := in(workspace, spec(id, 1, 1))
				if _, err := h.r.Open(s); err != nil {
					if !errors.Is(err, ErrCollectionNotCountable) {
						wrong.Add(1)
					}
					continue
				}
				if _, err := h.r.Check(workspace, id, 1, []Row{good("a", "1", "USD")}); err != nil {
					wrong.Add(1)
				}
				for attempt := 0; attempt < 50; attempt++ {
					_, _, err := h.r.Close(workspace, id)
					if err == nil {
						closed.Add(1)
						break
					}
					if !errors.Is(err, ErrCollectionNotCountable) {
						wrong.Add(1)
						break
					}
					refused.Add(1)
				}
			}
		}(worker)
	}
	wait.Wait()
	close(stop)
	toggler.Wait()
	if wrong.Load() != 0 || closed.Load() == 0 {
		t.Fatal(wrong.Load(), closed.Load(), refused.Load())
	}
	for _, workspace := range []string{"ws0", "ws1", "ws2", "ws3"} {
		ws := h.r.space(workspace)
		ws.mu.Lock()
		for id, held := range ws.runs {
			if held.state == Closed && (held.closedInputs == nil || !held.closedInputs.Links[0].Countable) {
				t.Errorf("%s/%s closed on a link that was not countable", workspace, id)
			}
			if !held.openedInputs.Links[0].Countable {
				t.Errorf("%s/%s opened on a link that was not countable", workspace, id)
			}
		}
		ws.mu.Unlock()
	}
}
