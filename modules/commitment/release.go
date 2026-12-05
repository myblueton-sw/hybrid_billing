package commitment

import (
	"sort"
	"time"
)

const PurchaseCategory = "commitment_purchase"

type PayerMonthCommitment struct {
	ID             string
	Current        string
	Revision       int
	Digest         string
	Payers         []string
	VersionChanged bool
	AssignedTo     string
}

type PayerMonthView struct {
	SnapshotKey
	Commitments []PayerMonthCommitment
}

type RecoveryBalancesView struct {
	Commitment string
	Complete   bool
	Customers  []CustomerRecovery
}

func (snap *snapshot) copyView() SnapshotView {
	v := snap.view
	v.Holds = append([]SnapshotHold{}, v.Holds...)
	v.Commitments = append([]SnapshotCommitment{}, v.Commitments...)
	v.Inputs = append([]InputView{}, v.Inputs...)
	v.Dismissals = append([]DismissalView{}, v.Dismissals...)
	v.Completeness = append([]CountAnswer{}, v.Completeness...)
	v.Reconcile = append([]CurrencyAnswer{}, v.Reconcile...)
	v.Usage.Rows = append([]UsageRow{}, v.Usage.Rows...)
	v.Allocations = append([]AllocationView{}, v.Allocations...)
	v.Sales = append([]Sale{}, v.Sales...)
	v.Trace.Steps = append([]TraceStep{}, v.Trace.Steps...)
	v.allocations = append([]Allocation{}, v.allocations...)
	return v
}

func (s *space) snapshotOf(key SnapshotKey, number int) *snapshot {
	list := s.snapshots[key]
	if number < 1 || number > len(list) {
		return nil
	}
	return list[number-1]
}

func validKey(workspace string, key SnapshotKey) bool {
	return validID(workspace) && validID(key.Provider) && validID(key.Payer) && validMonth(key.Month)
}

func (r *Registry) ReleaseSnapshot(workspace string, key SnapshotKey, number int, digest, releaser string, acknowledgeLoss bool, ports Ports) (SnapshotView, error) {
	if !validKey(workspace, key) || number < 1 || digest == "" || !validID(releaser) {
		return SnapshotView{}, ErrInvalid
	}
	if err := r.writable(); err != nil {
		return SnapshotView{}, err
	}
	t, ports := taped(ports)
	if err := r.holds(ports, workspace, releaser, RightApprove); err != nil {
		return SnapshotView{}, err
	}
	s, now, err := r.enter(workspace, false)
	if err != nil {
		return SnapshotView{}, err
	}
	defer s.mu.Unlock()
	snap := s.snapshotOf(key, number)
	switch {
	case snap == nil:
		return SnapshotView{}, ErrNotFound
	case snap.state == SnapshotReleased && snap.view.Releaser == releaser && snap.view.AcknowledgedLoss == acknowledgeLoss:
		return snap.copyView(), nil
	case snap.state != SnapshotPrepared || !snap.view.Complete:
		return SnapshotView{}, ErrRejected
	case snap.view.Digest != digest:
		return SnapshotView{}, Refusal{Reason: ReasonEvidenceStale}
	case releaser == snap.preparer || snap.ev.people[releaser]:
		return SnapshotView{}, Refusal{Reason: ReasonSelfApproval}
	case snap.view.LossToAcknowledge && !acknowledgeLoss:
		return SnapshotView{}, Refusal{Reason: ReasonAcknowledgeLoss}
	case s.evidence(key).digest != snap.ev.digest:
		return SnapshotView{}, Refusal{Reason: ReasonEvidenceStale}
	}
	op := Op{Kind: OpSnapshotRelease, At: now, Workspace: workspace, Actor: releaser, Provider: key.Provider, Payer: key.Payer, Month: key.Month, Number: number,
		Digest: digest, AcknowledgeLoss: acknowledgeLoss}
	if err := r.note(op, t.lines...); err != nil {
		return SnapshotView{}, err
	}
	if older := s.released[key]; older != nil {
		older.markStale(StaleNewerRelease, now)
	}
	snap.state, snap.view.State = SnapshotReleased, SnapshotReleased
	snap.view.Releaser, snap.view.ReleasedAt, snap.view.AcknowledgedLoss = releaser, now, acknowledgeLoss
	s.released[key] = snap
	return snap.copyView(), nil
}

func (snap *snapshot) markStale(cause string, now time.Time) {
	snap.state, snap.view.State, snap.view.StaleCause, snap.view.StaleAt = SnapshotStale, SnapshotStale, cause, now
}

func (s *space) restale(now time.Time, cause string, match func(*snapshot) bool) {
	for key, snap := range s.released {
		if match(snap) && s.evidence(key).digest != snap.ev.digest {
			snap.markStale(cause, now)
			delete(s.released, key)
		}
	}
}

func (s *space) restaleCiting(now time.Time, cause string, st *stored) {
	s.restale(now, cause, func(snap *snapshot) bool {
		for _, m := range snap.ev.members {
			if m.st == st {
				return true
			}
		}
		return false
	})
}

func (s *space) staleUnknown(now time.Time, id string) {
	s.markCiting(now, StaleCommitment, func(snap *snapshot) bool { return snap.unknown[id] })
}

func (s *space) citing(match func(*snapshot) bool) []SnapshotKey {
	marked := []SnapshotKey{}
	for key, list := range s.snapshots {
		for _, snap := range list {
			if (snap.state == SnapshotReleased || snap.state == SnapshotPrepared) && match(snap) {
				marked = append(marked, key)
				break
			}
		}
	}
	sort.Slice(marked, func(a, b int) bool { return keyLess(marked[a], marked[b]) })
	return marked
}

func (s *space) markCiting(now time.Time, cause string, match func(*snapshot) bool) {
	for key, list := range s.snapshots {
		for _, snap := range list {
			if (snap.state == SnapshotReleased || snap.state == SnapshotPrepared) && match(snap) {
				snap.markStale(cause, now)
			}
		}
		if s.released[key] != nil && s.released[key].state == SnapshotStale {
			delete(s.released, key)
		}
	}
}

func (r *Registry) Restale(workspace, portKey, cause string) ([]SnapshotKey, error) {
	if !validID(workspace) || !validID(portKey) || !validID(cause) {
		return nil, ErrInvalid
	}
	if err := r.writable(); err != nil {
		return nil, err
	}
	s, now, err := r.enter(workspace, false)
	if err != nil {
		return nil, err
	}
	defer s.mu.Unlock()
	match := func(snap *snapshot) bool { return snap.portKeys[portKey] }
	marked := s.citing(match)
	if len(marked) == 0 {
		return marked, nil
	}
	if err := r.note(Op{Kind: OpRestale, At: now, Workspace: workspace, PortKey: portKey, Reason: cause}, staleLines(marked)...); err != nil {
		return nil, err
	}
	s.markCiting(now, cause, match)
	return marked, nil
}

func keyLess(a, b SnapshotKey) bool {
	if a.Provider != b.Provider {
		return a.Provider < b.Provider
	}
	if a.Payer != b.Payer {
		return a.Payer < b.Payer
	}
	return a.Month < b.Month
}

func (r *Registry) WithdrawSnapshot(workspace string, key SnapshotKey, number int, actor string, ports Ports) (SnapshotView, error) {
	if !validKey(workspace, key) || number < 1 || !validID(actor) {
		return SnapshotView{}, ErrInvalid
	}
	if err := r.writable(); err != nil {
		return SnapshotView{}, err
	}
	t, ports := taped(ports)
	if err := r.holds(ports, workspace, actor, RightOperate); err != nil {
		return SnapshotView{}, err
	}
	s, now, err := r.enter(workspace, false)
	if err != nil {
		return SnapshotView{}, err
	}
	defer s.mu.Unlock()
	snap := s.snapshotOf(key, number)
	switch {
	case snap == nil:
		return SnapshotView{}, ErrNotFound
	case snap.state == SnapshotWithdrawn:
		return snap.copyView(), nil
	case snap.state != SnapshotPrepared && snap.state != SnapshotReleased:
		return SnapshotView{}, ErrRejected
	}
	op := Op{Kind: OpSnapshotWithdraw, At: now, Workspace: workspace, Actor: actor, Provider: key.Provider, Payer: key.Payer, Month: key.Month, Number: number}
	if err := r.note(op, t.lines...); err != nil {
		return SnapshotView{}, err
	}
	if s.released[key] == snap {
		delete(s.released, key)
	}
	snap.state, snap.view.State = SnapshotWithdrawn, SnapshotWithdrawn
	return snap.copyView(), nil
}

func (r *Registry) Snapshot(workspace string, key SnapshotKey, number int) (SnapshotView, error) {
	if !validKey(workspace, key) || number < 1 {
		return SnapshotView{}, ErrInvalid
	}
	s, _, err := r.enter(workspace, false)
	if err != nil {
		return SnapshotView{}, err
	}
	defer s.mu.Unlock()
	snap := s.snapshotOf(key, number)
	if snap == nil {
		return SnapshotView{}, ErrNotFound
	}
	return snap.copyView(), nil
}

func (r *Registry) Snapshots(workspace string, key SnapshotKey) ([]SnapshotView, error) {
	if !validKey(workspace, key) {
		return nil, ErrInvalid
	}
	s, _, err := r.enter(workspace, false)
	if err != nil {
		return nil, err
	}
	defer s.mu.Unlock()
	out := []SnapshotView{}
	for _, snap := range s.snapshots[key] {
		out = append(out, snap.copyView())
	}
	return out, nil
}

func (r *Registry) PayerMonth(workspace string, key SnapshotKey) (PayerMonthView, error) {
	if !validKey(workspace, key) {
		return PayerMonthView{}, ErrInvalid
	}
	s, _, err := r.enter(workspace, false)
	if err != nil {
		return PayerMonthView{}, err
	}
	defer s.mu.Unlock()
	if !s.knownPayer(key.Provider, key.Payer) {
		return PayerMonthView{}, ErrNotFound
	}
	view := PayerMonthView{SnapshotKey: key, Commitments: []PayerMonthCommitment{}}
	for _, id := range s.payerMonth(key.Provider, key.Payer, key.Month) {
		m := s.memberOf(s.commitments[id], key)
		row := PayerMonthCommitment{ID: id, Current: m.current, Payers: m.payers, VersionChanged: m.versionChanged}
		if m.top != nil {
			row.Revision, row.Digest = m.top.number, m.top.digest
		}
		if m.assigned != nil {
			row.AssignedTo = m.assigned.d.AssignTo
		}
		view.Commitments = append(view.Commitments, row)
	}
	return view, nil
}

func (r *Registry) RecoveryBalances(workspace, id string, allocations ...Allocation) (RecoveryBalancesView, error) {
	if !validID(workspace) || !validID(id) {
		return RecoveryBalancesView{}, ErrInvalid
	}
	s, _, err := r.enter(workspace, false)
	if err != nil {
		return RecoveryBalancesView{}, err
	}
	defer s.mu.Unlock()
	st, err := s.find(id)
	if err != nil {
		return RecoveryBalancesView{}, err
	}
	supplied := map[string]bool{}
	for _, a := range allocations {
		if !a.made || a.view.Commitment != id {
			return RecoveryBalancesView{}, ErrInvalid
		}
		if !s.releasedAllocation(a) {
			return RecoveryBalancesView{}, ErrConflict
		}
		supplied[a.view.Month] = true
	}
	customers, err := r.ledger(st).balances(allocations...)
	if err != nil {
		return RecoveryBalancesView{}, err
	}
	complete := true
	for month := range st.periods {
		if s.settled(st, month) != nil && !supplied[month] {
			complete = false
		}
	}
	return RecoveryBalancesView{Commitment: id, Complete: complete, Customers: customers}, nil
}

func (s *space) releasedAllocation(a Allocation) bool {
	for _, snap := range s.released {
		for _, held := range snap.view.allocations {
			if held.view.Digest == a.view.Digest {
				return true
			}
		}
	}
	return false
}
