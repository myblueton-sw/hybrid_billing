package vmhistory

import (
	"sort"
	"time"
)

const (
	ProposeHostScope      ProposalKind = "host_scope"
	VoidHostScopeProposal ProposalKind = "host_scope_void"

	ScopeNone = "none"
)

type HostScope struct {
	ID      string    `json:",omitempty"`
	Host    string    `json:",omitempty"`
	Scope   string    `json:",omitempty"`
	From    time.Time `json:",omitempty"`
	To      time.Time `json:",omitempty"`
	Origins []Origin  `json:",omitempty"`
}

type HostScopeView struct {
	Scope HostScope
	State State
}

type hostScope struct {
	spec   HostScope
	state  State
	reason VoidReason
}

func (spec HostScope) canonical() (HostScope, bool) {
	if !validID(spec.ID) || !validID(spec.Host) || spec.Scope != ScopeNone || !instant(spec.From) || !instant(spec.To) || !spec.To.After(spec.From) || len(spec.Origins) > 0 {
		return HostScope{}, false
	}
	made := spec
	made.From, made.To = spec.From.UTC().Round(0), spec.To.UTC().Round(0)
	if made.From.Unix()%settleGrid != 0 || made.To.Unix()%settleGrid != 0 {
		return HostScope{}, false
	}
	return made, true
}

func (spec HostScope) copied() HostScope {
	made := spec
	made.Origins = copyOrigins(spec.Origins)
	return made
}

func (r *Registry) checkScope(home *source, made HostScope) error {
	owner := home.assets[made.Host]
	switch {
	case owner == nil:
		return ErrNotFound
	case owner.spec.Kind != Host || !owner.holds(made.From, made.To):
		return ErrRejected
	case home.scopes[made.ID] != nil:
		return ErrConflict
	}
	for _, other := range home.scoped[made.Host] {
		if other.state == Live && other.spec.From.Before(made.To) && made.From.Before(other.spec.To) {
			return ErrRejected
		}
	}
	if len(home.scopes) >= r.limits.Assets {
		return ErrLimit
	}
	return nil
}

func (r *Registry) attemptScope(home *source, p Proposal, made staged, dry bool) ([]reach, error) {
	if p.Kind == ProposeHostScope {
		if err := r.checkScope(home, made.scope); err != nil || dry {
			return nil, err
		}
		stored := made.scope
		stored.Origins = []Origin{{Proposal: p.ID}}
		held := &hostScope{spec: stored, state: Live}
		home.scopes[stored.ID] = held
		home.scoped[stored.Host] = append(home.scoped[stored.Host], held)
		return nil, nil
	}
	held := home.scopes[p.Target]
	switch {
	case held == nil:
		return nil, ErrNotFound
	case held.state == Voided:
		return nil, ErrRejected
	case dry:
		return []reach{{asset: home.assets[held.spec.Host], from: held.spec.From, to: held.spec.To}}, nil
	}
	held.state, held.reason = Voided, p.Reason
	return nil, nil
}

func (r *Registry) HostScoped(workspaceID, name, hostID string, from, to time.Time) (bool, error) {
	if _, built := r.tick(); !built || !validID(workspaceID) || !validID(name) || !validID(hostID) || !instant(from) || !instant(to) || !to.After(from) {
		return false, ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil || home.assets[hostID] == nil {
		return false, ErrNotFound
	}
	var parts []stretch
	for _, held := range home.scoped[hostID] {
		if held.state == Live && held.spec.From.Before(to) && from.Before(held.spec.To) {
			parts = append(parts, stretch{from: later(held.spec.From, from), to: earlier(held.spec.To, to)})
		}
	}
	return union(parts, from, to) == seconds(stretch{from: from, to: to}), nil
}

func (r *Registry) HostScopes(workspaceID, name, hostID string) ([]HostScopeView, error) {
	if _, built := r.tick(); !built || !validID(workspaceID) || !validID(name) || !validID(hostID) {
		return nil, ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil || home.assets[hostID] == nil {
		return nil, ErrNotFound
	}
	out := make([]HostScopeView, 0, len(home.scoped[hostID]))
	for _, held := range home.scoped[hostID] {
		out = append(out, HostScopeView{Scope: held.spec.copied(), State: held.state})
	}
	sort.Slice(out, func(a, b int) bool {
		if !out[a].Scope.From.Equal(out[b].Scope.From) {
			return out[a].Scope.From.Before(out[b].Scope.From)
		}
		return out[a].Scope.ID < out[b].Scope.ID
	})
	return out, nil
}
