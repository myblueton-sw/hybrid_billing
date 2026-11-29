package egress

import (
	"net/netip"
	"slices"
	"sort"
	"sync"
)

type record struct {
	view     View
	current  *Destination
	pending  *Destination
	proposer string
}

type Registry struct {
	mu         sync.Mutex
	limits     Limits
	workspaces map[string]map[string]*record
}

func NewRegistry(limits Limits) (*Registry, error) {
	if limits.Workspaces < 1 || limits.Workspaces > maxWorkspaces || limits.Destinations < 1 || limits.Destinations > maxDestinations ||
		limits.Allowlist < 0 || limits.Allowlist > maxAllowlist {
		return nil, ErrInvalid
	}
	return &Registry{limits: limits, workspaces: map[string]map[string]*record{}}, nil
}

func refuse(reason string) error { return Refusal{Reason: reason} }

func validID(id string) bool {
	if id == "" || len(id) > maxIDBytes {
		return false
	}
	for index := 0; index < len(id); index++ {
		c := id[index]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == ':' || c == '-') {
			return false
		}
	}
	return true
}

func (a Actor) valid() bool {
	return validID(a.ID) && (a.Kind == KindHuman || a.Kind == KindAssistant || a.Kind == KindSystem)
}

func (a Actor) human() error {
	switch {
	case !a.valid():
		return ErrInvalid
	case a.Kind == KindAssistant:
		return refuse(ReasonAINotAllowed)
	case a.Kind == KindSystem:
		return refuse(ReasonNotHuman)
	}
	return nil
}

func copyDestination(d *Destination) *Destination {
	if d == nil {
		return nil
	}
	out := *d
	out.PrivateAllowlist = slices.Clone(d.PrivateAllowlist)
	return &out
}

func same(a, b *Destination) bool {
	return a != nil && b != nil && a.URL == b.URL && slices.Equal(a.PrivateAllowlist, b.PrivateAllowlist)
}

func (r *Registry) form(d Destination) (*Destination, error) {
	host, port, ok := ParseURL(d.URL)
	if !validID(d.ID) || !ok || len(d.PrivateAllowlist) > r.limits.Allowlist {
		return nil, ErrInvalid
	}
	seen := map[netip.Prefix]bool{}
	for _, p := range d.PrivateAllowlist {
		if !privatePrefix(p) || seen[p] {
			return nil, ErrInvalid
		}
		seen[p] = true
	}
	out := copyDestination(&d)
	out.Host, out.Port = host, port
	return out, nil
}

func (rec *record) snapshot() View {
	v := rec.view
	if rec.current != nil {
		v.Destination = *copyDestination(rec.current)
	}
	v.Pending = copyDestination(rec.pending)
	v.Proposer = rec.proposer
	return v
}

func (r *Registry) Propose(workspace string, d Destination, actor Actor) (View, error) {
	if !validID(workspace) {
		return View{}, ErrInvalid
	}
	if err := actor.human(); err != nil {
		return View{}, err
	}
	want, err := r.form(d)
	if err != nil {
		return View{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	space := r.workspaces[workspace]
	rec := space[want.ID]
	switch {
	case rec == nil && space == nil && len(r.workspaces) >= r.limits.Workspaces, rec == nil && len(space) >= r.limits.Destinations:
		return View{}, ErrLimit
	case rec == nil:
		if space == nil {
			space = map[string]*record{}
			r.workspaces[workspace] = space
		}
		rec = &record{view: View{Destination: Destination{ID: want.ID}, State: StateProposed}}
		space[want.ID] = rec
	case rec.view.State == StateRevoked:
		return View{}, refuse(ReasonRevoked)
	case rec.pending != nil && same(rec.pending, want) && rec.proposer == actor.ID:
		return rec.snapshot(), nil
	case rec.pending != nil:
		return View{}, refuse(ReasonPending)
	case rec.view.State == StateActive && same(rec.current, want):
		return View{}, ErrConflict
	}
	rec.pending, rec.proposer, rec.view.Reason = want, actor.ID, ""
	return rec.snapshot(), nil
}

func (r *Registry) find(workspace, id string) (*record, error) {
	if !validID(workspace) || !validID(id) {
		return nil, ErrInvalid
	}
	rec := r.workspaces[workspace][id]
	if rec == nil {
		return nil, ErrNotFound
	}
	return rec, nil
}

func (r *Registry) Approve(workspace, id string, actor Actor) (View, error) {
	if err := actor.human(); err != nil {
		return View{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, err := r.find(workspace, id)
	switch {
	case err != nil:
		return View{}, err
	case rec.view.State == StateRevoked:
		return View{}, refuse(ReasonRevoked)
	case rec.pending == nil:
		return View{}, refuse(ReasonNotPending)
	case rec.proposer == actor.ID:
		return View{}, refuse(ReasonSelfApproval)
	}
	rec.current, rec.pending = rec.pending, nil
	rec.view.State, rec.view.Approver, rec.view.Reason = StateActive, actor.ID, ""
	return rec.snapshot(), nil
}

func (r *Registry) end(workspace, id string, actor Actor, state string) (View, error) {
	if err := actor.human(); err != nil {
		return View{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, err := r.find(workspace, id)
	switch {
	case err != nil:
		return View{}, err
	case rec.view.State == StateRevoked:
		return View{}, refuse(ReasonRevoked)
	case state == StateStopped && rec.view.State != StateActive:
		return View{}, refuse(ReasonNotActive)
	}
	rec.pending, rec.view.State = nil, state
	return rec.snapshot(), nil
}

func (r *Registry) Stop(workspace, id string, actor Actor) (View, error) {
	return r.end(workspace, id, actor, StateStopped)
}

func (r *Registry) Revoke(workspace, id string, actor Actor) (View, error) {
	return r.end(workspace, id, actor, StateRevoked)
}

func (r *Registry) Close(workspace, id, reason string) (View, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, err := r.find(workspace, id)
	switch {
	case err != nil:
		return View{}, err
	case !validID(reason):
		return View{}, ErrInvalid
	case rec.pending == nil:
		return View{}, refuse(ReasonNotPending)
	}
	rec.pending, rec.view.Reason = nil, reason
	return rec.snapshot(), nil
}

func (r *Registry) Destination(workspace, id string) (View, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, err := r.find(workspace, id)
	if err != nil {
		return View{}, err
	}
	return rec.snapshot(), nil
}

func (r *Registry) List(workspace string) ([]View, error) {
	if !validID(workspace) {
		return nil, ErrInvalid
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []View{}
	for _, rec := range r.workspaces[workspace] {
		out = append(out, rec.snapshot())
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Destination.ID < out[b].Destination.ID })
	return out, nil
}

func (r *Registry) Target(workspace, id string) (Destination, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, err := r.find(workspace, id)
	switch {
	case err != nil:
		return Destination{}, err
	case rec.view.State != StateActive || rec.current == nil:
		return Destination{}, refuse(ReasonNotActive)
	}
	return *copyDestination(rec.current), nil
}
