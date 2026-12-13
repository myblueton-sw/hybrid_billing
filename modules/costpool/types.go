package costpool

import (
	"errors"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/shareuse"
)

var (
	ErrInvalid   = errors.New("request is incomplete or malformed")
	ErrNotFound  = errors.New("pool or version does not exist in this workspace, or nothing counts")
	ErrConflict  = errors.New("request conflicts with what is stored")
	ErrRejected  = shareuse.ErrRejected
	ErrLimit     = errors.New("a configured limit or bound is exceeded")
	ErrSelfCheck = errors.New("a result failed its own check and nothing was written")
)

const (
	maxIDBytes        = 128
	maxVersion        = 999999
	maxAmountFraction = 4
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

type Spec struct {
	WorkspaceID string    `json:"workspace"`
	Pool        string    `json:"pool"`
	Version     int       `json:"version"`
	Currency    string    `json:"currency"`
	PeriodStart time.Time `json:"period_start"`
	PeriodEnd   time.Time `json:"period_end"`
	Owner       string    `json:"owner"`
	Quantum     string    `json:"quantum"`
	Supersedes  int       `json:"supersedes,omitzero"`
	Covers      []Cover   `json:"covers,omitzero"`
}

type CoverKind string

const (
	VCenterSource CoverKind = "vcenter_source"
	HostCover     CoverKind = "host"
	HawkEyeSource CoverKind = "hawkeye_source"
)

type Cover struct {
	Kind      CoverKind `json:"kind"`
	Source    string    `json:"source"`
	ID        string    `json:"id,omitzero"`
	Excluding []string  `json:"excluding,omitzero"`
}

const (
	Covered      = "covered"
	NotCovered   = "none"
	ClaimPrefix  = "claim:"
	DocumentForm = "document:"
)

type State string

const (
	Draft            State = "draft"
	ApprovalRecorded State = "approval_recorded"
	Withdrawn        State = "withdrawn"
)

type AssetKind string

const (
	Server       AssetKind = "server"
	GPU          AssetKind = "gpu"
	Storage      AssetKind = "storage"
	Network      AssetKind = "network"
	FacilityRoom AssetKind = "facility"
	OtherAsset   AssetKind = "other"
)

func (k AssetKind) known() bool {
	return k == Server || k == GPU || k == Storage || k == Network || k == FacilityRoom || k == OtherAsset
}

type Kind string

const (
	Depreciation Kind = "depreciation"
	Lease        Kind = "lease"
	PowerCost    Kind = "power"
	Facility     Kind = "facility"
	Licence      Kind = "licence"
	Operations   Kind = "operations"
)

func (k Kind) known() bool {
	return k == Depreciation || k == Lease || k == PowerCost || k == Facility || k == Licence || k == Operations
}

type Asset struct {
	ID          string
	Kind        AssetKind
	Method      Kind
	Acquisition string
}

type Grade string

const (
	Measured      Grade = "measured"
	Estimated     Grade = "estimated"
	GradeNotKnown Grade = "not_known"
)

type Power struct {
	Grade  Grade     `json:"grade"`
	Source string    `json:"source,omitzero"`
	PUE    string    `json:"pue,omitzero"`
	From   time.Time `json:"from"`
	To     time.Time `json:"to"`
}

type Component struct {
	ID         string    `json:"id"`
	Kind       Kind      `json:"kind"`
	Amount     string    `json:"amount,omitzero"`
	Asset      string    `json:"asset,omitzero"`
	Evidence   string    `json:"evidence"`
	IncludedIn string    `json:"included_in,omitzero"`
	Entry      time.Time `json:"entry,omitzero"`
	Power      *Power    `json:"power,omitzero"`
	Target     string    `json:"target,omitzero"`
}

type Measure string

const (
	ReservedCapacity Measure = "reserved_capacity"
	FixedAgreement   Measure = "fixed_agreement"
	MeasuredEnergy   Measure = "measured_energy"
)

type MeasuredTarget struct {
	ID       string `json:"id"`
	Bearer   Bearer `json:"bearer"`
	Quantity string `json:"quantity,omitzero"`
	Idle     bool   `json:"idle,omitzero"`
}

type Provenance struct {
	Record   string `json:"record"`
	Revision int    `json:"revision"`
}

type MeasuredBasis struct {
	ID         string           `json:"id"`
	Capacity   string           `json:"capacity,omitzero"`
	Targets    []MeasuredTarget `json:"targets"`
	Provenance []Provenance     `json:"provenance,omitzero"`
}

type Bearer string

const (
	Organization Bearer = "organization"
	MSP          Bearer = "msp"
	Unattributed Bearer = "unattributed"
)

func (b Bearer) known() bool { return b == Organization || b == MSP || b == Unattributed }

type Target struct {
	ID     string `json:"id"`
	Bearer Bearer `json:"bearer"`
	Weight string `json:"weight"`
	Idle   bool   `json:"idle,omitzero"`
}

type Basis struct {
	ID       string   `json:"id"`
	Measure  Measure  `json:"measure"`
	Capacity string   `json:"capacity,omitzero"`
	Targets  []Target `json:"targets"`
}

type Document struct {
	Artifact    string    `json:"artifact"`
	Digest      string    `json:"digest"`
	RetainUntil time.Time `json:"retain_until"`
	FinalDays   int       `json:"final_days"`
}

type Approval struct {
	Approver  string   `json:"approver"`
	Reference string   `json:"reference"`
	Document  Document `json:"document"`
}

type Attestation string

const OperatorAttested Attestation = "operator_attested"

const maxFinalDays = 36600

func validDigest(sum string) bool {
	if len(sum) < 8 || len(sum) > 128 {
		return false
	}
	for index := 0; index < len(sum); index++ {
		if c := sum[index]; !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

type WithdrawReason string

const (
	EnteredInError WithdrawReason = "entered_in_error"
	ByOperator     WithdrawReason = "operator"
)

const (
	Current    = "current"
	NotCurrent = "not_current"

	IsWithdrawn        = "withdrawn"
	NoApprovalRecorded = "no_approval_recorded"
	IsSuperseded       = "superseded"

	MultipleYes           = "yes"
	MultipleNo            = "no"
	MultipleNotDetermined = "not_determined"
)

type Verdict struct {
	Result  string
	Reasons []string
}

type Listed struct {
	Total int
	Items []int
}

type Blockers struct {
	Summed                 int
	WithoutAmount          int
	AssetsWithoutComponent int
	BasisSet               bool
	NamedSuperseded        bool
	Multiple               string
	Overlapping            Listed
	PowerScopeMissing      bool
	Uncited                bool
}

type Figures struct {
	Total            string
	ByKind           map[Kind]string
	PoolLevel        string
	HasPoolLevel     bool
	AssetSums        int
	ByGrade          map[Grade]string
	IncludedKnown    int
	IncludedNotKnown int
	PricesStated     int
	PricesNotStated  int
	ByBearer         map[Bearer]string
	Idle             string
	HasIdle          bool
	Rounding         string
	Residual         string
	ResidualTarget   string
}

type View struct {
	Spec           Spec
	State          State
	Recorded       bool
	Superseded     bool
	SupersededBy   int
	Approval       Approval
	Attestation    Attestation
	Opener         string
	Writers        []string
	WithdrawnBy    string
	Held           string
	WithoutWeight  int
	Provenance     []Provenance
	WithdrawReason WithdrawReason
	Opened         time.Time
	Changed        time.Time
	Assets         int
	Components     int
	Targets        int
	Basis          *Basis
	Blockers       *Blockers
	Figures        *Figures
}

type Share struct {
	Target string
	Bearer Bearer
	Weight string
	Idle   bool
	Amount string
	Direct string
}

type AssetSum struct {
	Asset string
	Sum   string
}

type Row struct {
	Version     int
	PeriodStart time.Time
	PeriodEnd   time.Time
	State       State
	Superseded  bool
}

type Counted struct {
	Version  int
	Sequence uint64
}

type Limits struct {
	Pools        int
	Versions     int
	Assets       int
	Components   int
	Targets      int
	Page         int
	Listed       int
	MaxPeriod    time.Duration
	Intermediate int
	Registered   int
	Revisions    int
	Entries      int
	Provenance   int
	Covers       int
	Hosts        int
}

func (l Limits) valid() bool {
	return l.Pools > 0 && l.Versions > 0 && l.Assets > 0 && l.Components > 0 && l.Targets > 0 && l.Page > 0 && l.Listed > 0 && l.MaxPeriod > 0 && l.Intermediate > 0 && l.Registered > 0 && l.Revisions > 0 && l.Entries > 0 && l.Provenance > 0 &&
		l.Covers > 0 && l.Hosts > 0
}
