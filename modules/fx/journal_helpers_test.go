package fx

import (
	"encoding/json"
	"reflect"
	"sync"
	"testing"
	"time"
)

type tape struct {
	mu   sync.Mutex
	ops  []Op
	fail error
}

func (t *tape) Record(op Op) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.fail != nil {
		return t.fail
	}
	t.ops = append(t.ops, op)
	return nil
}

func (t *tape) lines(tb testing.TB) []string {
	tb.Helper()
	t.mu.Lock()
	defer t.mu.Unlock()
	out := []string{}
	for _, op := range t.ops {
		body, err := json.Marshal(op)
		if err != nil {
			tb.Fatal(err)
		}
		out = append(out, string(body))
	}
	return out
}

func decoded(tb testing.TB, lines []string) []Op {
	tb.Helper()
	out := []Op{}
	for _, line := range lines {
		var op Op
		if err := json.Unmarshal([]byte(line), &op); err != nil {
			tb.Fatal(err)
		}
		out = append(out, op)
	}
	return out
}

func recording(tb testing.TB, limits Limits, clock func() time.Time) (*Registry, *tape) {
	tb.Helper()
	r, err := NewRegistry(testProfile(tb), limits, clock)
	if err != nil {
		tb.Fatal(err)
	}
	t := &tape{}
	if err := r.Restore(nil, t); err != nil {
		tb.Fatal(err)
	}
	return r, t
}

func restored(tb testing.TB, limits Limits, lines []string) (*Registry, error) {
	tb.Helper()
	r, err := NewRegistry(testProfile(tb), limits, func() time.Time { return setup })
	if err != nil {
		tb.Fatal(err)
	}
	return r, r.Restore(decoded(tb, lines), &tape{})
}

func sameState(a, b *Registry) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	b.mu.Lock()
	defer b.mu.Unlock()
	return reflect.DeepEqual(a.workspaces, b.workspaces) && reflect.DeepEqual(a.table, b.table) && a.offset == b.offset
}
