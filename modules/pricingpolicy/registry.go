package pricingpolicy

import (
	"reflect"
	"sort"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

func nilPort(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	}
	return false
}

func New(limit int, authority Authority, targets Targets, clock func() time.Time) (*Registry, error) {
	if limit < 1 || limit > 1000 || nilPort(authority) || nilPort(targets) || clock == nil {
		return nil, ErrInvalid
	}
	return &Registry{limit: limit, authority: authority, targets: targets, clock: clock, records: make(map[[2]string]Record)}, nil
}
func (r *Registry) UseFormulas(formulas Formulas) error {
	if nilPort(formulas) {
		return ErrInvalid
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.formulas != nil {
		return ErrConflict
	}
	r.formulas = formulas
	return nil
}
func (r *Registry) now() (time.Time, error) {
	at := r.clock()
	if r.replaying {
		at = r.replayAt
	}
	if !instant(at) || !r.last.IsZero() && at.Before(r.last) {
		return time.Time{}, ErrRejected
	}
	r.last = at.UTC()
	return r.last, nil
}
func (r *Registry) current(p Proposal) error {
	if r.replaying {
		return nil
	}
	target, err := r.targets.Current(p.Spec.Scope, p.Spec.From, p.Spec.To)
	if err != nil {
		return err
	}
	if !validTarget(target) || target != p.Target || target.Currency != p.Spec.Policy.Currency || target.Path != p.Spec.Policy.Path {
		return ErrConflict
	}
	return nil
}
func (r *Registry) Propose(id, actor, reason string, spec Spec) (Record, error) {
	if !validID(id) || !validID(actor) || !validReason(reason) || !form(spec) {
		return Record{}, ErrInvalid
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.closed(); err != nil {
		return Record{}, err
	}
	if err := r.allowed(spec.Scope, actor, ProposeAction); err != nil {
		return Record{}, err
	}
	target, err := r.target(spec.Scope, spec.From, spec.To)
	if err != nil {
		return Record{}, err
	}
	if !validTarget(target) || target.Currency != spec.Policy.Currency || target.Path != spec.Policy.Path {
		return Record{}, ErrConflict
	}
	record := clone(Record{Proposal: Proposal{Schema: Schema, Algorithm: rating.Algorithm, ID: id, Proposer: actor, Rationale: reason, Spec: spec, Target: target}, State: Pending})
	record.Digest, err = digest(record.Proposal)
	if err != nil {
		return Record{}, err
	}
	if err = r.compiled(record.Proposal.Spec); err != nil {
		return Record{}, err
	}
	at, err := r.now()
	if err != nil {
		return Record{}, err
	}
	key := [2]string{spec.Scope.Workspace, id}
	if prior, ok := r.records[key]; ok {
		if prior.Digest != record.Digest {
			return Record{}, ErrConflict
		}
		return clone(prior), nil
	}
	if len(r.records) >= r.limit {
		return Record{}, ErrLimit
	}
	for _, prior := range r.records {
		old := prior.Proposal.Spec
		if old.Scope.Workspace == spec.Scope.Workspace && old.Policy.ID == spec.Policy.ID && old.Policy.Version == spec.Policy.Version &&
			(!reflect.DeepEqual(old.Policy, record.Proposal.Spec.Policy) || old.Profile != spec.Profile || old.Limits != spec.Limits) {
			return Record{}, ErrConflict
		}
	}
	if err = r.note(Op{Kind: OpPropose, At: at, Workspace: spec.Scope.Workspace, Actor: actor, ID: id, Reason: reason, Spec: &spec, Target: &target, Digest: record.Digest}); err != nil {
		return Record{}, err
	}
	record.ProposedAt = at
	r.records[key] = record
	return clone(record), nil
}
func (r *Registry) Approve(workspace, id, want, actor, reason string) (Record, error) {
	if !validID(workspace) || !validID(id) || !validDigest(want) || !validID(actor) || !validReason(reason) {
		return Record{}, ErrInvalid
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.closed(); err != nil {
		return Record{}, err
	}
	key := [2]string{workspace, id}
	record, ok := r.records[key]
	if !ok {
		return Record{}, ErrNotFound
	}
	p := record.Proposal
	if actor == p.Proposer {
		return Record{}, ErrRejected
	}
	if err := r.allowed(p.Spec.Scope, actor, ApproveAction); err != nil {
		return Record{}, err
	}
	if err := r.allowed(p.Spec.Scope, p.Proposer, ProposeAction); err != nil {
		return Record{}, err
	}
	if record.Digest != want {
		return Record{}, ErrConflict
	}
	if priced(p) {
		if err := r.current(p); err != nil {
			return Record{}, err
		}
	}
	if p.Kind != KindBinding {
		if err := r.compiled(p.Spec); err != nil {
			return Record{}, err
		}
	}
	at, err := r.now()
	if err != nil {
		return Record{}, err
	}
	if record.State == Approved {
		if record.Approval.Actor != actor || record.Approval.Rationale != reason {
			return Record{}, ErrConflict
		}
		return clone(record), nil
	}
	if record.State != Pending {
		return Record{}, ErrRejected
	}
	var prior *Record
	if versioned(p) {
		if prior, err = r.approveVersion(record, at); err != nil {
			return Record{}, err
		}
	}
	if priced(p) && r.clashes(record, prior) {
		return Record{}, ErrConflict
	}
	op := Op{Kind: OpApprove, At: at, Workspace: workspace, Actor: actor, ID: id, Reason: reason, Digest: want}
	if prior != nil {
		op.Predecessor, op.Until, op.SupersededBy = &Ref{ID: prior.Proposal.ID, Number: prior.Proposal.Number, Digest: prior.Digest}, p.Spec.From, &Ref{ID: p.ID, Number: p.Number, Digest: record.Digest}
	}
	if err = r.note(op); err != nil {
		return Record{}, err
	}
	record.State = Approved
	record.Approval = &Decision{Actor: actor, Rationale: reason, At: at}
	r.records[key] = record
	if prior != nil {
		prior.State, prior.Until, prior.SupersededBy = Superseded, op.Until, op.SupersededBy
		r.records[[2]string{prior.Proposal.Spec.Scope.Workspace, prior.Proposal.ID}] = *prior
	}
	return clone(record), nil
}
func (r *Registry) Revoke(workspace, id, want, actor, reason string) (Record, error) {
	if !validID(workspace) || !validID(id) || !validDigest(want) || !validID(actor) || !validReason(reason) {
		return Record{}, ErrInvalid
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.closed(); err != nil {
		return Record{}, err
	}
	key := [2]string{workspace, id}
	record, ok := r.records[key]
	if !ok {
		return Record{}, ErrNotFound
	}
	if err := r.allowed(record.Proposal.Spec.Scope, actor, RevokeAction); err != nil {
		return Record{}, err
	}
	if record.Digest != want {
		return Record{}, ErrConflict
	}
	at, err := r.now()
	if err != nil {
		return Record{}, err
	}
	if record.State == Revoked {
		if record.Revocation.Actor != actor || record.Revocation.Rationale != reason {
			return Record{}, ErrConflict
		}
		return clone(record), nil
	}
	if record.State != Approved && record.State != Superseded {
		return Record{}, ErrRejected
	}
	if err = r.note(Op{Kind: OpRevoke, At: at, Workspace: workspace, Actor: actor, ID: id, Reason: reason, Digest: want}); err != nil {
		return Record{}, err
	}
	record.State = Revoked
	record.Revocation = &Decision{Actor: actor, Rationale: reason, At: at}
	r.records[key] = record
	return clone(record), nil
}
func (r *Registry) Record(workspace, id string) (Record, error) {
	if !validID(workspace) || !validID(id) {
		return Record{}, ErrInvalid
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	record, ok := r.records[[2]string{workspace, id}]
	if !ok {
		return Record{}, ErrNotFound
	}
	return clone(record), nil
}

func (r *Registry) Records(workspace string) ([]Record, error) {
	if !validID(workspace) {
		return nil, ErrInvalid
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []Record{}
	for key, record := range r.records {
		if key[0] == workspace {
			out = append(out, clone(record))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Proposal.ID < out[j].Proposal.ID })
	return out, nil
}
func (r *Registry) Resolve(scope Scope, id, want, actor string, from, to time.Time) (Record, error) {
	if !validScope(scope) || !validID(id) || !validDigest(want) || !validID(actor) || !interval(from, to) {
		return Record{}, ErrInvalid
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.authority.Check(scope, actor, UseAction); err != nil {
		return Record{}, err
	}
	return r.evidenceLocked(scope, id, want, from, to)
}
