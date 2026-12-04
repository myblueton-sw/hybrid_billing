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
		spec := home.assets[id].spec
		spec.Origins = copyOrigins(spec.Origins)
		out.Items = append(out.Items, spec)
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
		spec := held.spec
		spec.Origins = copyOrigins(spec.Origins)
		out.Items = append(out.Items, spec)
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
		spec := meter.spec
		spec.Origins = copyOrigins(spec.Origins)
		out.Items = append(out.Items, CounterView{Counter: spec, State: meter.state})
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
		spec := held.spec
		spec.Origins = copyOrigins(spec.Origins)
		out.Items = append(out.Items, spec)
	}
	return out, nil
}

func (r *Registry) Held(workspaceID string) (Held, error) {
	if _, built := r.tick(); !built || !validID(workspaceID) {
		return Held{}, ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	out := Held{Sources: len(sources), JournalBytes: r.spentBy(workspaceID)}
	for _, home := range sources {
		out.Assets += len(home.assets)
		out.Spans += len(home.spans)
		out.Counters += len(home.counters)
		out.Proposals += len(home.proposals)
		for _, meter := range home.counters {
			out.Readings += int64(len(meter.readings))
		}
	}
	return out, nil
}

func (r *Registry) Workspaces() []string {
	if _, built := r.tick(); !built {
		return nil
	}
	r.mu.Lock()
	out := make([]string, 0, len(r.locks))
	for id := range r.locks {
		out = append(out, id)
	}
	r.mu.Unlock()
	sort.Strings(out)
	return out
}

type SourceView struct {
	Name       string
	Sequence   uint64
	Assets     int
	Spans      int
	Placements int
	Counters   int
	Pending    int
	Records    int
	Statements int
}

func (r *Registry) Sources(workspaceID string) ([]SourceView, error) {
	if _, built := r.tick(); !built || !validID(workspaceID) {
		return nil, ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	out := make([]SourceView, 0, len(sources))
	for name, home := range sources {
		out = append(out, SourceView{Name: name, Sequence: home.sequence, Assets: len(home.assets), Spans: len(home.spans), Placements: len(home.placements),
			Counters: len(home.counters), Pending: home.pending, Records: len(home.records), Statements: len(home.statements)})
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Name < out[b].Name })
	return out, nil
}

func (r *Registry) StatementHosts(workspaceID, name, id string) (map[string]bool, error) {
	if _, built := r.tick(); !built || !validID(workspaceID) || !validID(name) || !validID(id) {
		return nil, ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil || home.statements[id] == nil {
		return nil, ErrNotFound
	}
	sealed := home.statements[id]
	out := map[string]bool{}
	for _, cited := range sealed.spec.Citations {
		out[cited.Host] = true
	}
	for _, held := range home.records {
		if held.ordinal > sealed.records {
			continue
		}
		for _, share := range held.spec.Shares {
			if share.Organization == sealed.spec.Organization {
				out[held.spec.Host] = true
			}
		}
	}
	return out, nil
}

func (r *Registry) Asset(workspaceID, name, id string) (Asset, error) {
	if _, built := r.tick(); !built || !validID(workspaceID) || !validID(name) || !validID(id) {
		return Asset{}, ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil || home.assets[id] == nil {
		return Asset{}, ErrNotFound
	}
	spec := home.assets[id].spec
	spec.Origins = copyOrigins(spec.Origins)
	return spec, nil
}
