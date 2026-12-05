package server

import (
	"errors"

	"github.com/myblueton-sw/hybrid_billing/modules/formula"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

var errFormulaUnbound = errors.New("formula revision cannot be bound")

type formulaPricing struct{ s *Server }

func (f formulaPricing) Revisions(workspace string, profile decimal.Profile, policy rating.Policy) ([]rating.FormulaRevision, error) {
	s, out := f.s, []rating.FormulaRevision{}
	seen := map[formulaRevisionKey]bool{}
	for _, rule := range policy.Rules {
		if rule.Formula == nil {
			continue
		}
		if s.formula == nil || workspace != s.bootWorkspace {
			return nil, errFormulaUnbound
		}
		ref, registry := *rule.Formula, s.formula.registry
		key := formulaRevisionKey{workspace, ref.Set, ref.Revision}
		if seen[key] {
			continue
		}
		seen[key] = true
		view, err := registry.Revision(workspace, ref.Set, ref.Revision)
		if err != nil || view.Digest != ref.Digest || view.State != formula.StateApprovalRecorded && view.State != formula.StateActive {
			return nil, errFormulaUnbound
		}
		active, aerr := registry.Active(workspace, ref.Set)
		content, cerr := registry.Content(workspace, ref.Set, ref.Revision)
		if aerr != nil || cerr != nil {
			return nil, errFormulaUnbound
		}
		compiled, findings, err := formula.Compile(profile, view.Limits, content)
		if err != nil || len(findings) > 0 || compiled == nil {
			return nil, errFormulaUnbound
		}
		out = append(out, rating.FormulaRevision{Set: ref.Set, Revision: ref.Revision, Digest: ref.Digest, Epoch: active.Epoch, Compiled: compiled})
	}
	return out, nil
}

func (s *Server) formulaBoundElsewhere(workspace, set string, number int) (bool, error) {
	if s.chargeProducer == nil || s.chargeProducer.pricingPolicies == nil {
		return false, nil
	}
	policies := s.chargeProducer.pricingPolicies
	records, err := policies.Records(workspace)
	if err != nil {
		return false, err
	}
	for _, record := range records {
		if record.State != pricingpolicy.Approved {
			continue
		}
		for _, rule := range record.Proposal.Spec.Policy.Rules {
			if rule.Formula != nil && rule.Formula.Set == set && rule.Formula.Revision != number {
				return true, nil
			}
		}
	}
	return false, nil
}
