package sharedpool

func (r *Registry) ApproveVersion(workspaceID, name string, number int, actor string) error {
	defer r.leave()
	if !r.enter() || !validID(actor) || !validID(workspaceID) || !validID(name) || number < 1 {
		return ErrInvalid
	}
	home := r.find(workspaceID, name, number)
	if home == nil {
		return ErrNotFound
	}
	if home.approver != "" {
		if home.approver != actor {
			return ErrConflict
		}
		return nil
	}
	if actor == home.opener {
		return ErrSelfApproval
	}
	if len(home.steps) > 0 {
		return ErrPrerequisiteFailed
	}
	if err := r.note(Op{Kind: OpApproveVersion, Workspace: workspaceID, Actor: actor, Pool: name, Number: number}); err != nil {
		return err
	}
	home.approver = actor
	home.home.sequence++
	return nil
}

func (home *version) bearerOf(kind StepKind) (Bearer, bool) {
	for _, step := range home.bases() {
		if step.spec.Kind == kind {
			return step.spec.ResidualBearer, true
		}
	}
	return "", false
}

func (r *Registry) ProposeSettle(workspaceID, name string, number int, id string, settlement Settlement, actor string) (State, error) {
	defer r.leave()
	if !r.enter() || !validID(actor) || !validID(workspaceID) || !validID(name) || number < 1 || !validID(id) || !validID(settlement.Reference) || !settlement.Bearer.residual() || (settlement.Step != "" && settlement.Step.rank() == 0) {
		return "", ErrInvalid
	}
	held := r.lookup(workspaceID, name, number, id)
	if held == nil {
		return "", ErrNotFound
	}
	proposed := Alternative{Settlement: settlement, Proposer: actor}
	if held.pending != nil {
		if *held.pending != proposed {
			return "", ErrConflict
		}
		return held.state, nil
	}
	if held.state != Held || held.hold != ZeroDenominator || held.holdStep != settlement.Step {
		return "", ErrRejected
	}
	if bearer, _ := held.home.bearerOf(settlement.Step); settlement.Deviation != (settlement.Bearer != bearer) {
		return "", ErrRejected
	}
	if err := r.note(Op{Kind: OpSettleProposal, Workspace: workspaceID, Actor: actor, Pool: name, Number: number, Run: id, Settlement: &settlement}); err != nil {
		return "", err
	}
	held.pending = &proposed
	held.touch(r)
	return held.state, nil
}

func (r *Registry) ApproveSettle(workspaceID, name string, number int, id string, actor string) (State, error) {
	defer r.leave()
	if !r.enter() || !validID(actor) || !validID(workspaceID) || !validID(name) || number < 1 || !validID(id) {
		return "", ErrInvalid
	}
	held := r.lookup(workspaceID, name, number, id)
	if held == nil {
		return "", ErrNotFound
	}
	if held.pending == nil {
		if last := len(held.order) - 1; last >= 0 && held.order[last].Approver == actor {
			return held.state, nil
		}
		return "", ErrRejected
	}
	if actor == held.pending.Proposer {
		return "", ErrSelfApproval
	}
	approved := *held.pending
	approved.Approver = actor
	trial := *held
	trial.settled = map[StepKind]Alternative{approved.Step: approved}
	for step, settled := range held.settled {
		if step != approved.Step {
			trial.settled[step] = settled
		}
	}
	trial.pending = nil
	state, err := r.trial(&trial)
	if err != nil {
		return "", err
	}
	if err := r.note(Op{Kind: OpSettleApproval, Workspace: workspaceID, Actor: actor, Pool: name, Number: number, Run: id, State: state, Digest: trial.digest}); err != nil {
		return "", err
	}
	trial.order = append(append([]Alternative(nil), held.order...), approved)
	r.adopt(held, &trial)
	return state, nil
}

func (r *Registry) Review(workspaceID, name string, number int, id string, actor string) (string, error) {
	defer r.leave()
	if !r.enter() || !validID(actor) || !validID(workspaceID) || !validID(name) || number < 1 || !validID(id) {
		return "", ErrInvalid
	}
	held := r.lookup(workspaceID, name, number, id)
	if held == nil {
		return "", ErrNotFound
	}
	if held.state != Sealed || held.spec.Purpose != Chargeback {
		return "", ErrRejected
	}
	if held.involves(actor) {
		return "", ErrSelfApproval
	}
	made := Review{Run: held.spec.ID, Digest: held.digest, Reviewer: actor}
	if held.review == nil || *held.review != made {
		if err := r.note(Op{Kind: OpReview, Workspace: workspaceID, Actor: actor, Pool: name, Number: number, Run: id, Digest: held.digest}); err != nil {
			return "", err
		}
		held.review = &made
		held.touch(r)
	}
	return held.digest, nil
}

func (r *Registry) Publish(workspaceID, name string, number int, id string, approval Approval) (State, error) {
	defer r.leave()
	named := approval.Supersedes != RunRef{}
	if !r.enter() || !validID(approval.Approver) || (approval.Digest != "" && !validID(approval.Digest)) || named && (approval.Supersedes.Version < 1 || !validID(approval.Supersedes.Run)) || !validID(workspaceID) || !validID(name) || number < 1 || !validID(id) {
		return "", ErrInvalid
	}
	held := r.lookup(workspaceID, name, number, id)
	if held == nil {
		return "", ErrNotFound
	}
	if held.published {
		if held.approval != approval {
			return "", ErrConflict
		}
		return held.state, nil
	}
	charged := held.spec.Purpose == Chargeback
	if held.state != Sealed || !charged && (approval.Digest != "" || named) {
		return "", ErrRejected
	}
	if !held.home.serves(held.spec.Purpose) {
		return "", ErrPrerequisiteFailed
	}
	home := held.home.home
	var replaced *run
	if charged {
		if held.involves(approval.Approver) {
			return "", ErrSelfApproval
		}
		if held.review == nil {
			return "", ErrRunUnreviewed
		}
		if held.review.Run != held.spec.ID || held.review.Digest != approval.Digest || held.review.Digest != held.digest {
			return "", ErrReviewStale
		}
		from, to := held.home.spec.PeriodStart, held.home.spec.PeriodEnd
		for _, other := range home.charged {
			span := other.home.spec
			if !from.Before(span.PeriodEnd) || !span.PeriodStart.Before(to) {
				continue
			}
			if !named || other.home.spec.Version != approval.Supersedes.Version || other.spec.ID != approval.Supersedes.Run || !span.PeriodStart.Equal(from) || !span.PeriodEnd.Equal(to) {
				return "", ErrChargebackOverlap
			}
			replaced = other
		}
		if named && replaced == nil {
			return "", ErrRejected
		}
		if replaced != nil && replaced.active > 0 {
			return "", ErrShareInUse
		}
	}
	if err := r.note(Op{Kind: OpPublish, Workspace: workspaceID, Actor: approval.Approver, Pool: name, Number: number, Run: id, Approval: &approval}); err != nil {
		return "", err
	}
	if replaced != nil {
		home.uncharge(replaced)
		replaced.state, replaced.reason, replaced.withdrawer, replaced.supersededBy = Withdrawn, Superseded, approval.Approver, RunRef{Version: held.home.spec.Version, Run: held.spec.ID}
		replaced.touch(r)
	}
	if charged {
		home.charged = append(home.charged, held)
	}
	held.state, held.published, held.approval = Published, true, approval
	held.touch(r)
	return Published, nil
}

func (held *run) involves(actor string) bool {
	if actor == held.home.opener || actor == held.starter || held.writers[actor] {
		return true
	}
	for _, settled := range held.order {
		if settled.Proposer == actor {
			return true
		}
	}
	return false
}

func (home *pool) uncharge(held *run) {
	for index, other := range home.charged {
		if other == held {
			home.charged = append(home.charged[:index], home.charged[index+1:]...)
			return
		}
	}
}

func (r *Registry) Withdraw(workspaceID, name string, number int, id string, reason WithdrawReason, actor string) error {
	defer r.leave()
	if !r.enter() || !validID(actor) || !validID(workspaceID) || !validID(name) || number < 1 || !validID(id) || (reason != EnteredInError && reason != ByOperator) {
		return ErrInvalid
	}
	held := r.lookup(workspaceID, name, number, id)
	if held == nil {
		return ErrNotFound
	}
	if held.state == Withdrawn {
		if held.reason != reason {
			return ErrConflict
		}
		return nil
	}
	if held.active > 0 {
		return ErrShareInUse
	}
	if err := r.note(Op{Kind: OpWithdraw, Workspace: workspaceID, Actor: actor, Pool: name, Number: number, Run: id, Reason: reason}); err != nil {
		return err
	}
	held.home.home.uncharge(held)
	held.state, held.reason, held.withdrawer = Withdrawn, reason, actor
	held.touch(r)
	return nil
}
