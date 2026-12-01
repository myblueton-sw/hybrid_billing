package normalize

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sort"
	"time"
)

var ErrEvicted = errors.New("the run was evicted and its id is not reused")

type Held struct {
	WorkspaceID string
	Run         string
	Mapping     MappingKey
	Manifest    uint64
	State       State
}

type Tombstone struct {
	ID          string
	Print       string
	Content     string
	State       State
	Format      string
	Billing     string
	Checked     int
	Normal      int
	Errors      int
	Quarantined int
	Counted     bool
	Superseded  bool
	Evicted     time.Time
}

type Evicted struct {
	Runs       int
	Rows       int
	Workspaces int
}

func (ws *workspace) missing(id string) error {
	if _, gone := ws.gone[id]; gone {
		return ErrEvicted
	}
	return ErrNotFound
}

func (r *Registry) activate() bool {
	if r.replaying.Load() {
		r.active.Add(1)
		return true
	}
	return reserve(&r.active, 1, int64(r.limits.Workspaces))
}

func (ws *workspace) protected(id string, held *run) bool {
	if held.state == Open {
		return true
	}
	key := countKeyOf(held.spec)
	if current := ws.counted[key]; current != nil && current.run == id {
		return true
	}
	if ws.conflicts[key][id] {
		return true
	}
	if pending := ws.replacing[key]; pending != nil && pending.run == id {
		return true
	}
	return false
}

func (held *run) due(now time.Time, retention, discarded time.Duration) bool {
	switch held.state {
	case Closed:
		return !now.Before(held.changed.Add(retention))
	case Discarded, Abandoned, Inconsistent:
		return !now.Before(held.changed.Add(discarded))
	}
	return false
}

func (r *Registry) Evict(now time.Time, retention, discarded time.Duration, keep func(Held) bool) (Evicted, error) {
	at, ok := r.now()
	if !ok || now.IsZero() || retention <= 0 || discarded <= 0 || keep == nil {
		return Evicted{}, ErrInvalid
	}
	r.mu.Lock()
	ids := make([]string, 0, len(r.workspaces))
	for id := range r.workspaces {
		ids = append(ids, id)
	}
	r.mu.Unlock()
	sort.Strings(ids)
	var out Evicted
	for _, id := range ids {
		ws := r.locked(id)
		if ws == nil {
			continue
		}
		runs := make([]string, 0, len(ws.runs))
		for runID, held := range ws.runs {
			if held.due(now, retention, discarded) && !ws.protected(runID, held) {
				runs = append(runs, runID)
			}
		}
		sort.Strings(runs)
		var chosen []string
		for _, runID := range runs {
			held := ws.runs[runID]
			if !keep(Held{WorkspaceID: id, Run: runID, Mapping: held.spec.Mapping, Manifest: held.spec.Input.Manifest, State: held.state}) {
				chosen = append(chosen, runID)
			}
		}
		err := r.bury(ws, id, chosen, at, &out)
		ws.mu.Unlock()
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

func (r *Registry) bury(ws *workspace, workspaceID string, runs []string, at time.Time, out *Evicted) error {
	if len(runs) == 0 {
		return nil
	}
	for _, id := range runs {
		held := ws.runs[id]
		if held == nil || ws.protected(id, held) {
			return errors.New("an evicted run is missing or protected")
		}
		stone := Tombstone{ID: id, Print: digestOf(held.print), Content: held.content, State: held.state, Checked: held.checked, Normal: held.counts[normal], Errors: held.counts[inError],
			Quarantined: held.counts[quarantined], Counted: held.counted, Superseded: ws.superseded[id], Evicted: at}
		if held.format != nil {
			stone.Format = held.format.Result
		}
		if held.billing != nil {
			stone.Billing = held.billing.Result
		}
		ws.gone[id] = stone
		out.Rows += held.held
		ws.rows -= held.held
		r.rows.Add(-int64(held.held))
		held.held = 0
		delete(ws.runs, id)
		out.Runs++
	}
	if len(ws.runs) == 0 {
		r.active.Add(-1)
		out.Workspaces++
	}
	return r.note(Op{Kind: OpEvict, At: at, Workspace: workspaceID, Gone: append([]string(nil), runs...)})
}

func digestOf(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func (r *Registry) Tombstone(workspaceID, id string) (Tombstone, error) {
	if _, ok := r.now(); !ok || !validID(workspaceID) || !validID(id) {
		return Tombstone{}, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return Tombstone{}, ErrNotFound
	}
	defer ws.mu.Unlock()
	stone, gone := ws.gone[id]
	if !gone {
		return Tombstone{}, ErrNotFound
	}
	return stone, nil
}

func (r *Registry) replayEvict(workspaceID string, runs []string) error {
	at, ok := r.now()
	if !ok || len(runs) == 0 {
		return ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return ErrNotFound
	}
	defer ws.mu.Unlock()
	var out Evicted
	return r.bury(ws, workspaceID, runs, at, &out)
}
