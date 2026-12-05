package pricingpolicy

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

var (
	ErrJournal     = errors.New("the pricing journal failed, so the registry takes no more writes")
	ErrNotRecorded = errors.New("the recorder refused the write before recording it")
	ErrConfig      = errors.New("the pricing journal does not replay under these limits or breaks a stored invariant")
)

const (
	OpPropose = "propose"
	OpDraft   = "draft"
	OpApprove = "approve"
	OpRevoke  = "revoke"
	OpLink    = "link"
)

type Op struct {
	Kind         string    `json:"kind"`
	At           time.Time `json:"at"`
	Workspace    string    `json:"workspace"`
	Actor        string    `json:"actor"`
	ID           string    `json:"id,omitzero"`
	Reason       string    `json:"reason,omitzero"`
	Spec         *Spec     `json:"spec,omitzero"`
	Draft        *Draft    `json:"draft,omitzero"`
	Target       *Target   `json:"target,omitzero"`
	Digest       string    `json:"digest,omitzero"`
	Predecessor  *Ref      `json:"predecessor,omitzero"`
	Until        time.Time `json:"until,omitzero"`
	SupersededBy *Ref      `json:"superseded_by,omitzero"`
	Scope        *Scope    `json:"scope,omitzero"`
	Run          *Run      `json:"run,omitzero"`
	Live         bool      `json:"live,omitzero"`
	Binding      *Ref      `json:"binding,omitzero"`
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

func (r *Registry) closed() error {
	if r.failed && !r.replaying {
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
	if nilPort(recorder) {
		return ErrInvalid
	}
	r.mu.Lock()
	if r.restored || len(r.records) > 0 {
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
	copied := op
	r.replayAt, r.pending, r.mismatch = op.At, &copied, false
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
	case OpPropose:
		if op.Spec == nil {
			return ErrInvalid
		}
		_, err = r.Propose(op.ID, op.Actor, op.Reason, *op.Spec)
	case OpDraft:
		if op.Draft == nil {
			return ErrInvalid
		}
		_, err = r.ProposeDraft(op.ID, op.Actor, op.Reason, *op.Draft)
	case OpApprove:
		_, err = r.Approve(op.Workspace, op.ID, op.Digest, op.Actor, op.Reason)
	case OpRevoke:
		_, err = r.Revoke(op.Workspace, op.ID, op.Digest, op.Actor, op.Reason)
	case OpLink:
		if op.Scope == nil || op.Run == nil {
			return ErrInvalid
		}
		_, err = r.RecordLink(*op.Scope, op.Actor, *op.Run, op.Live)
	default:
		return errors.New("the record kind is not known")
	}
	return err
}

func (r *Registry) allowed(scope Scope, actor, action string) error {
	if r.replaying {
		return nil
	}
	return r.authority.Check(scope, actor, action)
}

func (r *Registry) target(scope Scope, from, to time.Time) (Target, error) {
	if !r.replaying {
		return r.targets.Current(scope, from, to)
	}
	if r.pending == nil || r.pending.Target == nil {
		return Target{}, ErrConflict
	}
	return *r.pending.Target, nil
}

func (r *Registry) compiled(s Spec) error {
	if !r.replaying {
		return compile(s, r.formulas)
	}
	for _, rule := range s.Policy.Rules {
		if rule.Formula != nil {
			return nil
		}
	}
	return compile(s, nil)
}

func (r *Registry) starts(scope Scope, day time.Time) (bool, error) {
	if r.replaying {
		return true, nil
	}
	if r.cycles == nil {
		return false, ErrRejected
	}
	return r.cycles.Starts(scope, day)
}

func (r *Registry) period(scope Scope, from, to time.Time) (bool, error) {
	if r.replaying {
		return true, nil
	}
	if r.cycles == nil {
		return false, ErrRejected
	}
	return r.cycles.Period(scope, from, to)
}
