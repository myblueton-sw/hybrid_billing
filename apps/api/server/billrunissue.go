package server

import (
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

var billRunIssueReasons = append(append([]string(nil), closingReasons...), reasonDocumentNotIssued, reasonDocumentMismatch)

type billRunIssueHandler struct {
	s *Server
}

func (s *Server) billRunIssueDefinitions() []commands.Definition {
	fields := []commands.Field{{Name: "contract", Type: commands.ID, Required: true}, {Name: "document", Type: commands.ID, Required: true}, {Name: "document_digest", Type: commands.ID, Required: true}}
	return []commands.Definition{{ID: billRunCommand + billRunOpIssue, Permission: commands.Permission{Action: gate.OperateClosing, Kind: gate.InstallationKind}, Mutating: true, Rationale: true,
		Fields: fields, Refusals: []commands.Code{commands.EvidenceStale}, Reasons: billRunIssueReasons, Handler: billRunIssueHandler{s: s}}}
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
	covered, err := s.issueCovers(workspace, cycleID, contract, period, b.Candidate, b.CandidateDigest)
	if err != nil {
		return err
	}
	if !covered {
		return refuse(commands.PrerequisiteFailed, reasonDocumentMismatch)
	}
	return nil
}

func (s *Server) issueCovers(workspace, cycleID, contract, period, candidate, digest string) (bool, error) {
	var covered []billRunCandidate
	if c := s.closing.close(workspace, cycleID); c != nil && c.State == closingCloseClosed {
		for _, customer := range c.Customers {
			if customer.Contract == contract {
				covered = customer.Candidates
			}
		}
	} else {
		approve, err := s.closing.registry.Item(workspace, cycleID, contract, closing.StageApprove, time.Time{})
		if err != nil {
			return false, closingRefusal(err)
		}
		if approve.State != closing.ItemDone {
			return false, nil
		}
		current, ok, err := s.coverage(workspace, contract, period)
		if err != nil {
			return false, refuse(commands.DependencyUnavailable)
		}
		if ok {
			covered = current
		}
	}
	return coveredCandidate(covered, candidate, digest), nil
}

func coveredCandidate(covered []billRunCandidate, candidate, digest string) bool {
	for _, c := range covered {
		if c.Candidate == candidate && c.CandidateDigest == digest {
			return true
		}
	}
	return false
}

func (s *Server) issueEvidenceCurrent(workspace, cycleID string, customers []billRunCustomer) error {
	for _, customer := range customers {
		v, err := s.closing.registry.Item(workspace, cycleID, customer.Contract, closing.StageIssue, time.Time{})
		if err != nil {
			return refuse(commands.DependencyUnavailable)
		}
		if v.State != closing.ItemDone || len(v.History) == 0 {
			continue
		}
		current := false
		if a := s.financialIssuance; a != nil {
			if p, ok := a.drafts[v.History[len(v.History)-1].Evidence.Reference]; ok && p.Workspace == workspace {
				if source, err := draftOriginSource(p); err == nil {
					current = coveredCandidate(customer.Candidates, source.Basis.Candidate, source.Basis.CandidateDigest)
				}
			}
		}
		if !current {
			return refuse(commands.PrerequisiteFailed, reasonIssueEvidenceStale)
		}
	}
	return nil
}
