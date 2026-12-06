package server

import (
	"crypto/sha256"
	"errors"
	"maps"
	"slices"
	"strconv"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/formula"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

const (
	formulaRequestApproval = "request_approval"
	formulaApprove         = "approve"
	formulaReject          = "reject"
	formulaRequested       = "approval_requested"
	formulaRequestPrefix   = "formula-"
	formulaTargetPrefix    = "frev-"
	requesterRevoked       = "requester_revoked"
)

var (
	formulaRequired   = []string{"input", "result", "rule"}
	formulaRejections = []string{"incorrect_amount", "missing_evidence", "other", "policy_violation"}
)

func formulaRequestID(subject string) string { return formulaRequestPrefix + subject[:32] }

func formulaApprovalTarget(set string, revision int) string {
	p := formulaPrinter{sum: sha256.New()}
	p.field(set)
	p.field(strconv.Itoa(revision))
	return formulaTargetPrefix + p.hex()[:40]
}

func formulaEvidence(view formula.RevisionView) map[string]string {
	impact := view.Impact.Impact
	return map[string]string{"input": impact.ManifestDigest, "result": impact.ResultDigest, "rule": view.Digest}
}

func formulaApprovalError(err error) error {
	var failure *commands.Failure
	var refusal approvals.Refusal
	switch {
	case errors.As(err, &failure):
		return err
	case errors.As(err, &refusal):
		switch refusal.Reason {
		case approvals.ReasonSelfApproval:
			return refuse(commands.SelfApprovalDenied)
		case approvals.ReasonAINotAllowed, approvals.ReasonNoAuthority:
			return refuse(commands.PermissionDenied)
		case approvals.ReasonNoPolicy:
			return refuse(commands.PrerequisiteFailed)
		}
		return refuse(commands.InvalidStage)
	case errors.Is(err, approvals.ErrNotFound), errors.Is(err, approvals.ErrConflict):
		return refuse(commands.EvidenceStale)
	case errors.Is(err, approvals.ErrInvalid):
		return refuse(commands.InvalidRequest)
	case errors.Is(err, approvals.ErrRejected), errors.Is(err, approvals.ErrLimit):
		return refuse(commands.PrerequisiteFailed)
	}
	return mapFormula(err)
}

type formulaLimit struct {
	id, approver, limit string
}

func (s *Server) formulaHeldLimits(workspace, currency string) ([]formulaLimit, error) {
	if len(s.formulaAuthorities) > 100 {
		return nil, approvals.ErrLimit
	}
	out := []formulaLimit{}
	for _, id := range slices.Sorted(maps.Keys(s.formulaAuthorities)) {
		record, err := s.financialAuthorityRecordForStage(workspace, id, formulaPolicyStage)
		if err != nil {
			return nil, err
		}
		a := record.proposal.Proposal.Authority
		if record.proposal.State != approvals.StateConfirmed || a.Currency != currency {
			continue
		}
		if s.approvals.CheckAuthorityCoverage(workspace, a.ID, a.Approver, approvals.StageFormula, currency, a.Limit) == nil {
			out = append(out, formulaLimit{a.ID, a.Approver, a.Limit})
		}
	}
	return out, nil
}

func (s *Server) formulaTopLimit(workspace, currency string) (string, error) {
	held, err := s.formulaHeldLimits(workspace, currency)
	if err != nil {
		return "", err
	}
	for _, candidate := range held {
		top := true
		for _, other := range held {
			top = top && s.approvals.CheckAuthorityCoverage(workspace, candidate.id, candidate.approver, approvals.StageFormula, currency, other.limit) == nil
		}
		if top {
			return candidate.limit, nil
		}
	}
	return "", refuse(commands.PrerequisiteFailed)
}

func (s *Server) formulaRequestLive(workspace string, approval *formula.Approval) bool {
	view, err := s.approvals.RequestOf(workspace, approval.Request)
	if err != nil || view.State != approvals.StateApproved || view.Subject.Stage != approvals.StageFormula {
		return false
	}
	policy, err := s.approvals.PolicyOf(workspace, approvals.StageFormula)
	return err == nil && policy.Revision == view.Policy && s.clock().Sub(view.ApprovedAt) <= policy.Validity
}

func (h formulaHandler) revisionFor(ctx commands.Context) (formula.RevisionView, formula.ActiveView, error) {
	s, f := h.s, ctx.Fields
	number, err := strconv.Atoi(f["revision"])
	if err != nil || number < 1 {
		return formula.RevisionView{}, formula.ActiveView{}, refuse(commands.InvalidRequest, "revision")
	}
	if s.approvals == nil {
		return formula.RevisionView{}, formula.ActiveView{}, refuse(commands.PrerequisiteFailed)
	}
	view, err := s.formula.registry.Revision(ctx.Workspace, f["set"], number)
	if err != nil {
		return view, formula.ActiveView{}, err
	}
	active, err := s.formula.registry.Active(ctx.Workspace, f["set"])
	if err != nil {
		return view, active, err
	}
	if view.Impact == nil {
		return view, active, refuse(commands.PrerequisiteFailed, "revision")
	}
	if f["subject_digest"] != view.Impact.Subject {
		return view, active, refuse(commands.EvidenceStale)
	}
	return view, active, nil
}

func (h formulaHandler) requestApproval(ctx commands.Context) (map[string]string, error) {
	s, ws := h.s, ctx.Workspace
	view, active, err := h.revisionFor(ctx)
	if err != nil {
		return nil, err
	}
	impact := view.Impact.Impact
	if impact.Requester != ctx.User {
		return nil, refuse(commands.PermissionDenied)
	}
	if view.State == formula.StateApprovalRecorded {
		if s.formulaRequestLive(ws, view.Impact.Approval) {
			return nil, refuse(commands.InvalidStage)
		}
		if err := s.formulaWrite(ctx.User, ctx.Rationale, func(r *formula.Registry) (err error) {
			view, err = r.ResetApproval(ws, view.Set, view.Number, ctx.User)
			return err
		}); err != nil {
			return nil, err
		}
	}
	if view.State != formula.StateImpactRecorded || impact.Epoch != active.Epoch || impact.Coverage != formula.CoverageFull || impact.Failed != 0 || impact.WithoutValue != 0 {
		return nil, refuse(commands.PrerequisiteFailed, "revision")
	}
	pairs, err := s.chargeProducer.candidates.formulaPairs(ws, view.Set)
	if err != nil {
		return nil, refuse(commands.DependencyUnavailable)
	}
	if formulaManifestDigest(ws, view.Set, view.Number, impact.Epoch, pairs) != impact.ManifestDigest {
		return nil, refuse(commands.EvidenceStale)
	}
	policy, err := s.approvals.PolicyOf(ws, approvals.StageFormula)
	if err != nil {
		return nil, refuse(commands.PrerequisiteFailed)
	}
	if !slices.Equal(policy.Required, formulaRequired) {
		return nil, refuse(commands.PrerequisiteFailed)
	}
	limit, err := s.formulaTopLimit(ws, impact.Currency)
	if err != nil {
		return nil, formulaApprovalError(err)
	}
	if prior, err := s.approvals.RequestOf(ws, formulaRequestID(view.Impact.Subject)); err == nil && prior.State == approvals.StateRejected {
		return nil, refuse(commands.PrerequisiteFailed, "revision")
	}
	evidence := formulaEvidence(view)
	subject := approvals.Subject{ID: formulaRequestID(view.Impact.Subject), Stage: approvals.StageFormula, Target: formulaApprovalTarget(view.Set, view.Number),
		Author: view.Author, Digests: map[string]string{}, Amount: limit, Currency: impact.Currency}
	for _, kind := range policy.Required {
		subject.Digests[kind] = evidence[kind]
	}
	request, err := s.approvals.Request(ws, subject, approvals.Actor{ID: ctx.User, Kind: approvals.KindHuman})
	if err != nil {
		return nil, formulaApprovalError(err)
	}
	return map[string]string{"set": view.Set, "revision": strconv.Itoa(view.Number), "state": formulaRequested, "revision_state": view.State, "request": subject.ID,
		"request_state": request.State, "request_digest": request.Digest, "policy_revision": strconv.Itoa(request.Policy), "amount": request.Subject.Amount,
		"currency": request.Subject.Currency, "subject_digest": view.Impact.Subject}, nil
}

func (h formulaHandler) decide(ctx commands.Context) (map[string]string, error) {
	s, ws := h.s, ctx.Workspace
	view, _, err := h.revisionFor(ctx)
	if err != nil {
		return nil, err
	}
	id := formulaRequestID(view.Impact.Subject)
	request, err := s.approvals.RequestOf(ws, id)
	if err != nil || request.Subject.Stage != approvals.StageFormula || request.Subject.Target != formulaApprovalTarget(view.Set, view.Number) {
		return nil, refuse(commands.EvidenceStale)
	}
	if view.State != formula.StateImpactRecorded && view.State != formula.StateApprovalRecorded {
		return nil, refuse(commands.PrerequisiteFailed, "revision")
	}
	decision := approvals.Decision{Verdict: approvals.VerdictApprove}
	if h.kind == formulaReject {
		decision = approvals.Decision{Verdict: approvals.VerdictReject, Reason: ctx.Fields["reason"]}
	} else if !s.holdsRight(request.Requester, gate.RunFormulaImpact, s.clock()) {
		return nil, refuse(commands.PrerequisiteFailed, requesterRevoked)
	}
	request, err = s.approvals.Decide(ws, id, decision, approvals.Actor{ID: ctx.User, Kind: approvals.KindHuman})
	if err != nil {
		return nil, formulaApprovalError(err)
	}
	if request.State == approvals.StateApproved && view.State == formula.StateImpactRecorded {
		approval := formula.Approval{Request: id, RequestDigest: request.Digest, Policy: approvals.StageFormula + "-r" + strconv.Itoa(request.Policy),
			Requester: request.Requester, Subject: view.Impact.Subject, Amount: request.Subject.Amount}
		for _, decided := range request.Decisions {
			if decided.Decision.Verdict == approvals.VerdictApprove {
				approval.Approvers = append(approval.Approvers, decided.Actor)
			}
		}
		if err := s.formulaWrite(ctx.User, ctx.Rationale, func(r *formula.Registry) (err error) {
			view, err = r.RecordApproval(ws, view.Set, view.Number, approval)
			return err
		}); err != nil {
			return nil, err
		}
	}
	return map[string]string{"set": view.Set, "revision": strconv.Itoa(view.Number), "state": view.State, "request": id, "request_state": request.State,
		"amount": request.Subject.Amount, "currency": request.Subject.Currency, "subject_digest": view.Impact.Subject}, nil
}

func supersedingWithdrawer(request approvals.RequestView) approvals.Actor {
	return approvals.Actor{ID: request.Requester, Kind: approvals.KindHuman}
}

func (s *Server) supersedeFormulaRequest(workspace, subject string) {
	if s.approvals == nil || subject == "" {
		return
	}
	request, err := s.approvals.RequestOf(workspace, formulaRequestID(subject))
	if err != nil || request.State != approvals.StatePending && request.State != approvals.StateApproved {
		return
	}
	if _, err := s.approvals.Withdraw(workspace, request.Subject.ID, supersedingWithdrawer(request)); err != nil {
		s.log.Warn("formula_request_not_withdrawn", "request", request.Subject.ID)
	}
}

func (s *Server) formulaMayApprove(workspace, user string, view formula.RevisionView, request approvals.RequestView) bool {
	return request.State == approvals.StatePending && view.State == formula.StateImpactRecorded && user != view.Author && user != request.Requester &&
		s.holdsRight(user, gate.ApproveFormulaChanges, s.clock()) &&
		s.currentOwnedFinancialAuthorityCoverage(workspace, user, formulaPolicyStage, request.Subject.Currency, request.Subject.Amount) == nil
}
