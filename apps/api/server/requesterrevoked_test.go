package server

import (
	"errors"
	"net/http"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
)

func revokeUser(t *testing.T, f world, a actor, effect, user string) {
	t.Helper()
	id, digest := f.prepared(t, a, effect, user)
	if got := f.execute(a, id, digest); got.status != http.StatusAccepted {
		t.Fatal(got.raw)
	}
}

type applier interface {
	Apply(commands.Context) (commands.Outcome, error)
}

func refusedForRevokedRequester(t *testing.T, f world, a actor, h applier, user, target string, fields map[string]string) {
	t.Helper()
	err := inputAuthorityAs(f, a, func() error {
		_, err := h.Apply(commands.Context{Workspace: SampleWorkspace, User: user, Client: ConsoleClient, Target: target, Fields: fields, Rationale: "review"})
		return err
	})
	var failure *commands.Failure
	if !errors.As(err, &failure) || failure.Code != commands.PrerequisiteFailed || len(failure.Fields) != 1 || failure.Fields[0] != requesterRevoked {
		t.Fatalf("want %s, got %v", requesterRevoked, err)
	}
}

func TestARevokedFormulaRequesterCannotBeApproved(t *testing.T) {
	w := approvalSetup(t)
	w.authority(t, "fa-top", SampleAdmin3, "USD", "5000")
	subject := w.impactBy(t, w.b, 1)
	ok(t, "request", w.formulaCall(w.b, formulaRequestApproval, subject))
	revokeUser(t, w.world, w.a, "suspend_user", SampleAdmin2)
	w.code(t, "approve", w.formulaCall(w.c, formulaApprove, subject), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	refusedForRevokedRequester(t, w.world, w.c, formulaHandler{s: w.s, kind: formulaApprove}, SampleAdmin3, formulaTarget, revisionFields("pricing", 1, "subject_digest", subject))
	if request, err := w.s.approvals.RequestOf(w.s.Workspace(), formulaRequestID(subject)); err != nil || request.State != approvals.StatePending {
		t.Fatal("the refused approval changed the request", request.State, err)
	}
	ok(t, "a rejection still ends the request", w.formulaCall(w.c, formulaReject, subject, "reason", "missing_evidence"))
}

func TestARevokedFormulaRequesterCannotBeActivated(t *testing.T) {
	w := approvalSetup(t)
	w.authority(t, "fa-top", SampleAdmin3, "USD", "5000")
	subject := w.approvedAt(t, 1, 0)
	revokeUser(t, w.world, w.a, "suspend_user", SampleAdmin2)
	w.code(t, "activate", w.activate(w.c, 1, subject, 0, w.today(0)), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	refusedForRevokedRequester(t, w.world, w.c, formulaHandler{s: w.s, kind: formulaActivate}, SampleAdmin3, formulaTarget,
		revisionFields("pricing", 1, "subject_digest", subject, "expected_epoch", "0", "effective_from", w.today(0)))
	if _, err := w.s.approvals.ExecutionOf(w.s.Workspace(), formulaExecutionID(subject)); !errors.Is(err, approvals.ErrNotFound) {
		t.Fatal("an execution was recorded", err)
	}
}

func TestACurrentFormulaRequesterIsActivated(t *testing.T) {
	w := approvalSetup(t)
	w.authority(t, "fa-top", SampleAdmin3, "USD", "5000")
	subject := w.approvedAt(t, 1, 0)
	ok(t, "activate", w.activate(w.c, 1, subject, 0, w.today(0)))
}

func revokeRight(t *testing.T, f world, id string, right gate.Action, user string) {
	t.Helper()
	f.must(f.s.admin.RevokeGrant(id, 1))
	if f.s.holdsRight(user, right, f.s.clock()) || !f.s.holdsRight(user, gate.AdministerInstallation, f.s.clock()) {
		t.Fatal("the requester's rights after", id)
	}
}

func TestARequesterWithoutTheRequestRightIsRefused(t *testing.T) {
	w := approvalSetup(t)
	w.authority(t, "fa-top", SampleAdmin3, "USD", "5000")
	pending := w.impactBy(t, w.b, 1)
	ok(t, "request", w.formulaCall(w.b, formulaRequestApproval, pending))
	revokeRight(t, w.world, "formula-"+string(gate.RunFormulaImpact)+"-"+SampleAdmin2, gate.RunFormulaImpact, SampleAdmin2)
	refusedForRevokedRequester(t, w.world, w.c, formulaHandler{s: w.s, kind: formulaApprove}, SampleAdmin3, formulaTarget, revisionFields("pricing", 1, "subject_digest", pending))

	a := approvalSetup(t)
	a.authority(t, "fa-top", SampleAdmin3, "USD", "5000")
	approved := a.approvedAt(t, 1, 0)
	revokeRight(t, a.world, "formula-"+string(gate.RunFormulaImpact)+"-"+SampleAdmin2, gate.RunFormulaImpact, SampleAdmin2)
	refusedForRevokedRequester(t, a.world, a.c, formulaHandler{s: a.s, kind: formulaActivate}, SampleAdmin3, formulaTarget,
		revisionFields("pricing", 1, "subject_digest", approved, "expected_epoch", "0", "effective_from", a.today(0)))

	x := fxApprovalSetup(t)
	x.fxReady(t)
	first := x.fxVersion(t, x.a, 1, "2026-11-20")
	ok(t, "fx request", x.onVersion(x.b, fxPolicyRequestApproval, 1, first))
	ok(t, "fx approve", x.onVersion(x.c, fxPolicyApprove, 1, first))
	revokeRight(t, x.world, "fx-"+string(gate.AuthorFXPolicies)+"-"+SampleAdmin2, gate.AuthorFXPolicies, SampleAdmin2)
	refusedForRevokedRequester(t, x.world, x.c, fxHandler{s: x.s, kind: fxPolicyActivate}, SampleAdmin3, fxTarget, map[string]string{"policy": "usd", "version": "1", "digest": first})

	y := fxApprovalSetup(t)
	y.fxReady(t)
	digest := y.fxVersion(t, y.a, 1, "2026-11-20")
	ok(t, "fx request", y.onVersion(y.b, fxPolicyRequestApproval, 1, digest))
	revokeRight(t, y.world, "fx-"+string(gate.AuthorFXPolicies)+"-"+SampleAdmin2, gate.AuthorFXPolicies, SampleAdmin2)
	refusedForRevokedRequester(t, y.world, y.c, fxHandler{s: y.s, kind: fxPolicyApprove}, SampleAdmin3, fxTarget, map[string]string{"policy": "usd", "version": "1", "digest": digest})
}

func TestARevokedFXRequesterCannotBeApprovedOrExecuted(t *testing.T) {
	w := fxApprovalSetup(t)
	w.fxReady(t)
	first := w.fxVersion(t, w.a, 1, "2026-11-20")
	ok(t, "request", w.onVersion(w.b, fxPolicyRequestApproval, 1, first))
	ok(t, "a current requester is approved", w.onVersion(w.c, fxPolicyApprove, 1, first))
	if !w.s.holdsRight(SampleAdmin2, gate.AuthorFXPolicies, w.s.clock()) {
		t.Fatal("the requester holds no right before revocation")
	}
	revokeUser(t, w.world, w.a, "suspend_user", SampleAdmin2)
	w.code(t, "activate", w.onVersion(w.c, fxPolicyActivate, 1, first), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	refusedForRevokedRequester(t, w.world, w.c, fxHandler{s: w.s, kind: fxPolicyActivate}, SampleAdmin3, fxTarget, map[string]string{"policy": "usd", "version": "1", "digest": first})
	if view := w.versionView(t, 1); view.State == "active" {
		t.Fatal("activated", view.State)
	}
}

func TestARevokedFXRequesterIsNotApproved(t *testing.T) {
	w := fxApprovalSetup(t)
	w.fxReady(t)
	first := w.fxVersion(t, w.a, 1, "2026-11-20")
	ok(t, "request", w.onVersion(w.b, fxPolicyRequestApproval, 1, first))
	revokeUser(t, w.world, w.a, "suspend_user", SampleAdmin2)
	w.code(t, "approve", w.onVersion(w.c, fxPolicyApprove, 1, first), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	refusedForRevokedRequester(t, w.world, w.c, fxHandler{s: w.s, kind: fxPolicyApprove}, SampleAdmin3, fxTarget, map[string]string{"policy": "usd", "version": "1", "digest": first})
	ok(t, "a rejection still ends the request", w.onVersion(w.c, fxPolicyReject, 1, first, "reason", "missing_evidence"))
}

func TestARevokedBindingProposerIsNotApproved(t *testing.T) {
	f, maker, checker := bindingWorld(t)
	proposed := proposeBinding(f, maker, "m-revoked", bindingText(t, bindingRequest(t, f, "sample-contract-01", "2027-01-01", "2027-02-01", "acct-a")), nil)
	f.ok(t, "binding proposed", proposed, pricingpolicy.Pending, "")
	revokeUser(t, f, f.as(AdminLogin), "suspend_membership", SampleMember)
	got := bindingMutate(f, checker, "approve", "m-revoked", map[string]string{"digest": field(proposed, "digest")})
	f.code(t, "binding approval", got, http.StatusForbidden, string(commands.PermissionDenied))
	records, err := f.s.chargeProducer.pricingPolicies.Records(SampleWorkspace)
	for _, record := range records {
		if record.Proposal.ID == "m-revoked" && record.State != pricingpolicy.Pending {
			t.Fatal("binding state", record.State)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
}
