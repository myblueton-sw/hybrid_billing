package connectors

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/trust"
)

const (
	maxBindings = 1000
	maxScopes   = 1000
)

type Member struct {
	Scope string
	From  time.Time
	To    time.Time
}

type Binding struct {
	Connection      string
	TrustConnection string
	Provider        string
	Mode            Mode
	Profile         string
	Condition       Condition
	SourceAccount   string
	AccountRole     string
	Credential      string
	Scopes          []string
	Members         []Member
	From            time.Time
	To              time.Time
}

type BindingView struct {
	Binding   Binding
	Hash      string
	Bound     time.Time
	Retired   bool
	RetiredAt time.Time
}

type Validation struct {
	Hash     string
	Fits     bool
	Refusal  Refusal
	Attempts int
	At       time.Time
}

type bound struct {
	stated    Binding
	hash      string
	at        time.Time
	retired   bool
	retiredAt time.Time
}

type validation struct {
	result   Validation
	day      time.Time
	attempts int
}

func (b Binding) normal() Binding {
	b.From, b.To = instant(b.From), instant(b.To)
	b.Scopes = append([]string(nil), b.Scopes...)
	members := make([]Member, 0, len(b.Members))
	for _, member := range b.Members {
		members = append(members, Member{Scope: member.Scope, From: instant(member.From), To: instant(member.To)})
	}
	b.Members = members
	return b
}

func (b Binding) valid() bool {
	if !validID(b.Connection) || !validID(b.Provider) || !b.Mode.known() || !validID(b.Profile) || !b.Condition.valid() || !validID(b.SourceAccount) {
		return false
	}
	if !validID(b.AccountRole) || !validID(b.Credential) || (b.TrustConnection != "" && !validID(b.TrustConnection)) {
		return false
	}
	if b.From.IsZero() || (!b.To.IsZero() && !b.To.After(b.From)) || len(b.Scopes) == 0 || len(b.Scopes)+len(b.Members) > maxScopes || !allIDs(b.Scopes) {
		return false
	}
	scopes := map[string]bool{}
	for _, scope := range b.Scopes {
		scopes[scope] = true
	}
	for _, member := range b.Members {
		if !validID(member.Scope) || scopes[member.Scope] || member.From.IsZero() || !member.To.After(member.From) {
			return false
		}
		scopes[member.Scope] = true
	}
	return true
}

func (b Binding) same(other Binding) bool {
	return fmt.Sprintf("%#v", b) == fmt.Sprintf("%#v", other)
}

func broad(credential string) bool {
	lowered := strings.ToLower(credential)
	for _, denied := range []string{"root", "admin", "owner", "superuser", "full_access", "fullaccess"} {
		if strings.Contains(lowered, denied) {
			return true
		}
	}
	return false
}

func within(from, to, start, end time.Time) bool {
	return !start.Before(from) && (to.IsZero() || !end.After(to))
}

func (r *Registry) approved(workspace, connection string) bool {
	if r.replaying && connection != "" {
		return true
	}
	if r.config.Trust == nil || connection == "" {
		return false
	}
	view, err := r.config.Trust.ConnectionOf(workspace, connection)
	return err == nil && view.State == trust.StateActive
}

func (r *Registry) hashOf(workspace string, b Binding) string {
	revision, state := 0, ""
	if b.Mode == ModeProvider && r.config.Trust != nil {
		if view, err := r.config.Trust.ConnectionOf(workspace, b.TrustConnection); err == nil {
			revision, state = view.Revision, view.State
		}
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%#v|%#v|%d|%s", workspace, b, r.profiles[b.Profile], revision, state)))
	return hex.EncodeToString(sum[:])
}

func (r *Registry) admissible(workspace string, b Binding) error {
	switch {
	case b.Mode == ModeSynthetic && b.TrustConnection != "":
		return Refusal{Reason: ReasonTrustOnSynthetic}
	case b.Mode == ModeSynthetic && r.config.Simulators[b.Provider] == "":
		return Refusal{Reason: ReasonUnregistered}
	case b.Mode == ModeProvider && r.config.Simulators[b.Provider] != "":
		return Refusal{Reason: ReasonSimulatorProvider}
	case b.Mode == ModeProvider && !r.approved(workspace, b.TrustConnection):
		return Refusal{Reason: ReasonTrustUnapproved}
	}
	profile, known := r.profiles[b.Profile]
	switch {
	case !known:
		return Refusal{Reason: ReasonUnknownProfile}
	case profile.Provider != b.Provider || profile.Mode != b.Mode:
		return Refusal{Reason: ReasonProfileMismatch}
	case profile.Revision == RevisionUndecided:
		return Refusal{Reason: ReasonRevisionUndecided, Answer: AnswerUnsupported, Alternative: profile.Alternative}
	case broad(b.Credential):
		return Refusal{Reason: ReasonBroadCredential}
	}
	for _, member := range b.Members {
		if !within(b.From, b.To, member.From, member.To) {
			return Refusal{Reason: ReasonMemberOutside}
		}
	}
	return nil
}

func (r *Registry) doBind(workspace string, stated Binding) (BindingView, error) {
	if !r.enter() || !validID(workspace) || !stated.valid() {
		return BindingView{}, ErrInvalid
	}
	stated = stated.normal()
	held := r.spaces[workspace]
	if held != nil {
		if existing := held.bindings[stated.Connection]; existing != nil {
			switch {
			case existing.retired:
				return BindingView{}, Refusal{Reason: ReasonBindingRetired}
			case existing.stated.Provider != stated.Provider:
				return BindingView{}, Refusal{Reason: ReasonSecondProvider}
			case existing.stated.same(stated):
				return existing.view(), nil
			}
			return BindingView{}, ErrConflict
		}
	}
	if err := r.admissible(workspace, stated); err != nil {
		return BindingView{}, err
	}
	if held != nil && !r.replaying && r.boundElsewhere(held, stated) {
		return BindingView{}, Refusal{Reason: ReasonSourceBoundElsewhere}
	}
	if held != nil {
		for _, other := range held.bindings {
			if stated.TrustConnection != "" && other.stated.TrustConnection == stated.TrustConnection && other.stated.Provider != stated.Provider {
				return BindingView{}, Refusal{Reason: ReasonSecondProvider}
			}
		}
		if len(held.bindings) >= maxBindings {
			return BindingView{}, ErrLimit
		}
	}
	made := &bound{stated: stated, hash: r.hashOf(workspace, stated), at: r.last}
	r.workspace(workspace).bindings[stated.Connection] = made
	return made.view(), nil
}

func (b *bound) view() BindingView {
	return BindingView{Binding: b.stated.normal(), Hash: b.hash, Bound: b.at, Retired: b.retired, RetiredAt: b.retiredAt}
}

func (r *Registry) binding(workspace, connection string) (*bound, error) {
	if !r.enter() || !validID(workspace) || !validID(connection) {
		return nil, ErrInvalid
	}
	held := r.spaces[workspace]
	if held == nil || held.bindings[connection] == nil {
		return nil, ErrNotFound
	}
	return held.bindings[connection], nil
}

func (r *Registry) BindingOf(workspace, connection string) (BindingView, error) {
	defer r.leave()
	found, err := r.binding(workspace, connection)
	if err != nil {
		return BindingView{}, err
	}
	return found.view(), nil
}

func (r *Registry) doRetireBinding(workspace, connection string) (BindingView, error) {
	found, err := r.binding(workspace, connection)
	if err != nil {
		return BindingView{}, err
	}
	if !found.retired {
		found.retired, found.retiredAt = true, r.last
	}
	return found.view(), nil
}

func (r *Registry) Recheck(workspace, connection string) error {
	defer r.leave()
	link, err := r.binding(workspace, connection)
	if err != nil {
		return err
	}
	return r.standing(workspace, link)
}

func (r *Registry) boundElsewhere(held *space, stated Binding) bool {
	if !listed(r.profiles[stated.Profile].Kinds, SourceHistory) {
		return false
	}
	for _, other := range held.bindings {
		if other.stated.Connection != stated.Connection && !other.retired && other.stated.Provider == stated.Provider && other.stated.SourceAccount == stated.SourceAccount {
			return true
		}
	}
	return false
}

func (r *Registry) standing(workspace string, link *bound) error {
	switch {
	case link.retired:
		return Refusal{Reason: ReasonBindingRetired}
	case r.spaces[workspace] != nil && r.boundElsewhere(r.spaces[workspace], link.stated):
		return Refusal{Reason: ReasonSourceBoundElsewhere}
	case link.stated.Mode == ModeProvider && !r.approved(workspace, link.stated.TrustConnection):
		return Refusal{Reason: ReasonTrustUnapproved}
	}
	profile := r.profiles[link.stated.Profile]
	unfit := func(reason string, answer Answer) error {
		return Refusal{Reason: reason, Answer: answer, Alternative: profile.Alternative}
	}
	switch stated := link.stated; {
	case profile.Revision == RevisionUndecided:
		return unfit(ReasonRevisionUndecided, AnswerUnsupported)
	case !listed(profile.AccountRoles, stated.AccountRole):
		return unfit(ReasonWrongRole, AnswerLimited)
	case stated.Credential == StageSetup || stated.Credential == StageWriter || listed(profile.SetupRoles, stated.Credential):
		return unfit(ReasonWrongRole, AnswerLimited)
	case !listed(profile.Contracts, stated.Condition.Contract):
		return unfit(ReasonWrongContract, AnswerUnsupported)
	}
	return nil
}

func (r *Registry) fits(workspace string, link *bound, spec Spec) error {
	if err := r.standing(workspace, link); err != nil {
		return err
	}
	profile := r.profiles[link.stated.Profile]
	if !listed(profile.Kinds, spec.Kind) {
		return Refusal{Reason: ReasonWrongSourceKind, Answer: AnswerUnsupported, Alternative: profile.Alternative}
	}
	return r.relationship(link, spec.ScopeID, spec.PeriodStart, spec.PeriodEnd)
}

func (r *Registry) relationship(link *bound, scope string, start, end time.Time) error {
	unfit := func(reason string) error {
		return Refusal{Reason: reason, Answer: AnswerUnsupported, Alternative: r.profiles[link.stated.Profile].Alternative}
	}
	from, to, scoped := link.stated.From, link.stated.To, listed(link.stated.Scopes, scope)
	for _, member := range link.stated.Members {
		if member.Scope == scope {
			from, to, scoped = member.From, member.To, true
		}
	}
	switch {
	case !scoped:
		return unfit(ReasonScopeUnbound)
	case !within(from, to, start, end):
		return unfit(ReasonOutsideRelationship)
	}
	return nil
}

func (r *Registry) FitsData(workspace, connection, scope string, start, end time.Time) error {
	defer r.leave()
	if !r.enter() || !validID(workspace) || !validID(connection) || !validID(scope) || start.IsZero() || end.Before(start) {
		return ErrInvalid
	}
	held := r.spaces[workspace]
	if held == nil || held.bindings[connection] == nil {
		return ErrNotFound
	}
	link := held.bindings[connection]
	if err := r.standing(workspace, link); err != nil {
		return err
	}
	return r.relationship(link, scope, instant(start), instant(end))
}

func (r *Registry) subjectOf(link *bound, spec Spec) Subject {
	about := Subject{WorkspaceID: spec.WorkspaceID, Provider: link.stated.Provider, Mode: link.stated.Mode, SourceAccount: link.stated.SourceAccount, ScopeID: spec.ScopeID,
		Operation: spec.Operation, Kind: spec.Kind, PeriodStart: spec.PeriodStart, PeriodEnd: spec.PeriodEnd}
	if r.config.SubjectKey == KeyConnection {
		about.Connection = spec.Connection
	}
	return about
}

func (r *Registry) SubjectOf(spec Spec) (Subject, error) {
	defer r.leave()
	if !r.enter() || !spec.valid() {
		return Subject{}, ErrInvalid
	}
	spec = spec.normal()
	held := r.spaces[spec.WorkspaceID]
	if held == nil || held.bindings[spec.Connection] == nil {
		return Subject{}, ErrNotFound
	}
	return r.subjectOf(held.bindings[spec.Connection], spec), nil
}

func (r *Registry) Admissible(spec Spec) error {
	defer r.leave()
	if !r.enter() || !spec.valid() {
		return ErrInvalid
	}
	spec = spec.normal()
	held := r.spaces[spec.WorkspaceID]
	if held == nil || held.bindings[spec.Connection] == nil {
		return ErrNotFound
	}
	return r.fits(spec.WorkspaceID, held.bindings[spec.Connection], spec)
}

func (r *Registry) doValidate(workspace, connection string, again bool) (Validation, error) {
	link, err := r.binding(workspace, connection)
	if err != nil {
		return Validation{}, err
	}
	held := r.spaces[workspace]
	hash := r.hashOf(workspace, link.stated)
	cached := held.validations[hash]
	if cached != nil && !again {
		return cached.result, nil
	}
	day := r.last.UTC().Truncate(24 * time.Hour)
	if cached == nil {
		if len(held.validations) >= maxBindings {
			held.evict(day)
		}
		if len(held.validations) >= maxBindings {
			return Validation{}, ErrLimit
		}
		cached = &validation{day: day}
		held.validations[hash] = cached
	}
	if !cached.day.Equal(day) {
		cached.day, cached.attempts = day, 0
	}
	if cached.attempts >= r.config.ValidateAttempts {
		return cached.result, Refusal{Reason: ReasonValidationRepeated, Answer: cached.result.Refusal.Answer, Alternative: r.profiles[link.stated.Profile].Alternative}
	}
	cached.attempts++
	result := Validation{Hash: hash, Fits: true, Attempts: cached.attempts, At: r.last}
	if refusal, refused := r.standing(workspace, link).(Refusal); refused {
		result.Fits, result.Refusal = false, refusal
	}
	cached.result = result
	return result, nil
}

func (s *space) evict(day time.Time) {
	for hash, cached := range s.validations {
		if cached.day.Before(day) {
			delete(s.validations, hash)
		}
	}
}

func (r *Registry) BindingsOfTrust(workspace, trustConnection string) ([]BindingView, error) {
	defer r.leave()
	if !r.enter() || !validID(workspace) || !validID(trustConnection) {
		return nil, ErrInvalid
	}
	found := []BindingView{}
	held := r.spaces[workspace]
	if held == nil {
		return found, nil
	}
	for _, link := range held.bindings {
		if !link.retired && link.stated.Mode == ModeProvider && link.stated.TrustConnection == trustConnection {
			found = append(found, link.view())
		}
	}
	sort.Slice(found, func(i, j int) bool { return found[i].Binding.Connection < found[j].Binding.Connection })
	return found, nil
}
