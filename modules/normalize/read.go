package normalize

import "sort"

func copied(v *Verdict) *Verdict {
	if v == nil {
		return nil
	}
	return &Verdict{Result: v.Result, Reasons: append([]string(nil), v.Reasons...), Subset: v.Subset, SubsetDigest: v.SubsetDigest}
}

func (r *Registry) Run(workspaceID, id string) (RunView, error) {
	if _, ok := r.now(); !ok || !validID(workspaceID) || !validID(id) {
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
	view := RunView{Model: held.revision.target.stated.Model, Spec: held.spec, State: held.state, Checked: held.checked, Normal: held.counts[normal], Errors: held.counts[inError], Quarantined: held.counts[quarantined],
		Format: copied(held.format), Billing: copied(held.billing), FindingsTotal: held.findingsTotal, Unused: Listed{Total: held.names.Total, Items: append([]string(nil), held.names.Items...)},
		ProfileID: held.profileID, ProfileRevision: held.profileRevision, AbandonReason: held.abandon, DiscardReason: held.discard, Contradiction: held.contradiction, Opened: held.opened, Changed: held.changed}
	if held.spec.Window != nil {
		window := *held.spec.Window
		view.Spec.Window = &window
	}
	view.Spec.Input.Evaluation = append([]string(nil), held.spec.Input.Evaluation...)
	view.Spec.Expected = map[string]map[string]string{}
	for field, sums := range held.spec.Expected {
		view.Spec.Expected[field] = map[string]string{}
		for currency, sum := range sums {
			view.Spec.Expected[field][currency] = sum
		}
	}
	if held.sums != nil {
		view.Sums = map[string]map[string]string{}
		for field, sums := range held.sums {
			view.Sums[field] = map[string]string{}
			for currency, sum := range sums {
				view.Sums[field][currency] = sum
			}
		}
	}
	return view, nil
}

func (r *Registry) closed(workspaceID, id string, after, limit int) (*workspace, *run, error) {
	if _, ok := r.now(); !ok || !validID(workspaceID) || !validID(id) || after < 0 || limit < 1 || limit > r.limits.Page {
		return nil, nil, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return nil, nil, ErrNotFound
	}
	held := ws.runs[id]
	if held == nil {
		ws.mu.Unlock()
		return nil, nil, ws.missing(id)
	}
	if held.state != Closed {
		ws.mu.Unlock()
		return nil, nil, ErrRejected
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

func (r *Registry) Rows(workspaceID, id string, after, limit int) (RowsPage, error) {
	ws, held, err := r.closed(workspaceID, id, after, limit)
	if err != nil {
		return RowsPage{}, err
	}
	defer ws.mu.Unlock()
	page := RowsPage{Format: *copied(held.format), Billing: *copied(held.billing)}
	fields := held.revision.target.stated.Fields
	from, to := span(len(held.rows), after, limit)
	for _, made := range held.rows[from:to] {
		row := OutRow{Chunk: made.chunk, Position: made.position, Key: made.key, Cells: map[string]OutCell{}}
		for index, cell := range made.cells {
			row.Cells[fields[index].Name] = cell
		}
		for _, index := range made.lacking {
			row.Lacking = append(row.Lacking, fields[index].Name)
		}
		page.Rows = append(page.Rows, row)
	}
	return page, nil
}

func (r *Registry) Findings(workspaceID, id string, after, limit int) ([]Finding, error) {
	ws, held, err := r.closed(workspaceID, id, after, limit)
	if err != nil {
		return nil, err
	}
	defer ws.mu.Unlock()
	from, to := span(len(held.findings), after, limit)
	return append([]Finding(nil), held.findings[from:to]...), nil
}

func (r *Registry) Quarantined(workspaceID, id string, after, limit int) ([]QuarantinedRow, error) {
	ws, held, err := r.closed(workspaceID, id, after, limit)
	if err != nil {
		return nil, err
	}
	defer ws.mu.Unlock()
	from, to := span(len(held.apart), after, limit)
	return append([]QuarantinedRow(nil), held.apart[from:to]...), nil
}

func (r *Registry) RunIDs(workspaceID string) ([]string, []string, error) {
	if _, ok := r.now(); !ok || !validID(workspaceID) {
		return nil, nil, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return []string{}, []string{}, nil
	}
	defer ws.mu.Unlock()
	live := make([]string, 0, len(ws.runs))
	for id := range ws.runs {
		live = append(live, id)
	}
	gone := make([]string, 0, len(ws.gone))
	for id := range ws.gone {
		gone = append(gone, id)
	}
	sort.Strings(live)
	sort.Strings(gone)
	return live, gone, nil
}
