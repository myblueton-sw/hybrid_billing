package reconcile

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func inSpace(workspace string, s RunSpec) RunSpec {
	s.WorkspaceID = workspace
	return s
}

func TestNewLimitsRefuseZeroAndDisorder(t *testing.T) {
	clock := &testClock{at: start}
	for name, change := range map[string]func(*Limits){
		"no workspaces":               func(l *Limits) { l.Workspaces = 0 },
		"no installation runs":        func(l *Limits) { l.TotalRuns = 0 },
		"negative workspaces":         func(l *Limits) { l.Workspaces = -1 },
		"a workspace above the total": func(l *Limits) { l.Runs, l.TotalRuns = 10, 9 },
	} {
		limits := testLimits()
		change(&limits)
		if _, err := NewRegistry(limits, nil, testProfile(t), clock.read); err != ErrInvalid {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestTheInstallationRunCapIsReservedAndGivenBack(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.Runs, l.TotalRuns, l.Workspaces = 3, 3, 3 })
	h.open(doc("r1", 1, "USD", "10", 1))
	h.open(inSpace("ws2", doc("r1", 1, "USD", "10", 1)))
	before := h.r.dump()
	for name, c := range map[string]struct {
		spec RunSpec
		want error
	}{
		"a conflicting repeat":      {doc("r1", 1, "USD", "11", 1), ErrConflict},
		"the same subject":          {doc("r9", 1, "USD", "10", 1), ErrConflict},
		"rounding over the maximum": {func() RunSpec { s := doc("r9", 2, "USD", "10", 1); s.Rounding = "0.06"; return s }(), ErrRejected},
		"rounding in a new space":   {func() RunSpec { s := inSpace("ws3", doc("r9", 2, "USD", "10", 1)); s.Rounding = "0.06"; return s }(), ErrRejected},
		"more parts than a run may": {doc("r9", 2, "USD", "10", 2000), ErrLimit},
		"an unknown basis":          {func() RunSpec { s := doc("r9", 2, "USD", "10", 1); s.Basis = "other"; return s }(), ErrInvalid},
	} {
		_, err := h.r.Open(c.spec)
		wantErr(t, err, c.want, name)
		if h.r.runs.Load() != 2 {
			t.Fatalf("%s kept a reservation: %d", name, h.r.runs.Load())
		}
	}
	h.unchanged(before, "refusals")
	h.open(inSpace("ws3", doc("r1", 1, "USD", "10", 1)))
	before = h.r.dump()
	_, err := h.r.Open(doc("r2", 2, "USD", "10", 1))
	wantErr(t, err, ErrLimit, "a fourth run in the installation")
	if state, err := h.r.Open(doc("r1", 1, "USD", "10", 1)); err != nil || state != Open {
		t.Fatal("an identical repeat at the cap", state, err)
	}
	h.unchanged(before, "at the cap")
	if h.r.runs.Load() != 3 {
		t.Fatal(h.r.runs.Load())
	}
}

func TestTheWorkspaceLimitAndThePerWorkspaceRunLimit(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.Runs, l.Workspaces = 1, 2 })
	h.open(doc("r1", 1, "USD", "10", 1))
	h.open(inSpace("ws2", doc("r1", 1, "USD", "10", 1)))
	before := h.r.dump()
	_, err := h.r.Open(inSpace("ws3", doc("r1", 1, "USD", "10", 1)))
	wantErr(t, err, ErrLimit, "a third workspace")
	_, err = h.r.Open(doc("r2", 2, "USD", "10", 1))
	wantErr(t, err, ErrLimit, "a second run in one workspace")
	h.unchanged(before, "limits")
	if h.r.runs.Load() != 2 {
		t.Fatal(h.r.runs.Load())
	}
}

func TestAPanicInsideOpenReleasesTheReservationAndTheLock(t *testing.T) {
	h := newHarness(t, nil)
	h.open(doc("r1", 1, "USD", "10", 1))
	ws := h.r.workspaces["ws1"]
	ws.runs = nil
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("no panic")
			}
		}()
		h.r.Open(doc("r2", 2, "USD", "10", 1))
	}()
	if h.r.runs.Load() != 1 {
		t.Fatal(h.r.runs.Load())
	}
	done := make(chan error, 1)
	go func() {
		_, err := h.r.Run("ws1", "r2")
		done <- err
	}()
	select {
	case err := <-done:
		wantErr(t, err, ErrNotFound, "the workspace lock is free again")
	case <-time.After(5 * time.Second):
		t.Fatal("the workspace lock is still held")
	}
}

func TestOneWorkspaceWaitsAloneOnItsLock(t *testing.T) {
	h := newHarness(t, nil)
	h.open(doc("r1", 1, "USD", "10", 1))
	h.open(inSpace("ws2", doc("r1", 1, "USD", "10", 1)))
	h.r.workspaces["ws1"].mu.Lock()
	done := make(chan error, 1)
	go func() {
		if _, err := h.r.Post("ws2", "r1", bill("p1", "10")); err != nil {
			done <- err
			return
		}
		if _, _, err := h.r.Close("ws2", "r1"); err != nil {
			done <- err
			return
		}
		_, err := h.r.Open(inSpace("ws3", doc("r1", 1, "USD", "10", 1)))
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("another workspace waited on ws1")
	}
	h.r.workspaces["ws1"].mu.Unlock()
}

func TestConcurrentWorkspacesHoldTheCaps(t *testing.T) {
	const spaces, workers, rounds = 6, 12, 30
	h := newHarness(t, func(l *Limits) { l.Runs, l.TotalRuns, l.Workspaces = 20, 50, spaces-2 })
	var wait sync.WaitGroup
	var opened, refused, wrong, over atomic.Int64
	stop := make(chan struct{})
	var watch sync.WaitGroup
	watch.Add(1)
	go func() {
		defer watch.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			if held := h.r.runs.Load(); held < 0 || held > 50 {
				over.Add(1)
			}
		}
	}()
	for worker := 0; worker < workers; worker++ {
		wait.Add(1)
		go func(worker int) {
			defer wait.Done()
			for round := 0; round < rounds; round++ {
				workspace := fmt.Sprintf("ws%d", (worker+round)%spaces)
				spec := inSpace(workspace, doc(fmt.Sprintf("r%d-%d", worker, round), 1, "USD", "10", 1))
				spec.Document = fmt.Sprintf("inv-%d-%d", worker, round)
				_, err := h.r.Open(spec)
				if err == ErrLimit {
					refused.Add(1)
					continue
				}
				if err != nil {
					wrong.Add(1)
					continue
				}
				opened.Add(1)
				if _, err := h.r.Post(workspace, spec.ID, bill("p1", "10")); err != nil {
					wrong.Add(1)
				}
				if _, verdict, err := h.r.Close(workspace, spec.ID); err != nil || verdict != Explained {
					wrong.Add(1)
				}
				if ready, err := h.r.Readiness(workspace, spec.ID); err != nil || ready.Verdict != Ready {
					wrong.Add(1)
				}
			}
		}(worker)
	}
	wait.Wait()
	close(stop)
	watch.Wait()
	if wrong.Load() != 0 || over.Load() != 0 || opened.Load() != 50 || refused.Load() == 0 || h.r.runs.Load() != 50 || len(h.r.workspaces) != spaces-2 {
		t.Fatalf("wrong %d over %d opened %d refused %d held %d spaces %d", wrong.Load(), over.Load(), opened.Load(), refused.Load(), h.r.runs.Load(), len(h.r.workspaces))
	}
	total := 0
	for _, ws := range h.r.workspaces {
		total += len(ws.runs)
	}
	if total != 50 {
		t.Fatal(total)
	}
}
