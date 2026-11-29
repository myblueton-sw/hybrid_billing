package evidence

import (
	"sort"
	"time"
)

type due struct {
	artifacts []string
	bundles   []string
	holds     []string
	gaps      []string
}

func (d due) size() int {
	return len(d.artifacts) + len(d.bundles) + len(d.holds) + len(d.gaps)
}

func (r *Registry) spaces() []*workspace {
	r.mu.RLock()
	defer r.mu.RUnlock()
	ids := make([]string, 0, len(r.workspaces))
	for id := range r.workspaces {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]*workspace, len(ids))
	for index, id := range ids {
		out[index] = r.workspaces[id]
	}
	return out
}

func (ws *workspace) due(days int) due {
	cutoff := ws.now.Add(-time.Duration(days) * 24 * time.Hour)
	ended := func(at time.Time) bool { return !at.IsZero() && !at.After(cutoff) }
	bound := map[string]bool{}
	for _, held := range ws.bundles {
		if held.state != Purged {
			for _, name := range held.gaps {
				bound[name] = true
			}
		}
	}
	var out due
	for id, held := range ws.artifacts {
		if held.state == Deleted && len(held.bundles) == 0 && held.settled() && ended(held.changed) {
			out.artifacts = append(out.artifacts, id)
		}
	}
	for id, held := range ws.bundles {
		if held.state == Purged && ended(held.changed) {
			out.bundles = append(out.bundles, id)
		}
	}
	for id, held := range ws.holds {
		if held.state == Released && ended(held.ended) {
			out.holds = append(out.holds, id)
		}
	}
	for id, held := range ws.gaps {
		if held.state == GapClosed && !bound[id] && ended(held.ended) {
			out.gaps = append(out.gaps, id)
		}
	}
	return out
}

func (ws *workspace) bury(d due) {
	for _, id := range d.artifacts {
		delete(ws.artifacts, id)
		ws.tombs[join(artifactRecord, id)] = ws.now
	}
	for _, id := range d.bundles {
		delete(ws.bundles, id)
		ws.tombs[join(bundleRecord, id)] = ws.now
	}
	for _, id := range d.holds {
		delete(ws.holds, id)
		ws.tombs[join(holdRecord, id)] = ws.now
	}
	for _, id := range d.gaps {
		delete(ws.gaps, id)
		ws.tombs[join(gapRecord, id)] = ws.now
	}
}

func (r *Registry) Compact() (Compaction, error) {
	if !r.ready() {
		return Compaction{}, ErrInvalid
	}
	spaces := r.spaces()
	total := 0
	for _, ws := range spaces {
		r.enter(ws)
		total += ws.due(r.limits.RecordDays).size()
		ws.mu.Unlock()
	}
	r.mu.RLock()
	full := r.tombstones+total > r.limits.Tombstones
	r.mu.RUnlock()
	if full {
		return Compaction{}, ErrLimit
	}
	var out Compaction
	for _, ws := range spaces {
		if err := r.compact(ws, &out); err != nil {
			return out, err
		}
	}
	return out, nil
}

func (r *Registry) compact(ws *workspace, out *Compaction) error {
	r.enter(ws)
	defer ws.mu.Unlock()
	found := ws.due(r.limits.RecordDays)
	r.mu.Lock()
	if r.tombstones+found.size() > r.limits.Tombstones {
		r.mu.Unlock()
		return ErrLimit
	}
	r.tombstones += found.size()
	r.mu.Unlock()
	ws.bury(found)
	out.Artifacts += len(found.artifacts)
	out.Bundles += len(found.bundles)
	out.Holds += len(found.holds)
	out.Gaps += len(found.gaps)
	return nil
}
