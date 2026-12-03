package reconcile

import (
	"errors"
	"slices"
	"time"
)

const (
	ProfileName                     = "reconcile-profile-v1"
	SameIssuerAccountPeriodCurrency = "same_issuer_account_period_currency"
	ApprovedPriceCountedQuantity    = "approved_price_and_counted_quantity"
	ScopeUndetermined               = "scope_undetermined"
	maxProfileVersions              = 1000
)

var ErrScopeUndetermined = errors.New("scope_undetermined: the reconciliation profile cannot scope this run")

var bases = []Basis{ProviderDocument, IndependentPrice, InternalCost}

func (b Basis) known() bool { return slices.Contains(bases, b) }

type Profile struct {
	Name           string  `json:"name,omitempty"`
	ScopeRule      string  `json:"scope_rule,omitempty"`
	Bases          []Basis `json:"bases,omitempty"`
	SplitDocuments bool    `json:"split_documents,omitempty"`
	PriceEvidence  string  `json:"price_evidence,omitempty"`
	Provisional    bool    `json:"provisional,omitempty"`
}

func DefaultProfile() Profile {
	return Profile{Name: ProfileName, ScopeRule: SameIssuerAccountPeriodCurrency, Bases: append([]Basis(nil), bases...), PriceEvidence: ApprovedPriceCountedQuantity, Provisional: true}
}

func (p Profile) canonical() (Profile, bool) {
	if p.Name != ProfileName || p.ScopeRule != SameIssuerAccountPeriodCurrency || p.SplitDocuments || p.PriceEvidence != ApprovedPriceCountedQuantity || len(p.Bases) == 0 {
		return Profile{}, false
	}
	seen := map[Basis]bool{}
	for _, basis := range p.Bases {
		if seen[basis] || !basis.known() {
			return Profile{}, false
		}
		seen[basis] = true
	}
	made := p
	made.Bases = nil
	for _, basis := range bases {
		if seen[basis] {
			made.Bases = append(made.Bases, basis)
		}
	}
	return made, true
}

func (p Profile) same(other Profile) bool {
	return p.Name == other.Name && p.ScopeRule == other.ScopeRule && slices.Equal(p.Bases, other.Bases) && p.SplitDocuments == other.SplitDocuments &&
		p.PriceEvidence == other.PriceEvidence && p.Provisional == other.Provisional
}

func statedBases(stated []Basis) ([]Basis, bool) {
	made := DefaultProfile()
	made.Bases = stated
	held, formed := made.canonical()
	return held.Bases, formed
}

func (p Profile) accepts(basis Basis) bool { return slices.Contains(p.Bases, basis) }

type ProfileState string

const (
	ProfileProposed ProfileState = "proposed"
	ProfileActive   ProfileState = "active"
	ProfileReplaced ProfileState = "replaced"
	ProfileClosed   ProfileState = "closed"
)

type ProfileView struct {
	Version   int
	Profile   Profile
	State     ProfileState
	Installed bool
	Proposer  string
	Approver  string
	Proposed  time.Time
	Decided   time.Time
}

type version struct {
	number    int
	profile   Profile
	installed bool
	proposer  string
	approver  string
	proposed  time.Time
	decided   time.Time
}

func (r *Registry) viewOf(held *version) ProfileView {
	state := ProfileReplaced
	switch {
	case held == r.pending:
		state = ProfileProposed
	case held.number == len(r.versions):
		state = ProfileActive
	}
	made := held.profile
	made.Bases = append([]Basis(nil), held.profile.Bases...)
	return ProfileView{Version: held.number, Profile: made, State: state, Installed: held.installed, Proposer: held.proposer, Approver: held.approver, Proposed: held.proposed, Decided: held.decided}
}

func (r *Registry) activeLocked() *version {
	if len(r.versions) == 0 {
		return nil
	}
	return r.versions[len(r.versions)-1]
}

func (r *Registry) scoped(basis Basis) (int, error) {
	active := r.activeLocked()
	if active == nil || !active.profile.accepts(basis) {
		return 0, ErrScopeUndetermined
	}
	return active.number, nil
}

func (r *Registry) InstallProfile(stated Profile) (ProfileView, error) {
	at, err := r.tick()
	if err != nil {
		return ProfileView{}, err
	}
	made, formed := stated.canonical()
	if !formed {
		return ProfileView{}, ErrInvalid
	}
	r.pmu.Lock()
	defer r.pmu.Unlock()
	if len(r.versions) > 0 {
		if first := r.versions[0]; first.installed && first.profile.same(made) {
			return r.viewOf(first), nil
		}
		return ProfileView{}, ErrConflict
	}
	held := &version{number: 1, profile: made, installed: true, proposed: at, decided: at}
	r.versions = append(r.versions, held)
	if err := r.note(Op{Kind: OpProfileInstall, At: at, Version: 1, Profile: &made}); err != nil {
		return ProfileView{}, err
	}
	return r.viewOf(held), nil
}

func (r *Registry) ProposeProfile(base int, stated Profile, proposer string) (ProfileView, error) {
	at, err := r.tick()
	if err != nil {
		return ProfileView{}, err
	}
	made, formed := stated.canonical()
	if !formed || base < 1 || !validID(proposer) {
		return ProfileView{}, ErrInvalid
	}
	r.pmu.Lock()
	defer r.pmu.Unlock()
	if len(r.versions) == 0 {
		return ProfileView{}, ErrScopeUndetermined
	}
	if pending := r.pending; pending != nil {
		if pending.number == base+1 && pending.proposer == proposer && pending.profile.same(made) {
			return r.viewOf(pending), nil
		}
		return ProfileView{}, ErrConflict
	}
	if base != len(r.versions) {
		return ProfileView{}, ErrConflict
	}
	if r.versions[base-1].profile.same(made) {
		return ProfileView{}, ErrRejected
	}
	if len(r.versions) >= maxProfileVersions {
		return ProfileView{}, ErrLimit
	}
	r.pending = &version{number: base + 1, profile: made, proposer: proposer, proposed: at}
	if err := r.note(Op{Kind: OpProfilePropose, At: at, Version: base + 1, Profile: &made, Actor: proposer}); err != nil {
		return ProfileView{}, err
	}
	return r.viewOf(r.pending), nil
}

func (r *Registry) ApproveProfile(number int, stated []Basis, approver string, entitled func(actor string) bool) (ProfileView, error) {
	at, err := r.tick()
	if err != nil {
		return ProfileView{}, err
	}
	stated, formed := statedBases(stated)
	if number < 2 || !formed || !validID(approver) || entitled == nil {
		return ProfileView{}, ErrInvalid
	}
	r.pmu.RLock()
	pending := r.pending
	var decided *version
	if number <= len(r.versions) {
		decided = r.versions[number-1]
	}
	var repeat ProfileView
	if decided != nil {
		repeat = r.viewOf(decided)
	}
	r.pmu.RUnlock()
	switch {
	case pending != nil && pending.number == number && slices.Equal(pending.profile.Bases, stated):
	case pending != nil && pending.number == number:
		return ProfileView{}, ErrConflict
	case decided != nil && decided.approver == approver && slices.Equal(decided.profile.Bases, stated):
		return repeat, nil
	case decided != nil:
		return ProfileView{}, ErrConflict
	default:
		return ProfileView{}, ErrNotFound
	}
	if pending.proposer == approver || !entitled(pending.proposer) || !entitled(approver) {
		return ProfileView{}, ErrRejected
	}
	r.pmu.Lock()
	defer r.pmu.Unlock()
	if r.pending != pending || !slices.Equal(pending.profile.Bases, stated) {
		return ProfileView{}, ErrConflict
	}
	held := &version{number: number, profile: pending.profile, proposer: pending.proposer, approver: approver, proposed: pending.proposed, decided: at}
	r.versions = append(r.versions, held)
	r.pending = nil
	approved := held.profile
	if err := r.note(Op{Kind: OpProfileApprove, At: at, Version: number, Profile: &approved, Actor: approver}); err != nil {
		return ProfileView{}, err
	}
	return r.viewOf(held), nil
}

func (r *Registry) WithdrawProfile(number int, stated []Basis, proposer string) error {
	at, err := r.tick()
	if err != nil {
		return err
	}
	stated, formed := statedBases(stated)
	if number < 2 || !formed || !validID(proposer) {
		return ErrInvalid
	}
	r.pmu.Lock()
	defer r.pmu.Unlock()
	pending := r.pending
	switch {
	case pending == nil:
		return ErrNotFound
	case pending.number != number || !slices.Equal(pending.profile.Bases, stated):
		return ErrConflict
	case pending.proposer != proposer:
		return ErrRejected
	}
	r.pending = nil
	withdrawn := pending.profile
	return r.note(Op{Kind: OpProfileWithdraw, At: at, Version: number, Profile: &withdrawn, Actor: proposer})
}

func (r *Registry) CloseProfile(number int, trigger string, entitled func(actor string) bool) (ProfileView, error) {
	at, err := r.tick()
	if err != nil {
		return ProfileView{}, err
	}
	if number < 2 || !validID(trigger) || entitled == nil {
		return ProfileView{}, ErrInvalid
	}
	r.pmu.Lock()
	defer r.pmu.Unlock()
	pending := r.pending
	switch {
	case pending == nil:
		return ProfileView{}, ErrNotFound
	case pending.number != number:
		return ProfileView{}, ErrConflict
	case entitled(pending.proposer):
		return ProfileView{}, ErrRejected
	}
	closed := r.viewOf(pending)
	closed.State, closed.Approver, closed.Decided = ProfileClosed, "", at
	r.pending = nil
	if err := r.note(Op{Kind: OpProfileClose, At: at, Version: number, Actor: trigger, Reason: RequesterLostRight}); err != nil {
		return ProfileView{}, err
	}
	return closed, nil
}

func (r *Registry) ActiveProfile() (ProfileView, error) {
	if _, err := r.tick(); err != nil {
		return ProfileView{}, err
	}
	r.pmu.RLock()
	defer r.pmu.RUnlock()
	active := r.activeLocked()
	if active == nil {
		return ProfileView{}, ErrScopeUndetermined
	}
	return r.viewOf(active), nil
}

func (r *Registry) ProfileVersion(number int) (ProfileView, error) {
	if _, err := r.tick(); err != nil {
		return ProfileView{}, err
	}
	if number < 1 {
		return ProfileView{}, ErrInvalid
	}
	r.pmu.RLock()
	defer r.pmu.RUnlock()
	switch {
	case number <= len(r.versions):
		return r.viewOf(r.versions[number-1]), nil
	case r.pending != nil && r.pending.number == number:
		return r.viewOf(r.pending), nil
	}
	return ProfileView{}, ErrNotFound
}

func (r *Registry) PendingProfile() (ProfileView, error) {
	if _, err := r.tick(); err != nil {
		return ProfileView{}, err
	}
	r.pmu.RLock()
	defer r.pmu.RUnlock()
	if r.pending == nil {
		return ProfileView{}, ErrNotFound
	}
	return r.viewOf(r.pending), nil
}
