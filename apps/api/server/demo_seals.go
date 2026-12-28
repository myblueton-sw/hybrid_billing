package server

import (
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/retention"
)

type demoSeal struct {
	Spec     evidence.BundleSpec
	Approval string
	Policy   retention.Policy
	Revision uint64
	Anchors  map[string]time.Time
}
type demoSeals map[string]demoSeal

func demoSealClasses(spec evidence.BundleSpec) map[string]string {
	classes := map[string]string{bundleRetentionID(spec.WorkspaceID, spec.ID): retention.ClassFinal}
	for _, item := range spec.Items {
		ref := evidence.RetentionArtifact(spec.WorkspaceID, item.Artifact, item.Role)
		classes[ref.ID] = ref.Class
	}
	return classes
}

func (s *Server) captureDemoSeals() demoSeals {
	out := demoSeals{}
	w, p := s.Workspace(), s.preserve
	if p == nil {
		return out
	}
	policy, err := p.retention.Policy(retention.ClassFinal)
	if err != nil {
		return out
	}
	for id, b := range s.financialCharges {
		if b.Workspace != w || (b.Supersedes != "" || b.Correction != "") && !(s.issuanceDemo() && b.Correction == demoReapproval && b.Supersedes != "") {
			continue
		}
		v, err := p.registry.Bundle(w, bundleID(w, id))
		if err != nil || !v.Current && !(s.issuanceDemo() && v.Superseded.Reason == evidence.Recalculated && v.Superseded.New != "") || v.State != evidence.Confirmed || v.Holds != 0 || !v.Retained.Equal(v.Spec.RetainUntil) || !v.Retained.After(s.clock()) {
			continue
		}
		r := demoSeal{Spec: v.Spec, Approval: b.Digest, Policy: policy.Policy, Revision: policy.Number, Anchors: map[string]time.Time{}}
		for {
			page, e := p.registry.Items(w, v.Spec.ID, len(r.Spec.Items), preservationPage)
			if e != nil {
				r.Spec.Items = nil
				break
			}
			r.Spec.Items = append(r.Spec.Items, page...)
			if len(page) < preservationPage {
				break
			}
		}
		if len(r.Spec.Items) == 0 {
			continue
		}
		classes := demoSealClasses(r.Spec)
		for key, class := range classes {
			x, e := p.retention.Artifact(key)
			if e != nil || x.Class != class || !slices.Equal(x.Tenants, []string{w}) {
				break
			}
			r.Anchors[key] = x.Anchor
		}
		if len(r.Anchors) == len(classes) {
			out[id] = r
		}
	}
	return out
}

func (s *Server) restoreDemoAnchors(seals demoSeals) {
	p, w := s.preserve, s.Workspace()
	for id, r := range seals {
		if r.Spec.WorkspaceID != w || r.Spec.ID != bundleID(w, id) || (r.Spec.Supersedes != "" || r.Spec.Correction != "") && !(s.issuanceDemo() && r.Spec.Supersedes != "" && r.Spec.Correction == evidence.Recalculated) || !r.Spec.RetainUntil.After(s.clock()) {
			delete(seals, id)
			continue
		}
		for key, class := range demoSealClasses(r.Spec) {
			anchor := r.Anchors[key]
			if anchor.IsZero() || anchor.After(s.clock()) || p.retention.Register(retention.Artifact{ID: key, Class: class, Tenants: []string{w}, Anchor: anchor, Stores: []string{preservationStore}}, p.actor()) != nil {
				delete(seals, id)
				break
			}
		}
	}
}

func (s *Server) pendingDemoReplacement(old approvals.RequestView, b financialChargeBinding) bool {
	policy, err := s.currentOwnedFinancialPolicyLocked(b.Workspace)
	if err != nil || !expiredDemoApproval(old, policy, old.Ended) {
		return false
	}
	for id, other := range s.financialCharges {
		if other.Workspace != b.Workspace || other.Candidate != b.Candidate || other.CandidateDigest != b.CandidateDigest || other.Policy != b.Policy {
			continue
		}
		v, _, err := s.financialChargeRecord(b.Workspace, id)
		if err != nil || v.State != approvals.StatePending || v.Subject.Target != old.Subject.Target || v.Written.Before(old.Ended) || v.Written.After(s.clock()) {
			continue
		}
		if _, err = s.checkFinancialChargeEvidence(b.Workspace, id, other); err == nil {
			return true
		}
	}
	return false
}

func (s *Server) restoreDemoSeals(seals demoSeals) bool {
	p, w := s.preserve, s.Workspace()
	previous := map[string]string{}
	next := map[string]string{}
	order := make([]string, 0, len(seals))
	for id, b := range s.financialCharges {
		if b.Workspace != w {
			continue
		}
		previous[bundleID(w, id)] = id
		if b.Supersedes != "" {
			if next[b.Supersedes] != "" {
				return false
			}
			next[b.Supersedes] = id
		}
	}
	for id, r := range seals {
		if r.Spec.Supersedes == "" {
			order = append(order, id)
		}
	}
	restored := map[string]bool{}
	for i := 0; i < len(order); i++ {
		id := order[i]
		r := seals[id]
		policy, err := p.retention.Policy(retention.ClassFinal)
		if err != nil || policy.Number != r.Revision || policy.Policy != r.Policy {
			continue
		}
		v, b, err := s.financialChargeRecord(w, id)
		if err != nil {
			continue
		}
		successor := next[r.Spec.ID]
		renewed := s.issuanceDemo() && b.Correction == demoReapproval && b.Supersedes != "" && restored[previous[b.Supersedes]] && b.Supersedes == r.Spec.Supersedes && r.Spec.Correction == evidence.Recalculated
		if !renewed && (b.Correction != "" || b.Supersedes != "" || r.Spec.Correction != "" || r.Spec.Supersedes != "") {
			continue
		}
		if successor != "" {
			replacement := s.financialCharges[successor]
			candidate, _, err := s.financialChargeRecord(w, successor)
			current, policyErr := s.currentOwnedFinancialPolicyLocked(w)
			if !s.issuanceDemo() || err != nil || policyErr != nil || v.State != approvals.StateSuperseded || !expiredDemoApproval(v, current, v.Ended) || candidate.Written.Before(v.Ended) || candidate.ApprovedAt.Before(candidate.Written) || replacement.Correction != demoReapproval || replacement.Candidate != b.Candidate || replacement.CandidateDigest != b.CandidateDigest || replacement.Policy != b.Policy || candidate.Subject.Target != v.Subject.Target {
				continue
			}
		} else if v.State != approvals.StateApproved && !(s.issuanceDemo() && v.State == approvals.StateSuperseded && s.pendingDemoReplacement(v, b)) {
			continue
		}
		if b.Digest != r.Approval || len(v.Decisions) != 1 || v.Decisions[0].Decision.Verdict != approvals.VerdictApprove || v.Decisions[0].Actor == v.Requester || v.Decisions[0].Actor == v.Subject.Author || len(v.Excluded) != 0 || v.ApprovedAt.IsZero() || v.ApprovedAt.After(s.clock()) || r.Spec.RetainUntil.After(v.ApprovedAt.AddDate(0, 0, r.Policy.Period)) {
			continue
		}
		e, err := s.checkFinancialChargeEvidence(w, id, b)
		if err != nil {
			continue
		}
		if s.reconciliation != nil {
			links, err := s.reconciliation.BillingLinks(w, e.Input.Customer, e.Input.Normalized.Binding.Period)
			if err != nil || len(links) > 0 {
				continue
			}
		}
		plan, err := p.prepareSeal(sealRequest{workspace: w, request: id, evidence: e, correction: r.Spec.Correction})
		if err != nil {
			continue
		}
		spec := plan.spec
		spec.RetainUntil = r.Spec.RetainUntil
		for _, items := range [][]evidence.Item{spec.Items, r.Spec.Items} {
			slices.SortFunc(items, func(x, y evidence.Item) int {
				if x.Role != y.Role {
					return strings.Compare(string(x.Role), string(y.Role))
				}
				return strings.Compare(x.Artifact, y.Artifact)
			})
		}
		if !reflect.DeepEqual(spec, r.Spec) {
			continue
		}
		if _, err := p.registry.Confirm(spec); err == nil {
			p.referBundle(spec)
			restored[id] = true
			if successor != "" && seals[successor].Spec.Supersedes == r.Spec.ID {
				order = append(order, successor)
			}
		}
	}
	if s.issuanceDemo() {
		for id, b := range s.financialCharges {
			if b.Workspace != w || b.Correction != demoReapproval {
				continue
			}
			v, _, err := s.financialChargeRecord(w, id)
			if err != nil || b.Supersedes != "" && !restored[id] {
				return false
			}
			if v.State == approvals.StatePending {
				e, err := s.checkFinancialChargeEvidence(w, id, b)
				if err != nil || b.Supersedes != "" {
					return false
				}
				prior, converted, err := s.supersededCharge(w, e.Input)
				if err != nil || converted || prior == "" || !restored[prior] || s.financialCharges[prior].Candidate != b.Candidate || s.financialCharges[prior].CandidateDigest != b.CandidateDigest {
					return false
				}
				old, _, err := s.financialChargeRecord(w, prior)
				if err != nil || old.State != approvals.StateSuperseded || old.Policy != v.Policy || v.Written.Before(old.Ended) {
					return false
				}
			}
		}
	}
	return true
}
