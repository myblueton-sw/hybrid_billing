package vmhistory

import (
	"reflect"
	"slices"
	"sort"
	"time"
)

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
	boundaryRules   = []string{RuleNone, RuleProRata}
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

func (r *Registry) InstallProfile(stated Profile) (ProfileView, error) {
	at, built := r.tick()
	if !built {
		return ProfileView{}, ErrInvalid
	}
	made, formed := stated.canonical()
	if !formed {
		return ProfileView{}, ErrInvalid
	}
	if r.stopped() {
		return ProfileView{}, ErrJournal
	}
	r.pmu.Lock()
	defer r.pmu.Unlock()
	if len(r.versions) > 0 {
		if first := r.versions[0]; first.installed && reflect.DeepEqual(first.profile, made) {
			return r.viewOf(first), nil
		}
		return ProfileView{}, ErrConflict
	}
	stored := made.copied()
	if err := r.commit("", nil, Op{Kind: OpProfileInstall, At: at, Version: 1, Profile: &stored}); err != nil {
		return ProfileView{}, err
	}
	held := &version{number: 1, profile: made, installed: true, proposed: at, decided: at}
	r.versions = append(r.versions, held)
	return r.viewOf(held), nil
}

func (r *Registry) ProposeProfile(base int, stated Profile, proposer string) (ProfileView, error) {
	at, built := r.tick()
	if !built {
		return ProfileView{}, ErrInvalid
	}
	made, formed := stated.canonical()
	if !formed || base < 1 || !validID(proposer) {
		return ProfileView{}, ErrInvalid
	}
	if r.stopped() {
		return ProfileView{}, ErrJournal
	}
	r.pmu.Lock()
	defer r.pmu.Unlock()
	if len(r.versions) == 0 {
		return ProfileView{}, ErrRejected
	}
	if pending := r.pending; pending != nil {
		if pending.number == base+1 && pending.proposer == proposer && reflect.DeepEqual(pending.profile, made) {
			return r.viewOf(pending), nil
		}
		return ProfileView{}, ErrConflict
	}
	if base != len(r.versions) {
		return ProfileView{}, ErrConflict
	}
	if reflect.DeepEqual(r.versions[base-1].profile, made) {
		return ProfileView{}, ErrRejected
	}
	if len(r.versions) >= maxProfileVersions {
		return ProfileView{}, ErrLimit
	}
	stored := made.copied()
	if err := r.commit("", nil, Op{Kind: OpProfilePropose, At: at, Version: base + 1, Profile: &stored, Actor: proposer}); err != nil {
		return ProfileView{}, err
	}
	r.pending = &version{number: base + 1, profile: made, proposer: proposer, proposed: at}
	return r.viewOf(r.pending), nil
}

func (r *Registry) ApproveProfile(number int, approver string, entitled func(actor string) bool) (ProfileView, error) {
	at, built := r.tick()
	if !built || number < 2 || !validID(approver) || entitled == nil {
		return ProfileView{}, ErrInvalid
	}
	r.pmu.RLock()
	pending := r.pending
	var decided *version
	if number <= len(r.versions) {
		decided = r.versions[number-1]
	}
	var repeat ProfileView
	if decided != nil {
		repeat = r.viewOf(decided)
	}
	r.pmu.RUnlock()
	switch {
	case pending != nil && pending.number == number:
	case decided != nil && decided.approver == approver:
		return repeat, nil
	case decided != nil:
		return ProfileView{}, ErrConflict
	default:
		return ProfileView{}, ErrNotFound
	}
	if pending.proposer == approver || !entitled(pending.proposer) || !entitled(approver) {
		return ProfileView{}, ErrRejected
	}
	if r.stopped() {
		return ProfileView{}, ErrJournal
	}
	r.pmu.Lock()
	defer r.pmu.Unlock()
	if r.pending != pending {
		return ProfileView{}, ErrConflict
	}
	if err := r.commit("", nil, Op{Kind: OpProfileApprove, At: at, Version: number, Actor: approver}); err != nil {
		return ProfileView{}, err
	}
	held := &version{number: number, profile: pending.profile, proposer: pending.proposer, approver: approver, proposed: pending.proposed, decided: at}
	r.versions = append(r.versions, held)
	r.pending = nil
	return r.viewOf(held), nil
}

func (r *Registry) WithdrawProfile(number int, proposer string) error {
	at, built := r.tick()
	if !built || number < 2 || !validID(proposer) {
		return ErrInvalid
	}
	if r.stopped() {
		return ErrJournal
	}
	r.pmu.Lock()
	defer r.pmu.Unlock()
	switch pending := r.pending; {
	case pending == nil:
		return ErrNotFound
	case pending.number != number:
		return ErrConflict
	case pending.proposer != proposer:
		return ErrRejected
	}
	if err := r.commit("", nil, Op{Kind: OpProfileWithdraw, At: at, Version: number, Actor: proposer}); err != nil {
		return err
	}
	r.pending = nil
	return nil
}

func (r *Registry) CloseProfile(number int, trigger string, entitled func(actor string) bool) (ProfileView, error) {
	at, built := r.tick()
	if !built || number < 2 || !validID(trigger) || entitled == nil {
		return ProfileView{}, ErrInvalid
	}
	if r.stopped() {
		return ProfileView{}, ErrJournal
	}
	r.pmu.Lock()
	defer r.pmu.Unlock()
	pending := r.pending
	switch {
	case pending == nil:
		return ProfileView{}, ErrNotFound
	case pending.number != number:
		return ProfileView{}, ErrConflict
	case entitled(pending.proposer):
		return ProfileView{}, ErrRejected
	}
	if err := r.commit("", nil, Op{Kind: OpProfileClose, At: at, Version: number, Actor: trigger, Reason: RequesterLostRight}); err != nil {
		return ProfileView{}, err
	}
	closed := r.viewOf(pending)
	closed.State, closed.Approver, closed.Decided = ProfileClosed, "", at
	r.pending = nil
	return closed, nil
}

func gaugeFrom(p Profile, number int) gauge {
	return gauge{still: p.StillSeconds, tolerance: int64(p.RedundantToleranceBP), version: number, bases: p.Bases, rule: p.BoundaryRule}
}

func (r *Registry) gauge() gauge {
	return gaugeFrom(r.activeProfile())
}

func (r *Registry) activeProfile() (Profile, int) {
	r.pmu.RLock()
	defer r.pmu.RUnlock()
	if len(r.versions) == 0 {
		return DefaultProfile(), 0
	}
	held := r.versions[len(r.versions)-1]
	return held.profile.copied(), held.number
}

func (r *Registry) profileAt(number int) (Profile, bool) {
	r.pmu.RLock()
	defer r.pmu.RUnlock()
	if number < 1 || number > len(r.versions) {
		return Profile{}, false
	}
	return r.versions[number-1].profile.copied(), true
}

func (r *Registry) ActiveProfile() (ProfileView, error) {
	if _, built := r.tick(); !built {
		return ProfileView{}, ErrInvalid
	}
	r.pmu.RLock()
	defer r.pmu.RUnlock()
	if len(r.versions) == 0 {
		return ProfileView{}, ErrNotFound
	}
	return r.viewOf(r.versions[len(r.versions)-1]), nil
}

func (r *Registry) ProfileVersion(number int) (ProfileView, error) {
	if _, built := r.tick(); !built || number < 1 {
		return ProfileView{}, ErrInvalid
	}
	r.pmu.RLock()
	defer r.pmu.RUnlock()
	switch {
	case number <= len(r.versions):
		return r.viewOf(r.versions[number-1]), nil
	case r.pending != nil && r.pending.number == number:
		return r.viewOf(r.pending), nil
	}
	return ProfileView{}, ErrNotFound
}

func (r *Registry) PendingProfile() (ProfileView, error) {
	if _, built := r.tick(); !built {
		return ProfileView{}, ErrInvalid
	}
	r.pmu.RLock()
	defer r.pmu.RUnlock()
	if r.pending == nil {
		return ProfileView{}, ErrNotFound
	}
	return r.viewOf(r.pending), nil
}

func (r *Registry) Label(kind AssetKind, name, sourceUnit string) (Label, error) {
	if _, built := r.tick(); !built || (kind != VM && kind != Host) || !validID(name) || !validID(sourceUnit) || len(sourceUnit) > maxSourceUnit {
		return Label{}, ErrInvalid
	}
	r.pmu.RLock()
	stated := DefaultProfile()
	if len(r.versions) > 0 {
		stated = r.versions[len(r.versions)-1].profile.copied()
	}
	r.pmu.RUnlock()
	for _, label := range stated.Labels {
		if label.Asset != kind || label.Name != name {
			continue
		}
		if sourceUnit != label.Unit && sourceUnit != label.SourceUnit {
			return Label{}, ErrRejected
		}
		return label, nil
	}
	return Label{}, ErrNotFound
}
