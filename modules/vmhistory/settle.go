package vmhistory

import (
	"math/big"
	"sort"
	"time"
)

const (
	RuleNone      = "none"
	RuleProRata   = "pro_rata_seconds"
	settleGrid    = 900
	boundaryGroup = GroupEnergy
)

type settlement struct {
	rule    string
	expired []stretch
	losses  []stretch
}

type ledger struct {
	boundary []stretch
	unbilled []stretch
}

func seconds(part stretch) int64 { return int64(part.to.Sub(part.from) / time.Second) }

func overlaps(parts []stretch, from, to time.Time) bool {
	for _, part := range parts {
		if part.from.Before(to) && from.Before(part.to) {
			return true
		}
	}
	return false
}

func covers(parts []stretch, piece stretch) bool {
	return union(append([]stretch(nil), parts...), piece.from, piece.to) == seconds(piece)
}

func gaps(parts []stretch, from, to time.Time) []stretch {
	sorted := append([]stretch(nil), parts...)
	sort.Slice(sorted, func(a, b int) bool { return sorted[a].from.Before(sorted[b].from) })
	var out []stretch
	reached := from
	for _, part := range sorted {
		if !reached.Before(to) {
			break
		}
		if part.from.After(reached) {
			out = append(out, stretch{from: reached, to: earlier(part.from, to)})
		}
		reached = later(reached, part.to)
	}
	if reached.Before(to) {
		out = append(out, stretch{from: reached, to: to})
	}
	return out
}

func gridEdge(at time.Time, meter *counter) bool {
	unix := at.Unix()
	return unix%settleGrid == 0 && (meter.spec.Interval == 0 || unix%meter.spec.Interval == 0)
}

func share(amount *big.Int, from, to, first, last time.Time) *big.Int {
	whole := big.NewInt(seconds(stretch{from: from, to: to}))
	upto := func(at time.Time) *big.Int {
		part := new(big.Int).Mul(amount, big.NewInt(seconds(stretch{from: from, to: at})))
		return part.Quo(part, whole)
	}
	return new(big.Int).Sub(upto(last), upto(first))
}

func (s settlement) split(meter *counter, part segment, from, to time.Time) (*big.Int, stretch, bool) {
	if s.rule != RuleProRata || part.amount.Sign() < 0 || !part.to.After(part.from) {
		return nil, stretch{}, false
	}
	if part.from.Before(from) && !gridEdge(from, meter) || part.to.After(to) && !gridEdge(to, meter) || overlaps(s.expired, part.from, part.to) {
		return nil, stretch{}, false
	}
	clip := stretch{from: later(part.from, from), to: earlier(part.to, to)}
	return share(part.amount, part.from, part.to, clip.from, clip.to), clip, true
}

func (s settlement) accepts(piece stretch) bool {
	return len(s.losses) > 0 && !overlaps(s.expired, piece.from, piece.to) && covers(s.losses, piece)
}

func (l ledger) settlements() []string {
	var out []string
	if len(l.boundary) > 0 {
		out = append(out, BoundarySettled)
	}
	if len(l.unbilled) > 0 {
		out = append(out, UnbilledSeconds)
	}
	return out
}

func (r *Registry) settlementOf(workspaceID, name string, owner *asset, group string, from, to time.Time, rule string) settlement {
	made := settlement{losses: owner.accepted(group, from, to)}
	if group == boundaryGroup {
		made.rule = rule
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if stored := r.marks[workspaceID]; stored != nil {
		for _, stream := range []Stream{StreamInventory, StreamEvents, StreamSamples} {
			for _, mark := range stored.expired[markKey(name, stream)] {
				made.expired = append(made.expired, stretch{from: mark.From, to: mark.To})
			}
		}
	}
	return made
}

func (s settlement) acceptsAll(pieces []stretch) bool {
	for _, piece := range pieces {
		if !s.accepts(piece) {
			return false
		}
	}
	return true
}

func extent(parts []stretch) int64 {
	if len(parts) == 0 {
		return 0
	}
	sorted := append([]stretch(nil), parts...)
	sort.Slice(sorted, func(a, b int) bool { return sorted[a].from.Before(sorted[b].from) })
	return union(sorted, sorted[0].from, latest(sorted))
}

func latest(parts []stretch) time.Time {
	out := parts[0].to
	for _, part := range parts {
		out = later(out, part.to)
	}
	return out
}
