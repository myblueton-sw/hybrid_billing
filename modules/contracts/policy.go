package contracts

import (
	"sort"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type Cycle string

const (
	Monthly   Cycle = "monthly"
	Quarterly Cycle = "quarterly"
)

type Remainder string

const (
	CreditOnApproval Remainder = "credit_on_approval"
	NoRefund         Remainder = "no_refund"
)

const MaxGraceDays = 366

type Policy struct {
	From      Day           `json:"from,omitzero"`
	Days      DayBasis      `json:"day_basis"`
	Suspended SuspendedRule `json:"suspended"`
	Remainder Remainder     `json:"remainder"`
	GraceDays int           `json:"grace_days"`
	Cycle     Cycle         `json:"billing_cycle"`
}

func (p Policy) valid() bool {
	return p.Days == ActualDays && (p.Suspended == BillSuspended || p.Suspended == SkipSuspended) &&
		(p.Remainder == CreditOnApproval || p.Remainder == NoRefund) && p.GraceDays >= 0 && p.GraceDays <= MaxGraceDays &&
		(p.Cycle == Monthly || p.Cycle == Quarterly)
}

func (d Day) PeriodStart(cycle Cycle) bool {
	if !d.Valid() {
		return false
	}
	date := d.date()
	if date.Day() != 1 {
		return false
	}
	switch cycle {
	case Monthly:
		return true
	case Quarterly:
		return (int(date.Month())-1)%3 == 0
	}
	return false
}

func billingPeriod(period Interval, cycle Cycle) bool {
	if !period.start.PeriodStart(cycle) {
		return false
	}
	months := 1
	if cycle == Quarterly {
		months = 3
	}
	next := period.start.date().AddDate(0, months, 0)
	end, err := NewDay(next.Year(), int(next.Month()), next.Day())
	return err == nil && end == period.end
}

type version struct {
	policy     Policy
	added      uint64
	superseded uint64
}

func (c *contract) versions(at uint64) []Policy {
	held := []Policy{}
	for _, kept := range c.policies {
		if kept.added <= at && (kept.superseded == 0 || kept.superseded > at) {
			held = append(held, kept.policy)
		}
	}
	sort.SliceStable(held, func(a, b int) bool { return held[a].From.Before(held[b].From) })
	return held
}

func PolicyOn(versions []Policy, day Day) (Policy, bool) {
	found, held := Policy{}, false
	for _, policy := range versions {
		if day.Before(policy.From) {
			break
		}
		found, held = policy, true
	}
	return found, held
}

func firstPolicy(found *contract, policy *Policy) bool {
	if (found == nil) != (policy != nil) {
		return false
	}
	return policy == nil || (policy.valid() && policy.From == Day{})
}

func (r *Registry) SetPolicy(workspace, id string, expected uint64, write string, policy Policy, today Day) (Outcome, error) {
	record := Record{Write: write, Kind: WritePolicy, Policy: &policy, Today: today}
	if r != nil {
		r.mu.Lock()
		defer r.mu.Unlock()
	}
	found, outcome, replay, err := r.begin(workspace, id, expected, record)
	if err != nil || replay {
		return outcome, err
	}
	now := r.now()
	if !policy.valid() || !policy.From.Valid() || !today.Valid() {
		return Outcome{}, ErrInvalid
	}
	if found == nil {
		return Outcome{}, ErrNotFound
	}
	if found.state == Settled {
		return Outcome{}, ErrState
	}
	current, held := PolicyOn(found.versions(found.sequence), policy.From)
	if !held || policy.From.Before(today) || !policy.From.PeriodStart(policy.Cycle) || !policy.From.PeriodStart(current.Cycle) {
		return Outcome{}, ErrRejected
	}
	if last, over := ended(found.holding(found.sequence)); over && !policy.From.Before(last) {
		return Outcome{}, ErrRejected
	}
	if !r.room(found, false) {
		return Outcome{}, ErrLimit
	}
	if err := r.note(workspace, id, found, record, found.state, now); err != nil {
		return Outcome{}, err
	}
	next := found.sequence + 1
	for index := range found.policies {
		if found.policies[index].superseded == 0 && !found.policies[index].policy.From.Before(policy.From) {
			found.policies[index].superseded = next
		}
	}
	found.policies = append(found.policies, version{policy: policy, added: next})
	return r.commit(workspace, found, record, found.state, now), nil
}

func (r *Registry) Void(workspace, id string, expected uint64, write string, today Day) (Outcome, error) {
	record := Record{Write: write, Kind: WriteVoid, Today: today}
	if r != nil {
		r.mu.Lock()
		defer r.mu.Unlock()
	}
	found, outcome, replay, err := r.begin(workspace, id, expected, record)
	if err != nil || replay {
		return outcome, err
	}
	now := r.now()
	if !today.Valid() {
		return Outcome{}, ErrInvalid
	}
	if found == nil {
		return Outcome{}, ErrNotFound
	}
	if found.state == Settled {
		return Outcome{}, ErrState
	}
	events := found.holding(found.sequence)
	if len(events) == 0 || !today.Before(events[0].From) {
		return Outcome{}, ErrRejected
	}
	if !r.room(found, true) {
		return Outcome{}, ErrLimit
	}
	if err := r.note(workspace, id, found, record, PendingFinal, now); err != nil {
		return Outcome{}, err
	}
	next := found.sequence + 1
	for index := range found.events {
		if found.events[index].withdrawn == 0 {
			found.events[index].withdrawn = next
		}
	}
	found.positions = timeline(nil)
	return r.commit(workspace, found, record, PendingFinal, now), nil
}

func (r *Registry) Policies(workspace, id string, at uint64) ([]Policy, error) {
	if r != nil {
		r.mu.Lock()
		defer r.mu.Unlock()
	}
	found, err := r.at(workspace, id, at)
	if err != nil {
		return nil, err
	}
	return found.versions(at), nil
}

func (r *Registry) ProrateAt(p decimal.Profile, workspace, id string, at uint64, charge string, period Interval, amounts map[uint64]decimal.Decimal, scale int, mode decimal.Mode) (Result, error) {
	if r != nil {
		r.mu.Lock()
		defer r.mu.Unlock()
	}
	found, err := r.at(workspace, id, at)
	if err != nil {
		return Result{}, err
	}
	if !period.Valid() {
		return Result{}, ErrInvalid
	}
	versions := found.versions(at)
	policy, held := PolicyOn(versions, period.start)
	if !held {
		return Result{}, ErrPolicyMissing
	}
	if !billingPeriod(period, policy.Cycle) {
		return Result{}, ErrNotPeriod
	}
	for _, later := range versions {
		if period.start.Before(later.From) && later.From.Before(period.end) {
			return Result{}, ErrPolicyChanges
		}
	}
	segments, err := Segments(found.holding(at), period)
	if err != nil {
		return Result{}, err
	}
	basis := Basis{WorkspaceID: workspace, ContractID: id, ChargeID: charge, Period: period, Point: at, Days: policy.Days, Suspended: policy.Suspended, Scale: scale, Mode: mode}
	return Prorate(p, basis, amounts, segments)
}
