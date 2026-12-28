package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strconv"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
)

const (
	reasonUnknownContract    = "unknown_contract"
	reasonApprovalNotReady   = "approval_not_current"
	reasonStageUnavailable   = "stage_not_available"
	reasonRunClosed          = "run_closed"
	reasonClosePending       = "close_pending"
	reasonCustomerHeld       = "customer_held"
	reasonNotReady           = "not_ready"
	reasonNoCustomers        = "no_customers"
	reasonIssueEvidenceStale = "issue_evidence_stale"
)

var closingCycleStages = []string{closing.StageApprove, closing.StageIssue, closing.StageDeliver, closing.StageSettle}

type closingCandidateRef struct {
	id     string
	digest string
	view   chargeCandidate
}

func (s *Server) currentCandidates(workspace, contract, profile, period string) ([]closingCandidateRef, error) {
	current, _, err := s.periodCandidates(workspace, contract, profile, period)
	return current, err
}

func (s *Server) periodCandidates(workspace, contract, profile, period string) ([]closingCandidateRef, []closingCandidateRef, error) {
	p := s.chargeProducer
	if p == nil || profile == "" {
		return nil, nil, nil
	}
	type found struct {
		id     string
		record chargeRecord
	}
	var matched []found
	store := &p.candidates
	store.mu.Lock()
	retired := store.retired
	for key, record := range store.records {
		if key[0] == workspace && record.use.contract == contract && record.use.profile == profile {
			matched = append(matched, found{key[1], record})
		}
	}
	store.mu.Unlock()
	sort.Slice(matched, func(a, b int) bool { return matched[a].id < matched[b].id })
	out, stale := []closingCandidateRef{}, []closingCandidateRef{}
	for _, m := range matched {
		v, err := decodeCandidate(m.record)
		if err != nil {
			return nil, nil, err
		}
		if v.Envelope.Input.Normalized.Binding.Period != period {
			continue
		}
		live, err := candidateLive(workspace, m.record.use, retired, p.pricingPolicies.Record)
		if err != nil {
			return nil, nil, err
		}
		ref := closingCandidateRef{id: m.id, digest: m.record.digest, view: v}
		if !live {
			stale = append(stale, ref)
			continue
		}
		out = append(out, ref)
	}
	return out, stale, nil
}

func (s *Server) coveringApproval(workspace string, candidate closingCandidateRef) (billRunCandidate, bool) {
	ids := []string{}
	for id, b := range s.financialCharges {
		if b.Workspace == workspace && b.Candidate == candidate.id && b.CandidateDigest == candidate.digest {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		v, b, err := s.financialChargeRecord(workspace, id)
		if err != nil || v.State != approvals.StateApproved {
			continue
		}
		if _, err := s.checkFinancialChargeEvidence(workspace, id, b); err != nil {
			continue
		}
		return billRunCandidate{Candidate: candidate.id, CandidateDigest: candidate.digest, Approval: id, ApprovalDigest: v.Digest}, true
	}
	return billRunCandidate{}, false
}

func (s *Server) coverage(workspace, contract, period string) ([]billRunCandidate, bool, error) {
	meta := s.contracts.get(workspace, contract)
	if meta == nil {
		return nil, false, nil
	}
	current, err := s.currentCandidates(workspace, contract, meta.profile, period)
	if err != nil || len(current) == 0 {
		return nil, false, err
	}
	out := []billRunCandidate{}
	for _, c := range current {
		covered, ok := s.coveringApproval(workspace, c)
		if !ok {
			return nil, false, nil
		}
		out = append(out, covered)
	}
	return out, true, nil
}

func billRunDigest(customers []billRunCustomer) string {
	data, _ := json.Marshal(customers)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (s *Server) billRunSnapshot(workspace string, cycle closing.CycleView) ([]billRunCustomer, error) {
	if err := s.adjustmentCloseGate(workspace, cycle.Cycle.Period); err != nil {
		return nil, err
	}
	h := s.closing
	targets := append([]string(nil), cycle.Targets...)
	sort.Strings(targets)
	if len(targets) == 0 {
		return nil, refuse(commands.PrerequisiteFailed, reasonNoCustomers)
	}
	items := map[[2]string]closing.ItemView{}
	for _, target := range targets {
		for _, st := range cycle.Stages {
			v, err := h.registry.Item(workspace, cycle.Cycle.ID, target, st.Spec.Stage, time.Time{})
			if err != nil {
				return nil, refuse(commands.DependencyUnavailable)
			}
			items[[2]string{target, st.Spec.Stage}] = v
		}
	}
	for _, target := range targets {
		for _, st := range cycle.Stages {
			if items[[2]string{target, st.Spec.Stage}].State == closing.ItemHeld {
				return nil, refuse(commands.PrerequisiteFailed, reasonCustomerHeld)
			}
		}
	}
	for _, target := range targets {
		if items[[2]string{target, closing.StageApprove}].Waiver != nil {
			return nil, refuse(commands.PrerequisiteFailed, closing.RefusalWaiverPending)
		}
	}
	out := []billRunCustomer{}
	for _, target := range targets {
		proof, err := s.adjustmentBinding(workspace, target, cycle.Cycle.Period)
		if err != nil {
			return nil, err
		}
		switch items[[2]string{target, closing.StageApprove}].State {
		case closing.ItemWaived:
			out = append(out, billRunCustomer{Contract: target, State: closingCustomerWaived})
			continue
		case closing.ItemDone:
			candidates, ok, err := s.coverage(workspace, target, cycle.Cycle.Period)
			if err != nil {
				return nil, refuse(commands.DependencyUnavailable)
			}
			if ok {
				if proof != nil && !coveredCandidate(candidates, proof.Run, proof.Digest) {
					return nil, correctionRefuse("adjustment_missing")
				}
				out = append(out, billRunCustomer{Contract: target, State: closingCustomerApproved, Candidates: candidates, Adjustment: proof})
				continue
			}
		}
		return nil, refuse(commands.PrerequisiteFailed, reasonNotReady)
	}
	if err := s.issueEvidenceCurrent(workspace, cycle.Cycle.ID, out); err != nil {
		return nil, err
	}
	return out, nil
}

func (h closingHandler) billRun(ctx commands.Context, rec closingRecord) (commands.Outcome, error) {
	s := h.s
	ws, id := ctx.Workspace, ctx.Target
	c := s.closing
	current := c.close(ws, id)
	if current != nil && current.State == closingCloseClosed {
		if h.kind == billRunOpApprove && current.Approver == ctx.User && ctx.Fields["digest"] == current.Digest {
			return h.closeOutcome(current), nil
		}
		return commands.Outcome{}, refuse(commands.PrerequisiteFailed, reasonRunClosed)
	}
	cycle, err := c.registry.CycleOf(ws, id)
	if err != nil {
		return commands.Outcome{}, closingRefusal(err)
	}
	rec.CycleID, rec.Period = id, cycle.Cycle.Period
	switch h.kind {
	case billRunOpPropose:
		customers, err := s.billRunSnapshot(ws, cycle)
		if err != nil {
			return commands.Outcome{}, err
		}
		digest := billRunDigest(customers)
		if current != nil {
			if current.Proposer == ctx.User && current.Digest == digest {
				return h.closeOutcome(current), nil
			}
			return commands.Outcome{}, refuse(commands.PrerequisiteFailed, reasonClosePending)
		}
		rec.Digest, rec.Customers = digest, customers
	case billRunOpApprove:
		switch {
		case current == nil:
			return commands.Outcome{}, refuse(commands.PrerequisiteFailed, closing.RefusalNotPending)
		case current.Proposer == ctx.User:
			return commands.Outcome{}, refuse(commands.SelfApprovalDenied)
		case current.Digest != ctx.Fields["digest"]:
			return commands.Outcome{}, refuse(commands.EvidenceStale)
		}
		customers, err := s.billRunSnapshot(ws, cycle)
		if failure, ok := err.(*commands.Failure); ok && (failure.Code == commands.DependencyUnavailable || adjustmentBlocked(err)) {
			return commands.Outcome{}, err
		}
		if err != nil || billRunDigest(customers) != current.Digest {
			return commands.Outcome{}, refuse(commands.EvidenceStale)
		}
		rec.Digest = current.Digest
	default:
		switch {
		case current == nil:
			return commands.Outcome{}, refuse(commands.PrerequisiteFailed, closing.RefusalNotPending)
		case current.Proposer != ctx.User:
			return commands.Outcome{}, refuse(commands.PrerequisiteFailed, closing.RefusalNotRequester)
		}
		rec.Digest = current.Digest
	}
	if err := c.applyClose(rec); err != nil {
		return commands.Outcome{}, refuse(commands.InternalError)
	}
	if err := c.append(recordClosingClose, rec); err != nil {
		s.log.Error("closing_journal_failed", "kind", h.kind, "error", err.Error())
		return commands.Outcome{}, refuse(commands.DependencyUnavailable)
	}
	after := c.close(ws, id)
	s.log.Info("bill_run_close", "kind", h.kind, "cycle", id, "user", ctx.User, "digest", rec.Digest)
	if after == nil {
		return commands.Outcome{ResultRevision: s.Next(), BusinessState: "withdrawn", Fields: map[string]string{"cycle": id, "state": "withdrawn", "digest": rec.Digest}}, nil
	}
	return h.closeOutcome(after), nil
}

func (h closingHandler) closeOutcome(c *billRunClose) commands.Outcome {
	fields := map[string]string{"cycle": c.Cycle, "period": c.Period, "state": c.State, "digest": c.Digest, "proposer": c.Proposer, "customers": strconv.Itoa(len(c.Customers))}
	if c.Approver != "" {
		fields["approver"] = c.Approver
	}
	return commands.Outcome{ResultRevision: h.s.Next(), BusinessState: c.State, Fields: fields}
}
