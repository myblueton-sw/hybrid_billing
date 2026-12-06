package marketplace

import "time"

type DismissalState struct {
	Transaction string
	Month       string
	Hold        string
	Number      int
	Statement   int
	Evidence    string
	State       string
	Author      string
	Approver    string
	Digest      string
	WrittenAt   time.Time
	ApprovedAt  time.Time
}

type dismissalKey struct{ month, hold string }

type storedDismissal struct {
	number     int
	statement  int
	evidence   string
	state      string
	author     string
	approver   string
	digest     string
	writtenAt  time.Time
	approvedAt time.Time
}

var dismissible = map[string]bool{HoldUsageOverlapUnverified: true}

func viewDismissal(id string, key dismissalKey, d *storedDismissal) DismissalState {
	return DismissalState{Transaction: id, Month: key.month, Hold: key.hold, Number: d.number, Statement: d.statement, Evidence: d.evidence, State: d.state, Author: d.author, Approver: d.approver,
		Digest: d.digest, WrittenAt: d.writtenAt, ApprovedAt: d.approvedAt}
}

func (r *Registry) dismissalTarget(workspace, id, month, hold, actor string) (*stored, dismissalKey, error) {
	if !validID(workspace) || !validID(id) || !validMonth(month) || !dismissible[hold] || !validID(actor) {
		return nil, dismissalKey{}, ErrInvalid
	}
	st, err := r.find(workspace, id)
	if err != nil {
		return nil, dismissalKey{}, err
	}
	return st, dismissalKey{month, hold}, nil
}

func sealedHighest(st *stored, month string) int {
	s := st.statements[month]
	if s == nil || currentOf(s).State != CurrentSealed {
		return 0
	}
	return s.highest().number
}

func latest(st *stored, key dismissalKey) *storedDismissal {
	history := st.dismissals[key]
	if len(history) == 0 {
		return nil
	}
	return history[len(history)-1]
}

func (r *Registry) DismissFinding(workspace, id, month, hold, evidence, author string) (DismissalState, error) {
	if !validDigest(evidence) {
		return DismissalState{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	st, key, err := r.dismissalTarget(workspace, id, month, hold, author)
	if err != nil {
		return DismissalState{}, err
	}
	judged := sealedHighest(st, month)
	if d := latest(st, key); d != nil && d.state != DismissalWithdrawn && d.statement == judged {
		if d.evidence != evidence || d.author != author {
			return DismissalState{}, ErrConflict
		}
		return viewDismissal(id, key, d), nil
	}
	if st.voided() || judged == 0 {
		return DismissalState{}, ErrRejected
	}
	if len(st.dismissals[key]) >= r.limits.Revisions {
		return DismissalState{}, ErrLimit
	}
	if st.dismissals == nil {
		st.dismissals = map[dismissalKey][]*storedDismissal{}
	}
	d := &storedDismissal{number: len(st.dismissals[key]) + 1, statement: judged, evidence: evidence, state: DismissalPending, author: author, writtenAt: now}
	d.digest = dismissalDigest(workspace, id, key, d)
	st.dismissals[key] = append(st.dismissals[key], d)
	return viewDismissal(id, key, d), nil
}

func (r *Registry) ApproveDismissal(workspace, id, month, hold, digest, approver string) (DismissalState, error) {
	if !validDigest(digest) {
		return DismissalState{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	st, key, err := r.dismissalTarget(workspace, id, month, hold, approver)
	if err != nil {
		return DismissalState{}, err
	}
	d := latest(st, key)
	switch {
	case d == nil:
		return DismissalState{}, ErrNotFound
	case d.digest != digest:
		return DismissalState{}, ErrConflict
	case d.state == DismissalApproved && d.approver == approver:
		return viewDismissal(id, key, d), nil
	case d.state == DismissalApproved:
		return DismissalState{}, ErrConflict
	case d.state == DismissalWithdrawn || approver == d.author || st.voided() || d.statement != sealedHighest(st, month):
		return DismissalState{}, ErrRejected
	}
	d.state, d.approver, d.approvedAt = DismissalApproved, approver, now
	return viewDismissal(id, key, d), nil
}

func (r *Registry) WithdrawDismissal(workspace, id, month, hold, author string) (DismissalState, error) {
	r.enter()
	defer r.leave()
	st, key, err := r.dismissalTarget(workspace, id, month, hold, author)
	if err != nil {
		return DismissalState{}, err
	}
	d := latest(st, key)
	switch {
	case d == nil:
		return DismissalState{}, ErrNotFound
	case d.author != author || d.state == DismissalApproved:
		return DismissalState{}, ErrRejected
	}
	d.state = DismissalWithdrawn
	return viewDismissal(id, key, d), nil
}

func (r *Registry) Dismissal(workspace, id, month, hold string) (DismissalState, error) {
	if !validID(workspace) || !validID(id) || !validMonth(month) || !dismissible[hold] {
		return DismissalState{}, ErrInvalid
	}
	r.enter()
	defer r.leave()
	st, err := r.find(workspace, id)
	if err != nil {
		return DismissalState{}, err
	}
	d := latest(st, dismissalKey{month, hold})
	if d == nil {
		return DismissalState{}, ErrNotFound
	}
	return viewDismissal(id, dismissalKey{month, hold}, d), nil
}

func dismissalDigest(workspace, id string, key dismissalKey, d *storedDismissal) string {
	p := newPrinter(dismissalLabel)
	p.fields(workspace, id, key.month, key.hold)
	p.number(d.number)
	p.number(d.statement)
	p.fields(d.evidence, d.author)
	return p.hex()
}

func (r *Registry) DismissalApplies(workspace, id, month, hold string) (bool, error) {
	if !validID(workspace) || !validID(id) || !validMonth(month) || !dismissible[hold] {
		return false, ErrInvalid
	}
	r.enter()
	defer r.leave()
	st, err := r.find(workspace, id)
	if err != nil {
		return false, err
	}
	d := latest(st, dismissalKey{month, hold})
	return d != nil && d.state == DismissalApproved && d.statement == sealedHighest(st, month), nil
}
