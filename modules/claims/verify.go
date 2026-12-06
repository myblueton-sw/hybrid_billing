package claims

import (
	"fmt"
	"slices"
)

func (r *Registry) verify() error {
	if r.limits.Workspaces > 0 && len(r.workspaces) > r.limits.Workspaces {
		return fmt.Errorf("%d workspaces exceed the limit", len(r.workspaces))
	}
	for workspace, s := range r.workspaces {
		if err := r.verifySpace(s); err != nil {
			return fmt.Errorf("workspace %s: %w", workspace, err)
		}
	}
	return nil
}

func (r *Registry) verifySpace(s *space) error {
	if err := r.verifyCounts(s); err != nil {
		return err
	}
	if err := verifyIdentifiers(s); err != nil {
		return err
	}
	if err := r.verifyScopes(s); err != nil {
		return err
	}
	if err := r.verifySources(s); err != nil {
		return err
	}
	return r.verifyReversals(s)
}

func (r *Registry) verifyCounts(s *space) error {
	switch {
	case len(s.contracts) > r.limits.Contracts:
		return fmt.Errorf("%d contracts exceed the limit", len(s.contracts))
	case len(s.applications) > r.limits.share(r.limits.Applications):
		return fmt.Errorf("%d applications exceed the limit", len(s.applications))
	case len(s.sources) > r.limits.share(r.limits.Sources):
		return fmt.Errorf("%d sources exceed the limit", len(s.sources))
	case len(s.holds) > r.limits.share(r.limits.Holds):
		return fmt.Errorf("%d holds exceed the limit", len(s.holds))
	case len(s.dismissals) > r.limits.share(r.limits.Dismissals):
		return fmt.Errorf("%d dismissals exceed the limit", len(s.dismissals))
	}
	for contract, revisions := range s.contracts {
		if len(revisions) > r.limits.Revisions {
			return fmt.Errorf("contract %s has %d revisions", contract, len(revisions))
		}
		for index, rev := range revisions {
			if rev.number != index+1 || len(rev.r.Components) > r.limits.Components || rev.withdrawnBy != "" && rev.approver != "" {
				return fmt.Errorf("revision %d of contract %s is out of order, too large, or both withdrawn and approved", rev.number, contract)
			}
		}
	}
	for id, app := range s.applications {
		if len(app.reversals) > r.limits.Reversals {
			return fmt.Errorf("application %s has %d reversals", id, len(app.reversals))
		}
	}
	return nil
}

func verifyIdentifiers(s *space) error {
	for id, app := range s.applications {
		if app.a.ID != id || !slices.Contains(s.scopes[app.a.Scope], app) {
			return fmt.Errorf("application %s is not stored under its identifier and scope", id)
		}
		for index, rev := range app.reversals {
			if s.reversals[rev.r.ID] != rev || rev.r.Application != id || slices.Index(app.reversals, rev) != index {
				return fmt.Errorf("a reversal of %s is not stored under its identifier", id)
			}
		}
	}
	for scope, apps := range s.scopes {
		for index, app := range apps {
			if s.applications[app.a.ID] != app || app.a.Scope != scope || slices.Index(apps, app) != index {
				return fmt.Errorf("scope %v lists an application twice or one it does not hold", scope)
			}
		}
	}
	for id, rev := range s.reversals {
		app := s.applications[rev.r.Application]
		if rev.r.ID != id || app == nil || !slices.Contains(app.reversals, rev) {
			return fmt.Errorf("reversal %s does not belong to its application", id)
		}
	}
	for id, h := range s.holds {
		if h.v.ID != id {
			return fmt.Errorf("hold %s is not stored under its identifier", id)
		}
		for _, app := range h.v.Applications {
			if s.applications[app] == nil {
				return fmt.Errorf("hold %s names an unknown application", id)
			}
		}
	}
	for key, d := range s.dismissals {
		if pairKey(d.v.Source, d.v.Other) != key || d.v.Source == d.v.Other {
			return fmt.Errorf("dismissal %v is not stored under its pair", key)
		}
	}
	return nil
}

func (r *Registry) verifyScopes(s *space) error {
	for scope, apps := range s.scopes {
		live := []*application{}
		for _, app := range apps {
			if r.active(app, r.now) {
				live = append(live, app)
			}
		}
		for index, x := range live {
			for _, y := range live[index+1:] {
				if x.a.Mode != y.a.Mode || x.a.Currency != y.a.Currency {
					return fmt.Errorf("scope %v holds two modes or currencies", scope)
				}
				if x.a.Mode == ModeInterval && x.a.Start < y.a.End && y.a.Start < x.a.End {
					return fmt.Errorf("%s and %s overlap", x.a.ID, y.a.ID)
				}
			}
		}
	}
	return nil
}

func (r *Registry) verifySources(s *space) error {
	for id, app := range s.applications {
		if app.a.Mode == ModeSource && r.active(app, r.now) && (s.sources[app.a.Source] == nil || !slices.Contains(s.sources[app.a.Source].apps, app)) {
			return fmt.Errorf("application %s is not counted on its source", id)
		}
	}
	for id, src := range s.sources {
		var scope *Scope
		quantity, amount := r.value("0"), r.value("0")
		for _, app := range src.apps {
			if app.a.Source != id || s.applications[app.a.ID] != app {
				return fmt.Errorf("source %s counts an application it does not hold", id)
			}
			if !r.active(app, r.now) {
				continue
			}
			if scope != nil && *scope != app.a.Scope {
				return fmt.Errorf("source %s is claimed under two scopes", id)
			}
			copied := app.a.Scope
			scope = &copied
			if app.a.CapQuantity != src.quantity || app.a.CapAmount != src.amount || app.a.Currency != src.currency {
				return fmt.Errorf("source %s has two capacities", id)
			}
			q, m := r.remaining(app)
			quantity, amount = quantity.Plus(q), amount.Plus(m)
		}
		if scope != nil && (r.value(src.quantity).Less(quantity) || r.value(src.amount).Less(amount)) {
			return fmt.Errorf("source %s is claimed over its capacity", id)
		}
	}
	return nil
}

func (r *Registry) verifyReversals(s *space) error {
	for id, app := range s.applications {
		quantity, amount := r.reversed(app)
		if r.value(app.a.Quantity).Less(quantity) || r.value(app.a.Amount).Less(amount) {
			return fmt.Errorf("application %s is reversed beyond its amount", id)
		}
		effective := 0
		for _, rev := range app.reversals {
			if rev.state == ReversalEffective {
				effective++
			}
		}
		if effective > 0 && app.state != StateConfirmed {
			return fmt.Errorf("application %s is reversed without being confirmed", id)
		}
	}
	return nil
}
