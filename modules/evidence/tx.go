package evidence

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strconv"
)

type Tx struct {
	r      *Registry
	id     string
	ws     *workspace
	open   bool
	made   *bundle
	repeat *Confirmation
}

func (r *Registry) Begin(workspaceID string) (*Tx, error) {
	if !r.ready() || !validID(workspaceID) {
		return nil, ErrInvalid
	}
	ws := r.find(workspaceID)
	if ws == nil {
		ws = fresh()
	}
	r.enter(ws)
	return &Tx{r: r, id: workspaceID, ws: ws, open: true}, nil
}

func (t *Tx) Check(spec BundleSpec) (Confirmation, error) {
	if t == nil || !t.open {
		return Confirmation{}, ErrRejected
	}
	t.made, t.repeat = nil, nil
	r, ws := t.r, t.ws
	if spec.WorkspaceID != t.id || !validID(spec.ID) || !validID(spec.Customer) || !validID(spec.Period) || spec.RetainUntil.IsZero() || len(spec.Items) == 0 {
		return Confirmation{}, ErrInvalid
	}
	for _, item := range spec.Items {
		if item.Role.rank() < 0 || !validID(item.Artifact) {
			return Confirmation{}, ErrInvalid
		}
	}
	if len(spec.Items) > r.limits.Items {
		return Confirmation{}, ErrLimit
	}
	if ws.buried(bundleRecord, spec.ID) {
		return Confirmation{}, ErrConflict
	}
	items := ordered(spec.Items)
	prints := []string{spec.ID, spec.Customer, spec.Period, stamp(spec.RetainUntil), strconv.FormatBool(spec.FX), strconv.FormatBool(spec.Modules)}
	for _, item := range items {
		prints = append(prints, string(item.Role), item.Artifact)
	}
	print := join(prints...)
	if held := ws.bundles[spec.ID]; held != nil {
		if held.print != print {
			return Confirmation{}, ErrConflict
		}
		out := Confirmation{State: held.state, Gaps: r.listed(append([]string(nil), held.gaps...))}
		t.repeat = &out
		return out, nil
	}
	byCode := map[string][]Reason{}
	note := func(code string, role Kind, id string) {
		byCode[code] = append(byCode[code], Reason{Code: code, Role: role, Artifact: id})
	}
	counts := map[Kind]int{}
	named := map[string]int{}
	entries := make([]entry, 0, len(items))
	for _, item := range items {
		counts[item.Role]++
		named[item.Artifact]++
		held := ws.artifacts[item.Artifact]
		switch {
		case held == nil && ws.buried(artifactRecord, item.Artifact):
			note(DeletedArtifact, item.Role, item.Artifact)
		case held == nil:
			note(UnknownArtifact, item.Role, item.Artifact)
		case held.state == Deleted:
			note(DeletedArtifact, item.Role, item.Artifact)
		case held.spec.Kind != item.Role:
			note(WrongKind, item.Role, item.Artifact)
		case !held.heldUntil(ws.now, spec.RetainUntil):
			note(NotHeld, item.Role, item.Artifact)
		}
		entries = append(entries, entry{item.Role, held})
	}
	twice := make([]string, 0, len(named))
	for id, times := range named {
		if times > 1 {
			twice = append(twice, id)
		}
	}
	sort.Strings(twice)
	for _, id := range twice {
		note(NamedTwice, "", id)
	}
	for _, role := range required {
		if counts[role] == 0 {
			note(RoleMissing, role, "")
		}
	}
	if spec.FX != (counts[FX] > 0) {
		note(FXMismatch, FX, "")
	}
	if spec.Modules != (counts[Module] > 0) {
		note(ModuleMismatch, Module, "")
	}
	if !spec.RetainUntil.After(ws.now) {
		note(RetentionNotAhead, "", "")
	}
	var reasons []Reason
	for _, code := range []string{UnknownArtifact, DeletedArtifact, WrongKind, NamedTwice, RoleMissing, FXMismatch, ModuleMismatch, RetentionNotAhead, NotHeld} {
		reasons = append(reasons, byCode[code]...)
	}
	if len(reasons) > 0 {
		return Confirmation{Reasons: reasons}, ErrRejected
	}
	if len(ws.bundles) >= r.limits.Bundles {
		return Confirmation{}, ErrLimit
	}
	h := sha256.New()
	for _, field := range []string{"evidence-bundle-v1", spec.WorkspaceID, spec.ID, spec.Customer, spec.Period, flag(spec.FX, "fx", "no_fx"), flag(spec.Modules, "modules", "no_modules")} {
		put(h, field)
	}
	for _, item := range entries {
		put(h, string(item.role))
		put(h, item.artifact.spec.ID)
		put(h, item.artifact.spec.Digest)
	}
	open := r.open(ws, spec.Customer, spec.Period)
	sort.Strings(open)
	stored := spec
	stored.Items, stored.RetainUntil = items, spec.RetainUntil.UTC()
	t.made = &bundle{spec: stored, print: print, state: Confirmed, retained: stored.RetainUntil, counts: counts, digest: hex.EncodeToString(h.Sum(nil)), gaps: open,
		holds: map[string]bool{}, entries: entries, confirmed: ws.now, changed: ws.now}
	return Confirmation{State: Confirmed, Gaps: r.listed(append([]string(nil), open...))}, nil
}

func (t *Tx) Commit() (Confirmation, error) {
	if t == nil || !t.open || t.made == nil && t.repeat == nil {
		return Confirmation{}, ErrRejected
	}
	defer t.Abort()
	if t.repeat != nil {
		return *t.repeat, nil
	}
	made := t.made
	t.ws.bundles[made.spec.ID] = made
	for _, item := range made.entries {
		item.artifact.bundles[made.spec.ID] = made
	}
	return Confirmation{State: Confirmed, Gaps: t.r.listed(append([]string(nil), made.gaps...))}, nil
}

func (t *Tx) Abort() {
	if t == nil || !t.open {
		return
	}
	t.open, t.made, t.repeat = false, nil, nil
	t.ws.mu.Unlock()
}
