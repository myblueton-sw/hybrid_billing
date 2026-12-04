package vmhistory

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"time"
)

const (
	OpAttribution = "attribution"

	AttributionCurrent = "attribution_current"
	AttributionBlocked = "attribution_blocked"

	maxMicroDigits = 30
)

var (
	ErrAttributionCurrent = fmt.Errorf("%w: attribution_current", ErrRejected)
	ErrAttributionBlocked = fmt.Errorf("%w: attribution_blocked", ErrRejected)
)

type Share struct {
	Organization string `json:",omitempty"`
	Microjoules  string `json:",omitempty"`
}

type Attribution struct {
	Host         string    `json:",omitempty"`
	Day          string    `json:",omitempty"`
	Zone         string    `json:",omitempty"`
	From         time.Time `json:",omitempty"`
	To           time.Time `json:",omitempty"`
	Revision     int       `json:",omitempty"`
	Supersedes   string    `json:",omitempty"`
	Aggregate    string    `json:",omitempty"`
	Profile      int       `json:",omitempty"`
	Granule      int64     `json:",omitempty"`
	Energy       string    `json:",omitempty"`
	Shares       []Share   `json:",omitempty"`
	Unattributed string    `json:",omitempty"`
	Idle         string    `json:",omitempty"`
	UseExpected  bool      `json:",omitempty"`
}

type AttributionState string

const (
	AttributionRecorded   AttributionState = "recorded"
	AttributionSuperseded AttributionState = "superseded"
)

type AttributionView struct {
	ID          string
	Attribution Attribution
	State       AttributionState
	Standing    string `json:",omitempty"`
	Actor       string
	Recorded    time.Time
}

type AttributionDay struct {
	Day      string `json:",omitempty"`
	Zone     string
	From     time.Time
	To       time.Time
	Record   *AttributionView `json:",omitempty"`
	Frozen   *AttributionView `json:",omitempty"`
	Standing string           `json:",omitempty"`
	Blockers []string         `json:",omitempty"`
}

type attribution struct {
	id      string
	spec    Attribution
	owner   *asset
	state   AttributionState
	actor   string
	at      time.Time
	ordinal int
}

func (a Attribution) copied() Attribution {
	made := a
	made.Shares = append([]Share(nil), a.Shares...)
	return made
}

func microWhole(text string) (*big.Int, bool) {
	return whole(text, maxMicroDigits)
}

func (a Attribution) formed() bool {
	date, err := time.Parse(time.DateOnly, a.Day)
	if err != nil || date.Format(time.DateOnly) != a.Day || !validID(a.Host) || !zoneName(a.Zone) || !instant(a.From) || !instant(a.To) || !a.To.After(a.From) || a.To.Sub(a.From) > 26*time.Hour {
		return false
	}
	if a.Revision < 1 || (a.Revision == 1) != (a.Supersedes == "") || a.Supersedes != "" && !validID(a.Supersedes) || !validID(a.Aggregate) || a.Profile < 1 || !dividesDay(a.Granule) {
		return false
	}
	energy, formed := microWhole(a.Energy)
	unattributed, kept := microWhole(a.Unattributed)
	idle, held := microWhole(a.Idle)
	if !formed || !kept || !held {
		return false
	}
	sum := new(big.Int).Add(unattributed, idle)
	for index, share := range a.Shares {
		amount, formed := microWhole(share.Microjoules)
		if !formed || !validID(share.Organization) || index > 0 && a.Shares[index-1].Organization >= share.Organization {
			return false
		}
		sum.Add(sum, amount)
	}
	return sum.Cmp(energy) == 0
}

func contentOf(a Attribution) string {
	a.Revision, a.Supersedes, a.UseExpected = 0, "", false
	data, _ := json.Marshal(a)
	return string(data)
}

func (owner *asset) recordOver(from, to time.Time) *attribution {
	for _, held := range owner.records {
		if held.state == AttributionRecorded && held.spec.From.Before(to) && from.Before(held.spec.To) {
			return held
		}
	}
	return nil
}

func (r *Registry) vmDay(workspaceID, name string, home *source, each piece, number int, out apportioned) func(*asset) bool {
	seen := map[*asset]bool{}
	return func(vm *asset) bool {
		if held, asked := seen[vm]; asked {
			return held
		}
		view := r.dayView(workspaceID, name, home, vm, each, r.gauge())
		out.block(temporaries([]string{view.Standing})...)
		usable := view.Aggregate != "" && view.Standing == "" && view.Result.Configuration.Result == Complete && view.Result.Profile == number
		seen[vm] = usable
		return usable
	}
}

func (r *Registry) attributionOf(workspaceID, name string, home *source, host *asset, each piece) (Attribution, []string) {
	out := apportioned{blockers: map[string]bool{}}
	view := r.dayView(workspaceID, name, home, host, each, r.gauge())
	switch {
	case view.Aggregate == "" || view.Standing != "":
		out.block(temporaries([]string{view.Standing})...)
		out.block(HostIncomplete)
	case !payable(view.Result.Energy.Result):
		out.block(HostIncomplete)
	case view.Result.Configuration.Result != Complete:
		out.block(HostCapacityUnknown)
	}
	if len(out.blockers) > 0 {
		return Attribution{}, out.blocked()
	}
	number := view.Result.Profile
	profile, found := r.profileAt(number)
	frozen, formed := microOf(view.Result.Energy.Joules, big.NewInt(1))
	if !found || !formed {
		return Attribution{}, []string{FactsChanged}
	}
	split := r.apportion(workspaceID, name, home, host, each.from, each.to, profile, number, r.vmDay(workspaceID, name, home, each, number, out))
	split.block(out.blocked()...)
	energy, idle, unattributed := new(big.Int), new(big.Int), new(big.Int)
	bearers := map[string]*big.Int{}
	for _, part := range split.grains {
		energy.Add(energy, part.energy)
		idle.Add(idle, part.idle)
		for _, each := range part.portions {
			target := unattributed
			if each.bearer != "" {
				if bearers[each.bearer] == nil {
					bearers[each.bearer] = new(big.Int)
				}
				target = bearers[each.bearer]
			}
			target.Add(target, each.share)
		}
	}
	if len(split.blockers) == 0 && energy.Cmp(frozen) != 0 {
		split.block(FactsChanged)
	}
	made := Attribution{Host: host.spec.ID, Day: each.day, Zone: each.zone, From: each.from, To: each.to, Aggregate: view.Aggregate, Profile: number, Granule: profile.Granule,
		Energy: energy.String(), Unattributed: unattributed.String(), Idle: idle.String()}
	for organization, amount := range bearers {
		switch err := r.known(workspaceID, organization); {
		case errors.Is(err, ErrNotFound):
			split.block(OrganisationUnmapped)
		case err != nil:
			split.block(string(Unavailable))
		}
		made.Shares = append(made.Shares, Share{Organization: organization, Microjoules: amount.String()})
	}
	sort.Slice(made.Shares, func(a, b int) bool { return made.Shares[a].Organization < made.Shares[b].Organization })
	if len(split.blockers) > 0 {
		return Attribution{}, split.blocked()
	}
	return made, nil
}

func (r *Registry) recordStanding(workspaceID, name string, home *source, held *attribution) string {
	current, blockers := r.attributionOf(workspaceID, name, home, held.owner, piece{day: held.spec.Day, zone: held.spec.Zone, from: held.spec.From, to: held.spec.To})
	if err := temporaryOf(blockers); err != nil {
		return err.Error()
	}
	if len(blockers) > 0 || contentOf(current) != contentOf(held.spec) {
		return SupersededPending
	}
	return ""
}

func (r *Registry) recordView(workspaceID, name string, home *source, held *attribution) AttributionView {
	out := AttributionView{ID: held.id, Attribution: held.spec.copied(), State: held.state, Actor: held.actor, Recorded: held.at}
	if held.state == AttributionRecorded {
		out.Standing = r.recordStanding(workspaceID, name, home, held)
	}
	return out
}

func (home *source) storeRecord(id string, stated Attribution, owner *asset, actor string, at time.Time) *attribution {
	if prior := home.records[stated.Supersedes]; prior != nil {
		prior.state = AttributionSuperseded
	}
	held := &attribution{id: id, spec: stated.copied(), owner: owner, state: AttributionRecorded, actor: actor, at: at, ordinal: len(home.records) + 1}
	owner.records = append(owner.records, held)
	home.records[id] = held
	return held
}

func (r *Registry) RecordAttribution(workspaceID, name, id, hostID, day, actor string) (AttributionView, error) {
	now, built := r.tick()
	date, err := time.Parse(time.DateOnly, day)
	if !built || !validID(workspaceID) || !validID(name) || !validID(id) || !validID(hostID) || !validID(actor) || err != nil || date.Format(time.DateOnly) != day {
		return AttributionView{}, ErrInvalid
	}
	if r.stopped() {
		return AttributionView{}, ErrJournal
	}
	profile, number := r.activeProfile()
	if number == 0 {
		return AttributionView{}, ErrRejected
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil {
		return AttributionView{}, ErrNotFound
	}
	if earlier := home.records[id]; earlier != nil {
		if earlier.actor != actor || earlier.spec.Host != hostID || earlier.spec.Day != day {
			return AttributionView{}, ErrConflict
		}
		return r.recordView(workspaceID, name, home, earlier), nil
	}
	host := home.assets[hostID]
	switch {
	case host == nil:
		return AttributionView{}, ErrNotFound
	case host.spec.Kind != Host:
		return AttributionView{}, ErrRejected
	}
	edges, err := r.dayOf(workspaceID, date)
	if err != nil {
		return AttributionView{}, err
	}
	stated, blockers := r.attributionOf(workspaceID, name, home, host, edges)
	if err := temporaryOf(blockers); err != nil {
		return AttributionView{}, err
	}
	if len(blockers) > 0 {
		return AttributionView{}, ErrAttributionBlocked
	}
	stated.Revision = 1
	if prior := host.recordOver(edges.from, edges.to); prior != nil {
		switch {
		case !prior.spec.From.Equal(edges.from) || !prior.spec.To.Equal(edges.to):
			return AttributionView{}, ErrOverlap
		case r.recordStanding(workspaceID, name, home, prior) == "":
			return AttributionView{}, ErrAttributionCurrent
		}
		stated.Revision, stated.Supersedes = prior.spec.Revision+1, prior.id
	}
	stated.UseExpected = profile.EnergyCharge == "on"
	op := Op{Kind: OpAttribution, At: now, Workspace: workspaceID, Source: name, ID: id, Actor: actor, Attribution: &stated}
	if size, err := sizeOf(op); err != nil || size > RecordBound {
		return AttributionView{}, ErrLimit
	}
	if err := r.commit(workspaceID, nil, op); err != nil {
		return AttributionView{}, err
	}
	held := home.storeRecord(id, stated, host, actor, now)
	return AttributionView{ID: held.id, Attribution: held.spec.copied(), State: held.state, Actor: actor, Recorded: now}, nil
}

func (r *Registry) replayAttribution(op Op) error {
	stated := op.Attribution
	if !validID(op.Workspace) || !validID(op.Source) || !validID(op.ID) || !validID(op.Actor) || !stated.formed() {
		return ErrInvalid
	}
	sources, unlock := r.enter(op.Workspace)
	defer unlock()
	home := sources[op.Source]
	if home == nil {
		return ErrNotFound
	}
	host := home.assets[stated.Host]
	switch {
	case home.records[op.ID] != nil:
		return ErrConflict
	case host == nil || host.spec.Kind != Host:
		return ErrNotFound
	}
	prior := host.recordOver(stated.From, stated.To)
	switch {
	case prior == nil && stated.Supersedes != "":
		return errors.New("the attribution supersedes no recorded attribution")
	case prior != nil && (prior.id != stated.Supersedes || prior.spec.Revision+1 != stated.Revision || !prior.spec.From.Equal(stated.From) || !prior.spec.To.Equal(stated.To)):
		return ErrOverlap
	}
	home.storeRecord(op.ID, *stated, host, op.Actor, op.At)
	return nil
}

func (r *Registry) Attributions(workspaceID, name, hostID, first, last string) ([]AttributionDay, error) {
	_, built := r.tick()
	head, headErr := time.Parse(time.DateOnly, first)
	tail, tailErr := time.Parse(time.DateOnly, last)
	if !built || !validID(workspaceID) || !validID(name) || !validID(hostID) || headErr != nil || tailErr != nil || head.Format(time.DateOnly) != first || tail.Format(time.DateOnly) != last || tail.Before(head) {
		return nil, ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil || home.assets[hostID] == nil {
		return nil, ErrNotFound
	}
	host := home.assets[hostID]
	if host.spec.Kind != Host {
		return nil, ErrRejected
	}
	pieces, err := r.pieces(workspaceID, head, tail)
	if err != nil {
		return nil, err
	}
	out := make([]AttributionDay, 0, len(pieces))
	for _, each := range pieces {
		out = append(out, r.attributionDay(workspaceID, name, home, host, each))
	}
	return out, nil
}

func (r *Registry) attributionDay(workspaceID, name string, home *source, host *asset, each piece) AttributionDay {
	view := AttributionDay{Day: each.day, Zone: each.zone, From: each.from, To: each.to}
	held := host.recordOver(each.from, each.to)
	switch {
	case held != nil && held.spec.From.Equal(each.from) && held.spec.To.Equal(each.to):
		seen := r.recordView(workspaceID, name, home, held)
		if view.Standing = seen.Standing; view.Standing == "" {
			view.Record = &seen
		} else {
			view.Frozen, view.Blockers = &seen, []string{seen.Standing}
		}
	case held != nil:
		view.Blockers = []string{AggregateOverlap}
	default:
		_, view.Blockers = r.attributionOf(workspaceID, name, home, host, each)
	}
	return view
}

func (r *Registry) AttributionRecords(workspaceID, name, hostID string) ([]AttributionView, error) {
	if _, built := r.tick(); !built || !validID(workspaceID) || !validID(name) || !validID(hostID) {
		return nil, ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil || home.assets[hostID] == nil {
		return nil, ErrNotFound
	}
	held := home.assets[hostID].records
	out := make([]AttributionView, 0, len(held))
	for _, each := range held {
		out = append(out, r.recordView(workspaceID, name, home, each))
	}
	sort.SliceStable(out, func(a, b int) bool {
		if !out[a].Attribution.From.Equal(out[b].Attribution.From) {
			return out[a].Attribution.From.Before(out[b].Attribution.From)
		}
		return out[a].Attribution.Revision < out[b].Attribution.Revision
	})
	return out, nil
}
