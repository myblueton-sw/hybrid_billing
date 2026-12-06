package claims

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

var (
	ErrJournal     = errors.New("the claims journal failed, so the registry takes no more writes")
	ErrNotRecorded = errors.New("the recorder refused the write before recording it")
	ErrConfig      = errors.New("the claims journal does not replay under these limits or breaks a stored invariant")
)

const (
	OpEligibility           = "eligibility"
	OpEligibilityApproval   = "eligibility_approval"
	OpEligibilityWithdrawal = "eligibility_withdrawal"
	OpBatch                 = "batch"
	OpHold                  = "hold"
	OpConfirm               = "confirm"
	OpConfirmPinned         = "confirm_pinned"
	OpRelease               = "release"
	OpReversal              = "reversal"
	OpReversalApproval      = "reversal_approval"
	OpReversalCancel        = "reversal_cancel"
	OpExternal              = "external"
	OpExternalApproval      = "external_approval"
	OpConflict              = "conflict"
	OpConflictResolve       = "conflict_resolve"
	OpConflictApproval      = "conflict_approval"
	OpDismissal             = "dismissal"
	OpDismissalApproval     = "dismissal_approval"
)

type Op struct {
	Kind         string        `json:"kind"`
	At           time.Time     `json:"at"`
	Workspace    string        `json:"workspace"`
	Actor        string        `json:"actor"`
	Contract     string        `json:"contract,omitzero"`
	Number       int           `json:"number,omitzero"`
	Revision     *Revision     `json:"revision,omitzero"`
	Applications []Application `json:"applications,omitzero"`
	Application  *Application  `json:"application,omitzero"`
	Reference    string        `json:"reference,omitzero"`
	Term         *Term         `json:"term,omitzero"`
	IDs          []string      `json:"ids,omitzero"`
	ID           string        `json:"id,omitzero"`
	Reversal     *Reversal     `json:"reversal,omitzero"`
	Candidate    string        `json:"candidate,omitzero"`
	Reason       string        `json:"reason,omitzero"`
	Source       string        `json:"source,omitzero"`
	Other        string        `json:"other,omitzero"`
}

type Recorder interface {
	Record(op Op) error
}

func DecodeOp(body []byte) (Op, error) {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	var op Op
	if err := decoder.Decode(&op); err != nil || decoder.More() {
		return Op{}, ErrInvalid
	}
	return op, nil
}

func sameOp(a, b Op) bool {
	left, errLeft := json.Marshal(a)
	right, errRight := json.Marshal(b)
	return errLeft == nil && errRight == nil && bytes.Equal(left, right)
}

func (r *Registry) note(op Op) error {
	if r.replaying {
		expected := r.pending
		r.pending = nil
		if expected == nil || !sameOp(*expected, op) {
			r.mismatch = true
			return ErrJournal
		}
		return nil
	}
	if r.failed {
		return ErrJournal
	}
	if r.recorder == nil {
		return nil
	}
	if err := r.recorder.Record(op); err != nil {
		if errors.Is(err, ErrNotRecorded) {
			return err
		}
		r.failed = true
		return ErrJournal
	}
	return nil
}

func (r *Registry) Failed() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.failed
}

func (r *Registry) Restore(ops []Op, recorder Recorder) error {
	if recorder == nil {
		return ErrInvalid
	}
	r.mu.Lock()
	if r.restored || r.failed || r.recorder != nil || len(r.workspaces) > 0 || !r.now.IsZero() {
		r.mu.Unlock()
		return ErrConflict
	}
	r.restored, r.replaying = true, true
	r.mu.Unlock()
	for index, op := range ops {
		if err := r.replay(op); err != nil {
			return r.halt(fmt.Errorf("%w: record %d (%s) does not replay: %v", ErrConfig, index+1, op.Kind, err))
		}
	}
	r.mu.Lock()
	r.replaying = false
	err := r.verify()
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
	if at.IsZero() || op.At.Location() != time.UTC || !at.Equal(op.At) || at.Before(r.now) {
		r.mu.Unlock()
		return errors.New("the record has no time, a time that is not UTC, or an earlier time")
	}
	copied := op
	r.replayAt, r.pending, r.mismatch = at, &copied, false
	r.mu.Unlock()
	err := r.dispatch(op)
	r.mu.Lock()
	unused, mismatch := r.pending != nil, r.mismatch
	r.pending = nil
	r.mu.Unlock()
	switch {
	case mismatch:
		return errors.New("the write differs from the record")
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
	case OpEligibility:
		if op.Revision == nil {
			return ErrInvalid
		}
		_, err = r.RecordEligibility(op.Workspace, op.Contract, op.Number, *op.Revision, op.Actor)
	case OpEligibilityApproval:
		_, err = r.ApproveEligibility(op.Workspace, op.Contract, op.Number, op.Actor)
	case OpEligibilityWithdrawal:
		_, err = r.WithdrawEligibility(op.Workspace, op.Contract, op.Number, op.Actor)
	case OpBatch:
		_, _, err = r.ReserveBatch(op.Workspace, op.Applications, op.Actor)
	case OpHold:
		_, err = r.Check(op.Workspace, op.Applications, op.Actor, true)
	case OpConfirm:
		_, _, err = r.Confirm(op.Workspace, op.IDs, op.Actor)
	case OpConfirmPinned:
		_, _, err = r.ConfirmPinned(op.Workspace, op.IDs, op.Actor)
	case OpRelease:
		_, err = r.Release(op.Workspace, op.ID, op.Actor)
	case OpReversal:
		if op.Reversal == nil {
			return ErrInvalid
		}
		_, err = r.Reverse(op.Workspace, *op.Reversal, op.Actor)
	case OpReversalApproval:
		_, err = r.ApproveReversal(op.Workspace, op.ID, op.Actor)
	case OpReversalCancel:
		_, err = r.CancelReversal(op.Workspace, op.ID, op.Actor)
	case OpExternal:
		if op.Application == nil {
			return ErrInvalid
		}
		term := Term{}
		if op.Term != nil {
			term = *op.Term
		}
		_, err = r.RecordExternal(op.Workspace, *op.Application, op.Reference, term, op.Actor)
	case OpExternalApproval:
		_, err = r.ApproveExternal(op.Workspace, op.ID, op.Actor)
	case OpConflict:
		_, err = r.RecordConflict(op.Workspace, op.Candidate, op.IDs, op.Reason, op.Actor)
	case OpConflictResolve:
		_, err = r.ResolveConflict(op.Workspace, op.Candidate, op.Actor)
	case OpConflictApproval:
		_, err = r.ApproveResolution(op.Workspace, op.Candidate, op.Actor)
	case OpDismissal:
		_, err = r.DismissRestatement(op.Workspace, op.Source, op.Other, op.Actor)
	case OpDismissalApproval:
		_, err = r.ApproveDismissal(op.Workspace, op.Source, op.Other, op.Actor)
	default:
		return errors.New("the record kind is not known")
	}
	return err
}

func termOp(term Term) *Term {
	if term == (Term{}) {
		return nil
	}
	return &term
}
