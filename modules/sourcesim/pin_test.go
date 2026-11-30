package sourcesim

import (
	"context"
	"errors"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
)

const pinnedFixture = "1e48d57c097abbfa74c87f594ba221540b67c5826952fc5bbc6310ccd723f048"

func TestTheFixtureDigestIsPinned(t *testing.T) {
	if got := Fixture(); got != pinnedFixture {
		t.Errorf("the fixture digest is %s; a fixture change needs a reviewed change of pinnedFixture", got)
	}
}

func TestFaultsCountPerTarget(t *testing.T) {
	s := simulator(t, FaultPlan{Throttles: 1, ThrottleWait: 1, WithdrawAt: 3})
	ctx := context.Background()
	first, second := target(Parent, connectors.FetchCosts, september, october), target(Parent, connectors.FetchCosts, october, november)
	for _, at := range []connectors.Target{first, second} {
		if _, err := s.Checkpoint(ctx, at); !errors.Is(err, connectors.ErrThrottled) {
			t.Errorf("the first call of %s: %v", at.PeriodStart, err)
		}
	}
	for _, at := range []connectors.Target{first, second} {
		if _, err := s.Checkpoint(ctx, at); err != nil {
			t.Errorf("the second call of %s: %v", at.PeriodStart, err)
		}
	}
	if _, err := s.Checkpoint(ctx, first); !errors.Is(err, connectors.ErrAccessLost) {
		t.Errorf("the third call of the first target: %v", err)
	}
	other := first
	other.Connection = "conn-other"
	if _, err := s.Checkpoint(ctx, other); !errors.Is(err, connectors.ErrThrottled) {
		t.Errorf("another connection counts on its own: %v", err)
	}
	if s.Calls() != 6 || s.Plan() != (FaultPlan{Throttles: 1, ThrottleWait: 1, WithdrawAt: 3}) {
		t.Errorf("calls %d plan %+v", s.Calls(), s.Plan())
	}
}
