package vmhistory

import (
	"math/big"
	"sort"
	"time"
)

type segment struct {
	from, to    time.Time
	kind        string
	amount      *big.Int
	first, last *reading
}

type gauge struct {
	still     int64
	tolerance int64
	version   int
	bases     []string
	rule      string
}

type figure struct {
	meter   *counter
	sum     *big.Int
	seconds int64
	counted bool
	full    bool
}

type outcome struct {
	result    string
	reasons   []string
	covered   int64
	uncovered int64
	figures   []figure
	total     *big.Int
	settled   ledger
}

type tagged struct {
	stretch
	class string
}

func (meter *counter) segments(from, to time.Time) []segment {
	var out []segment
	live := meter.live
	first := sort.Search(len(live), func(index int) bool { return live[index].spec.At.After(from) })
	if meter.spec.Kind != KindCumulative {
		seconds := big.NewInt(meter.spec.Interval)
		for _, held := range live[first:] {
			opens := meter.spec.opens(held.spec.At)
			if !opens.Before(to) {
				break
			}
			amount := held.micro
			if meter.spec.Kind == KindLevel {
				amount = new(big.Int).Mul(held.micro, seconds)
			}
			out = append(out, segment{from: opens, to: held.spec.At, amount: amount, last: held})
		}
		return out
	}
	if first > 0 {
		first--
	}
	for index := first; index+1 < len(live); index++ {
		a, b := live[index], live[index+1]
		if !a.spec.At.Before(to) {
			break
		}
		part := segment{from: a.spec.At, to: b.spec.At, amount: new(big.Int).Sub(b.micro, a.micro), first: a, last: b}
		switch {
		case a.spec.Generation != b.spec.Generation:
			part.kind = CounterReset
		case part.amount.Sign() < 0:
			part.kind = CounterDecrease
		case int64(b.spec.At.Sub(a.spec.At)/time.Second) > meter.spec.MaxGap:
			part.kind = CounterGap
		}
		out = append(out, part)
	}
	return out
}

func crossed(parts []tagged) bool {
	sort.Slice(parts, func(a, b int) bool { return parts[a].from.Before(parts[b].from) })
	var most, other time.Time
	var leader string
	for _, part := range parts {
		if part.class != leader && part.from.Before(most) || part.class == leader && part.from.Before(other) {
			return true
		}
		switch {
		case part.class == leader:
			most = later(most, part.to)
		case part.to.After(most):
			other, most, leader = most, part.to, part.class
		default:
			other = later(other, part.to)
		}
	}
	return false
}

func disagree(primary, redundant *big.Int, tolerance int64) bool {
	gap := new(big.Int).Sub(redundant, primary)
	gap.Abs(gap).Mul(gap, big.NewInt(10000))
	return gap.Cmp(new(big.Int).Mul(primary, big.NewInt(tolerance))) > 0
}

func seriesOf(meter *counter) string {
	if meter.spec.Meter != "" {
		return meter.spec.Meter
	}
	return "#" + meter.spec.ID
}

func (owner *asset) still(from, to time.Time, seconds int64) []stretch {
	if owner.spec.Kind != Host || seconds < 1 {
		return nil
	}
	reach := time.Duration(seconds) * time.Second
	low, high := from.Add(-reach), to.Add(reach)
	series := map[string][]stretch{}
	for _, meter := range owner.counters {
		if meter.state != Live || meter.spec.Role != RolePrimary || meter.spec.Quantity.group() != GroupEnergy {
			continue
		}
		key := seriesOf(meter)
		for _, part := range meter.segments(low, high) {
			if part.kind == "" && part.amount.Sign() == 0 {
				series[key] = append(series[key], stretch{from: later(part.from, low), to: earlier(part.to, high)})
			}
		}
	}
	keys := make([]string, 0, len(series))
	for key := range series {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var runs []stretch
	for _, key := range keys {
		parts := series[key]
		sort.Slice(parts, func(a, b int) bool { return parts[a].from.Before(parts[b].from) })
		for index := 0; index < len(parts); {
			run := parts[index]
			for index++; index < len(parts) && parts[index].from.Equal(run.to); index++ {
				run.to = parts[index].to
			}
			if int64(run.to.Sub(run.from)/time.Second) >= seconds && run.to.After(from) && run.from.Before(to) {
				runs = append(runs, stretch{from: later(run.from, from), to: earlier(run.to, to)})
			}
		}
	}
	return runs
}

func measure(owner *asset, group string, from, to time.Time, window int64, settings gauge, check *judge, terms settlement) (outcome, bool) {
	out := outcome{result: Incomplete, uncovered: window}
	var all, inside, lost []stretch
	var paired []tagged
	classes := owner.additive()
	found := map[string]bool{}
	total := new(big.Int)
	contributes, unstated, primaries := false, false, 0
	for _, meter := range owner.counters {
		if meter.state != Live || meter.spec.Quantity.group() != group {
			continue
		}
		primary := meter.spec.Role == RolePrimary
		unstated = unstated || meter.spec.Role == ""
		if primary {
			primaries++
		}
		class := classes[meter]
		if class == "" {
			class = "#" + meter.spec.ID
		}
		entry := figure{meter: meter, sum: new(big.Int)}
		clean := true
		var own []stretch
		check.note(meter.spec.Origins)
		for _, part := range meter.segments(from, to) {
			for _, end := range []*reading{part.first, part.last} {
				if end != nil {
					check.note(end.origins())
				}
			}
			piece := stretch{from: part.from, to: part.to}
			own = append(own, piece)
			if primary {
				all = append(all, piece)
			}
			if part.kind != "" {
				clean = false
				clip := stretch{from: later(part.from, from), to: earlier(part.to, to)}
				switch {
				case !primary:
				case terms.accepts(clip):
					lost = append(lost, clip)
				default:
					found[part.kind] = true
				}
				continue
			}
			if primary {
				paired = append(paired, tagged{stretch: piece, class: class})
			}
			amount := part.amount
			if part.from.Before(from) || part.to.After(to) {
				portion, clip, settled := terms.split(meter, part, from, to)
				if !settled {
					clean = false
					if primary {
						found[BoundaryNotRead] = true
					}
					continue
				}
				amount, piece = portion, clip
				if primary {
					out.settled.boundary = append(out.settled.boundary, clip)
				}
			}
			if primary {
				inside = append(inside, piece)
			}
			entry.sum.Add(entry.sum, amount)
			entry.seconds += seconds(piece)
			entry.counted = true
		}
		entry.full = clean && union(own, from, to) == window
		if primary && entry.counted {
			total.Add(total, entry.sum)
			contributes = true
		}
		out.figures = append(out.figures, entry)
	}
	if len(out.figures) == 0 {
		return out, false
	}
	if primaries == 0 {
		out.reasons = append(out.reasons, NoCounter)
		if unstated {
			out.reasons = append(out.reasons, RoleUnstated)
		}
		out.reasons = append(out.reasons, check.reasons()...)
		return out, true
	}
	out.covered = union(inside, from, to)
	out.uncovered = window - out.covered
	found[CountersOverlap] = crossed(paired)
	if unread := gaps(all, from, to); len(unread) > 0 {
		if found[NotRead] = !terms.acceptsAll(unread); !found[NotRead] {
			lost = append(lost, unread...)
		}
	}
	for _, reason := range []string{CountersOverlap, CounterReset, CounterDecrease, CounterGap, BoundaryNotRead, NotRead} {
		if found[reason] {
			out.reasons = append(out.reasons, reason)
		}
	}
	clean := len(out.reasons) == 0 && out.uncovered == 0
	blind := len(out.reasons) == 0 && out.uncovered > 0 && len(lost) > 0
	withheld := false
	if unstated {
		out.reasons = append(out.reasons, RoleUnstated)
	}
	for _, entry := range out.figures {
		if entry.meter.spec.Role != RoleRedundant || !entry.full {
			continue
		}
		if blind || clean && disagree(total, entry.sum, settings.tolerance) {
			out.reasons = append(out.reasons, MetersDisagree)
			withheld = blind
			break
		}
	}
	if group == GroupEnergy {
		standing := false
		for _, run := range owner.still(from, to, settings.still) {
			if !terms.accepts(run) {
				standing = true
				continue
			}
			lost = append(lost, run)
		}
		if standing {
			out.reasons = append(out.reasons, MeterStill)
		}
	}
	if len(lost) > 0 && !withheld {
		out.settled.unbilled = lost
		out.covered = union(append(append([]stretch(nil), inside...), lost...), from, to) - union(append([]stretch(nil), lost...), from, to)
		out.uncovered = window - out.covered
	}
	out.reasons = append(out.reasons, check.reasons()...)
	if contributes && !found[CountersOverlap] {
		out.total = total
	}
	switch {
	case len(out.reasons) > 0:
	case len(out.settled.settlements()) > 0:
		out.result = Settled
		if out.total == nil {
			out.total = new(big.Int)
		}
	default:
		out.result = Complete
	}
	return out, true
}

func energyOf(out outcome, present bool, window int64, absent []string) Energy {
	made := Energy{Result: out.result, Reasons: out.reasons, Covered: out.covered, Uncovered: out.uncovered, Settlements: out.settled.settlements(), Settled: extent(out.settled.boundary), Unbilled: extent(out.settled.unbilled)}
	if !present {
		made.Covered, made.Uncovered, made.Reasons = 0, window, append([]string{NoCounter}, absent...)
		return made
	}
	for _, entry := range out.figures {
		listed := CounterEnergy{Counter: entry.meter.spec.ID, Quantity: entry.meter.spec.Quantity, Role: entry.meter.spec.Role}
		if entry.counted {
			listed.Seconds, listed.Joules, listed.Energy = entry.seconds, exact(entry.sum), wattHours(entry.sum)
		}
		made.Counters = append(made.Counters, listed)
	}
	if out.total != nil {
		made.Joules, made.Total = exact(out.total), wattHours(out.total)
	}
	return made
}

func usedOf(out outcome, group string) Measured {
	made := Measured{Quantity: Quantity(group), Unit: groupUnits[group], Result: out.result, Reasons: out.reasons, Covered: out.covered, Uncovered: out.uncovered, Settlements: out.settled.settlements(), Unbilled: extent(out.settled.unbilled)}
	for _, entry := range out.figures {
		listed := CounterAmount{Counter: entry.meter.spec.ID, Role: entry.meter.spec.Role}
		if entry.counted {
			listed.Seconds, listed.Amount = entry.seconds, exact(entry.sum)
		}
		made.Counters = append(made.Counters, listed)
	}
	if out.total != nil {
		made.Total = exact(out.total)
	}
	return made
}
