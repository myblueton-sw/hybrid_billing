package sharedpool

import (
	"errors"
	"fmt"
	"time"
)

var (
	ErrInvalid   = errors.New("request is incomplete or malformed")
	ErrNotFound  = errors.New("pool, version, run or chunk does not exist in this workspace, or nothing is published")
	ErrConflict  = errors.New("request conflicts with what is stored")
	ErrRejected  = errors.New("the stored state or a rule does not allow this step")
	ErrLimit     = errors.New("a configured limit or bound is exceeded")
	ErrSelfCheck = errors.New("a result failed its own check and nothing was written")

	ErrStepsDoNotAddUp    = fmt.Errorf("%w: steps_do_not_add_up", ErrInvalid)
	ErrSelfApproval       = fmt.Errorf("%w: self_approval", ErrRejected)
	ErrPrerequisiteFailed = fmt.Errorf("%w: prerequisite_failed", ErrRejected)
	ErrRunUnreviewed      = fmt.Errorf("%w: run_unreviewed", ErrRejected)
	ErrReviewStale        = fmt.Errorf("%w: review_stale", ErrRejected)
	ErrChargebackOverlap  = fmt.Errorf("%w: chargeback_overlap", ErrRejected)
	ErrShareInUse         = fmt.Errorf("%w: share_in_use", ErrRejected)
)

const (
	maxIDBytes        = 128
	maxVersion        = 999999
	maxAmountFraction = 4
	residualID        = ":residual"
)

func validID(id string) bool {
	if id == "" || len(id) > maxIDBytes {
		return false
	}
	for index := 0; index < len(id); index++ {
		c := id[index]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == ':' || c == '-') {
			return false
		}
	}
	return true
}

func validCurrency(code string) bool {
	return len(code) == 3 && code[0] >= 'A' && code[0] <= 'Z' && code[1] >= 'A' && code[1] <= 'Z' && code[2] >= 'A' && code[2] <= 'Z'
}

func validQuantum(text string) bool {
	return text == "1" || text == "0.1" || text == "0.01" || text == "0.001" || text == "0.0001"
}

type Bearer string

const (
	Organization Bearer = "organization"
	MSP          Bearer = "msp"
	Unattributed Bearer = "unattributed"
)

func (b Bearer) known() bool { return b == Organization || b == MSP || b == Unattributed }

func (b Bearer) residual() bool { return b == MSP || b == Unattributed }

type Denominator string

const (
	ByCapacity Denominator = "capacity"
	ByAmount   Denominator = "amount"
	ByWeights  Denominator = "weights"
)

func (d Denominator) known() bool { return d == ByCapacity || d == ByAmount || d == ByWeights }

type StepKind string

const (
	Direct      StepKind = "direct"
	Tag         StepKind = "tag"
	Ratio       StepKind = "ratio"
	Usage       StepKind = "usage"
	Reservation StepKind = "reservation"
	Common      StepKind = "common"
)

var stepOrder = [...]StepKind{Direct, Tag, Ratio, Usage, Reservation, Common}

func (k StepKind) rank() int {
	for index, kind := range stepOrder {
		if kind == k {
			return index + 1
		}
	}
	return 0
}

type CommonKey string

const (
	ToResidual          CommonKey = "residual"
	ProportionalToPrior CommonKey = "proportional_to_prior"
)

type Step struct {
	Kind           StepKind
	Amount         string
	Denominator    Denominator
	Capacity       string
	ResidualBearer Bearer
	Key            CommonKey
}

type Spec struct {
	WorkspaceID    string
	Pool           string
	Version        int
	Currency       string
	PeriodStart    time.Time
	PeriodEnd      time.Time
	Amount         string
	Quantum        string
	Capacity       string
	Denominator    Denominator
	ResidualBearer Bearer
	Steps          []Step
	Inputs         Inputs
}

type Inputs struct {
	CountKey string
	Run      string
	Manifest string
	Revision string
	Target   string
}

type Purpose string

const (
	Showback   Purpose = "showback"
	Simulation Purpose = "simulation"
	Chargeback Purpose = "chargeback"
)

type StepChunks struct {
	Kind   StepKind
	Chunks int
}

type RunSpec struct {
	ID         string
	Purpose    Purpose
	Chunks     int
	Steps      []StepChunks
	Statements []string
}

type Weight struct {
	Target string
	Bearer Bearer
	Weight string
}

type State string

const (
	Staging   State = "staging"
	Held      State = "held"
	Sealed    State = "sealed"
	Published State = "published"
	Withdrawn State = "withdrawn"
)

const (
	WeightNotKnown      = "weight_not_known"
	ZeroDenominator     = "zero_denominator"
	OverCapacity        = "over_capacity"
	AttributionMismatch = "attribution_mismatch"

	BelowCapacity       = "below_capacity"
	Rounding            = "rounding"
	CommonCost          = "common_cost"
	PerStep             = "per_step"
	RecordedAlternative = "recorded_alternative"
)

type Settlement struct {
	Step      StepKind
	Bearer    Bearer
	Reference string
	Deviation bool
}

type Alternative struct {
	Settlement
	Proposer string
	Approver string
}

type RunRef struct {
	Version int
	Run     string
}

type Approval struct {
	Approver   string
	Digest     string
	Supersedes RunRef
}

type Review struct {
	Run      string
	Digest   string
	Reviewer string
}

type WithdrawReason string

const (
	EnteredInError WithdrawReason = "entered_in_error"
	ByOperator     WithdrawReason = "operator"
	Superseded     WithdrawReason = "superseded"
)

type StepView struct {
	Kind           StepKind
	Amount         string
	Declared       int
	Staged         int
	WeightSum      string
	Denominator    string
	Residual       string
	ResidualReason string
}

type RunView struct {
	ID             string
	Algorithm      string
	Digest         string
	HoldStep       StepKind
	Steps          []StepView
	Purpose        Purpose
	State          State
	Declared       int
	Staged         int
	Targets        int
	NotKnown       int
	Hold           string
	WeightSum      string
	Amount         string
	Denominator    string
	Starter        string
	Statements     []string
	Pending        *Alternative
	Settled        []Alternative
	Review         Review
	Approval       Approval
	WasPublished   bool
	WithdrawReason WithdrawReason
	Withdrawer     string
	SupersededBy   RunRef
	Started        time.Time
	Changed        time.Time
	ByBearer       map[Bearer]string
	Residual       string
	ResidualReason string
}

type Share struct {
	Step     StepKind
	Target   string
	Bearer   Bearer
	Weight   string
	Amount   string
	Residual bool
}

type SharePage struct {
	Items    []Share
	More     bool
	State    State
	Purpose  Purpose
	Sequence uint64
}

type Total struct {
	Target string
	Bearer Bearer
	Amount string
}

type TotalPage struct {
	Items    []Total
	More     bool
	State    State
	Purpose  Purpose
	Sequence uint64
}

type Difference struct {
	Target     string
	Amount     string
	Current    string
	Difference string
}

type ReviewPage struct {
	Items       []Share
	More        bool
	Digest      string
	HoldStep    StepKind
	Settled     []Alternative
	Review      Review
	Current     RunRef
	Differences []Difference
	Sequence    uint64
}

type WeightPage struct {
	Items []Weight
	More  bool
}

type VersionRow struct {
	Version     int
	Algorithm   string
	Opener      string
	Approver    string
	Currency    string
	PeriodStart time.Time
	PeriodEnd   time.Time
}

type RunRow struct {
	ID      string
	Purpose Purpose
	State   State
}

type PublishedChargeback struct {
	Version  int
	Run      string
	Sequence uint64
}

type Limits struct {
	Pools        int
	Versions     int
	Runs         int
	Chunks       int
	ChunkWeights int
	Targets      int
	Page         int
	MaxPeriod    time.Duration
	Intermediate int
}

func (l Limits) valid() bool {
	return l.Pools > 0 && l.Versions > 0 && l.Runs > 0 && l.Chunks > 0 && l.ChunkWeights > 0 && l.Targets > 0 && l.Page > 0 && l.MaxPeriod > 0 && l.Intermediate > 0
}
