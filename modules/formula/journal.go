package formula

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"
)

var (
	ErrJournal     = errors.New("the formula journal failed or does not replay")
	ErrNotRecorded = errors.New("the recorder refused the write before recording it")
)

const (
	OpFormat        = "formula_op_v1"
	OpDraft         = "draft"
	OpCheck         = "check"
	OpImpact        = "impact"
	OpImpactPart    = "impact_part"
	OpApproval      = "approval"
	OpApprovalReset = "approval_reset"
	OpActivate      = "activate"
	OpWithdraw      = "withdraw"
	PartSize        = 250
	MaxParts        = (maxSubjects + PartSize - 1) / PartSize
	dayLayout       = "2006-01-02"
)

type LimitsRecord struct {
	Variables int `json:"variables"`
	Formulas  int `json:"formulas"`
	Nodes     int `json:"nodes"`
	Depth     int `json:"depth"`
	Digits    int `json:"digits"`
	Rows      int `json:"rows"`
	Work      int `json:"work"`
}

type CheckRecord struct {
	State          string `json:"state"`
	Findings       int    `json:"findings"`
	FindingsDigest string `json:"findings_digest"`
}

type ProfileRecord struct {
	ID       string `json:"id"`
	Revision string `json:"revision"`
}

type ImpactHeader struct {
	Manifest       string `json:"manifest"`
	ManifestDigest string `json:"manifest_digest"`
	Epoch          int    `json:"epoch"`
	Coverage       string `json:"coverage"`
	Evaluated      int    `json:"evaluated"`
	Changed        int    `json:"changed"`
	WithoutValue   int    `json:"without_value"`
	Failed         int    `json:"failed"`
	ResultDigest   string `json:"result_digest"`
	Currency       string `json:"currency"`
	Absolute       string `json:"absolute"`
	Requester      string `json:"requester"`
	Parts          int    `json:"parts"`
	Subject        string `json:"subject"`
}

type DifferenceRecord struct {
	Subject       string `json:"subject"`
	SubjectDigest string `json:"subject_digest"`
	State         string `json:"state"`
	Baseline      string `json:"baseline"`
	New           string `json:"new,omitempty"`
	Delta         string `json:"delta,omitempty"`
}

type ImpactPart struct {
	Index       int                `json:"index"`
	Differences []DifferenceRecord `json:"differences"`
}

type ApprovalRecord struct {
	Request       string   `json:"request"`
	RequestDigest string   `json:"request_digest"`
	Policy        string   `json:"policy"`
	Requester     string   `json:"requester"`
	Approvers     []string `json:"approvers"`
	Subject       string   `json:"subject"`
	Amount        string   `json:"amount"`
}

type Op struct {
	Format    string          `json:"format"`
	Kind      string          `json:"kind"`
	At        time.Time       `json:"at"`
	Workspace string          `json:"workspace"`
	Set       string          `json:"set"`
	Revision  int             `json:"revision"`
	Sequence  int             `json:"sequence"`
	Actor     string          `json:"actor,omitempty"`
	Reason    string          `json:"reason,omitempty"`
	Digest    string          `json:"digest,omitempty"`
	Print     string          `json:"print,omitempty"`
	TextBytes int             `json:"text_bytes,omitempty"`
	Limits    *LimitsRecord   `json:"limits,omitempty"`
	Profile   *ProfileRecord  `json:"profile,omitempty"`
	Check     *CheckRecord    `json:"check,omitempty"`
	Impact    *ImpactHeader   `json:"impact,omitempty"`
	Part      *ImpactPart     `json:"part,omitempty"`
	Approval  *ApprovalRecord `json:"approval,omitempty"`
	Effective string          `json:"effective,omitempty"`
	WasActive bool            `json:"was_active,omitempty"`
}

type Recorder interface {
	Record(ops []Op) error
}

func EncodeOp(op Op) ([]byte, error) { return json.Marshal(op) }

func DecodeOp(data []byte) (Op, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var op Op
	if err := decoder.Decode(&op); err != nil {
		return Op{}, fmt.Errorf("%w: %v", ErrJournal, err)
	}
	if _, err := decoder.Token(); err != io.EOF {
		return Op{}, fmt.Errorf("%w: data after the record", ErrJournal)
	}
	if op.Format != OpFormat {
		return Op{}, fmt.Errorf("%w: the record format is not %s", ErrJournal, OpFormat)
	}
	return op, nil
}

func limitsRecord(limits Limits) *LimitsRecord {
	return &LimitsRecord{Variables: limits.Variables, Formulas: limits.Formulas, Nodes: limits.Nodes, Depth: limits.Depth, Digits: limits.Digits, Rows: limits.Rows, Work: limits.Work}
}

func (l *LimitsRecord) limits() Limits {
	if l == nil {
		return Limits{}
	}
	return Limits{Variables: l.Variables, Formulas: l.Formulas, Nodes: l.Nodes, Depth: l.Depth, Digits: l.Digits, Rows: l.Rows, Work: l.Work}
}

func (r *Registry) profileRecord() *ProfileRecord {
	return &ProfileRecord{ID: r.profile.ID(), Revision: r.profile.Revision()}
}

func impactOps(base Op, impact Impact, subject string) []Op {
	parts := (len(impact.Differences) + PartSize - 1) / PartSize
	header := base
	header.Kind = OpImpact
	header.Impact = &ImpactHeader{Manifest: impact.Manifest, ManifestDigest: impact.ManifestDigest, Epoch: impact.Epoch, Coverage: impact.Coverage,
		Evaluated: impact.Evaluated, Changed: impact.Changed, WithoutValue: impact.WithoutValue, Failed: impact.Failed, ResultDigest: impact.ResultDigest,
		Currency: impact.Currency, Absolute: impact.Absolute, Requester: impact.Requester, Parts: parts, Subject: subject}
	ops := []Op{header}
	for index := 0; index < parts; index++ {
		end := (index + 1) * PartSize
		if end > len(impact.Differences) {
			end = len(impact.Differences)
		}
		part := base
		part.Kind = OpImpactPart
		part.Actor = ""
		records := make([]DifferenceRecord, 0, end-index*PartSize)
		for _, difference := range impact.Differences[index*PartSize : end] {
			records = append(records, DifferenceRecord(difference))
		}
		part.Part = &ImpactPart{Index: index + 1, Differences: records}
		ops = append(ops, part)
	}
	return ops
}

func approvalRecord(approval Approval) *ApprovalRecord {
	return &ApprovalRecord{Request: approval.Request, RequestDigest: approval.RequestDigest, Policy: approval.Policy, Requester: approval.Requester,
		Approvers: append([]string{}, approval.Approvers...), Subject: approval.Subject, Amount: approval.Amount}
}

func sameOps(left, right []Op) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		a, errA := json.Marshal(left[index])
		b, errB := json.Marshal(right[index])
		if errA != nil || errB != nil || !bytes.Equal(a, b) {
			return false
		}
	}
	return true
}

func (r *Registry) note(ops ...Op) error {
	if r.replaying {
		expected := r.pending
		r.pending = nil
		if expected == nil || !sameOps(expected, ops) {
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
	if err := r.recorder.Record(ops); err != nil {
		if errors.Is(err, ErrNotRecorded) {
			return err
		}
		r.failed = true
		return ErrJournal
	}
	return nil
}

func (r *Registry) recorded() *Op {
	if !r.replaying || len(r.pending) == 0 {
		return nil
	}
	return &r.pending[0]
}

func (r *Registry) Failed() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.failed
}

func batches(ops []Op) ([][]Op, error) {
	out := [][]Op{}
	for index := 0; index < len(ops); {
		op := ops[index]
		size := 1
		if op.Kind == OpImpact {
			if op.Impact == nil || op.Impact.Parts < 0 || op.Impact.Parts > MaxParts {
				return nil, fmt.Errorf("record %d: an impact header without a valid part count", index+1)
			}
			size += op.Impact.Parts
		}
		if index+size > len(ops) {
			return nil, fmt.Errorf("record %d: the impact is missing a part", index+1)
		}
		out = append(out, ops[index:index+size])
		index += size
	}
	return out, nil
}

func (r *Registry) Restore(ops []Op, recorder Recorder) error {
	if recorder == nil {
		return ErrInvalid
	}
	r.mu.Lock()
	if r.restored || r.failed || r.recorder != nil || !r.now.IsZero() {
		r.mu.Unlock()
		return ErrConflict
	}
	r.restored, r.replaying = true, true
	r.mu.Unlock()
	grouped, err := batches(ops)
	if err == nil {
		for index, batch := range grouped {
			if err = r.replay(batch); err != nil {
				err = fmt.Errorf("batch %d (%s of %s in %s): %v", index+1, batch[0].Kind, batch[0].Set, batch[0].Workspace, err)
				break
			}
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.replaying, r.pending = false, nil
	if err != nil {
		r.failed = true
		return fmt.Errorf("%w: %v", ErrJournal, err)
	}
	r.recorder = recorder
	return nil
}

func (r *Registry) replay(batch []Op) error {
	first := batch[0]
	at := first.At.Round(0).UTC()
	if first.Format != OpFormat || at.IsZero() || first.At.Location() != time.UTC || !at.Equal(first.At) {
		return errors.New("the record has another format, no time or a time that is not UTC")
	}
	for _, op := range batch[1:] {
		if op.Part == nil {
			return errors.New("an impact part is missing")
		}
	}
	r.mu.Lock()
	r.replayAt, r.pending, r.mismatch = first.At, append([]Op{}, batch...), false
	r.mu.Unlock()
	err := r.dispatch(batch)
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
		return errors.New("the record repeats a stored write or is refused")
	}
	return nil
}

func (r *Registry) dispatch(batch []Op) error {
	op := batch[0]
	var err error
	switch op.Kind {
	case OpDraft:
		content, failure, parseErr := Parse(r.profile, op.Limits.limits(), op.TextBytes, op.Print)
		if parseErr != nil || failure != nil {
			return errors.New("the draft print does not parse under its recorded limits")
		}
		_, err = r.Draft(op.Workspace, op.Set, op.Revision, op.Actor, content)
	case OpCheck:
		_, err = r.RunCheck(op.Workspace, op.Set, op.Revision, op.Actor)
	case OpImpact:
		header := op.Impact
		impact := Impact{Manifest: header.Manifest, ManifestDigest: header.ManifestDigest, Epoch: header.Epoch, Coverage: header.Coverage,
			Evaluated: header.Evaluated, Changed: header.Changed, WithoutValue: header.WithoutValue, Failed: header.Failed,
			ResultDigest: header.ResultDigest, Currency: header.Currency, Absolute: header.Absolute, Requester: header.Requester}
		for _, part := range batch[1:] {
			for _, record := range part.Part.Differences {
				impact.Differences = append(impact.Differences, Difference(record))
			}
		}
		_, err = r.RecordImpact(op.Workspace, op.Set, op.Revision, op.Actor, impact)
	case OpApproval:
		if op.Approval == nil {
			return errors.New("the approval record holds no approval")
		}
		recorded := op.Approval
		_, err = r.RecordApproval(op.Workspace, op.Set, op.Revision, Approval{Request: recorded.Request, RequestDigest: recorded.RequestDigest,
			Policy: recorded.Policy, Requester: recorded.Requester, Approvers: recorded.Approvers, Subject: recorded.Subject, Amount: recorded.Amount})
	case OpApprovalReset:
		_, err = r.ResetApproval(op.Workspace, op.Set, op.Revision, op.Actor)
	case OpActivate:
		effective, parseErr := time.Parse(dayLayout, op.Effective)
		if parseErr != nil {
			return errors.New("the effective date is not a day")
		}
		_, err = r.Activate(op.Workspace, op.Set, op.Revision, op.Actor, effective)
	case OpWithdraw:
		_, err = r.Withdraw(op.Workspace, op.Set, op.Revision, op.Actor, op.Reason)
	default:
		return errors.New("the record kind is not known")
	}
	return err
}
