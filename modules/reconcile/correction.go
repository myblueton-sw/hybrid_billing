package reconcile

import "time"

const (
	maxCorrections = 1000
	maxCloses      = 1000
)

type Correction struct {
	Issuer   string `json:"issuer,omitempty"`
	Account  string `json:"account,omitempty"`
	Document string `json:"document,omitempty"`
	From     int    `json:"from,omitempty"`
	To       int    `json:"to,omitempty"`
}

func (c Correction) valid() bool {
	return validID(c.Issuer) && validID(c.Account) && validID(c.Document) && c.To >= 1 && c.To < c.From && c.From <= maxRevision
}

func (c Correction) key() string { return join(c.Issuer, c.Account, c.Document) }

type CorrectionState string

const (
	CorrectionProposed CorrectionState = "proposed"
	CorrectionApproved CorrectionState = "approved"
	CorrectionClosed   CorrectionState = "closed"
)

type CorrectionView struct {
	Correction Correction
	State      CorrectionState
	Proposer   string
	Approver   string
	Closer     string
	Closing    string
	Voided     []string
	Proposed   time.Time
	Decided    time.Time
}

type correction struct {
	stated   Correction
	proposer string
	approver string
	closer   string
	voided   []string
	proposed time.Time
	decided  time.Time
}

func (c *correction) view() CorrectionView {
	state, closing := CorrectionProposed, ""
	switch {
	case c.approver != "":
		state = CorrectionApproved
	case c.closer != "":
		state, closing = CorrectionClosed, RequesterLostRight
	}
	return CorrectionView{Correction: c.stated, State: state, Proposer: c.proposer, Approver: c.approver, Closer: c.closer, Closing: closing, Voided: append([]string(nil), c.voided...),
		Proposed: c.proposed, Decided: c.decided}
}

type CloseRecord struct {
	At        time.Time
	Verdict   string
	Lines     int
	Explained string
	Residual  string
}

func (ws *workspace) blocked(stated Correction) error {
	name := stated.key()
	if ws.highest[name] == 0 {
		return ErrNotFound
	}
	if ws.highest[name] != stated.From {
		return ErrConflict
	}
	for _, held := range ws.byDoc[name] {
		if held.state == Voided || held.spec.Revision <= stated.To {
			continue
		}
		if held.sealed() {
			return ErrSealedBundle
		}
		if held.billing != nil {
			return ErrBillingLinked
		}
		if held.state == Open || held.spec.Revision < stated.From {
			return ErrRejected
		}
	}
	for _, id := range ws.buried[name] {
		if stone := ws.gone[id]; stone.State != Voided && stone.Subject.Revision > stated.To {
			return ErrRejected
		}
	}
	return nil
}

func (r *Registry) ProposeCorrection(workspaceID string, stated Correction, proposer string) (CorrectionView, error) {
	at, err := r.tick()
	if err != nil {
		return CorrectionView{}, err
	}
	if !validID(workspaceID) || !stated.valid() || !validID(proposer) {
		return CorrectionView{}, ErrInvalid
	}
	if err := r.cited(workspaceID, stated); err != nil {
		return CorrectionView{}, err
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return CorrectionView{}, ErrNotFound
	}
	defer ws.mu.Unlock()
	name := stated.key()
	if pending := ws.pending[name]; pending != nil {
		if pending.stated == stated && pending.proposer == proposer {
			return pending.view(), nil
		}
		return CorrectionView{}, ErrConflict
	}
	if err := ws.blocked(stated); err != nil {
		return CorrectionView{}, err
	}
	if len(ws.history[name]) >= maxCorrections {
		return CorrectionView{}, ErrLimit
	}
	made := &correction{stated: stated, proposer: proposer, proposed: at}
	ws.pending[name] = made
	if err := r.note(Op{Kind: OpCorrectPropose, At: at, Workspace: workspaceID, Correction: &stated, Actor: proposer}); err != nil {
		return CorrectionView{}, err
	}
	return made.view(), nil
}

func (r *Registry) ApproveCorrection(workspaceID string, stated Correction, approver string, entitled func(actor string) bool) (CorrectionView, error) {
	at, err := r.tick()
	if err != nil {
		return CorrectionView{}, err
	}
	if !validID(workspaceID) || !stated.valid() || !validID(approver) || entitled == nil {
		return CorrectionView{}, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return CorrectionView{}, ErrNotFound
	}
	name := stated.key()
	pending := ws.pending[name]
	var last *correction
	if done := ws.history[name]; len(done) > 0 {
		last = done[len(done)-1]
	}
	ws.mu.Unlock()
	switch {
	case pending != nil && pending.stated == stated:
	case pending != nil:
		return CorrectionView{}, ErrConflict
	case last != nil && last.stated == stated && last.approver == approver:
		return last.view(), nil
	default:
		return CorrectionView{}, ErrNotFound
	}
	if pending.proposer == approver || !entitled(pending.proposer) || !entitled(approver) {
		return CorrectionView{}, ErrRejected
	}
	if err := r.cited(workspaceID, stated); err != nil {
		return CorrectionView{}, err
	}
	ws.mu.Lock()
	defer ws.mu.Unlock()
	if ws.pending[name] != pending {
		return CorrectionView{}, ErrConflict
	}
	if err := ws.blocked(stated); err != nil {
		return CorrectionView{}, err
	}
	pending.approver, pending.decided = approver, at
	for _, held := range ws.byDoc[name] {
		if held.state != Voided && held.spec.Revision > stated.To {
			held.state, held.reason, held.changed = Voided, WrongRevision, at
			delete(ws.subjects, held.subject)
			ws.release(held)
			pending.voided = append(pending.voided, held.spec.ID)
		}
	}
	ws.highest[name] = stated.To
	delete(ws.pending, name)
	ws.history[name] = append(ws.history[name], pending)
	if err := r.note(Op{Kind: OpCorrectApprove, At: at, Workspace: workspaceID, Correction: &stated, Actor: approver}); err != nil {
		return CorrectionView{}, err
	}
	return pending.view(), nil
}

func (r *Registry) WithdrawCorrection(workspaceID string, stated Correction, proposer string) error {
	at, err := r.tick()
	if err != nil {
		return err
	}
	if !validID(workspaceID) || !stated.valid() || !validID(proposer) {
		return ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return ErrNotFound
	}
	defer ws.mu.Unlock()
	name := stated.key()
	switch pending := ws.pending[name]; {
	case pending == nil:
		return ErrNotFound
	case pending.stated != stated:
		return ErrConflict
	case pending.proposer != proposer:
		return ErrRejected
	}
	delete(ws.pending, name)
	return r.note(Op{Kind: OpCorrectWithdraw, At: at, Workspace: workspaceID, Correction: &stated, Actor: proposer})
}

func (r *Registry) CloseCorrection(workspaceID string, stated Correction, trigger string, entitled func(actor string) bool) (CorrectionView, error) {
	at, err := r.tick()
	if err != nil {
		return CorrectionView{}, err
	}
	if !validID(workspaceID) || !stated.valid() || !validID(trigger) || entitled == nil {
		return CorrectionView{}, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return CorrectionView{}, ErrNotFound
	}
	defer ws.mu.Unlock()
	name := stated.key()
	pending := ws.pending[name]
	switch {
	case pending == nil:
		return CorrectionView{}, ErrNotFound
	case pending.stated != stated:
		return CorrectionView{}, ErrConflict
	case entitled(pending.proposer):
		return CorrectionView{}, ErrRejected
	}
	pending.closer, pending.decided = trigger, at
	delete(ws.pending, name)
	ws.history[name] = append(ws.history[name], pending)
	if err := r.note(Op{Kind: OpCorrectClose, At: at, Workspace: workspaceID, Correction: &stated, Actor: trigger, Reason: RequesterLostRight}); err != nil {
		return CorrectionView{}, err
	}
	return pending.view(), nil
}

func (r *Registry) Corrections(workspaceID, issuer, account, document string) (*CorrectionView, []CorrectionView, error) {
	if _, err := r.tick(); err != nil {
		return nil, nil, err
	}
	if !validID(workspaceID) || !validID(issuer) || !validID(account) || !validID(document) {
		return nil, nil, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return nil, nil, ErrNotFound
	}
	defer ws.mu.Unlock()
	name := join(issuer, account, document)
	if ws.highest[name] == 0 && len(ws.history[name]) == 0 {
		return nil, nil, ErrNotFound
	}
	var open *CorrectionView
	if pending := ws.pending[name]; pending != nil {
		made := pending.view()
		open = &made
	}
	var done []CorrectionView
	for _, held := range ws.history[name] {
		done = append(done, held.view())
	}
	return open, done, nil
}

func (r *Registry) Complete(workspaceID, id string) (State, error) {
	at, err := r.tick()
	if err != nil {
		return "", err
	}
	if !validID(workspaceID) || !validID(id) {
		return "", ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return "", ErrNotFound
	}
	defer ws.mu.Unlock()
	held := ws.runs[id]
	if held == nil {
		return "", ws.missing(id)
	}
	if held.state == Open && held.wasClosed {
		return Open, nil
	}
	if held.spec.Basis != ProviderDocument || held.state != Closed || held.verdict != Unexplained || ws.superseded(held) {
		return "", ErrRejected
	}
	if len(held.closes) >= maxCloses {
		return "", ErrLimit
	}
	held.state, held.changed, held.lineIDs = Open, at, nil
	if err := r.note(Op{Kind: OpComplete, At: at, Workspace: workspaceID, ID: id}); err != nil {
		return "", err
	}
	return Open, nil
}

func (r *Registry) Closes(workspaceID, id string) ([]CloseRecord, error) {
	if _, err := r.tick(); err != nil {
		return nil, err
	}
	if !validID(workspaceID) || !validID(id) {
		return nil, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return nil, ErrNotFound
	}
	defer ws.mu.Unlock()
	held := ws.runs[id]
	if held == nil {
		return nil, ws.missing(id)
	}
	return append([]CloseRecord(nil), held.closes...), nil
}
