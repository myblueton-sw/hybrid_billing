package costpool

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/shareuse"
)

var (
	ErrJournal     = errors.New("the cost pool journal failed, so the registry takes no more writes")
	ErrNotRecorded = errors.New("the recorder refused the write before recording it")
	ErrConfig      = errors.New("the cost pool journal does not replay under these limits or breaks a stored invariant")
)

const (
	OpOpen            = "open"
	OpAsset           = "asset"
	OpComponent       = "component"
	OpBasis           = "basis"
	OpMeasuredBasis   = "measured_basis"
	OpApproval        = "approval"
	OpWithdraw        = "withdraw"
	OpRegister        = "register"
	OpAssetApproval   = "asset_approval"
	OpUse             = "use"
	OpRelease         = "release"
	OpReleaseProposal = "release_proposal"
	OpReleaseApproval = "release_approval"
	OpReleaseCancel   = "release_cancel"
	ConsumerEvent     = shareuse.ConsumerEvent
)

type Answer struct {
	Source string   `json:"source"`
	Hosts  []string `json:"hosts,omitzero"`
	Known  bool     `json:"known"`
}

type Op struct {
	Kind      string         `json:"kind"`
	At        time.Time      `json:"at"`
	Workspace string         `json:"workspace"`
	Actor     string         `json:"actor"`
	Pool      string         `json:"pool,omitzero"`
	Number    int            `json:"number,omitzero"`
	Spec      *Spec          `json:"spec,omitzero"`
	Asset     string         `json:"asset,omitzero"`
	Component *Component     `json:"component,omitzero"`
	Basis     *Basis         `json:"basis,omitzero"`
	Measured  *MeasuredBasis `json:"measured,omitzero"`
	Approval  *Approval      `json:"approval,omitzero"`
	Reason    WithdrawReason `json:"reason,omitzero"`
	Record    *Record        `json:"record,omitzero"`
	Targets   []string       `json:"targets,omitzero"`
	Consumer  *Consumer      `json:"consumer,omitzero"`
	Stranded  *Stranded      `json:"stranded,omitzero"`
	Inventory []Answer       `json:"inventory,omitzero"`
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
	op.Inventory = slices.Clone(r.answers)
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

func (r *Registry) hosts(workspaceID, source string, from, to time.Time) ([]string, bool, bool) {
	if r.replaying {
		if r.pending == nil || r.answerAt >= len(r.pending.Inventory) || r.pending.Inventory[r.answerAt].Source != source {
			return nil, false, false
		}
		answer := r.pending.Inventory[r.answerAt]
		r.answerAt++
		r.answers = append(r.answers, answer)
		return slices.Clone(answer.Hosts), answer.Known, true
	}
	if r.inventory == nil {
		return nil, false, false
	}
	hosts, known := r.inventory.Hosts(workspaceID, source, from, to)
	r.answers = append(r.answers, Answer{Source: source, Hosts: slices.Clone(hosts), Known: known})
	return hosts, known, true
}
