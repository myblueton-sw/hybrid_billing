package formula

import "time"

const day = 24 * time.Hour

func (r *Registry) validApproval(approval Approval) bool {
	if !validID(approval.Request) || !validDigest(approval.RequestDigest) || !validID(approval.Policy) || !validID(approval.Requester) ||
		!validDigest(approval.Subject) || len(approval.Approvers) == 0 || len(approval.Approvers) > maxApprovers {
		return false
	}
	seen := map[string]bool{}
	for _, approver := range approval.Approvers {
		if !validID(approver) || seen[approver] {
			return false
		}
		seen[approver] = true
	}
	value, err := amount(r.profile, approval.Amount)
	return err == nil && value.Sign() > 0
}

func sameApproval(left, right Approval) bool {
	if len(left.Approvers) != len(right.Approvers) {
		return false
	}
	for index := range left.Approvers {
		if left.Approvers[index] != right.Approvers[index] {
			return false
		}
	}
	return left.Request == right.Request && left.RequestDigest == right.RequestDigest && left.Policy == right.Policy &&
		left.Requester == right.Requester && left.Subject == right.Subject && left.Amount == right.Amount
}

func (r *Registry) RecordApproval(workspace, set string, number int, approval Approval) (RevisionView, error) {
	if !validID(workspace) || !validID(set) || !validRevision(number) || !r.validApproval(approval) {
		return RevisionView{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	f, rev, ok := r.find(workspace, set, number)
	if !ok {
		return RevisionView{}, ErrNotFound
	}
	if rev.impact != nil && rev.impact.Approval != nil {
		if !sameApproval(*rev.impact.Approval, approval) {
			return RevisionView{}, ErrConflict
		}
		return f.view(set, rev), nil
	}
	if rev.state != StateImpactRecorded {
		return RevisionView{}, ErrRejected
	}
	impact := rev.impact.Impact
	if impact.Epoch != f.epoch || impact.Coverage != CoverageFull || impact.WithoutValue != 0 || impact.Failed != 0 ||
		approval.Subject != rev.impact.Subject || approval.Requester != impact.Requester {
		return RevisionView{}, ErrRejected
	}
	for _, approver := range approval.Approvers {
		if approver == rev.author || approver == approval.Requester {
			return RevisionView{}, ErrRejected
		}
	}
	if err := r.note(Op{Format: OpFormat, Kind: OpApproval, At: now, Workspace: workspace, Set: set, Revision: number, Sequence: f.sequence + 1,
		Approval: approvalRecord(approval)}); err != nil {
		return RevisionView{}, err
	}
	approval.Approvers = append([]string{}, approval.Approvers...)
	approval.At = now
	rev.impact.Approval = &approval
	rev.state = StateApprovalRecorded
	f.sequence++
	return f.view(set, rev), nil
}

func (r *Registry) ResetApproval(workspace, set string, number int, actor string) (RevisionView, error) {
	if !validID(workspace) || !validID(set) || !validRevision(number) || !validID(actor) {
		return RevisionView{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	f, rev, ok := r.find(workspace, set, number)
	if !ok {
		return RevisionView{}, ErrNotFound
	}
	if rev.state != StateApprovalRecorded || rev.impact.Impact.Epoch != f.epoch {
		return RevisionView{}, ErrRejected
	}
	if len(rev.history) >= r.limits.History {
		return RevisionView{}, ErrLimit
	}
	if err := r.note(Op{Format: OpFormat, Kind: OpApprovalReset, At: now, Workspace: workspace, Set: set, Revision: number, Sequence: f.sequence + 1, Actor: actor}); err != nil {
		return RevisionView{}, err
	}
	moved := copyRecord(*rev.impact)
	moved.ResetBy, moved.ResetAt = actor, now
	rev.retire(moved)
	rev.impact.Approval = nil
	rev.state = StateImpactRecorded
	f.sequence++
	return f.view(set, rev), nil
}

func effectiveDay(effective, now time.Time) bool {
	today := now.UTC().Truncate(day)
	return effective.Location() == time.UTC && effective.Equal(effective.Truncate(day)) &&
		!effective.Before(today) && !effective.After(today.AddDate(0, 0, maxAheadDays))
}

func (r *Registry) Activate(workspace, set string, number int, actor string, effective time.Time) (RevisionView, error) {
	return r.ActivateAfter(workspace, set, number, actor, effective, nil)
}

func (r *Registry) ActivateAfter(workspace, set string, number int, actor string, effective time.Time, before func() error) (RevisionView, error) {
	if !validID(workspace) || !validID(set) || !validRevision(number) || !validID(actor) {
		return RevisionView{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	f, rev, ok := r.find(workspace, set, number)
	if !ok {
		return RevisionView{}, ErrNotFound
	}
	if rev.state == StateActive {
		if rev.activatedBy != actor || !rev.effective.Equal(effective) {
			return RevisionView{}, ErrConflict
		}
		return f.view(set, rev), nil
	}
	if !effectiveDay(effective, now) {
		return RevisionView{}, ErrInvalid
	}
	if rev.state != StateApprovalRecorded || rev.impact.Impact.Epoch != f.epoch || actor == rev.author {
		return RevisionView{}, ErrRejected
	}
	if before != nil && !r.replaying {
		if err := before(); err != nil {
			return RevisionView{}, err
		}
	}
	if err := r.note(Op{Format: OpFormat, Kind: OpActivate, At: now, Workspace: workspace, Set: set, Revision: number, Sequence: f.sequence + 1, Actor: actor,
		Effective: effective.Format(dayLayout)}); err != nil {
		return RevisionView{}, err
	}
	if previous, ok := f.revisions[f.active]; ok {
		previous.state, previous.supersededAt = StateSuperseded, now
	}
	rev.state, rev.activatedAt, rev.activatedBy, rev.effective = StateActive, now, actor, effective
	f.active = number
	f.epoch++
	f.sequence++
	return f.view(set, rev), nil
}

func (r *Registry) Withdraw(workspace, set string, number int, actor, reason string) (RevisionView, error) {
	if !validID(workspace) || !validID(set) || !validRevision(number) || !validID(actor) || !withdrawals[reason] {
		return RevisionView{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	f, rev, ok := r.find(workspace, set, number)
	if !ok {
		return RevisionView{}, ErrNotFound
	}
	if rev.state == StateWithdrawn {
		if rev.withdrawal != reason || rev.withdrawnBy != actor {
			return RevisionView{}, ErrConflict
		}
		return f.view(set, rev), nil
	}
	if err := r.note(Op{Format: OpFormat, Kind: OpWithdraw, At: now, Workspace: workspace, Set: set, Revision: number, Sequence: f.sequence + 1, Actor: actor,
		Reason: reason, WasActive: rev.state == StateActive}); err != nil {
		return RevisionView{}, err
	}
	if rev.state == StateActive {
		f.active = 0
		f.epoch++
	}
	rev.state, rev.withdrawal, rev.withdrawnAt, rev.withdrawnBy = StateWithdrawn, reason, now, actor
	f.sequence++
	return f.view(set, rev), nil
}
