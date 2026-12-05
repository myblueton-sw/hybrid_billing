package server

import (
	"errors"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/formula"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

func (w formulaWorld) approvedAt(t *testing.T, number, epoch int) string {
	t.Helper()
	subject := w.impactAt(t, number, epoch)
	ok(t, "request", w.formulaCallOn(w.b, number, formulaRequestApproval, subject))
	ok(t, "approve", w.formulaCallOn(w.c, number, formulaApprove, subject))
	return subject
}

func (w formulaWorld) activate(a actor, number int, subject string, epoch int, effective string) reply {
	w.t.Helper()
	return w.formulaCallOn(a, number, formulaActivate, subject, "expected_epoch", strconv.Itoa(epoch), "effective_from", effective)
}

func (w formulaWorld) today(days int) string {
	return w.s.clock().UTC().AddDate(0, 0, days).Format(time.DateOnly)
}

func (w formulaWorld) bindingSpec(t *testing.T, number int, digest string) string {
	t.Helper()
	return w.bindingSpecFor(t, "pricing", number, digest)
}

func (w formulaWorld) bindingSpecFor(t *testing.T, set string, number int, digest string) string {
	t.Helper()
	spec := policyHTTPSpec()
	spec.Policy.Version = set + "-" + strconv.Itoa(number)
	spec.Policy.Rules = []rating.Rule{{ID: "pool", Level: rating.Default, Type: rating.Formula,
		Formula: &rating.FormulaRef{Set: set, Target: "price", Revision: number, Digest: digest}}}
	return policySpecText(t, spec)
}

func (w formulaWorld) proposeBinding(maker actor, id, spec string) reply {
	w.t.Helper()
	prepared := policyRead(w.world, maker, "prepare", id, map[string]string{"spec": spec})
	if prepared.status != http.StatusOK {
		return prepared
	}
	return w.runWith(maker, w.s.Revision(), "pricing_policy.propose", id, policyProposalFields(prepared, spec))
}

func pricingWorld(t *testing.T) formulaWorld {
	t.Helper()
	w := approvalSetup(t)
	provisionPricingCapability(t, w.world, "inspect", SampleMember)
	provisionPricingCapability(t, w.world, "propose", SampleMember)
	provisionPricingCapability(t, w.world, "approve", SampleAdmin3)
	provisionPricingCapability(t, w.world, "revoke", SampleAdmin3)
	w.authority(t, "fa-top", SampleAdmin3, "USD", "5000")
	return w
}

func TestActivationConsumesTheApprovalOnceAndAdvancesTheEpoch(t *testing.T) {
	w := approvalSetup(t)
	ws := w.s.Workspace()
	w.authority(t, "fa-top", SampleAdmin3, "USD", "5000")
	first := w.approvedAt(t, 1, 0)
	today := w.today(0)
	w.code(t, "the author", w.activate(w.a, 1, first, 0, today), http.StatusForbidden, string(commands.SelfApprovalDenied))
	w.code(t, "a member", w.activate(w.m, 1, first, 0, today), http.StatusForbidden, string(commands.PermissionDenied))
	w.code(t, "a stale epoch", w.activate(w.b, 1, first, 1, today), http.StatusConflict, string(commands.RevisionConflict))
	for _, day := range []string{w.today(-1), w.today(formulaAheadDays + 1), "2026-13-01", ""} {
		w.code(t, "effective from "+day, w.activate(w.b, 1, first, 0, day), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	}
	w.code(t, "a tampered subject", w.activate(w.b, 1, formulaDigestA, 0, today), http.StatusConflict, string(commands.EvidenceStale))
	w.plant(t, ws, "pricing", 1, "USD", "10.00", "c-late")
	w.code(t, "a candidate added after the impact", w.activate(w.b, 1, first, 0, today), http.StatusConflict, string(commands.EvidenceStale))
	store := &w.s.chargeProducer.candidates
	store.mu.Lock()
	delete(store.records, [2]string{ws, "c-late"})
	store.mu.Unlock()
	if _, err := w.s.approvals.ExecutionOf(ws, formulaExecutionID(first)); err == nil {
		t.Fatal("a refused activation consumed the approval")
	}
	w.checked(t, "pricing", 2, "3")
	stale := w.approvedAt(t, 2, 0)
	effective := w.today(3)
	fields := ok(t, "activate", w.activate(w.b, 1, first, 0, effective))
	if fields["state"] != formula.StateActive || fields["epoch"] != "1" || fields["effective_from"] != effective || fields["execution"] != formulaExecutionID(first) {
		t.Fatalf("activation %v", fields)
	}
	execution, err := w.s.approvals.ExecutionOf(ws, formulaExecutionID(first))
	if err != nil || execution.Outcome.Result != approvals.ResultSucceeded || execution.Actor != SampleAdmin2 {
		t.Fatalf("execution %+v %v", execution, err)
	}
	entries := w.entries(t)
	if last := entries[len(entries)-1]; last.Op.Kind != formula.OpActivate || last.Actor != SampleAdmin2 || last.Op.Effective != effective {
		t.Fatalf("journal %+v", last)
	}
	w.code(t, "a second activation", w.activate(w.b, 1, first, 1, today), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	w.code(t, "an approval from an earlier epoch", w.activate(w.c, 2, stale, 1, today), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	if _, err := w.s.approvals.ExecutionOf(ws, formulaExecutionID(stale)); err == nil || w.s.formula.failed {
		t.Fatal("a stale approval was executed")
	}
	second := w.approvedAt(t, 2, 1)
	ok(t, "activate the next revision", w.activate(w.c, 2, second, 1, today))
	if active, _ := w.s.formula.registry.Active(ws, "pricing"); active.Epoch != 2 || active.Revision != 2 || w.state(t, "pricing", 1).State != formula.StateSuperseded {
		t.Fatalf("after the next revision %+v", active)
	}
	w.checked(t, "pricing", 3, "4")
	withdrawn := w.approvedAt(t, 3, 2)
	ok(t, "withdraw revision 3", w.run(w.a, fc(formulaWithdraw), formulaTarget, revisionFields("pricing", 3, "reason", "stopped")))
	w.code(t, "a withdrawn approved revision", w.activate(w.b, 3, withdrawn, 2, today), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	if _, err := w.s.approvals.ExecutionOf(ws, formulaExecutionID(withdrawn)); err == nil || w.s.formula.failed {
		t.Fatal("a withdrawn revision was executed")
	}
}

func TestActivationNeedsALiveUnexpiredApproval(t *testing.T) {
	w := approvalSetup(t)
	w.authority(t, "fa-top", SampleAdmin3, "USD", "5000")
	subject := w.approvedAt(t, 1, 0)
	g := formulaWorld{world: w.restart(nil)}
	g.a, g.b, g.c = g.as(AdminLogin), g.as(Admin2Login), g.as(Admin3Login)
	g.code(t, "an approval lost in a restart", g.activate(g.b, 1, subject, 0, g.today(0)), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	e := approvalSetup(t)
	e.authority(t, "fa-top", SampleAdmin3, "USD", "5000")
	expiring := e.approvedAt(t, 1, 0)
	e.advance(7*24*time.Hour + time.Second)
	e.a, e.b, e.c = e.as(AdminLogin), e.as(Admin2Login), e.as(Admin3Login)
	e.code(t, "an expired approval", e.activate(e.b, 1, expiring, 0, e.today(0)), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	p := approvalSetup(t)
	p.authority(t, "fa-top", SampleAdmin3, "USD", "5000")
	changed := p.approvedAt(t, 1, 0)
	proposed := ok(t, "policy proposal", p.run(p.a, "formula_policy.propose", "fp-next", map[string]string{"policy_revision": "2", "approvals": "1",
		"validity_hours": "168", "required": "input,result,rule"}))
	ok(t, "policy confirmation", p.run(p.b, "formula_policy.confirm", "fp-next", map[string]string{"digest": proposed["digest"].(string)}))
	p.code(t, "a changed policy", p.activate(p.b, 1, changed, 0, p.today(0)), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
}

func TestAnAppendFailureAfterExecutionReportsFailedAndStopsWrites(t *testing.T) {
	w := approvalSetup(t)
	ws := w.s.Workspace()
	w.authority(t, "fa-top", SampleAdmin3, "USD", "5000")
	subject := w.approvedAt(t, 1, 0)
	w.s.fault = func(step string) bool { return step == "formula-append" }
	w.code(t, "the append fails", w.activate(w.b, 1, subject, 0, w.today(0)), http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
	execution, err := w.s.approvals.ExecutionOf(ws, formulaExecutionID(subject))
	if err != nil || execution.Outcome.Result != approvals.ResultFailed || execution.Outcome.Reason != "external_error" {
		t.Fatalf("execution %+v %v", execution, err)
	}
	w.s.fault = nil
	if !w.s.formula.failed || w.state(t, "pricing", 1).State != formula.StateApprovalRecorded {
		t.Fatal("the journal is not failed or the revision changed")
	}
	w.code(t, "a later write", w.run(w.a, fc(formulaCheck), formulaTarget, revisionFields("pricing", 1)), http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
}

func TestPricingPoliciesBindOnlyAnApprovedRevisionAndActivationWaitsForReapproval(t *testing.T) {
	w := pricingWorld(t)
	maker, checker := w.m, w.c
	view := w.state(t, "pricing", 1)
	w.code(t, "a checked revision", w.proposeBinding(maker, "bind-early", w.bindingSpec(t, 1, view.Digest)), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	first := w.approvedAt(t, 1, 0)
	w.code(t, "another digest", w.proposeBinding(maker, "bind-other", w.bindingSpec(t, 1, formulaDigestA)), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	proposed := ok(t, "bind revision 1", w.proposeBinding(maker, "bind-1", w.bindingSpec(t, 1, view.Digest)))
	ok(t, "approve binding 1", policyMutate(w.world, checker, "approve", "bind-1", map[string]string{"digest": proposed["digest"].(string)}))
	ok(t, "activate revision 1", w.activate(w.b, 1, first, 0, w.today(0)))
	ok(t, "bind the active revision", w.proposeBinding(maker, "bind-1-active", w.bindingSpec(t, 1, view.Digest)))
	second := w.checked(t, "pricing", 2, "3")
	w.code(t, "bind a checked revision 2", w.proposeBinding(maker, "bind-2", w.bindingSpec(t, 2, second)), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	next := w.approvedAt(t, 2, 1)
	rebound := ok(t, "bind revision 2", w.proposeBinding(maker, "bind-2", w.bindingSpec(t, 2, second)))
	w.code(t, "an approved policy binds revision 1", w.activate(w.b, 2, next, 1, w.today(0)), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	if _, err := w.s.approvals.ExecutionOf(w.s.Workspace(), formulaExecutionID(next)); err == nil {
		t.Fatal("a refused activation consumed the approval")
	}
	w.code(t, "two approved policies overlap", policyMutate(w.world, checker, "approve", "bind-2", map[string]string{"digest": rebound["digest"].(string)}), http.StatusConflict, string(commands.EvidenceStale))
	ok(t, "revoke binding 1", policyMutate(w.world, checker, "revoke", "bind-1", map[string]string{"digest": proposed["digest"].(string)}))
	ok(t, "approve binding 2", policyMutate(w.world, checker, "approve", "bind-2", map[string]string{"digest": rebound["digest"].(string)}))
	ok(t, "activate revision 2", w.activate(w.b, 2, next, 1, w.today(0)))
	w.code(t, "a superseded revision", w.proposeBinding(maker, "bind-1-again", w.bindingSpec(t, 1, view.Digest)), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	third := w.checked(t, "pricing", 3, "4")
	approvedThird := w.approvedAt(t, 3, 2)
	late := ok(t, "bind revision 3", w.proposeBinding(maker, "bind-3", w.bindingSpec(t, 3, third)))
	ok(t, "withdraw revision 3", w.run(w.a, fc(formulaWithdraw), formulaTarget, revisionFields("pricing", 3, "reason", "stopped")))
	w.code(t, "activate a withdrawn approved revision", w.activate(w.b, 3, approvedThird, 2, w.today(0)), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	if _, err := w.s.approvals.ExecutionOf(w.s.Workspace(), formulaExecutionID(approvedThird)); err == nil || w.s.formula.failed {
		t.Fatal("a withdrawn revision was executed")
	}
	w.code(t, "approve a binding of a withdrawn revision", policyMutate(w.world, checker, "approve", "bind-3", map[string]string{"digest": late["digest"].(string)}), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	ok(t, "withdraw the active revision", w.run(w.b, fc(formulaWithdraw), formulaTarget, revisionFields("pricing", 2, "reason", "stopped")))
	w.code(t, "a withdrawn active revision", w.proposeBinding(maker, "bind-2-again", w.bindingSpec(t, 2, second)), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
}

func TestActivationIsRefusedBeforeExecutionWithoutJournalRoom(t *testing.T) {
	w := approvalSetup(t)
	ws := w.s.Workspace()
	w.authority(t, "fa-top", SampleAdmin3, "USD", "5000")
	subject := w.approvedAt(t, 1, 0)
	host := w.s.formula
	reserve := host.reserve
	host.reserve = host.bound - host.journal.Size() - formulaCommandMax
	w.code(t, "no journal room", w.activate(w.b, 1, subject, 0, w.today(0)), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	if _, err := w.s.approvals.ExecutionOf(ws, formulaExecutionID(subject)); err == nil || host.failed {
		t.Fatal("a refusal for room consumed the approval")
	}
	host.reserve = reserve
	ok(t, "the approval is still executable", w.activate(w.b, 1, subject, 0, w.today(0)))
}

func TestANonJournalFailureAfterExecutionDoesNotStopWrites(t *testing.T) {
	w := approvalSetup(t)
	ws := w.s.Workspace()
	actor := approvals.Actor{ID: SampleAdmin2, Kind: approvals.KindHuman}
	err := w.s.formulaActivationFailed(ws, "formula-run-missing", actor, "pricing", 1, formula.ErrNotRecorded)
	var failure *commands.Failure
	if !errors.As(err, &failure) || failure.Code != commands.PrerequisiteFailed || w.s.formula.failed {
		t.Fatalf("a refused record %v failed %v", err, w.s.formula.failed)
	}
	w.checked(t, "pricing", 2, "3")
	err = w.s.formulaActivationFailed(ws, "formula-run-missing", actor, "pricing", 1, formula.ErrJournal)
	if !errors.As(err, &failure) || failure.Code != commands.DependencyUnavailable || !w.s.formula.failed {
		t.Fatalf("a journal failure %v", err)
	}
}

func TestOnlyABindingOfTheSameSetBlocksActivation(t *testing.T) {
	w := pricingWorld(t)
	ws := w.s.Workspace()
	other := w.checked(t, "other", 1, "2")
	ok(t, "impact on the other set", w.startImpact(w.b, "other", 1, 0))
	w.drain()
	otherSubject := w.state(t, "other", 1).Impact.Subject
	call := func(a actor, kind string) reply {
		return w.runWith(a, w.revision(w.a), fc(kind), formulaTarget, revisionFields("other", 1, "subject_digest", otherSubject))
	}
	ok(t, "request on the other set", call(w.b, formulaRequestApproval))
	ok(t, "approve on the other set", call(w.c, formulaApprove))
	bound := ok(t, "bind the other set", w.proposeBinding(w.m, "bind-other", w.bindingSpecFor(t, "other", 1, other)))
	ok(t, "approve the other binding", policyMutate(w.world, w.c, "approve", "bind-other", map[string]string{"digest": bound["digest"].(string)}))
	w.checked(t, "pricing", 2, "3")
	subject := w.approvedAt(t, 2, 0)
	ok(t, "a binding of another set does not block", w.activate(w.b, 2, subject, 0, w.today(0)))
	if active, _ := w.s.formula.registry.Active(ws, "pricing"); active.Revision != 2 {
		t.Fatalf("active %+v", active)
	}
}
