package vmhistory

import (
	"fmt"
	"math/big"
	"slices"
	"sort"
	"strings"
)

type mAsset struct {
	kind             AssetKind
	created, deleted int64
	revision         int
	change           uint64
	origins          []string
}

type mSpan struct {
	id, asset, print string
	from, to         int64
	values           [3]*big.Int
	organization     string
	voided           bool
	reason           VoidReason
	basis            Basis
	origins          []string
}

type mCounter struct {
	id, asset, print string
	gap              int64
	factor           int64
	spec             Counter
	voided           bool
	reason           VoidReason
	origins          []string
}

type mGroup struct {
	spec   MeterGroup
	print  string
	voided bool
	reason VoidReason
}

type mReading struct {
	counter    string
	at         int64
	text       string
	micro      *big.Int
	generation int
	revision   int
	voided     bool
	reason     VoidReason
	origins    []string
}

type world struct {
	limits   Limits
	now      int64
	assets   map[string]*mAsset
	spans    []*mSpan
	counters []*mCounter
	readings []*mReading
	groups   []*mGroup
	sequence uint64
	port     collections
	grew     int
	held     int
}

func newWorld(limits Limits, now int64) *world {
	return &world{limits: limits, now: now, assets: map[string]*mAsset{}, port: collections{}}
}

func (w *world) standing(origins []string) Standing {
	found := map[Standing]bool{}
	for _, origin := range origins {
		answer := w.port.Standing("ws1", origin)
		if answer == Effective {
			return Effective
		}
		found[answer] = true
	}
	for _, standing := range []Standing{Running, Unavailable, Superseded, NotCountable} {
		if found[standing] && !(standing == Superseded && found[NotCountable]) {
			return standing
		}
	}
	return NotCountable
}

func (w *world) grow(origins []string, given string) ([]string, bool) {
	if slices.Contains(origins, given) {
		return nil, false
	}
	if w.standing(origins) == Effective {
		w.held++
		return nil, false
	}
	w.grew++
	out := append(append([]string(nil), origins...), given)
	if len(out) > 4 {
		out = out[len(out)-4:]
	}
	return out, true
}

type verdicts map[Standing]bool

func (v verdicts) note(w *world, origins []string) {
	if standing := w.standing(origins); standing != Effective {
		v[standing] = true
	}
}

func (v verdicts) reasons() []string {
	var out []string
	for _, standing := range []Standing{Running, Unavailable, Superseded, NotCountable} {
		if v[standing] {
			out = append(out, string(standing))
		}
	}
	return out
}

func (w *world) touch(asset string) {
	w.sequence++
	w.assets[asset].change = w.sequence
}

func (w *world) span(id string) *mSpan {
	for _, held := range w.spans {
		if held.id == id {
			return held
		}
	}
	return nil
}

func (w *world) counter(id string) *mCounter {
	for _, held := range w.counters {
		if held.id == id {
			return held
		}
	}
	return nil
}

func (w *world) reading(counter string, at int64) *mReading {
	for _, held := range w.readings {
		if held.counter == counter && held.at == at {
			return held
		}
	}
	return nil
}

func (w *world) live(counter string) []*mReading {
	var out []*mReading
	for _, held := range w.readings {
		if held.counter == counter && !held.voided {
			out = append(out, held)
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].at < out[b].at })
	return out
}

func within(created, deleted, from, to int64) bool {
	return from >= created && (deleted < 0 || to <= deleted)
}

func (w *world) putAsset(id string, kind AssetKind, created, deleted int64, revision int, origin string) error {
	if (kind != VM && kind != Host) || revision < 1 || (deleted >= 0 && deleted <= created) || origin == "" {
		return ErrInvalid
	}
	held := w.assets[id]
	if held != nil && held.revision == revision {
		if held.kind != kind || held.created != created || held.deleted != deleted {
			return ErrConflict
		}
		if origins, grew := w.grow(held.origins, origin); grew {
			held.origins = origins
			w.touch(id)
		}
		return nil
	}
	if held != nil && revision < held.revision {
		return ErrRejected
	}
	if created > w.now || deleted > w.now {
		return ErrRejected
	}
	if held != nil {
		for _, span := range w.spans {
			if span.asset == id && !span.voided && !within(created, deleted, span.from, span.to) {
				return ErrRejected
			}
		}
		for _, counter := range w.counters {
			if counter.asset != id || counter.voided {
				continue
			}
			for _, reading := range w.live(counter.id) {
				if !within(created, deleted, reading.at-counter.spec.Interval, reading.at) {
					return ErrRejected
				}
			}
		}
		held.kind, held.created, held.deleted, held.revision, held.origins = kind, created, deleted, revision, []string{origin}
		w.touch(id)
		return nil
	}
	if len(w.assets) >= w.limits.Assets {
		return ErrLimit
	}
	w.assets[id] = &mAsset{kind: kind, created: created, deleted: deleted, revision: revision, origins: []string{origin}}
	w.touch(id)
	return nil
}

var modelUnits = map[string]int64{"B": 1, "kB": 1000, "KiB": 1024}

func modelValue(text, unit string) (*big.Int, bool) {
	if text == "" && unit == "" {
		return nil, true
	}
	factor, known := modelUnits[unit]
	var number int64
	if _, err := fmt.Sscanf(text, "%d", &number); err != nil || !known || fmt.Sprint(number) != text || number < 0 {
		return nil, false
	}
	return big.NewInt(number * factor), true
}

func (w *world) putSpan(spec Span, from, to int64) (State, error) {
	if to <= from || len(spec.Origins) != 1 || !slices.Contains([]Basis{"", BasisEvent, BasisBracketed, BasisExtended}, spec.Basis) {
		return "", ErrInvalid
	}
	made := &mSpan{id: spec.ID, asset: spec.Asset, from: from, to: to, organization: spec.Organization, basis: spec.Basis, origins: []string{spec.Origins[0].Collection}}
	var formed [3]bool
	made.values[0], formed[0] = modelValue(spec.CPUs, map[bool]string{true: "", false: "B"}[spec.CPUs == ""])
	made.values[1], formed[1] = modelValue(spec.Memory.Value, spec.Memory.Unit)
	made.values[2], formed[2] = modelValue(spec.Disk.Value, spec.Disk.Unit)
	if !formed[0] || !formed[1] || !formed[2] {
		return "", ErrInvalid
	}
	made.print = fmt.Sprintf("%s|%d|%d|%s|%+v|%+v|%s|%s", spec.Asset, from, to, spec.CPUs, spec.Memory, spec.Disk, spec.Organization, spec.Basis)
	owner := w.assets[spec.Asset]
	if owner == nil {
		return "", ErrNotFound
	}
	if earlier := w.span(spec.ID); earlier != nil {
		if earlier.print != made.print {
			return "", ErrConflict
		}
		if origins, grew := w.grow(earlier.origins, made.origins[0]); grew && !earlier.voided {
			earlier.origins = origins
			w.touch(earlier.asset)
		}
		return map[bool]State{true: Voided, false: Live}[earlier.voided], nil
	}
	if !within(owner.created, owner.deleted, from, to) || to > w.now {
		return "", ErrRejected
	}
	count := 0
	for _, other := range w.spans {
		if other.asset != spec.Asset {
			continue
		}
		count++
		if !other.voided && from < other.to && other.from < to {
			return "", ErrRejected
		}
	}
	if count >= w.limits.Spans {
		return "", ErrLimit
	}
	w.spans = append(w.spans, made)
	w.touch(spec.Asset)
	return Live, nil
}

func (w *world) voidSpan(id string, reason VoidReason) (State, error) {
	if !reason.known() {
		return "", ErrInvalid
	}
	held := w.span(id)
	switch {
	case held == nil:
		return "", ErrNotFound
	case held.voided && held.reason != reason:
		return "", ErrConflict
	case held.voided:
		return Voided, nil
	}
	held.voided, held.reason = true, reason
	w.touch(held.asset)
	return Voided, nil
}

var (
	modelFactors = map[Quantity]map[string]int64{
		QuantityEnergy:     {"J": 1, "kJ": 1000, "MJ": 1000000, "Wh": 3600, "kWh": 3600000, "MWh": 3600000000},
		QuantityPower:      {"W": 1, "kW": 1000},
		QuantityCPUUsed:    {"MHz": 1, "GHz": 1000},
		QuantityMemoryUsed: {"B": 1, "kB": 1000, "KiB": 1024, "MiB": 1048576},
	}
	modelKinds  = map[Quantity][]CounterKind{QuantityEnergy: {KindCumulative, KindInterval}, QuantityPower: {KindLevel}, QuantityCPUUsed: {KindLevel}, QuantityMemoryUsed: {KindLevel}}
	modelGroups = map[Quantity]string{QuantityEnergy: "energy", QuantityPower: "energy", QuantityCPUUsed: "cpu_used", QuantityMemoryUsed: "memory_used"}
)

func modelFormed(spec Counter, limits Limits) int64 {
	factor := modelFactors[spec.Quantity][spec.Unit]
	kinds, roles := modelKinds[spec.Quantity], map[Role]bool{"": true, RolePrimary: true, RoleRedundant: true, RoleEstimate: true}
	known := false
	for _, kind := range kinds {
		known = known || kind == spec.Kind
	}
	interval := spec.Interval == 0
	if spec.Kind != KindCumulative {
		interval = spec.Interval > 0 && 86400%spec.Interval == 0
	}
	if factor == 0 || !known || !roles[spec.Role] || !interval || spec.MaxGap < 1 || spec.MaxGap > limits.MaxGap || spec.ID == "" || spec.Asset == "" || (spec.Meter != "" && spec.Meter != "m1") {
		return 0
	}
	return factor
}

func (w *world) putCounter(spec Counter) (State, error) {
	factor := modelFormed(spec, w.limits)
	if factor == 0 || len(spec.Origins) != 1 {
		return "", ErrInvalid
	}
	origin := spec.Origins[0].Collection
	if w.assets[spec.Asset] == nil {
		return "", ErrNotFound
	}
	bare := spec
	bare.Origins = nil
	print := fmt.Sprintf("%+v", bare)
	if earlier := w.counter(spec.ID); earlier != nil {
		if earlier.print != print {
			return "", ErrConflict
		}
		if origins, grew := w.grow(earlier.origins, origin); grew && !earlier.voided {
			earlier.origins = origins
			w.touch(earlier.asset)
		}
		return map[bool]State{true: Voided, false: Live}[earlier.voided], nil
	}
	count := 0
	for _, other := range w.counters {
		if other.asset != spec.Asset {
			continue
		}
		count++
		if mine, theirs := spec, other.spec; spec.Meter != "" && !other.voided && theirs.Meter == spec.Meter {
			mine.ID, theirs.ID, mine.Origins, theirs.Origins = "", "", nil, nil
			if fmt.Sprintf("%+v", mine) != fmt.Sprintf("%+v", theirs) {
				return "", ErrRejected
			}
		}
	}
	if count >= w.limits.Counters {
		return "", ErrLimit
	}
	w.counters = append(w.counters, &mCounter{id: spec.ID, asset: spec.Asset, print: print, gap: spec.MaxGap, factor: factor, spec: bare, origins: []string{origin}})
	w.touch(spec.Asset)
	return Live, nil
}

func (w *world) voidCounter(id string, reason VoidReason) (State, error) {
	if !reason.known() {
		return "", ErrInvalid
	}
	held := w.counter(id)
	switch {
	case held == nil:
		return "", ErrNotFound
	case held.voided && held.reason != reason:
		return "", ErrConflict
	case held.voided:
		return Voided, nil
	}
	held.voided, held.reason = true, reason
	w.touch(held.asset)
	return Voided, nil
}

func modelMicro(text string, factor int64) (*big.Int, bool) {
	value, read := new(big.Rat).SetString(text)
	if !read || strings.ContainsAny(text, "eE-+/ ") || strings.HasSuffix(text, ".") || strings.HasPrefix(text, ".") {
		return nil, false
	}
	value.Mul(value, big.NewRat(1000000*factor, 1))
	if !value.IsInt() {
		return nil, false
	}
	return value.Num(), true
}

type mInput struct {
	at         int64
	text       string
	generation int
	revision   int
	origin     string
}

func (w *world) putReadings(id string, batch []mInput) ([]State, error) {
	if len(batch) == 0 {
		return nil, ErrInvalid
	}
	seen := map[int64]bool{}
	for _, input := range batch {
		if _, formed := modelMicro(input.text, 1); !formed || seen[input.at] || input.generation < 1 || input.revision < 1 || input.origin == "" {
			return nil, ErrInvalid
		}
		seen[input.at] = true
	}
	meter := w.counter(id)
	if meter == nil {
		return nil, ErrNotFound
	}
	if len(batch) > w.limits.Batch {
		return nil, ErrLimit
	}
	owner := w.assets[meter.asset]
	for _, input := range batch {
		if meter.spec.Kind != KindCumulative && input.at%meter.spec.Interval != 0 {
			return nil, ErrInvalid
		}
	}
	states := make([]State, len(batch))
	var fresh []mInput
	grown := map[*mReading][]string{}
	stale, added := false, 0
	for index, input := range batch {
		earlier := w.reading(id, input.at)
		states[index] = Live
		switch {
		case earlier != nil && earlier.revision == input.revision && (earlier.text != input.text || earlier.generation != input.generation):
			return nil, ErrConflict
		case earlier != nil && earlier.revision == input.revision:
			states[index] = map[bool]State{true: Voided, false: Live}[earlier.voided]
			if origins, grew := w.grow(earlier.origins, input.origin); grew && !earlier.voided && !meter.voided {
				grown[earlier] = origins
			}
			continue
		case earlier != nil && input.revision < earlier.revision:
			stale = true
		case earlier == nil:
			added++
		}
		fresh = append(fresh, input)
	}
	if len(fresh) == 0 {
		for held, origins := range grown {
			held.origins = origins
		}
		if len(grown) > 0 {
			w.touch(meter.asset)
		}
		return states, nil
	}
	if stale || meter.voided {
		return nil, ErrRejected
	}
	after := map[int64]int{}
	for _, held := range w.live(id) {
		after[held.at] = held.generation
	}
	for _, input := range fresh {
		if !within(owner.created, owner.deleted, input.at-meter.spec.Interval, input.at) || input.at > w.now {
			return nil, ErrRejected
		}
		after[input.at] = input.generation
	}
	times := make([]int64, 0, len(after))
	for at := range after {
		times = append(times, at)
	}
	sort.Slice(times, func(a, b int) bool { return times[a] < times[b] })
	for index := 1; index < len(times); index++ {
		if after[times[index]] < after[times[index-1]] {
			return nil, ErrRejected
		}
	}
	if len(times) > 0 && !w.epochsApart(meter, times[0]-meter.spec.Interval, times[len(times)-1]) {
		return nil, ErrRejected
	}
	stored := 0
	for _, held := range w.readings {
		if held.counter == id {
			stored++
		}
	}
	if stored+added > w.limits.Readings {
		return nil, ErrLimit
	}
	for _, input := range fresh {
		micro, _ := modelMicro(input.text, meter.factor)
		made := &mReading{counter: id, at: input.at, text: input.text, micro: micro, generation: input.generation, revision: input.revision, origins: []string{input.origin}}
		if earlier := w.reading(id, input.at); earlier != nil {
			*earlier = *made
			continue
		}
		w.readings = append(w.readings, made)
	}
	for held, origins := range grown {
		held.origins = origins
	}
	w.touch(meter.asset)
	return states, nil
}

func (w *world) epochsApart(meter *mCounter, from, to int64) bool {
	if meter.spec.Meter == "" {
		return true
	}
	for _, other := range w.counters {
		if other == meter || other.voided || other.asset != meter.asset || other.spec.Meter != meter.spec.Meter {
			continue
		}
		live := w.live(other.id)
		if len(live) == 0 {
			continue
		}
		first, last := live[0].at-other.spec.Interval, live[len(live)-1].at
		switch {
		case to < first || last < from:
		case to == first && to%86400 == 0:
		case last == from && last%86400 == 0:
		default:
			return false
		}
	}
	return true
}

func (w *world) voidReading(id string, at int64, revision int, reason VoidReason) (State, error) {
	if revision < 1 || !reason.known() {
		return "", ErrInvalid
	}
	meter := w.counter(id)
	if meter == nil || w.reading(id, at) == nil {
		return "", ErrNotFound
	}
	held := w.reading(id, at)
	if held.voided && held.revision == revision {
		if held.reason != reason {
			return "", ErrConflict
		}
		return Voided, nil
	}
	if meter.voided || held.revision != revision {
		return "", ErrRejected
	}
	held.voided, held.reason = true, reason
	w.touch(meter.asset)
	return Voided, nil
}

type mSegment struct {
	from, to int64
	kind     string
	energy   *big.Int
	meter    string
	ends     []*mReading
}

func (w *world) segmentsOf(meter *mCounter) []mSegment {
	var out []mSegment
	live := w.live(meter.id)
	if meter.spec.Kind != KindCumulative {
		for _, held := range live {
			amount := new(big.Int).Set(held.micro)
			if meter.spec.Kind == KindLevel {
				amount.Mul(amount, big.NewInt(meter.spec.Interval))
			}
			out = append(out, mSegment{from: held.at - meter.spec.Interval, to: held.at, kind: "paired", energy: amount, meter: meter.id, ends: []*mReading{held}})
		}
		return out
	}
	for index := 1; index < len(live); index++ {
		a, b := live[index-1], live[index]
		part := mSegment{from: a.at, to: b.at, meter: meter.id, kind: "paired", energy: new(big.Int).Sub(b.micro, a.micro), ends: []*mReading{a, b}}
		switch {
		case a.generation != b.generation:
			part.kind = CounterReset
		case part.energy.Sign() < 0:
			part.kind = CounterDecrease
		case b.at-a.at > meter.gap:
			part.kind = CounterGap
		}
		out = append(out, part)
	}
	return out
}

func (w *world) segments(asset string) (out []mSegment, meters []string) {
	for _, meter := range w.counters {
		if meter.asset != asset || meter.voided {
			continue
		}
		meters = append(meters, meter.id)
		out = append(out, w.segmentsOf(meter)...)
	}
	sort.Strings(meters)
	return out, meters
}

func microText(value *big.Int) string {
	text := new(big.Rat).SetFrac(value, big.NewInt(1000000)).FloatString(6)
	return strings.TrimRight(strings.TrimRight(text, "0"), ".")
}

func modelWattHours(joules *big.Int) string {
	if new(big.Int).Mod(joules, big.NewInt(3600)).Sign() != 0 {
		return ""
	}
	return microText(new(big.Int).Quo(joules, big.NewInt(3600)))
}

type mFigure struct {
	meter   *mCounter
	sum     *big.Int
	seconds int64
	counted bool
	full    bool
}

type mOutcome struct {
	result             string
	reasons            []string
	covered, uncovered int64
	figures            []mFigure
	total              *big.Int
}

func (w *world) class(meter *mCounter) string {
	for _, group := range w.groups {
		if !group.voided && group.spec.Additive && group.spec.Asset == meter.asset {
			for _, member := range group.spec.Members {
				if member == meter.id {
					return "group:" + group.spec.ID
				}
			}
		}
	}
	return "counter:" + meter.id
}

func (w *world) measure(asset, group string, start, end int64) (mOutcome, bool) {
	judged := verdicts{}
	judged.note(w, w.assets[asset].origins)
	out := mOutcome{result: Incomplete, uncovered: end - start}
	var meters []*mCounter
	for _, meter := range w.counters {
		if meter.asset == asset && !meter.voided && modelGroups[meter.spec.Quantity] == group {
			meters = append(meters, meter)
		}
	}
	if len(meters) == 0 {
		return out, false
	}
	sort.Slice(meters, func(a, b int) bool { return meters[a].id < meters[b].id })
	found := map[string]bool{}
	unstated, primaries := false, 0
	total, contributes := new(big.Int), false
	type classed struct {
		mSegment
		class string
	}
	var primary []classed
	for _, meter := range meters {
		unstated = unstated || meter.spec.Role == ""
		entry := mFigure{meter: meter, sum: new(big.Int), full: true}
		covered := map[int64]bool{}
		judged.note(w, meter.origins)
		for _, part := range w.segmentsOf(meter) {
			if part.to <= start || part.from >= end {
				continue
			}
			for _, held := range part.ends {
				judged.note(w, held.origins)
			}
			for second := part.from; second < part.to; second++ {
				covered[second] = true
			}
			if meter.spec.Role == RolePrimary {
				primary = append(primary, classed{part, w.class(meter)})
			}
			if part.kind != "paired" || part.from < start || part.to > end {
				entry.full = false
				continue
			}
			entry.sum.Add(entry.sum, part.energy)
			entry.seconds += part.to - part.from
			entry.counted = true
		}
		for second := start; second < end; second++ {
			entry.full = entry.full && covered[second]
		}
		if meter.spec.Role == RolePrimary {
			primaries++
			if entry.counted {
				total.Add(total, entry.sum)
				contributes = true
			}
		}
		out.figures = append(out.figures, entry)
	}
	if primaries == 0 {
		out.reasons = []string{NoCounter}
		if unstated {
			out.reasons = append(out.reasons, RoleUnstated)
		}
		out.reasons = append(out.reasons, judged.reasons()...)
		return out, true
	}
	read := int64(0)
	for second := start; second < end; second++ {
		inAny, inPaired := false, false
		for _, part := range primary {
			if second >= part.from && second < part.to {
				inAny = true
				inPaired = inPaired || (part.kind == "paired" && part.from >= start && part.to <= end)
			}
		}
		if inAny {
			read++
		}
		if inPaired {
			out.covered++
		}
	}
	out.uncovered = end - start - out.covered
	found[NotRead] = read < end-start
	for index, a := range primary {
		if a.kind != "paired" {
			found[a.kind] = true
			continue
		}
		if a.from < start || a.to > end {
			found[BoundaryNotRead] = true
		}
		for _, b := range primary[:index] {
			if b.kind == "paired" && a.class != b.class && a.from < b.to && b.from < a.to {
				found[CountersOverlap] = true
			}
		}
	}
	for _, reason := range []string{CountersOverlap, CounterReset, CounterDecrease, CounterGap, BoundaryNotRead, NotRead} {
		if found[reason] {
			out.reasons = append(out.reasons, reason)
		}
	}
	clean := len(out.reasons) == 0 && out.uncovered == 0
	if unstated {
		out.reasons = append(out.reasons, RoleUnstated)
	}
	for _, entry := range out.figures {
		if !clean || entry.meter.spec.Role != RoleRedundant || !entry.full {
			continue
		}
		gap := new(big.Int).Sub(entry.sum, total)
		if gap.Abs(gap).Mul(gap, big.NewInt(10000)).Cmp(new(big.Int).Mul(total, big.NewInt(200))) > 0 {
			out.reasons = append(out.reasons, MetersDisagree)
			break
		}
	}
	out.reasons = append(out.reasons, judged.reasons()...)
	if contributes && !found[CountersOverlap] {
		out.total = total
	}
	if len(out.reasons) == 0 {
		out.result = Complete
	}
	return out, true
}

func (w *world) usage(asset string, from, to int64) (Result, bool) {
	owner := w.assets[asset]
	start, end := from, to
	if owner.created > start {
		start = owner.created
	}
	if owner.deleted >= 0 && owner.deleted < end {
		end = owner.deleted
	}
	out := Result{Asset: asset, Sequence: w.sequence, Change: owner.change, Configuration: Configuration{Result: NotApplicable}, Energy: Energy{Result: NotApplicable}}
	if end <= start {
		return out, false
	}
	out.Window = end - start
	type sums struct {
		seconds  int64
		values   [3]*big.Int
		unstated [3]int64
	}
	entries := map[string]*sums{}
	var missing [3]bool
	configuration := Configuration{}
	judged, unbillable := verdicts{}, false
	judged.note(w, owner.origins)
	for _, span := range w.spans {
		if span.asset == asset && !span.voided && span.from < end && span.to > start {
			judged.note(w, span.origins)
			unbillable = unbillable || !slices.Contains([]Basis{BasisEvent, BasisBracketed, BasisOperator}, span.basis)
		}
	}
	for second := start; second < end; second++ {
		for _, span := range w.spans {
			if span.asset != asset || span.voided || second < span.from || second >= span.to {
				continue
			}
			configuration.Covered++
			entry := entries[span.organization]
			if entry == nil {
				entry = &sums{}
				entries[span.organization] = entry
			}
			entry.seconds++
			for index, value := range span.values {
				if value == nil {
					entry.unstated[index]++
					missing[index] = true
					continue
				}
				if entry.values[index] == nil {
					entry.values[index] = new(big.Int)
				}
				entry.values[index].Add(entry.values[index], value)
			}
		}
	}
	configuration.Uncovered = out.Window - configuration.Covered
	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		held := entries[name]
		entry := Entry{Organization: name, Seconds: held.seconds}
		for index, target := range []*Dimension{&entry.CPU, &entry.Memory, &entry.Disk} {
			target.NotStatedSeconds = held.unstated[index]
			if held.values[index] != nil {
				target.Integral = held.values[index].String()
			}
		}
		if name == "" {
			configuration.None = &entry
		} else {
			configuration.Entries = append(configuration.Entries, entry)
		}
	}
	if configuration.Uncovered > 0 {
		configuration.Reasons = append(configuration.Reasons, NotCovered)
	}
	for index, reason := range []string{CPUNotStated, MemoryNotStated, DiskNotStated} {
		if missing[index] {
			configuration.Reasons = append(configuration.Reasons, reason)
		}
	}
	if unbillable {
		configuration.Reasons = append(configuration.Reasons, BasisNotBillable)
	}
	configuration.Reasons = append(configuration.Reasons, judged.reasons()...)
	configuration.Result = map[bool]string{true: Complete, false: Incomplete}[len(configuration.Reasons) == 0]
	out.Configuration = configuration
	measured, metered := w.measure(asset, "energy", start, end)
	energy := Energy{Result: measured.result, Reasons: measured.reasons, Covered: measured.covered, Uncovered: measured.uncovered}
	if !metered {
		alone := verdicts{}
		alone.note(w, owner.origins)
		energy = Energy{Result: Incomplete, Reasons: append([]string{NoCounter}, alone.reasons()...), Uncovered: out.Window}
	}
	for _, entry := range measured.figures {
		listed := CounterEnergy{Counter: entry.meter.id, Quantity: entry.meter.spec.Quantity, Role: entry.meter.spec.Role}
		if entry.counted {
			listed.Seconds, listed.Joules, listed.Energy = entry.seconds, microText(entry.sum), modelWattHours(entry.sum)
		}
		energy.Counters = append(energy.Counters, listed)
	}
	if measured.total != nil {
		energy.Joules, energy.Total = microText(measured.total), modelWattHours(measured.total)
	}
	out.Energy = energy
	for _, group := range []string{"cpu_used", "memory_used"} {
		measured, present := w.measure(asset, group, start, end)
		if !present {
			continue
		}
		used := Measured{Quantity: Quantity(group), Unit: map[string]string{"cpu_used": "MHz-s", "memory_used": "B-s"}[group], Result: measured.result, Reasons: measured.reasons, Covered: measured.covered, Uncovered: measured.uncovered}
		for _, entry := range measured.figures {
			listed := CounterAmount{Counter: entry.meter.id, Role: entry.meter.spec.Role}
			if entry.counted {
				listed.Seconds, listed.Amount = entry.seconds, microText(entry.sum)
			}
			used.Counters = append(used.Counters, listed)
		}
		if measured.total != nil {
			used.Total = microText(measured.total)
		}
		out.Used = append(out.Used, used)
	}
	return out, metered
}

func (w *world) group(id string) *mGroup {
	for _, held := range w.groups {
		if held.spec.ID == id {
			return held
		}
	}
	return nil
}

func (w *world) putGroup(spec MeterGroup) (State, error) {
	members := append([]string(nil), spec.Members...)
	sort.Strings(members)
	known := spec.Group == "energy" || spec.Group == "cpu_used" || spec.Group == "memory_used"
	if !known || len(members) < 2 || len(members) > w.limits.Counters || spec.ID == "" || spec.Asset == "" {
		return "", ErrInvalid
	}
	for index := 1; index < len(members); index++ {
		if members[index] == members[index-1] {
			return "", ErrInvalid
		}
	}
	spec.Members = members
	if w.assets[spec.Asset] == nil {
		return "", ErrNotFound
	}
	print := fmt.Sprintf("%s|%s|%v|%v", spec.Asset, spec.Group, members, spec.Additive)
	if earlier := w.group(spec.ID); earlier != nil {
		if earlier.print != print {
			return "", ErrConflict
		}
		return map[bool]State{true: Voided, false: Live}[earlier.voided], nil
	}
	for _, member := range members {
		meter := w.counter(member)
		switch {
		case meter == nil:
			return "", ErrNotFound
		case meter.asset != spec.Asset || meter.voided || meter.spec.Role != RolePrimary || modelGroups[meter.spec.Quantity] != spec.Group:
			return "", ErrRejected
		}
		for _, other := range w.groups {
			if !other.voided && other.spec.Asset == spec.Asset && slices.Contains(other.spec.Members, member) {
				return "", ErrRejected
			}
		}
	}
	count := 0
	for _, other := range w.groups {
		if other.spec.Asset == spec.Asset {
			count++
		}
	}
	if count >= w.limits.Counters {
		return "", ErrLimit
	}
	w.groups = append(w.groups, &mGroup{spec: spec, print: print})
	w.touch(spec.Asset)
	return Live, nil
}

func (w *world) voidGroup(id string, reason VoidReason) (State, error) {
	if !reason.known() {
		return "", ErrInvalid
	}
	held := w.group(id)
	switch {
	case held == nil:
		return "", ErrNotFound
	case held.voided && held.reason != reason:
		return "", ErrConflict
	case held.voided:
		return Voided, nil
	}
	held.voided, held.reason = true, reason
	w.touch(held.spec.Asset)
	return Voided, nil
}
