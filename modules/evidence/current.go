package evidence

import (
	"crypto/sha256"
	"encoding/hex"
	"time"
)

const impactWindow = time.Hour

func (r *Registry) ask(refs []RetentionRef) string {
	if r.config.Held == nil {
		return ExternalNone
	}
	out := ExternalNone
	seen := map[string]bool{}
	for _, ref := range refs {
		if seen[ref.ID] {
			continue
		}
		seen[ref.ID] = true
		held, err := r.config.Held(ref)
		switch {
		case err != nil:
			out = ExternalUnknown
		case held:
			return ExternalHeld
		}
	}
	return out
}

func (r *Registry) external(workspaceID string, ws *workspace, id string) string {
	if r.config.Held == nil {
		return ExternalNone
	}
	var refs []RetentionRef
	r.enter(ws)
	if held := ws.bundles[id]; held != nil && held.state == Confirmed {
		for _, item := range held.entries {
			refs = append(refs, RetentionArtifact(workspaceID, item.artifact.spec.ID, item.artifact.spec.Kind))
		}
	}
	ws.mu.Unlock()
	return r.ask(refs)
}

func (r *Registry) externalArtifact(workspaceID string, ws *workspace, id string) string {
	if r.config.Held == nil {
		return ExternalNone
	}
	var refs []RetentionRef
	r.enter(ws)
	if held := ws.artifacts[id]; held != nil && held.state == Registered {
		refs = append(refs, RetentionArtifact(workspaceID, id, held.spec.Kind))
	}
	ws.mu.Unlock()
	return r.ask(refs)
}

func heldRefusal(external string) error {
	if external == ExternalUnknown {
		return refuse(HoldUnknown)
	}
	return refuse(UnderHold)
}

func (r *Registry) Current(workspaceID, target string) (string, error) {
	if !r.ready() || !validID(workspaceID) || !validID(target) {
		return "", ErrInvalid
	}
	ws := r.find(workspaceID)
	if ws == nil {
		return "", ErrNotFound
	}
	r.enter(ws)
	defer ws.mu.Unlock()
	id := ws.current[target]
	if id == "" {
		return "", ErrNotFound
	}
	return id, nil
}

func (ws *workspace) impact(workspaceID string, b *bundle) ShortenImpact {
	h := sha256.New()
	for _, field := range []string{"hb_evidence_shorten_v1", workspaceID, b.spec.ID, b.spec.Target, stamp(b.retained), b.replaced.New, string(b.replaced.Reason)} {
		put(h, field)
	}
	for _, item := range b.entries {
		put(h, string(item.role))
		put(h, item.artifact.spec.ID)
	}
	until := ws.now
	if b.retained.Before(until) {
		until = b.retained
	}
	return ShortenImpact{AsOf: ws.now, Bundle: b.spec.ID, Retained: b.retained, Until: until, Items: len(b.entries), Digest: hex.EncodeToString(h.Sum(nil))}
}

func (b *bundle) correctable() error {
	switch {
	case b.state == Purged:
		return refuse(BundlePurged)
	case b.replaced.New == "" || b.replaced.Reason != ConfirmedInError:
		return refuse(NotCorrectable)
	}
	return nil
}

func (r *Registry) ShortenPreview(workspaceID, id string) (ShortenImpact, error) {
	if !r.ready() || !validID(workspaceID) || !validID(id) {
		return ShortenImpact{}, ErrInvalid
	}
	ws := r.find(workspaceID)
	if ws == nil {
		return ShortenImpact{}, ErrNotFound
	}
	r.enter(ws)
	defer ws.mu.Unlock()
	held := ws.bundles[id]
	if held == nil {
		return ShortenImpact{}, ErrNotFound
	}
	if err := held.correctable(); err != nil {
		return ShortenImpact{}, err
	}
	return ws.impact(workspaceID, held), nil
}

func (r *Registry) Shorten(workspaceID, id string, by Approval, reviewed ShortenImpact) (time.Time, error) {
	if !r.ready() || !validID(workspaceID) || !validID(id) || !by.valid() {
		return time.Time{}, ErrInvalid
	}
	if by.Proposer == by.Approver {
		return time.Time{}, refuse(SelfApproval)
	}
	ws := r.find(workspaceID)
	if ws == nil {
		return time.Time{}, ErrNotFound
	}
	external := r.external(workspaceID, ws, id)
	r.enter(ws)
	defer ws.mu.Unlock()
	if ws.buried(bundleRecord, id) {
		return time.Time{}, ErrConflict
	}
	held := ws.bundles[id]
	if held == nil {
		return time.Time{}, ErrNotFound
	}
	if !held.shortened.At.IsZero() {
		if held.shortened.By != by {
			return time.Time{}, ErrConflict
		}
		return held.retained, nil
	}
	if err := held.correctable(); err != nil {
		return time.Time{}, err
	}
	if ws.underHold(held) {
		return time.Time{}, refuse(UnderHold)
	}
	if external != ExternalNone {
		return time.Time{}, heldRefusal(external)
	}
	fresh := ws.impact(workspaceID, held)
	age := ws.now.Sub(reviewed.AsOf)
	if reviewed.AsOf.IsZero() || age < 0 || age > impactWindow || reviewed.Digest != fresh.Digest || reviewed.Bundle != id {
		return time.Time{}, refuse(ImpactChanged)
	}
	held.shortened = Shortening{By: by, At: ws.now, Before: held.retained}
	held.retained, held.changed = fresh.Until, ws.now
	return held.retained, nil
}

func copyGapID(hold, artifactID, customer, period string) string {
	sum := sha256.Sum256([]byte(join("hb_evidence_copy_failed_v1", hold, artifactID, customer, period)))
	return "copy-" + hex.EncodeToString(sum[:])
}

func (ws *workspace) covered(h *hold) []*bundle {
	var out []*bundle
	if h.spec.Scope.set() {
		for _, named := range ws.bundles {
			if named.state == Confirmed && named.scope() == h.spec.Scope.key() {
				out = append(out, named)
			}
		}
		return out
	}
	for _, name := range h.spec.Bundles {
		if named := ws.bundles[name]; named != nil && named.state == Confirmed {
			out = append(out, named)
		}
	}
	return out
}

func (r *Registry) RecordCopyFailure(workspaceID, holdID, artifactID string) (Listed, error) {
	if !r.ready() || !validID(workspaceID) || !validID(holdID) || !validID(artifactID) {
		return Listed{}, ErrInvalid
	}
	ws := r.find(workspaceID)
	if ws == nil {
		return Listed{}, ErrNotFound
	}
	r.enter(ws)
	defer ws.mu.Unlock()
	if ws.buried(holdRecord, holdID) || ws.buried(artifactRecord, artifactID) {
		return Listed{}, ErrConflict
	}
	placed, held := ws.holds[holdID], ws.artifacts[artifactID]
	if placed == nil || held == nil {
		return Listed{}, ErrNotFound
	}
	if placed.state != Active {
		return Listed{}, ErrRejected
	}
	scopes := map[string]Scope{}
	for _, named := range ws.covered(placed) {
		if held.bundles[named.spec.ID] != nil {
			scopes[named.scope()] = Scope{Customer: named.spec.Customer, Period: named.spec.Period}
		}
	}
	if len(scopes) == 0 {
		return Listed{}, refuse(NothingCovered)
	}
	made := map[string]*gap{}
	var ids []string
	for _, scope := range scopes {
		spec := GapSpec{WorkspaceID: workspaceID, ID: copyGapID(holdID, artifactID, scope.Customer, scope.Period), Customer: scope.Customer, Period: scope.Period, Role: held.spec.Kind,
			Reason: CopyFailed, Owner: placed.spec.Placer, Path: holdID}
		print := join(spec.ID, spec.Customer, spec.Period, string(spec.Role), string(spec.Reason), spec.Owner, spec.Path)
		ids = append(ids, spec.ID)
		if ws.buried(gapRecord, spec.ID) {
			return Listed{}, ErrConflict
		}
		if known := ws.gaps[spec.ID]; known != nil {
			if known.print != print {
				return Listed{}, ErrConflict
			}
			continue
		}
		made[spec.ID] = &gap{spec: spec, print: print, state: GapOpen}
	}
	if len(ws.gaps)+len(made) > r.limits.Gaps {
		return Listed{}, ErrLimit
	}
	for id, recorded := range made {
		ws.gaps[id] = recorded
	}
	return r.listed(ids), nil
}
