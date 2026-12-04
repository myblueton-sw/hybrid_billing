package formula

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

type tape struct {
	mu      sync.Mutex
	lines   [][]byte
	fail    error
	refuse  bool
	written int
}

func (p *tape) Record(ops []Op) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.refuse {
		return fmt.Errorf("%w: no room", ErrNotRecorded)
	}
	if p.fail != nil {
		return p.fail
	}
	for _, op := range ops {
		data, err := EncodeOp(op)
		if err != nil {
			return err
		}
		p.lines = append(p.lines, data)
		p.written += len(data)
	}
	return nil
}

func (p *tape) ops(t testing.TB) []Op {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]Op, 0, len(p.lines))
	for index, line := range p.lines {
		op, err := DecodeOp(line)
		if err != nil {
			t.Fatalf("record %d does not decode: %v", index+1, err)
		}
		out = append(out, op)
	}
	return out
}

func journaled(t testing.TB, limits RegistryLimits) (*Registry, *testClock, *tape) {
	t.Helper()
	clock := &testClock{now: start}
	r, err := NewRegistry(testProfile(t), limits, clock.read)
	if err != nil {
		t.Fatal(err)
	}
	recorder := &tape{}
	if err := r.Restore(nil, recorder); err != nil {
		t.Fatal(err)
	}
	return r, clock, recorder
}

func restored(t testing.TB, limits RegistryLimits, ops []Op) (*Registry, error) {
	t.Helper()
	r, err := NewRegistry(testProfile(t), limits, func() time.Time { return start.Add(-time.Hour) })
	if err != nil {
		t.Fatal(err)
	}
	return r, r.Restore(ops, &tape{})
}

func snapshot(t testing.TB, r *Registry) string {
	t.Helper()
	r.mu.Lock()
	type place struct {
		workspace, set string
		numbers        []int
	}
	places := []place{}
	for workspace, sets := range r.workspaces {
		for set, f := range sets {
			numbers := []int{}
			for number := range f.revisions {
				numbers = append(numbers, number)
			}
			sort.Ints(numbers)
			places = append(places, place{workspace, set, numbers})
		}
	}
	r.mu.Unlock()
	sort.Slice(places, func(a, b int) bool {
		return places[a].workspace+"/"+places[a].set < places[b].workspace+"/"+places[b].set
	})
	var out strings.Builder
	for _, at := range places {
		active, _ := r.Active(at.workspace, at.set)
		fmt.Fprintf(&out, "%s/%s %+v\n", at.workspace, at.set, active)
		for _, number := range at.numbers {
			view, _ := r.Revision(at.workspace, at.set, number)
			encoded, _ := json.Marshal(view)
			content, _ := r.Content(at.workspace, at.set, number)
			result, err := r.EvaluateRevision(at.workspace, at.set, number, "price", in("cost", "10"))
			encodedResult, _ := json.Marshal(result)
			fmt.Fprintf(&out, "%d %s\n%s%s %v\n", number, encoded, Print(content), encodedResult, err)
		}
	}
	return out.String()
}

func journalLimits() RegistryLimits {
	limits := registryLimits()
	limits.Subjects, limits.History, limits.Revisions = 1000, 3, 5
	return limits
}

type history struct {
	snapshots []string
	batches   []int
	met       map[string]int
}

func drive(t testing.TB, random *rand.Rand, r *Registry, clock *testClock, recorder *tape, steps int) history {
	t.Helper()
	out := history{snapshots: []string{snapshot(t, r)}, batches: []int{0}, met: map[string]int{}}
	places := [][2]string{{"ws", "set"}, {"ws", "other"}, {"ws2", "set"}}
	for step := 0; step < steps; step++ {
		at := places[random.Intn(len(places))]
		workspace, set := at[0], at[1]
		number := 1 + random.Intn(3)
		active, _ := r.Active(workspace, set)
		view, viewErr := r.Revision(workspace, set, number)
		subject := digestA
		if viewErr == nil && view.Impact != nil {
			subject = view.Impact.Subject
		}
		if step < 12 {
			workspace, set, number = "ws", "set", 1+step/6
		}
		if random.Intn(3) == 0 {
			clock.add(time.Duration(random.Intn(90)) * time.Minute)
		}
		operation := []string{"draft", "check", "impact", "approval", "reset", "activate", "withdraw"}[random.Intn(7)]
		if viewErr == nil && random.Intn(2) == 0 {
			switch view.State {
			case StateImpactRecorded:
				operation = "approval"
			case StateApprovalRecorded:
				operation = []string{"activate", "reset"}[random.Intn(2)]
			}
		}
		if step < 12 {
			operation = []string{"draft", "check", "impact", "approval", "activate", "impact"}[step%6]
		}
		var err error
		switch operation {
		case "draft":
			_, err = r.Draft(workspace, set, number, []string{"author", "approver"}[random.Intn(2)], plain([]string{"2", "3", "1.5"}[random.Intn(3)]))
		case "check":
			_, err = r.RunCheck(workspace, set, number, "checker")
		case "impact":
			changed := random.Intn(5)
			if random.Intn(4) == 0 {
				changed = PartSize - 2 + random.Intn(260)
			}
			impact := counted(active.Epoch, changed, random.Intn(2), 0)
			if random.Intn(5) == 0 {
				impact.Requester = "someone"
			}
			_, err = r.RecordImpact(workspace, set, number, "worker", impact)
		case "approval":
			_, err = r.RecordApproval(workspace, set, number, grant([]string{"approver", "second"}[random.Intn(2)], "ref-1", subject))
		case "reset":
			_, err = r.ResetApproval(workspace, set, number, "server")
		case "activate":
			_, err = r.Activate(workspace, set, number, "activator", clock.read().UTC().Truncate(day).AddDate(0, 0, random.Intn(2)))
		case "withdraw":
			_, err = r.Withdraw(workspace, set, number, "withdrawer", []string{"mistake", "stopped"}[random.Intn(2)])
		}
		recorder.mu.Lock()
		written := len(recorder.lines)
		recorder.mu.Unlock()
		if written != out.batches[len(out.batches)-1] {
			recorded, _ := DecodeOp(recorder.lines[out.batches[len(out.batches)-1]])
			now, _ := r.Active(recorded.Workspace, recorded.Set)
			kinds := map[string]string{"draft": OpDraft, "check": OpCheck, "impact": OpImpact, "approval": OpApproval, "reset": OpApprovalReset, "activate": OpActivate, "withdraw": OpWithdraw}
			if recorded.Kind != kinds[operation] || recorded.Sequence != now.Sequence || !recorded.At.Equal(clock.read().UTC()) {
				t.Fatalf("step %d: %s records %+v at sequence %d", step, operation, recorded, now.Sequence)
			}
			out.batches = append(out.batches, written)
			out.snapshots = append(out.snapshots, snapshot(t, r))
			out.met[operation]++
			if written-out.batches[len(out.batches)-2] > 1 {
				out.met["impact in parts"]++
			}
		} else if err == nil {
			out.met["repeat"]++
		}
	}
	return out
}
