package normalize

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type workspace struct {
	mu         sync.Mutex
	runs       map[string]*run
	rows       int
	adopted    map[MappingKey]*adoption
	proposed   map[MappingKey]*adoption
	counted    map[CountKey]*pointer
	superseded map[string]bool
	replacing  map[CountKey]*replacement
	conflicts  map[CountKey]map[string]bool
	gone       map[string]Tombstone
}

type Registry struct {
	mu         sync.Mutex
	defs       sync.RWMutex
	built      bool
	limits     Limits
	profile    decimal.Profile
	profiles   map[string]decimal.Profile
	clock      func() time.Time
	last       time.Time
	targets    map[string]*target
	mappings   map[MappingKey][]*revision
	workspaces map[string]*workspace
	rows       atomic.Int64
	inputs     Inputs
	recorder   atomic.Pointer[recorderBox]
	replaying  atomic.Bool
	replayAt   time.Time
	replayed   *ManifestState
	failed     atomic.Bool
	active     atomic.Int64
}

func NewRegistry(limits Limits, profile decimal.Profile, clock func() time.Time) (*Registry, error) {
	if !limits.valid() || !profile.Valid() || clock == nil {
		return nil, ErrInvalid
	}
	return &Registry{built: true, limits: limits, profile: profile, clock: clock, targets: map[string]*target{}, mappings: map[MappingKey][]*revision{}, workspaces: map[string]*workspace{}}, nil
}

func (r *Registry) now() (time.Time, bool) {
	if r == nil || !r.built || r.failed.Load() {
		return time.Time{}, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.replaying.Load() {
		if r.replayAt.After(r.last) {
			r.last = r.replayAt
		}
		return r.replayAt, true
	}
	if read := r.clock(); read.After(r.last) {
		r.last = read
	}
	return r.last, true
}

func (r *Registry) space(id string) *workspace {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.workspaces[id]
}

func (r *Registry) admit(id string) (*workspace, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if ws := r.workspaces[id]; ws != nil {
		return ws, nil
	}
	if !r.replaying.Load() && r.active.Load() >= int64(r.limits.Workspaces) {
		return nil, ErrLimit
	}
	ws := &workspace{runs: map[string]*run{}, adopted: map[MappingKey]*adoption{}, proposed: map[MappingKey]*adoption{}, counted: map[CountKey]*pointer{}, superseded: map[string]bool{}, replacing: map[CountKey]*replacement{}, conflicts: map[CountKey]map[string]bool{}, gone: map[string]Tombstone{}}
	r.workspaces[id] = ws
	return ws, nil
}

func (r *Registry) locked(id string) *workspace {
	ws := r.space(id)
	if ws != nil {
		ws.mu.Lock()
	}
	return ws
}

func reserve(counter *atomic.Int64, amount, limit int64) bool {
	for {
		held := counter.Load()
		if amount < 0 || held+amount > limit {
			return false
		}
		if counter.CompareAndSwap(held, held+amount) {
			return true
		}
	}
}
