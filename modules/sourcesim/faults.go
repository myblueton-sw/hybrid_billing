package sourcesim

import (
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
)

const (
	maxThrottles = 1000
	maxWait      = 24 * time.Hour
)

type FaultPlan struct {
	MissingPart      string
	CorruptPart      string
	RepeatedPage     string
	LoopPage         string
	Throttles        int
	ThrottleWait     time.Duration
	WithdrawAt       int
	ChangeAt         int
	ReportedRevision uint64
	MemberExport     bool
}

func (p FaultPlan) Empty() bool { return p == FaultPlan{} }

func optionalID(id string) bool { return id == "" || validID(id) }

func (p FaultPlan) valid() bool {
	if !optionalID(p.MissingPart) || !optionalID(p.CorruptPart) || !optionalID(p.RepeatedPage) || !optionalID(p.LoopPage) {
		return false
	}
	if p.Throttles < 0 || p.Throttles > maxThrottles || (p.Throttles > 0) != (p.ThrottleWait > 0) || p.ThrottleWait < 0 || p.ThrottleWait > maxWait {
		return false
	}
	return p.WithdrawAt >= 0 && p.ChangeAt >= 0 && p.ReportedRevision != 1
}

func (s *Simulator) call() error {
	s.calls++
	switch {
	case s.calls <= s.plan.Throttles:
		return connectors.Throttle{Wait: s.plan.ThrottleWait}
	case s.plan.WithdrawAt > 0 && s.calls >= s.plan.WithdrawAt:
		return connectors.AccessLoss{Reason: connectors.PermissionWithdrawn}
	}
	return nil
}

func (s *Simulator) revision(held *month) uint64 {
	if s.plan.ChangeAt > 0 && s.calls >= s.plan.ChangeAt {
		return held.revision + 1
	}
	if s.plan.ReportedRevision > 0 {
		return s.plan.ReportedRevision
	}
	return held.revision
}

func (s *Simulator) moved(held *month) error {
	if s.plan.ChangeAt > 0 && s.calls >= s.plan.ChangeAt {
		return connectors.Moved{Revision: held.revision + 1}
	}
	return nil
}

func (s *Simulator) Calls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}
