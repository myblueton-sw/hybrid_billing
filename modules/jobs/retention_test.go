package jobs

import (
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"
)

func kindTable() Limits {
	return Limits{Jobs: 4, Tasks: 6, Attempts: 5, Changes: 1000, UnknownDisplay: UnknownAlways, Kinds: map[string]KindLimits{
		"cleanup": {PerType: 1, PerWorkspace: 1, Batch: 1, Workers: []string{"system:cleanup"}, Repeatable: true},
		"status":  {PerType: 4, PerWorkspace: 2, Batch: 10, Workers: []string{"system:status", "system:both"}, Repeatable: true, Cancellable: true},
		"submit":  {PerType: 2, PerWorkspace: 2, Batch: 2, Workers: []string{"system:submit", "system:both"}, Cancellable: true},
	}}
}

func changeText(list []Change) string {
	parts := []string{}
	for _, c := range list {
		text := fmt.Sprintf("%d:%s/%s:%s", c.Seq, c.Workspace, c.Job, c.State)
		if c.Reason != "" {
			text += "(" + string(c.Reason) + ")"
		}
		parts = append(parts, text)
	}
	return strings.Join(parts, " ")
}

func TestWorkerAuthority(t *testing.T) {
	b := open(t, kindTable())
	b.create("w1", "j1", "status", testPolicy, "a*")
	b.create("w1", "j2", "submit", testPolicy, "a")
	b.err("a worker that is not registered", second(b.r.Lease("system:other", []string{"status"}, 1)), ErrRejected)
	b.err("a worker for another kind", second(b.r.Lease("system:status", []string{"submit"}, 1)), ErrRejected)
	b.err("a worker asking for its kind and another", second(b.r.Lease("system:status", []string{"status", "submit"}, 1)), ErrRejected)
	b.err("a kind that is not registered", second(b.r.Lease("system:both", []string{"unlisted"}, 1)), ErrRejected)
	if leases, err := b.r.Lease("system:both", []string{"status", "submit"}, 2); err != nil || names(leases) != "w1/j1/a w1/j2/a" {
		t.Errorf("a worker registered for both kinds: %s %v", names(leases), err)
	}
	b.err("a job of a kind that is not registered", second(b.r.Create("w1", "j3", "unlisted", testPolicy, specs("a"))), ErrInvalid)
	b.err("a repeatable task of a kind that never repeats", second(b.r.Create("w1", "j3", "submit", testPolicy, specs("a*"))), ErrInvalid)
	b.create("w1", "j4", "cleanup", testPolicy, "a*")
	b.err("a cancellation of a kind that is not cancellable", b.r.Cancel("w1", "j4", Requested), ErrRejected)
	b.is("the cleanup is untouched", "w1", "j4", "queued a=pending/0")
	b.err("a cancellation of a cancellable kind", b.r.Cancel("w1", "j1", Requested), nil)
	edited := kindTable()
	registry, _ := NewRegistry(edited, time.Now)
	edited.Kinds["status"].Workers[0] = "system:changed"
	if _, err := registry.Lease("system:status", []string{"status"}, 1); err != nil {
		t.Errorf("the worker list is fixed when the registry is built: %v", err)
	}
}

func TestLimitsPerKind(t *testing.T) {
	b := open(t, kindTable())
	b.create("w1", "c1", "cleanup", testPolicy, "a*", "b*")
	b.create("w2", "c2", "cleanup", testPolicy, "a*")
	if got, _ := b.r.Lease("system:cleanup", []string{"cleanup"}, 1); len(got) != 1 {
		t.Fatalf("one cleanup lease: %s", names(got))
	}
	b.err("a cleanup batch of two", second(b.r.Lease("system:cleanup", []string{"cleanup"}, 2)), ErrLimit)
	if more, _ := b.r.Lease("system:cleanup", []string{"cleanup"}, 1); len(more) != 0 {
		t.Errorf("a second cleanup while one is leased: %s", names(more))
	}
	b.create("w1", "s1", "status", testPolicy, "a*", "b*", "c*")
	b.create("w2", "s2", "status", testPolicy, "a*", "b*", "c*")
	b.create("w3", "s3", "status", testPolicy, "a*")
	got, err := b.r.Lease("system:status", []string{"status"}, 10)
	if err != nil || names(got) != "w1/s1/a w2/s2/a w3/s3/a w1/s1/b" {
		t.Errorf("four per type and two per workspace for status: %s %v", names(got), err)
	}
	b.err("a status batch above ten", second(b.r.Lease("system:status", []string{"status"}, 11)), ErrLimit)
	c := open(t, kindTable())
	c.create("w1", "s1", "status", testPolicy, "a*")
	c.create("w1", "u1", "submit", testPolicy, "a", "b")
	c.create("w2", "u2", "submit", testPolicy, "a")
	both, err := c.r.Lease("system:both", []string{"status", "submit"}, 10)
	if err != nil || names(both) != "w1/s1/a w1/u1/a w2/u2/a" {
		t.Errorf("the largest batch of the asked kinds, each kind within its own: %s %v", names(both), err)
	}
	d := open(t, Limits{Jobs: 4, Tasks: 6, Attempts: 5, Changes: 10, UnknownDisplay: UnknownWhenIdle, Kinds: map[string]KindLimits{
		"status": {PerType: 5, PerWorkspace: 5, Batch: 2, Workers: []string{"w"}},
		"submit": {PerType: 5, PerWorkspace: 5, Batch: 3, Workers: []string{"w"}},
	}})
	d.create("w1", "s1", "status", testPolicy, "a", "b", "c", "d", "e")
	if got, err := d.r.Lease("w", []string{"status", "submit"}, 3); err != nil || names(got) != "w1/s1/a w1/s1/b" {
		t.Errorf("status stops at its batch of two inside one call: %s %v", names(got), err)
	}
	d.create("w1", "u1", "submit", testPolicy, "a", "b", "c", "d")
	if got, err := d.r.Lease("w", []string{"status", "submit"}, 3); err != nil || len(got) != 3 || strings.Count(names(got), "s1") > 2 {
		t.Errorf("a call bounded by the limit it asks and status by its batch: %s %v", names(got), err)
	}
	d.err("status alone above its batch", second(d.r.Lease("w", []string{"status"}, 3)), ErrLimit)
}

func TestUnknownShownWhileOtherWorkRuns(t *testing.T) {
	b := open(t, kindTable())
	b.create("w1", "j1", "submit", testPolicy, "a", "b", "c")
	first := b.r
	leases, _ := first.Lease("system:submit", []string{"submit"}, 1)
	first.Unknown(leases[0].Ref(), "lost")
	b.is("an unknown beside pending work", "w1", "j1", "waiting(outcome_unknown) a=unknown/1/lost/open b=pending/0 c=pending/0")
	more, _ := first.Lease("system:submit", []string{"submit"}, 1)
	if names(more) != "w1/j1/b" {
		t.Fatalf("work goes on beside the unknown: %s", names(more))
	}
	b.is("an unknown beside leased work", "w1", "j1", "waiting(outcome_unknown) a=unknown/1/lost/open b=leased/1/open c=pending/0")
	first.Complete(more[0].Ref(), "done")
	first.Resolve("w1", "j1", "a", leases[0].Token, ResolveSucceeded)
	b.is("resolved beside pending work", "w1", "j1", "running a=succeeded/1/lost b=succeeded/1 c=pending/0")
	rest, _ := first.Lease("system:submit", []string{"submit"}, 1)
	first.Complete(rest[0].Ref(), "done")
	b.create("w1", "j2", "submit", testPolicy, "a", "b")
	other, _ := first.Lease("system:submit", []string{"submit"}, 1)
	first.Unknown(other[0].Ref(), "lost")
	b.err("a cancellation", first.Cancel("w1", "j2", Requested), nil)
	b.is("a cancellation is shown before the unknown", "w1", "j2", "waiting(cancel_pending) a=unknown/1/lost/open b=cancelled/0")

	cases := []struct {
		name    string
		counts  map[TaskState]int
		cancel  bool
		display UnknownDisplay
		state   JobState
		reason  WaitReason
	}{
		{"always beside pending", map[TaskState]int{Pending: 1, Unknown: 1}, false, UnknownAlways, Waiting, OutcomeUnknown},
		{"always beside leased", map[TaskState]int{Leased: 1, Unknown: 1}, false, UnknownAlways, Waiting, OutcomeUnknown},
		{"always alone", map[TaskState]int{Unknown: 1, TaskSucceeded: 1}, false, UnknownAlways, Waiting, OutcomeUnknown},
		{"always under a cancellation", map[TaskState]int{Unknown: 1, Pending: 1}, true, UnknownAlways, Waiting, CancelPending},
		{"always without an unknown", map[TaskState]int{Pending: 1, TaskSucceeded: 1}, false, UnknownAlways, Running, ""},
		{"when idle beside pending", map[TaskState]int{Pending: 1, Unknown: 1}, false, UnknownWhenIdle, Running, ""},
		{"when idle beside leased", map[TaskState]int{Leased: 1, Unknown: 1}, false, UnknownWhenIdle, Running, ""},
		{"when idle alone", map[TaskState]int{Unknown: 1, TaskSucceeded: 1}, false, UnknownWhenIdle, Waiting, OutcomeUnknown},
	}
	for _, c := range cases {
		if state, reason := derive(c.counts, c.cancel, true, c.display); state != c.state || reason != c.reason {
			t.Errorf("%s: %s %s; want %s %s", c.name, state, reason, c.state, c.reason)
		}
	}
}

func TestChangesIncludeSweeps(t *testing.T) {
	b := open(t, kindTable())
	b.create("w1", "j1", "submit", testPolicy, "a")
	b.create("w2", "j1", "status", testPolicy, "a*")
	b.r.Lease("system:both", []string{"submit", "status"}, 2)
	list, head, err := b.r.Changes(0, 100)
	if err != nil || head != 4 || changeText(list) != "1:w1/j1:queued 2:w2/j1:queued 3:w1/j1:running 4:w2/j1:running" {
		t.Fatalf("the changes before a sweep: %s head %d %v", changeText(list), head, err)
	}
	b.pass(testPolicy.Lease)
	b.err("a sweep", b.r.Sweep(), nil)
	list, head, err = b.r.Changes(4, 100)
	if err != nil || head != 5 || changeText(list) != "5:w1/j1:waiting(outcome_unknown)" {
		t.Errorf("a lease that expired in a sweep: %s head %d %v", changeText(list), head, err)
	}
	if list[0].Revision != 3 || !list[0].At.Equal(*b.now) {
		t.Errorf("the change carries the revision and time: %+v", list[0])
	}
	b.pass(time.Second)
	b.r.Job("w2", "j1")
	if again, _, _ := b.r.Changes(5, 100); len(again) != 0 {
		t.Errorf("the repeatable lease went back to pending without a change of state: %s", changeText(again))
	}
	paged, head, err := b.r.Changes(1, 2)
	if err != nil || head != 5 || changeText(paged) != "2:w2/j1:queued 3:w1/j1:running" {
		t.Errorf("a page of two: %s %d %v", changeText(paged), head, err)
	}
	b.err("a cursor beyond the head", second3(b.r.Changes(6, 1)), ErrInvalid)
	b.err("no limit", second3(b.r.Changes(0, 0)), ErrInvalid)

	c := open(t, kindTable())
	c.create("w1", "j1", "submit", testPolicy, "a", "b")
	leases, _ := c.r.Lease("system:submit", []string{"submit"}, 2)
	c.pass(testPolicy.Lease)
	c.r.Complete(leases[1].Ref(), "late")
	log, _ := c.r.Transitions("w1", "j1")
	if list, _, _ := c.r.Changes(0, 100); changeText(list) != "1:w1/j1:queued 2:w1/j1:running 3:w1/j1:waiting(outcome_unknown)" || len(log) != 6 {
		t.Errorf("a sweep inside a worker report appears once: %s with %d transitions", changeText(list), len(log))
	}
}

func second3[A, B any](_ A, _ B, err error) error { return err }

func TestAnExpiredCursor(t *testing.T) {
	limits := kindTable()
	limits.Changes = 3
	b := open(t, limits)
	b.create("w1", "j1", "status", testPolicy, "a*")
	b.create("w1", "j2", "status", testPolicy, "a*")
	leases, _ := b.r.Lease("system:status", []string{"status"}, 2)
	b.r.Complete(leases[0].Ref(), "done")
	_, _, err := b.r.Changes(0, 10)
	var expired Expired
	if !errors.As(err, &expired) || !errors.Is(err, ErrExpired) || expired != (Expired{Floor: 3, Head: 5}) {
		t.Fatalf("a cursor below the floor: %v %+v", err, expired)
	}
	b.err("the cursor just below the floor", second3(b.r.Changes(1, 10)), ErrExpired)
	list, head, err := b.r.Changes(2, 10)
	if err != nil || head != 5 || changeText(list) != "3:w1/j1:running 4:w1/j2:running 5:w1/j1:succeeded" {
		t.Errorf("the cursor at the floor: %s %d %v", changeText(list), head, err)
	}
	if list, _, err := b.r.Changes(5, 10); err != nil || len(list) != 0 {
		t.Errorf("the cursor at the head: %s %v", changeText(list), err)
	}
}

func finished(b bench, workspace, id, kind string) {
	b.t.Helper()
	b.create(workspace, id, kind, testPolicy, "a")
	leases, err := b.r.Lease("system:both", []string{"submit", "status"}, 10)
	if err != nil {
		b.t.Fatal(err)
	}
	for _, lease := range leases {
		b.r.Complete(lease.Ref(), "done")
	}
	if view := b.job(workspace, id); !view.State.Terminal() {
		b.t.Fatalf("%s/%s is %s", workspace, id, view.State)
	}
}

func TestEvictionWithTombstones(t *testing.T) {
	b := open(t, kindTable())
	finished(b, "w1", "old", "submit")
	b.pass(time.Hour)
	finished(b, "w1", "newer", "submit")
	b.create("w1", "open", "submit", testPolicy, "a")
	b.pass(time.Hour)
	b.err("a retention of zero", second(b.r.Evict(*b.now, 0, 1)), ErrInvalid)
	b.err("a negative floor", second(b.r.Evict(*b.now, time.Hour, -1)), ErrInvalid)
	b.err("no time", second(b.r.Evict(time.Time{}, time.Hour, 1)), ErrInvalid)
	if n, err := b.r.Evict(*b.now, 3*time.Hour, 0); err != nil || n != 0 {
		t.Errorf("nothing older than the retention: %d %v", n, err)
	}
	if n, err := b.r.Evict(*b.now, time.Hour, 1); err != nil || n != 1 {
		t.Errorf("the older finished job beyond the one kept: %d %v", n, err)
	}
	b.err("the evicted job", second(b.r.Job("w1", "old")), ErrNotFound)
	b.job("w1", "newer")
	if n, _ := b.r.Evict(*b.now, time.Hour, 0); n != 1 {
		t.Errorf("the newer one once nothing is kept: %d", n)
	}
	b.pass(100 * time.Hour)
	if n, _ := b.r.Evict(*b.now, time.Hour, 0); n != 0 {
		t.Errorf("a job that is not finished: %d", n)
	}
	b.is("never evicted while open", "w1", "open", "queued a=pending/0")
	view, _ := b.r.Retention("w1")
	if view != (RetentionView{Jobs: 1, Tombstones: 2}) {
		t.Errorf("the retention view: %+v", view)
	}
	_, err := b.r.Create("w1", "old", "submit", testPolicy, specs("a"))
	if !errors.Is(err, ErrEvicted) || !errors.Is(err, ErrRejected) {
		t.Errorf("the same job again after its eviction: %v", err)
	}
	b.err("other content under the evicted id", second(b.r.Create("w1", "old", "submit", testPolicy, specs("b"))), ErrConflict)
	b.err("another kind under the evicted id", second(b.r.Create("w1", "old", "status", testPolicy, specs("a"))), ErrConflict)
	if created, err := b.r.Create("w2", "old", "submit", testPolicy, specs("a")); err != nil || !created {
		t.Errorf("the same id in another workspace: %v %v", created, err)
	}
	if list, _, _ := b.r.Changes(0, 100); !strings.Contains(changeText(list), "w1/old:succeeded") {
		t.Errorf("eviction keeps the changes: %s", changeText(list))
	}
	b.err("the retention of a workspace that is text", second(b.r.Retention("w 1")), ErrInvalid)
}

func TestTombstonesExpireOnlyAfterTheirRetention(t *testing.T) {
	b := open(t, kindTable())
	finished(b, "w1", "j1", "submit")
	b.pass(2 * time.Hour)
	b.r.Evict(*b.now, time.Hour, 0)
	b.pass(time.Hour + TombstoneGrace - time.Second)
	b.r.Evict(*b.now, time.Hour, 0)
	b.err("a tombstone inside its retention", second(b.r.Create("w1", "j1", "submit", testPolicy, specs("a"))), ErrEvicted)
	b.pass(time.Second)
	b.r.Evict(*b.now, time.Hour, 0)
	if view, _ := b.r.Retention("w1"); view.Tombstones != 0 {
		t.Errorf("the tombstone after its retention: %+v", view)
	}
	if created, err := b.r.Create("w1", "j1", "submit", testPolicy, specs("a")); err != nil || !created {
		t.Errorf("the id after its tombstone expired: %v %v", created, err)
	}
}

func TestFullTombstonesStopEviction(t *testing.T) {
	limits := kindTable()
	limits.Jobs = 2
	b := open(t, limits)
	finished(b, "w1", "j1", "submit")
	finished(b, "w1", "j2", "submit")
	b.pass(2 * time.Hour)
	if n, _ := b.r.Evict(*b.now, time.Hour, 0); n != 2 {
		t.Fatalf("two evictions: %d", n)
	}
	finished(b, "w1", "j3", "submit")
	finished(b, "w1", "j4", "submit")
	finished(b, "w2", "j1", "submit")
	b.pass(2 * time.Hour)
	if n, _ := b.r.Evict(*b.now, time.Hour, 0); n != 1 {
		t.Errorf("only the other workspace is evicted: %d", n)
	}
	view, _ := b.r.Retention("w1")
	if view != (RetentionView{Jobs: 2, Tombstones: 2, Full: true}) {
		t.Errorf("the finished jobs are kept with attention: %+v", view)
	}
	b.job("w1", "j3")
	b.job("w1", "j4")
	if other, _ := b.r.Retention("w2"); other.Full {
		t.Errorf("another workspace is not held: %+v", other)
	}
	b.err("a job once the job limit is also reached", second(b.r.Create("w1", "j5", "submit", testPolicy, specs("a"))), ErrLimit)
	b.pass(TombstoneGrace - 2*time.Hour)
	if n, _ := b.r.Evict(*b.now, time.Hour, 0); n != 0 {
		t.Errorf("a tombstone is not dropped before its retention: %d", n)
	}
	if view, _ := b.r.Retention("w1"); view.Tombstones != 2 || !view.Full {
		t.Errorf("still held: %+v", view)
	}
	b.pass(2 * time.Hour)
	if n, _ := b.r.Evict(*b.now, time.Hour, 0); n != 2 {
		t.Errorf("eviction resumes once tombstones expire: %d", n)
	}
	if view, _ := b.r.Retention("w1"); view != (RetentionView{Tombstones: 2}) {
		t.Errorf("released: %+v", view)
	}
}

func TestRandomEvictionKeepsOpenJobsAndIDs(t *testing.T) {
	random := rand.New(rand.NewSource(181))
	reached := map[string]int{}
	for round := 0; round < 200; round++ {
		limits := kindTable()
		limits.Jobs, limits.Changes = 3, 50
		b := open(t, limits)
		type known struct {
			workspace, id, kind string
			gone                bool
		}
		all := []*known{}
		leases := []Lease{}
		cursor, last := uint64(0), uint64(0)
		states := map[string]JobState{}
		for step := 0; step < 150; step++ {
			switch choice := random.Intn(10); {
			case choice < 2:
				made := &known{workspace: fmt.Sprintf("w%d", 1+random.Intn(2)), id: fmt.Sprintf("j%d", random.Intn(8)), kind: []string{"submit", "status"}[random.Intn(2)]}
				_, err := b.r.Create(made.workspace, made.id, made.kind, testPolicy, specs("a"))
				switch {
				case err == nil:
					all = append(all, made)
				case errors.Is(err, ErrEvicted):
					reached["recreation refused"]++
				case !errors.Is(err, ErrLimit) && !errors.Is(err, ErrConflict):
					t.Fatalf("round %d: create %v", round, err)
				}
			case choice < 5:
				got, err := b.r.Lease("system:both", []string{"submit", "status"}, 1+random.Intn(3))
				if err != nil {
					t.Fatal(err)
				}
				leases = append(leases, got...)
			case choice < 7 && len(leases) > 0:
				lease := leases[random.Intn(len(leases))]
				if random.Intn(2) == 0 {
					b.r.Complete(lease.Ref(), "done")
				} else {
					b.r.Fail(lease.Ref(), "x", random.Intn(2) == 0)
				}
			case choice < 8:
				b.pass(time.Duration(1+random.Intn(30)) * time.Minute)
				b.r.Sweep()
			default:
				open := map[string]bool{}
				for _, held := range all {
					if view, err := b.r.Job(held.workspace, held.id); err == nil && !view.State.Terminal() {
						open[held.workspace+"/"+held.id] = true
					}
				}
				n, _ := b.r.Evict(*b.now, time.Duration(1+random.Intn(60))*time.Minute, random.Intn(2))
				reached["evicted"] += n
				for _, held := range all {
					_, err := b.r.Job(held.workspace, held.id)
					if open[held.workspace+"/"+held.id] && err != nil {
						t.Fatalf("round %d step %d: the open job %s/%s was evicted", round, step, held.workspace, held.id)
					}
					if errors.Is(err, ErrNotFound) {
						held.gone = true
					}
				}
			}
			for _, lease := range leases {
				for _, held := range all {
					if held.gone && held.workspace == lease.WorkspaceID && held.id == lease.JobID {
						if _, err := b.r.Complete(lease.Ref(), "after"); err == nil {
							t.Fatalf("round %d: a write to an evicted job was accepted", round)
						}
					}
				}
			}
			list, head, err := b.r.Changes(cursor, 1000)
			if err != nil {
				t.Fatalf("round %d step %d: %v", round, step, err)
			}
			for _, c := range list {
				if c.Seq != last+1 {
					t.Fatalf("round %d: change %d after %d", round, c.Seq, last)
				}
				last = c.Seq
				name := c.Workspace + "/" + c.Job
				if states[name] == c.State && c.Reason == "" {
					t.Fatalf("round %d: %s repeats %s", round, name, c.State)
				}
				states[name] = c.State
			}
			cursor = head
		}
		evicted := 0
		for _, held := range all {
			if !held.gone {
				continue
			}
			evicted++
			got, _ := b.r.Lease("system:both", []string{"submit", "status"}, 10)
			for _, lease := range got {
				if lease.WorkspaceID == held.workspace && lease.JobID == held.id {
					t.Fatalf("round %d: the evicted id %s/%s ran again", round, held.workspace, held.id)
				}
			}
		}
		reached["evicted ids"] += evicted
	}
	for _, name := range []string{"evicted", "recreation refused", "evicted ids"} {
		if reached[name] < 20 {
			t.Errorf("%s was reached %d times", name, reached[name])
		}
	}
	t.Logf("%v", reached)
}
