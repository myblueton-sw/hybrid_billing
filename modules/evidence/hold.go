package evidence

import (
	"sort"
	"time"
)

type hold struct {
	spec   HoldSpec
	print  string
	state  HoldState
	reason ReleaseReason
	ended  time.Time
}

type gap struct {
	spec     GapSpec
	print    string
	state    GapState
	artifact string
	ended    time.Time
}

func (r *Registry) uncovered(ws *workspace, names []string) Listed {
	var exposed []string
	for _, name := range names {
		if named := ws.bundles[name]; named != nil {
			if broken, risk := ws.exposure(named); broken+risk > 0 {
				exposed = append(exposed, name)
			}
		}
	}
	return r.listed(exposed)
}

func (r *Registry) remoteOnly(ws *workspace, bundles []*bundle) []string {
	seen := map[string]bool{}
	var out []string
	for _, named := range bundles {
		for _, item := range named.entries {
			id := item.artifact.spec.ID
			if !seen[id] && item.artifact.heldUntil(ws.now, ws.now) && !item.artifact.copied() {
				out = append(out, id)
			}
			seen[id] = true
		}
	}
	sort.Strings(out)
	return out
}

func (r *Registry) holding(ws *workspace, h *hold) Holding {
	covered := ws.covered(h)
	names := make([]string, 0, len(covered))
	for _, named := range covered {
		names = append(names, named.spec.ID)
	}
	out := Holding{State: h.state, Exposed: r.uncovered(ws, names)}
	if h.state != Active {
		return out
	}
	remote := r.remoteOnly(ws, covered)
	out.RemoteOnly = r.listed(append([]string(nil), remote...))
	if r.config.HoldCopy == CopyOnHold {
		out.CopyNeeded = remote
	}
	return out
}

func (spec HoldSpec) valid() bool {
	if !validID(spec.WorkspaceID) || !validID(spec.ID) || !validID(spec.Reason) || !validID(spec.Placer) {
		return false
	}
	if spec.Scope.set() {
		return len(spec.Bundles) == 0 && validID(spec.Scope.Customer) && validID(spec.Scope.Period)
	}
	return len(spec.Bundles) > 0
}

func (r *Registry) PlaceHold(spec HoldSpec) (Holding, error) {
	if !r.ready() || !spec.valid() {
		return Holding{}, ErrInvalid
	}
	seen := map[string]bool{}
	for _, name := range spec.Bundles {
		if !validID(name) || seen[name] {
			return Holding{}, ErrInvalid
		}
		seen[name] = true
	}
	if len(spec.Bundles) > r.limits.HoldBundles {
		return Holding{}, ErrLimit
	}
	names := append([]string(nil), spec.Bundles...)
	sort.Strings(names)
	print := join(append([]string{spec.ID, spec.Reason, spec.Placer, spec.Scope.Customer, spec.Scope.Period}, names...)...)
	ws := r.find(spec.WorkspaceID)
	if ws == nil && spec.Scope.set() {
		made, err := r.obtain(spec.WorkspaceID)
		if err != nil {
			return Holding{}, err
		}
		ws = made
	}
	if ws == nil {
		positions := make([]int, len(spec.Bundles))
		for position := range positions {
			positions[position] = position
		}
		return Holding{Positions: positions}, ErrNotFound
	}
	r.enter(ws)
	defer ws.mu.Unlock()
	if ws.buried(holdRecord, spec.ID) {
		return Holding{}, ErrConflict
	}
	if held := ws.holds[spec.ID]; held != nil {
		if held.print != print {
			return Holding{}, ErrConflict
		}
		return r.holding(ws, held), nil
	}
	var absent, gone []int
	for position, name := range spec.Bundles {
		switch named := ws.bundles[name]; {
		case named == nil && ws.buried(bundleRecord, name):
			gone = append(gone, position)
		case named == nil:
			absent = append(absent, position)
		case named.state == Purged:
			gone = append(gone, position)
		}
	}
	if len(absent) > 0 {
		return Holding{Positions: absent}, ErrNotFound
	}
	if len(gone) > 0 {
		return Holding{Positions: gone}, ErrRejected
	}
	if len(ws.holds) >= r.limits.Holds {
		return Holding{}, ErrLimit
	}
	stored := spec
	stored.Bundles = append([]string(nil), spec.Bundles...)
	made := &hold{spec: stored, print: print, state: Active}
	ws.holds[spec.ID] = made
	if spec.Scope.set() {
		key := spec.Scope.key()
		if ws.scoped[key] == nil {
			ws.scoped[key] = map[string]bool{}
		}
		ws.scoped[key][spec.ID] = true
	}
	for _, name := range names {
		ws.bundles[name].holds[spec.ID] = true
	}
	return r.holding(ws, made), nil
}

func (r *Registry) ReleaseHold(workspaceID, id string, reason ReleaseReason) error {
	if !r.ready() || !validID(workspaceID) || !validID(id) || !reason.known() {
		return ErrInvalid
	}
	ws := r.find(workspaceID)
	if ws == nil {
		return ErrNotFound
	}
	r.enter(ws)
	defer ws.mu.Unlock()
	if ws.buried(holdRecord, id) {
		return ErrConflict
	}
	held := ws.holds[id]
	if held == nil {
		return ErrNotFound
	}
	if held.state == Released {
		if held.reason != reason {
			return ErrConflict
		}
		return nil
	}
	held.state, held.reason, held.ended = Released, reason, ws.now
	if key := held.spec.Scope.key(); held.spec.Scope.set() {
		delete(ws.scoped[key], id)
		if len(ws.scoped[key]) == 0 {
			delete(ws.scoped, key)
		}
	}
	for _, name := range held.spec.Bundles {
		if named := ws.bundles[name]; named != nil {
			delete(named.holds, id)
		}
	}
	return nil
}

func (r *Registry) RecordGap(spec GapSpec) (GapState, error) {
	if !r.ready() || !validID(spec.WorkspaceID) || !validID(spec.ID) || !validID(spec.Customer) || !validID(spec.Period) || spec.Role.rank() < 0 || !spec.Reason.known() || !validID(spec.Owner) || !validID(spec.Path) {
		return "", ErrInvalid
	}
	print := join(spec.ID, spec.Customer, spec.Period, string(spec.Role), string(spec.Reason), spec.Owner, spec.Path)
	ws, err := r.obtain(spec.WorkspaceID)
	if err != nil {
		return "", err
	}
	r.enter(ws)
	defer ws.mu.Unlock()
	if ws.buried(gapRecord, spec.ID) {
		return "", ErrConflict
	}
	if held := ws.gaps[spec.ID]; held != nil {
		if held.print != print {
			return "", ErrConflict
		}
		return held.state, nil
	}
	if len(ws.gaps) >= r.limits.Gaps {
		return "", ErrLimit
	}
	ws.gaps[spec.ID] = &gap{spec: spec, print: print, state: GapOpen}
	return GapOpen, nil
}

func (r *Registry) CloseGap(workspaceID, id, artifactID string) error {
	if !r.ready() || !validID(workspaceID) || !validID(id) || !validID(artifactID) {
		return ErrInvalid
	}
	ws := r.find(workspaceID)
	if ws == nil {
		return ErrNotFound
	}
	r.enter(ws)
	defer ws.mu.Unlock()
	if ws.buried(gapRecord, id) {
		return ErrConflict
	}
	held := ws.gaps[id]
	if held == nil {
		return ErrNotFound
	}
	if held.state == GapClosed {
		if held.artifact != artifactID {
			return ErrConflict
		}
		return nil
	}
	if ws.buried(artifactRecord, artifactID) {
		return ErrRejected
	}
	with := ws.artifacts[artifactID]
	if with == nil {
		return ErrNotFound
	}
	if with.spec.Kind != held.spec.Role || !with.heldUntil(ws.now, ws.now) {
		return ErrRejected
	}
	held.state, held.artifact, held.ended = GapClosed, artifactID, ws.now
	return nil
}

func (r *Registry) open(ws *workspace, customer, period string) []string {
	var ids []string
	for id, known := range ws.gaps {
		if known.state == GapOpen && known.spec.Customer == customer && known.spec.Period == period {
			ids = append(ids, id)
		}
	}
	return ids
}

func (r *Registry) Gaps(workspaceID, customer, period string) (Listed, error) {
	if !r.ready() || !validID(workspaceID) || !validID(customer) || !validID(period) {
		return Listed{}, ErrInvalid
	}
	ws := r.find(workspaceID)
	if ws == nil {
		return Listed{}, nil
	}
	r.enter(ws)
	defer ws.mu.Unlock()
	return r.listed(r.open(ws, customer, period)), nil
}
