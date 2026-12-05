package poolinputs

import (
	"errors"
	"fmt"
	"time"
)

var (
	ErrInvalid  = errors.New("pool inputs are incomplete or malformed")
	ErrLimit    = errors.New("a configured pool input limit is exceeded")
	ErrPort     = errors.New("a pool input source failed or answered out of contract")
	ErrRejected = errors.New("the pool inputs do not allow this version")

	ErrCurrencyMismatch = fmt.Errorf("%w: %s", ErrRejected, CurrencyMismatch)
	ErrNotQuantized     = fmt.Errorf("%w: %s", ErrRejected, AmountNotQuantized)
	ErrStepsDoNotAddUp  = fmt.Errorf("%w: %s", ErrRejected, StepsDoNotAddUp)
	ErrEvidenceStale    = fmt.Errorf("%w: %s", ErrRejected, EvidenceStale)
)

const (
	CurrencyMismatch   = "currency_mismatch"
	AmountNotQuantized = "amount_not_quantized"
	StepsDoNotAddUp    = "steps_do_not_add_up"
	EvidenceStale      = "evidence_stale"

	MembershipSplit = "membership_split"
	CostMissing     = "cost_missing"
	CostNegative    = "cost_negative"
	LineUnreadable  = "line_unreadable"
)

const Counted = "counted"

type Kind string

const (
	Direct      Kind = "direct"
	Tag         Kind = "tag"
	Ratio       Kind = "ratio"
	Usage       Kind = "usage"
	Reservation Kind = "reservation"
	Common      Kind = "common"
)

var order = []Kind{Direct, Tag, Ratio, Usage, Reservation, Common}

type Fields struct {
	Account     string
	ChargeStart string
	ChargeEnd   string
	Cost        string
	Currency    string
	Direct      string
	Tag         string
}

type Selector struct {
	Field string
	Value string
}

type Inputs struct {
	CountKey    string
	Run         string
	Manifest    string
	Revision    string
	Pool        string
	Currency    string
	Quantum     string
	Amount      string
	Fields      Fields
	Direct      map[string]string
	Tag         map[string]string
	Ratio       Selector
	Usage       Selector
	Reservation Selector
}

type Cell struct {
	Null bool
	Text string
}

type Line struct {
	ID    string
	Cells map[string]Cell
}

type Page struct {
	Run      string
	Manifest string
	Standing string
	Lines    []Line
	Next     string
}

type Segment struct {
	From  time.Time
	Until time.Time
	Pool  string
}

type Span struct {
	Account string
	From    string
	Until   string
}

type Batch struct {
	Lines   []Line
	Members map[Span][]Segment
}

type LineSource interface {
	Lines(workspace, countKey, after string, limit int) (Page, error)
}

type MemberSource interface {
	Segments(workspace, revision, account string, from, until time.Time) ([]Segment, error)
}

type Limits struct {
	Lines int
	Page  int
	Map   int
}

func (l Limits) valid() bool {
	return l.Lines > 0 && l.Page > 0 && l.Map > 0
}

type Finding struct {
	Line   string
	Reason string
}

type StepAmount struct {
	Kind   Kind
	Amount string
	Lines  int
	Digest string
}

type TargetAmount struct {
	Target string
	Amount string
}

type Result struct {
	Held     bool
	Findings []Finding
	Amount   string
	Steps    []StepAmount
	Direct   []TargetAmount
	Tag      []TargetAmount
	Outside  int
}

const maxIDBytes = 128

func validID(id string) bool {
	if id == "" || len(id) > maxIDBytes {
		return false
	}
	for index := 0; index < len(id); index++ {
		if c := id[index]; c <= ' ' || c == 0x7f {
			return false
		}
	}
	return true
}

func (s Selector) valid() bool {
	return s == Selector{} || validID(s.Field) && s.Value != "" && len(s.Value) <= maxIDBytes
}

func validMap(field string, values map[string]string, limit int) bool {
	if len(values) > limit || len(values) > 0 && !validID(field) {
		return false
	}
	for value, target := range values {
		if value == "" || len(value) > maxIDBytes || !validID(target) {
			return false
		}
	}
	return true
}

func (in Inputs) valid(limit int) bool {
	f := in.Fields
	for _, id := range []string{in.CountKey, in.Run, in.Manifest, in.Revision, in.Pool, in.Currency, f.Account, f.ChargeStart, f.ChargeEnd, f.Cost, f.Currency} {
		if !validID(id) {
			return false
		}
	}
	return in.Quantum != "" && validMap(f.Direct, in.Direct, limit) && validMap(f.Tag, in.Tag, limit) &&
		in.Ratio.valid() && in.Usage.valid() && in.Reservation.valid()
}
