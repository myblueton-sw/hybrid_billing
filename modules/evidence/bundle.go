package evidence

import (
	"encoding/binary"
	"hash"
	"sort"
	"time"
)

type entry struct {
	role     Kind
	artifact *artifact
}

type bundle struct {
	spec      BundleSpec
	print     string
	state     BundleState
	reason    PurgeReason
	retained  time.Time
	counts    map[Kind]int
	digest    string
	gaps      []string
	holds     map[string]bool
	entries   []entry
	rules     Rules
	replaced  Correction
	shortened Shortening
	confirmed time.Time
	changed   time.Time
}

func (b *bundle) scope() string { return Scope{Customer: b.spec.Customer, Period: b.spec.Period}.key() }

func (ws *workspace) holding(b *bundle) []string {
	names := make([]string, 0, len(b.holds))
	for name := range b.holds {
		names = append(names, name)
	}
	if b.state == Confirmed {
		for name := range ws.scoped[b.scope()] {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

func (ws *workspace) underHold(b *bundle) bool {
	return len(b.holds) > 0 || b.state == Confirmed && len(ws.scoped[b.scope()]) > 0
}

func (ws *workspace) protected(b *bundle) bool {
	return b.state == Confirmed && (ws.now.Before(b.retained) || ws.underHold(b))
}

func (ws *workspace) risky(b *bundle, a *artifact) bool {
	return ws.riskyUnder(b, a, ws.underHold(b))
}

func (ws *workspace) riskyUnder(b *bundle, a *artifact, held bool) bool {
	if !a.heldUntil(ws.now, ws.now) {
		return false
	}
	if held {
		return !a.copied()
	}
	return !a.heldUntil(ws.now, b.retained)
}

func (ws *workspace) exposure(b *bundle) (int, int) {
	broken, risk := 0, 0
	for _, item := range b.entries {
		switch {
		case !item.artifact.heldUntil(ws.now, ws.now):
			broken++
		case ws.risky(b, item.artifact):
			risk++
		}
	}
	return broken, risk
}

func put(h hash.Hash, field string) {
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(field)))
	h.Write(size[:])
	h.Write([]byte(field))
}

func flag(set bool, yes, no string) string {
	if set {
		return yes
	}
	return no
}

func ordered(items []Item) []Item {
	sorted := append([]Item(nil), items...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Role != sorted[j].Role {
			return sorted[i].Role.rank() < sorted[j].Role.rank()
		}
		return sorted[i].Artifact < sorted[j].Artifact
	})
	return sorted
}

func (r *Registry) Confirm(spec BundleSpec) (Confirmation, error) {
	tx, err := r.Begin(spec.WorkspaceID)
	if err != nil {
		return Confirmation{}, err
	}
	defer tx.Abort()
	if out, err := tx.Check(spec); err != nil {
		return out, err
	}
	return tx.Commit()
}

func (r *Registry) Extend(workspaceID, id string, until time.Time) (Extension, error) {
	if !r.ready() || !validID(workspaceID) || !validID(id) || until.IsZero() {
		return Extension{}, ErrInvalid
	}
	ws := r.find(workspaceID)
	if ws == nil {
		return Extension{}, ErrNotFound
	}
	r.enter(ws)
	defer ws.mu.Unlock()
	if ws.buried(bundleRecord, id) {
		return Extension{}, ErrConflict
	}
	held := ws.bundles[id]
	if held == nil {
		return Extension{}, ErrNotFound
	}
	if held.state == Purged {
		return Extension{}, ErrRejected
	}
	if until.After(held.retained) {
		held.retained, held.changed = until.UTC(), ws.now
	}
	broken, risk := ws.exposure(held)
	return Extension{Until: held.retained, NotHeld: broken, AtRisk: risk}, nil
}

func (r *Registry) Purge(workspaceID, id string, reason PurgeReason) error {
	if !r.ready() || !validID(workspaceID) || !validID(id) || !reason.known() {
		return ErrInvalid
	}
	ws := r.find(workspaceID)
	if ws == nil {
		return ErrNotFound
	}
	external := r.external(workspaceID, ws, id)
	r.enter(ws)
	defer ws.mu.Unlock()
	if ws.buried(bundleRecord, id) {
		return ErrConflict
	}
	held := ws.bundles[id]
	if held == nil {
		return ErrNotFound
	}
	if held.state == Purged {
		if held.reason != reason {
			return ErrConflict
		}
		return nil
	}
	if ws.protected(held) || external != ExternalNone {
		return ErrRejected
	}
	for _, item := range held.entries {
		delete(item.artifact.bundles, id)
	}
	if ws.current[held.spec.Target] == id {
		delete(ws.current, held.spec.Target)
	}
	held.state, held.reason, held.changed, held.entries = Purged, reason, ws.now, nil
	held.spec.Items = nil
	return nil
}
