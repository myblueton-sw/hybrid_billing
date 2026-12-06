package server

import (
	"errors"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
)

var stageProposalStores = []fallibleProposalStore{
	{name: "pricing_template_proposals", prefix: "pricing_template", rechecked: true, tally: pricingTemplateTally},
	{name: "charge_binding_proposals", prefix: "charge_binding", rechecked: true, tally: chargeBindingTally},
	{name: "formula_policy_proposals", prefix: "formula_policy", rechecked: true, tally: formulaPolicyTally},
	{name: "formula_authority_proposals", prefix: "formula_authority", rechecked: true, tally: formulaAuthorityTally},
	{name: "fx_policy_approval_policy_proposals", prefix: "fx_policy_approval_policy", rechecked: true, tally: fxPolicyPolicyTally},
	{name: "fx_snapshot_approval_policy_proposals", prefix: "fx_snapshot_approval_policy", rechecked: true, tally: fxSnapshotPolicyTally},
	{name: "fx_policy_approval_authority_proposals", prefix: "fx_policy_approval_authority", rechecked: true, tally: fxPolicyAuthorityTally},
	{name: "fx_snapshot_approval_authority_proposals", prefix: "fx_snapshot_approval_authority", rechecked: true, tally: fxSnapshotAuthorityTally},
	{name: "formula_approval_requests", prefix: "formula", rechecked: true, tally: formulaRequestTally},
	{name: "fx_approval_requests", prefix: "fx", rechecked: true, tally: fxRequestTally},
}

func pricingKindTally(s *Server, kind, fault string) (map[string]int, error) {
	out := map[string]int{}
	if s.chargeProducer == nil || s.chargeProducer.pricingPolicies == nil {
		return out, nil
	}
	if s.faulty(fault) {
		return nil, gate.ErrUnavailable
	}
	records, err := s.chargeProducer.pricingPolicies.Records(s.bootWorkspace)
	if err != nil {
		return nil, err
	}
	for _, record := range records {
		if record.State == pricingpolicy.Pending && pricingKindOf(record) == kind {
			out[record.Proposal.Proposer]++
		}
	}
	return out, nil
}

func pricingTemplateTally(s *Server) (map[string]int, error) {
	return pricingKindTally(s, pricingpolicy.KindTemplate, "pricing-template-impact")
}

func chargeBindingTally(s *Server) (map[string]int, error) {
	return pricingKindTally(s, pricingpolicy.KindBinding, "charge-binding-impact")
}

func stagePolicyTally(s *Server, stage financialPolicyStage, fault string) (map[string]int, error) {
	out := map[string]int{}
	if s.cfg.Seed != SeedSample {
		return out, nil
	}
	domain, err := s.financialPolicyDomain(stage)
	if err != nil || s.approvals == nil || domain.bindings == nil || s.faulty(fault) {
		return nil, gate.ErrUnavailable
	}
	for id := range domain.bindings {
		record, _, err := s.financialPolicyRecordForStage(s.bootWorkspace, id, stage)
		if err != nil {
			return nil, err
		}
		if record.State == approvals.StatePending {
			out[record.Proposer]++
		}
	}
	return out, nil
}

func stageAuthorityTally(s *Server, stage financialPolicyStage, fault string) (map[string]int, error) {
	out := map[string]int{}
	if s.cfg.Seed != SeedSample {
		return out, nil
	}
	domain, err := s.financialAuthorityDomain(stage)
	if err != nil || s.approvals == nil || domain.bindings == nil || s.faulty(fault) {
		return nil, gate.ErrUnavailable
	}
	for id := range domain.bindings {
		record, err := s.financialAuthorityRecordForStage(s.bootWorkspace, id, stage)
		if err != nil {
			return nil, err
		}
		if record.proposal.State == approvals.StatePending {
			out[record.proposal.Proposer]++
		}
	}
	return out, nil
}

func formulaPolicyTally(s *Server) (map[string]int, error) {
	return stagePolicyTally(s, formulaPolicyStage, "formula-policy-impact")
}

func fxPolicyPolicyTally(s *Server) (map[string]int, error) {
	return stagePolicyTally(s, fxPolicyStage, "fx-policy-policy-impact")
}

func fxSnapshotPolicyTally(s *Server) (map[string]int, error) {
	return stagePolicyTally(s, fxSnapshotStage, "fx-snapshot-policy-impact")
}

func formulaAuthorityTally(s *Server) (map[string]int, error) {
	return stageAuthorityTally(s, formulaPolicyStage, "formula-authority-impact")
}

func fxPolicyAuthorityTally(s *Server) (map[string]int, error) {
	return stageAuthorityTally(s, fxPolicyStage, "fx-policy-authority-impact")
}

func fxSnapshotAuthorityTally(s *Server) (map[string]int, error) {
	return stageAuthorityTally(s, fxSnapshotStage, "fx-snapshot-authority-impact")
}

func pendingRequestTally(s *Server, stages map[string]bool, requests []string) (map[string]int, error) {
	out, seen := map[string]int{}, map[string]bool{}
	for _, id := range requests {
		if seen[id] {
			continue
		}
		seen[id] = true
		request, err := s.approvals.RequestOf(s.bootWorkspace, id)
		if errors.Is(err, approvals.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if stages[request.Subject.Stage] && request.State == approvals.StatePending {
			out[request.Requester]++
		}
	}
	return out, nil
}

func formulaRequestTally(s *Server) (map[string]int, error) {
	if s.formula == nil || s.approvals == nil {
		return map[string]int{}, nil
	}
	if s.faulty("formula-request-impact") {
		return nil, gate.ErrUnavailable
	}
	registry, ws, page := s.formula.registry, s.bootWorkspace, s.cfg.Access.FormulaPage
	requests := []string{}
	for after := ""; ; {
		sets, err := registry.Sets(ws, after, page)
		if err != nil {
			return nil, err
		}
		for _, set := range sets {
			for number := 0; ; {
				listed, err := registry.Revisions(ws, set.Set, number, page)
				if err != nil {
					return nil, err
				}
				for _, revision := range listed {
					view, err := registry.Revision(ws, set.Set, revision.Number)
					if err != nil {
						return nil, err
					}
					if view.Impact != nil {
						requests = append(requests, formulaRequestID(view.Impact.Subject))
					}
					number = revision.Number
				}
				if len(listed) < page {
					break
				}
			}
			after = set.Set
		}
		if len(sets) < page {
			break
		}
	}
	return pendingRequestTally(s, map[string]bool{approvals.StageFormula: true}, requests)
}

func fxRequestTally(s *Server) (map[string]int, error) {
	if s.fx == nil || s.approvals == nil {
		return map[string]int{}, nil
	}
	if s.faulty("fx-request-impact") {
		return nil, gate.ErrUnavailable
	}
	registry, ws, page := s.fx.registry, s.bootWorkspace, s.cfg.Access.FXPage
	requests := []string{}
	for after := ""; ; {
		policies, err := registry.Policies(ws, after, page)
		if err != nil {
			return nil, err
		}
		for _, listed := range policies {
			policy, err := registry.Policy(ws, listed.ID)
			if err != nil {
				return nil, err
			}
			for _, version := range policy.Versions {
				if version.Request != nil {
					requests = append(requests, version.Request.Request)
				}
			}
			after = listed.ID
		}
		if len(policies) < page {
			break
		}
	}
	for after := ""; ; {
		snapshots, err := registry.Snapshots(ws, after, page)
		if err != nil {
			return nil, err
		}
		for _, listed := range snapshots {
			snapshot, err := registry.Snapshot(ws, listed.ID)
			if err != nil {
				return nil, err
			}
			if snapshot.Request != nil {
				requests = append(requests, snapshot.Request.Request)
			}
			after = listed.ID
		}
		if len(snapshots) < page {
			break
		}
	}
	return pendingRequestTally(s, map[string]bool{approvals.StageFXPolicy: true, approvals.StageFXSnapshot: true}, requests)
}
