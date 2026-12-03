package vmhistory

import (
	"errors"
	"slices"
	"sort"
	"time"
)

var (
	ErrInvalid  = errors.New("request is incomplete or malformed")
	ErrNotFound = errors.New("source, asset, span, counter or reading does not exist in this workspace")
	ErrConflict = errors.New("request conflicts with what is stored")
	ErrRejected = errors.New("the stored state or a rule does not allow this step")
	ErrLimit    = errors.New("a configured limit is exceeded")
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
	ID       string
	Kind     AssetKind
	Created  time.Time
	Deleted  time.Time
	Revision int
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
}

type Counter struct {
	ID     string
	Asset  string
	Unit   string
	MaxGap int64
}

type Reading struct {
	At         time.Time
	Value      string
	Generation int
	Revision   int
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
	Counter string
	Energy  string
	Seconds int64
}

type Energy struct {
	Result    string
	Reasons   []string
	Covered   int64
	Uncovered int64
	Counters  []CounterEnergy
	Total     string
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
}

const (
	DefaultWorkspaces = 2
	DefaultPlacements = 2000
)

func (l Limits) valid() bool {
	return l.Sources > 0 && l.Assets > 0 && l.Spans > 0 && l.Counters > 0 && l.Readings > 0 && l.Batch > 0 && l.Page > 0 && l.MaxPeriod <= longestPeriod && l.MaxGap > 0 && l.MaxGap <= int64(l.MaxPeriod/time.Second) &&
		l.Workspaces >= 0 && l.Placements >= 0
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
	Sources  int
	Assets   int
	Spans    int
	Counters int
	Readings int64
}

const (
	ProfileName        = "vmhistory-profile-v1"
	maxProfileVersions = 1000
	maxLabels          = 64
	maxSourceUnit      = 16
	daySeconds         = 86400
	longestRetention   = 3660 * daySeconds
)

var (
	profileStreams  = []string{"inventory", "events", "samples"}
	profileBases    = []string{"event", "bracketed", "operator"}
	quantityKinds   = map[string][]string{"energy": {"cumulative", "interval"}, "power": {"level"}, "cpu_used": {"level"}, "memory_used": {"level"}}
	quantityUnits   = map[string][]string{"energy": {"J", "kJ", "MJ", "Wh", "kWh", "MWh"}, "power": {"W", "kW"}, "cpu_used": {"MHz", "GHz"}, "memory_used": {"B", "kB", "MB", "GB", "TB", "KiB", "MiB", "GiB", "TiB"}}
	profileRoles    = []string{"primary", "redundant", "estimate"}
	boundaryRules   = []string{"none", "pro_rata_seconds"}
	energyCharges   = []string{"off", "on"}
	measuredBases   = []string{"allocated", "used"}
	capacityUnits   = []string{"logical_cpu"}
	profileQuanta   = []string{"0.000001"}
	profileRounding = []string{"floor"}
)

type Label struct {
	Asset      AssetKind `json:"asset,omitempty"`
	Name       string    `json:"name,omitempty"`
	Quantity   string    `json:"quantity,omitempty"`
	Kind       string    `json:"kind,omitempty"`
	Unit       string    `json:"unit,omitempty"`
	SourceUnit string    `json:"source_unit,omitempty"`
	Role       string    `json:"role,omitempty"`
	Interval   int64     `json:"interval,omitempty"`
	Collected  bool      `json:"collected,omitempty"`
}

type Retention struct {
	Interval int64 `json:"interval,omitempty"`
	Seconds  int64 `json:"seconds,omitempty"`
}

type Profile struct {
	Name                 string      `json:"name,omitempty"`
	Labels               []Label     `json:"labels,omitempty"`
	Streams              []string    `json:"streams,omitempty"`
	Retention            []Retention `json:"retention,omitempty"`
	BoundaryRule         string      `json:"boundary_rule,omitempty"`
	Bases                []string    `json:"bases,omitempty"`
	StillSeconds         int64       `json:"still_seconds,omitempty"`
	RedundantToleranceBP int         `json:"redundant_tolerance_bp,omitempty"`
	EnergyCharge         string      `json:"energy_charge,omitempty"`
	CPUBasis             string      `json:"cpu_basis,omitempty"`
	MemoryBasis          string      `json:"memory_basis,omitempty"`
	Granule              int64       `json:"granule,omitempty"`
	CapacityUnit         string      `json:"capacity_unit,omitempty"`
	Quantum              string      `json:"quantum,omitempty"`
	Rounding             string      `json:"rounding,omitempty"`
	SealAfterHours       int         `json:"seal_after_hours,omitempty"`
	Provisional          bool        `json:"provisional,omitempty"`
}

func DefaultProfile() Profile {
	return Profile{
		Name: ProfileName,
		Labels: []Label{
			{Asset: Host, Name: "power.energy.summation", Quantity: "energy", Kind: "interval", Unit: "J", Role: "primary", Interval: 300, Collected: true},
			{Asset: Host, Name: "power.power.average", Quantity: "power", Kind: "level", Unit: "W", Role: "redundant", Interval: 300},
			{Asset: VM, Name: "cpu.usagemhz.average", Quantity: "cpu_used", Kind: "level", Unit: "MHz", Role: "primary", Interval: 300},
			{Asset: VM, Name: "mem.consumed.average", Quantity: "memory_used", Kind: "level", Unit: "KiB", SourceUnit: "KB", Role: "primary", Interval: 300},
			{Asset: VM, Name: "power.power.average", Quantity: "power", Kind: "level", Unit: "W", Role: "estimate", Interval: 300},
		},
		Streams:              append([]string(nil), profileStreams...),
		Retention:            []Retention{{Interval: 20, Seconds: 3600}, {Interval: 300, Seconds: daySeconds}},
		BoundaryRule:         "none",
		Bases:                append([]string(nil), profileBases...),
		StillSeconds:         3600,
		RedundantToleranceBP: 200,
		EnergyCharge:         "off",
		CPUBasis:             "allocated",
		MemoryBasis:          "allocated",
		Granule:              300,
		CapacityUnit:         "logical_cpu",
		Quantum:              "0.000001",
		Rounding:             "floor",
		SealAfterHours:       48,
		Provisional:          true,
	}
}

func dividesDay(seconds int64) bool {
	return seconds > 0 && seconds <= daySeconds && daySeconds%seconds == 0
}

func (l Label) valid() bool {
	units := quantityUnits[l.Quantity]
	if (l.Asset != VM && l.Asset != Host) || !validID(l.Name) || !slices.Contains(quantityKinds[l.Quantity], l.Kind) || !slices.Contains(units, l.Unit) || !slices.Contains(profileRoles, l.Role) || !dividesDay(l.Interval) {
		return false
	}
	if l.SourceUnit == "" {
		return true
	}
	return validID(l.SourceUnit) && len(l.SourceUnit) <= maxSourceUnit && (l.SourceUnit == l.Unit || !slices.Contains(units, l.SourceUnit))
}

func ordered(given, order []string) ([]string, bool) {
	seen := map[string]bool{}
	for _, value := range given {
		if seen[value] || !slices.Contains(order, value) {
			return nil, false
		}
		seen[value] = true
	}
	var out []string
	for _, value := range order {
		if seen[value] {
			out = append(out, value)
		}
	}
	return out, len(out) > 0
}

func (p Profile) canonical() (Profile, bool) {
	if p.Name != ProfileName || len(p.Labels) == 0 || len(p.Labels) > maxLabels || len(p.Retention) == 0 || len(p.Retention) > maxLabels {
		return Profile{}, false
	}
	if !slices.Contains(boundaryRules, p.BoundaryRule) || p.StillSeconds < 300 || p.StillSeconds > daySeconds || p.RedundantToleranceBP < 0 || p.RedundantToleranceBP > 10000 ||
		!slices.Contains(energyCharges, p.EnergyCharge) || !slices.Contains(measuredBases, p.CPUBasis) || !slices.Contains(measuredBases, p.MemoryBasis) ||
		!dividesDay(p.Granule) || p.Granule < 20 || !slices.Contains(capacityUnits, p.CapacityUnit) || !slices.Contains(profileQuanta, p.Quantum) ||
		!slices.Contains(profileRounding, p.Rounding) || p.SealAfterHours < 24 || p.SealAfterHours > 720 {
		return Profile{}, false
	}
	made := p
	var formed bool
	if made.Streams, formed = ordered(p.Streams, profileStreams); !formed {
		return Profile{}, false
	}
	if made.Bases, formed = ordered(p.Bases, profileBases); !formed {
		return Profile{}, false
	}
	made.Labels = append([]Label(nil), p.Labels...)
	sort.Slice(made.Labels, func(a, b int) bool {
		if made.Labels[a].Asset != made.Labels[b].Asset {
			return made.Labels[a].Asset < made.Labels[b].Asset
		}
		return made.Labels[a].Name < made.Labels[b].Name
	})
	for index, label := range made.Labels {
		if !label.valid() || index > 0 && made.Labels[index-1].Asset == label.Asset && made.Labels[index-1].Name == label.Name {
			return Profile{}, false
		}
	}
	made.Retention = append([]Retention(nil), p.Retention...)
	sort.Slice(made.Retention, func(a, b int) bool { return made.Retention[a].Interval < made.Retention[b].Interval })
	for index, kept := range made.Retention {
		if !dividesDay(kept.Interval) || kept.Seconds < kept.Interval || kept.Seconds > longestRetention || index > 0 && made.Retention[index-1].Interval == kept.Interval {
			return Profile{}, false
		}
	}
	return made, true
}

func (p Profile) copied() Profile {
	made := p
	made.Labels = append([]Label(nil), p.Labels...)
	made.Streams = append([]string(nil), p.Streams...)
	made.Retention = append([]Retention(nil), p.Retention...)
	made.Bases = append([]string(nil), p.Bases...)
	return made
}

type ProfileState string

const (
	ProfileProposed ProfileState = "proposed"
	ProfileActive   ProfileState = "active"
	ProfileReplaced ProfileState = "replaced"
	ProfileClosed   ProfileState = "closed"
)

type ProfileView struct {
	Version   int
	Profile   Profile
	State     ProfileState
	Installed bool
	Proposer  string
	Approver  string
	Proposed  time.Time
	Decided   time.Time
}

type version struct {
	number    int
	profile   Profile
	installed bool
	proposer  string
	approver  string
	proposed  time.Time
	decided   time.Time
}

func (r *Registry) viewOf(held *version) ProfileView {
	state := ProfileReplaced
	switch {
	case held == r.pending:
		state = ProfileProposed
	case held.number == len(r.versions):
		state = ProfileActive
	}
	return ProfileView{Version: held.number, Profile: held.profile.copied(), State: state, Installed: held.installed, Proposer: held.proposer, Approver: held.approver, Proposed: held.proposed, Decided: held.decided}
}
