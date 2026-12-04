package vmhistory

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"time"
)

const (
	ProposeAggregate ProposalKind = "aggregate"

	AggregateOverlap    = "aggregate_overlap"
	AggregateMisaligned = "aggregate_misaligned"
	FactsChanged        = "facts_changed"
	AggregateNotDue     = "aggregate_not_due"
	SupersededPending   = "superseded_pending"
)

var (
	ErrOverlap      = fmt.Errorf("%w: aggregate_overlap", ErrRejected)
	ErrMisaligned   = fmt.Errorf("%w: aggregate_misaligned", ErrRejected)
	ErrFactsChanged = fmt.Errorf("%w: facts_changed", ErrRejected)
	ErrNotDue       = errors.New("aggregate_not_due")
	ErrRunning      = errors.New("collection_running")
)

type Aggregate struct {
	Asset      string    `json:",omitempty"`
	Day        string    `json:",omitempty"`
	Zone       string    `json:",omitempty"`
	From       time.Time `json:",omitempty"`
	To         time.Time `json:",omitempty"`
	Revision   int       `json:",omitempty"`
	Supersedes string    `json:",omitempty"`
	Result     *Result   `json:",omitempty"`
}

type AggregateState string

const (
	AggregateApproved   AggregateState = "approved"
	AggregateSuperseded AggregateState = "superseded"
)

type AggregateView struct {
	ID        string
	Aggregate Aggregate
	State     AggregateState
	Standing  string `json:",omitempty"`
	Proposer  string
	Approver  string
	Approved  time.Time
}

type DayView struct {
	Day       string `json:",omitempty"`
	Zone      string
	From      time.Time
	To        time.Time
	Aggregate string `json:",omitempty"`
	Revision  int    `json:",omitempty"`
	Standing  string `json:",omitempty"`
	Result    Result
	Frozen    *Result `json:",omitempty"`
}

type aggregate struct {
	id    string
	spec  Aggregate
	owner *asset
	state AggregateState
}

func copyResult(given Result) Result {
	data, err := json.Marshal(given)
	if err != nil {
		return Result{}
	}
	var out Result
	if json.Unmarshal(data, &out) != nil {
		return Result{}
	}
	return out
}

func (a Aggregate) copied() Aggregate {
	made := a
	if a.Result != nil {
		held := copyResult(*a.Result)
		made.Result = &held
	}
	return made
}

func printOf(given Result) string {
	given.Sequence, given.Change = 0, 0
	data, _ := json.Marshal(given)
	return string(data)
}

func withheld(frozen Result, standing string) Result {
	out := Result{Asset: frozen.Asset, WindowStart: frozen.WindowStart, WindowEnd: frozen.WindowEnd, Window: frozen.Window, Profile: frozen.Profile,
		Configuration: Configuration{Result: Incomplete, Reasons: []string{standing}, Uncovered: frozen.Window}, Energy: Energy{Result: Incomplete, Reasons: []string{standing}, Uncovered: frozen.Window}}
	for _, used := range frozen.Used {
		out.Used = append(out.Used, Measured{Quantity: used.Quantity, Unit: used.Unit, Result: Incomplete, Reasons: []string{standing}, Uncovered: frozen.Window})
	}
	return out
}

func (a Aggregate) formed() bool {
	date, err := time.Parse(time.DateOnly, a.Day)
	if err != nil || date.Format(time.DateOnly) != a.Day || !validID(a.Asset) || !zoneName(a.Zone) || !instant(a.From) || !instant(a.To) || !a.To.After(a.From) || a.To.Sub(a.From) > 26*time.Hour {
		return false
	}
	if a.Revision < 1 || (a.Revision == 1) != (a.Supersedes == "") || a.Supersedes != "" && !validID(a.Supersedes) || a.Result == nil {
		return false
	}
	return a.Result.Asset == a.Asset && a.Result.Profile >= 1 && slices.Contains([]string{Complete, Settled, Incomplete, NotApplicable}, a.Result.Energy.Result)
}

func (owner *asset) aligned(from, to time.Time) bool {
	for _, edge := range []time.Time{from, to} {
		unix := edge.Unix()
		if unix%settleGrid != 0 {
			return false
		}
		for _, meter := range owner.counters {
			if meter.state == Live && meter.spec.Interval > 0 && unix%meter.spec.Interval != 0 {
				return false
			}
		}
	}
	return true
}

func (owner *asset) approvedOver(from, to time.Time) []*aggregate {
	var out []*aggregate
	for _, held := range owner.aggregates {
		if held.state == AggregateApproved && held.spec.From.Before(to) && from.Before(held.spec.To) {
			out = append(out, held)
		}
	}
	return out
}

func (home *source) overlapping(owner *asset, id string, stated Aggregate) error {
	for _, held := range owner.approvedOver(stated.From, stated.To) {
		if held.id == stated.Supersedes && held.spec.From.Equal(stated.From) && held.spec.To.Equal(stated.To) && stated.Revision == held.spec.Revision+1 {
			continue
		}
		return ErrOverlap
	}
	if stated.Supersedes != "" {
		if prior := home.aggregates[stated.Supersedes]; prior == nil || prior.owner != owner || prior.state != AggregateApproved {
			return ErrFactsChanged
		}
	}
	for _, held := range home.proposals {
		other := held.spec.Aggregate
		if held.state == ProposalPending && held.spec.Kind == ProposeAggregate && held.spec.ID != id && other.Asset == stated.Asset && other.From.Before(stated.To) && stated.From.Before(other.To) {
			return ErrOverlap
		}
	}
	return nil
}

func temporary(given Result) error {
	reasons := slices.Concat(given.Configuration.Reasons, given.Energy.Reasons)
	for _, used := range given.Used {
		reasons = append(reasons, used.Reasons...)
	}
	switch {
	case slices.Contains(reasons, string(Running)):
		return ErrRunning
	case slices.Contains(reasons, string(Unavailable)):
		return ErrUnavailable
	}
	return nil
}

func (r *Registry) collected(workspaceID, name string, streams []string, to time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	stored := r.marks[workspaceID]
	if stored == nil {
		return false
	}
	for _, stream := range streams {
		held, found := stored.latest[markKey(name, Stream(stream))]
		if !found || held.To.Before(to) {
			return false
		}
	}
	return true
}

func (r *Registry) recompute(workspaceID, name string, home *source, owner *asset, from, to time.Time, number int) (Result, bool) {
	profile, found := r.profileAt(number)
	if !found {
		return Result{}, false
	}
	return r.usageOf(workspaceID, name, home, owner, from, to, gaugeFrom(profile, number), r.judge(workspaceID)), true
}

func (r *Registry) standing(workspaceID, name string, home *source, held *aggregate) string {
	if held.owner.evictedOver(held.spec.From, held.spec.To) {
		return RawEvicted
	}
	current, found := r.recompute(workspaceID, name, home, held.owner, held.spec.From, held.spec.To, held.spec.Result.Profile)
	if err := temporary(current); found && err != nil {
		return err.Error()
	}
	if !found || printOf(current) != printOf(*held.spec.Result) {
		return SupersededPending
	}
	return ""
}

func (r *Registry) checkAggregate(workspaceID, name string, home *source, id string, stated Aggregate, now time.Time) error {
	owner := home.assets[stated.Asset]
	if owner == nil {
		return ErrNotFound
	}
	if err := home.overlapping(owner, id, stated); err != nil {
		return err
	}
	if owner.evictedOver(stated.From, stated.To) {
		return ErrEvicted
	}
	if r.replaying.Load() {
		return nil
	}
	if !owner.aligned(stated.From, stated.To) {
		return ErrMisaligned
	}
	profile, number := r.activeProfile()
	if number != stated.Result.Profile {
		return ErrFactsChanged
	}
	if now.Before(stated.To.Add(time.Duration(profile.SealAfterHours) * time.Hour)) {
		return ErrNotDue
	}
	if !r.collected(workspaceID, name, profile.Streams, stated.To) {
		return ErrRunning
	}
	current, _ := r.recompute(workspaceID, name, home, owner, stated.From, stated.To, number)
	if err := temporary(current); err != nil {
		return err
	}
	if printOf(current) != printOf(*stated.Result) {
		return ErrFactsChanged
	}
	if stated.Supersedes != "" && r.standing(workspaceID, name, home, home.aggregates[stated.Supersedes]) == "" {
		return ErrOverlap
	}
	return nil
}

func (home *source) storeAggregate(p Proposal) {
	stated := p.Aggregate.copied()
	owner := home.assets[stated.Asset]
	if prior := home.aggregates[stated.Supersedes]; prior != nil {
		prior.state = AggregateSuperseded
	}
	held := &aggregate{id: p.ID, spec: stated, owner: owner, state: AggregateApproved}
	owner.aggregates = append(owner.aggregates, held)
	home.aggregates[p.ID] = held
}

func (r *Registry) ProposeAggregate(workspaceID, name, id, assetID, day, proposer string) (ProposalView, error) {
	now, built := r.tick()
	date, err := time.Parse(time.DateOnly, day)
	if !built || !validID(workspaceID) || !validID(name) || !validID(id) || !validID(assetID) || !validID(proposer) || err != nil || date.Format(time.DateOnly) != day {
		return ProposalView{}, ErrInvalid
	}
	if r.stopped() {
		return ProposalView{}, ErrJournal
	}
	profile, number := r.activeProfile()
	if number == 0 {
		return ProposalView{}, ErrRejected
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil {
		return ProposalView{}, ErrNotFound
	}
	if earlier := home.proposals[id]; earlier != nil {
		if earlier.proposer != proposer || earlier.spec.Kind != ProposeAggregate || earlier.spec.Aggregate.Asset != assetID || earlier.spec.Aggregate.Day != day || earlier.state != ProposalPending && earlier.state != ProposalApproved {
			return ProposalView{}, ErrConflict
		}
		return earlier.view(), nil
	}
	owner := home.assets[assetID]
	if owner == nil {
		return ProposalView{}, ErrNotFound
	}
	edges, err := r.dayOf(workspaceID, date)
	if err != nil {
		return ProposalView{}, err
	}
	stated := Aggregate{Asset: assetID, Day: day, Zone: edges.zone, From: edges.from, To: edges.to, Revision: 1}
	for _, held := range owner.approvedOver(edges.from, edges.to) {
		if held.spec.From.Equal(edges.from) && held.spec.To.Equal(edges.to) {
			stated.Revision, stated.Supersedes = held.spec.Revision+1, held.id
		}
	}
	result := r.usageOf(workspaceID, name, home, owner, edges.from, edges.to, gaugeFrom(profile, number), r.judge(workspaceID))
	stated.Result = &result
	p := Proposal{ID: id, Kind: ProposeAggregate, Aggregate: &stated}
	if size, err := sizeOf(Op{Kind: OpProposal, At: now, Workspace: workspaceID, Source: name, Proposal: &p, Actor: proposer}); err != nil || size > RecordBound {
		return ProposalView{}, ErrLimit
	}
	if err := r.checkAggregate(workspaceID, name, home, id, stated, now); err != nil {
		return ProposalView{}, err
	}
	return r.record(workspaceID, name, home, p, proposer, now)
}

func (r *Registry) aggregateView(workspaceID, name string, home *source, held *aggregate) AggregateView {
	out := AggregateView{ID: held.id, Aggregate: held.spec.copied(), State: held.state}
	if decided := home.proposals[held.id]; decided != nil {
		out.Proposer, out.Approver, out.Approved = decided.proposer, decided.approver, decided.decided
	}
	if held.state == AggregateApproved {
		out.Standing = r.standing(workspaceID, name, home, held)
	}
	return out
}

func (r *Registry) Aggregates(workspaceID, name, id string) ([]AggregateView, error) {
	if _, built := r.tick(); !built || !validID(workspaceID) || !validID(name) || !validID(id) {
		return nil, ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil || home.assets[id] == nil {
		return nil, ErrNotFound
	}
	held := home.assets[id].aggregates
	out := make([]AggregateView, 0, len(held))
	for _, each := range held {
		out = append(out, r.aggregateView(workspaceID, name, home, each))
	}
	sort.SliceStable(out, func(a, b int) bool {
		if !out[a].Aggregate.From.Equal(out[b].Aggregate.From) {
			return out[a].Aggregate.From.Before(out[b].Aggregate.From)
		}
		return out[a].Aggregate.Revision < out[b].Aggregate.Revision
	})
	return out, nil
}

func (r *Registry) Days(workspaceID, name, id, first, last string) ([]DayView, error) {
	_, built := r.tick()
	head, headErr := time.Parse(time.DateOnly, first)
	tail, tailErr := time.Parse(time.DateOnly, last)
	if !built || !validID(workspaceID) || !validID(name) || !validID(id) || headErr != nil || tailErr != nil || head.Format(time.DateOnly) != first || tail.Format(time.DateOnly) != last || tail.Before(head) {
		return nil, ErrInvalid
	}
	settings := r.gauge()
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil || home.assets[id] == nil {
		return nil, ErrNotFound
	}
	owner := home.assets[id]
	pieces, err := r.pieces(workspaceID, head, tail)
	if err != nil {
		return nil, err
	}
	out := make([]DayView, 0, len(pieces))
	for _, each := range pieces {
		out = append(out, r.dayView(workspaceID, name, home, owner, each, settings))
	}
	return out, nil
}

func (r *Registry) dayView(workspaceID, name string, home *source, owner *asset, each piece, settings gauge) DayView {
	view := DayView{Day: each.day, Zone: each.zone, From: each.from, To: each.to}
	covering := owner.approvedOver(each.from, each.to)
	switch {
	case len(covering) == 1 && covering[0].spec.From.Equal(each.from) && covering[0].spec.To.Equal(each.to):
		held := covering[0]
		view.Aggregate, view.Revision, view.Result = held.id, held.spec.Revision, copyResult(*held.spec.Result)
		if view.Standing = r.standing(workspaceID, name, home, held); view.Standing != "" {
			frozen := view.Result
			view.Frozen, view.Result = &frozen, withheld(frozen, view.Standing)
		}
	case len(covering) > 0:
		view.Result = Result{Asset: owner.spec.ID, WindowStart: each.from, WindowEnd: each.to, Window: int64(each.to.Sub(each.from) / time.Second), Profile: settings.version,
			Configuration: Configuration{Result: Incomplete, Reasons: []string{AggregateOverlap}}, Energy: Energy{Result: Incomplete, Reasons: []string{AggregateOverlap}}}
	default:
		view.Result = r.usageOf(workspaceID, name, home, owner, each.from, each.to, settings, r.judge(workspaceID))
	}
	return view
}
