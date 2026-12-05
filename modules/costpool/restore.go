package costpool

import (
	"errors"
	"fmt"
	"time"
)

func (r *Registry) Restore(ops []Op, recorder Recorder) error {
	if r == nil || nilValue(recorder) {
		return ErrInvalid
	}
	r.mu.Lock()
	if !r.built || r.failed || r.recorder != nil || len(r.workspaces) > 0 || len(r.register) > 0 || len(r.uses) > 0 || !r.now.IsZero() {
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
	at := op.At.Round(0).UTC()
	if at.IsZero() || op.At.Location() != time.UTC || at.Before(r.now) {
		r.mu.Unlock()
		return errors.New("the record has no time, a time that is not UTC, or an earlier time")
	}
	copied := op
	r.replayAt, r.pending = at, &copied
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
		_, err = r.Open(*op.Spec, op.Actor)
	case OpAsset:
		_, err = r.PutAsset(op.Workspace, op.Pool, op.Number, Asset{ID: op.Asset}, op.Actor)
	case OpComponent:
		if op.Component == nil {
			return ErrInvalid
		}
		_, err = r.PutComponent(op.Workspace, op.Pool, op.Number, *op.Component, op.Actor)
	case OpBasis:
		if op.Basis == nil {
			return ErrInvalid
		}
		_, err = r.SetBasis(op.Workspace, op.Pool, op.Number, *op.Basis, op.Actor)
	case OpMeasuredBasis:
		if op.Measured == nil {
			return ErrInvalid
		}
		_, err = r.SetMeasuredBasis(op.Workspace, op.Pool, op.Number, *op.Measured, op.Actor)
	case OpApproval:
		if op.Approval == nil {
			return ErrInvalid
		}
		_, err = r.RecordApproval(op.Workspace, op.Pool, op.Number, *op.Approval)
	case OpWithdraw:
		err = r.Withdraw(op.Workspace, op.Pool, op.Number, op.Reason, op.Actor)
	case OpRegister:
		if op.Record == nil {
			return ErrInvalid
		}
		_, err = r.RegisterAsset(op.Workspace, *op.Record, op.Actor)
	case OpAssetApproval:
		_, err = r.ApproveAsset(op.Workspace, op.Asset, op.Number, op.Actor)
	case OpUse:
		if op.Consumer == nil {
			return ErrInvalid
		}
		_, err = r.UseShares(op.Workspace, op.Pool, op.Number, op.Targets, *op.Consumer, op.Actor)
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
