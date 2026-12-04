package vmhistory

import (
	"math/big"
	"slices"
	"sort"
	"time"
)

type tally struct {
	seconds  int64
	sums     [3]*big.Int
	unstated [3]int64
}

func (t *tally) add(seconds int64, values [3]*big.Int) {
	t.seconds += seconds
	for index, value := range values {
		if value == nil {
			t.unstated[index] += seconds
			continue
		}
		if t.sums[index] == nil {
			t.sums[index] = new(big.Int)
		}
		t.sums[index].Add(t.sums[index], new(big.Int).Mul(value, big.NewInt(seconds)))
	}
}

func (t *tally) entry(organization string) Entry {
	out := Entry{Organization: organization, Seconds: t.seconds}
	for index, target := range []*Dimension{&out.CPU, &out.Memory, &out.Disk} {
		target.NotStatedSeconds = t.unstated[index]
		if t.sums[index] != nil {
			target.Integral = t.sums[index].String()
		}
	}
	return out
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func earlier(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func configuration(owner *asset, from, to time.Time, window int64, bases []string, check *judge) Configuration {
	out := Configuration{Uncovered: window}
	byOrganization := map[string]*tally{}
	var unstated [3]bool
	unbillable := false
	first := sort.Search(len(owner.live), func(index int) bool { return owner.live[index].spec.To.After(from) })
	for _, held := range owner.live[first:] {
		if !held.spec.From.Before(to) {
			break
		}
		seconds := int64(earlier(held.spec.To, to).Sub(later(held.spec.From, from)) / time.Second)
		unbillable = unbillable || !slices.Contains(bases, string(held.spec.Basis))
		check.note(held.spec.Origins)
		entry := byOrganization[held.spec.Organization]
		if entry == nil {
			entry = &tally{}
			byOrganization[held.spec.Organization] = entry
		}
		values := [3]*big.Int{held.cpus, held.memory, held.disk}
		entry.add(seconds, values)
		for index, value := range values {
			unstated[index] = unstated[index] || value == nil
		}
		out.Covered += seconds
	}
	out.Uncovered -= out.Covered
	names := make([]string, 0, len(byOrganization))
	for name := range byOrganization {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		entry := byOrganization[name].entry(name)
		if name == "" {
			out.None = &entry
			continue
		}
		out.Entries = append(out.Entries, entry)
	}
	if out.Uncovered > 0 {
		out.Reasons = append(out.Reasons, NotCovered)
	}
	for index, reason := range []string{CPUNotStated, MemoryNotStated, DiskNotStated} {
		if unstated[index] {
			out.Reasons = append(out.Reasons, reason)
		}
	}
	if unbillable {
		out.Reasons = append(out.Reasons, BasisNotBillable)
	}
	out.Reasons = append(out.Reasons, check.reasons()...)
	out.Result = Incomplete
	if len(out.Reasons) == 0 {
		out.Result = Complete
	}
	return out
}

type stretch struct {
	from, to time.Time
}

func union(parts []stretch, from, to time.Time) int64 {
	sort.Slice(parts, func(a, b int) bool { return parts[a].from.Before(parts[b].from) })
	var total int64
	reached := from
	for _, part := range parts {
		start, end := later(part.from, reached), earlier(part.to, to)
		if end.After(start) {
			total += int64(end.Sub(start) / time.Second)
			reached = end
		}
	}
	return total
}

func (r *Registry) Usage(workspaceID, name, id string, from, to time.Time) (Result, error) {
	_, built := r.tick()
	if !built || !validID(workspaceID) || !validID(name) || !validID(id) || !instant(from) || !instant(to) || !to.After(from) || to.Round(0).Sub(from.Round(0)) > r.limits.MaxPeriod {
		return Result{}, ErrInvalid
	}
	settings := r.gauge()
	check := r.judge(workspaceID)
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil || home.assets[id] == nil {
		return Result{}, ErrNotFound
	}
	return r.usageOf(workspaceID, name, home, home.assets[id], from.UTC().Round(0), to.UTC().Round(0), settings, check), nil
}

func (r *Registry) usageOf(workspaceID, name string, home *source, owner *asset, from, to time.Time, settings gauge, check *judge) Result {
	start, end := later(from, owner.spec.Created), to
	if !owner.spec.Deleted.IsZero() {
		end = earlier(end, owner.spec.Deleted)
	}
	out := Result{Asset: owner.spec.ID, Sequence: home.sequence, Change: owner.change, Configuration: Configuration{Result: NotApplicable}, Energy: Energy{Result: NotApplicable}, Profile: settings.version}
	if !end.After(start) {
		return out
	}
	out.WindowStart, out.WindowEnd, out.Window = start, end, int64(end.Sub(start)/time.Second)
	part := func() *judge {
		made := check.fork()
		made.note(owner.spec.Origins)
		return made
	}
	terms := func(group string) settlement {
		return r.settlementOf(workspaceID, name, owner, group, start, end, settings.rule)
	}
	out.Configuration = configuration(owner, start, end, out.Window, settings.bases, part())
	energy := part()
	energyTerms := terms(GroupEnergy)
	measured, present := measure(owner, GroupEnergy, start, end, out.Window, settings, energy, energyTerms)
	out.Energy = energyOf(measured, present, out.Window, energy.reasons())
	for _, group := range usedGroups {
		if measured, present := measure(owner, group, start, end, out.Window, settings, part(), terms(group)); present {
			out.Used = append(out.Used, usedOf(measured, group))
		}
	}
	if overlaps(energyTerms.expired, start, end) {
		out.retentionExceeded()
	}
	if owner.evictedNear(start, end, settings.still) {
		out.rawEvicted()
	}
	return out
}

func (out *Result) retentionExceeded() {
	out.Configuration.Result, out.Configuration.Reasons = Incomplete, append(out.Configuration.Reasons, SourceRetentionExceeded)
	out.Energy.Result, out.Energy.Reasons = Incomplete, append(out.Energy.Reasons, SourceRetentionExceeded)
	for index := range out.Used {
		out.Used[index].Result, out.Used[index].Reasons = Incomplete, append(out.Used[index].Reasons, SourceRetentionExceeded)
	}
}
