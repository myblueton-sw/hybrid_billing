package jobs

import (
	"crypto/sha256"
	"fmt"
	"sort"
	"time"
)

const TombstoneGrace = 30 * 24 * time.Hour

type tombstone struct {
	digest  [sha256.Size]byte
	expires time.Time
}

func digest(kind string, policy Policy, tasks []TaskSpec) [sha256.Size]byte {
	h := sha256.New()
	fmt.Fprintf(h, "%q %d %d %d %d %d %d", kind, policy.Lease, policy.Life, policy.Attempts, policy.BackoffBase, policy.BackoffCap, len(tasks))
	for _, spec := range tasks {
		fmt.Fprintf(h, " %q %q %t", spec.ID, spec.Input, spec.Repeatable)
	}
	var out [sha256.Size]byte
	copy(out[:], h.Sum(nil))
	return out
}

func (j *job) specs() []TaskSpec {
	out := make([]TaskSpec, len(j.tasks))
	for index, held := range j.tasks {
		out[index] = held.spec
	}
	return out
}

func (r *Registry) record(c Change) {
	r.changeSeq++
	c.Seq = r.changeSeq
	if len(r.ring) < r.limits.Changes {
		r.ring = append(r.ring, c)
		return
	}
	r.ring[(c.Seq-1)%uint64(r.limits.Changes)] = c
}

func (r *Registry) floor() uint64 {
	if r.changeSeq <= uint64(r.limits.Changes) {
		return 1
	}
	return r.changeSeq - uint64(r.limits.Changes) + 1
}

func (r *Registry) Changes(since uint64, limit int) ([]Change, uint64, error) {
	if !r.enter() {
		if r != nil {
			r.mu.Unlock()
		}
		return nil, 0, ErrInvalid
	}
	defer r.mu.Unlock()
	head := r.changeSeq
	if limit < 1 || since > head {
		return nil, head, ErrInvalid
	}
	if floor := r.floor(); since+1 < floor {
		return nil, head, Expired{Floor: floor, Head: head}
	}
	out := []Change{}
	for seq := since + 1; seq <= head && len(out) < limit; seq++ {
		out = append(out, r.ring[(seq-1)%uint64(r.limits.Changes)])
	}
	return out, head, nil
}

func (r *Registry) Evict(now time.Time, retention time.Duration, keep int) (int, error) {
	if !r.enter() {
		if r != nil {
			r.mu.Unlock()
		}
		return 0, ErrInvalid
	}
	defer r.mu.Unlock()
	if now.IsZero() || retention <= 0 || keep < 0 {
		return 0, ErrInvalid
	}
	for at, tomb := range r.tombs {
		if !now.Before(tomb.expires) {
			delete(r.tombs, at)
			r.tombCount[at.workspace]--
		}
	}
	ended := map[string][]*job{}
	for _, stored := range r.order {
		if stored.state.Terminal() {
			ended[stored.workspace] = append(ended[stored.workspace], stored)
		}
	}
	cutoff, evicted, gone := now.Add(-retention), 0, map[*job]bool{}
	for workspace, list := range ended {
		sort.Slice(list, func(a, b int) bool {
			if !list[a].ended.Equal(list[b].ended) {
				return list[a].ended.After(list[b].ended)
			}
			return list[a].sequence > list[b].sequence
		})
		r.full[workspace] = false
		for _, stored := range list[min(keep, len(list)):] {
			if stored.ended.After(cutoff) {
				continue
			}
			if r.tombCount[workspace] >= r.limits.Jobs {
				r.full[workspace] = true
				break
			}
			at := key{stored.workspace, stored.id}
			r.tombs[at] = tombstone{digest: digest(stored.kind, stored.policy, stored.specs()), expires: now.Add(retention + TombstoneGrace)}
			r.tombCount[workspace]++
			delete(r.jobs, at)
			r.perSpace[workspace]--
			gone[stored] = true
			evicted++
		}
	}
	if evicted > 0 {
		kept := r.order[:0]
		for _, stored := range r.order {
			if !gone[stored] {
				kept = append(kept, stored)
			}
		}
		clear(r.order[len(kept):])
		r.order = kept
	}
	return evicted, nil
}

func (r *Registry) Retention(workspace string) (RetentionView, error) {
	if !r.enter() {
		if r != nil {
			r.mu.Unlock()
		}
		return RetentionView{}, ErrInvalid
	}
	defer r.mu.Unlock()
	if !validID(workspace) {
		return RetentionView{}, ErrInvalid
	}
	return RetentionView{Jobs: r.perSpace[workspace], Tombstones: r.tombCount[workspace], Full: r.full[workspace]}, nil
}
