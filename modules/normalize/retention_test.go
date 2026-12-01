package normalize

import (
	"testing"
	"time"
)

func evictAll(Held) bool { return false }

func TestEvictionKeepsWhatMustStay(t *testing.T) {
	h := newHarness(t, nil)
	h.declare(fullEntries())
	h.eligible("counted")
	h.eligible("same")
	other := func(id string) {
		t.Helper()
		s := spec(id, 1, 2)
		expectTwo(&s)
		h.open(s)
		h.check(id, 1, good("a", "1.5", "USD"), good("b", "0.5", "USD"))
		h.close(id)
	}
	other("conflicting")
	h.eligible("pending")
	h.open(spec("open", 1, 2))
	abandoned := spec("abandoned", 1, 2)
	h.open(abandoned)
	if err := h.r.Abandon("ws1", "abandoned", TransferFailed); err != nil {
		t.Fatal(err)
	}
	if err := h.r.Discard("ws1", "same", WrongInput); err != nil {
		t.Fatal(err)
	}
	h.eligible("kept")
	h.eligible("closed")
	if err := h.r.ProposeReplacement("ws1", countKey, "pending", "alice"); err != nil {
		t.Fatal(err)
	}
	before := h.r.dump()
	if out, err := h.r.Evict(start.Add(time.Hour), 2*time.Hour, 2*time.Hour, evictAll); err != nil || out != (Evicted{}) {
		t.Fatal("nothing is due yet", out, err)
	}
	h.unchanged(before, "nothing due")
	var asked []string
	keep := func(held Held) bool {
		asked = append(asked, held.Run)
		if held.WorkspaceID != "ws1" || held.Mapping != mapping || held.Manifest != 2 {
			t.Fatalf("%+v", held)
		}
		return held.Run == "kept"
	}
	rowsBefore, totalBefore := h.r.workspaces["ws1"].rows, h.total()
	out, err := h.r.Evict(start.Add(time.Hour), time.Hour, time.Minute, keep)
	if err != nil || out.Runs != 3 || out.Workspaces != 0 {
		t.Fatal(out, err)
	}
	if out.Rows != 2 || h.r.workspaces["ws1"].rows != rowsBefore-2 || h.total() != totalBefore-2 {
		t.Fatal("capacity is freed exactly", out, h.r.workspaces["ws1"].rows, rowsBefore, h.total())
	}
	if len(asked) != 4 {
		t.Fatal("keep is asked only about runs that are due and not protected", asked)
	}
	for _, id := range []string{"counted", "conflicting", "pending", "open", "kept"} {
		if _, err := h.r.Run("ws1", id); err != nil {
			t.Fatal(id, err)
		}
	}
	for _, id := range []string{"same", "abandoned", "closed"} {
		_, err := h.r.Run("ws1", id)
		wantErr(t, err, ErrEvicted, id)
	}
	stone, err := h.r.Tombstone("ws1", "closed")
	if err != nil || stone.State != Closed || stone.Format != Conformant || stone.Billing != Ready || stone.Checked != 2 || stone.Normal != 2 || stone.Counted || stone.Content == "" || stone.Print == "" || !stone.Evicted.Equal(start) {
		t.Fatalf("%+v %v", stone, err)
	}
	if stone, _ := h.r.Tombstone("ws1", "abandoned"); stone.State != Abandoned || stone.Format != "" {
		t.Fatalf("%+v", stone)
	}
	_, err = h.r.Open(abandoned)
	wantErr(t, err, ErrEvicted, "an evicted id is never reused")
	_, err = h.r.Check("ws1", "closed", 1, []Row{good("a", "1", "USD")})
	wantErr(t, err, ErrEvicted, "a check on an evicted run")
	_, _, err = h.r.Close("ws1", "closed")
	wantErr(t, err, ErrEvicted, "a close of an evicted run")
	if view := h.effective(); view.Run != "counted" || view.Standing != CountedConflict {
		t.Fatal("the counted run and its conflict stay", view)
	}
	_, err = h.r.Tombstone("ws1", "counted")
	wantErr(t, err, ErrNotFound, "a live run has no tombstone")
	for _, bad := range []func() error{
		func() error { _, err := h.r.Evict(time.Time{}, time.Hour, time.Hour, keep); return err },
		func() error { _, err := h.r.Evict(start, 0, time.Hour, keep); return err },
		func() error { _, err := h.r.Evict(start, time.Hour, 0, keep); return err },
		func() error { _, err := h.r.Evict(start, time.Hour, time.Hour, nil); return err },
	} {
		wantErr(t, bad(), ErrInvalid, "evict arguments")
	}
}

func TestASupersededRunLeavesItsFacts(t *testing.T) {
	h := newHarness(t, nil)
	h.declare(fullEntries())
	h.eligible("r1")
	h.inputs.set(func(_ Subject, s *ManifestState) error { s.Latest = s.Number + 1; return nil })
	h.effective()
	h.inputs.set(nil)
	if _, err := h.r.Evict(start.Add(time.Hour), time.Minute, time.Minute, evictAll); err != nil {
		t.Fatal(err)
	}
	stone, err := h.r.Tombstone("ws1", "r1")
	if err != nil || !stone.Counted || !stone.Superseded || stone.State != Closed {
		t.Fatalf("%+v %v", stone, err)
	}
	if standing, err := h.r.Standing("ws1", "r1"); err != ErrEvicted {
		t.Fatal(standing, err)
	}
	if view := h.effective(); view.Run != "" || view.Standing != StandingNone {
		t.Fatal("no fallback after eviction", view)
	}
}

func TestEmptiedWorkspacesStopCounting(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.Workspaces = 2 })
	h.declare(fullEntries())
	h.adopt("ws2", mapping, 1)
	h.open(spec("r1", 1, 1))
	h.open(in("ws2", spec("r1", 1, 1)))
	_, err := h.r.ProposeAdoption("ws3", mapping, 1, "carol")
	wantErr(t, err, ErrLimit, "two active workspaces")
	if err := h.r.Abandon("ws1", "r1", TransferFailed); err != nil {
		t.Fatal(err)
	}
	_, err = h.r.ProposeAdoption("ws3", mapping, 1, "carol")
	wantErr(t, err, ErrLimit, "an abandoned run still counts until it is evicted")
	out, err := h.r.Evict(start.Add(time.Hour), time.Hour, time.Minute, evictAll)
	if err != nil || out != (Evicted{Runs: 1, Rows: 0, Workspaces: 1}) || h.r.active.Load() != 1 {
		t.Fatal(out, err, h.r.active.Load())
	}
	h.adopt("ws3", mapping, 1)
	h.open(in("ws3", spec("r1", 1, 1)))
	_, err = h.r.Open(spec("r2", 1, 1))
	wantErr(t, err, ErrLimit, "the emptied workspace counts again once it opens a run")
	if stone, err := h.r.Tombstone("ws1", "r1"); err != nil || stone.State != Abandoned {
		t.Fatal("the emptied workspace keeps its tombstones", stone, err)
	}
}

func TestEvictionReplaysFromTheJournal(t *testing.T) {
	h, journal := journaled(t)
	h.declare(fullEntries())
	h.eligible("r1")
	h.eligible("r2")
	h.open(spec("r3", 1, 2))
	if err := h.r.Abandon("ws1", "r3", Superseded); err != nil {
		t.Fatal(err)
	}
	if out, err := h.r.Evict(start.Add(time.Hour), time.Minute, time.Minute, evictAll); err != nil || out.Runs != 2 {
		t.Fatal(out, err)
	}
	ops := journal.ops(t)
	restored, _, err := restarted(t, h, ops, testSettings(t))
	if err != nil || restored.r.dump() != h.r.dump() {
		t.Fatal("eviction replays", err)
	}
	_, err = restored.r.Open(spec("r2", 1, 2))
	wantErr(t, err, ErrEvicted, "an evicted id after a restart")
	damaged := append([]Op(nil), ops...)
	damaged[len(damaged)-1].Gone = []string{"r1"}
	if _, _, err := restarted(t, h, damaged, testSettings(t)); err == nil {
		t.Fatal("evicting the counted run on replay")
	}
}
