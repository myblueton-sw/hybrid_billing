package normalize

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func in(workspace string, s RunSpec) RunSpec {
	s.WorkspaceID = workspace
	return s
}

func (h *harness) total() int64 { return h.r.rows.Load() }

func TestNewLimitsRefuseZeroAndDisorder(t *testing.T) {
	clock := &testClock{at: start}
	for name, change := range map[string]func(*Limits){
		"no workspaces":                func(l *Limits) { l.Workspaces = 0 },
		"no workspace rows":            func(l *Limits) { l.WorkspaceRows = 0 },
		"no installation rows":         func(l *Limits) { l.TotalRows = 0 },
		"negative workspaces":          func(l *Limits) { l.Workspaces = -1 },
		"a run above its workspace":    func(l *Limits) { l.Rows = l.WorkspaceRows + 1 },
		"a workspace above the total":  func(l *Limits) { l.WorkspaceRows = l.TotalRows + 1 },
		"a run above the installation": func(l *Limits) { l.Rows, l.WorkspaceRows, l.TotalRows = 10, 10, 9 },
	} {
		limits := testLimits()
		change(&limits)
		if _, err := NewRegistry(limits, testProfile(t), clock.read); err != ErrInvalid {
			t.Fatalf("%s: %v", name, err)
		}
	}
	limits := testLimits()
	limits.Rows, limits.WorkspaceRows, limits.TotalRows, limits.Workspaces = 7, 7, 7, 1
	if _, err := NewRegistry(limits, testProfile(t), clock.read); err != nil {
		t.Fatal(err)
	}
}

func TestRowsAreReservedAtOpenAgainstTheWorkspaceAndTheInstallation(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.Rows, l.WorkspaceRows, l.TotalRows = 6, 6, 10 })
	h.declare(fullEntries())
	h.adopt("ws2", mapping, 1)
	h.adopt("ws3", mapping, 1)
	h.open(spec("r1", 2, 6))
	if h.r.workspaces["ws1"].rows != 6 || h.total() != 6 {
		t.Fatal(h.r.workspaces["ws1"].rows, h.total())
	}
	before := h.r.dump()
	_, err := h.r.Open(spec("r2", 1, 1))
	wantErr(t, err, ErrLimit, "a workspace that holds its rows")
	_, err = h.r.Open(in("ws2", spec("r1", 1, 5)))
	wantErr(t, err, ErrLimit, "eleven of ten in the installation")
	_, err = h.r.Open(spec("r3", 2, 7))
	wantErr(t, err, ErrLimit, "a run above its limit")
	h.unchanged(before, "refused reservations")
	if state, err := h.r.Open(spec("r1", 2, 6)); err != nil || state != Open {
		t.Fatalf("an identical repeat at the cap: %v %v", state, err)
	}
	h.unchanged(before, "an identical repeat reserves nothing")
	if state, err := h.r.Open(in("ws2", spec("r1", 1, 4))); err != nil || state != Open {
		t.Fatal(state, err)
	}
	if h.total() != 10 {
		t.Fatal(h.total())
	}
	_, err = h.r.Open(in("ws3", spec("r1", 1, 1)))
	wantErr(t, err, ErrLimit, "a full installation")
	if h.r.space("ws3").rows != 0 || len(h.r.space("ws3").runs) != 0 {
		t.Fatal("a refused open holds rows")
	}
	if err := h.r.Abandon("ws1", "r1", TransferFailed); err != nil {
		t.Fatal(err)
	}
	if h.r.workspaces["ws1"].rows != 0 || h.total() != 4 {
		t.Fatal(h.r.workspaces["ws1"].rows, h.total())
	}
	h.open(spec("r4", 1, 2))
	h.check("r4", 1, good("a", "1", "USD"), good("b", "1", "USD"))
	h.close("r4")
	if err := h.r.Discard("ws1", "r4", WrongInput); err != nil {
		t.Fatal(err)
	}
	h.open(spec("r5", 2, 2))
	h.check("r5", 1, good("a", "1", "USD"))
	if state, err := h.r.Check("ws1", "r5", 1, []Row{good("a", "2", "USD")}); err != nil || state != Inconsistent {
		t.Fatal(state, err)
	}
	if h.r.workspaces["ws1"].rows != 0 || h.total() != 4 {
		t.Fatal(h.r.workspaces["ws1"].rows, h.total())
	}
}

func TestTheWorkspaceLimit(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.Workspaces = 2 })
	h.declare(fullEntries())
	h.adopt("ws2", mapping, 1)
	h.open(spec("r1", 1, 1))
	h.open(in("ws2", spec("r1", 1, 1)))
	before := h.r.dump()
	_, err := h.r.ProposeAdoption("ws3", mapping, 1, "proposer-1")
	wantErr(t, err, ErrLimit, "a third workspace")
	_, err = h.r.Open(in("ws3", spec("r1", 1, 1)))
	wantErr(t, err, ErrRejected, "a third workspace without an adoption")
	h.unchanged(before, "a third workspace")
	for _, refused := range []func(*RunSpec){
		func(s *RunSpec) { s.Revision = 9 },
		func(s *RunSpec) { s.Chunks = 300 },
		func(s *RunSpec) { s.Rows = 2000000 },
	} {
		s := in("ws9", spec("r1", 1, 1))
		refused(&s)
		if _, err := h.r.Open(s); err == nil {
			t.Fatal("refused")
		}
	}
	h.unchanged(before, "refused opens admit no workspace")
	if err := h.r.Abandon("ws1", "r1", TransferFailed); err != nil {
		t.Fatal(err)
	}
	_, err = h.r.ProposeAdoption("ws3", mapping, 1, "proposer-1")
	wantErr(t, err, ErrLimit, "an emptied workspace still counts")
	h.open(spec("r2", 1, 1))
}

func TestEveryRefusedOpenGivesItsReservationBack(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.Runs, l.Rows, l.WorkspaceRows, l.TotalRows, l.Workspaces = 2, 5, 5, 8, 2 })
	h.declare(testEntries())
	h.open(spec("r1", 1, 3))
	h.declare(fullEntries())
	h.adopt("ws2", mapping, 2)
	paths := map[string]struct {
		spec RunSpec
		want error
	}{
		"conflict":            {spec("r1", 1, 2), ErrConflict},
		"older revision":      {spec("r2", 1, 1), ErrRejected},
		"unknown revision":    {func() RunSpec { s := spec("r2", 1, 1); s.Revision = 7; return s }(), ErrNotFound},
		"workspace rows":      {func() RunSpec { s := spec("r2", 1, 3); s.Revision = 2; return s }(), ErrLimit},
		"run rows":            {func() RunSpec { s := spec("r2", 1, 6); s.Revision = 2; return s }(), ErrLimit},
		"installation rows":   {func() RunSpec { s := in("ws2", spec("r1", 1, 4)); s.Revision = 2; return s }(), nil},
		"installation filled": {func() RunSpec { s := spec("r2", 1, 2); s.Revision = 2; return s }(), ErrLimit},
		"no adoption":         {func() RunSpec { s := in("ws3", spec("r1", 1, 1)); s.Revision = 2; return s }(), ErrRejected},
	}
	for _, name := range []string{"conflict", "older revision", "unknown revision", "workspace rows", "run rows", "installation rows", "installation filled", "no adoption"} {
		path := paths[name]
		before := h.total()
		_, err := h.r.Open(path.spec)
		wantErr(t, err, path.want, name)
		want := before
		if path.want == nil {
			want += int64(path.spec.Rows)
		}
		if h.total() != want {
			t.Fatalf("%s: %d reserved, want %d", name, h.total(), want)
		}
	}
	second := spec("r2", 1, 1)
	second.Revision = 2
	if err := h.r.Abandon("ws2", "r1", Superseded); err != nil {
		t.Fatal(err)
	}
	h.open(second)
	third := spec("r3", 1, 1)
	third.Revision = 2
	before := h.total()
	_, err := h.r.Open(third)
	wantErr(t, err, ErrLimit, "run limit")
	if h.total() != before {
		t.Fatal(h.total(), before)
	}
}

func TestAPanicInsideOpenReleasesTheReservationAndTheLock(t *testing.T) {
	h := newHarness(t, nil)
	h.declare(fullEntries())
	h.open(spec("r1", 1, 2))
	ws := h.r.workspaces["ws1"]
	before := h.total()
	ws.runs = nil
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("no panic")
			}
		}()
		h.r.Open(spec("r2", 1, 3))
	}()
	if h.total() != before || ws.rows != 2 {
		t.Fatal(h.total(), ws.rows)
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
	h.declare(fullEntries())
	h.adopt("ws2", mapping, 1)
	h.adopt("ws3", mapping, 1)
	h.open(spec("r1", 1, 1))
	h.open(in("ws2", spec("r1", 1, 1)))
	h.r.workspaces["ws1"].mu.Lock()
	done := make(chan error, 1)
	go func() {
		s := in("ws2", spec("r2", 1, 1))
		if _, err := h.r.Open(s); err != nil {
			done <- err
			return
		}
		if _, err := h.r.Check("ws2", "r2", 1, []Row{good("a", "1", "USD")}); err != nil {
			done <- err
			return
		}
		if _, _, err := h.r.Close("ws2", "r2"); err != nil {
			done <- err
			return
		}
		if _, err := h.r.Latest(mapping); err != nil {
			done <- err
			return
		}
		_, err := h.r.Open(in("ws3", spec("r1", 1, 1)))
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

func TestConcurrentWorkspacesHoldEveryCap(t *testing.T) {
	const spaces, workers, rounds = 6, 12, 40
	h := newHarness(t, func(l *Limits) {
		l.Rows, l.WorkspaceRows, l.TotalRows, l.Workspaces, l.Runs = 4, 10, 24, spaces-2, 1000
	})
	h.declare(fullEntries())
	for _, space := range []string{"ws0", "ws2", "ws3"} {
		h.adopt(space, mapping, 1)
	}
	if _, err := h.r.ProposeAdoption("ws4", mapping, 1, "proposer-1"); err != ErrLimit {
		t.Fatal("a fifth workspace adopted", err)
	}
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
			if held := h.total(); held < 0 || held > 24 {
				over.Add(1)
			}
			h.r.Latest(mapping)
		}
	}()
	for worker := 0; worker < workers; worker++ {
		wait.Add(1)
		go func(worker int) {
			defer wait.Done()
			for round := 0; round < rounds; round++ {
				workspace := fmt.Sprintf("ws%d", (worker+round)%spaces)
				s := in(workspace, spec(fmt.Sprintf("r%d-%d", worker, round), 2, 4))
				s.Expected = map[string]map[string]string{"billed": {"USD": "4"}}
				_, err := h.r.Open(s)
				if err == ErrLimit || err == ErrRejected && (worker+round)%spaces >= spaces-2 {
					refused.Add(1)
					continue
				}
				if err != nil {
					wrong.Add(1)
					continue
				}
				opened.Add(1)
				for chunk := 1; chunk <= 2; chunk++ {
					rows := []Row{good(fmt.Sprintf("a%d", chunk), "1", "USD"), good(fmt.Sprintf("b%d", chunk), "1", "USD")}
					if _, err := h.r.Check(workspace, s.ID, chunk, rows); err != nil {
						wrong.Add(1)
					}
				}
				switch round % 3 {
				case 0:
					if err := h.r.Abandon(workspace, s.ID, TransferFailed); err != nil {
						wrong.Add(1)
					}
				default:
					if _, _, err := h.r.Close(workspace, s.ID); err != nil {
						wrong.Add(1)
					}
					if view, err := h.r.Run(workspace, s.ID); err != nil || verdicts(view) != "conformant[] ready[]" {
						wrong.Add(1)
					}
					if err := h.r.Discard(workspace, s.ID, DiscardSuperseded); err != nil {
						wrong.Add(1)
					}
				}
			}
		}(worker)
	}
	wait.Wait()
	close(stop)
	watch.Wait()
	if wrong.Load() != 0 || over.Load() != 0 || opened.Load() == 0 || refused.Load() == 0 {
		t.Fatalf("wrong %d over %d opened %d refused %d", wrong.Load(), over.Load(), opened.Load(), refused.Load())
	}
	if h.total() != 0 || len(h.r.workspaces) != spaces-2 {
		t.Fatal(h.total(), len(h.r.workspaces))
	}
	for id, ws := range h.r.workspaces {
		if ws.rows != 0 {
			t.Fatal(id, ws.rows)
		}
	}
}
