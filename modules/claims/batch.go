package claims

import (
	"slices"
	"sort"
	"time"
)

type staged struct {
	undo []func()
}

func (st *staged) note(f func()) { st.undo = append(st.undo, f) }

func (st *staged) rollback() {
	for index := len(st.undo) - 1; index >= 0; index-- {
		st.undo[index]()
	}
	st.undo = nil
}

func (r *Registry) Reserve(workspace string, a Application, actor string) (Decision, error) {
	views, refusal, err := r.batch(workspace, []Application{a}, actor, true, false)
	if err != nil {
		return Decision{}, err
	}
	if refusal.Reason != "" {
		return Decision{Reason: refusal.Reason}, nil
	}
	return Decision{Application: views[0]}, nil
}

func (r *Registry) ReserveBatch(workspace string, apps []Application, actor string) ([]ApplicationView, BatchRefusal, error) {
	return r.batch(workspace, apps, actor, true, false)
}

func (r *Registry) Check(workspace string, apps []Application, actor string, hold bool) (BatchRefusal, error) {
	_, refusal, err := r.batch(workspace, apps, actor, false, hold)
	return refusal, err
}

func canonicalLess(a, b Application) bool {
	switch {
	case a.Scope.Contract != b.Scope.Contract:
		return a.Scope.Contract < b.Scope.Contract
	case a.Scope.Component != b.Scope.Component:
		return a.Scope.Component < b.Scope.Component
	case a.Scope.Instance != b.Scope.Instance:
		return a.Scope.Instance < b.Scope.Instance
	case a.Start != b.Start:
		return a.Start < b.Start
	}
	return a.ID < b.ID
}

func (r *Registry) batch(workspace string, apps []Application, actor string, keep, hold bool) ([]ApplicationView, BatchRefusal, error) {
	if len(apps) > r.limits.Batch {
		return nil, BatchRefusal{}, ErrLimit
	}
	formed := make([]Application, len(apps))
	seen := map[string]bool{}
	for index, a := range apps {
		canonical, ok := r.applicationForm(a)
		if !ok || seen[canonical.ID] || canonical.Origin != "" {
			return nil, BatchRefusal{}, ErrInvalid
		}
		seen[canonical.ID] = true
		formed[index] = canonical
	}
	if !validID(workspace) || !validID(actor) || len(apps) == 0 {
		return nil, BatchRefusal{}, ErrInvalid
	}
	order := make([]int, len(formed))
	for index := range order {
		order[index] = index
	}
	sort.Slice(order, func(x, y int) bool { return canonicalLess(formed[order[x]], formed[order[y]]) })
	now := r.enter()
	defer r.leave()
	s := r.workspaces[workspace]
	st := &staged{}
	if s == nil {
		s = emptySpace()
		r.workspaces[workspace] = s
		st.note(func() { delete(r.workspaces, workspace) })
	}
	stored := make([]*application, len(formed))
	for _, index := range order {
		app, reason, err := r.reserveLocked(s, workspace, formed[index], actor, now, st)
		if err != nil || reason != "" {
			st.rollback()
			if hold && reason == ReasonRouteUnknown {
				err = r.storeRouteHold(s, formed[index], now, Op{Kind: OpHold, At: now, Workspace: workspace, Actor: actor, Applications: slices.Clone(formed)})
			}
			return nil, BatchRefusal{Index: index, Application: formed[index].ID, Reason: reason}, err
		}
		stored[index] = app
	}
	if !keep {
		st.rollback()
		return nil, BatchRefusal{}, nil
	}
	if len(st.undo) > 0 {
		if err := r.note(Op{Kind: OpBatch, At: now, Workspace: workspace, Actor: actor, Applications: slices.Clone(formed)}); err != nil {
			st.rollback()
			return nil, BatchRefusal{}, err
		}
	}
	views := make([]ApplicationView, len(stored))
	for index, app := range stored {
		views[index] = r.view(app, now)
	}
	return views, BatchRefusal{}, nil
}

func (r *Registry) reserveLocked(s *space, workspace string, canonical Application, actor string, now time.Time, st *staged) (*application, string, error) {
	var target *application
	if canonical.Replaces != "" {
		if target = s.applications[canonical.Replaces]; target == nil {
			return nil, "", ErrNotFound
		}
	}
	if canonical.CorrectsKind == CorrectsApplication && s.applications[canonical.Corrects] == nil ||
		canonical.CorrectsKind == CorrectsReversal && s.reversals[canonical.Corrects] == nil {
		return nil, "", ErrNotFound
	}
	if existing := s.applications[canonical.ID]; existing != nil {
		if !sameRequest(existing.a, canonical) {
			return nil, "", ErrConflict
		}
		if existing.a.Pinned {
			if state := r.stateOf(existing, now); state == StateReleased || state == StateReplaced {
				return nil, "", ErrRejected
			}
		}
		return existing, "", nil
	}
	if target != nil && (target.a.Scope != canonical.Scope || r.stateOf(target, now) != StateReserved || target.a.Pinned && !canonical.Pinned) {
		return nil, "", ErrRejected
	}
	switch canonical.CorrectsKind {
	case CorrectsApplication:
		corrected := s.applications[canonical.Corrects]
		state := r.stateOf(corrected, now)
		if corrected.a.Scope != canonical.Scope || state != StateConfirmed && state != StateReversed {
			return nil, "", ErrRejected
		}
	case CorrectsReversal:
		rev := s.reversals[canonical.Corrects]
		if rev.state != ReversalEffective || s.applications[rev.r.Application].a.Scope != canonical.Scope {
			return nil, "", ErrRejected
		}
	}
	if reason := r.eligibilityReason(s, canonical, now); reason != "" {
		return nil, reason, nil
	}
	if reason := r.scopeReason(s, canonical, target, now); reason != "" {
		return nil, reason, nil
	}
	newSource := canonical.Mode == ModeSource && s.sources[canonical.Source] == nil
	if len(s.applications) >= r.limits.share(r.limits.Applications) || newSource && len(s.sources) >= r.limits.share(r.limits.Sources) {
		return nil, "", ErrLimit
	}
	app := &application{a: canonical, state: StateReserved, reservedBy: actor, reservedAt: now, digest: applicationDigest(workspace, canonical)}
	if !canonical.Pinned {
		app.expiry = now.Add(time.Duration(canonical.Lifetime) * time.Second)
	}
	s.applications[canonical.ID] = app
	st.note(func() { delete(s.applications, canonical.ID) })
	r.appendScope(s, canonical.Scope, app, st)
	if canonical.Mode == ModeSource {
		if newSource {
			s.sources[canonical.Source] = &source{}
			st.note(func() { delete(s.sources, canonical.Source) })
		}
		src := s.sources[canonical.Source]
		if r.capacityOpen(src, target, now) {
			quantity, amount, currency := src.quantity, src.amount, src.currency
			src.quantity, src.amount, src.currency = canonical.CapQuantity, canonical.CapAmount, canonical.Currency
			st.note(func() { src.quantity, src.amount, src.currency = quantity, amount, currency })
		}
		previous := src.apps
		src.apps = append(src.apps, app)
		st.note(func() { src.apps = previous })
	}
	if target != nil {
		state, by, at := target.state, target.replacedBy, target.replacedAt
		target.state, target.replacedBy, target.replacedAt = StateReplaced, canonical.ID, now
		st.note(func() { target.state, target.replacedBy, target.replacedAt = state, by, at })
	}
	return app, "", nil
}

func (r *Registry) appendScope(s *space, scope Scope, app *application, st *staged) {
	previous, existed := s.scopes[scope]
	s.scopes[scope] = append(previous, app)
	st.note(func() {
		if existed {
			s.scopes[scope] = previous
		} else {
			delete(s.scopes, scope)
		}
	})
}
