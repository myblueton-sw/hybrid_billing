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
	if spec.WorkspaceID != t.id || !validID(spec.ID) || !validID(spec.Customer) || !validID(spec.Period) || !validID(spec.Target) || spec.RetainUntil.IsZero() || len(spec.Items) == 0 || spec.Linked != "" && !validDigest(spec.Linked) {
		return Confirmation{}, ErrInvalid
	}
	if (spec.Supersedes == "") != (spec.Correction == "") || spec.Supersedes != "" && (!validID(spec.Supersedes) || spec.Supersedes == spec.ID || !spec.Correction.known()) {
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
	prints := []string{spec.ID, spec.Customer, spec.Period, spec.Target, spec.Supersedes, string(spec.Correction), stamp(spec.RetainUntil), strconv.FormatBool(spec.FX), strconv.FormatBool(spec.Modules)}
	for _, item := range items {
		prints = append(prints, string(item.Role), item.Artifact)
	}
	if spec.Linked != "" {
		prints = append(prints, "linked", spec.Linked)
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
	for _, role := range r.config.Required {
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
	current := ws.current[spec.Target]
	if spec.Supersedes == "" {
		if current != "" {
			note(CurrentExists, "", current)
		}
	} else {
		switch named := ws.bundles[spec.Supersedes]; {
		case named == nil:
			note(SupersedeUnknown, "", spec.Supersedes)
		case named.spec.Target != spec.Target:
			note(SupersedeOtherTarget, "", spec.Supersedes)
		case named.state == Purged:
			note(SupersedePurged, "", spec.Supersedes)
		case current != spec.Supersedes:
			note(SupersedeNotCurrent, "", spec.Supersedes)
		}
	}
	open := r.open(ws, spec.Customer, spec.Period)
	sort.Strings(open)
	if r.config.OpenGaps == RefuseGaps && len(open) > 0 {
		note(OpenGap, "", "")
	}
	var reasons []Reason
	for _, code := range []string{UnknownArtifact, DeletedArtifact, WrongKind, NamedTwice, RoleMissing, FXMismatch, ModuleMismatch, RetentionNotAhead, NotHeld, CurrentExists, SupersedeUnknown, SupersedeOtherTarget,
		SupersedePurged, SupersedeNotCurrent, OpenGap} {
		reasons = append(reasons, byCode[code]...)
	}
	reasons = append(reasons, linkReasons(spec, items, entries)...)
	if len(reasons) > 0 {
		out := Confirmation{Reasons: reasons}
		if len(byCode[OpenGap]) > 0 {
			out.Gaps = r.listed(append([]string(nil), open...))
		}
		return out, ErrRejected
	}
	if len(ws.bundles) >= r.limits.Bundles {
		return Confirmation{}, ErrLimit
	}
	h := sha256.New()
	for _, field := range []string{"evidence-bundle-v1", spec.WorkspaceID, spec.ID, spec.Customer, spec.Period, flag(spec.FX, "fx", "no_fx"), flag(spec.Modules, "modules", "no_modules")} {
		put(h, field)
	}
	for _, item := range entries {
		put(h, tag(item.role, item.artifact.spec.Marker))
		put(h, item.artifact.spec.ID)
		put(h, item.artifact.spec.Digest)
	}
	if spec.Linked != "" {
		put(h, "linked")
		put(h, spec.Linked)
	}
	stored := spec
	stored.Items, stored.RetainUntil = items, spec.RetainUntil.UTC()
	rules := Rules{Required: append([]Kind(nil), r.config.Required...), OpenGaps: r.config.OpenGaps}
	t.made = &bundle{spec: stored, print: print, state: Confirmed, retained: stored.RetainUntil, counts: counts, digest: hex.EncodeToString(h.Sum(nil)), gaps: open,
		holds: map[string]bool{}, entries: entries, rules: rules, confirmed: ws.now, changed: ws.now}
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
	made, ws := t.made, t.ws
	ws.bundles[made.spec.ID] = made
	for _, item := range made.entries {
		item.artifact.bundles[made.spec.ID] = made
	}
	if previous := ws.bundles[made.spec.Supersedes]; made.spec.Supersedes != "" && previous != nil {
		previous.replaced = Correction{Old: previous.spec.ID, New: made.spec.ID, Reason: made.spec.Correction, At: ws.now}
		previous.changed = ws.now
	}
	ws.current[made.spec.Target] = made.spec.ID
	return Confirmation{State: Confirmed, Gaps: t.r.listed(append([]string(nil), made.gaps...))}, nil
}

func (t *Tx) Abort() {
	if t == nil || !t.open {
		return
	}
	t.open, t.made, t.repeat = false, nil, nil
	t.ws.mu.Unlock()
}
