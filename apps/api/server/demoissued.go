package server

import (
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
)

const demoReapproval = "demo_reapproval"

func demoCorrection(renewal, correction string) (string, bool) {
	if correction == demoReapproval {
		return string(evidence.Recalculated), renewal == string(evidence.Recalculated)
	}
	return correction, renewal == ""
}

func (s *Server) demoRenewal(ws string, in chargeInput, digest string) string {
	if !s.issuanceDemo() || ws != SampleWorkspace || in.Workspace != ws || in.FX != nil || s.preserve == nil || s.chargeProducer == nil {
		return ""
	}
	id, _, err := s.supersededCharge(ws, in)
	if err != nil {
		return "blocked"
	}
	if id == "" {
		return ""
	}
	v, prior, err := s.financialChargeRecord(ws, id)
	if err != nil {
		return "blocked"
	}
	if prior.Candidate != in.ID {
		return ""
	}
	c, err := s.chargeProducer.candidates.read(ws, in.ID)
	if err != nil || prior.CandidateDigest != digest || c.Digest != digest || !s.selfConfiguration(ws, c) || !s.closingUsable() {
		return "blocked"
	}
	policy, err := s.currentOwnedFinancialPolicyLocked(ws)
	if err != nil || !expiredDemoApproval(v, policy, s.clock()) {
		return "blocked"
	}
	b := in.Normalized.Binding
	cycle := closingCyclePrefix + b.Period
	if s.closing.closed(ws, cycle) || s.selfReserved(ws, c) || s.adjustmentPrepared(ws, c) || s.pendingAdjustment(ws, b.Contract, b.Period) || s.adjustments.active(ws, b.Contract, b.Period) != nil {
		return "blocked"
	}
	item, err := s.closing.registry.Item(ws, cycle, b.Contract, closing.StageIssue, time.Time{})
	if err != nil {
		return "blocked"
	}
	if _, done := lastCompletion(item); done {
		return "blocked"
	}
	return string(evidence.Recalculated)
}

func expiredDemoApproval(v approvals.RequestView, p approvals.Policy, now time.Time) bool {
	return (v.State == approvals.StateApproved || v.State == approvals.StateSuperseded) && !v.ApprovedAt.IsZero() && v.Policy == p.Revision && p.Validity > 0 && now.Sub(v.ApprovedAt) > p.Validity
}

func (s *Server) demoIssuedFields(f map[string]string, p financialDraftObservation) {
	if !s.issuanceDemo() || !s.closingUsable() || s.held() || !p.HasReview || p.Review.State != billRunIssuedReview || p.Module != billRunIssuedModule || p.Draft.Workspace != SampleWorkspace || p.Draft.Application == nil || !selfSetup(p.Draft.Application.Configuration.Spec) {
		return
	}
	b := p.Draft.Application.Source.Basis
	item, err := s.closing.registry.Item(SampleWorkspace, closingCyclePrefix+b.Period, b.Contract.ContractID, closing.StageIssue, time.Time{})
	if err != nil {
		return
	}
	ref, done := lastCompletion(item)
	if !done || ref.Kind != closing.EvidenceInternal || ref.Reference != p.Draft.Spec.ID {
		return
	}
	snap, err := s.financialIssuance.selfSnapshot(p.Draft)
	if err == nil {
		f["self_number"] = snap.Number
		f["self_issued"] = snap.IssuedAt.UTC().Format(time.DateOnly)
	}
}
