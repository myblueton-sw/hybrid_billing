package server

import (
	"errors"
	"maps"
	"slices"
	"strconv"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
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
	fxRequestLabel    = "fx_approval_request_v1"
	fxPolicyTarget    = "fx_policy_target_v1"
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

type fxVersion struct {
	policy  string
	attrs   fx.PolicyAttributes
	view    fx.VersionView
	target  string
	request *approvals.RequestView
}

func (h fxHandler) version(ctx commands.Context) (fxVersion, error) {
	s, f := h.s, ctx.Fields
	number, err := fxNumber(f, "version")
	if err != nil || number < 1 {
		return fxVersion{}, refuse(commands.InvalidRequest, "version")
	}
	if s.approvals == nil {
		return fxVersion{}, refuse(commands.PrerequisiteFailed)
	}
	found, err := s.fx.registry.Policy(ctx.Workspace, f["policy"])
	if err != nil {
		return fxVersion{}, err
	}
	if number > len(found.Versions) {
		return fxVersion{}, fx.ErrNotFound
	}
	out := fxVersion{policy: found.ID, attrs: found.Attributes, view: found.Versions[number-1], target: fxPolicyApprovalTarget(ctx.Workspace, found.ID, number)}
	if f["digest"] != out.view.Digest {
		return out, refuse(commands.EvidenceStale)
	}
	if out.view.Request != nil {
		if request, err := s.approvals.RequestOf(ctx.Workspace, out.view.Request.Request); err == nil {
			out.request = &request
		}
	}
	return out, nil
}

func (v fxVersion) fields(state string) map[string]string {
	out := map[string]string{"state": state, "policy": v.policy, "version": strconv.Itoa(v.view.Version), "digest": v.view.Digest, "version_state": v.view.State}
	if v.request != nil {
		out["request"], out["request_state"], out["request_digest"] = v.request.Subject.ID, v.request.State, v.request.Digest
		out["amount"], out["currency"], out["policy_revision"] = v.request.Subject.Amount, v.request.Subject.Currency, strconv.Itoa(v.request.Policy)
	}
	return out
}

func (v fxVersion) current() bool {
	r := v.request
	return r != nil && r.Subject.Stage == approvals.StageFXPolicy && r.Subject.Target == v.target && r.Subject.Author == v.view.Author &&
		len(r.Subject.Digests) == 1 && r.Subject.Digests["rule"] == v.view.Digest && r.Subject.Currency == v.attrs.Target
}

func (h fxHandler) policyApproval(ctx commands.Context) (map[string]string, error) {
	v, err := h.version(ctx)
	if err != nil {
		return nil, err
	}
	if v.view.Withdrawal != nil || v.view.Approval != nil {
		return nil, refuse(commands.InvalidStage, "version")
	}
	switch h.kind {
	case fxPolicyRequestApproval:
		return h.requestPolicyApproval(ctx, v)
	case fxPolicyActivate:
		return h.activatePolicy(ctx, v)
	}
	if !v.current() {
		return nil, refuse(commands.EvidenceStale)
	}
	if ctx.User == v.view.Author || ctx.User == v.request.Requester {
		return nil, refuse(commands.SelfApprovalDenied)
	}
	decision := approvals.Decision{Verdict: approvals.VerdictApprove}
	if h.kind == fxPolicyReject {
		decision = approvals.Decision{Verdict: approvals.VerdictReject, Reason: ctx.Fields["reason"]}
	}
	decided, err := h.s.approvals.Decide(ctx.Workspace, v.request.Subject.ID, decision, fxHuman(ctx.User))
	if err != nil {
		return nil, fxApprovalError(err)
	}
	v.request = &decided
	return v.fields(decided.State), nil
}

func (h fxHandler) requestPolicyApproval(ctx commands.Context, v fxVersion) (map[string]string, error) {
	s, ws, user := h.s, ctx.Workspace, ctx.User
	policy, err := s.approvals.PolicyOf(ws, approvals.StageFXPolicy)
	if err != nil || !slices.Equal(policy.Required, []string{"rule"}) {
		return nil, refuse(commands.PrerequisiteFailed)
	}
	limit, err := s.fxTopLimit(ws, fxPolicyStage, v.attrs.Target)
	if err != nil {
		return nil, fxApprovalError(err)
	}
	if v.current() && v.request.State == approvals.StatePending && v.request.Requester == user && v.request.Subject.Amount == limit && v.request.Policy == policy.Revision {
		return v.fields(fxRequested), nil
	}
	if v.view.Request != nil {
		if live := v.request != nil && (v.request.State == approvals.StatePending || v.request.State == approvals.StateApproved); live {
			if v.request.Requester != user {
				return nil, refuse(commands.InvalidStage, "version")
			}
			if _, err := s.approvals.Withdraw(ws, v.request.Subject.ID, supersedingWithdrawer(*v.request)); err != nil {
				return nil, fxApprovalError(err)
			}
		}
		err = s.fx.recorder.as(user, ctx.Rationale, func() (err error) {
			v.view, err = s.fx.registry.ResetPolicyRequest(ws, v.policy, v.view.Version, v.view.Request.Request, user)
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	subject := approvals.Subject{ID: fxApprovalRequestID(v.target, v.view.Requests+1), Stage: approvals.StageFXPolicy, Target: v.target, Author: v.view.Author,
		Digests: map[string]string{"rule": v.view.Digest}, Amount: limit, Currency: v.attrs.Target}
	request, err := s.approvals.Request(ws, subject, fxHuman(user))
	if err != nil {
		return nil, fxApprovalError(err)
	}
	err = s.fx.recorder.as(user, ctx.Rationale, func() (err error) {
		v.view, err = s.fx.registry.RecordPolicyRequest(ws, v.policy, v.view.Version, subject.ID, user)
		return err
	})
	if err != nil {
		if _, withdrawn := s.approvals.Withdraw(ws, subject.ID, fxHuman(user)); withdrawn != nil {
			s.log.Warn("fx_request_not_withdrawn", "request", subject.ID)
		}
		return nil, err
	}
	v.request = &request
	return v.fields(fxRequested), nil
}

func (h fxHandler) activatePolicy(ctx commands.Context, v fxVersion) (map[string]string, error) {
	s, ws, user := h.s, ctx.Workspace, ctx.User
	switch {
	case v.request == nil:
		return nil, refuse(commands.PrerequisiteFailed, "version")
	case !v.current():
		return nil, refuse(commands.EvidenceStale)
	case user == v.view.Author || user == v.request.Requester:
		return nil, refuse(commands.SelfApprovalDenied)
	case v.request.State != approvals.StateApproved:
		return nil, refuse(commands.PrerequisiteFailed, "version")
	}
	approvers := []string{}
	for _, decided := range v.request.Decisions {
		if decided.Decision.Verdict == approvals.VerdictApprove {
			approvers = append(approvers, decided.Actor)
		}
	}
	execution := approvals.Execution{ID: fxExecutionPrefix + v.request.Subject.ID[len(fxRequestPrefix):], Request: v.request.Subject.ID, Stage: approvals.StageFXPolicy,
		Target: v.target, Digests: map[string]string{"rule": v.view.Digest}, Amount: v.request.Subject.Amount, Currency: v.request.Subject.Currency}
	if _, err := s.approvals.Execute(ws, execution, fxHuman(user)); err != nil {
		return nil, fxApprovalError(err)
	}
	err := s.fx.recorder.as(user, ctx.Rationale, func() (err error) {
		v.view, err = s.fx.registry.RecordPolicyApproval(ws, v.policy, v.view.Version, fx.Approvals{Approvers: approvers, Reference: v.request.Subject.ID})
		return err
	})
	outcome := approvals.Outcome{Result: approvals.ResultSucceeded}
	if err != nil {
		outcome = approvals.Outcome{Result: approvals.ResultFailed, Reason: "external_error"}
	}
	if _, reported := s.approvals.Report(ws, execution.ID, outcome, fxHuman(user)); reported != nil {
		s.log.Warn("fx_execution_not_reported", "execution", execution.ID)
	}
	if err != nil {
		s.log.Error("fx_activation_failed", "execution", execution.ID, "policy", v.policy, "version", v.view.Version)
		return nil, err
	}
	fields := v.fields(v.view.State)
	fields["execution"] = execution.ID
	return fields, nil
}
