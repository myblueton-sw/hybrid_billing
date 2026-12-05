package pricingpolicy

import (
	"fmt"
	"reflect"
	"slices"
	"sort"
)

func (r *Registry) verify() error {
	if len(r.records) > r.limit || len(r.links) > r.limit {
		return fmt.Errorf("%d records and %d links exceed the limit %d", len(r.records), len(r.links), r.limit)
	}
	families := map[[3]string]string{}
	contents := map[[3]string]Record{}
	successors := map[[2]string]string{}
	keys := make([][2]string, 0, len(r.records))
	for key := range r.records {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		return keys[i][0] < keys[j][0] || keys[i][0] == keys[j][0] && keys[i][1] < keys[j][1]
	})
	for _, key := range keys {
		record := r.records[key]
		p := record.Proposal
		if err := r.verifyRecord(key, record); err != nil {
			return fmt.Errorf("record %s/%s: %w", key[0], key[1], err)
		}
		if versioned(p) && (record.Approval != nil || p.Number == 1) {
			slot := [3]string{key[0], p.Family, fmt.Sprint(p.Number)}
			if other, ok := families[slot]; ok {
				return fmt.Errorf("records %s and %s share family %s number %d", other, p.ID, p.Family, p.Number)
			}
			families[slot] = p.ID
		}
		if p.Supersedes != nil && record.Approval != nil {
			successors[[2]string{key[0], p.Supersedes.ID}] = p.ID
		}
		if p.Kind != KindBinding {
			slot := [3]string{key[0], p.Spec.Policy.ID, p.Spec.Policy.Version}
			if other, ok := contents[slot]; ok && (!reflect.DeepEqual(other.Proposal.Spec.Policy, p.Spec.Policy) || other.Proposal.Spec.Profile != p.Spec.Profile || other.Proposal.Spec.Limits != p.Spec.Limits) {
				return fmt.Errorf("records %s and %s give policy %s version %s two contents", other.Proposal.ID, p.ID, p.Spec.Policy.ID, p.Spec.Policy.Version)
			}
			contents[slot] = record
		}
	}
	for _, key := range keys {
		record := r.records[key]
		if record.SupersededBy != nil && successors[key] != record.SupersededBy.ID {
			return fmt.Errorf("record %s/%s names a successor that does not succeed it", key[0], key[1])
		}
	}
	if err := r.verifyOverlaps(); err != nil {
		return err
	}
	return r.verifyLinks()
}

func (r *Registry) verifyRecord(key [2]string, record Record) error {
	p := record.Proposal
	if key[0] != p.Spec.Scope.Workspace || key[1] != p.ID || p.Schema != Schema || !validID(p.ID) || !validID(p.Proposer) {
		return fmt.Errorf("the key does not match the proposal")
	}
	if sum, err := digest(p); err != nil || sum != record.Digest {
		return fmt.Errorf("the digest does not match the proposal")
	}
	if record.ProposedAt.IsZero() || record.Approval != nil && (record.Approval.Actor == p.Proposer || record.Approval.At.Before(record.ProposedAt)) ||
		record.Revocation != nil && (record.Approval == nil || record.Revocation.At.Before(record.Approval.At)) {
		return fmt.Errorf("the decisions are out of order")
	}
	superseded := !record.Until.IsZero() || record.SupersededBy != nil
	if superseded && (record.Until.IsZero() || record.SupersededBy == nil) {
		return fmt.Errorf("a shortened window without its successor")
	}
	switch record.State {
	case Pending:
		if record.Approval != nil || record.Revocation != nil || superseded {
			return fmt.Errorf("a pending record carries decisions")
		}
	case Approved:
		if record.Approval == nil || record.Revocation != nil || superseded {
			return fmt.Errorf("an approved record without its approval")
		}
	case Superseded:
		if record.Approval == nil || record.Revocation != nil || !superseded {
			return fmt.Errorf("a superseded record without its successor")
		}
	case Revoked:
		if record.Revocation == nil {
			return fmt.Errorf("a revoked record without its decisions")
		}
	default:
		return fmt.Errorf("the state %q is not known", record.State)
	}
	if !versioned(p) {
		if p.Family != "" || p.Number != 0 || p.Supersedes != nil || p.Template != nil || p.Binding != nil || p.Guards != nil || superseded {
			return fmt.Errorf("a version one record carries version two members")
		}
		return nil
	}
	if p.Kind != KindPolicy && p.Kind != KindTemplate && p.Kind != KindBinding || !validID(p.Family) || p.Number < 1 || (p.Number == 1) != (p.Supersedes == nil) {
		return fmt.Errorf("the version members are malformed")
	}
	if superseded {
		next, ok := r.records[[2]string{key[0], record.SupersededBy.ID}]
		if !ok || next.Digest != record.SupersededBy.Digest || next.Proposal.Number != record.SupersededBy.Number {
			return fmt.Errorf("the successor reference does not match")
		}
		if !next.Proposal.Spec.From.Equal(record.Until) || !record.Until.After(p.Spec.From) || !record.Until.Before(p.Spec.To) {
			return fmt.Errorf("the shortened window does not end at the successor")
		}
	}
	if p.Supersedes != nil {
		prior, ok := r.records[[2]string{key[0], p.Supersedes.ID}]
		if !ok || prior.Digest != p.Supersedes.Digest {
			return fmt.Errorf("the superseded reference does not match")
		}
		if prior.Proposal.Kind != p.Kind || prior.Proposal.Family != p.Family || prior.Proposal.Number+1 != p.Number || prior.Proposal.Spec.Scope != p.Spec.Scope {
			return fmt.Errorf("the superseded record is of another family")
		}
	}
	if p.Template != nil {
		template, ok := r.records[[2]string{key[0], p.Template.ID}]
		if !ok || template.Proposal.Kind != KindTemplate {
			return fmt.Errorf("the template is not a template")
		}
		if template.Digest != p.Template.Digest || template.Proposal.Number != p.Template.Number {
			return fmt.Errorf("the template reference does not match")
		}
	}
	return nil
}

func (r *Registry) verifyOverlaps() error {
	for ka, a := range r.records {
		for kb, b := range r.records {
			if ka[0] != kb[0] || ka[1] >= kb[1] || !inForce(a) || !inForce(b) {
				continue
			}
			sa, sb := a.Proposal.Spec, b.Proposal.Spec
			if !sa.From.Before(end(b)) || !sb.From.Before(end(a)) {
				continue
			}
			pa, pb := a.Proposal, b.Proposal
			switch {
			case priced(pa) && priced(pb) && sa.Scope.Contract == sb.Scope.Contract,
				pa.Kind == KindBinding && pb.Kind == KindBinding && (sa.Scope.Contract == sb.Scope.Contract && sa.Scope.BillingProfile == sb.Scope.BillingProfile || sharesAccount(pa.Binding, pb.Binding)):
				return fmt.Errorf("records %s and %s are in force for one period", ka[1], kb[1])
			}
		}
	}
	return nil
}

func sharesAccount(a, b *BindingMapping) bool {
	if a == nil || b == nil || a.Provider != b.Provider {
		return false
	}
	for _, account := range a.Accounts {
		if slices.Contains(b.Accounts, account) {
			return true
		}
	}
	return false
}

func (r *Registry) verifyLinks() error {
	seen := map[string]bool{}
	for index, link := range r.links {
		slot := fmt.Sprint(link.Scope.Workspace, "\x00", link.Run, "\x00", link.From.UnixNano(), "\x00", link.To.UnixNano())
		if seen[slot] {
			return fmt.Errorf("link %d repeats a run and period", index+1)
		}
		seen[slot] = true
		record, ok := r.records[[2]string{link.Scope.Workspace, link.Binding.ID}]
		switch {
		case !ok || record.Proposal.Kind != KindBinding || record.Approval == nil:
			return fmt.Errorf("link %d names no approved binding", index+1)
		case record.Digest != link.Binding.Digest || record.Proposal.Number != link.Binding.Number:
			return fmt.Errorf("link %d names another binding version", index+1)
		case record.Proposal.Spec.Scope != link.Scope:
			return fmt.Errorf("link %d is of another scope", index+1)
		case link.From.Before(record.Proposal.Spec.From) || link.To.After(record.Proposal.Spec.To):
			return fmt.Errorf("link %d lies outside its binding", index+1)
		case !slices.Contains(record.Proposal.Binding.Accounts, link.Account):
			return fmt.Errorf("link %d is of an account outside its binding", index+1)
		}
		for _, other := range r.links[:index] {
			if other.Scope.Workspace == link.Scope.Workspace && other.Run == link.Run && other.From.Before(link.To) && link.From.Before(other.To) {
				return fmt.Errorf("link %d reuses a run for an overlapping period", index+1)
			}
		}
	}
	return nil
}
