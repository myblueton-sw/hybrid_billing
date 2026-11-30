package trust

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"
)

var ErrJournal = errors.New("the trust journal could not record or replay a change")

const (
	OpSettings           = "settings"
	OpProposeConnection  = "propose_connection"
	OpApproveConnection  = "approve_connection"
	OpRevokeConnection   = "revoke_connection"
	OpWithdrawConnection = "withdraw_connection"
	OpAddKey             = "add_key"
	OpApproveKey         = "approve_key"
	OpRetireKey          = "retire_key"
	OpProposeDestination = "propose_destination"
	OpApproveDestination = "approve_destination"
	OpRevokeDestination  = "revoke_destination"
	OpAccepted           = "accepted"
)

type Op struct {
	Kind        string       `json:"kind"`
	At          time.Time    `json:"at"`
	Workspace   string       `json:"workspace,omitempty"`
	ID          string       `json:"id,omitempty"`
	Actor       *Actor       `json:"actor,omitempty"`
	Connection  *Connection  `json:"connection,omitempty"`
	Proposal    int          `json:"proposal,omitempty"`
	Key         *Key         `json:"key,omitempty"`
	Version     string       `json:"version,omitempty"`
	Destination *Destination `json:"destination,omitempty"`
	EventIDs    []string     `json:"event_ids,omitempty"`
	Digest      *[32]byte    `json:"digest,omitempty"`
	Signed      time.Time    `json:"signed,omitempty"`
	Limits      *Limits      `json:"limits,omitempty"`
}

type Recorder interface {
	Record(op Op) error
}

func (r *Registry) note(err error, op Op) error {
	if err != nil || r.recorder == nil || r.replaying {
		return err
	}
	op.At = r.now
	if r.recorder.Record(op) != nil {
		r.failed = true
		return ErrJournal
	}
	return nil
}

func (r *Registry) begin() bool {
	r.enter()
	return !r.failed
}

func (r *Registry) ProposeConnection(workspace string, c Connection, actor Actor) (ConnectionView, error) {
	defer r.leave()
	if !r.begin() {
		return ConnectionView{}, ErrJournal
	}
	view, err := r.doProposeConnection(workspace, c, actor)
	copied := copyConnection(c)
	return view, r.note(err, Op{Kind: OpProposeConnection, Workspace: workspace, Connection: &copied, Actor: &actor})
}

func (r *Registry) ApproveConnection(workspace, id string, proposal int, actor Actor) (ConnectionView, error) {
	defer r.leave()
	if !r.begin() {
		return ConnectionView{}, ErrJournal
	}
	view, err := r.doApproveConnection(workspace, id, proposal, actor)
	return view, r.note(err, Op{Kind: OpApproveConnection, Workspace: workspace, ID: id, Proposal: proposal, Actor: &actor})
}

func (r *Registry) RevokeConnection(workspace, id string, actor Actor) (ConnectionView, error) {
	defer r.leave()
	if !r.begin() {
		return ConnectionView{}, ErrJournal
	}
	view, err := r.doRevokeConnection(workspace, id, actor)
	return view, r.note(err, Op{Kind: OpRevokeConnection, Workspace: workspace, ID: id, Actor: &actor})
}

func (r *Registry) WithdrawConnection(workspace, id string, actor Actor) (ConnectionView, error) {
	defer r.leave()
	if !r.begin() {
		return ConnectionView{}, ErrJournal
	}
	view, err := r.doWithdrawConnection(workspace, id, actor)
	return view, r.note(err, Op{Kind: OpWithdrawConnection, Workspace: workspace, ID: id, Actor: &actor})
}

func (r *Registry) AddKey(workspace, connectionID string, k Key, actor Actor) (KeyView, error) {
	defer r.leave()
	if !r.begin() {
		return KeyView{}, ErrJournal
	}
	view, err := r.doAddKey(workspace, connectionID, k, actor)
	copied := copyKey(k)
	return view, r.note(err, Op{Kind: OpAddKey, Workspace: workspace, ID: connectionID, Key: &copied, Actor: &actor})
}

func (r *Registry) ApproveKey(workspace, connectionID, version string, actor Actor) (KeyView, error) {
	defer r.leave()
	if !r.begin() {
		return KeyView{}, ErrJournal
	}
	view, err := r.doApproveKey(workspace, connectionID, version, actor)
	return view, r.note(err, Op{Kind: OpApproveKey, Workspace: workspace, ID: connectionID, Version: version, Actor: &actor})
}

func (r *Registry) RetireKey(workspace, connectionID, version string, actor Actor) (KeyView, error) {
	defer r.leave()
	if !r.begin() {
		return KeyView{}, ErrJournal
	}
	view, err := r.doRetireKey(workspace, connectionID, version, actor)
	return view, r.note(err, Op{Kind: OpRetireKey, Workspace: workspace, ID: connectionID, Version: version, Actor: &actor})
}

func (r *Registry) ProposeDestination(workspace string, d Destination, actor Actor) (DestinationView, error) {
	defer r.leave()
	if !r.begin() {
		return DestinationView{}, ErrJournal
	}
	view, err := r.doProposeDestination(workspace, d, actor)
	return view, r.note(err, Op{Kind: OpProposeDestination, Workspace: workspace, Destination: &d, Actor: &actor})
}

func (r *Registry) ApproveDestination(workspace, id string, actor Actor) (DestinationView, error) {
	defer r.leave()
	if !r.begin() {
		return DestinationView{}, ErrJournal
	}
	view, err := r.doApproveDestination(workspace, id, actor)
	return view, r.note(err, Op{Kind: OpApproveDestination, Workspace: workspace, ID: id, Actor: &actor})
}

func (r *Registry) RevokeDestination(workspace, id string, actor Actor) (DestinationView, error) {
	defer r.leave()
	if !r.begin() {
		return DestinationView{}, ErrJournal
	}
	view, err := r.doRevokeDestination(workspace, id, actor)
	return view, r.note(err, Op{Kind: OpRevokeDestination, Workspace: workspace, ID: id, Actor: &actor})
}

func (r *Registry) Verify(a Admission, p Push) error {
	defer r.leave()
	if !r.begin() {
		return ErrJournal
	}
	err := r.doVerify(a, p)
	digest := pushDigest(p)
	return r.note(err, Op{Kind: OpAccepted, Workspace: a.Workspace, ID: a.Connection, EventIDs: append([]string(nil), p.EventIDs...), Digest: &digest, Signed: p.Signed.UTC().Round(0)})
}

func (r *Registry) accepted(op Op) error {
	if op.Digest == nil || len(op.EventIDs) == 0 {
		return ErrInvalid
	}
	_, c, err := r.find(op.Workspace, op.ID)
	if err != nil {
		return err
	}
	for _, id := range op.EventIDs {
		if !validID(id) {
			return ErrInvalid
		}
		c.seen[id] = seen{digest: *op.Digest, expires: op.Signed.Add(r.limits.Skew)}
	}
	return nil
}

func (r *Registry) apply(op Op) error {
	actor := Actor{}
	if op.Actor != nil {
		actor = *op.Actor
	}
	var err error
	switch op.Kind {
	case OpProposeConnection:
		if op.Connection == nil {
			return ErrInvalid
		}
		_, err = r.doProposeConnection(op.Workspace, *op.Connection, actor)
	case OpApproveConnection:
		_, err = r.doApproveConnection(op.Workspace, op.ID, op.Proposal, actor)
	case OpRevokeConnection:
		_, err = r.doRevokeConnection(op.Workspace, op.ID, actor)
	case OpWithdrawConnection:
		_, err = r.doWithdrawConnection(op.Workspace, op.ID, actor)
	case OpAddKey:
		if op.Key == nil {
			return ErrInvalid
		}
		_, err = r.doAddKey(op.Workspace, op.ID, *op.Key, actor)
	case OpApproveKey:
		_, err = r.doApproveKey(op.Workspace, op.ID, op.Version, actor)
	case OpRetireKey:
		_, err = r.doRetireKey(op.Workspace, op.ID, op.Version, actor)
	case OpProposeDestination:
		if op.Destination == nil {
			return ErrInvalid
		}
		_, err = r.doProposeDestination(op.Workspace, *op.Destination, actor)
	case OpApproveDestination:
		_, err = r.doApproveDestination(op.Workspace, op.ID, actor)
	case OpRevokeDestination:
		_, err = r.doRevokeDestination(op.Workspace, op.ID, actor)
	case OpAccepted:
		err = r.accepted(op)
	default:
		err = ErrInvalid
	}
	return err
}

func sameLimits(a, b Limits) bool {
	left, _ := json.Marshal(a)
	right, _ := json.Marshal(b)
	return string(left) == string(right)
}

func (r *Registry) Restore(ops []Op, recorder Recorder) error {
	if r == nil {
		return ErrInvalid
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failed || r.recorder != nil || len(r.workspaces) > 0 || len(r.owners) > 0 {
		return ErrConflict
	}
	current := r.limits
	var recorded *Limits
	r.replaying = true
	halt := func(format string, args ...any) error {
		r.failed, r.replaying = true, false
		return fmt.Errorf("%w: "+format, append([]any{ErrJournal}, args...)...)
	}
	for index, op := range ops {
		if op.At.IsZero() || op.At.Before(r.replayAt) {
			return halt("record %d goes back in time", index+1)
		}
		r.replayAt = op.At
		if op.At.After(r.now) {
			r.now = op.At
		}
		if op.Kind == OpSettings {
			if op.Limits == nil || !op.Limits.valid() {
				return halt("record %d holds limits that are not valid", index+1)
			}
			r.limits, recorded = *op.Limits, op.Limits
			continue
		}
		if err := r.apply(op); err != nil {
			return halt("record %d (%s) does not replay: %v", index+1, op.Kind, err)
		}
	}
	r.limits, r.replaying, r.recorder = current, false, recorder
	if recorder == nil || recorded != nil && sameLimits(*recorded, current) {
		return nil
	}
	if now := r.clock().UTC().Round(0); now.After(r.now) {
		r.now = now
	}
	if recorder.Record(Op{Kind: OpSettings, At: r.now, Limits: &current}) != nil {
		r.failed = true
		return ErrJournal
	}
	return nil
}

func (r *Registry) Active(workspace string) bool {
	r.enter()
	defer r.leave()
	held := r.workspaces[workspace]
	if r.failed || held == nil {
		return false
	}
	for _, c := range held.connections {
		if c.state == StateActive {
			return true
		}
	}
	return false
}

func pushDigest(p Push) [32]byte { return sha256.Sum256(p.Body) }

func (r *Registry) PendingProposers(workspace string) []string {
	r.enter()
	defer r.leave()
	held := r.workspaces[workspace]
	found := []string{}
	if held == nil {
		return found
	}
	for _, c := range held.connections {
		if c.pending != nil {
			found = append(found, c.proposer)
		}
		for _, k := range c.keys {
			if k.view.State == StateProposed {
				found = append(found, k.view.Proposer)
			}
		}
	}
	sort.Strings(found)
	return found
}
