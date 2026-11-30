package intake

func (r *Registry) WithdrawRevision(workspaceID, document string, revision uint64) (Withdrawal, error) {
	now, ok := r.now()
	if !ok || !validID(workspaceID) || !validID(document) || revision < 1 {
		return Withdrawal{}, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return Withdrawal{}, ErrNotFound
	}
	defer ws.mu.Unlock()
	doc := ws.documents[document]
	if doc == nil {
		return Withdrawal{}, ErrNotFound
	}
	if doc.withdrawn[revision] {
		return Withdrawal{Document: document, Revision: revision, Highest: doc.highest}, nil
	}
	if revision > doc.highest {
		return Withdrawal{}, ErrRejected
	}
	for _, a := range doc.artifacts {
		if a.spec.Revision == revision && (a.state == Staging || a.state == Sealed) {
			return Withdrawal{}, ErrRejected
		}
	}
	if doc.withdrawn == nil {
		doc.withdrawn = map[uint64]bool{}
	}
	doc.withdrawn[revision] = true
	doc.highest = 0
	for _, a := range doc.artifacts {
		if !doc.withdrawn[a.spec.Revision] && a.spec.Revision > doc.highest {
			doc.highest = a.spec.Revision
		}
	}
	if sub := ws.subjects[doc.subject]; sub != nil {
		sub.cache = nil
		sub.epoch++
	}
	if err := r.note(Op{Kind: OpWithdraw, At: now, Workspace: workspaceID, ID: document, Expected: revision}); err != nil {
		return Withdrawal{}, err
	}
	return Withdrawal{Document: document, Revision: revision, Highest: doc.highest}, nil
}

func (r *Registry) DocumentOf(workspaceID, document string) (Subject, uint64, error) {
	if _, ok := r.now(); !ok || !validID(workspaceID) || !validID(document) {
		return Subject{}, 0, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return Subject{}, 0, ErrNotFound
	}
	defer ws.mu.Unlock()
	doc := ws.documents[document]
	if doc == nil {
		return Subject{}, 0, ErrNotFound
	}
	return doc.subject, doc.highest, nil
}
