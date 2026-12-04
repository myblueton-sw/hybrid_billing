package vmhistory

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"time"
)

const (
	OpEvict    = "evict"
	RawEvicted = "raw_evicted"

	MinRetention    = 30 * daySeconds * time.Second
	maxEvictedPerOp = 500
)

var ErrEvicted = fmt.Errorf("%w: raw_evicted", ErrRejected)

var evictUnclaimed = false

type EvictedDay struct {
	Asset     string    `json:"asset,omitempty"`
	Aggregate string    `json:"aggregate,omitempty"`
	From      time.Time `json:"from,omitempty"`
	To        time.Time `json:"to,omitempty"`
	Readings  int       `json:"readings,omitempty"`
	Digest    string    `json:"digest,omitempty"`
}

type Eviction struct {
	Retention int64        `json:"retention,omitempty"`
	Margin    int64        `json:"margin,omitempty"`
	Days      []EvictedDay `json:"days,omitempty"`
}

type Tombstone struct {
	Day     EvictedDay
	Evicted time.Time
}

type Evicted struct {
	Days     int
	Readings int
}

type cut struct {
	meter    *counter
	keys     []int64
	interior stretch
}

func (owner *asset) evictedOver(from, to time.Time) bool {
	for _, stone := range owner.evicted {
		if stone.Day.From.Before(to) && from.Before(stone.Day.To) {
			return true
		}
	}
	return false
}

func (owner *asset) evictedAt(at time.Time) bool {
	for _, stone := range owner.evicted {
		if !at.Before(stone.Day.From) && !at.After(stone.Day.To) {
			return true
		}
	}
	return false
}

func (owner *asset) evictedNear(from, to time.Time, still int64) bool {
	if owner.evictedOver(from, to) {
		return true
	}
	reach := time.Duration(still) * time.Second
	for _, meter := range owner.counters {
		if overlaps(meter.gone, from.Add(-reach), to.Add(reach)) {
			return true
		}
	}
	return false
}

func (out *Result) rawEvicted() {
	out.Configuration.Result, out.Configuration.Reasons = Incomplete, append(out.Configuration.Reasons, RawEvicted)
	out.Energy.Result, out.Energy.Reasons = Incomplete, append(out.Energy.Reasons, RawEvicted)
	for index := range out.Used {
		out.Used[index].Result, out.Used[index].Reasons = Incomplete, append(out.Used[index].Reasons, RawEvicted)
	}
}

func (r *Registry) margin() int64 {
	r.pmu.RLock()
	defer r.pmu.RUnlock()
	var out int64
	for _, held := range r.versions {
		out = max(out, held.profile.StillSeconds)
	}
	if r.pending != nil {
		out = max(out, r.pending.profile.StillSeconds)
	}
	return out
}

func final(given *Result) bool {
	if given == nil || given.Configuration.Result != Complete {
		return false
	}
	energy := given.Energy
	if !payable(energy.Result) && !(energy.Result == Incomplete && slices.Equal(energy.Reasons, []string{NoCounter}) && len(energy.Counters) == 0) {
		return false
	}
	for _, used := range given.Used {
		if !payable(used.Result) {
			return false
		}
	}
	return true
}

func (owner *asset) cuts(from, to time.Time, margin int64) ([]cut, int, string) {
	low, high := from.Add(time.Duration(margin)*time.Second), to.Add(-time.Duration(margin)*time.Second)
	var out []cut
	count := 0
	digest := sha256.New()
	for _, meter := range owner.counters {
		first := sort.Search(len(meter.live), func(index int) bool { return !meter.live[index].spec.At.Before(low) })
		last := sort.Search(len(meter.live), func(index int) bool { return meter.live[index].spec.At.After(high) }) - 1
		if first >= len(meter.live) || last < 0 || !meter.live[first].spec.At.Before(meter.live[last].spec.At) {
			continue
		}
		inside := stretch{from: meter.live[first].spec.At, to: meter.live[last].spec.At}
		var keys []int64
		for key := range meter.readings {
			if key > inside.from.Unix() && key < inside.to.Unix() {
				keys = append(keys, key)
			}
		}
		if len(keys) == 0 {
			continue
		}
		slices.Sort(keys)
		for _, key := range keys {
			held := meter.readings[key]
			digest.Write([]byte(join(meter.spec.ID, strconv.FormatInt(key, 10), strconv.Itoa(held.spec.Revision), held.print, string(held.state), string(held.reason))))
		}
		count += len(keys)
		out = append(out, cut{meter: meter, keys: keys, interior: inside})
	}
	return out, count, hex.EncodeToString(digest.Sum(nil))
}

type evictionIndex struct {
	placed  map[*asset][]*placement
	pending map[string][]stretch
}

func (home *source) indexed() evictionIndex {
	out := evictionIndex{placed: map[*asset][]*placement{}, pending: map[string][]stretch{}}
	for _, held := range home.placements {
		out.placed[held.vm] = append(out.placed[held.vm], held)
	}
	for _, held := range home.proposals {
		if held.state == ProposalPending && held.spec.Kind == ProposeAggregate {
			other := held.spec.Aggregate
			out.pending[other.Asset] = append(out.pending[other.Asset], stretch{from: other.From, to: other.To})
		}
	}
	return out
}

func (index evictionIndex) hostsOf(owner *asset, from, to time.Time) []*asset {
	if owner.spec.Kind == Host {
		return []*asset{owner}
	}
	var out []*asset
	for _, held := range index.placed[owner] {
		if held.spec.From.Before(to) && from.Before(held.spec.To) && !slices.Contains(out, held.host) {
			out = append(out, held.host)
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].spec.ID < out[b].spec.ID })
	return out
}

func (home *source) evictable(index evictionIndex, held *aggregate, now time.Time, retention time.Duration) bool {
	owner, from, to := held.owner, held.spec.From, held.spec.To
	decided := home.proposals[held.id]
	if held.state != AggregateApproved || decided == nil || owner.evictedOver(from, to) || !final(held.spec.Result) {
		return false
	}
	if now.Before(later(to, decided.decided).Add(retention)) || overlaps(index.pending[owner.spec.ID], from, to) {
		return false
	}
	for _, bearer := range index.hostsOf(owner, from, to) {
		for _, record := range bearer.records {
			if record.spec.From.Before(to) && from.Before(record.spec.To) {
				return false
			}
		}
	}
	return evictUnclaimed || home.claimedInFull(held)
}

func (home *source) claimedInFull(held *aggregate) bool {
	cfg := held.spec.Result.Configuration
	if held.owner.spec.Kind != VM || cfg.None != nil || len(cfg.Entries) == 0 {
		return false
	}
	for _, entry := range cfg.Entries {
		claimed := false
		for _, each := range home.qclaims[held.owner.spec.ID] {
			claimed = claimed || each.aggregate == held.id && each.key == entry.Organization && each.from.Equal(held.spec.From) && each.to.Equal(held.spec.To)
		}
		if !claimed {
			return false
		}
	}
	return true
}

func (r *Registry) free(port Uses, workspaceID, name string, index evictionIndex, owner *asset, from, to time.Time) (bool, bool) {
	if port == nil {
		return false, true
	}
	asked := index.hostsOf(owner, from, to)
	if owner.spec.Kind != Host {
		asked = append([]*asset{owner}, asked...)
	}
	for _, each := range asked {
		switch port.InUse(workspaceID, name, each.spec.ID, from, to) {
		case UseFree:
		case UseHeld:
			return false, false
		default:
			return false, true
		}
	}
	return true, false
}

func (r *Registry) plan(workspaceID, name string, home *source, now time.Time, retention time.Duration, margin int64, port Uses) ([]EvictedDay, [][]cut, bool) {
	ids := make([]string, 0, len(home.assets))
	for id := range home.assets {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var days []EvictedDay
	var cuts [][]cut
	unavailable := false
	index := home.indexed()
	for _, id := range ids {
		owner := home.assets[id]
		held := append([]*aggregate(nil), owner.aggregates...)
		sort.Slice(held, func(a, b int) bool { return held[a].spec.From.Before(held[b].spec.From) })
		for _, each := range held {
			if len(days) == maxEvictedPerOp {
				return days, cuts, unavailable
			}
			if !home.evictable(index, each, now, retention) || r.standing(workspaceID, name, home, each) != "" {
				continue
			}
			chosen, count, digest := owner.cuts(each.spec.From, each.spec.To, margin)
			if count == 0 {
				continue
			}
			free, unknown := r.free(port, workspaceID, name, index, owner, each.spec.From, each.spec.To)
			unavailable = unavailable || unknown
			if !free {
				continue
			}
			days = append(days, EvictedDay{Asset: id, Aggregate: each.id, From: each.spec.From, To: each.spec.To, Readings: count, Digest: digest})
			cuts = append(cuts, chosen)
		}
	}
	return days, cuts, unavailable
}

func (home *source) bury(owner *asset, day EvictedDay, chosen []cut, at time.Time) {
	for _, each := range chosen {
		meter := each.meter
		for _, key := range each.keys {
			delete(meter.readings, key)
		}
		meter.live = slices.DeleteFunc(meter.live, func(held *reading) bool {
			return held.spec.At.After(each.interior.from) && held.spec.At.Before(each.interior.to)
		})
		meter.gone = append(meter.gone, each.interior)
		meter.buried += len(each.keys)
	}
	owner.evicted = append(owner.evicted, Tombstone{Day: day, Evicted: at})
	home.touch(owner)
}

func retentionOf(seconds int64) (time.Duration, bool) {
	retention := time.Duration(seconds) * time.Second
	return retention, seconds > 0 && retention >= MinRetention && retention <= longestRetention*time.Second
}

func (r *Registry) Evict(workspaceID string, retention time.Duration) (Evicted, error) {
	now, built := r.tick()
	if _, kept := retentionOf(int64(retention / time.Second)); !built || !validID(workspaceID) || !kept || retention%time.Second != 0 {
		return Evicted{}, ErrInvalid
	}
	if r.stopped() {
		return Evicted{}, ErrJournal
	}
	port := r.wired().Uses
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	if sources == nil {
		return Evicted{}, ErrNotFound
	}
	margin := r.margin()
	names := make([]string, 0, len(sources))
	for name := range sources {
		names = append(names, name)
	}
	sort.Strings(names)
	var out Evicted
	unavailable := false
	for _, name := range names {
		home := sources[name]
		days, cuts, unknown := r.plan(workspaceID, name, home, now, retention, margin, port)
		unavailable = unavailable || unknown
		if len(days) == 0 {
			continue
		}
		op := Op{Kind: OpEvict, At: now, Workspace: workspaceID, Source: name, Eviction: &Eviction{Retention: int64(retention / time.Second), Margin: margin, Days: days}}
		if err := r.commit(workspaceID, nil, op); err != nil {
			return out, err
		}
		for index, day := range days {
			home.bury(home.assets[day.Asset], day, cuts[index], now)
			out.Days++
			out.Readings += day.Readings
		}
	}
	if unavailable {
		return out, ErrUnavailable
	}
	return out, nil
}

func (r *Registry) replayEvict(op Op) error {
	now, built := r.tick()
	e := op.Eviction
	retention, kept := retentionOf(e.Retention)
	if !built || !validID(op.Workspace) || !validID(op.Source) || op.ID != "" || !kept || len(e.Days) == 0 || len(e.Days) > maxEvictedPerOp {
		return ErrInvalid
	}
	if e.Margin != r.margin() {
		return errors.New("the eviction states another margin than the recorded profiles give")
	}
	sources, unlock := r.enter(op.Workspace)
	defer unlock()
	home := sources[op.Source]
	if home == nil {
		return ErrNotFound
	}
	index := home.indexed()
	for number, day := range e.Days {
		held := home.aggregates[day.Aggregate]
		if held == nil || held.owner.spec.ID != day.Asset || !held.spec.From.Equal(day.From) || !held.spec.To.Equal(day.To) || !home.evictable(index, held, now, retention) {
			return fmt.Errorf("evicted day %d does not name an approved day due for eviction", number+1)
		}
		chosen, count, digest := held.owner.cuts(day.From, day.To, e.Margin)
		if count == 0 || count != day.Readings || digest != day.Digest {
			return fmt.Errorf("evicted day %d does not remove the readings it states", number+1)
		}
		home.bury(held.owner, day, chosen, now)
	}
	return nil
}

func (r *Registry) Evictions(workspaceID, name, id string) ([]Tombstone, error) {
	if _, built := r.tick(); !built || !validID(workspaceID) || !validID(name) || !validID(id) {
		return nil, ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil || home.assets[id] == nil {
		return nil, ErrNotFound
	}
	return slices.Clone(home.assets[id].evicted), nil
}
