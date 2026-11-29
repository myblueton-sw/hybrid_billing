package targetlists

import (
	"sort"
	"sync"
	"time"
)

type entry struct {
	v        View
	targets  []string
	excluded map[string]string
}

type Registry struct {
	mu       sync.Mutex
	limits   Limits
	clock    func() time.Time
	next     uint64
	entries  map[uint64]*entry
	reserved int
}

func New(limits Limits, clock func() time.Time) (*Registry, error) {
	if !limits.valid() || clock == nil {
		return nil, ErrInvalid
	}
	return &Registry{limits: limits, clock: clock, entries: map[uint64]*entry{}}, nil
}

func (r *Registry) Limits() Limits { return r.limits }

func (r *Registry) now() time.Time { return r.clock().UTC().Round(0) }

func (r *Registry) expire(now time.Time) {
	for n, e := range r.entries {
		if !now.Before(e.v.ExpiresAt) || e.v.State != Open {
			r.release(n, e)
		}
	}
}

func (r *Registry) release(n uint64, e *entry) {
	r.reserved -= len(e.targets)
	delete(r.entries, n)
}

func (r *Registry) Fix(f Fix) (View, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !validID(f.Area) || !validID(f.Workspace) || !validID(f.Owner) || !validTerms(f.Filter) || f.Basis == "" || len(f.Basis) > maxIDBytes ||
		f.Revision == "" || len(f.Revision) > maxIDBytes || f.FixedAt.IsZero() || f.Bound <= 0 {
		return View{}, ErrInvalid
	}
	limit := min(r.limits.MaxTargets, f.Bound)
	if len(f.Targets) == 0 {
		return View{}, ErrEmpty
	}
	if len(f.Targets) > limit {
		return View{}, ErrTooMany
	}
	targets := append([]string(nil), f.Targets...)
	sort.Strings(targets)
	for i, id := range targets {
		if !validID(id) || i > 0 && targets[i-1] == id {
			return View{}, ErrInvalid
		}
	}
	now := r.now()
	r.expire(now)
	open := 0
	for _, e := range r.entries {
		if e.v.Workspace == f.Workspace && e.v.Owner == f.Owner {
			open++
		}
	}
	if open >= r.limits.OpenPer {
		return View{}, ErrOpen
	}
	if r.reserved+len(targets) > r.limits.Capacity {
		return View{}, ErrCapacity
	}
	r.next++
	e := &entry{targets: targets, excluded: map[string]string{}, v: View{ID: ListID(r.next), Area: f.Area, Workspace: f.Workspace, Owner: f.Owner,
		Filter: append([]Term(nil), f.Filter...), Basis: f.Basis, Revision: f.Revision, Matched: len(targets), State: Open,
		FixedAt: f.FixedAt.UTC().Round(0), ExpiresAt: now.Add(r.limits.Lifetime)}}
	e.v.Digest = digestOf(e.v, e.targets, e.excluded)
	r.entries[r.next] = e
	r.reserved += len(targets)
	return copyView(e.v), nil
}

func (r *Registry) find(area, workspace, owner, id string) (*entry, error) {
	n, ok := numberOf(id)
	if !ok {
		return nil, ErrNotFound
	}
	r.expire(r.now())
	e := r.entries[n]
	if e == nil || e.v.Area != area || e.v.Workspace != workspace || e.v.Owner != owner {
		return nil, ErrNotFound
	}
	return e, nil
}

func (r *Registry) View(area, workspace, owner, id string) (View, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, err := r.find(area, workspace, owner, id)
	if err != nil {
		return View{}, err
	}
	return copyView(e.v), nil
}

func (r *Registry) Page(area, workspace, owner, id, after string, n int) ([]Target, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if n <= 0 {
		return nil, ErrInvalid
	}
	e, err := r.find(area, workspace, owner, id)
	if err != nil {
		return nil, err
	}
	out := []Target{}
	for i := sort.SearchStrings(e.targets, after); i < len(e.targets) && len(out) < n; i++ {
		if t := e.targets[i]; t != after {
			out = append(out, Target{ID: t, Reason: e.excluded[t]})
		}
	}
	return out, nil
}

func (r *Registry) change(area, workspace, owner, id, digest string, ids []string, exclude bool) (View, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(ids) == 0 || len(ids) > r.limits.MaxChange {
		return View{}, ErrInvalid
	}
	e, err := r.find(area, workspace, owner, id)
	if err != nil {
		return View{}, err
	}
	if e.v.Digest != digest {
		return View{}, ErrChanged
	}
	for _, t := range ids {
		if !validID(t) {
			return View{}, ErrInvalid
		}
		i := sort.SearchStrings(e.targets, t)
		if i == len(e.targets) || e.targets[i] != t {
			return View{}, ErrInvalid
		}
	}
	for _, t := range ids {
		if exclude {
			e.excluded[t] = ReasonUser
		} else {
			delete(e.excluded, t)
		}
	}
	e.v.Excluded = len(e.excluded)
	e.v.Digest = digestOf(e.v, e.targets, e.excluded)
	return copyView(e.v), nil
}

func (r *Registry) Exclude(area, workspace, owner, id, digest string, ids []string) (View, error) {
	return r.change(area, workspace, owner, id, digest, ids, true)
}

func (r *Registry) Include(area, workspace, owner, id, digest string, ids []string) (View, error) {
	return r.change(area, workspace, owner, id, digest, ids, false)
}

func (r *Registry) Effective(area, workspace, owner, id, digest string) (View, []string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, err := r.find(area, workspace, owner, id)
	if err != nil {
		return View{}, nil, err
	}
	if e.v.Digest != digest {
		return View{}, nil, ErrChanged
	}
	out := make([]string, 0, len(e.targets)-len(e.excluded))
	for _, t := range e.targets {
		if e.excluded[t] == "" {
			out = append(out, t)
		}
	}
	return copyView(e.v), out, nil
}

func (r *Registry) close(area, workspace, owner, id, digest, state string) (View, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, err := r.find(area, workspace, owner, id)
	if err != nil {
		return View{}, err
	}
	if digest != "" && e.v.Digest != digest {
		return View{}, ErrChanged
	}
	n, _ := numberOf(id)
	e.v.State = state
	v := copyView(e.v)
	r.release(n, e)
	return v, nil
}

func (r *Registry) Use(area, workspace, owner, id, digest string) (View, error) {
	if digest == "" {
		return View{}, ErrInvalid
	}
	return r.close(area, workspace, owner, id, digest, Used)
}

func (r *Registry) Discard(area, workspace, owner, id string) (View, error) {
	return r.close(area, workspace, owner, id, "", Discarded)
}

func (r *Registry) Open(area, workspace, owner string) []View {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expire(r.now())
	out := []View{}
	for _, e := range r.entries {
		if e.v.Area == area && e.v.Workspace == workspace && e.v.Owner == owner && e.v.State == Open {
			out = append(out, copyView(e.v))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, _ := numberOf(out[i].ID)
		b, _ := numberOf(out[j].ID)
		return out[i].FixedAt.Before(out[j].FixedAt) || out[i].FixedAt.Equal(out[j].FixedAt) && a < b
	})
	return out
}

func (r *Registry) Reserved() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.expire(r.now())
	return r.reserved
}

func copyView(v View) View {
	v.Filter = append([]Term(nil), v.Filter...)
	return v
}
