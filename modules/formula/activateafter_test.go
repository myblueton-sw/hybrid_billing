package formula

import (
	"errors"
	"testing"
	"time"
)

func TestActivateAfterRunsTheHookOnlyAfterEveryCheckAndBeforeTheRecord(t *testing.T) {
	r, clock, recorder := journaled(t, registryLimits())
	approved(t, r, 1, "2")
	calls := 0
	hook := func() error { calls++; return nil }
	clock.now = today.Add(24*time.Hour + time.Second)
	if _, err := r.ActivateAfter("ws", "set", 1, "activator", today, hook); kind(err) != "invalid" || calls != 0 {
		t.Fatalf("midnight passed: %v calls %d", err, calls)
	}
	if _, err := r.ActivateAfter("ws", "set", 1, "author", today.Add(24*time.Hour), hook); kind(err) != "rejected" || calls != 0 {
		t.Fatalf("the author: %v calls %d", err, calls)
	}
	refused := errors.New("refused")
	if _, err := r.ActivateAfter("ws", "set", 1, "activator", today.Add(24*time.Hour), func() error { calls++; return refused }); !errors.Is(err, refused) || calls != 1 || state(t, r, 1) != StateApprovalRecorded {
		t.Fatalf("a refusing hook: %v", err)
	}
	recorder.refuse = true
	if _, err := r.ActivateAfter("ws", "set", 1, "activator", today.Add(24*time.Hour), hook); !errors.Is(err, ErrNotRecorded) || calls != 2 || state(t, r, 1) != StateApprovalRecorded || r.Failed() {
		t.Fatalf("a refused record: %v calls %d", err, calls)
	}
}
