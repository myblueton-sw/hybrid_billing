package contracts

import (
	"errors"
	"fmt"
	"reflect"
	"time"
)

var (
	ErrJournal     = errors.New("the contracts journal failed or does not replay")
	ErrNotRecorded = errors.New("the recorder refused the write before recording it")
)

type LimitError struct {
	Limit  string
	Detail string
}

func (e *LimitError) Error() string {
	return fmt.Sprintf("%v: the limits do not hold what is stored: %s (%s)", ErrJournal, e.Detail, e.Limit)
}

func (e *LimitError) Unwrap() error { return ErrJournal }

const (
	LimitWorkspaces = "workspaces"
	LimitContracts  = "contracts"
	LimitWrites     = "writes"
	LimitBatch      = "batch"
)

type Op struct {
	Workspace string `json:"workspace"`
	Contract  string `json:"contract"`
	Record    Record `json:"record"`
}

type Recorder interface {
	Record(op Op) error
}

func (r *Registry) now() time.Time {
	if r.replaying {
		return r.replayAt
	}
	return r.clock().Round(0).UTC()
}

func (r *Registry) note(workspace, id string, found *contract, record Record, state SettlementState, at time.Time) error {
	if r.replaying || r.recorder == nil {
		return nil
	}
	stored := copyRecord(record)
	stored.Sequence, stored.At, stored.State = 1, at, state
	if found != nil {
		stored.Sequence = found.sequence + 1
	}
	if err := r.recorder.Record(Op{Workspace: workspace, Contract: id, Record: stored}); err != nil {
		if errors.Is(err, ErrNotRecorded) {
			return err
		}
		r.failed = true
		return ErrJournal
	}
	return nil
}

func (r *Registry) admits(workspace, id, write string) bool {
	if !r.replaying {
		return r.recorder != nil
	}
	expected := r.pending
	r.pending = nil
	return expected != nil && expected.Workspace == workspace && expected.Contract == id && expected.Record.Write == write
}

func (r *Registry) Failed() bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.failed
}

func (r *Registry) Restore(ops []Op, recorder Recorder) error {
	if r == nil || !r.built {
		return ErrInvalid
	}
	r.mu.Lock()
	if r.restored || r.failed || r.recorder != nil || len(r.contracts) > 0 {
		r.mu.Unlock()
		return ErrConflict
	}
	if recorder == nil {
		r.mu.Unlock()
		return ErrInvalid
	}
	r.restored, r.replaying = true, true
	r.mu.Unlock()
	for index, op := range ops {
		if err := r.replay(op); err != nil {
			return r.halt("record %d (%s of %s in %s) does not replay: %v", index+1, op.Record.Kind, op.Contract, op.Workspace, err)
		}
	}
	r.mu.Lock()
	r.replaying = false
	over := r.over()
	r.mu.Unlock()
	if over != nil {
		r.mu.Lock()
		r.failed = true
		r.mu.Unlock()
		return over
	}
	r.mu.Lock()
	r.recorder = recorder
	r.mu.Unlock()
	return nil
}

func (r *Registry) halt(format string, args ...any) error {
	r.mu.Lock()
	r.replaying, r.failed = false, true
	r.mu.Unlock()
	return fmt.Errorf("%w: "+format, append([]any{ErrJournal}, args...)...)
}

func (r *Registry) replay(op Op) error {
	record := op.Record
	if record.At.IsZero() || record.Sequence == 0 {
		return errors.New("the record has no time or no sequence")
	}
	r.mu.Lock()
	r.replayAt = record.At.Round(0).UTC()
	r.pending = &op
	r.mu.Unlock()
	workspace, id, expected, write := op.Workspace, op.Contract, record.Sequence-1, record.Write
	var outcome Outcome
	var err error
	switch record.Kind {
	case WriteBatch:
		outcome, err = r.Amend(workspace, id, expected, write, record.Withdrawals, record.Events, record.Cancel, record.Policy)
	case WriteEvidence:
		outcome, err = r.RecordEvidence(workspace, id, expected, write, record.Evidence)
	case WriteSettle:
		outcome, err = r.Settle(workspace, id, expected, write, record.AsOf)
	case WriteReopen:
		outcome, err = r.Reopen(workspace, id, expected, write, record.Reopen)
	case WriteVoid:
		outcome, err = r.Void(workspace, id, expected, write, record.Today)
	case WritePolicy:
		if record.Policy == nil {
			return errors.New("the policy record holds no policy")
		}
		outcome, err = r.SetPolicy(workspace, id, expected, write, *record.Policy, record.Today)
	default:
		return errors.New("the record kind is not known")
	}
	if err != nil {
		return err
	}
	if outcome.Replay || outcome.Sequence != record.Sequence {
		return errors.New("the record repeats a stored write")
	}
	records, err := r.Records(workspace, id)
	if err != nil {
		return err
	}
	if !sameRecord(records[len(records)-1], record) {
		return errors.New("the record does not replay as it was stored")
	}
	return nil
}

func sameRecord(stored, recorded Record) bool {
	if !stored.At.Equal(recorded.At) {
		return false
	}
	stored.At, recorded.At = time.Time{}, time.Time{}
	return reflect.DeepEqual(stored, recorded)
}

func (r *Registry) over() *LimitError {
	if len(r.perSpace) > r.limits.Workspaces {
		return &LimitError{Limit: LimitWorkspaces, Detail: fmt.Sprintf("%d workspaces", len(r.perSpace))}
	}
	for workspace, count := range r.perSpace {
		if count > r.limits.Contracts {
			return &LimitError{Limit: LimitContracts, Detail: fmt.Sprintf("%d contracts in %s", count, workspace)}
		}
	}
	for at, found := range r.contracts {
		if len(found.log) > r.limits.Writes+r.limits.Reserve {
			return &LimitError{Limit: LimitWrites, Detail: fmt.Sprintf("%d writes of %s in %s", len(found.log), at.contract, at.workspace)}
		}
		for _, record := range found.log {
			if len(record.Withdrawals)+len(record.Events) > r.limits.Batch {
				return &LimitError{Limit: LimitBatch, Detail: fmt.Sprintf("a batch of %d in %s of %s in %s", len(record.Withdrawals)+len(record.Events), record.Write, at.contract, at.workspace)}
			}
		}
	}
	return nil
}
