package server

import (
	"reflect"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

const (
	billRunOpIssue          = "issue_complete"
	reasonDocumentNotIssued = "document_not_issued"
	reasonDocumentMismatch  = "document_mismatch"
	billRunIssuedReview     = "approved"
	billRunIssuedModule     = "matching_approved"
)

var billRunIssueReasons = append(append([]string(nil), closingReasons...), reasonDocumentNotIssued, reasonDocumentMismatch, "adjustment_missing", "adjustment_superseded", "adjustment_pending")

type billRunIssueHandler struct {
	s *Server
}

func (s *Server) billRunIssueDefinitions() []commands.Definition {
	fields := []commands.Field{{Name: "contract", Type: commands.ID, Required: true}, {Name: "document", Type: commands.ID, Required: true}, {Name: "document_digest", Type: commands.ID, Required: true}}
	definition := commands.Definition{ID: billRunCommand + billRunOpIssue, Permission: commands.Permission{Action: gate.OperateClosing, Kind: gate.InstallationKind}, Mutating: true, Rationale: true,
		Fields: fields, Refusals: []commands.Code{commands.EvidenceStale}, Reasons: billRunIssueReasons, Handler: billRunIssueHandler{s: s}}
	schedule := definition
	schedule.ID = scheduleIssueCommand
	schedule.Handler = scheduleIssueHandler{s: s}
	schedule.Fields = append(fields, commands.Field{Name: "issue_at", Type: commands.Timestamp})
	auto := definition
	auto.ID = autoCommand
	auto.Handler = automationHandler{s}
	auto.Fields = []commands.Field{{Name: "contract", Type: commands.ID, Required: true}, {Name: "action", Type: commands.Enum, Required: true, Values: []string{"inspect", "accept", "confirm", "revoke", "probe", "configure"}}, {Name: "policy_digest", Type: commands.ID}}
	for _, name := range []string{"day", "hour", "minute", "company", "partner", "product", "tax"} {
		auto.Fields = append(auto.Fields, commands.Field{Name: name, Type: commands.Integer})
	}
	auto.Fields = append(auto.Fields, commands.Field{Name: "zone", Type: commands.Enum, Values: []string{"UTC", pacificZone}}, commands.Field{Name: "last", Type: commands.ID}, commands.Field{Name: "connection", Type: commands.ID}, commands.Field{Name: "send", Type: commands.Enum, Values: []string{"yes", "no"}}, commands.Field{Name: "delivery", Type: commands.Enum, Values: []string{"off", "aggregate", "lines"}}, commands.Field{Name: "draft_digest", Type: commands.ID})
	return []commands.Definition{definition, schedule, auto}
}

func (h billRunIssueHandler) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	return closingHandler{s: h.s, kind: billRunOpIssue}.Resolve(workspace, target)
}

func (h billRunIssueHandler) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	if !s.closingUsable() {
		return commands.Outcome{}, refuse(commands.DependencyUnavailable)
	}
	if s.answer.Kind() != identity.Human {
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	}
	ws, id, contract, document := ctx.Workspace, ctx.Target, ctx.Fields["contract"], ctx.Fields["document"]
	cycle, err := s.closing.registry.CycleOf(ws, id)
	if err != nil {
		return commands.Outcome{}, closingRefusal(err)
	}
	if err := s.issuedDocument(ws, ctx.User, id, cycle.Cycle.Period, contract, document, ctx.Fields["document_digest"]); err != nil {
		return commands.Outcome{}, err
	}
	now := s.clock().UTC().Round(0)
	if now.Before(s.closing.at) {
		now = s.closing.at
	}
	s.closing.at = now
	rec := closingRecord{V: closingRecordVersion, Op: closingOpItemComplete, Workspace: ws, Actor: ctx.User, At: now.Format(closingTimeFormat), Rationale: ctx.Rationale,
		CycleID: id, Contract: contract, Stage: closing.StageIssue, Evidence: &closingEvidenceRecord{Kind: closing.EvidenceInternal, Reference: document}}
	if _, err := encodeClosingRecord(rec); err != nil {
		return commands.Outcome{}, refuse(commands.InvalidRequest)
	}
	stale, err := s.issueEvidenceStale(ws, id, cycle.Cycle.Period, contract, document)
	if err != nil {
		return commands.Outcome{}, err
	}
	if stale {
		if s.closing.closed(ws, id) {
			return commands.Outcome{}, refuse(commands.PrerequisiteFailed, reasonRunClosed)
		}
		rec.Op, rec.Reason = closingOpItemReplace, reasonIssueEvidenceStale
	}
	if draft := s.financialIssuance.drafts[document]; draft.Application != nil && selfSetup(draft.Application.Configuration.Spec) {
		if stale {
			return commands.Outcome{}, refuse(commands.EvidenceStale)
		}
		if err := s.closing.registry.CheckComplete(ws, id, contract, closing.StageIssue, closing.Evidence{Kind: closing.EvidenceInternal, Reference: document}, closing.Actor{ID: ctx.User, Kind: closing.KindHuman}); err != nil {
			return commands.Outcome{}, closingRefusal(err)
		}
	}
	if err := s.issueSelfInvoice(ws, ctx.User, document); err != nil {
		return commands.Outcome{}, err
	}
	before := s.closingCycleSeq(ws, id)
	out, err := s.closing.apply(&rec, false)
	if err != nil {
		return commands.Outcome{}, closingRefusal(err)
	}
	done, err := closingHandler{s: s, kind: billRunOpIssue}.cycleDone(ctx, rec, out, out.cycle.Sequence != before)
	if err == nil {
		done.Fields["document"] = document
	}
	return done, err
}

func (s *Server) issuedDocument(workspace, actor, cycleID, period, contract, id, digest string) error {
	a := s.financialIssuance
	if s.cfg.Seed != SeedSample || a == nil {
		return refuse(commands.UnsupportedCapability)
	}
	if owned, ok := a.drafts[id]; !ok || owned.Workspace != workspace {
		return refuse(commands.PermissionDenied)
	}
	p, err := a.inspectDraftRecord(workspace, actor, id)
	if err != nil {
		return err
	}
	return s.validateIssueObservation(workspace, cycleID, period, contract, digest, p)
}
func (s *Server) validateIssueObservation(workspace, cycleID, period, contract, digest string, p financialDraftObservation) error {
	if p.Draft.Digest != digest {
		return refuse(commands.EvidenceStale)
	}
	if !p.HasReview || p.Review.State != billRunIssuedReview || p.Module != billRunIssuedModule {
		return refuse(commands.PrerequisiteFailed, reasonDocumentNotIssued)
	}
	source, err := draftOriginSource(p.Draft)
	if err != nil {
		return err
	}
	b := source.Basis
	if b.Workspace != workspace || b.Contract.WorkspaceID != workspace || b.Contract.ContractID != contract || b.Customer != b.Contract.CustomerID || b.Period != period {
		return refuse(commands.PrerequisiteFailed, reasonDocumentMismatch)
	}
	if s.pendingAdjustment(workspace, contract, period) {
		return correctionRefuse("adjustment_pending")
	}
	proof, err := s.adjustmentBinding(workspace, contract, period)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(proof, b.Adjustment) || proof != nil && (proof.Run != b.Candidate || proof.Digest != b.CandidateDigest || !sameAmount(proof.Total, b.Net)) {
		return correctionRefuse("adjustment_missing")
	}
	covered, err := s.issueCandidates(workspace, cycleID, contract, period)
	if err != nil {
		return err
	}
	if !coveredCandidate(covered, b.Candidate, b.CandidateDigest) {
		return refuse(commands.PrerequisiteFailed, reasonDocumentMismatch)
	}
	return nil
}

func (s *Server) issueCandidates(workspace, cycleID, contract, period string) ([]billRunCandidate, error) {
	if c := s.closing.close(workspace, cycleID); c != nil && c.State == closingCloseClosed {
		for _, customer := range c.Customers {
			if customer.Contract == contract {
				return customer.Candidates, nil
			}
		}
		return nil, nil
	}
	approve, err := s.closing.registry.Item(workspace, cycleID, contract, closing.StageApprove, time.Time{})
	if err != nil {
		return nil, closingRefusal(err)
	}
	if approve.State != closing.ItemDone {
		return nil, nil
	}
	current, ok, err := s.coverage(workspace, contract, period)
	if err != nil {
		return nil, refuse(commands.DependencyUnavailable)
	}
	if !ok {
		return nil, nil
	}
	return current, nil
}

func coveredCandidate(covered []billRunCandidate, candidate, digest string) bool {
	for _, c := range covered {
		if c.Candidate == candidate && c.CandidateDigest == digest {
			return true
		}
	}
	return false
}

func lastCompletion(v closing.ItemView) (closing.Evidence, bool) {
	if v.State != closing.ItemDone {
		return closing.Evidence{}, false
	}
	for index := len(v.History) - 1; index >= 0; index-- {
		if v.History[index].Kind == closing.EventCompleted {
			return v.History[index].Evidence, true
		}
	}
	return closing.Evidence{}, false
}

func (s *Server) documentCovered(workspace, document string, covered []billRunCandidate) bool {
	a := s.financialIssuance
	if a == nil {
		return false
	}
	p, ok := a.drafts[document]
	if !ok || p.Workspace != workspace {
		return false
	}
	source, err := draftOriginSource(p)
	if err != nil || !coveredCandidate(covered, source.Basis.Candidate, source.Basis.CandidateDigest) {
		return false
	}
	b := source.Basis
	if b.Schema == selfSchema {
		if _, err := a.selfSnapshot(p); err != nil {
			return false
		}
	}
	proof, err := s.adjustmentBinding(workspace, b.Contract.ContractID, b.Period)
	return err == nil && reflect.DeepEqual(proof, b.Adjustment) && (proof == nil || proof.Run == b.Candidate && proof.Digest == b.CandidateDigest && sameAmount(proof.Total, b.Net))
}

func (s *Server) issueEvidenceCurrent(workspace, cycleID string, customers []billRunCustomer) error {
	for _, customer := range customers {
		v, err := s.closing.registry.Item(workspace, cycleID, customer.Contract, closing.StageIssue, time.Time{})
		if err != nil {
			return refuse(commands.DependencyUnavailable)
		}
		evidence, done := lastCompletion(v)
		if done && !s.documentCovered(workspace, evidence.Reference, customer.Candidates) {
			if customer.Adjustment != nil {
				return correctionRefuse("adjustment_missing")
			}
			return refuse(commands.PrerequisiteFailed, reasonIssueEvidenceStale)
		}
	}
	return nil
}

func (s *Server) issueEvidenceStale(workspace, cycleID, period, contract, document string) (bool, error) {
	v, err := s.closing.registry.Item(workspace, cycleID, contract, closing.StageIssue, time.Time{})
	if err != nil {
		return false, closingRefusal(err)
	}
	evidence, done := lastCompletion(v)
	if !done || evidence.Reference == document {
		return false, nil
	}
	covered, err := s.issueCandidates(workspace, cycleID, contract, period)
	if err != nil {
		return false, err
	}
	return !s.documentCovered(workspace, evidence.Reference, covered), nil
}

func (h *closingHost) replaceIssue(rec *closingRecord, actor closing.Actor, replay bool) (closing.ItemView, error) {
	if rec.Evidence == nil || rec.Stage != closing.StageIssue {
		return closing.ItemView{}, closing.ErrInvalid
	}
	if err := h.replaceable(rec.Workspace, rec.CycleID, rec.Contract); err != nil {
		return closing.ItemView{}, err
	}
	if _, err := h.registry.Reopen(rec.Workspace, rec.CycleID, rec.Contract, rec.Stage, rec.Reason, actor); err != nil {
		return closing.ItemView{}, err
	}
	v, err := h.registry.Complete(rec.Workspace, rec.CycleID, rec.Contract, rec.Stage, closing.Evidence{Kind: rec.Evidence.Kind, Reference: rec.Evidence.Reference}, actor)
	if err != nil && !replay {
		h.failed = true
	}
	return v, err
}

func (h *closingHost) replaceable(workspace, cycleID, contract string) error {
	if h.closed(workspace, cycleID) {
		return closing.Refusal{Reason: reasonRunClosed}
	}
	cycle, err := h.registry.CycleOf(workspace, cycleID)
	if err != nil {
		return err
	}
	events, later := 0, false
	for _, st := range cycle.Stages {
		events += len(st.History)
		for _, target := range cycle.Targets {
			v, err := h.registry.Item(workspace, cycleID, target, st.Spec.Stage, time.Time{})
			if err != nil {
				return err
			}
			events += len(v.History)
			if target == contract && v.State == closing.ItemDone && closingStageAfter(st.Spec.Stage, closing.StageIssue, cycle.Stages) {
				later = true
			}
		}
	}
	if later {
		return closing.ErrConflict
	}
	if events+2 > closingLimits.History {
		return closing.ErrLimit
	}
	return nil
}

func closingStageAfter(stage, than string, stages []closing.StageView) bool {
	seen := false
	for _, st := range stages {
		if st.Spec.Stage == stage {
			return seen
		}
		if st.Spec.Stage == than {
			seen = true
		}
	}
	return false
}
