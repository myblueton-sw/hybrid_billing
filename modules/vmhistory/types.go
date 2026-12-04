package vmhistory

import (
	"errors"
	"fmt"
	"time"
)

var (
	ErrInvalid     = errors.New("request is incomplete or malformed")
	ErrNotFound    = errors.New("source, asset, span, counter or reading does not exist in this workspace")
	ErrConflict    = errors.New("request conflicts with what is stored")
	ErrRejected    = errors.New("the stored state or a rule does not allow this step")
	ErrLimit       = errors.New("a configured limit is exceeded")
	ErrUnavailable = errors.New("dependency_unavailable")

	ErrSeenElsewhere = fmt.Errorf("%w: asset_seen_elsewhere", ErrRejected)
	ErrInUse         = fmt.Errorf("%w: fact_in_use", ErrRejected)
)

const (
	maxIDBytes    = 128
	maxNumber     = 999999
	maxCPUs       = 1000000
	maxCPUDigits  = 7
	longestPeriod = 366 * 24 * time.Hour
	maxSizeDigits = 18
	maxWholePart  = 15
	maxFraction   = 6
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

type State string

const (
	Live   State = "live"
	Voided State = "voided"
)

type AssetKind string

const (
	VM   AssetKind = "vm"
	Host AssetKind = "host"
)

type Asset struct {
	ID           string
	Kind         AssetKind
	Created      time.Time
	Deleted      time.Time
	Revision     int
	InstanceUUID string   `json:",omitempty"`
	Origins      []Origin `json:",omitempty"`
}

type Basis string

const (
	BasisEvent     Basis = "event"
	BasisBracketed Basis = "bracketed"
	BasisExtended  Basis = "extended"
	BasisOperator  Basis = "operator"
)

func (b Basis) collected() bool {
	return b == "" || b == BasisEvent || b == BasisBracketed || b == BasisExtended
}

type Size struct {
	Value string
	Unit  string
}

type Span struct {
	ID           string
	Asset        string
	From         time.Time
	To           time.Time
	CPUs         string
	Memory       Size
	Disk         Size
	Organization string
	Basis        Basis    `json:",omitempty"`
	Origins      []Origin `json:",omitempty"`
}

type Placement struct {
	ID      string    `json:",omitempty"`
	VM      string    `json:",omitempty"`
	Host    string    `json:",omitempty"`
	From    time.Time `json:",omitempty"`
	To      time.Time `json:",omitempty"`
	Basis   Basis     `json:",omitempty"`
	Origins []Origin  `json:",omitempty"`
}

type PlacementPage struct {
	Items    []Placement
	More     bool
	Sequence uint64
	Change   uint64
}

type Counter struct {
	ID       string
	Asset    string
	Unit     string
	MaxGap   int64
	Quantity Quantity    `json:",omitempty"`
	Kind     CounterKind `json:",omitempty"`
	Role     Role        `json:",omitempty"`
	Interval int64       `json:",omitempty"`
	Meter    string      `json:",omitempty"`
	Origins  []Origin    `json:",omitempty"`
}

type MeterGroup struct {
	ID       string   `json:",omitempty"`
	Asset    string   `json:",omitempty"`
	Group    string   `json:",omitempty"`
	Members  []string `json:",omitempty"`
	Additive bool     `json:",omitempty"`
	Origins  []Origin `json:",omitempty"`
}

type MeterGroupView struct {
	Group MeterGroup
	State State
}

type Reading struct {
	At         time.Time
	Value      string
	Generation int
	Revision   int
	Origins    []Origin `json:",omitempty"`
}

type VoidReason string

const (
	WithdrawnAtSource VoidReason = "withdrawn_at_source"
	WrongReport       VoidReason = "wrong_report"
	ByOperator        VoidReason = "operator"
)

func (r VoidReason) known() bool {
	return r == WithdrawnAtSource || r == WrongReport || r == ByOperator
}

const (
	Complete      = "complete"
	Settled       = "settled"
	Incomplete    = "incomplete"
	NotApplicable = "not_applicable"

	NotCovered      = "not_covered"
	CPUNotStated    = "cpu_not_stated"
	MemoryNotStated = "memory_not_stated"
	DiskNotStated   = "disk_not_stated"

	NoCounter       = "no_counter"
	CountersOverlap = "counters_overlap"
	CounterReset    = "counter_reset"
	CounterDecrease = "counter_decrease"
	CounterGap      = "counter_gap"
	BoundaryNotRead = "boundary_not_read"
	NotRead         = "not_read"
	RoleUnstated    = "role_unstated"
	MetersDisagree  = "meters_disagree"
	MeterStill      = "meter_still"

	BasisNotBillable = "basis_not_billable"

	SourceRetentionExceeded = "source_retention_exceeded"
	BoundarySettled         = "boundary_settled"
	UnbilledSeconds         = "unbilled_seconds"
)

type Dimension struct {
	Integral         string
	NotStatedSeconds int64
}

type Entry struct {
	Organization string
	Seconds      int64
	CPU          Dimension
	Memory       Dimension
	Disk         Dimension
}

type Configuration struct {
	Result    string
	Reasons   []string
	Covered   int64
	Uncovered int64
	Entries   []Entry
	None      *Entry
}

type CounterEnergy struct {
	Counter  string
	Energy   string
	Seconds  int64
	Joules   string   `json:",omitempty"`
	Quantity Quantity `json:",omitempty"`
	Role     Role     `json:",omitempty"`
}

type Energy struct {
	Result      string
	Reasons     []string
	Covered     int64
	Uncovered   int64
	Counters    []CounterEnergy
	Total       string
	Joules      string   `json:",omitempty"`
	Settlements []string `json:",omitempty"`
	Settled     int64    `json:",omitempty"`
	Unbilled    int64    `json:",omitempty"`
}

type CounterAmount struct {
	Counter string `json:",omitempty"`
	Role    Role   `json:",omitempty"`
	Amount  string `json:",omitempty"`
	Seconds int64  `json:",omitempty"`
}

type Measured struct {
	Quantity    Quantity        `json:",omitempty"`
	Unit        string          `json:",omitempty"`
	Result      string          `json:",omitempty"`
	Reasons     []string        `json:",omitempty"`
	Covered     int64           `json:",omitempty"`
	Uncovered   int64           `json:",omitempty"`
	Counters    []CounterAmount `json:",omitempty"`
	Total       string          `json:",omitempty"`
	Settlements []string        `json:",omitempty"`
	Unbilled    int64           `json:",omitempty"`
}

type Result struct {
	Asset         string
	WindowStart   time.Time
	WindowEnd     time.Time
	Window        int64
	Configuration Configuration
	Energy        Energy
	Sequence      uint64
	Change        uint64
	Used          []Measured `json:",omitempty"`
	Profile       int        `json:",omitempty"`
}

type AssetPage struct {
	Items    []Asset
	More     bool
	Sequence uint64
}

type SpanPage struct {
	Items    []Span
	More     bool
	Sequence uint64
	Change   uint64
}

type CounterView struct {
	Counter Counter
	State   State
}

type CounterPage struct {
	Items    []CounterView
	More     bool
	Sequence uint64
	Change   uint64
}

type ReadingPage struct {
	Items    []Reading
	More     bool
	Sequence uint64
	Change   uint64
}

type Limits struct {
	Sources    int
	Assets     int
	Spans      int
	Counters   int
	Readings   int
	Batch      int
	Page       int
	MaxPeriod  time.Duration
	MaxGap     int64
	Workspaces int
	Placements int

	QuantityVMDays int `json:",omitempty"`
	EnergyHostDays int `json:",omitempty"`
}

const (
	DefaultWorkspaces = 2
	DefaultPlacements = 2000
)

func (l Limits) valid() bool {
	return l.Sources > 0 && l.Assets > 0 && l.Spans > 0 && l.Counters > 0 && l.Readings > 0 && l.Batch > 0 && l.Page > 0 && l.MaxPeriod <= longestPeriod && l.MaxGap > 0 && l.MaxGap <= int64(l.MaxPeriod/time.Second) &&
		l.Workspaces >= 0 && l.Placements >= 0 &&
		(l.QuantityVMDays == 0 || l.QuantityVMDays >= MinQuantityVMDays && l.QuantityVMDays <= MaxQuantityVMDays) &&
		(l.EnergyHostDays == 0 || l.EnergyHostDays >= MinEnergyHostDays && l.EnergyHostDays <= MaxEnergyHostDays)
}

func (l Limits) withDefaults() Limits {
	if l.Workspaces == 0 {
		l.Workspaces = DefaultWorkspaces
	}
	if l.Placements == 0 {
		l.Placements = DefaultPlacements
	}
	return l
}

type Held struct {
	Sources      int
	Assets       int
	Spans        int
	Counters     int
	Readings     int64
	Proposals    int   `json:",omitempty"`
	JournalBytes int64 `json:",omitempty"`
}
