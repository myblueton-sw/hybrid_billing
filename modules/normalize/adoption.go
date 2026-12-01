package normalize

import "time"

type AdoptionState string

const (
	AdoptionProposed AdoptionState = "proposed"
	AdoptionAdopted  AdoptionState = "adopted"
)

type AdoptionView struct {
	WorkspaceID string
	Key         MappingKey
	Revision    uint64
	State       AdoptionState
	Proposer    string
	Approver    string
	Proposed    time.Time
	Adopted     time.Time
}

type adoption struct {
	revision uint64
	proposer string
	approver string
	proposed time.Time
	adopted  time.Time
}

func (a *adoption) view(workspaceID string, key MappingKey) AdoptionView {
	state := AdoptionProposed
	if a.approver != "" {
		state = AdoptionAdopted
	}
	return AdoptionView{WorkspaceID: workspaceID, Key: key, Revision: a.revision, State: state, Proposer: a.proposer, Approver: a.approver, Proposed: a.proposed, Adopted: a.adopted}
}

func (r *Registry) declared(key MappingKey, revision uint64) error {
	r.defs.RLock()
	defer r.defs.RUnlock()
	if revision > uint64(len(r.mappings[key])) {
		return ErrNotFound
	}
	return nil
}

func (r *Registry) ProposeAdoption(workspaceID string, key MappingKey, revision uint64, proposer string) (AdoptionView, error) {
	at, ok := r.now()
	if !ok || !validID(workspaceID) || !key.valid() || revision < 1 || !validID(proposer) {
		return AdoptionView{}, ErrInvalid
	}
	if err := r.declared(key, revision); err != nil {
		return AdoptionView{}, err
	}
	ws, err := r.admit(workspaceID)
	if err != nil {
		return AdoptionView{}, err
	}
	ws.mu.Lock()
	defer ws.mu.Unlock()
	if pending := ws.proposed[key]; pending != nil {
		if pending.revision != revision || pending.proposer != proposer {
			return AdoptionView{}, ErrConflict
		}
		return pending.view(workspaceID, key), nil
	}
	if held := ws.adopted[key]; held != nil && held.revision == revision {
		return held.view(workspaceID, key), nil
	}
	made := &adoption{revision: revision, proposer: proposer, proposed: at}
	ws.proposed[key] = made
	if err := r.note(Op{Kind: OpPropose, At: at, Workspace: workspaceID, Key: &key, Revision: revision, Actor: proposer}); err != nil {
		return AdoptionView{}, err
	}
	return made.view(workspaceID, key), nil
}

func (r *Registry) ApproveAdoption(workspaceID string, key MappingKey, revision uint64, approver string, entitled func(actor string) bool) (AdoptionView, error) {
	at, ok := r.now()
	if !ok || !validID(workspaceID) || !key.valid() || revision < 1 || !validID(approver) || entitled == nil {
		return AdoptionView{}, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return AdoptionView{}, ErrNotFound
	}
	pending := ws.proposed[key]
	held := ws.adopted[key]
	ws.mu.Unlock()
	if pending == nil {
		if held != nil && held.revision == revision && held.approver == approver {
			return held.view(workspaceID, key), nil
		}
		return AdoptionView{}, ErrNotFound
	}
	if pending.revision != revision {
		return AdoptionView{}, ErrConflict
	}
	if pending.proposer == approver || !entitled(pending.proposer) || !entitled(approver) {
		return AdoptionView{}, ErrRejected
	}
	ws.mu.Lock()
	defer ws.mu.Unlock()
	if ws.proposed[key] != pending {
		return AdoptionView{}, ErrConflict
	}
	made := &adoption{revision: revision, proposer: pending.proposer, approver: approver, proposed: pending.proposed, adopted: at}
	ws.adopted[key] = made
	delete(ws.proposed, key)
	if err := r.note(Op{Kind: OpApprove, At: at, Workspace: workspaceID, Key: &key, Revision: revision, Actor: approver}); err != nil {
		return AdoptionView{}, err
	}
	return made.view(workspaceID, key), nil
}

func (r *Registry) WithdrawAdoption(workspaceID string, key MappingKey, revision uint64, proposer string) error {
	at, ok := r.now()
	if !ok || !validID(workspaceID) || !key.valid() || revision < 1 || !validID(proposer) {
		return ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return ErrNotFound
	}
	defer ws.mu.Unlock()
	pending := ws.proposed[key]
	switch {
	case pending == nil:
		return ErrNotFound
	case pending.revision != revision:
		return ErrConflict
	case pending.proposer != proposer:
		return ErrRejected
	}
	delete(ws.proposed, key)
	return r.note(Op{Kind: OpWithdraw, At: at, Workspace: workspaceID, Key: &key, Revision: revision, Actor: proposer})
}

func (r *Registry) Adoption(workspaceID string, key MappingKey) (*AdoptionView, *AdoptionView, error) {
	if _, ok := r.now(); !ok || !validID(workspaceID) || !key.valid() {
		return nil, nil, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return nil, nil, nil
	}
	defer ws.mu.Unlock()
	var adopted, pending *AdoptionView
	if held := ws.adopted[key]; held != nil {
		view := held.view(workspaceID, key)
		adopted = &view
	}
	if held := ws.proposed[key]; held != nil {
		view := held.view(workspaceID, key)
		pending = &view
	}
	return adopted, pending, nil
}
