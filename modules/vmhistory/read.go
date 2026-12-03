package vmhistory

import (
	"sort"
	"time"
)

func (r *Registry) Assets(workspaceID, name, after string, limit int) (AssetPage, error) {
	_, built := r.tick()
	if !built || !validID(workspaceID) || !validID(name) || (after != "" && !validID(after)) || limit < 1 || limit > r.limits.Page {
		return AssetPage{}, ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil {
		return AssetPage{}, ErrNotFound
	}
	ids := make([]string, 0, len(home.assets))
	for id := range home.assets {
		if id > after {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	out := AssetPage{Sequence: home.sequence, More: len(ids) > limit}
	if out.More {
		ids = ids[:limit]
	}
	for _, id := range ids {
		out.Items = append(out.Items, home.assets[id].spec)
	}
	return out, nil
}

func (r *Registry) owner(workspaceID, name, id string, positioned bool, limit int) (*source, *asset, func(), error) {
	if _, built := r.tick(); !built || !validID(workspaceID) || !validID(name) || !validID(id) || !positioned || limit < 1 || limit > r.limits.Page {
		return nil, nil, func() {}, ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	home := sources[name]
	if home == nil || home.assets[id] == nil {
		return nil, nil, unlock, ErrNotFound
	}
	return home, home.assets[id], unlock, nil
}

func (r *Registry) Spans(workspaceID, name, id string, after time.Time, limit int) (SpanPage, error) {
	home, owner, unlock, err := r.owner(workspaceID, name, id, after.IsZero() || instant(after), limit)
	defer unlock()
	if err != nil {
		return SpanPage{}, err
	}
	first := 0
	if !after.IsZero() {
		first = sort.Search(len(owner.live), func(index int) bool { return owner.live[index].spec.From.After(after) })
	}
	out := SpanPage{Sequence: home.sequence, Change: owner.change}
	for _, held := range owner.live[first:] {
		if len(out.Items) == limit {
			out.More = true
			break
		}
		out.Items = append(out.Items, held.spec)
	}
	return out, nil
}

func (r *Registry) Counters(workspaceID, name, id, after string, limit int) (CounterPage, error) {
	home, owner, unlock, err := r.owner(workspaceID, name, id, after == "" || validID(after), limit)
	defer unlock()
	if err != nil {
		return CounterPage{}, err
	}
	first := sort.Search(len(owner.counters), func(index int) bool { return owner.counters[index].spec.ID > after })
	out := CounterPage{Sequence: home.sequence, Change: owner.change}
	for _, meter := range owner.counters[first:] {
		if len(out.Items) == limit {
			out.More = true
			break
		}
		out.Items = append(out.Items, CounterView{Counter: meter.spec, State: meter.state})
	}
	return out, nil
}

func (r *Registry) Readings(workspaceID, name, id string, after time.Time, limit int) (ReadingPage, error) {
	_, built := r.tick()
	if !built || !validID(workspaceID) || !validID(name) || !validID(id) || (!after.IsZero() && !instant(after)) || limit < 1 || limit > r.limits.Page {
		return ReadingPage{}, ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil || home.counters[id] == nil {
		return ReadingPage{}, ErrNotFound
	}
	meter := home.counters[id]
	if meter.state != Live {
		return ReadingPage{}, ErrRejected
	}
	first := 0
	if !after.IsZero() {
		first = sort.Search(len(meter.live), func(index int) bool { return meter.live[index].spec.At.After(after) })
	}
	out := ReadingPage{Sequence: home.sequence, Change: meter.owner.change}
	for _, held := range meter.live[first:] {
		if len(out.Items) == limit {
			out.More = true
			break
		}
		out.Items = append(out.Items, held.spec)
	}
	return out, nil
}

func (r *Registry) Held(workspaceID string) (Held, error) {
	if _, built := r.tick(); !built || !validID(workspaceID) {
		return Held{}, ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	out := Held{Sources: len(sources)}
	for _, home := range sources {
		out.Assets += len(home.assets)
		out.Spans += len(home.spans)
		out.Counters += len(home.counters)
		for _, meter := range home.counters {
			out.Readings += int64(len(meter.readings))
		}
	}
	return out, nil
}

func (r *Registry) Admitted() int {
	if _, built := r.tick(); !built {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.locks)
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
