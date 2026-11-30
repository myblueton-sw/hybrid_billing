package sourcesim

import (
	"fmt"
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

func targetKey(target connectors.Target) string {
	return fmt.Sprintf("%s|%s|%s|%s|%s|%s|%s|%s", target.Workspace, target.Connection, target.SourceAccount, target.ScopeID, target.Operation, target.Kind,
		target.PeriodStart.UTC().Format(time.RFC3339), target.PeriodEnd.UTC().Format(time.RFC3339))
}

func (s *Simulator) call(target connectors.Target) (int, error) {
	s.calls++
	key := targetKey(target)
	s.counts[key]++
	count := s.counts[key]
	switch {
	case count <= s.plan.Throttles:
		return count, connectors.Throttle{Wait: s.plan.ThrottleWait}
	case s.plan.WithdrawAt > 0 && count >= s.plan.WithdrawAt:
		return count, connectors.AccessLoss{Reason: connectors.PermissionWithdrawn}
	}
	return count, nil
}

func (s *Simulator) changed(count int) bool { return s.plan.ChangeAt > 0 && count >= s.plan.ChangeAt }

func (s *Simulator) revision(held *month, count int) uint64 {
	if s.changed(count) {
		return held.revision + 1
	}
	if s.plan.ReportedRevision > 0 {
		return s.plan.ReportedRevision
	}
	return held.revision
}

func (s *Simulator) moved(held *month, count int) error {
	if s.changed(count) {
		return connectors.Moved{Revision: held.revision + 1}
	}
	return nil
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
