package connectors

import (
	"errors"
	"testing"
	"time"
)

func TestAdapterOutcomes(t *testing.T) {
	for name, c := range map[string]struct {
		err  error
		want error
	}{
		"a throttle": {Throttle{Wait: time.Second}, ErrThrottled}, "a loss of access": {AccessLoss{Reason: PermissionWithdrawn}, ErrAccessLost},
		"a moved source": {Moved{Revision: 3}, ErrMoved},
	} {
		if !errors.Is(c.err, c.want) || errors.Is(c.err, ErrRejected) || c.err.Error() == "" {
			t.Errorf("%s: %v", name, c.err)
		}
	}
	var wait Throttle
	if err := error(Throttle{Wait: time.Minute}); !errors.As(err, &wait) || wait.Wait != time.Minute {
		t.Errorf("a throttle's wait: %v", err)
	}
	if got := EnvelopeSource("synthetic-cloud", "synthetic-account-1"); got != "synthetic-cloud:synthetic-account-1" {
		t.Errorf("the envelope source: %s", got)
	}
}
