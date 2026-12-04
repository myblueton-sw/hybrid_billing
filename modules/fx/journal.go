package fx

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"
)

var (
	ErrJournal     = errors.New("the fx journal failed or does not replay")
	ErrNotRecorded = errors.New("the recorder refused the write before recording it")
)

const (
	OpObservation         = "observation"
	OpObservationApproval = "observation_approval"
	OpVoid                = "void"
	OpVoidApproval        = "void_approval"
	OpFetchOutcome        = "fetch_outcome"
	OpCalendarRevision    = "calendar_revision"
	OpCalendarApproval    = "calendar_approval"
	OpPolicyVersion       = "policy_version"
	OpPolicyApproval      = "policy_approval"
	OpPolicyWithdrawal    = "policy_withdrawal"
	OpSnapshotPrepare     = "snapshot_prepare"
	OpSnapshotRelease     = "snapshot_release"
	OpSnapshotWithdrawal  = "snapshot_withdrawal"
	OpRecheckClear        = "recheck_clear"
	OpSnapshotStale       = "snapshot_stale"
	OpQuanta              = "quanta"
	OpOffset              = "offset"
	OpFeedPlan            = "feed_plan"
	OpApprovalRequest     = "approval_request"
	OpApprovalReset       = "approval_reset"
)

type Mark struct {
	Workspace string `json:"workspace"`
	Snapshot  string `json:"snapshot"`
	Mark      int    `json:"mark"`
}

type Op struct {
	Kind        string            `json:"kind"`
	At          time.Time         `json:"at"`
	Workspace   string            `json:"workspace,omitempty"`
	ID          string            `json:"id,omitempty"`
	Key         *Key              `json:"key,omitempty"`
	Number      int               `json:"number,omitempty"`
	Actor       string            `json:"actor,omitempty"`
	Reference   string            `json:"reference,omitempty"`
	Evidence    string            `json:"evidence,omitempty"`
	Reason      string            `json:"reason,omitempty"`
	Approvers   []string          `json:"approvers,omitempty"`
	Observation *ObservationInput `json:"observation,omitempty"`
	Compared    *Compared         `json:"compared,omitempty"`
	Plan        *FeedPlan         `json:"plan,omitempty"`
	Fetch       *FetchOutcome     `json:"fetch,omitempty"`
	Calendar    *CalendarInput    `json:"calendar,omitempty"`
	Attributes  *PolicyAttributes `json:"attributes,omitempty"`
	Version     *VersionInput     `json:"version,omitempty"`
	Needs       []Need            `json:"needs,omitempty"`
	Content     string            `json:"content,omitempty"`
	Changed     []string          `json:"changed,omitempty"`
	Quanta      []string          `json:"quanta,omitempty"`
	Offset      *int              `json:"offset,omitempty"`
	Marks       []Mark            `json:"marks,omitempty"`
}

type Recorder interface {
	Record(op Op) error
}

func sameOp(a, b Op) bool {
	left, errLeft := json.Marshal(a)
	right, errRight := json.Marshal(b)
	return errLeft == nil && errRight == nil && string(left) == string(right)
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
			r.mu.Lock()
			r.replaying, r.failed, r.pending = false, true, nil
			r.mu.Unlock()
			return fmt.Errorf("%w: record %d (%s) does not replay: %v", ErrJournal, index+1, op.Kind, err)
		}
	}
	r.mu.Lock()
	r.replaying, r.recorder = false, recorder
	r.mu.Unlock()
	return nil
}

func (r *Registry) replay(op Op) error {
	at := op.At.Round(0).UTC()
	r.mu.Lock()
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
		return errors.New("the record repeats a stored write")
	}
	return nil
}

func (r *Registry) dispatch(op Op) error {
	var err error
	key := Key{}
	if op.Key != nil {
		key = *op.Key
	}
	if !op.Compared.valid() {
		return ErrInvalid
	}
	switch op.Kind {
	case OpObservation:
		if op.Observation == nil {
			return ErrInvalid
		}
		_, err = r.recordObservation(op.Workspace, *op.Observation, nil, op.Compared)
	case OpObservationApproval:
		_, err = r.approveObservation(op.Workspace, key, op.Number, op.Actor, op.Reference, nil, op.Compared)
	case OpVoid:
		_, err = r.VoidObservation(op.Workspace, key, op.Number, op.Actor, op.Evidence, op.Reason)
	case OpVoidApproval:
		_, err = r.RecordVoidApproval(op.Workspace, key, op.Number, op.Actor, op.Reference)
	case OpFetchOutcome:
		if op.Fetch == nil {
			return ErrInvalid
		}
		_, err = r.RecordFetchOutcome(op.Workspace, *op.Fetch)
	case OpCalendarRevision:
		if op.Calendar == nil {
			return ErrInvalid
		}
		_, err = r.RecordCalendarRevision(op.Workspace, op.ID, *op.Calendar)
	case OpCalendarApproval:
		_, err = r.RecordCalendarApproval(op.Workspace, op.ID, op.Number, op.Approvers, op.Reference)
	case OpPolicyVersion:
		if op.Attributes == nil || op.Version == nil {
			return ErrInvalid
		}
		_, err = r.RecordPolicyVersion(op.Workspace, op.ID, *op.Attributes, *op.Version)
	case OpPolicyApproval:
		_, err = r.RecordPolicyApproval(op.Workspace, op.ID, op.Number, Approvals{Approvers: op.Approvers, Reference: op.Reference})
	case OpPolicyWithdrawal:
		_, err = r.WithdrawPolicyVersion(op.Workspace, op.ID, op.Number, op.Actor, op.Reason)
	case OpApprovalRequest:
		if op.Number == 0 {
			_, err = r.RecordSnapshotRequest(op.Workspace, op.ID, op.Reference, op.Actor)
			break
		}
		_, err = r.RecordPolicyRequest(op.Workspace, op.ID, op.Number, op.Reference, op.Actor)
	case OpApprovalReset:
		if op.Number == 0 {
			_, err = r.ResetSnapshotRequest(op.Workspace, op.ID, op.Reference, op.Actor)
			break
		}
		_, err = r.ResetPolicyRequest(op.Workspace, op.ID, op.Number, op.Reference, op.Actor)
	case OpSnapshotPrepare:
		_, err = r.Prepare(op.Workspace, op.ID, op.Actor, op.Needs)
	case OpSnapshotRelease:
		_, err = r.ReleaseSnapshot(op.Workspace, op.ID, op.Actor, op.Reference)
	case OpSnapshotWithdrawal:
		_, err = r.WithdrawSnapshot(op.Workspace, op.ID, op.Actor, op.Reason)
	case OpRecheckClear:
		_, err = r.ClearRecheck(op.Workspace, op.ID, op.Number)
	case OpSnapshotStale:
		_, err = r.MarkStale(op.Workspace, op.ID, op.Number, op.Changed)
	case OpQuanta:
		table := map[string]string{}
		for _, entry := range op.Quanta {
			if len(entry) < 5 || entry[3] != ':' {
				return ErrInvalid
			}
			table[entry[:3]] = entry[4:]
		}
		err = r.SetQuanta(table)
	case OpOffset:
		if op.Offset == nil {
			return ErrInvalid
		}
		err = r.SetOffset(*op.Offset)
	case OpFeedPlan:
		if op.Plan == nil {
			return ErrInvalid
		}
		_, err = r.SetFeedPlan(op.Workspace, *op.Plan)
	default:
		return errors.New("the record kind is not known")
	}
	return err
}

func quantaList(table map[string]string) []string {
	out := make([]string, 0, len(table))
	for code, quantum := range table {
		out = append(out, code+":"+quantum)
	}
	sort.Strings(out)
	return out
}

func keyRef(key Key) *Key { return &key }
