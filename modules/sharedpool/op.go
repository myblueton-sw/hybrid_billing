package sharedpool

import (
	"bytes"
	"encoding/json"
	"errors"
	"time"
)

var (
	ErrJournal     = errors.New("the shared pool journal failed, so the registry takes no more writes")
	ErrNotRecorded = errors.New("the recorder refused the write before recording it")
	ErrConfig      = errors.New("the shared pool journal does not replay under these limits or breaks a stored invariant")
)

const RecordBound = 1 << 19

const (
	OpOpen            = "open"
	OpApproveVersion  = "approve_version"
	OpStart           = "start"
	OpStage           = "stage"
	OpSeal            = "seal"
	OpSettleProposal  = "settle_proposal"
	OpSettleApproval  = "settle_approval"
	OpReview          = "review"
	OpPublish         = "publish"
	OpWithdraw        = "withdraw"
	OpUse             = "use"
	OpRelease         = "release"
	OpReleaseProposal = "release_proposal"
	OpReleaseApproval = "release_approval"
	OpReleaseCancel   = "release_cancel"
)

type Op struct {
	Kind        string         `json:"kind"`
	At          time.Time      `json:"at"`
	Workspace   string         `json:"workspace"`
	Actor       string         `json:"actor"`
	Pool        string         `json:"pool,omitzero"`
	Number      int            `json:"number,omitzero"`
	Run         string         `json:"run,omitzero"`
	Spec        *Spec          `json:"spec,omitzero"`
	RunSpec     *RunSpec       `json:"run_spec,omitzero"`
	Step        StepKind       `json:"step,omitzero"`
	Position    int            `json:"position,omitzero"`
	Weights     []Weight       `json:"weights,omitzero"`
	Source      string         `json:"source,omitzero"`
	State       State          `json:"state,omitzero"`
	Digest      string         `json:"digest,omitzero"`
	Settlement  *Settlement    `json:"settlement,omitzero"`
	Approval    *Approval      `json:"approval,omitzero"`
	Reason      WithdrawReason `json:"reason,omitzero"`
	Consumer    *Consumer      `json:"consumer,omitzero"`
	Targets     []string       `json:"targets,omitzero"`
	PeriodStart time.Time      `json:"period_start,omitzero"`
	PeriodEnd   time.Time      `json:"period_end,omitzero"`
	Sequence    uint64         `json:"sequence,omitzero"`
	Stranded    *Stranded      `json:"stranded,omitzero"`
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
	op.At = r.now
	if r.replaying {
		expected := r.pending
		r.pending = nil
		if expected == nil || !sameOp(*expected, op) {
			return ErrJournal
		}
		return nil
	}
	if r.failed {
		return ErrJournal
	}
	if body, err := json.Marshal(op); err != nil || len(body) > RecordBound {
		return ErrLimit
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
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.failed
}
