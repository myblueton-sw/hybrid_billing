package pricingpolicy

import (
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

var zeroDigest = strings.Repeat("0", 64)

var knownClasses = map[rating.Class]bool{rating.CSPUsage: true, rating.ServiceFee: true, rating.Licence: true, rating.Other: true}

func bindingForm(s Spec, m *BindingMapping) bool {
	if m == nil || s.Mode != "synthetic" || !validScope(s.Scope) || !interval(s.From, s.To) || !reflect.DeepEqual(s.Policy, rating.Policy{}) || s.Profile != (decimal.ProfileSpec{}) || s.Limits != (rating.Limits{}) {
		return false
	}
	if !validID(m.Provider) || !validID(m.SourceVersion) || !validID(m.MappingRevision) || len(m.Accounts) < 1 || len(m.Accounts) > 100 || len(m.Fields) > 100 || len(m.Classes) < 1 || len(m.Classes) > 100 ||
		m.Usage != "" && !validID(m.Usage) || m.Outcome != "" && !validID(m.Outcome) {
		return false
	}
	seen := map[string]bool{}
	for _, account := range m.Accounts {
		if !validID(account) || seen[account] {
			return false
		}
		seen[account] = true
	}
	for field, source := range m.Fields {
		if !validID(field) || !validID(source) {
			return false
		}
	}
	for value, class := range m.Classes {
		if !validID(value) || !knownClasses[class] {
			return false
		}
	}
	return true
}

func (m *BindingMapping) copied() *BindingMapping {
	out := *m
	out.Accounts = slices.Clone(m.Accounts)
	slices.Sort(out.Accounts)
	out.Fields, out.Classes = map[string]string{}, map[string]rating.Class{}
	for field, source := range m.Fields {
		out.Fields[field] = source
	}
	for value, class := range m.Classes {
		out.Classes[value] = class
	}
	return &out
}

func (r *Registry) bindingClash(record Record, prior *Record) error {
	p := record.Proposal
	for key, other := range r.records {
		o := other.Proposal
		if !inForce(other) || o.Kind != KindBinding || key[0] != p.Spec.Scope.Workspace || key[1] == p.ID {
			continue
		}
		until := end(other)
		if prior != nil && key[1] == prior.Proposal.ID {
			until = p.Spec.From
		}
		if !o.Spec.From.Before(p.Spec.To) || !p.Spec.From.Before(until) {
			continue
		}
		if o.Spec.Scope.Contract == p.Spec.Scope.Contract && o.Spec.Scope.BillingProfile == p.Spec.Scope.BillingProfile {
			return ErrConflict
		}
		if o.Binding.Provider == p.Binding.Provider {
			for _, account := range p.Binding.Accounts {
				if slices.Contains(o.Binding.Accounts, account) {
					return ErrConflict
				}
			}
		}
	}
	return nil
}

func (r *Registry) bindingFor(scope Scope, from, to time.Time) (Record, bool) {
	for key, record := range r.records {
		s := record.Proposal.Spec
		if key[0] == scope.Workspace && record.Proposal.Kind == KindBinding && inForce(record) && s.Scope == scope && !from.Before(s.From) && !to.After(end(record)) {
			return record, true
		}
	}
	return Record{}, false
}

func (r *Registry) Binding(scope Scope, from, to time.Time) (Record, error) {
	if !validScope(scope) || !interval(from, to) {
		return Record{}, ErrInvalid
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	record, ok := r.bindingFor(scope, from, to)
	if !ok {
		return Record{}, ErrNotFound
	}
	return clone(record), nil
}

func (r *Registry) RecordLink(scope Scope, actor string, run Run, live bool) (BindingLink, error) {
	if !validScope(scope) || !validID(actor) || !validID(run.ID) || !validID(run.Provider) || !validID(run.Account) || !validID(run.SourceVersion) || !validID(run.MappingRevision) || !interval(run.From, run.To) {
		return BindingLink{}, ErrInvalid
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.closed(); err != nil {
		return BindingLink{}, err
	}
	if err := r.allowed(scope, actor, UseAction); err != nil {
		return BindingLink{}, err
	}
	from, to := run.From.UTC(), run.To.UTC()
	for _, link := range r.links {
		if link.Scope.Workspace != scope.Workspace || link.Run != run.ID || !link.From.Equal(from) || !link.To.Equal(to) {
			continue
		}
		if link.Scope != scope || link.Account != run.Account {
			return BindingLink{}, ErrConflict
		}
		return link, nil
	}
	record, ok := r.bindingFor(scope, from, to)
	if !ok || !run.Closed || !run.Effective {
		return BindingLink{}, ErrRejected
	}
	m := record.Proposal.Binding
	if run.Provider != m.Provider || run.SourceVersion != m.SourceVersion || run.MappingRevision != m.MappingRevision || !slices.Contains(m.Accounts, run.Account) {
		return BindingLink{}, ErrConflict
	}
	period, err := r.period(scope, from, to)
	if err != nil {
		return BindingLink{}, err
	}
	if !period {
		return BindingLink{}, ErrRejected
	}
	for _, link := range r.links {
		overlaps := link.Scope.Workspace == scope.Workspace && link.From.Before(to) && from.Before(link.To)
		if overlaps && link.Run == run.ID || overlaps && live && link.Scope == scope {
			return BindingLink{}, ErrConflict
		}
	}
	at, err := r.now()
	if err != nil {
		return BindingLink{}, err
	}
	if len(r.links) >= r.limit {
		return BindingLink{}, ErrLimit
	}
	link := BindingLink{Scope: scope, Binding: Ref{ID: record.Proposal.ID, Number: record.Proposal.Number, Digest: record.Digest}, Run: run.ID, Account: run.Account, From: from, To: to, Actor: actor, At: at}
	if err = r.note(Op{Kind: OpLink, At: at, Workspace: scope.Workspace, Actor: actor, Scope: &scope, Run: &run, Live: live, Binding: &link.Binding}); err != nil {
		return BindingLink{}, err
	}
	r.links = append(r.links, link)
	return link, nil
}

func (r *Registry) Links(workspace string) ([]BindingLink, error) {
	if !validID(workspace) {
		return nil, ErrInvalid
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []BindingLink{}
	for _, link := range r.links {
		if link.Scope.Workspace == workspace {
			out = append(out, link)
		}
	}
	return out, nil
}
