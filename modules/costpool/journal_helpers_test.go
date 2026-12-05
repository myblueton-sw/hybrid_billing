package costpool

import (
	"encoding/json"
	"errors"
	"sync"
	"testing"
)

type tape struct {
	mu     sync.Mutex
	bodies [][]byte
	refuse error
}

func (tp *tape) Record(op Op) error {
	tp.mu.Lock()
	defer tp.mu.Unlock()
	if tp.refuse != nil {
		return tp.refuse
	}
	body, err := json.Marshal(op)
	if err != nil {
		return err
	}
	tp.bodies = append(tp.bodies, body)
	return nil
}

func (tp *tape) ops(t testing.TB) []Op {
	t.Helper()
	tp.mu.Lock()
	defer tp.mu.Unlock()
	out := make([]Op, 0, len(tp.bodies))
	for _, body := range tp.bodies {
		op, err := DecodeOp(body)
		if err != nil {
			t.Fatalf("%s: %v", body, err)
		}
		out = append(out, op)
	}
	return out
}

func journal(t testing.TB, r *Registry) *tape {
	t.Helper()
	recorded := &tape{}
	if err := r.Restore(nil, recorded); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if t.Failed() || r.audited() != nil {
			return
		}
		replayed := restored(t, r, recorded.ops(t))
		if live, again := r.dump(), replayed.dump(); live != again {
			t.Errorf("the replay differs from the live registry:\n%s\n---\n%s", live, again)
		}
	})
	return recorded
}

func fresh(t testing.TB, r *Registry) *Registry {
	t.Helper()
	made, err := NewRegistry(r.limits, r.profile, r.clock)
	if err != nil {
		t.Fatal(err)
	}
	return made
}

func restored(t testing.TB, r *Registry, ops []Op) *Registry {
	t.Helper()
	made := fresh(t, r)
	if err := made.Restore(ops, &tape{}); err != nil {
		t.Fatalf("restore: %v", err)
	}
	return made
}

func refusedConfig(t testing.TB, r *Registry, ops []Op, what string) {
	t.Helper()
	made := fresh(t, r)
	if err := made.Restore(ops, &tape{}); !errors.Is(err, ErrConfig) {
		t.Fatalf("%s: %v", what, err)
	}
	if !made.Failed() {
		t.Fatalf("%s: a refused restore leaves the registry open", what)
	}
}
