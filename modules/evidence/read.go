package evidence

import "sort"

func (r *Registry) live(workspaceID, id string) (*workspace, *bundle, error) {
	if !validID(workspaceID) || !validID(id) {
		return nil, nil, ErrInvalid
	}
	ws := r.find(workspaceID)
	if ws == nil {
		return nil, nil, ErrNotFound
	}
	r.enter(ws)
	held := ws.bundles[id]
	if held == nil {
		ws.mu.Unlock()
		return nil, nil, ErrNotFound
	}
	if held.state == Purged {
		ws.mu.Unlock()
		return nil, nil, ErrRejected
	}
	return ws, held, nil
}

func (r *Registry) Inspect(workspaceID, id string) (Inspection, error) {
	if !r.ready() {
		return Inspection{}, ErrInvalid
	}
	external := ExternalNone
	if validID(workspaceID) && validID(id) {
		if found := r.find(workspaceID); found != nil {
			external = r.external(workspaceID, found, id)
		}
	}
	ws, held, err := r.live(workspaceID, id)
	if err != nil {
		return Inspection{}, err
	}
	defer ws.mu.Unlock()
	under := ws.underHold(held) || external != ExternalNone
	out := Inspection{Verdict: Held, Rerun: Operational, Protected: ws.protected(held) || external != ExternalNone, Holds: ws.holding(held), External: external, BoundTotal: len(held.gaps)}
	for _, item := range held.entries {
		if (item.role == Engine || item.role == Module) && r.barred(item.artifact) {
			out.Rerun = IsolatedOnly
		}
		switch {
		case !item.artifact.heldUntil(ws.now, ws.now):
			out.Verdict = Broken
			out.BrokenTotal++
			if len(out.Broken) < r.limits.Listed {
				cause, reason := item.artifact.cause()
				out.Broken = append(out.Broken, BrokenItem{Role: item.role, Artifact: item.artifact.spec.ID, Cause: cause, Reason: reason})
			}
		case ws.riskyUnder(held, item.artifact, under):
			out.AtRiskTotal++
			if len(out.AtRisk) < r.limits.Listed {
				out.AtRisk = append(out.AtRisk, Item{Role: item.role, Artifact: item.artifact.spec.ID})
			}
		}
	}
	if out.Verdict == Held && held.spec.Linked != "" {
		out.Verdict = Reproducible
	}
	for _, name := range held.gaps {
		if len(out.Bound) == r.limits.Listed {
			break
		}
		out.Bound = append(out.Bound, GapView{ID: name, State: ws.gaps[name].state, Artifact: ws.gaps[name].artifact})
	}
	out.Open = r.listed(r.open(ws, held.spec.Customer, held.spec.Period))
	return out, nil
}

func (r *Registry) Exposed(workspaceID string) (Listed, error) {
	if !r.ready() || !validID(workspaceID) {
		return Listed{}, ErrInvalid
	}
	ws := r.find(workspaceID)
	if ws == nil {
		return Listed{}, nil
	}
	r.enter(ws)
	defer ws.mu.Unlock()
	names := make([]string, 0, len(ws.bundles))
	for name := range ws.bundles {
		names = append(names, name)
	}
	return r.uncovered(ws, names), nil
}

func (r *Registry) Download(workspaceID, id string, role Kind, artifactID string) (Download, error) {
	if !r.ready() || role.rank() < 0 || !validID(artifactID) {
		return Download{}, ErrInvalid
	}
	ws, held, err := r.live(workspaceID, id)
	if err != nil {
		return Download{}, err
	}
	defer ws.mu.Unlock()
	for _, item := range held.entries {
		if item.role != role || item.artifact.spec.ID != artifactID {
			continue
		}
		if !item.artifact.heldUntil(ws.now, ws.now) {
			return Download{}, ErrRejected
		}
		out := Download{ID: artifactID, Version: item.artifact.spec.Version, Digest: item.artifact.spec.Digest, Size: item.artifact.spec.Size}
		for _, stored := range item.artifact.instances {
			if !stored.lost && (stored.custody.Kind == Product || !stored.custody.VerifiedUntil.IsZero() && !stored.custody.VerifiedUntil.Before(ws.now)) {
				out.Instances = append(out.Instances, stored.custody)
			}
		}
		sort.Slice(out.Instances, func(i, j int) bool {
			if out.Instances[i].Kind != out.Instances[j].Kind {
				return out.Instances[i].Kind < out.Instances[j].Kind
			}
			return out.Instances[i].Location < out.Instances[j].Location
		})
		return out, nil
	}
	return Download{}, ErrNotFound
}

func (r *Registry) Items(workspaceID, id string, after, limit int) ([]Item, error) {
	if !r.ready() || after < 0 || limit < 1 || limit > r.limits.Page {
		return nil, ErrInvalid
	}
	ws, held, err := r.live(workspaceID, id)
	if err != nil {
		return nil, err
	}
	defer ws.mu.Unlock()
	if after > len(held.spec.Items) {
		after = len(held.spec.Items)
	}
	end := len(held.spec.Items)
	if limit < end-after {
		end = after + limit
	}
	return append([]Item(nil), held.spec.Items[after:end]...), nil
}

func (r *Registry) Bundle(workspaceID, id string) (BundleView, error) {
	if !r.ready() || !validID(workspaceID) || !validID(id) {
		return BundleView{}, ErrInvalid
	}
	ws := r.find(workspaceID)
	if ws == nil {
		return BundleView{}, ErrNotFound
	}
	r.enter(ws)
	defer ws.mu.Unlock()
	held := ws.bundles[id]
	if held == nil {
		return BundleView{}, ErrNotFound
	}
	view := BundleView{Spec: held.spec, State: held.state, PurgeReason: held.reason, Retained: held.retained, Counts: map[Kind]int{}, Digest: held.digest,
		Gaps: append([]string(nil), held.gaps...), Holds: len(ws.holding(held)), Rules: Rules{Required: append([]Kind(nil), held.rules.Required...), OpenGaps: held.rules.OpenGaps},
		Current: ws.current[held.spec.Target] == id, Superseded: held.replaced, Shortened: held.shortened, Confirmed: held.confirmed, Changed: held.changed}
	view.Spec.Items = nil
	for role, count := range held.counts {
		view.Counts[role] = count
	}
	return view, nil
}
