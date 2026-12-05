package claims

import "time"

func (r *Registry) externalOpens(s *space, a Application, reference string, now time.Time) bool {
	if a.Origin != "" {
		return false
	}
	for _, other := range s.scopes[a.Scope] {
		if other.a.Origin == OriginExternal && other.a.Reference == reference && other.a.ID != a.ID && r.active(other, now) &&
			(a.Mode == ModeInterval && other.a.Term.Start <= a.Start && a.End <= other.a.Term.End || a.Mode == ModeSource && other.a.Source == a.Source) {
			return true
		}
	}
	return false
}

func (r *Registry) routeAllows(s *space, c *component, a Application, now time.Time) bool {
	switch c.c.Route {
	case RoutePlatform:
		return a.Origin == ""
	case RouteExternal:
		if a.Origin == OriginExternal {
			return a.Reference == c.c.Reference
		}
		return r.externalOpens(s, a, c.c.Reference, now)
	}
	return false
}

func externalRoute(s *space, a Application) bool {
	rev := covering(s.contracts[a.Scope.Contract], a.Start, a.End)
	if rev == nil {
		return false
	}
	c := rev.components[a.Scope.Component]
	return c != nil && c.c.Billable && c.instances[a.Scope.Instance] && c.c.Route == RouteExternal && c.c.Reference == a.Reference &&
		(a.Mode == ModeSource || rev.r.From <= a.Term.Start && a.Term.End <= rev.effectiveTo)
}

func (r *Registry) RecordExternal(workspace string, a Application, reference string, term Term, author string) (Decision, error) {
	if a.Origin != "" || a.Reference != "" || a.Term != (Term{}) {
		return Decision{}, ErrInvalid
	}
	input := a
	a.Origin, a.Reference, a.Term = OriginExternal, reference, term
	canonical, formed := r.applicationForm(a)
	if !validID(workspace) || !validID(author) || !formed {
		return Decision{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	s := r.workspaces[workspace]
	if s == nil {
		return Decision{}, ErrRejected
	}
	if existing := s.applications[canonical.ID]; existing != nil {
		if !sameRequest(existing.a, canonical) {
			return Decision{}, ErrConflict
		}
		return Decision{Application: r.view(existing, now)}, nil
	}
	if !externalRoute(s, canonical) {
		return Decision{}, ErrRejected
	}
	if reason := r.scopeReason(s, canonical, nil, now); reason != "" {
		return Decision{Reason: reason}, nil
	}
	if len(s.applications) >= r.limits.share(r.limits.Applications) {
		return Decision{}, ErrLimit
	}
	if err := r.note(Op{Kind: OpExternal, At: now, Workspace: workspace, Actor: author, Application: &input, Reference: reference, Term: termOp(term)}); err != nil {
		return Decision{}, err
	}
	app := &application{a: canonical, state: StatePending, reservedBy: author, reservedAt: now, digest: applicationDigest(workspace, canonical)}
	s.applications[canonical.ID] = app
	s.scopes[canonical.Scope] = append(s.scopes[canonical.Scope], app)
	return Decision{Application: r.view(app, now)}, nil
}

func (r *Registry) ApproveExternal(workspace, id, approver string) (Decision, error) {
	if !validID(workspace) || !validID(id) || !validID(approver) {
		return Decision{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	s := r.workspaces[workspace]
	if s == nil || s.applications[id] == nil || s.applications[id].a.Origin != OriginExternal {
		return Decision{}, ErrNotFound
	}
	app := s.applications[id]
	if app.state != StatePending {
		if app.confirmedBy != approver {
			return Decision{}, ErrConflict
		}
		return Decision{Application: r.view(app, now)}, nil
	}
	if approver == app.reservedBy || !externalRoute(s, app.a) {
		return Decision{}, ErrRejected
	}
	if reason := r.scopeReason(s, app.a, app, now); reason != "" {
		return Decision{Reason: reason}, nil
	}
	newSource := app.a.Mode == ModeSource && s.sources[app.a.Source] == nil
	if newSource && len(s.sources) >= r.limits.share(r.limits.Sources) {
		return Decision{}, ErrLimit
	}
	if err := r.note(Op{Kind: OpExternalApproval, At: now, Workspace: workspace, Actor: approver, ID: id}); err != nil {
		return Decision{}, err
	}
	if app.a.Mode == ModeSource {
		if newSource {
			s.sources[app.a.Source] = &source{}
		}
		src := s.sources[app.a.Source]
		if r.capacityOpen(src, nil, now) {
			src.quantity, src.amount, src.currency = app.a.CapQuantity, app.a.CapAmount, app.a.Currency
		}
		src.apps = append(src.apps, app)
	}
	app.state, app.confirmedBy, app.confirmedAt = StateConfirmed, approver, now
	return Decision{Application: r.view(app, now)}, nil
}
