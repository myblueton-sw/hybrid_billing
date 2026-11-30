package evidence

import "sort"

type HoldView struct {
	Spec   HoldSpec
	State  HoldState
	Reason ReleaseReason
}

type GapRecord struct {
	Spec     GapSpec
	State    GapState
	Artifact string
}

func (r *Registry) listing(workspaceID string, after, limit int) (*workspace, error) {
	if !r.ready() || !validID(workspaceID) || after < 0 || limit < 1 || limit > r.limits.Page {
		return nil, ErrInvalid
	}
	ws := r.find(workspaceID)
	if ws == nil {
		return nil, nil
	}
	r.enter(ws)
	return ws, nil
}

func window(names []string, after, limit int) []string {
	sort.Strings(names)
	if after > len(names) {
		after = len(names)
	}
	end := len(names)
	if limit < end-after {
		end = after + limit
	}
	return names[after:end]
}

func keys[T any](held map[string]T) []string {
	names := make([]string, 0, len(held))
	for name := range held {
		names = append(names, name)
	}
	return names
}

func (r *Registry) BundleIDs(workspaceID string, after, limit int) ([]string, int, error) {
	ws, err := r.listing(workspaceID, after, limit)
	if ws == nil {
		return nil, 0, err
	}
	defer ws.mu.Unlock()
	names := keys(ws.bundles)
	return append([]string(nil), window(names, after, limit)...), len(names), nil
}

func (r *Registry) ArtifactIDs(workspaceID string, after, limit int) ([]string, int, error) {
	ws, err := r.listing(workspaceID, after, limit)
	if ws == nil {
		return nil, 0, err
	}
	defer ws.mu.Unlock()
	names := keys(ws.artifacts)
	return append([]string(nil), window(names, after, limit)...), len(names), nil
}

func (h *hold) view() HoldView {
	spec := h.spec
	spec.Bundles = append([]string(nil), h.spec.Bundles...)
	return HoldView{Spec: spec, State: h.state, Reason: h.reason}
}

func (g *gap) view() GapRecord {
	return GapRecord{Spec: g.spec, State: g.state, Artifact: g.artifact}
}

func (r *Registry) Hold(workspaceID, id string) (HoldView, error) {
	if !r.ready() || !validID(workspaceID) || !validID(id) {
		return HoldView{}, ErrInvalid
	}
	ws := r.find(workspaceID)
	if ws == nil {
		return HoldView{}, ErrNotFound
	}
	r.enter(ws)
	defer ws.mu.Unlock()
	held := ws.holds[id]
	if held == nil {
		return HoldView{}, ErrNotFound
	}
	return held.view(), nil
}

func (r *Registry) HoldList(workspaceID string, after, limit int) ([]HoldView, int, error) {
	ws, err := r.listing(workspaceID, after, limit)
	if ws == nil {
		return nil, 0, err
	}
	defer ws.mu.Unlock()
	names := keys(ws.holds)
	out := []HoldView{}
	for _, name := range window(names, after, limit) {
		out = append(out, ws.holds[name].view())
	}
	return out, len(names), nil
}

func (r *Registry) Gap(workspaceID, id string) (GapRecord, error) {
	if !r.ready() || !validID(workspaceID) || !validID(id) {
		return GapRecord{}, ErrInvalid
	}
	ws := r.find(workspaceID)
	if ws == nil {
		return GapRecord{}, ErrNotFound
	}
	r.enter(ws)
	defer ws.mu.Unlock()
	held := ws.gaps[id]
	if held == nil {
		return GapRecord{}, ErrNotFound
	}
	return held.view(), nil
}

func (r *Registry) GapList(workspaceID string, after, limit int) ([]GapRecord, int, error) {
	ws, err := r.listing(workspaceID, after, limit)
	if ws == nil {
		return nil, 0, err
	}
	defer ws.mu.Unlock()
	names := keys(ws.gaps)
	out := []GapRecord{}
	for _, name := range window(names, after, limit) {
		out = append(out, ws.gaps[name].view())
	}
	return out, len(names), nil
}
