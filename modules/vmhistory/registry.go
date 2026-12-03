package vmhistory

import (
	"math/big"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type span struct {
	spec   Span
	print  string
	owner  *asset
	cpus   *big.Int
	memory *big.Int
	disk   *big.Int
	state  State
	reason VoidReason
}

type reading struct {
	spec   Reading
	print  string
	micro  *big.Int
	state  State
	reason VoidReason
}

func (held *reading) origins() []Origin { return held.spec.Origins }

type counter struct {
	spec     Counter
	print    string
	owner    *asset
	factor   *big.Int
	state    State
	reason   VoidReason
	readings map[int64]*reading
	live     []*reading
}

type asset struct {
	spec     Asset
	print    string
	spans    int
	live     []*span
	counters []*counter
	groups   []*meterGroup
	placed   int
	on       []*placement
	hosting  []*placement
	change   uint64
}

type source struct {
	assets     map[string]*asset
	spans      map[string]*span
	counters   map[string]*counter
	groups     map[string]*meterGroup
	placements map[string]*placement
	proposals  map[string]*proposal
	uuids      map[string][]*asset
	sequence   uint64
}

func newSource() *source {
	return &source{assets: map[string]*asset{}, spans: map[string]*span{}, counters: map[string]*counter{}, groups: map[string]*meterGroup{}, placements: map[string]*placement{}, proposals: map[string]*proposal{}, uuids: map[string][]*asset{}}
}

type Registry struct {
	mu         sync.Mutex
	built      bool
	limits     Limits
	clock      func() time.Time
	now        time.Time
	workspaces map[string]map[string]*source
	locks      map[string]*sync.Mutex
	pmu        sync.RWMutex
	versions   []*version
	pending    *version
	ports      Ports
}

func NewRegistry(limits Limits, clock func() time.Time) (*Registry, error) {
	if !limits.valid() || clock == nil {
		return nil, ErrInvalid
	}
	return &Registry{built: true, limits: limits.withDefaults(), clock: clock, workspaces: map[string]map[string]*source{}, locks: map[string]*sync.Mutex{}}, nil
}

func join(fields ...string) string {
	var out strings.Builder
	for _, field := range fields {
		out.WriteString(strconv.Itoa(len(field)))
		out.WriteByte(':')
		out.WriteString(field)
	}
	return out.String()
}

func instant(at time.Time) bool {
	return !at.IsZero() && at.Round(0).Nanosecond() == 0
}

func stamp(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return strconv.FormatInt(at.Unix(), 10)
}

func (home *source) touch(owner *asset) {
	home.sequence++
	owner.change = home.sequence
}

func (owner *asset) holds(from, to time.Time) bool {
	return !from.Before(owner.spec.Created) && (owner.spec.Deleted.IsZero() || !to.After(owner.spec.Deleted))
}

func lifetimesMeet(a, b Asset) bool {
	return (b.Deleted.IsZero() || a.Created.Before(b.Deleted)) && (a.Deleted.IsZero() || b.Created.Before(a.Deleted))
}

func uuidForm(text string) bool {
	if len(text) != 36 {
		return false
	}
	for index := 0; index < len(text); index++ {
		c := text[index]
		switch index {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
				return false
			}
		}
	}
	return true
}

func seenElsewhere(sources map[string]*source, name string, held *asset, spec Asset) bool {
	if spec.InstanceUUID == "" {
		return false
	}
	for other, home := range sources {
		if other == name {
			continue
		}
		for _, twin := range home.uuids[spec.InstanceUUID] {
			if twin != held && lifetimesMeet(twin.spec, spec) {
				return true
			}
		}
	}
	return false
}

func (home *source) index(held *asset, before string) {
	if before != "" {
		kept := home.uuids[before][:0]
		for _, twin := range home.uuids[before] {
			if twin != held {
				kept = append(kept, twin)
			}
		}
		home.uuids[before] = kept
		if len(kept) == 0 {
			delete(home.uuids, before)
		}
	}
	if id := held.spec.InstanceUUID; id != "" {
		home.uuids[id] = append(home.uuids[id], held)
	}
}

func (r *Registry) PutAsset(workspaceID, name string, spec Asset) error {
	now, built := r.tick()
	if !built || !validID(workspaceID) || !validID(name) || !validID(spec.ID) || (spec.Kind != VM && spec.Kind != Host) || spec.Revision < 1 || spec.Revision > maxNumber {
		return ErrInvalid
	}
	if !instant(spec.Created) || (!spec.Deleted.IsZero() && (!instant(spec.Deleted) || !spec.Deleted.After(spec.Created))) {
		return ErrInvalid
	}
	origin, formed := delivered(spec.Origins)
	if !formed || spec.InstanceUUID != "" && !uuidForm(spec.InstanceUUID) {
		return ErrInvalid
	}
	spec.Origins = []Origin{origin}
	spec.Created = spec.Created.UTC().Round(0)
	if !spec.Deleted.IsZero() {
		spec.Deleted = spec.Deleted.UTC().Round(0)
	}
	print := join(string(spec.Kind), stamp(spec.Created), stamp(spec.Deleted), spec.InstanceUUID)
	check := r.judge(workspaceID)
	sources, unlock := r.enter(workspaceID)
	if sources == nil {
		if spec.Created.After(now) || spec.Deleted.After(now) {
			return ErrRejected
		}
		var err error
		if sources, unlock, err = r.admit(workspaceID); err != nil {
			return err
		}
	}
	defer unlock()
	home := sources[name]
	var held *asset
	if home != nil {
		held = home.assets[spec.ID]
	}
	if held != nil && held.spec.Revision == spec.Revision {
		if held.print != print {
			return ErrConflict
		}
		if origins, added := check.add(held.spec.Origins, origin); added {
			held.spec.Origins = origins
			home.touch(held)
		}
		return nil
	}
	if held != nil && spec.Revision < held.spec.Revision {
		return ErrRejected
	}
	if spec.Created.After(now) || spec.Deleted.After(now) {
		return ErrRejected
	}
	if held != nil {
		revised := &asset{spec: spec}
		if count := len(held.live); count > 0 && !revised.holds(held.live[0].spec.From, held.live[count-1].spec.To) {
			return ErrRejected
		}
		for _, meter := range held.counters {
			if first, last, held := meter.reach(); meter.state == Live && held && !revised.holds(first, last) {
				return ErrRejected
			}
		}
		if !held.placementsWithin(revised) {
			return ErrRejected
		}
		if seenElsewhere(sources, name, held, spec) {
			return ErrSeenElsewhere
		}
		before := held.spec.InstanceUUID
		held.spec, held.print = spec, print
		home.index(held, before)
		home.touch(held)
		return nil
	}
	if home == nil && len(sources) >= r.limits.Sources || home != nil && len(home.assets) >= r.limits.Assets {
		return ErrLimit
	}
	if seenElsewhere(sources, name, nil, spec) {
		return ErrSeenElsewhere
	}
	if home == nil {
		home = newSource()
		sources[name] = home
	}
	held = &asset{spec: spec, print: print}
	home.assets[spec.ID] = held
	home.index(held, "")
	home.touch(held)
	return nil
}

func (r *Registry) spanOf(spec Span) (*span, bool) {
	if !validID(spec.ID) || !validID(spec.Asset) || (spec.Organization != "" && !validID(spec.Organization)) {
		return nil, false
	}
	if !instant(spec.From) || !instant(spec.To) || !spec.To.After(spec.From) {
		return nil, false
	}
	made := &span{spec: spec, state: Live}
	made.spec.From, made.spec.To = spec.From.UTC().Round(0), spec.To.UTC().Round(0)
	made.spec.Origins = copyOrigins(spec.Origins)
	if spec.CPUs != "" {
		count, formed := whole(spec.CPUs, maxCPUDigits)
		if !formed || count.Cmp(big.NewInt(maxCPUs)) > 0 {
			return nil, false
		}
		made.cpus = count
	}
	var formed, sized bool
	if made.memory, formed = bytesOf(spec.Memory); !formed {
		return nil, false
	}
	if made.disk, sized = bytesOf(spec.Disk); !sized {
		return nil, false
	}
	made.print = join(spec.Asset, stamp(made.spec.From), stamp(made.spec.To), "="+spec.CPUs, spec.Memory.Value, spec.Memory.Unit, spec.Disk.Value, spec.Disk.Unit, spec.Organization, string(spec.Basis))
	return made, true
}

func (r *Registry) PutSpan(workspaceID, name string, spec Span) (State, error) {
	now, built := r.tick()
	if !built || !validID(workspaceID) || !validID(name) || !spec.Basis.collected() {
		return "", ErrInvalid
	}
	origin, delivery := delivered(spec.Origins)
	made, formed := r.spanOf(spec)
	if !delivery || !formed {
		return "", ErrInvalid
	}
	check := r.judge(workspaceID)
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil || home.assets[spec.Asset] == nil {
		return "", ErrNotFound
	}
	if earlier := home.spans[spec.ID]; earlier != nil {
		if earlier.print != made.print {
			return "", ErrConflict
		}
		if origins, added := check.add(earlier.spec.Origins, origin); added && earlier.state == Live {
			earlier.spec.Origins = origins
			home.touch(earlier.owner)
		}
		return earlier.state, nil
	}
	return r.storeSpan(home, made, now, false)
}

func (r *Registry) storeSpan(home *source, made *span, now time.Time, dry bool) (State, error) {
	owner := home.assets[made.spec.Asset]
	if !owner.holds(made.spec.From, made.spec.To) || made.spec.To.After(now) {
		return "", ErrRejected
	}
	position := sort.Search(len(owner.live), func(index int) bool { return owner.live[index].spec.To.After(made.spec.From) })
	if position < len(owner.live) && owner.live[position].spec.From.Before(made.spec.To) {
		return "", ErrRejected
	}
	if owner.spans >= r.limits.Spans {
		return "", ErrLimit
	}
	if dry {
		return Live, nil
	}
	made.owner = owner
	owner.spans++
	owner.live = append(owner.live, nil)
	copy(owner.live[position+1:], owner.live[position:])
	owner.live[position] = made
	home.spans[made.spec.ID] = made
	home.touch(owner)
	return Live, nil
}

func (r *Registry) VoidSpan(workspaceID, name, id string, reason VoidReason) (State, error) {
	_, built := r.tick()
	if !built || !validID(workspaceID) || !validID(name) || !validID(id) || !reason.known() {
		return "", ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil || home.spans[id] == nil {
		return "", ErrNotFound
	}
	held := home.spans[id]
	if held.state == Voided {
		if held.reason != reason {
			return "", ErrConflict
		}
		return Voided, nil
	}
	if proposed(held.spec.Origins) {
		return "", ErrRejected
	}
	home.voidSpan(held, reason)
	return Voided, nil
}

func (home *source) voidSpan(held *span, reason VoidReason) {
	owner := held.owner
	position := sort.Search(len(owner.live), func(index int) bool { return !owner.live[index].spec.From.Before(held.spec.From) })
	owner.live = append(owner.live[:position], owner.live[position+1:]...)
	held.state, held.reason = Voided, reason
	home.touch(owner)
}

func (r *Registry) PutCounter(workspaceID, name string, spec Counter) (State, error) {
	_, built := r.tick()
	origin, delivery := delivered(spec.Origins)
	if !built || !validID(workspaceID) || !validID(name) || !spec.formed(r.limits) || !delivery {
		return "", ErrInvalid
	}
	spec.Origins = []Origin{origin}
	check := r.judge(workspaceID)
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil || home.assets[spec.Asset] == nil {
		return "", ErrNotFound
	}
	owner := home.assets[spec.Asset]
	print := join(spec.Asset, spec.Unit, strconv.FormatInt(spec.MaxGap, 10), string(spec.Quantity), string(spec.Kind), string(spec.Role), strconv.FormatInt(spec.Interval, 10), spec.Meter)
	if earlier := home.counters[spec.ID]; earlier != nil {
		if earlier.print != print {
			return "", ErrConflict
		}
		if origins, added := check.add(earlier.spec.Origins, origin); added && earlier.state == Live {
			earlier.spec.Origins = origins
			home.touch(owner)
		}
		return earlier.state, nil
	}
	if !owner.epochFits(spec) {
		return "", ErrRejected
	}
	if len(owner.counters) >= r.limits.Counters {
		return "", ErrLimit
	}
	made := &counter{spec: spec, print: print, owner: owner, factor: spec.factor(), state: Live, readings: map[int64]*reading{}}
	position := sort.Search(len(owner.counters), func(index int) bool { return owner.counters[index].spec.ID > spec.ID })
	owner.counters = append(owner.counters, nil)
	copy(owner.counters[position+1:], owner.counters[position:])
	owner.counters[position] = made
	home.counters[spec.ID] = made
	home.touch(owner)
	return Live, nil
}

func (r *Registry) VoidCounter(workspaceID, name, id string, reason VoidReason) (State, error) {
	_, built := r.tick()
	if !built || !validID(workspaceID) || !validID(name) || !validID(id) || !reason.known() {
		return "", ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil || home.counters[id] == nil {
		return "", ErrNotFound
	}
	held := home.counters[id]
	if held.state == Voided {
		if held.reason != reason {
			return "", ErrConflict
		}
		return Voided, nil
	}
	held.state, held.reason = Voided, reason
	home.touch(held.owner)
	return Voided, nil
}

func (meter *counter) position(at time.Time) int {
	return sort.Search(len(meter.live), func(index int) bool { return !meter.live[index].spec.At.Before(at) })
}

func (r *Registry) PutReadings(workspaceID, name, id string, specs []Reading) ([]State, error) {
	now, built := r.tick()
	if !built || !validID(workspaceID) || !validID(name) || !validID(id) || len(specs) == 0 {
		return nil, ErrInvalid
	}
	seen := map[int64]bool{}
	for _, spec := range specs {
		if _, delivery := delivered(spec.Origins); !delivery || !instant(spec.At) || seen[spec.At.Unix()] || spec.Generation < 1 || spec.Generation > maxNumber || spec.Revision < 1 || spec.Revision > maxNumber {
			return nil, ErrInvalid
		}
		if _, formed := microOf(spec.Value, million); !formed {
			return nil, ErrInvalid
		}
		seen[spec.At.Unix()] = true
	}
	check := r.judge(workspaceID)
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil || home.counters[id] == nil {
		return nil, ErrNotFound
	}
	if len(specs) > r.limits.Batch {
		return nil, ErrLimit
	}
	meter := home.counters[id]
	owner := meter.owner
	for _, spec := range specs {
		if !meter.spec.aligned(spec.At) {
			return nil, ErrInvalid
		}
	}
	states := make([]State, len(specs))
	made := make([]*reading, len(specs))
	grown := map[*reading][]Origin{}
	fresh, stale, added := 0, false, 0
	for index, spec := range specs {
		spec.At = spec.At.UTC().Round(0)
		spec.Origins = copyOrigins(spec.Origins)
		print := join(spec.Value, strconv.Itoa(spec.Generation))
		earlier := meter.readings[spec.At.Unix()]
		switch {
		case earlier != nil && earlier.spec.Revision == spec.Revision && earlier.print != print:
			return nil, ErrConflict
		case earlier != nil && earlier.spec.Revision == spec.Revision:
			states[index] = earlier.state
			if origins, grew := check.add(earlier.spec.Origins, spec.Origins[0]); grew && earlier.state == Live && meter.state == Live {
				grown[earlier] = origins
			}
			continue
		case earlier != nil && spec.Revision < earlier.spec.Revision:
			stale = true
		case earlier == nil:
			added++
		}
		micro, _ := microOf(spec.Value, meter.factor)
		made[index] = &reading{spec: spec, print: print, micro: micro, state: Live}
		states[index] = Live
		fresh++
	}
	if fresh == 0 {
		if len(grown) > 0 {
			for held, origins := range grown {
				held.spec.Origins = origins
			}
			home.touch(owner)
		}
		return states, nil
	}
	if stale || meter.state != Live {
		return nil, ErrRejected
	}
	replaced := map[int64]bool{}
	for _, entry := range made {
		if entry == nil {
			continue
		}
		if !owner.holds(meter.spec.opens(entry.spec.At), entry.spec.At) || entry.spec.At.After(now) {
			return nil, ErrRejected
		}
		replaced[entry.spec.At.Unix()] = true
	}
	next := make([]*reading, 0, len(meter.live)+fresh)
	for _, kept := range meter.live {
		if !replaced[kept.spec.At.Unix()] {
			next = append(next, kept)
		}
	}
	for _, entry := range made {
		if entry != nil {
			next = append(next, entry)
		}
	}
	sort.Slice(next, func(a, b int) bool { return next[a].spec.At.Before(next[b].spec.At) })
	for index := 1; index < len(next); index++ {
		if next[index].spec.Generation < next[index-1].spec.Generation {
			return nil, ErrRejected
		}
	}
	if !owner.epochsApart(meter, next) {
		return nil, ErrRejected
	}
	if len(meter.readings)+added > r.limits.Readings {
		return nil, ErrLimit
	}
	for _, entry := range made {
		if entry != nil {
			meter.readings[entry.spec.At.Unix()] = entry
		}
	}
	for held, origins := range grown {
		held.spec.Origins = origins
	}
	meter.live = next
	home.touch(owner)
	return states, nil
}

func (r *Registry) VoidReading(workspaceID, name, id string, at time.Time, revision int, reason VoidReason) (State, error) {
	_, built := r.tick()
	if !built || !validID(workspaceID) || !validID(name) || !validID(id) || !instant(at) || revision < 1 || revision > maxNumber || !reason.known() {
		return "", ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil || home.counters[id] == nil || home.counters[id].readings[at.Unix()] == nil {
		return "", ErrNotFound
	}
	meter := home.counters[id]
	held := meter.readings[at.Unix()]
	if held.state == Voided && held.spec.Revision == revision {
		if held.reason != reason {
			return "", ErrConflict
		}
		return Voided, nil
	}
	if meter.state != Live || held.spec.Revision != revision {
		return "", ErrRejected
	}
	position := meter.position(held.spec.At)
	meter.live = append(meter.live[:position], meter.live[position+1:]...)
	held.state, held.reason = Voided, reason
	home.touch(meter.owner)
	return Voided, nil
}
