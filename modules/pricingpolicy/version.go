package pricingpolicy

import (
	"reflect"
	"slices"
	"sort"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

var knownTypes = map[rating.Type]bool{rating.PassThrough: true, rating.Markup: true, rating.TargetMargin: true, rating.UnitPrice: true, rating.Graduated: true, rating.Volume: true, rating.MonthlyFee: true, rating.Flat: true, rating.Formula: true, rating.BasisFee: true}

func (r *Registry) UseCycles(cycles Cycles) error {
	if nilPort(cycles) {
		return ErrInvalid
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cycles != nil {
		return ErrConflict
	}
	r.cycles = cycles
	return nil
}

func midnight(t time.Time) bool {
	return instant(t) && t.Equal(t.Truncate(24*time.Hour))
}

func parseDay(text string) (time.Time, bool) {
	at, err := time.Parse(time.DateOnly, text)
	return at.UTC(), err == nil && at.Format(time.DateOnly) == text
}

func versioned(p Proposal) bool { return p.Kind != "" }

func priced(p Proposal) bool { return p.Kind == "" || p.Kind == KindPolicy }

func end(record Record) time.Time {
	if !record.Until.IsZero() {
		return record.Until
	}
	return record.Proposal.Spec.To
}

func inForce(record Record) bool { return record.State == Approved || record.State == Superseded }

func (g Guards) valid() bool {
	if g.Discounts < 1 || g.Discounts > 1000 || len(g.Types) < 1 || len(g.Types) > len(knownTypes) || len(g.Quanta) < 1 || len(g.Quanta) > 64 {
		return false
	}
	seen := map[rating.Type]bool{}
	for _, kind := range g.Types {
		if !knownTypes[kind] || seen[kind] {
			return false
		}
		seen[kind] = true
	}
	for currency, quantum := range g.Quanta {
		if !validTarget(Target{ContractRevision: 1, BillingRevision: 1, Currency: currency, Path: rating.Direct, Fingerprint: zeroDigest}) || quantum == "" || len(quantum) > 32 {
			return false
		}
	}
	return true
}

func (g Guards) admits(policy rating.Policy) bool {
	if quantum, ok := g.Quanta[policy.Currency]; !ok || quantum != policy.Quantum {
		return false
	}
	for _, rule := range policy.Rules {
		if !slices.Contains(g.Types, rule.Type) || len(rule.Discounts) > g.Discounts {
			return false
		}
	}
	return true
}

func (g Guards) copied() *Guards {
	out := Guards{Types: slices.Clone(g.Types), Discounts: g.Discounts, Quanta: map[string]string{}}
	sort.Slice(out.Types, func(i, j int) bool { return out.Types[i] < out.Types[j] })
	for currency, quantum := range g.Quanta {
		out.Quanta[currency] = quantum
	}
	return &out
}

func validRef(ref *Ref, numbered bool) bool {
	return ref == nil || validID(ref.ID) && validDigest(ref.Digest) && (ref.Number >= 1) == numbered && ref.Number <= 1<<20
}

func templateForm(s Spec) bool {
	if s.Scope.Customer != "" || s.Scope.Entity != "" || s.Scope.Contract != "" || s.Scope.BillingProfile != "" || len(s.Policy.Aliases) > 0 || len(s.Policy.Sellable) > 0 {
		return false
	}
	filled := s
	filled.Scope = Scope{s.Scope.Workspace, "template", "template", "template", "template"}
	if !form(filled) {
		return false
	}
	for _, rule := range s.Policy.Rules {
		if rule.Level != rating.Group && rule.Level != rating.Default || len(rule.Includes) > 0 {
			return false
		}
	}
	return true
}

func draftForm(d Draft) bool {
	if !validID(d.Family) || !validRef(d.Supersedes, false) || !validRef(d.Template, true) || !midnight(d.Spec.From) || !midnight(d.Spec.To) {
		return false
	}
	switch d.Kind {
	case KindPolicy:
		return d.Binding == nil && d.Guards.valid() && form(d.Spec)
	case KindTemplate:
		return d.Binding == nil && d.Template == nil && d.Guards.valid() && templateForm(d.Spec)
	case KindBinding:
		return d.Template == nil && reflect.DeepEqual(d.Guards, Guards{}) && bindingForm(d.Spec, d.Binding)
	}
	return false
}

func boundaries(spec Spec) ([]time.Time, bool) {
	days := []time.Time{spec.From, spec.To}
	add := func(text string) bool {
		if text == "" {
			return true
		}
		at, ok := parseDay(text)
		days = append(days, at)
		return ok
	}
	for _, rule := range spec.Policy.Rules {
		if !add(rule.From) || !add(rule.To) {
			return nil, false
		}
	}
	for _, alias := range spec.Policy.Aliases {
		if !add(alias.From) || !add(alias.To) {
			return nil, false
		}
	}
	sort.Slice(days, func(i, j int) bool { return days[i].Before(days[j]) })
	return slices.CompactFunc(days, func(a, b time.Time) bool { return a.Equal(b) }), true
}

func (r *Registry) timely(p Proposal, prior *Record, at time.Time) error {
	if (prior != nil || p.Kind != KindTemplate) && !p.Spec.From.After(at.Truncate(24*time.Hour)) {
		return ErrRejected
	}
	if prior != nil && (!p.Spec.From.After(prior.Proposal.Spec.From) || !p.Spec.From.Before(end(*prior)) || p.Spec.To.Before(end(*prior))) {
		return ErrRejected
	}
	if p.Kind == KindTemplate {
		return nil
	}
	if !r.replaying && r.cycles == nil {
		return ErrRejected
	}
	days, ok := boundaries(p.Spec)
	if !ok {
		return ErrInvalid
	}
	for _, day := range days {
		starts, err := r.starts(p.Spec.Scope, day)
		if err != nil {
			return err
		}
		if !starts {
			return ErrInvalid
		}
	}
	return nil
}

func (r *Registry) family(workspace, family string) bool {
	for key, record := range r.records {
		if key[0] == workspace && record.Proposal.Family == family {
			return true
		}
	}
	return false
}

func (r *Registry) ProposeDraft(id, actor, reason string, d Draft) (Record, error) {
	if !validID(id) || !validID(actor) || !validReason(reason) || !draftForm(d) {
		return Record{}, ErrInvalid
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.closed(); err != nil {
		return Record{}, err
	}
	spec, workspace := d.Spec, d.Spec.Scope.Workspace
	if err := r.allowed(spec.Scope, actor, ProposeAction); err != nil {
		return Record{}, err
	}
	var prior, template *Record
	if d.Supersedes != nil {
		found, ok := r.records[[2]string{workspace, d.Supersedes.ID}]
		if !ok {
			return Record{}, ErrNotFound
		}
		prior = &found
	}
	if d.Template != nil {
		found, ok := r.records[[2]string{workspace, d.Template.ID}]
		if !ok || found.Proposal.Kind != KindTemplate {
			return Record{}, ErrNotFound
		}
		template = &found
		if found.Digest != d.Template.Digest || found.Proposal.Number != d.Template.Number {
			return Record{}, ErrConflict
		}
		composed, err := rating.Compose(spec.Policy, found.Proposal.Spec.Policy)
		if err != nil {
			return Record{}, ErrInvalid
		}
		spec.Policy = composed
	}
	proposal := Proposal{Schema: Schema, Algorithm: rating.Algorithm, ID: id, Proposer: actor, Rationale: reason, Spec: spec, Kind: d.Kind, Family: d.Family, Number: 1}
	if prior != nil {
		proposal.Number, proposal.Supersedes = prior.Proposal.Number+1, &Ref{ID: d.Supersedes.ID, Digest: d.Supersedes.Digest}
	}
	if template != nil {
		proposal.Template = &Ref{ID: d.Template.ID, Number: d.Template.Number, Digest: d.Template.Digest}
	}
	switch d.Kind {
	case KindBinding:
		proposal.Binding = d.Binding.copied()
	default:
		proposal.Guards = d.Guards.copied()
	}
	if d.Kind == KindPolicy {
		target, err := r.target(spec.Scope, spec.From, spec.To)
		if err != nil {
			return Record{}, err
		}
		if !validTarget(target) || target.Currency != spec.Policy.Currency || target.Path != spec.Policy.Path {
			return Record{}, ErrConflict
		}
		proposal.Target = target
	}
	record := clone(Record{Proposal: proposal, State: Pending})
	var err error
	if record.Digest, err = digest(record.Proposal); err != nil {
		return Record{}, err
	}
	if d.Kind != KindBinding {
		if !d.Guards.admits(record.Proposal.Spec.Policy) {
			return Record{}, ErrInvalid
		}
		if err = r.compiled(record.Proposal.Spec); err != nil {
			return Record{}, err
		}
	}
	at, err := r.now()
	if err != nil {
		return Record{}, err
	}
	key := [2]string{workspace, id}
	if existing, ok := r.records[key]; ok {
		if existing.Digest != record.Digest {
			return Record{}, ErrConflict
		}
		return clone(existing), nil
	}
	if prior != nil {
		old := prior.Proposal
		if prior.Digest != d.Supersedes.Digest || old.Kind != d.Kind || old.Family != d.Family || old.Spec.Scope != spec.Scope {
			return Record{}, ErrConflict
		}
	} else if r.family(workspace, d.Family) {
		return Record{}, ErrConflict
	}
	if prior != nil && prior.State != Approved || template != nil && template.State != Approved {
		return Record{}, ErrRejected
	}
	if err = r.timely(record.Proposal, prior, at); err != nil {
		return Record{}, err
	}
	if d.Kind != KindBinding && r.reused(record.Proposal.Spec) {
		return Record{}, ErrConflict
	}
	if len(r.records) >= r.limit {
		return Record{}, ErrLimit
	}
	op := Op{Kind: OpDraft, At: at, Workspace: workspace, Actor: actor, ID: id, Reason: reason, Draft: &d, Digest: record.Digest}
	if d.Kind == KindPolicy {
		op.Target = &record.Proposal.Target
	}
	if err = r.note(op); err != nil {
		return Record{}, err
	}
	record.ProposedAt = at
	r.records[key] = record
	return clone(record), nil
}

func (r *Registry) reused(spec Spec) bool {
	for _, other := range r.records {
		old := other.Proposal.Spec
		if other.Proposal.Kind != KindBinding && old.Scope.Workspace == spec.Scope.Workspace && old.Policy.ID == spec.Policy.ID && old.Policy.Version == spec.Policy.Version &&
			(!reflect.DeepEqual(old.Policy, spec.Policy) || old.Profile != spec.Profile || old.Limits != spec.Limits) {
			return true
		}
	}
	return false
}

func (r *Registry) approveVersion(record Record, at time.Time) (*Record, error) {
	p := record.Proposal
	workspace := p.Spec.Scope.Workspace
	var prior *Record
	if p.Supersedes != nil {
		found := r.records[[2]string{workspace, p.Supersedes.ID}]
		if found.State != Approved || found.Digest != p.Supersedes.Digest {
			return nil, ErrRejected
		}
		prior = &found
	}
	if p.Template != nil {
		if found := r.records[[2]string{workspace, p.Template.ID}]; found.State != Approved && found.State != Superseded || found.Digest != p.Template.Digest {
			return nil, ErrRejected
		}
	}
	if err := r.timely(p, prior, at); err != nil {
		return nil, err
	}
	if p.Kind == KindBinding {
		if err := r.bindingClash(record, prior); err != nil {
			return nil, err
		}
	}
	return prior, nil
}

func (r *Registry) clashes(record Record, prior *Record) bool {
	p := record.Proposal.Spec
	for key, other := range r.records {
		s := other.Proposal.Spec
		if !inForce(other) || !priced(other.Proposal) || key[1] == record.Proposal.ID || s.Scope.Workspace != p.Scope.Workspace || s.Scope.Contract != p.Scope.Contract {
			continue
		}
		until := end(other)
		if prior != nil && key[1] == prior.Proposal.ID {
			until = p.From
		}
		if s.From.Before(p.To) && p.From.Before(until) {
			return true
		}
	}
	return false
}
