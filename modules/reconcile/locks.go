package reconcile

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type workspace struct {
	mu       sync.Mutex
	runs     map[string]*run
	subjects map[string]*run
	highest  map[string]int
	byDoc    map[string][]*run
	items    map[string]*run
}

type Registry struct {
	mu         sync.Mutex
	built      bool
	limits     Limits
	profile    decimal.Profile
	rounding   map[string]*number
	clock      func() time.Time
	now        time.Time
	workspaces map[string]*workspace
	runs       atomic.Int64
}

func NewRegistry(limits Limits, rounding map[string]string, profile decimal.Profile, clock func() time.Time) (*Registry, error) {
	if !limits.valid() || !profile.Valid() || clock == nil {
		return nil, ErrInvalid
	}
	bounds := map[string]*number{}
	for currency, text := range rounding {
		bound, parsed := parse(profile, text)
		if !validCurrency(currency) || !parsed || bound.sign() < 0 {
			return nil, ErrInvalid
		}
		bounds[currency] = bound
	}
	return &Registry{built: true, limits: limits, profile: profile, rounding: bounds, clock: clock, workspaces: map[string]*workspace{}}, nil
}

func (r *Registry) tick() (time.Time, bool) {
	if r == nil || !r.built {
		return time.Time{}, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if read := r.clock().UTC().Round(0); read.After(r.now) {
		r.now = read
	}
	return r.now, true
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
	if len(r.workspaces) >= r.limits.Workspaces {
		return nil, ErrLimit
	}
	ws := &workspace{runs: map[string]*run{}, subjects: map[string]*run{}, highest: map[string]int{}, byDoc: map[string][]*run{}, items: map[string]*run{}}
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

func reserve(counter *atomic.Int64, limit int64) bool {
	for {
		held := counter.Load()
		if held+1 > limit {
			return false
		}
		if counter.CompareAndSwap(held, held+1) {
			return true
		}
	}
}
