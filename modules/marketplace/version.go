package marketplace

import "time"

type TransactionVersion struct {
	Transaction  string
	Number       int
	First        string
	Channel      string
	Collector    string
	Participants Participants
	Subscription string
	Order        string
	TermEnd      string
	Region       string
	Contract     string
	Support      string
	Evidence     string
}

type VersionState struct {
	Version    TransactionVersion
	State      string
	Author     string
	Approver   string
	Digest     string
	WrittenAt  time.Time
	ApprovedAt time.Time
}

type VoidState struct {
	Transaction string
	Reason      string
	Evidence    string
	State       string
	Author      string
	Approver    string
	WrittenAt   time.Time
	ApprovedAt  time.Time
}

type storedVersion struct {
	v          TransactionVersion
	state      string
	author     string
	approver   string
	digest     string
	writtenAt  time.Time
	approvedAt time.Time
}

type storedVoid struct {
	reason     string
	evidence   string
	state      string
	author     string
	approver   string
	writtenAt  time.Time
	approvedAt time.Time
}

var supports = map[string]bool{SupportIncluded: true, SupportNotIncluded: true, SupportUnknown: true}

var voidReasons = map[string]bool{VoidReasonWrongIdentity: true, VoidReasonWithdrawn: true}

func firstVersion(t Transaction, now time.Time) *storedVersion {
	v := TransactionVersion{Transaction: t.ID, Number: 1, First: t.Term.Start, Channel: t.Channel, Collector: t.Collector, Participants: t.Participants,
		Subscription: t.References.Subscription, Order: t.References.Order, TermEnd: t.Term.End, Support: SupportUnknown}
	return &storedVersion{v: v, state: VersionApproved, writtenAt: now, approvedAt: now}
}

func applyVersion(t Transaction, v TransactionVersion) Transaction {
	t.Channel, t.Collector, t.Participants = v.Channel, v.Collector, v.Participants
	t.References.Subscription, t.References.Order, t.Term.End = v.Subscription, v.Order, v.TermEnd
	return t
}

func (st *stored) inForce(month string) *storedVersion {
	var found *storedVersion
	for _, v := range st.versions {
		if v.state == VersionApproved && v.v.First <= month {
			found = v
		}
	}
	return found
}

func (st *stored) voided() bool { return st.void != nil && st.void.state == VoidApproved }

func viewVersion(v *storedVersion) VersionState {
	return VersionState{Version: v.v, State: v.state, Author: v.author, Approver: v.approver, Digest: v.digest, WrittenAt: v.writtenAt, ApprovedAt: v.approvedAt}
}

func viewVoid(id string, v *storedVoid) VoidState {
	return VoidState{Transaction: id, Reason: v.reason, Evidence: v.evidence, State: v.state, Author: v.author, Approver: v.approver, WrittenAt: v.writtenAt, ApprovedAt: v.approvedAt}
}

func versionForm(v TransactionVersion) bool {
	return validID(v.Transaction) && v.Number >= 2 && v.Number <= 1000 && validMonth(v.First) && v.First <= v.TermEnd &&
		optionalID(v.Region) && optionalID(v.Contract) && supports[v.Support] && validDigest(v.Evidence)
}

func (r *Registry) ProposeVersion(workspace string, v TransactionVersion, author string) (VersionState, error) {
	if !validID(workspace) || !validID(author) || !versionForm(v) {
		return VersionState{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	st, err := r.find(workspace, v.Transaction)
	if err != nil {
		return VersionState{}, err
	}
	if !transactionForm(applyVersion(st.t, v)) {
		return VersionState{}, ErrInvalid
	}
	if v.Number <= len(st.versions) {
		existing := st.versions[v.Number-1]
		if existing.v != v || existing.author != author {
			return VersionState{}, ErrConflict
		}
		return viewVersion(existing), nil
	}
	if st.voided() {
		return VersionState{}, ErrRejected
	}
	latest := st.inForce("9999-12")
	if v.Number != len(st.versions)+1 || st.versions[len(st.versions)-1].state == VersionPending ||
		v.First < latest.v.First || v.First > latest.v.TermEnd {
		return VersionState{}, ErrRejected
	}
	if len(st.versions) >= r.limits.Revisions {
		return VersionState{}, ErrLimit
	}
	stored := &storedVersion{v: v, state: VersionPending, author: author, writtenAt: now, digest: versionDigest(workspace, v, author)}
	st.versions = append(st.versions, stored)
	return viewVersion(stored), nil
}

func (r *Registry) pendingVersion(workspace, id string, number int, actor string) (*stored, *storedVersion, error) {
	if !validID(workspace) || !validID(id) || !validID(actor) || number < 2 || number > 1000 {
		return nil, nil, ErrInvalid
	}
	st, err := r.find(workspace, id)
	if err != nil {
		return nil, nil, err
	}
	if number > len(st.versions) {
		return nil, nil, ErrNotFound
	}
	return st, st.versions[number-1], nil
}

func (r *Registry) ApproveVersion(workspace, id string, number int, approver string) (VersionState, error) {
	now := r.enter()
	defer r.leave()
	st, v, err := r.pendingVersion(workspace, id, number, approver)
	if err != nil {
		return VersionState{}, err
	}
	switch {
	case v.state == VersionApproved && v.approver == approver:
		return viewVersion(v), nil
	case v.state == VersionApproved:
		return VersionState{}, ErrConflict
	case v.state != VersionPending || approver == v.author || st.voided():
		return VersionState{}, ErrRejected
	}
	v.state, v.approver, v.approvedAt = VersionApproved, approver, now
	return viewVersion(v), nil
}

func (r *Registry) WithdrawVersion(workspace, id string, number int, author string) (VersionState, error) {
	r.enter()
	defer r.leave()
	_, v, err := r.pendingVersion(workspace, id, number, author)
	if err != nil {
		return VersionState{}, err
	}
	if v.state == VersionWithdrawn && v.author == author {
		return viewVersion(v), nil
	}
	if v.state != VersionPending || v.author != author {
		return VersionState{}, ErrRejected
	}
	v.state = VersionWithdrawn
	return viewVersion(v), nil
}

func (r *Registry) Versions(workspace, id string) ([]VersionState, error) {
	if !validID(workspace) || !validID(id) {
		return nil, ErrInvalid
	}
	r.enter()
	defer r.leave()
	st, err := r.find(workspace, id)
	if err != nil {
		return nil, err
	}
	out := make([]VersionState, 0, len(st.versions))
	for _, v := range st.versions {
		out = append(out, viewVersion(v))
	}
	return out, nil
}

func (r *Registry) VoidTransaction(workspace, id, reason, evidence, author string) (VoidState, error) {
	if !validID(workspace) || !validID(id) || !validID(author) || !voidReasons[reason] || !validDigest(evidence) {
		return VoidState{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	st, err := r.find(workspace, id)
	if err != nil {
		return VoidState{}, err
	}
	if st.void != nil && st.void.state != VoidWithdrawn {
		if st.void.reason != reason || st.void.evidence != evidence || st.void.author != author {
			return VoidState{}, ErrConflict
		}
		return viewVoid(id, st.void), nil
	}
	st.void = &storedVoid{reason: reason, evidence: evidence, state: VoidPending, author: author, writtenAt: now}
	return viewVoid(id, st.void), nil
}

func (r *Registry) ApproveVoid(workspace, id, approver string) (VoidState, error) {
	if !validID(workspace) || !validID(id) || !validID(approver) {
		return VoidState{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	st, err := r.find(workspace, id)
	if err != nil {
		return VoidState{}, err
	}
	if st.void == nil || st.void.state == VoidWithdrawn {
		return VoidState{}, ErrNotFound
	}
	switch {
	case st.void.state == VoidApproved && st.void.approver == approver:
		return viewVoid(id, st.void), nil
	case st.void.state == VoidApproved:
		return VoidState{}, ErrConflict
	case approver == st.void.author:
		return VoidState{}, ErrRejected
	}
	st.void.state, st.void.approver, st.void.approvedAt = VoidApproved, approver, now
	return viewVoid(id, st.void), nil
}

func (r *Registry) WithdrawVoid(workspace, id, author string) (VoidState, error) {
	if !validID(workspace) || !validID(id) || !validID(author) {
		return VoidState{}, ErrInvalid
	}
	r.enter()
	defer r.leave()
	st, err := r.find(workspace, id)
	if err != nil {
		return VoidState{}, err
	}
	if st.void == nil {
		return VoidState{}, ErrNotFound
	}
	if st.void.state == VoidWithdrawn && st.void.author == author {
		return viewVoid(id, st.void), nil
	}
	if st.void.state != VoidPending || st.void.author != author {
		return VoidState{}, ErrRejected
	}
	st.void.state = VoidWithdrawn
	return viewVoid(id, st.void), nil
}

func (r *Registry) Void(workspace, id string) (VoidState, error) {
	if !validID(workspace) || !validID(id) {
		return VoidState{}, ErrInvalid
	}
	r.enter()
	defer r.leave()
	st, err := r.find(workspace, id)
	if err != nil {
		return VoidState{}, err
	}
	if st.void == nil {
		return VoidState{}, ErrNotFound
	}
	return viewVoid(id, st.void), nil
}
