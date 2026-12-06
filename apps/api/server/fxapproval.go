package server

import (
	"errors"
	"maps"
	"slices"
	"strconv"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

const (
	fxPolicyRequestApproval = "policy_request_approval"
	fxPolicyApprove         = "policy_approve"
	fxPolicyReject          = "policy_reject"
	fxPolicyActivate        = "policy_activate"

	fxRequested       = "approval_requested"
	fxRequestPrefix   = "fxrq-"
	fxExecutionPrefix = "fxex-"
	fxPolicyPrefix    = "fxpv-"
	fxSnapshotPrefix  = "fxsn-"
	fxRequestLabel    = "fx_approval_request_v1"
	fxPolicyTarget    = "fx_policy_target_v1"
	fxSnapshotTarget  = "fx_snapshot_target_v1"
)

var (
	fxStageRequired = map[financialPolicyStage]string{fxPolicyStage: "rule", fxSnapshotStage: "fx"}
	fxRejections    = []string{"incorrect_amount", "missing_evidence", "other", "policy_violation"}
)

func fxPolicyApprovalTarget(workspace, policy string, version int) string {
	p := newFormulaPrinter(fxPolicyTarget)
	p.field(workspace)
	p.field(policy)
	p.field(strconv.Itoa(version))
	return fxPolicyPrefix + p.hex()[:40]
}

func fxSnapshotApprovalTarget(workspace, snapshot string) string {
	p := newFormulaPrinter(fxSnapshotTarget)
	p.field(workspace)
	p.field(snapshot)
	return fxSnapshotPrefix + p.hex()[:40]
}

func fxApprovalRequestID(target string, sequence int) string {
	p := newFormulaPrinter(fxRequestLabel)
	p.field(target)
	p.field(strconv.Itoa(sequence))
	return fxRequestPrefix + p.hex()[:40]
}

func fxHuman(user string) approvals.Actor {
	return approvals.Actor{ID: user, Kind: approvals.KindHuman}
}

func fxApprovalError(err error) error {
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
		case approvals.ReasonNoPolicy, approvals.ReasonNotApproved:
			return refuse(commands.PrerequisiteFailed)
		case approvals.ReasonPolicyChanged, approvals.ReasonExpired, approvals.ReasonSubjectChanged, approvals.ReasonAuthorityLost, approvals.ReasonSuperseded,
			approvals.ReasonWithdrawn:
			return refuse(commands.EvidenceStale)
		}
		return refuse(commands.InvalidStage)
	case errors.Is(err, approvals.ErrNotFound), errors.Is(err, approvals.ErrConflict):
		return refuse(commands.EvidenceStale)
	case errors.Is(err, approvals.ErrInvalid):
		return refuse(commands.InvalidRequest)
	case errors.Is(err, approvals.ErrRejected), errors.Is(err, approvals.ErrLimit):
		return refuse(commands.PrerequisiteFailed)
	}
	return mapFX(err)
}

func (s *Server) fxTopLimit(workspace string, stage financialPolicyStage, currency string) (string, error) {
	domain, err := s.financialAuthorityDomain(stage)
	if err != nil {
		return "", err
	}
	type held struct{ id, approver, limit string }
	found := []held{}
	for _, id := range slices.Sorted(maps.Keys(domain.bindings)) {
		record, err := s.financialAuthorityRecordForStage(workspace, id, stage)
		if err != nil {
			return "", err
		}
		a := record.proposal.Proposal.Authority
		if record.proposal.State == approvals.StateConfirmed && a.Currency == currency &&
			s.approvals.CheckAuthorityCoverage(workspace, a.ID, a.Approver, domain.stage, currency, a.Limit) == nil {
			found = append(found, held{a.ID, a.Approver, a.Limit})
		}
	}
	for _, candidate := range found {
		top := true
		for _, other := range found {
			top = top && s.approvals.CheckAuthorityCoverage(workspace, candidate.id, candidate.approver, domain.stage, currency, other.limit) == nil
		}
		if top {
			return candidate.limit, nil
		}
	}
	return "", refuse(commands.PrerequisiteFailed)
}

type fxSubject struct {
	stage    financialPolicyStage
	field    string
	name     string
	kind     string
	target   string
	author   string
	digest   string
	currency string
	recorded *fx.Requested
	requests int
	request  *approvals.RequestView
	reset    func(request string) error
	record   func(request string) error
	apply    func(request string, approvers []string) error
}

func (s *Server) fxLoad(workspace string, subject *fxSubject) {
	subject.request = nil
	if subject.recorded != nil {
		if request, err := s.approvals.RequestOf(workspace, subject.recorded.Request); err == nil {
			subject.request = &request
		}
	}
}

func (subject *fxSubject) fields(out map[string]string) map[string]string {
	if r := subject.request; r != nil {
		out["request"], out["request_state"], out["request_digest"] = r.Subject.ID, r.State, r.Digest
		out["amount"], out["currency"], out["policy_revision"] = r.Subject.Amount, r.Subject.Currency, strconv.Itoa(r.Policy)
	}
	return out
}

func (subject *fxSubject) current() bool {
	r := subject.request
	return r != nil && r.Subject.Stage == subject.name && r.Subject.Target == subject.target && r.Subject.Author == subject.author &&
		len(r.Subject.Digests) == 1 && r.Subject.Digests[subject.kind] == subject.digest && r.Subject.Currency == subject.currency
}

func (h fxHandler) fxRequest(ctx commands.Context, subject *fxSubject) error {
	s, ws, user := h.s, ctx.Workspace, ctx.User
	policy, err := s.approvals.PolicyOf(ws, subject.name)
	if err != nil || !slices.Equal(policy.Required, []string{subject.kind}) {
		return refuse(commands.PrerequisiteFailed)
	}
	limit, err := s.fxTopLimit(ws, subject.stage, subject.currency)
	if err != nil {
		return fxApprovalError(err)
	}
	if subject.current() && subject.request.State == approvals.StatePending && subject.request.Requester == user && subject.request.Subject.Amount == limit &&
		subject.request.Policy == policy.Revision {
		return nil
	}
	if subject.recorded != nil {
		if live := subject.request != nil && (subject.request.State == approvals.StatePending || subject.request.State == approvals.StateApproved); live {
			if subject.request.Requester != user {
				return refuse(commands.InvalidStage, subject.field)
			}
			if _, err := s.approvals.Withdraw(ws, subject.request.Subject.ID, supersedingWithdrawer(*subject.request)); err != nil {
				return fxApprovalError(err)
			}
		}
		if err := s.fx.recorder.as(user, ctx.Rationale, func() error { return subject.reset(subject.recorded.Request) }); err != nil {
			return err
		}
	}
	made := approvals.Subject{ID: fxApprovalRequestID(subject.target, subject.requests+1), Stage: subject.name, Target: subject.target, Author: subject.author,
		Digests: map[string]string{subject.kind: subject.digest}, Amount: limit, Currency: subject.currency}
	request, err := s.approvals.Request(ws, made, fxHuman(user))
	if err != nil {
		return fxApprovalError(err)
	}
	if err := s.fx.recorder.as(user, ctx.Rationale, func() error { return subject.record(made.ID) }); err != nil {
		if _, withdrawn := s.approvals.Withdraw(ws, made.ID, fxHuman(user)); withdrawn != nil {
			s.log.Warn("fx_request_not_withdrawn", "request", made.ID)
		}
		return err
	}
	subject.request = &request
	return nil
}

func (h fxHandler) fxDecide(ctx commands.Context, subject *fxSubject, reject bool) error {
	if !subject.current() {
		return refuse(commands.EvidenceStale)
	}
	if ctx.User == subject.author || ctx.User == subject.request.Requester {
		return refuse(commands.SelfApprovalDenied)
	}
	decision := approvals.Decision{Verdict: approvals.VerdictApprove}
	if reject {
		decision = approvals.Decision{Verdict: approvals.VerdictReject, Reason: ctx.Fields["reason"]}
	} else if !h.s.holdsRight(subject.request.Requester, gate.AuthorFXPolicies, h.s.clock()) {
		return refuse(commands.PrerequisiteFailed, requesterRevoked)
	}
	decided, err := h.s.approvals.Decide(ctx.Workspace, subject.request.Subject.ID, decision, fxHuman(ctx.User))
	if err != nil {
		return fxApprovalError(err)
	}
	subject.request = &decided
	return nil
}

func (h fxHandler) fxExecute(ctx commands.Context, subject *fxSubject, field string) (string, error) {
	s, ws, user := h.s, ctx.Workspace, ctx.User
	switch {
	case subject.request == nil:
		return "", refuse(commands.PrerequisiteFailed, field)
	case !subject.current():
		return "", refuse(commands.EvidenceStale)
	case user == subject.author || user == subject.request.Requester:
		return "", refuse(commands.SelfApprovalDenied)
	case subject.request.State != approvals.StateApproved:
		return "", refuse(commands.PrerequisiteFailed, field)
	case !s.holdsRight(subject.request.Requester, gate.AuthorFXPolicies, s.clock()):
		return "", refuse(commands.PrerequisiteFailed, requesterRevoked)
	}
	approvers := []string{}
	for _, decided := range subject.request.Decisions {
		if decided.Decision.Verdict == approvals.VerdictApprove {
			approvers = append(approvers, decided.Actor)
		}
	}
	id := subject.request.Subject.ID
	execution := approvals.Execution{ID: fxExecutionPrefix + id[len(fxRequestPrefix):], Request: id, Stage: subject.name, Target: subject.target,
		Digests: map[string]string{subject.kind: subject.digest}, Amount: subject.request.Subject.Amount, Currency: subject.request.Subject.Currency}
	if _, err := s.approvals.Execute(ws, execution, fxHuman(user)); err != nil {
		return "", fxApprovalError(err)
	}
	err := s.fx.recorder.as(user, ctx.Rationale, func() error { return subject.apply(id, approvers) })
	outcome := approvals.Outcome{Result: approvals.ResultSucceeded}
	if err != nil {
		outcome = approvals.Outcome{Result: approvals.ResultFailed, Reason: "external_error"}
	}
	if _, reported := s.approvals.Report(ws, execution.ID, outcome, fxHuman(user)); reported != nil {
		s.log.Warn("fx_execution_not_reported", "execution", execution.ID)
	}
	if err != nil {
		s.log.Error("fx_execution_failed", "execution", execution.ID, "target", subject.target)
		return "", err
	}
	return execution.ID, nil
}

func (h fxHandler) policyApproval(ctx commands.Context) (map[string]string, error) {
	s, f, ws := h.s, ctx.Fields, ctx.Workspace
	number, err := fxNumber(f, "version")
	if err != nil || number < 1 {
		return nil, refuse(commands.InvalidRequest, "version")
	}
	if s.approvals == nil {
		return nil, refuse(commands.PrerequisiteFailed)
	}
	found, err := s.fx.registry.Policy(ws, f["policy"])
	if err != nil {
		return nil, err
	}
	if number > len(found.Versions) {
		return nil, fx.ErrNotFound
	}
	view := found.Versions[number-1]
	if f["digest"] != view.Digest {
		return nil, refuse(commands.EvidenceStale)
	}
	if view.Withdrawal != nil || view.Approval != nil {
		return nil, refuse(commands.InvalidStage, "version")
	}
	registry := s.fx.registry
	subject := &fxSubject{stage: fxPolicyStage, field: "version", name: approvals.StageFXPolicy, kind: "rule", target: fxPolicyApprovalTarget(ws, found.ID, number), author: view.Author,
		digest: view.Digest, currency: found.Attributes.Target, recorded: view.Request, requests: view.Requests}
	subject.reset = func(request string) (err error) {
		view, err = registry.ResetPolicyRequest(ws, found.ID, number, request, ctx.User)
		return err
	}
	subject.record = func(request string) (err error) {
		view, err = registry.RecordPolicyRequest(ws, found.ID, number, request, ctx.User)
		return err
	}
	subject.apply = func(request string, approvers []string) (err error) {
		view, err = registry.RecordPolicyApproval(ws, found.ID, number, fx.Approvals{Approvers: approvers, Reference: request})
		return err
	}
	s.fxLoad(ws, subject)
	state, execution := "", ""
	switch h.kind {
	case fxPolicyRequestApproval:
		err, state = h.fxRequest(ctx, subject), fxRequested
	case fxPolicyActivate:
		execution, err = h.fxExecute(ctx, subject, "version")
	default:
		err = h.fxDecide(ctx, subject, h.kind == fxPolicyReject)
	}
	if err != nil {
		return nil, err
	}
	if state == "" {
		state = view.State
		if h.kind == fxPolicyApprove || h.kind == fxPolicyReject {
			state = subject.request.State
		}
	}
	out := subject.fields(map[string]string{"state": state, "policy": found.ID, "version": strconv.Itoa(number), "digest": view.Digest, "version_state": view.State})
	if execution != "" {
		out["execution"] = execution
	}
	return out, nil
}
