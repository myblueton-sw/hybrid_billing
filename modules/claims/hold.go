package claims

import (
	"slices"
	"sort"
	"time"
)

type hold struct {
	v HoldView
}

func routeHoldID(a Application) string {
	p := newPrinter(holdLabel)
	p.fields(HoldRouteUnknown, a.Scope.Contract, a.Scope.Component, a.Scope.Instance, a.Start, a.End)
	return "h-" + p.hex()[:40]
}

func ConflictHoldID(candidate string) string {
	p := newPrinter(holdLabel)
	p.fields(HoldClaimConflict, candidate)
	return "h-" + p.hex()[:40]
}

func (r *Registry) storeRouteHold(s *space, a Application, now time.Time, op Op) error {
	id := routeHoldID(a)
	if s.holds[id] == nil && len(s.holds) >= r.limits.share(r.limits.Holds) {
		return ErrLimit
	}
	if err := r.note(op); err != nil {
		return err
	}
	if h := s.holds[id]; h != nil {
		h.v.Count++
		h.v.LastSeen, h.v.Calculation = now, a.Calculation
		return nil
	}
	s.holds[id] = &hold{v: HoldView{ID: id, Kind: HoldRouteUnknown, Scope: a.Scope, Start: a.Start, End: a.End, Calculation: a.Calculation, Count: 1, FirstSeen: now, LastSeen: now}}
	return nil
}

func routeKnown(s *space, v HoldView) bool {
	rev := covering(s.contracts[v.Scope.Contract], v.Start, v.End)
	if rev == nil {
		return false
	}
	c := rev.components[v.Scope.Component]
	return c != nil && c.instances[v.Scope.Instance] && c.c.Route != RouteUnknown
}

func viewHold(s *space, h *hold) HoldView {
	out := h.v
	out.Applications = slices.Clone(h.v.Applications)
	switch {
	case out.Kind == HoldRouteUnknown && routeKnown(s, out), out.Kind == HoldClaimConflict && out.ApprovedBy != "":
		out.State = HoldResolved
	default:
		out.State = HoldHeld
	}
	return out
}

func (r *Registry) Hold(workspace, id string) (HoldView, error) {
	if !validID(workspace) || !validID(id) {
		return HoldView{}, ErrInvalid
	}
	r.enter()
	defer r.leave()
	s := r.workspaces[workspace]
	if s == nil || s.holds[id] == nil {
		return HoldView{}, ErrNotFound
	}
	return viewHold(s, s.holds[id]), nil
}

func (r *Registry) Holds(workspace, contract string) ([]HoldView, error) {
	if !validID(workspace) || !validID(contract) {
		return nil, ErrInvalid
	}
	r.enter()
	defer r.leave()
	s := r.workspaces[workspace]
	out := []HoldView{}
	if s == nil {
		return out, nil
	}
	for _, h := range s.holds {
		if h.v.Scope.Contract == contract || h.v.Kind == HoldClaimConflict && r.conflictTouches(s, h, contract) {
			out = append(out, viewHold(s, h))
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].ID < out[b].ID })
	return out, nil
}

func (r *Registry) conflictTouches(s *space, h *hold, contract string) bool {
	for _, id := range h.v.Applications {
		if s.applications[id].a.Scope.Contract == contract {
			return true
		}
	}
	return false
}

func (r *Registry) RecordConflict(workspace, candidate string, ids []string, reason, actor string) (HoldView, error) {
	if len(ids) > r.limits.Batch {
		return HoldView{}, ErrLimit
	}
	sorted := slices.Clone(ids)
	sort.Strings(sorted)
	for index, id := range sorted {
		if !validID(id) || index > 0 && sorted[index-1] == id {
			return HoldView{}, ErrInvalid
		}
	}
	if !validID(workspace) || !validID(candidate) || !validID(reason) || !validID(actor) || len(ids) == 0 {
		return HoldView{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	s := r.workspaces[workspace]
	for _, id := range sorted {
		if s == nil || s.applications[id] == nil {
			return HoldView{}, ErrNotFound
		}
	}
	id := ConflictHoldID(candidate)
	if h := s.holds[id]; h != nil {
		if !slices.Equal(h.v.Applications, sorted) || h.v.Reason != reason {
			return HoldView{}, ErrConflict
		}
		return viewHold(s, h), nil
	}
	if len(s.holds) >= r.limits.share(r.limits.Holds) {
		return HoldView{}, ErrLimit
	}
	if err := r.note(Op{Kind: OpConflict, At: now, Workspace: workspace, Actor: actor, Candidate: candidate, IDs: slices.Clone(sorted), Reason: reason}); err != nil {
		return HoldView{}, err
	}
	h := &hold{v: HoldView{ID: id, Kind: HoldClaimConflict, Candidate: candidate, Applications: sorted, Reason: reason, Count: 1, FirstSeen: now, LastSeen: now, RecordedBy: actor}}
	s.holds[id] = h
	return viewHold(s, h), nil
}

func (r *Registry) conflictHold(workspace, candidate, actor string) (*space, *hold, error) {
	if !validID(workspace) || !validID(candidate) || !validID(actor) {
		return nil, nil, ErrInvalid
	}
	s := r.workspaces[workspace]
	if s == nil || s.holds[ConflictHoldID(candidate)] == nil {
		return nil, nil, ErrNotFound
	}
	return s, s.holds[ConflictHoldID(candidate)], nil
}

func (r *Registry) ConflictHold(workspace, candidate string) (HoldView, error) {
	r.enter()
	defer r.leave()
	s, h, err := r.conflictHold(workspace, candidate, candidate)
	if err != nil {
		return HoldView{}, err
	}
	return viewHold(s, h), nil
}

func (r *Registry) ResolveConflict(workspace, candidate, actor string) (HoldView, error) {
	now := r.enter()
	defer r.leave()
	s, h, err := r.conflictHold(workspace, candidate, actor)
	if err != nil {
		return HoldView{}, err
	}
	if h.v.ResolvedBy != "" {
		if h.v.ResolvedBy != actor {
			return HoldView{}, ErrConflict
		}
		return viewHold(s, h), nil
	}
	if err := r.note(Op{Kind: OpConflictResolve, At: now, Workspace: workspace, Actor: actor, Candidate: candidate}); err != nil {
		return HoldView{}, err
	}
	h.v.ResolvedBy = actor
	return viewHold(s, h), nil
}

func (r *Registry) ApproveResolution(workspace, candidate, approver string) (HoldView, error) {
	now := r.enter()
	defer r.leave()
	s, h, err := r.conflictHold(workspace, candidate, approver)
	if err != nil {
		return HoldView{}, err
	}
	switch {
	case h.v.ApprovedBy == approver:
		return viewHold(s, h), nil
	case h.v.ApprovedBy != "":
		return HoldView{}, ErrConflict
	case h.v.ResolvedBy == "" || h.v.ResolvedBy == approver:
		return HoldView{}, ErrRejected
	}
	if err := r.note(Op{Kind: OpConflictApproval, At: now, Workspace: workspace, Actor: approver, Candidate: candidate}); err != nil {
		return HoldView{}, err
	}
	h.v.ApprovedBy, h.v.ApprovedAt = approver, now
	return viewHold(s, h), nil
}
