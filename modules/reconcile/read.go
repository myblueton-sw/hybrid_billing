package reconcile

import "sort"

func (r *Registry) outside(held *run) bool {
	if !held.internal.fits(r.profile) || !held.explained.fits(r.profile) {
		return true
	}
	for _, sum := range held.sums {
		if !sum.fits(r.profile) {
			return true
		}
	}
	return false
}

func (r *Registry) openedUnder(held *run) bool {
	r.pmu.RLock()
	defer r.pmu.RUnlock()
	return held.version >= 1 && held.version <= len(r.versions) && r.versions[held.version-1].profile.accepts(held.spec.Basis)
}

func (r *Registry) Readiness(workspaceID, id string) (Readiness, error) {
	if _, err := r.tick(); err != nil {
		return Readiness{}, err
	}
	if !validID(workspaceID) || !validID(id) {
		return Readiness{}, ErrInvalid
	}
	standing := r.documentStanding(workspaceID, id)
	internal := r.countedStanding(workspaceID, id)
	checked := r.lineStanding(workspaceID, id)
	priced := r.priceStanding(workspaceID, id)
	ws := r.locked(workspaceID)
	if ws == nil {
		return Readiness{}, ErrNotFound
	}
	defer ws.mu.Unlock()
	held := ws.runs[id]
	if held == nil {
		return Readiness{}, ws.missing(id)
	}
	out := Readiness{Verdict: Ready, Cost: Undetermined}
	switch {
	case held.state == Voided:
		out.Reasons = []string{IsVoided}
	case !r.openedUnder(held):
		out.Reasons = []string{ScopeUndetermined}
	case held.spec.Basis == InternalCost:
		out.Reasons = []string{CostPoolUnavailable}
	case held.spec.Basis == IndependentPrice:
		if !held.spec.QuantityComplete {
			out.Reasons = []string{QuantityIncomplete}
		}
		out.Reasons = append(out.Reasons, priced...)
	default:
		if held.state == Open {
			out.Reasons = append(out.Reasons, NotClosed)
		} else if held.verdict != Explained {
			out.Reasons = append(out.Reasons, UnexplainedResidue)
		}
		if ws.superseded(held) {
			out.Reasons = append(out.Reasons, Superseded)
		}
		if held.state == Closed && r.outside(held) {
			out.Reasons = append(out.Reasons, SumOutsideProfile)
		}
		if standing != "" {
			out.Reasons = append(out.Reasons, standing)
		}
		if internal != "" && internal != standing {
			out.Reasons = append(out.Reasons, internal)
		}
		if checked != "" && checked != standing && checked != internal {
			out.Reasons = append(out.Reasons, checked)
		}
		if len(out.Reasons) == 0 {
			out.Cost = Determined
		}
		if held.internalZero() {
			out.Notes = []string{InternalZero}
		}
	}
	if len(out.Reasons) > 0 {
		out.Verdict = NotReady
	}
	return out, nil
}

func (r *Registry) Run(workspaceID, id string) (RunView, error) {
	if _, err := r.tick(); err != nil {
		return RunView{}, err
	}
	if !validID(workspaceID) || !validID(id) {
		return RunView{}, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return RunView{}, ErrNotFound
	}
	defer ws.mu.Unlock()
	held := ws.runs[id]
	if held == nil {
		return RunView{}, ws.missing(id)
	}
	view := RunView{Spec: held.spec, State: held.state, WasClosed: held.wasClosed, Superseded: ws.superseded(held), Posted: len(held.parts), Lines: len(held.lines),
		Verdict: held.verdict, VoidReason: held.reason, Reconciled: held.reconciled(), Unchecked: held.unchecked(), Opened: held.opened, Changed: held.changed}
	if held.residual != nil {
		view.Internal, view.Explained, view.Residual = held.internal.text(), held.explained.text(), held.residual.text()
		for _, category := range categories {
			if held.counts[category] > 0 {
				view.Categories = append(view.Categories, CategorySum{Category: category, Lines: held.counts[category], Sum: held.sums[category].text()})
			}
		}
	}
	return view, nil
}

func (r *Registry) RunProfile(workspaceID, id string) (int, error) {
	if _, err := r.tick(); err != nil {
		return 0, err
	}
	if !validID(workspaceID) || !validID(id) {
		return 0, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return 0, ErrNotFound
	}
	defer ws.mu.Unlock()
	held := ws.runs[id]
	if held == nil {
		return 0, ws.missing(id)
	}
	return held.version, nil
}

func (r *Registry) page(workspaceID, id string, after, limit int) (*workspace, *run, error) {
	if !validID(workspaceID) || !validID(id) || after < 0 || limit < 1 || limit > r.limits.Page {
		return nil, nil, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return nil, nil, ErrNotFound
	}
	held := ws.runs[id]
	if held == nil {
		defer ws.mu.Unlock()
		return nil, nil, ws.missing(id)
	}
	if held.spec.Basis != ProviderDocument || held.state == Open {
		ws.mu.Unlock()
		return nil, nil, ErrRejected
	}
	if held.partIDs == nil {
		held.partIDs = make([]string, 0, len(held.parts))
		for name := range held.parts {
			held.partIDs = append(held.partIDs, name)
		}
		sort.Strings(held.partIDs)
	}
	if held.lineIDs == nil {
		held.lineIDs = make([]string, 0, len(held.lines))
		for name := range held.lines {
			held.lineIDs = append(held.lineIDs, name)
		}
		sort.Strings(held.lineIDs)
	}
	return ws, held, nil
}

func span(length, after, limit int) (int, int) {
	if after > length {
		after = length
	}
	end := length
	if limit < end-after {
		end = after + limit
	}
	return after, end
}

func (r *Registry) Parts(workspaceID, id string, after, limit int) ([]Part, error) {
	if _, err := r.tick(); err != nil {
		return nil, err
	}
	ws, held, err := r.page(workspaceID, id, after, limit)
	if err != nil {
		return nil, err
	}
	defer ws.mu.Unlock()
	var out []Part
	from, to := span(len(held.partIDs), after, limit)
	for _, name := range held.partIDs[from:to] {
		out = append(out, held.parts[name].stated)
	}
	return out, nil
}

func (r *Registry) Lines(workspaceID, id string, after, limit int) ([]Line, error) {
	if _, err := r.tick(); err != nil {
		return nil, err
	}
	ws, held, err := r.page(workspaceID, id, after, limit)
	if err != nil {
		return nil, err
	}
	defer ws.mu.Unlock()
	var out []Line
	from, to := span(len(held.lineIDs), after, limit)
	for _, name := range held.lineIDs[from:to] {
		out = append(out, held.lines[name].stated)
	}
	return out, nil
}

func (r *Registry) Holder(workspaceID string, subject Subject) (string, error) {
	key, _, formed := subject.key()
	if _, err := r.tick(); err != nil {
		return "", err
	}
	if !validID(workspaceID) || !formed {
		return "", ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return "", ErrNotFound
	}
	defer ws.mu.Unlock()
	if ws.subjects[key] == nil {
		if gone := ws.retired[key]; gone != "" {
			return gone, nil
		}
		return "", ErrNotFound
	}
	return ws.subjects[key].spec.ID, nil
}

func (r *Registry) Current(workspaceID, issuer, account, document string) (CurrentView, error) {
	if _, err := r.tick(); err != nil {
		return CurrentView{}, err
	}
	if !validID(workspaceID) || !validID(issuer) || !validID(account) || !validID(document) {
		return CurrentView{}, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return CurrentView{}, ErrNotFound
	}
	defer ws.mu.Unlock()
	name := join(issuer, account, document)
	if ws.highest[name] == 0 {
		return CurrentView{}, ErrNotFound
	}
	view := CurrentView{Revision: ws.highest[name]}
	var earlier []*run
	for _, held := range ws.byDoc[name] {
		switch {
		case held.state == Voided:
		case held.spec.Revision == view.Revision && !held.replaced:
			view.Runs = append(view.Runs, CurrentRun{ID: held.spec.ID, Currency: held.spec.Currency, State: held.state, Verdict: held.verdict})
		default:
			earlier = append(earlier, held)
		}
	}
	sort.Slice(view.Runs, func(i, j int) bool { return view.Runs[i].Currency < view.Runs[j].Currency })
	for _, id := range ws.buried[name] {
		if stone := ws.gone[id]; stone.State != Voided {
			earlier = append(earlier, &run{spec: RunSpec{ID: id, Revision: stone.Subject.Revision}})
		}
	}
	sort.Slice(earlier, func(i, j int) bool {
		if earlier[i].spec.Revision != earlier[j].spec.Revision {
			return earlier[i].spec.Revision < earlier[j].spec.Revision
		}
		return earlier[i].spec.ID < earlier[j].spec.ID
	})
	view.Superseded.Total = len(earlier)
	for _, held := range earlier {
		if len(view.Superseded.Items) == r.limits.Listed {
			break
		}
		view.Superseded.Items = append(view.Superseded.Items, held.spec.ID)
	}
	return view, nil
}
