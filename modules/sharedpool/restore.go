package sharedpool

import (
	"errors"
	"fmt"
	"reflect"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

func (r *Registry) Restore(ops []Op, recorder Recorder) error {
	if r == nil || recorder == nil || reflect.ValueOf(recorder).Kind() == reflect.Pointer && reflect.ValueOf(recorder).IsNil() {
		return ErrInvalid
	}
	r.mu.Lock()
	if !r.built || r.failed || r.recorder != nil || len(r.workspaces) > 0 || !r.now.IsZero() {
		r.mu.Unlock()
		return ErrConflict
	}
	r.replaying = true
	r.mu.Unlock()
	for index, op := range ops {
		if err := r.replay(op); err != nil {
			return r.halt(fmt.Errorf("%w: record %d (%s) does not replay: %v", ErrConfig, index+1, op.Kind, err))
		}
	}
	r.mu.Lock()
	r.replaying = false
	err := r.audit()
	r.mu.Unlock()
	if err != nil {
		return r.halt(fmt.Errorf("%w: %v", ErrConfig, err))
	}
	r.mu.Lock()
	r.recorder = recorder
	r.mu.Unlock()
	return nil
}

func (r *Registry) halt(err error) error {
	r.mu.Lock()
	r.replaying, r.failed, r.pending = false, true, nil
	r.mu.Unlock()
	return err
}

func (r *Registry) replay(op Op) error {
	r.mu.Lock()
	if op.At.IsZero() {
		r.mu.Unlock()
		return errors.New("the record has no time")
	}
	copied := op
	r.replayAt, r.pending = op.At.Round(0).UTC(), &copied
	r.mu.Unlock()
	err := r.dispatch(op)
	r.mu.Lock()
	unused := r.pending != nil
	r.pending = nil
	r.mu.Unlock()
	switch {
	case err != nil:
		return err
	case unused:
		return errors.New("the record is refused or changes nothing")
	}
	return nil
}

func (r *Registry) dispatch(op Op) error {
	var err error
	switch op.Kind {
	case OpOpen:
		if op.Spec == nil {
			return ErrInvalid
		}
		err = r.OpenPool(*op.Spec, op.Actor)
	case OpApproveVersion:
		err = r.ApproveVersion(op.Workspace, op.Pool, op.Number, op.Actor)
	case OpStart:
		if op.RunSpec == nil {
			return ErrInvalid
		}
		_, err = r.StartRun(op.Workspace, op.Pool, op.Number, *op.RunSpec, op.Actor)
	case OpStage:
		_, err = r.StageFrom(op.Workspace, op.Pool, op.Number, op.Run, op.Step, op.Position, op.Weights, op.Source, op.Actor)
	case OpSeal:
		_, err = r.Seal(op.Workspace, op.Pool, op.Number, op.Run, op.Actor)
	case OpSettleProposal:
		if op.Settlement == nil {
			return ErrInvalid
		}
		_, err = r.ProposeSettle(op.Workspace, op.Pool, op.Number, op.Run, *op.Settlement, op.Actor)
	case OpSettleApproval:
		_, err = r.ApproveSettle(op.Workspace, op.Pool, op.Number, op.Run, op.Actor)
	case OpReview:
		_, err = r.Review(op.Workspace, op.Pool, op.Number, op.Run, op.Actor)
	case OpPublish:
		if op.Approval == nil {
			return ErrInvalid
		}
		_, err = r.Publish(op.Workspace, op.Pool, op.Number, op.Run, *op.Approval)
	case OpWithdraw:
		err = r.Withdraw(op.Workspace, op.Pool, op.Number, op.Run, op.Reason, op.Actor)
	case OpUse:
		if op.Consumer == nil {
			return ErrInvalid
		}
		targets := op.Targets
		if op.Consumer.Kind == PoolBalance {
			targets = nil
		}
		_, err = r.UseShares(op.Workspace, op.Pool, RunRef{Version: op.Number, Run: op.Run}, targets, *op.Consumer, false, op.Actor)
	case OpRelease:
		if op.Consumer == nil {
			return ErrInvalid
		}
		_, err = r.ReleaseShares(op.Workspace, *op.Consumer, op.Actor)
	case OpReleaseProposal, OpReleaseApproval:
		if op.Consumer == nil || op.Stranded == nil {
			return ErrInvalid
		}
		if op.Kind == OpReleaseProposal {
			err = r.ProposeRelease(op.Workspace, *op.Consumer, *op.Stranded, op.Actor)
		} else {
			_, err = r.ApproveRelease(op.Workspace, *op.Consumer, *op.Stranded, op.Actor)
		}
	case OpReleaseCancel:
		if op.Consumer == nil {
			return ErrInvalid
		}
		err = r.CancelRelease(op.Workspace, *op.Consumer, op.Actor)
	default:
		return errors.New("the record kind is not known")
	}
	return err
}

func (r *Registry) audit() error {
	if err := r.auditUses(); err != nil {
		return err
	}
	for workspaceID, pools := range r.workspaces {
		for name, home := range pools {
			if err := r.auditPool(workspaceID, name, home); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *Registry) auditPool(workspaceID, name string, home *pool) error {
	where := workspaceID + "/" + name
	named := map[*run]int{}
	for _, made := range home.versions {
		if made.approver != "" && made.approver == made.opener {
			return fmt.Errorf("%s: version %d approved by its opener", where, made.spec.Version)
		}
		for _, step := range made.steps {
			if made.classified() != validDigest(step.spec.Digest) || made.classified() != (step.spec.Lines > 0) {
				return fmt.Errorf("%s: version %d has a classified step without its line digest, or a digest without classification", where, made.spec.Version)
			}
		}
		for _, held := range made.runs {
			if supersedes := held.approval.Supersedes; supersedes != (RunRef{}) {
				if replaced := r.lookup(workspaceID, name, supersedes.Version, supersedes.Run); replaced != nil && replaced.home.spec.PeriodStart.Equal(made.spec.PeriodStart) && replaced.home.spec.PeriodEnd.Equal(made.spec.PeriodEnd) {
					named[replaced]++
				}
			}
		}
	}
	for index, held := range home.charged {
		for _, other := range home.charged[:index] {
			a, b := held.home.spec, other.home.spec
			if a.PeriodStart.Before(b.PeriodEnd) && b.PeriodStart.Before(a.PeriodEnd) {
				return fmt.Errorf("%s: chargeback runs %s and %s overlap", where, held.spec.ID, other.spec.ID)
			}
		}
	}
	for number, made := range home.versions {
		for id, held := range made.runs {
			if err := r.auditRun(home, held, named[held]); err != nil {
				return fmt.Errorf("%s: run %d/%s: %v", where, number, id, err)
			}
		}
	}
	return nil
}

func (r *Registry) auditRun(home *pool, held *run, named int) error {
	charged := false
	for _, other := range home.charged {
		charged = charged || other == held
	}
	if charged != (held.state == Published && held.spec.Purpose == Chargeback) {
		return errors.New("the published chargeback list disagrees with the run")
	}
	if (held.reason == Superseded) != (named == 1) || named > 1 {
		return fmt.Errorf("withdrawn as %q and named by %d supersedes", held.reason, named)
	}
	weights := 0
	for _, part := range held.chunks {
		weights += len(part.weights)
		if held.home.classified() != validDigest(part.source) {
			return errors.New("a staged chunk lacks its source digest, or carries one for a version that is not classified")
		}
	}
	if weights != len(held.targets) {
		return errors.New("a target is staged twice in a step")
	}
	if held.judged && len(held.chunks) != held.spec.total() {
		return errors.New("the staged chunks differ from the declared count")
	}
	if held.review != nil && (held.review.Run != held.spec.ID || held.review.Digest != held.digest || held.involves(held.review.Reviewer)) {
		return errors.New("the review cites another digest or a person who prepared the run")
	}
	if held.published && held.spec.Purpose == Chargeback && held.involves(held.approval.Approver) {
		return errors.New("the chargeback is published by a person who prepared the run")
	}
	for _, settled := range held.order {
		if settled.Approver == "" || settled.Approver == settled.Proposer {
			return errors.New("a settlement approved by its proposer")
		}
	}
	if held.state == Sealed || held.published {
		return r.totalled(held)
	}
	return nil
}

func (r *Registry) totalled(held *run) error {
	amounts := make([]decimal.Decimal, len(held.shares))
	for index, share := range held.shares {
		amount, formed := r.number(share.Amount)
		if !formed {
			return errors.New("a stored share amount does not parse")
		}
		amounts[index] = amount
	}
	totals, fine := r.totals(held.shares, amounts, held.byBearer)
	if !fine || len(totals) != len(held.totals) {
		return errors.New("I7: the totals or bearer sums differ from the stored shares")
	}
	for index, total := range totals {
		if total != held.totals[index] {
			return errors.New("I7: a target total differs from its step shares")
		}
	}
	return nil
}
