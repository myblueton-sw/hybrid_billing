package vcentersim

import (
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

const (
	maxThrottles = 1000
	maxWait      = 24 * time.Hour
)

type FaultPlan struct {
	Throttles     int
	ThrottleWait  time.Duration
	LoseAccessAt  int
	ExpiredBefore time.Time
	OutOfOrder    bool
}

func (p FaultPlan) Empty() bool { return p == FaultPlan{} }

func (p FaultPlan) valid() bool {
	if p.Throttles < 0 || p.Throttles > maxThrottles || (p.Throttles > 0) != (p.ThrottleWait > 0) || p.ThrottleWait < 0 || p.ThrottleWait > maxWait {
		return false
	}
	return p.LoseAccessAt >= 0 && (p.ExpiredBefore.IsZero() || aligned(p.ExpiredBefore, interval))
}

func targetKey(stream vmhistory.Stream, window vmhistory.ReadWindow) string {
	return strings.Join([]string{string(stream), window.Source, window.From.Format(time.RFC3339), window.To.Format(time.RFC3339), window.Cursor}, "|")
}

func (s *Simulator) call(stream vmhistory.Stream, window vmhistory.ReadWindow) error {
	s.calls++
	key := targetKey(stream, window)
	s.counts[key]++
	switch {
	case s.plan.LoseAccessAt > 0 && s.calls >= s.plan.LoseAccessAt:
		return vmhistory.ErrReadAccessLost
	case s.counts[key] <= s.plan.Throttles:
		return vmhistory.ReadThrottle{Wait: s.plan.ThrottleWait}
	}
	return nil
}

func (s *Simulator) expired(window vmhistory.ReadWindow) bool {
	return !s.plan.ExpiredBefore.IsZero() && !window.To.After(s.plan.ExpiredBefore)
}

func (s *Simulator) Plan() FaultPlan {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.plan
}

func (s *Simulator) Calls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}
