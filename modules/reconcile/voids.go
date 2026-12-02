package reconcile

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

var (
	ErrBillingLinked = fmt.Errorf("%w: billing_linked", ErrRejected)
	ErrPoolHeld      = fmt.Errorf("%w: pool_balanced", ErrRejected)
)

const RequesterLostRight = "requester_lost_right"

type VoidState string

const (
	VoidProposed VoidState = "proposed"
	VoidApproved VoidState = "approved"
	VoidClosed   VoidState = "closed"
)

type VoidView struct {
	Run      string
	Reason   VoidReason
	State    VoidState
	Proposer string
	Approver string
	Closer   string
	Closing  string
	Proposed time.Time
	Decided  time.Time
}

type voidProposal struct {
	run      string
	reason   VoidReason
	proposer string
	approver string
	closer   string
	proposed time.Time
	decided  time.Time
}

func (v *voidProposal) view() VoidView {
	state, closing := VoidProposed, ""
	switch {
	case v.approver != "":
		state = VoidApproved
	case v.closer != "":
		state, closing = VoidClosed, RequesterLostRight
	}
	return VoidView{Run: v.run, Reason: v.reason, State: state, Proposer: v.proposer, Approver: v.approver, Closer: v.closer, Closing: closing, Proposed: v.proposed, Decided: v.decided}
}

func (ws *workspace) voidBlocked(held *run) error {
	switch {
	case held.sealed():
		return ErrSealedBundle
	case held.billing != nil:
		return ErrBillingLinked
	case held.pool != nil:
		return ErrPoolHeld
	}
	return nil
}

func (r *Registry) citedRun(workspaceID, id string) error {
	if r.replaying.Load() {
		return nil
	}
	box := r.bundles.Load()
	if box == nil {
		return nil
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return nil
	}
	var artifacts []string
	if held := ws.runs[id]; held != nil {
		artifacts = held.artifacts()
	}
	ws.mu.Unlock()
	if len(artifacts) == 0 {
		return nil
	}
	found, err := box.sealed.Cited(workspaceID, artifacts)
	if err != nil {
		return ErrInputsUnavailable
	}
	if found {
		return ErrSealedBundle
	}
	return nil
}

func validVoid(workspaceID, id string, reason VoidReason, actor string) bool {
	return validID(workspaceID) && validID(id) && reason.known() && validID(actor)
}

func (r *Registry) ProposeVoid(workspaceID, id string, reason VoidReason, proposer string) (VoidView, error) {
	at, err := r.tick()
	if err != nil {
		return VoidView{}, err
	}
	if !validVoid(workspaceID, id, reason, proposer) {
		return VoidView{}, ErrInvalid
	}
	if err := r.citedRun(workspaceID, id); err != nil {
		return VoidView{}, err
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return VoidView{}, ErrNotFound
	}
	defer ws.mu.Unlock()
	held := ws.runs[id]
	if held == nil {
		return VoidView{}, ws.missing(id)
	}
	if pending := ws.voids[id]; pending != nil {
		if pending.reason == reason && pending.proposer == proposer {
			return pending.view(), nil
		}
		return VoidView{}, ErrConflict
	}
	if held.state == Voided {
		if held.reason != reason {
			return VoidView{}, ErrConflict
		}
		return VoidView{}, ErrRejected
	}
	if err := ws.voidBlocked(held); err != nil {
		return VoidView{}, err
	}
	made := &voidProposal{run: id, reason: reason, proposer: proposer, proposed: at}
	ws.voids[id] = made
	if err := r.note(Op{Kind: OpVoidPropose, At: at, Workspace: workspaceID, ID: id, Void: reason, Actor: proposer}); err != nil {
		return VoidView{}, err
	}
	return made.view(), nil
}

func (r *Registry) ApproveVoid(workspaceID, id string, reason VoidReason, approver string, entitled func(actor string) bool) (VoidView, error) {
	at, err := r.tick()
	if err != nil {
		return VoidView{}, err
	}
	if !validVoid(workspaceID, id, reason, approver) || entitled == nil {
		return VoidView{}, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return VoidView{}, ErrNotFound
	}
	if ws.runs[id] == nil {
		defer ws.mu.Unlock()
		return VoidView{}, ws.missing(id)
	}
	pending, last := ws.voids[id], ws.decided[id]
	ws.mu.Unlock()
	switch {
	case pending != nil && pending.reason == reason:
	case pending != nil:
		return VoidView{}, ErrConflict
	case last != nil && last.reason == reason && last.approver == approver:
		return last.view(), nil
	default:
		return VoidView{}, ErrNotFound
	}
	if pending.proposer == approver || !entitled(pending.proposer) || !entitled(approver) {
		return VoidView{}, ErrRejected
	}
	if err := r.citedRun(workspaceID, id); err != nil {
		return VoidView{}, err
	}
	ws.mu.Lock()
	defer ws.mu.Unlock()
	held := ws.runs[id]
	if held == nil || ws.voids[id] != pending || held.state == Voided {
		return VoidView{}, ErrConflict
	}
	if err := ws.voidBlocked(held); err != nil {
		return VoidView{}, err
	}
	held.state, held.reason, held.changed = Voided, reason, at
	delete(ws.subjects, held.subject)
	ws.release(held)
	pending.approver, pending.decided = approver, at
	delete(ws.voids, id)
	ws.decided[id] = pending
	if err := r.note(Op{Kind: OpVoidApprove, At: at, Workspace: workspaceID, ID: id, Void: reason, Actor: approver}); err != nil {
		return VoidView{}, err
	}
	return pending.view(), nil
}

func (r *Registry) WithdrawVoid(workspaceID, id string, reason VoidReason, proposer string) error {
	at, err := r.tick()
	if err != nil {
		return err
	}
	if !validVoid(workspaceID, id, reason, proposer) {
		return ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return ErrNotFound
	}
	defer ws.mu.Unlock()
	if ws.runs[id] == nil {
		return ws.missing(id)
	}
	switch pending := ws.voids[id]; {
	case pending == nil:
		return ErrNotFound
	case pending.reason != reason:
		return ErrConflict
	case pending.proposer != proposer:
		return ErrRejected
	}
	delete(ws.voids, id)
	return r.note(Op{Kind: OpVoidWithdraw, At: at, Workspace: workspaceID, ID: id, Void: reason, Actor: proposer})
}

func (r *Registry) CloseVoid(workspaceID, id string, reason VoidReason, trigger string, entitled func(actor string) bool) (VoidView, error) {
	at, err := r.tick()
	if err != nil {
		return VoidView{}, err
	}
	if !validVoid(workspaceID, id, reason, trigger) || entitled == nil {
		return VoidView{}, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return VoidView{}, ErrNotFound
	}
	defer ws.mu.Unlock()
	if ws.runs[id] == nil {
		return VoidView{}, ws.missing(id)
	}
	pending := ws.voids[id]
	switch {
	case pending == nil:
		return VoidView{}, ErrNotFound
	case pending.reason != reason:
		return VoidView{}, ErrConflict
	case entitled(pending.proposer):
		return VoidView{}, ErrRejected
	}
	pending.closer, pending.decided = trigger, at
	delete(ws.voids, id)
	ws.decided[id] = pending
	if err := r.note(Op{Kind: OpVoidClose, At: at, Workspace: workspaceID, ID: id, Void: reason, Actor: trigger, Reason: RequesterLostRight}); err != nil {
		return VoidView{}, err
	}
	return pending.view(), nil
}

func (r *Registry) PendingVoid(workspaceID, id string) (*VoidView, error) {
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
	if ws.runs[id] == nil {
		return nil, ws.missing(id)
	}
	pending := ws.voids[id]
	if pending == nil {
		return nil, nil
	}
	made := pending.view()
	return &made, nil
}

func (r *Registry) PendingProposers(workspaceID string) []string {
	if r == nil || !r.built {
		return nil
	}
	var out []string
	if ws := r.locked(workspaceID); ws != nil {
		for _, pending := range ws.voids {
			out = append(out, pending.proposer)
		}
		for _, pending := range ws.pending {
			out = append(out, pending.proposer)
		}
		ws.mu.Unlock()
	}
	r.pmu.RLock()
	if r.pending != nil {
		out = append(out, r.pending.proposer)
	}
	r.pmu.RUnlock()
	sort.Strings(out)
	return out
}

func (r *Registry) voidMark(workspaceID, id string) string {
	ws := r.locked(workspaceID)
	if ws == nil {
		return ""
	}
	defer ws.mu.Unlock()
	held := ws.runs[id]
	if held == nil {
		return ""
	}
	pending, decided := "", ""
	if v := ws.voids[id]; v != nil {
		pending = v.proposer
	}
	if v := ws.decided[id]; v != nil {
		decided = fmt.Sprintf("%+v", v.view())
	}
	return fmt.Sprintf("%s %s %s %s", held.state, held.reason, pending, decided)
}

func (r *Registry) applyVoid(op Op) error {
	if op.Spec != nil || op.Part != nil || op.Line != nil || op.Correction != nil || op.Profile != nil {
		return ErrInvalid
	}
	before := r.voidMark(op.Workspace, op.ID)
	var err error
	switch op.Kind {
	case OpVoidPropose:
		_, err = r.ProposeVoid(op.Workspace, op.ID, op.Void, op.Actor)
	case OpVoidApprove:
		_, err = r.ApproveVoid(op.Workspace, op.ID, op.Void, op.Actor, allowAll)
	case OpVoidWithdraw:
		err = r.WithdrawVoid(op.Workspace, op.ID, op.Void, op.Actor)
	default:
		_, err = r.CloseVoid(op.Workspace, op.ID, op.Void, op.Actor, denyAll)
	}
	if err != nil {
		return err
	}
	if r.voidMark(op.Workspace, op.ID) == before {
		return errors.New("the void record changes nothing that is stored")
	}
	return nil
}
