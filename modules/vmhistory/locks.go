package vmhistory

import (
	"sync"
	"time"
)

func (r *Registry) tick() (time.Time, bool) {
	if r == nil {
		return time.Time{}, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.built {
		return time.Time{}, false
	}
	if read := r.clock().UTC().Round(0); read.After(r.now) {
		r.now = read
	}
	return r.now, true
}

func (r *Registry) enter(workspaceID string) (map[string]*source, func()) {
	r.mu.Lock()
	lock, sources := r.locks[workspaceID], r.workspaces[workspaceID]
	r.mu.Unlock()
	if lock == nil {
		return nil, func() {}
	}
	lock.Lock()
	return sources, lock.Unlock
}

func (r *Registry) admit(workspaceID string) (map[string]*source, func(), error) {
	r.mu.Lock()
	lock, sources := r.locks[workspaceID], r.workspaces[workspaceID]
	if lock == nil {
		if len(r.locks) >= r.limits.Workspaces {
			r.mu.Unlock()
			return nil, func() {}, ErrLimit
		}
		lock, sources = &sync.Mutex{}, map[string]*source{}
		r.locks[workspaceID], r.workspaces[workspaceID] = lock, sources
	}
	r.mu.Unlock()
	lock.Lock()
	return sources, lock.Unlock, nil
}

func (r *Registry) Admitted() int {
	if _, built := r.tick(); !built {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.locks)
}
