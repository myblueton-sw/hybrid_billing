package commitment

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func lineFor(id, source string) Line {
	line := used(source, "acct-a", "1", "0", "1")
	line.Commitment = id
	return line
}

func race(fns ...func()) {
	gate := make(chan struct{})
	var group sync.WaitGroup
	for _, fn := range fns {
		group.Add(1)
		go func(fn func()) {
			defer group.Done()
			<-gate
			fn()
		}(fn)
	}
	close(gate)
	group.Wait()
}

func TestAHeldWorkspaceDoesNotBlockAnother(t *testing.T) {
	r := open(t)
	for _, ws := range []string{"a", "b"} {
		if _, err := r.RecordCommitment(ws, commitmentOf("c1", PaymentNone, "0", RecoveryCharged)); err != nil {
			t.Fatal(err)
		}
	}
	r.workspaces["a"].mu.Lock()
	done := make(chan error, 1)
	go func() {
		_, err := r.RecordPeriod("b", "c1", "2026-01", 1, Facts{Recurring: "1", Amortized: "0", Lines: []Line{lineFor("c1", "x")}})
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("workspace b waited for workspace a")
	}
	blocked := make(chan struct{})
	go func() {
		r.Current("a", "c1", "2026-01")
		close(blocked)
	}()
	select {
	case <-blocked:
		t.Fatal("workspace a was entered while held")
	case <-time.After(50 * time.Millisecond):
	}
	r.workspaces["a"].mu.Unlock()
	<-blocked
}

func TestPrepaidHoldsUnderConcurrencyBesideAnotherWorkspace(t *testing.T) {
	for round := 0; round < 100; round++ {
		r := open(t)
		for _, ws := range []string{"ws", "noise"} {
			if _, err := r.RecordCommitment(ws, commitmentOf("c1", PaymentAll, "150", RecoveryCharged)); err != nil {
				t.Fatal(err)
			}
		}
		write(t, r, "c1", "2026-01", 1, "0", "100", used("a", "acct-a", "0", "100", "100"))
		write(t, r, "c1", "2026-02", 1, "0", "100", used("b", "acct-a", "0", "100", "100"))
		states := make([]RevisionState, 2)
		race(
			func() { states[0], _ = r.Seal("ws", "c1", "2026-01", 1) },
			func() { states[1], _ = r.Seal("ws", "c1", "2026-02", 1) },
			func() {
				r.RecordPeriod("noise", "c1", "2026-01", 1, Facts{Recurring: "0", Amortized: "100", Lines: []Line{used("a", "acct-a", "0", "100", "100")}})
				r.Seal("noise", "c1", "2026-01", 1)
			},
		)
		if states[0].State != StateHeld || states[1].State != StateHeld {
			t.Fatalf("both written periods count for each other: %+v", states)
		}
		third, err := r.RecordPeriod("ws", "c1", "2026-01", 2, Facts{Recurring: "0", Amortized: "40", Lines: []Line{used("a", "acct-a", "0", "40", "40")}})
		if err != nil || third.Revision != 2 {
			t.Fatal(err)
		}
		r2, _ := r.RecordPeriod("ws", "c1", "2026-02", 2, Facts{Recurring: "0", Amortized: "100", Lines: []Line{used("b", "acct-a", "0", "100", "100")}})
		if r2.Revision != 2 {
			t.Fatal("second correction")
		}
		race(
			func() { states[0], _ = r.Seal("ws", "c1", "2026-01", 2) },
			func() { states[1], _ = r.Seal("ws", "c1", "2026-02", 2) },
		)
		if states[0].State != StateSealed || states[1].State != StateSealed {
			t.Fatalf("140 of 150 must seal both: %+v", states)
		}
		over, _ := r.RecordPeriod("ws", "c1", "2026-03", 1, Facts{Recurring: "0", Amortized: "20", Lines: []Line{used("c", "acct-a", "0", "20", "20")}})
		under, _ := r.RecordPeriod("ws", "c1", "2026-04", 1, Facts{Recurring: "0", Amortized: "10", Lines: []Line{used("d", "acct-a", "0", "10", "10")}})
		if over.Revision != 1 || under.Revision != 1 {
			t.Fatal("periods")
		}
		race(
			func() { states[0], _ = r.Seal("ws", "c1", "2026-03", 1) },
			func() { states[1], _ = r.Seal("ws", "c1", "2026-04", 1) },
		)
		if states[0].State != StateHeld || states[1].State != StateHeld {
			t.Fatalf("170 of 150 written: %+v", states)
		}
	}
}

type outcome struct{ first, second string }

func sealOutcome(state RevisionState) string {
	return fmt.Sprint(state.State, state.Reasons)
}

func linearizable(t *testing.T, build func() *Registry, a, b func(*Registry) RevisionState) {
	t.Helper()
	orders := map[outcome]bool{}
	for _, aFirst := range []bool{true, false} {
		r := build()
		var x, y RevisionState
		if aFirst {
			x = a(r)
			y = b(r)
		} else {
			y = b(r)
			x = a(r)
		}
		orders[outcome{sealOutcome(x), sealOutcome(y)}] = true
	}
	for round := 0; round < 200; round++ {
		r := build()
		var x, y RevisionState
		race(func() { x = a(r) }, func() { y = b(r) })
		if got := (outcome{sealOutcome(x), sealOutcome(y)}); !orders[got] {
			t.Fatalf("round %d: %+v is no sequential order of %v", round, got, orders)
		}
	}
}

func TestAnExchangePairInOneWorkspaceIsLinearizable(t *testing.T) {
	build := func() *Registry {
		r := open(t)
		record(t, r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
		record(t, r, commitmentOf("c2", PaymentNone, "0", RecoveryCharged))
		write(t, r, "c1", "2026-03", 1, "1", "0", lineFor("c1", "x"))
		seal(t, r, "c1", "2026-03", 1)
		write(t, r, "c1", "2026-03", 2, "1", "0", lineFor("c1", "y"))
		write(t, r, "c2", "2026-03", 1, "1", "0", lineFor("c2", "x"))
		return r
	}
	old := func(r *Registry) RevisionState { s, _ := r.Seal("ws", "c1", "2026-03", 2); return s }
	moved := func(r *Registry) RevisionState { s, _ := r.Seal("ws", "c2", "2026-03", 1); return s }
	linearizable(t, build, old, moved)
}

func TestAPayerMoveInOneWorkspaceIsLinearizable(t *testing.T) {
	build := func() *Registry {
		r := open(t)
		record(t, r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
		moved := commitmentOf("c3", PaymentNone, "0", RecoveryCharged)
		moved.PayerAccount = "payer-2"
		record(t, r, moved)
		record(t, r, commitmentOf("c2", PaymentNone, "0", RecoveryCharged))
		write(t, r, "c1", "2026-03", 1, "1", "0", lineFor("c1", "x"))
		write(t, r, "c3", "2026-03", 1, "1", "0", lineFor("c3", "x"))
		write(t, r, "c2", "2026-04", 1, "1", "0", lineFor("c2", "x"))
		return r
	}
	first := func(r *Registry) RevisionState { s, _ := r.Seal("ws", "c1", "2026-03", 1); return s }
	other := func(r *Registry) RevisionState { s, _ := r.Seal("ws", "c3", "2026-03", 1); return s }
	same := func(r *Registry) RevisionState { s, _ := r.Seal("ws", "c2", "2026-04", 1); return s }
	linearizable(t, build, first, other)
	linearizable(t, build, other, same)
	r := build()
	if state := seal(t, r, "c3", "2026-03", 1); state.State != StateSealed {
		t.Fatalf("another payer's source is not a duplicate: %+v", state)
	}
	if state := seal(t, r, "c2", "2026-04", 1); !hasReason(state, ReasonDuplicateSource) {
		t.Fatalf("same payer: %+v", state)
	}
}

func TestACommitmentOfAnotherWorkspaceIsNotFound(t *testing.T) {
	r := open(t)
	if _, err := r.RecordCommitment("ws", commitmentOf("c1", PaymentNone, "0", RecoveryCharged)); err != nil {
		t.Fatal(err)
	}
	other := commitmentOf("c2", PaymentNone, "0", RecoveryCharged)
	other.PayerAccount = "payer-2"
	if _, err := r.RecordCommitment("b", other); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RecordPeriod("b", "c2", "2026-01", 1, Facts{Recurring: "1", Amortized: "0", Lines: []Line{lineFor("c2", "x")}}); err != nil {
		t.Fatal(err)
	}
	checks := map[string]error{}
	_, checks["record period"] = r.RecordPeriod("ws", "c2", "2026-01", 1, Facts{Recurring: "1", Amortized: "0", Lines: []Line{lineFor("c2", "x")}})
	_, checks["seal"] = r.Seal("ws", "c2", "2026-01", 1)
	_, checks["current"] = r.Current("ws", "c2", "2026-01")
	_, checks["revisions"] = r.Revisions("ws", "c2", "2026-01")
	_, checks["revision"] = r.Revision("ws", "c2", "2026-01", 1)
	_, checks["commitment"] = r.Commitment("ws", "c2")
	_, checks["missing workspace"] = r.Commitment("none", "c2")
	for name, err := range checks {
		if kind(err) != "not_found" {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := r.RecordPeriod("ws", "c1", "2026-01", 1, Facts{Recurring: "1", Amortized: "0", Lines: []Line{lineFor("c1", "x")}}); err != nil {
		t.Fatal(err)
	}
	if state, _ := r.Seal("ws", "c1", "2026-01", 1); state.State != StateSealed {
		t.Fatalf("a source of another workspace counted: %+v", state)
	}
}

func TestTheClockMaximumAcrossWorkspaces(t *testing.T) {
	for round := 0; round < 20; round++ {
		var ticks atomic.Int64
		var highest atomic.Int64
		clock := func() time.Time {
			n := ticks.Add(1)
			offset := (n * 7919) % 1000
			for {
				seen := highest.Load()
				if offset <= seen || highest.CompareAndSwap(seen, offset) {
					break
				}
			}
			return start.Add(time.Duration(offset) * time.Second)
		}
		r, _ := NewRegistry(testProfile(t), testLimits(), clock)
		var group sync.WaitGroup
		failures := make(chan string, 64)
		for index := 0; index < 16; index++ {
			group.Add(1)
			go func(index int) {
				defer group.Done()
				ws := fmt.Sprintf("ws-%d", index%4)
				id := fmt.Sprintf("c%d", index)
				c := commitmentOf(id, PaymentNone, "0", RecoveryCharged)
				if _, err := r.RecordCommitment(ws, c); err != nil {
					failures <- err.Error()
					return
				}
				previous := time.Time{}
				for revision := 1; revision <= 3; revision++ {
					state, err := r.RecordPeriod(ws, id, "2026-01", revision, Facts{Recurring: "1", Amortized: "0", Lines: []Line{lineFor(id, fmt.Sprintf("%s-%d", id, revision))}})
					if err != nil {
						failures <- err.Error()
						return
					}
					if state.WrittenAt.Before(previous) {
						failures <- "time went back"
					}
					previous = state.WrittenAt
				}
			}(index)
		}
		group.Wait()
		close(failures)
		for failure := range failures {
			t.Fatal(failure)
		}
		if got, want := *r.now.Load(), start.Add(time.Duration(highest.Load())*time.Second); !got.Equal(want) {
			t.Fatalf("round %d: maximum %v, highest reading %v", round, got, want)
		}
	}
}

func TestAWaitingWorkspaceDoesNotHoldTheOthers(t *testing.T) {
	r := open(t)
	for _, ws := range []string{"a", "b"} {
		if _, err := r.RecordCommitment(ws, commitmentOf("c1", PaymentNone, "0", RecoveryCharged)); err != nil {
			t.Fatal(err)
		}
	}
	r.workspaces["a"].mu.Lock()
	waiting := make(chan struct{})
	go func() {
		r.Commitment("a", "c1")
		close(waiting)
	}()
	time.Sleep(20 * time.Millisecond)
	done := make(chan struct{})
	go func() {
		r.Commitment("b", "c1")
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		r.workspaces["a"].mu.Unlock()
		t.Fatal("a request waiting for workspace a held workspace b")
	}
	r.workspaces["a"].mu.Unlock()
	<-waiting
}

func TestTheClockMaximumUnderContention(t *testing.T) {
	for round := 0; round < 50; round++ {
		var counter atomic.Int64
		r, _ := NewRegistry(testProfile(t), testLimits(), func() time.Time {
			n := counter.Add(1)
			if n%2 == 0 {
				return start
			}
			return start.Add(time.Duration(n))
		})
		var published atomic.Int64
		var group sync.WaitGroup
		failed := make(chan string, 8)
		for index := 0; index < 8; index++ {
			group.Add(1)
			go func() {
				defer group.Done()
				for tick := 0; tick < 4000; tick++ {
					before := published.Load()
					got := int64(r.tick().Sub(start))
					if got < before {
						failed <- fmt.Sprintf("a tick returned %d after %d was returned", got, before)
						return
					}
					for {
						seen := published.Load()
						if got <= seen || published.CompareAndSwap(seen, got) {
							break
						}
					}
				}
			}()
		}
		group.Wait()
		close(failed)
		for failure := range failed {
			t.Fatalf("round %d: %s", round, failure)
		}
		if got, want := int64(r.now.Load().Sub(start)), published.Load(); got != want {
			t.Fatalf("round %d: maximum %d against %d returned", round, got, want)
		}
	}
}

func TestWriteTimesFollowTheLockOrderInAWorkspace(t *testing.T) {
	for round := 0; round < 50; round++ {
		var counter atomic.Int64
		limits := testLimits()
		limits.Revisions = 1000
		r, _ := NewRegistry(testProfile(t), limits, func() time.Time {
			return start.Add(time.Duration(counter.Add(1)) * time.Microsecond)
		})
		if _, err := r.RecordCommitment("ws", commitmentOf("c1", PaymentNone, "0", RecoveryCharged)); err != nil {
			t.Fatal(err)
		}
		const last = 150
		workers := []func(){func() {
			for n := 1; n <= last; n++ {
				if _, err := r.RecordPeriod("ws", "c1", "2026-01", n, Facts{Recurring: "1", Amortized: "0", Lines: []Line{lineFor("c1", fmt.Sprintf("w-%d", n))}}); err != nil {
					t.Error(err)
					return
				}
			}
		}}
		for sealer := 0; sealer < 4; sealer++ {
			workers = append(workers, func() {
				for n, attempt := 1, 0; n <= last && attempt < 20000; attempt++ {
					if _, err := r.Seal("ws", "c1", "2026-01", n); kind(err) != "not_found" {
						n++
					}
				}
			})
		}
		race(workers...)
		states, _ := r.Revisions("ws", "c1", "2026-01")
		for index := 1; index < len(states); index++ {
			if states[index].WrittenAt.Before(states[index-1].WrittenAt) {
				t.Fatalf("round %d: revision %d written before revision %d", round, states[index].Revision, states[index-1].Revision)
			}
			if judged := states[index-1].JudgedAt; !judged.IsZero() && states[index].WrittenAt.Before(judged) {
				t.Fatalf("round %d: revision %d judged after revision %d was written", round, states[index-1].Revision, states[index].Revision)
			}
		}
	}
}
