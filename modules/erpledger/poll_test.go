package erpledger

import (
	"testing"
	"time"
)

func TestPolledEqualRevisionMovesNextWithoutSlot(t *testing.T) {
	f := newFixture(t)
	f.send(t, invoice("k1", "api", line("l1", "s1", "100")))
	f.observe(t, "api", "k1", "INV-1", 2, StateDraft, SourceWebhook)
	used, _ := must2(f.r.ObservationCount("w1"))
	must(f.r.Checked("w1", "k1", "error", system("poller")))
	for n := 1; n <= 5; n++ {
		f.clock.advance(time.Hour)
		v := must(f.r.Polled("w1", "k1", 2, StateDraft, system("poller")))
		now := start.Add(time.Duration(n) * time.Hour)
		if !v.Watch.Last.Equal(now) || !v.Watch.Next.Equal(now.Add(time.Hour)) || v.Watch.Retries != 0 || v.Watch.Revision != 2 || v.State != StateDraft {
			t.Fatalf("poll %d: %+v", n, v.Watch)
		}
	}
	if after, _ := must2(f.r.ObservationCount("w1")); after != used {
		t.Fatalf("equal polls used slots: %d then %d", used, after)
	}
}

func TestPolledRefusals(t *testing.T) {
	f := newFixture(t)
	must(f.r.Prepare("w1", invoice("k0", "api", line("l1", "s0", "1")), human("b")))
	f.send(t, invoice("k1", "api", line("l1", "s1", "1")))
	f.observe(t, "api", "k1", "INV-1", 3, StateDraft, SourceWebhook)
	expect(t, "ws", second(f.r.Polled("", "k1", 3, StateDraft, system("p"))), "invalid")
	expect(t, "key", second(f.r.Polled("w1", "", 3, StateDraft, system("p"))), "invalid")
	expect(t, "revision", second(f.r.Polled("w1", "k1", 0, StateDraft, system("p"))), "invalid")
	expect(t, "state", second(f.r.Polled("w1", "k1", 3, StateSent, system("p"))), "invalid")
	expect(t, "actor", second(f.r.Polled("w1", "k1", 3, StateDraft, system(""))), "invalid")
	expect(t, "missing", second(f.r.Polled("w1", "nope", 3, StateDraft, system("p"))), "not_found")
	expect(t, "assistant", second(f.r.Polled("w1", "k1", 3, StateDraft, assistant("bot"))), ReasonAINotAllowed)
	expect(t, "never watched", second(f.r.Polled("w1", "k0", 1, StateDraft, system("p"))), ReasonWrongState)
	expect(t, "higher", second(f.r.Polled("w1", "k1", 4, StateDraft, system("p"))), ReasonNewerRevision)
	expect(t, "equal other state", second(f.r.Polled("w1", "k1", 3, StatePosted, system("p"))), "conflict")
	if v := must(f.r.SubmissionOf("w1", "k1")); v.State != StateDraft || v.Revision != 3 || v.Diverged {
		t.Fatalf("a refused poll applied %+v", v)
	}
	f.observe(t, "api", "k1", "INV-1", 4, StatePosted, SourceWebhook)
	f.clock.advance(postedWatch + time.Minute)
	expect(t, "no longer watched", second(f.r.Polled("w1", "k1", 4, StatePosted, system("p"))), ReasonWrongState)
	expect(t, "checked agrees", second(f.r.Checked("w1", "k1", "timeout", system("p"))), ReasonWrongState)
}

func TestPolledBehindMovesNextWithoutBackoff(t *testing.T) {
	f := newFixture(t)
	f.send(t, invoice("k1", "api", line("l1", "s1", "1")))
	f.observe(t, "api", "k1", "INV-1", 3, StateDraft, SourceWebhook)
	must(f.r.Checked("w1", "k1", "error", system("p")))
	must(f.r.Checked("w1", "k1", "error", system("p")))
	f.clock.advance(time.Minute)
	for _, state := range []string{StateDraft, StatePosted, StateRejected} {
		v := must(f.r.Polled("w1", "k1", 2, state, system("p")))
		now := f.clock.read()
		if !v.Watch.Last.Equal(now) || !v.Watch.Next.Equal(now.Add(time.Hour)) || v.Watch.Retries != 2 || v.Watch.Revision != 0 || v.Revision != 3 || v.State != StateDraft || v.Diverged {
			t.Fatalf("behind %s: %+v %+v", state, v.Watch, v)
		}
	}
	expect(t, "equal other state", second(f.r.Polled("w1", "k1", 3, StatePosted, system("p"))), "conflict")
}

func TestCheckedBacksOffToCap(t *testing.T) {
	f := newFixture(t)
	f.send(t, invoice("k1", "api", line("l1", "s1", "1")))
	want := []time.Duration{time.Hour, 2 * time.Hour, 4 * time.Hour, 8 * time.Hour, 16 * time.Hour, 24 * time.Hour, 24 * time.Hour, 24 * time.Hour}
	for n, wait := range want {
		v := must(f.r.Checked("w1", "k1", "timeout", system("p")))
		now := f.clock.read()
		if v.Watch.Retries != n+1 || !v.Watch.Next.Equal(now.Add(wait)) {
			t.Fatalf("check %d: retries %d next %v, want %v", n+1, v.Watch.Retries, v.Watch.Next.Sub(now), wait)
		}
		f.clock.advance(time.Minute)
	}
	f.observe(t, "api", "k1", "INV-1", 1, StateDraft, SourcePoll)
	v := must(f.r.Checked("w1", "k1", "timeout", system("p")))
	if v.Watch.Retries != 1 || !v.Watch.Next.Equal(f.clock.read().Add(time.Hour)) || v.State != StateDraft {
		t.Fatalf("reset by a poll, then one timeout %+v %s", v.Watch, v.State)
	}
	if errorBackoff(maxInterval, 1) != maxBackoff || errorBackoff(minInterval, 1<<20) != maxBackoff || errorBackoff(minInterval, 0) != minInterval {
		t.Fatal("backoff bounds")
	}
}

func TestEvictObservationsFreesSlotsAndReplaysApplyNothing(t *testing.T) {
	clock := &testClock{now: start}
	limits := testLimits()
	limits.Observations = 3
	r := must(NewRegistry(testNumbers(t), limits, clock.read))
	f := fixture{r: r, clock: clock}
	f.connect(t, apiConnection("api"))
	f.send(t, invoice("k1", "api", line("l1", "s1", "1")))
	first := Observation{ID: "a", Connection: "api", Key: "k1", External: "INV-1", Revision: 1, State: StateDraft, Source: SourceWebhook}
	must(r.Observe("w1", first, system("c")))
	clock.advance(time.Hour)
	must(r.Observe("w1", Observation{ID: "b", Connection: "api", Key: "k1", External: "INV-1", Revision: 2, State: StatePosted, Source: SourceWebhook}, system("c")))
	must(r.Observe("w1", Observation{ID: "c", Connection: "api", External: "INV-9", Revision: 1, State: StatePosted, Source: SourceWebhook}, system("c")))
	expect(t, "full", second(r.Observe("w1", Observation{ID: "d", Connection: "api", Key: "k1", External: "INV-1", Revision: 3, State: StatePosted, Source: SourceWebhook}, system("c"))), "limit")
	expect(t, "zero cutoff", second(r.EvictObservations(time.Time{})), "invalid")
	if n := must(r.EvictObservations(start.Add(time.Minute))); n != 1 {
		t.Fatalf("evicted %d", n)
	}
	used, orphans := must2(r.ObservationCount("w1"))
	if used != 2 || orphans != 1 {
		t.Fatalf("after eviction %d %d", used, orphans)
	}
	replay := must(r.Observe("w1", first, system("c")))
	if replay.Outcome != "stale" {
		t.Fatalf("replay %+v", replay)
	}
	if v := must(r.SubmissionOf("w1", "k1")); v.State != StatePosted || v.Revision != 2 {
		t.Fatalf("replay changed the submission %+v", v)
	}
	if n := must(r.EvictObservations(clock.read().Add(time.Second))); n != 3 {
		t.Fatalf("second eviction %d", n)
	}
}

func TestOrphansAreDeduplicatedWithinTheWindowAndEvictedByAge(t *testing.T) {
	clock := &testClock{now: start}
	limits := testLimits()
	limits.Observations = 3
	r := must(NewRegistry(testNumbers(t), limits, clock.read))
	f := fixture{r: r, clock: clock}
	f.connect(t, apiConnection("api"))
	orphan := func(id, external string, revision int) Observation {
		return Observation{ID: id, Connection: "api", External: external, Revision: revision, State: StatePosted, Source: SourceWebhook}
	}
	must(r.Observe("w1", orphan("a", "INV-7", 1), system("c")))
	clock.advance(time.Hour)
	for _, id := range []string{"a-again", "a-poll"} {
		if v := must(r.Observe("w1", orphan(id, "INV-7", 1), system("c"))); v.Outcome != "orphan" {
			t.Fatalf("replay %s %+v", id, v)
		}
	}
	if got := must(r.Orphans("w1")); len(got) != 1 || got[0].Observation.ID != "a" {
		t.Fatalf("deduplicated within the window %+v", got)
	}
	expect(t, "slots full", second(r.Observe("w1", orphan("b", "INV-8", 1), system("c"))), "limit")
	must(r.EvictObservations(start.Add(time.Minute)))
	if got := must(r.Orphans("w1")); len(got) != 0 {
		t.Fatalf("the old orphan outlived its observation %+v", got)
	}
	if used, orphans := must2(r.ObservationCount("w1")); used != 2 || orphans != 0 {
		t.Fatalf("after eviction %d %d", used, orphans)
	}
	if v := must(r.Observe("w1", orphan("a-late", "INV-7", 1), system("c"))); v.Outcome != "orphan" {
		t.Fatalf("after the window %+v", v)
	}
	if got := must(r.Orphans("w1")); len(got) != 1 || got[0].Observation.ID != "a-late" {
		t.Fatalf("recorded again after the window %+v", got)
	}
	clock.advance(time.Hour)
	must(r.EvictObservations(clock.read()))
	for n := 0; n < 3; n++ {
		must(r.Observe("w1", orphan("x"+string(rune('0'+n)), "INV-X"+string(rune('0'+n)), 1), system("c")))
	}
	expect(t, "orphans bounded", second(r.Observe("w1", orphan("y", "INV-Y", 1), system("c"))), "limit")
	if used, orphans := must2(r.ObservationCount("w1")); used != 3 || orphans != 3 {
		t.Fatalf("bounded %d %d", used, orphans)
	}
}

func TestWorkspacesAreListed(t *testing.T) {
	f := newFixture(t)
	must(f.r.Connect("w0", apiConnection("api"), human("admin")))
	if got := f.r.Workspaces(); len(got) != 2 || got[0] != "w0" || got[1] != "w1" {
		t.Fatalf("workspaces %v", got)
	}
	expect(t, "count missing", third(f.r.ObservationCount("w9")), "not_found")
}

func must2[A, B any](a A, b B, err error) (A, B) {
	if err != nil {
		panic(err)
	}
	return a, b
}

func third[A, B any](_ A, _ B, err error) error { return err }
