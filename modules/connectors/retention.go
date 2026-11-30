package connectors

import (
	"sort"
	"time"
)

const (
	ReasonTombstoned = "tombstoned"
	ReasonHeld       = "held"
	ReasonSameHolder = "release_by_holder"
	ReasonNotHeld    = "not_held"
)

type Tombstone struct {
	ID      string
	Digest  string
	State   State
	Changed time.Time
	Evicted time.Time
}

func (r *Registry) doHold(workspace, id string, held bool, actor Actor) error {
	found, err := r.find(workspace, id)
	if err != nil {
		return err
	}
	if err := actor.check(); err != nil {
		return err
	}
	switch {
	case held && found.held:
		return nil
	case held:
		found.held, found.holder = true, actor.ID
	case !found.held:
		return Refusal{Reason: ReasonNotHeld}
	case found.holder == actor.ID:
		return Refusal{Reason: ReasonSameHolder}
	default:
		found.held, found.holder = false, ""
	}
	return nil
}

func (r *Registry) Hold(workspace, id string, actor Actor) error {
	defer r.leave()
	return r.note(r.doHold(workspace, id, true, actor), Op{Kind: OpHold, Workspace: workspace, ID: id, Actor: &actor})
}

func (r *Registry) ReleaseHold(workspace, id string, actor Actor) error {
	defer r.leave()
	return r.note(r.doHold(workspace, id, false, actor), Op{Kind: OpRelease, Workspace: workspace, ID: id, Actor: &actor})
}

func (c *collection) conflicting() bool {
	current := c.subject.effective
	return current != nil && current != c && c.state == Completed && c.spec.Revision == current.spec.Revision && c.digest != current.digest
}

func (c *collection) evictable(cutoff time.Time) bool {
	return !c.state.running() && !c.held && c.subject.effective != c && !c.conflicting() && c.changed.Before(cutoff)
}

func (r *Registry) doEvict(workspace string, ids []string) error {
	held := r.spaces[workspace]
	if held == nil || len(ids) == 0 {
		return ErrNotFound
	}
	for _, id := range ids {
		found := held.collections[id]
		if found == nil || found.state.running() || found.held || found.subject.effective == found || found.conflicting() {
			return ErrRejected
		}
	}
	for _, id := range ids {
		found := held.collections[id]
		topic := found.subject
		kept := topic.members[:0]
		for _, member := range topic.members {
			if member != found {
				kept = append(kept, member)
			}
		}
		topic.members = kept
		delete(held.collections, id)
		held.tombstones[id] = Tombstone{ID: id, Digest: found.digest, State: found.state, Changed: found.changed, Evicted: r.last}
	}
	return nil
}

func (r *Registry) Evict(retention time.Duration, keep func(workspace, id string) bool) (int, error) {
	defer r.leave()
	if !r.enter() || retention <= 0 {
		return 0, ErrInvalid
	}
	cutoff := r.last.Add(-retention)
	workspaces := make([]string, 0, len(r.spaces))
	for workspace := range r.spaces {
		workspaces = append(workspaces, workspace)
	}
	sort.Strings(workspaces)
	total := 0
	for _, workspace := range workspaces {
		ids := []string{}
		for id, found := range r.spaces[workspace].collections {
			if found.evictable(cutoff) && (keep == nil || !keep(workspace, id)) {
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
			continue
		}
		sort.Strings(ids)
		if err := r.doEvict(workspace, ids); err != nil {
			return total, err
		}
		if err := r.note(nil, Op{Kind: OpEvict, Workspace: workspace, IDs: ids}); err != nil {
			return total, err
		}
		total += len(ids)
	}
	return total, nil
}

func (r *Registry) TombstoneOf(workspace, id string) (Tombstone, error) {
	defer r.leave()
	if !r.enter() || !validID(workspace) || !validID(id) {
		return Tombstone{}, ErrInvalid
	}
	held := r.spaces[workspace]
	if held == nil {
		return Tombstone{}, ErrNotFound
	}
	found, gone := held.tombstones[id]
	if !gone {
		return Tombstone{}, ErrNotFound
	}
	return found, nil
}

func (r *Registry) Emptied(workspace string) []Subject {
	defer r.leave()
	found := []Subject{}
	if !r.enter() || r.spaces[workspace] == nil {
		return found
	}
	for about, topic := range r.spaces[workspace].subjects {
		if len(topic.members) == 0 {
			found = append(found, about)
		}
	}
	sort.Slice(found, func(i, j int) bool {
		return found[i].ScopeID+found[i].PeriodStart.String() < found[j].ScopeID+found[j].PeriodStart.String()
	})
	return found
}
