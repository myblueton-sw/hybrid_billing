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
	balanced map[string]string
	pending  map[string]*correction
	history  map[string][]*correction
	gone     map[string]Tombstone
	buried   map[string][]string
	retired  map[string]string
	voids    map[string]*voidProposal
	decided  map[string]*voidProposal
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
	pmu        sync.RWMutex
	versions   []*version
	pending    *version
	recorder   atomic.Pointer[recorderBox]
	replaying  atomic.Bool
	replayAt   time.Time
	failed     atomic.Bool
	documents  atomic.Pointer[documentsBox]
	counting   atomic.Pointer[countedBox]
	evidence   atomic.Pointer[evidenceBox]
	bundles    atomic.Pointer[sealedBox]
	pools      atomic.Pointer[poolsBox]
	linkedOnly bool
}

func NewRegistry(limits Limits, rounding map[string]string, profile decimal.Profile, clock func() time.Time, options ...Option) (*Registry, error) {
	if !limits.valid() || !profile.Valid() || clock == nil {
		return nil, ErrInvalid
	}
	bounds, formed := roundingBounds(profile, rounding)
	if !formed {
		return nil, ErrInvalid
	}
	made := &Registry{built: true, limits: limits, profile: profile, rounding: bounds, clock: clock, workspaces: map[string]*workspace{}}
	for _, option := range options {
		if option == nil {
			return nil, ErrInvalid
		}
		option(made)
	}
	return made, nil
}

func (r *Registry) tick() (time.Time, error) {
	if r == nil || !r.built {
		return time.Time{}, ErrInvalid
	}
	if r.failed.Load() {
		return time.Time{}, ErrJournal
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	read := r.replayAt
	if !r.replaying.Load() {
		read = r.clock().UTC().Round(0)
	}
	if read.After(r.now) {
		r.now = read
	}
	return r.now, nil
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
	ws := &workspace{runs: map[string]*run{}, subjects: map[string]*run{}, highest: map[string]int{}, byDoc: map[string][]*run{}, items: map[string]*run{}, balanced: map[string]string{}, pending: map[string]*correction{}, history: map[string][]*correction{},
		gone: map[string]Tombstone{}, buried: map[string][]string{}, retired: map[string]string{}, voids: map[string]*voidProposal{}, decided: map[string]*voidProposal{}}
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
