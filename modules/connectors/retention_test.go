package connectors

import (
	"errors"
	"testing"
	"time"
)

const year = 365 * 24 * time.Hour

func (b bench) running(spec Spec) {
	b.t.Helper()
	b.ok("start "+spec.ID, b.r.Start(spec))
}

func retentionScene(b bench) {
	b.t.Helper()
	b.completed(files("a", 1))
	b.completed(files("b", 1))
	abandoned := files("c", 1)
	abandoned.ScopeID = "payer-2"
	b.running(abandoned)
	b.ok("abandon", b.r.Abandon("w1", "c", ByOperator))
	running := files("d", 1)
	running.ScopeID = "payer-9"
	b.running(running)
	b.completed(files("e", 1))
	b.ok("hold", b.r.Hold("w1", "e", alice))
	b.completed(files("f", 1))
}

func TestEvictionKeepsWhatMustBeKept(t *testing.T) {
	b := open(t, Limits{Capabilities: 12, Collections: 40, Parts: 6, Pages: 6, MaxBytes: 1 << 40, MaxRows: 1 << 30, MaxWait: time.Hour})
	retentionScene(b)
	b.no("a retention of zero", second(b.r.Evict(0, nil)), ErrInvalid)
	if n, err := b.r.Evict(year, nil); err != nil || n != 0 {
		t.Errorf("an eviction before the retention passed: %d %v", n, err)
	}
	b.pass(year + time.Hour)
	referenced := func(workspace, id string) bool { return workspace == "w1" && id == "f" }
	n, err := b.r.Evict(year, referenced)
	if err != nil || n != 2 {
		t.Fatalf("the eviction: %d %v", n, err)
	}
	for _, id := range []string{"b", "c"} {
		if _, err := b.r.Collection("w1", id); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s was not evicted: %v", id, err)
		}
		stone, err := b.r.TombstoneOf("w1", id)
		if err != nil || stone.ID != id || !stone.Evicted.Equal(*b.now) {
			t.Errorf("the tombstone of %s: %+v %v", id, stone, err)
		}
	}
	if stone, _ := b.r.TombstoneOf("w1", "b"); stone.Digest == "" || stone.State != Completed {
		t.Errorf("the tombstone does not keep the digest: %+v", stone)
	}
	for _, id := range []string{"a", "d", "e", "f"} {
		if _, err := b.r.Collection("w1", id); err != nil {
			t.Errorf("%s was evicted: %v", id, err)
		}
	}
	if view := b.view("e"); !view.Held {
		t.Errorf("the held collection does not show its hold")
	}
	refused(t, "a tombstoned id started again", b.r.Start(files("b", 1)), ReasonTombstoned)
	if view, _ := b.r.Effective(subjectOf("w1")); view.Collection.Spec.ID != "a" || len(view.Others) != 2 {
		t.Errorf("the subject after the eviction: %+v", view)
	}
	refused(t, "a release by the holder", b.r.ReleaseHold("w1", "e", alice), ReasonSameHolder)
	b.ok("release", b.r.ReleaseHold("w1", "e", bobby))
	refused(t, "a release of nothing held", b.r.ReleaseHold("w1", "e", bobby), ReasonNotHeld)
	if n, err := b.r.Evict(year, referenced); err != nil || n != 1 {
		t.Errorf("an eviction after the hold was released: %d %v", n, err)
	}
	b.no("a tombstone of another workspace", second(b.r.TombstoneOf("w2", "b")), ErrNotFound)
	b.no("a hold on an evicted collection", b.r.Hold("w1", "b", alice), ErrNotFound)
	if got := b.r.Emptied("w1"); len(got) != 1 || got[0].ScopeID != "payer-2" {
		t.Errorf("subjects emptied by eviction %+v", got)
	}
	if got := b.r.Emptied("w9"); len(got) != 0 {
		t.Errorf("an unknown workspace %+v", got)
	}
	var none *Registry
	b.no("an eviction by a registry that is not built", second(none.Evict(year, nil)), ErrInvalid)
}

func TestEvictionReplaysExactly(t *testing.T) {
	j := openJournaled(t, Limits{Capabilities: 12, Collections: 40, Parts: 6, Pages: 6, MaxBytes: 1 << 40, MaxRows: 1 << 30, MaxWait: time.Hour})
	retentionScene(j.bench)
	j.pass(year + time.Hour)
	if n, err := j.r.Evict(year, func(_, id string) bool { return id == "f" }); err != nil || n != 2 {
		t.Fatalf("the eviction: %d %v", n, err)
	}
	ids := []string{"a", "b", "c", "d", "e", "f"}
	subjects := []Subject{subjectOf("w1")}
	copied, err := j.restored()
	if err != nil {
		t.Fatal(err)
	}
	if before, after := snapshot(j.r, ids, subjects), snapshot(copied, ids, subjects); before != after {
		t.Errorf("the replayed eviction differs:\n%s\n---\n%s", before, after)
	}
	if _, err := copied.TombstoneOf("w1", "c"); err != nil {
		t.Errorf("a tombstone was not replayed: %v", err)
	}
	refused(t, "a tombstoned id after the replay", copied.Start(files("c", 1)), ReasonTombstoned)
	ops := append([]Op(nil), j.tape.ops...)
	for index := range ops {
		if ops[index].Kind == OpEvict {
			ops[index].IDs = []string{"a"}
		}
	}
	broken, _ := NewRegistry(j.limits, time.Now, j.config)
	if err := broken.Restore(ops, nil); !errors.Is(err, ErrJournal) {
		t.Errorf("a recorded eviction of an effective collection replayed: %v", err)
	}
}

func TestEvictionKeepsTheFactsThatBlockCountingAndCorrections(t *testing.T) {
	b := open(t, Limits{Capabilities: 12, Collections: 40, Parts: 6, Pages: 6, MaxBytes: 1 << 40, MaxRows: 1 << 30, MaxWait: time.Hour})
	b.completed(files("a", 1))
	conflict := files("x", 1)
	b.ok("start", b.r.Start(conflict))
	other := parts(1)
	other[0].Checksum = sum(77)
	b.ok("manifest", second(b.r.DeclareManifest("w1", "x", SourceListed, other)))
	b.ok("part", second(b.r.ReceivePart("w1", "x", other[0])))
	b.ok("complete", second(b.r.Complete("w1", "x")))
	if view, _ := b.r.Effective(subjectOf("w1")); view.Countable {
		t.Fatalf("a subject with a conflicting collection counts")
	}
	b.pass(year + time.Hour)
	if n, err := b.r.Evict(year, nil); err != nil || n != 0 {
		t.Errorf("a conflicting collection was evicted: %d %v", n, err)
	}
	if view, _ := b.r.Effective(subjectOf("w1")); view.Countable {
		t.Errorf("an eviction made a conflicted subject countable")
	}
	b.ok("retire the conflict", b.r.Retire("w1", "x", RetireConflict))
	b.pass(year + time.Hour)
	if n, _ := b.r.Evict(year, nil); n != 1 {
		t.Errorf("a retired conflict was not evicted: %d", n)
	}

	c := open(t, Limits{Capabilities: 12, Collections: 40, Parts: 6, Pages: 6, MaxBytes: 1 << 40, MaxRows: 1 << 30, MaxWait: time.Hour})
	c.completed(files("low", 2))
	c.completed(files("high", 5))
	c.ok("retire the higher revision", c.r.Retire("w1", "high", RetireByOperator))
	c.ok("a start at a revision reported too high", c.r.Start(files("top", 9)))
	c.ok("abandon", c.r.Abandon("w1", "top", ByOperator))
	c.pass(year + time.Hour)
	if n, err := c.r.Evict(year, nil); err != nil || n != 2 {
		t.Fatalf("the eviction: %d %v", n, err)
	}
	refused(t, "a correction below an evicted completion", second(c.r.ProposeRevisionCorrection(c.about(files("low", 2)), 9, 3, "x", alice)), ReasonBelowCompletion)
	c.ok("a correction to the evicted completion", second(c.r.ProposeRevisionCorrection(c.about(files("low", 2)), 9, 5, "x", alice)))
}
