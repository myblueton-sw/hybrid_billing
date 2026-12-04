package server

import (
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/formula"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

func approvalSetup(t *testing.T) formulaWorld {
	t.Helper()
	w := formulaSetup(t, nil)
	w.must(w.s.grantFormulas(SampleAdmin3, w.s.clock()))
	w.must(w.s.grantFormulas(SampleMember, w.s.clock()))
	w.checked(t, "pricing", 1, "2")
	return w
}

func (w formulaWorld) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w formulaWorld) impactBy(t *testing.T, a actor, number int) string {
	t.Helper()
	ok(t, "impact start", w.startImpact(a, "pricing", number, 0))
	w.drain()
	view := w.state(t, "pricing", number)
	if view.Impact == nil {
		t.Fatalf("no impact %+v", view)
	}
	return view.Impact.Subject
}

func (w formulaWorld) authority(t *testing.T, id, recipient, currency, limit string) {
	t.Helper()
	day := w.s.clock().UTC()
	proposed := ok(t, "authority proposal", w.run(w.a, "formula_authority.propose", id, map[string]string{"recipient": recipient, "currency": currency, "limit": limit,
		"from": day.Format(time.DateOnly), "to": day.Add(30 * 24 * time.Hour).Format(time.DateOnly)}))
	ok(t, "authority confirmation", w.run(w.b, "formula_authority.confirm", id, map[string]string{"digest": proposed["digest"].(string)}))
}

func (w formulaWorld) formulaCall(a actor, kind, subject string, more ...string) reply {
	w.t.Helper()
	return w.formulaCallOn(a, 1, kind, subject, more...)
}

func (w formulaWorld) formulaCallOn(a actor, number int, kind, subject string, more ...string) reply {
	w.t.Helper()
	return w.runWith(a, w.revision(w.a), fc(kind), formulaTarget, revisionFields("pricing", number, append([]string{"subject_digest", subject}, more...)...))
}

func (w formulaWorld) impactAt(t *testing.T, number, epoch int) string {
	t.Helper()
	ok(t, "impact start", w.startImpact(w.b, "pricing", number, epoch))
	w.drain()
	return w.state(t, "pricing", number).Impact.Subject
}

func (w formulaWorld) revisionRead(t *testing.T, a actor) map[string]any {
	t.Helper()
	got := w.get(a, "/pricing/revisions/1")
	if got.status != http.StatusOK {
		t.Fatalf("read %d %s", got.status, got.raw)
	}
	return got.body
}

func TestFormulaPolicyAndAuthorityCommandsReuseTheStageCommands(t *testing.T) {
	w := approvalSetup(t)
	found := map[string]bool{}
	for _, entry := range w.s.commands.Catalogue() {
		for _, prefix := range []string{"formula_policy.", "formula_authority."} {
			if len(entry.ID) > len(prefix) && entry.ID[:len(prefix)] == prefix {
				found[entry.ID] = true
				if entry.Permission.Action != gate.AdministerInstallation {
					t.Errorf("%s: %+v", entry.ID, entry.Permission)
				}
			}
		}
	}
	if len(found) != 8 || !found["formula_policy.propose"] || !found["formula_authority.revoke"] || !found["formula_policy.current"] {
		t.Fatalf("stage commands %v", found)
	}
	got := w.call("formula_policy.current", `{"request_id":"formula-policy-read","target_id":"`+approvals.StageFormula+`","body":{}}`, w.a.cookie, w.a.csrf)
	current := ok(t, "seed policy", got)
	if current["required"] != "input,result,rule" || current["approvals"] != "1" || current["validity_hours"] != "168" {
		t.Fatalf("seed policy %v", current)
	}
	for _, required := range []string{"input,result", "result,rule", "input,rule", "attribution,input,result,rule"} {
		w.code(t, required, w.run(w.a, "formula_policy.propose", "fp-"+fmt.Sprint(len(required)), map[string]string{"policy_revision": "2", "approvals": "1",
			"validity_hours": "24", "required": required}), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	}
	proposed := ok(t, "policy proposal", w.run(w.a, "formula_policy.propose", "fp-good", map[string]string{"policy_revision": "2", "approvals": "2",
		"validity_hours": "24", "required": "input,result,rule"}))
	w.code(t, "self confirmation", w.run(w.a, "formula_policy.confirm", "fp-good", map[string]string{"digest": proposed["digest"].(string)}), http.StatusForbidden,
		string(commands.SelfApprovalDenied))
	ok(t, "policy confirmation", w.run(w.b, "formula_policy.confirm", "fp-good", map[string]string{"digest": proposed["digest"].(string)}))
	if policy, _ := w.s.approvals.PolicyOf(w.s.Workspace(), approvals.StageFormula); policy.Revision != 2 || policy.Approvals != 2 {
		t.Fatalf("policy %+v", policy)
	}
}

func TestFormulaApprovalRequestAndDecisions(t *testing.T) {
	w := approvalSetup(t)
	ws := w.s.Workspace()
	m := w.m
	subject := w.impactBy(t, w.b, 1)
	view := w.state(t, "pricing", 1)
	request := w.formulaCall(w.b, formulaRequestApproval, subject)
	w.code(t, "no authority", request, http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	w.authority(t, "fa-eur", SampleAdmin3, "EUR", "9000")
	w.code(t, "an authority in another currency", w.formulaCall(w.b, formulaRequestApproval, subject), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	w.authority(t, "fa-top", SampleMember, "USD", "5000")
	w.authority(t, "fa-low", SampleAdmin3, "USD", "1000")
	w.code(t, "not the impact requester", w.formulaCall(w.a, formulaRequestApproval, subject), http.StatusForbidden, string(commands.PermissionDenied))
	w.code(t, "a member without the right", w.formulaCall(m, formulaRequestApproval, subject), http.StatusForbidden, string(commands.PermissionDenied))
	w.code(t, "a tampered subject digest", w.formulaCall(w.b, formulaRequestApproval, formulaDigestA), http.StatusConflict, string(commands.EvidenceStale))
	w.plant(t, ws, "pricing", 1, "USD", "10.00", "c-late")
	w.code(t, "a candidate added after the impact", w.formulaCall(w.b, formulaRequestApproval, subject), http.StatusConflict, string(commands.EvidenceStale))
	store := &w.s.chargeProducer.candidates
	store.mu.Lock()
	delete(store.records, [2]string{ws, "c-late"})
	store.mu.Unlock()
	fields := ok(t, "request", w.formulaCall(w.b, formulaRequestApproval, subject))
	id := "formula-" + subject[:32]
	if fields["state"] != formulaRequested || fields["request"] != id || fields["request_state"] != approvals.StatePending || fields["amount"] != "5000" ||
		fields["currency"] != "USD" || fields["policy_revision"] != "1" {
		t.Fatalf("request %v", fields)
	}
	recorded, err := w.s.approvals.RequestOf(ws, id)
	impact := view.Impact.Impact
	if err != nil || recorded.Subject.Stage != approvals.StageFormula || recorded.Subject.Target != "frev-"+handPrintPlain("pricing", "1")[:40] ||
		recorded.Subject.Author != SampleAdmin || recorded.Requester != SampleAdmin2 || len(recorded.Subject.Digests) != 3 ||
		recorded.Subject.Digests["input"] != impact.ManifestDigest || recorded.Subject.Digests["result"] != impact.ResultDigest || recorded.Subject.Digests["rule"] != view.Digest {
		t.Fatalf("approvals subject %+v %v", recorded, err)
	}
	may := func(a actor) bool { return w.revisionRead(t, a)["viewer_may_approve"] == true }
	if may(w.c) || may(w.a) || may(w.b) {
		t.Fatal("viewer_may_approve below the amount")
	}
	w.code(t, "the author", w.formulaCall(w.a, formulaApprove, subject), http.StatusForbidden, string(commands.SelfApprovalDenied))
	w.code(t, "the requester", w.formulaCall(w.b, formulaApprove, subject), http.StatusForbidden, string(commands.SelfApprovalDenied))
	w.code(t, "an authority below the amount", w.formulaCall(w.c, formulaApprove, subject), http.StatusForbidden, string(commands.PermissionDenied))
	w.code(t, "a member", w.formulaCall(m, formulaApprove, subject), http.StatusForbidden, string(commands.PermissionDenied))
	w.authority(t, "fa-top-2", SampleAdmin3, "USD", "5000")
	if !may(w.c) || may(w.a) || may(w.b) {
		t.Fatal("viewer_may_approve at the amount")
	}
	w.code(t, "a tampered digest at approval", w.formulaCall(w.c, formulaApprove, formulaDigestB), http.StatusConflict, string(commands.EvidenceStale))
	decided := ok(t, "approve", w.formulaCall(w.c, formulaApprove, subject))
	if decided["state"] != formula.StateApprovalRecorded || decided["request_state"] != approvals.StateApproved {
		t.Fatalf("approve %v", decided)
	}
	after := w.state(t, "pricing", 1)
	if approval := after.Impact.Approval; approval == nil || approval.Request != id || approval.Requester != SampleAdmin2 || !slices.Equal(approval.Approvers, []string{SampleAdmin3}) ||
		approval.Amount != "5000" || approval.Policy != "formula_activation-r1" {
		t.Fatalf("recorded approval %+v", after.Impact)
	}
	read := w.revisionRead(t, w.c)
	if read["viewer_may_approve"] != false || read["impact"].(map[string]any)["approval_request"].(map[string]any)["state"] != approvals.StateApproved {
		t.Fatalf("read after approval %v", read["impact"])
	}
	entries := w.entries(t)
	if last := entries[len(entries)-1]; last.Op.Kind != formula.OpApproval || last.Actor != SampleAdmin3 {
		t.Fatalf("journal %+v", last)
	}
	w.code(t, "a request while the approval is live", w.formulaCall(w.b, formulaRequestApproval, subject), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	g := formulaWorld{world: w.restart(nil)}
	g.a, g.b, g.c = g.as(AdminLogin), g.as(Admin2Login), g.as(Admin3Login)
	g.must(g.s.grantFormulas(SampleAdmin3, g.s.clock()))
	g.authority(t, "fa-again", SampleAdmin3, "USD", "5000")
	again := ok(t, "request after a restart", g.formulaCall(g.b, formulaRequestApproval, subject))
	reset := g.state(t, "pricing", 1)
	entries = g.entries(t)
	if again["revision_state"] != formula.StateImpactRecorded || reset.State != formula.StateImpactRecorded || len(reset.History) != 1 ||
		entries[len(entries)-1].Op.Kind != formula.OpApprovalReset || entries[len(entries)-1].Actor != SampleAdmin2 {
		t.Fatalf("reset %v %+v", again, reset)
	}
}

func handPrintPlain(fields ...string) string {
	return handPrint(fields[0], fields[1:]...)
}

func approvalProfile(t *testing.T) decimal.Profile {
	t.Helper()
	profile, err := decimal.NewProfile(decimal.ProfileSpec{ID: "prelaunch-approval", Revision: "1", InputIntegerDigits: 14, InputScale: 8, ResultIntegerDigits: 16, ResultScale: 8, IntermediateDigits: 80})
	if err != nil {
		t.Fatal(err)
	}
	return profile
}

func TestARejectionAndASupersedingImpactEndTheRequest(t *testing.T) {
	w := approvalSetup(t)
	ws := w.s.Workspace()
	w.authority(t, "fa-top", SampleAdmin3, "USD", "5000")
	first := w.impactBy(t, w.b, 1)
	ok(t, "request", w.formulaCall(w.b, formulaRequestApproval, first))
	w.code(t, "an unknown rejection reason", w.formulaCall(w.c, formulaReject, first, "reason", "dislike"), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	rejected := ok(t, "reject", w.formulaCall(w.c, formulaReject, first, "reason", "missing_evidence"))
	if rejected["request_state"] != approvals.StateRejected || rejected["state"] != formula.StateImpactRecorded {
		t.Fatalf("reject %v", rejected)
	}
	w.code(t, "approve after rejection", w.formulaCall(w.b, formulaApprove, first), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	w.code(t, "a request again after rejection", w.formulaCall(w.b, formulaRequestApproval, first), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	w.code(t, "the rejecter decides again", w.formulaCall(w.c, formulaApprove, first), http.StatusConflict, string(commands.EvidenceStale))
	if w.revisionRead(t, w.c)["viewer_may_approve"] != false {
		t.Fatal("viewer_may_approve after rejection")
	}
	second := w.impactBy(t, w.b, 1)
	if second == first {
		t.Fatal("the second impact kept the subject")
	}
	ok(t, "second request", w.formulaCall(w.b, formulaRequestApproval, second))
	third := w.impactBy(t, w.b, 1)
	old, _ := w.s.approvals.RequestOf(ws, "formula-"+second[:32])
	if old.State != approvals.StateWithdrawn {
		t.Fatalf("the superseded request %s", old.State)
	}
	w.code(t, "approve the superseded subject", w.formulaCall(w.c, formulaApprove, second), http.StatusConflict, string(commands.EvidenceStale))
	ok(t, "third request", w.formulaCall(w.b, formulaRequestApproval, third))
	ok(t, "approve the current subject", w.formulaCall(w.c, formulaApprove, third))
}

func TestAnImpactWithFailedSubjectsOrWithoutAPolicyIsNotApprovable(t *testing.T) {
	w := approvalSetup(t)
	w.authority(t, "fa-top", SampleAdmin3, "USD", "5000")
	w.plantWith(t, w.s.Workspace(), "pricing", 1, "USD", "10.00", func(in *chargeInput) { in.Limits.Rules = 0 }, "c-failed")
	failed := w.impactBy(t, w.b, 1)
	w.code(t, "a failed subject", w.formulaCall(w.b, formulaRequestApproval, failed), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	store := &w.s.chargeProducer.candidates
	store.mu.Lock()
	store.records = nil
	store.mu.Unlock()
	clean := w.impactBy(t, w.b, 1)
	profile := w.s.approvals
	fresh, err := approvals.NewRegistry(approvalProfile(t), approvals.Limits{Workspaces: 100, Admins: 4, Proposals: 100, Authorities: 100, Requests: approvalCap, Items: 100, Executions: 1000}, w.s.clock)
	w.must(err)
	_, err = fresh.Open(w.s.Workspace(), []string{SampleAdmin, SampleAdmin2}, approvals.Actor{ID: SampleAdmin, Kind: approvals.KindHuman})
	w.must(err)
	w.s.approvals = fresh
	w.code(t, "no formula policy", w.formulaCall(w.b, formulaRequestApproval, clean), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	w.s.approvals = profile
	ok(t, "with the policy", w.formulaCall(w.b, formulaRequestApproval, clean))
}

func TestOnlyACurrentFullValuedImpactUnderTheExactPolicyIsApprovable(t *testing.T) {
	w := approvalSetup(t)
	ws := w.s.Workspace()
	w.authority(t, "fa-top", SampleAdmin3, "USD", "5000")
	w.checked(t, "pricing", 2, "3")
	w.checked(t, "pricing", 3, "4")
	w.plant(t, ws, "pricing", 1, "USD", "-5.00", "c-held")
	held := w.impactAt(t, 1, 0)
	w.code(t, "a subject without a value", w.formulaCall(w.b, formulaRequestApproval, held), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	store := &w.s.chargeProducer.candidates
	store.mu.Lock()
	store.records = nil
	store.mu.Unlock()
	sample := w.state(t, "pricing", 3)
	w.impactAt(t, 3, 0)
	sample = w.state(t, "pricing", 3)
	partial := sample.Impact.Impact
	partial.Coverage = formula.CoverageSample
	w.must(w.s.formulaWrite(SampleAdmin2, "sample", func(r *formula.Registry) error {
		_, err := r.RecordImpact(ws, "pricing", 3, SampleAdmin2, partial)
		return err
	}))
	w.code(t, "a sampled impact", w.formulaCallOn(w.b, 3, formulaRequestApproval, w.state(t, "pricing", 3).Impact.Subject), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	stale := w.impactAt(t, 3, 0)
	second := w.impactAt(t, 2, 0)
	ok(t, "request 2", w.formulaCallOn(w.b, 2, formulaRequestApproval, second))
	ok(t, "approve 2", w.formulaCallOn(w.c, 2, formulaApprove, second))
	first := w.impactAt(t, 1, 0)
	ok(t, "request 1", w.formulaCall(w.b, formulaRequestApproval, first))
	ok(t, "approve 1", w.formulaCall(w.c, formulaApprove, first))
	w.must(w.s.formulaWrite(SampleAdmin2, "activate", func(r *formula.Registry) error {
		_, err := r.Activate(ws, "pricing", 1, SampleAdmin2, w.s.clock().UTC().Truncate(24*time.Hour))
		return err
	}))
	w.code(t, "an impact from an earlier epoch", w.formulaCallOn(w.b, 3, formulaRequestApproval, stale), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	current := w.impactAt(t, 2, 1)
	if old, _ := w.s.approvals.RequestOf(ws, "formula-"+second[:32]); old.State != approvals.StateWithdrawn {
		t.Fatalf("the superseded approved request %s", old.State)
	}
	w.must(w.s.formulaWrite(SampleAdmin2, "withdraw", func(r *formula.Registry) error {
		_, err := r.Withdraw(ws, "pricing", 2, SampleAdmin2, "stopped")
		return err
	}))
	w.code(t, "a withdrawn revision", w.formulaCallOn(w.b, 2, formulaRequestApproval, current), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	fresh := w.impactAt(t, 3, 1)
	narrow := approvals.Proposal{ID: "narrow-formula", Kind: approvals.ProposePolicy, Policy: approvals.Policy{Stage: approvals.StageFormula, Revision: 2, Approvals: 1,
		Required: []string{"input", "result"}, Validity: 24 * time.Hour}}
	_, err := w.s.approvals.Propose(ws, narrow, approvals.Actor{ID: SampleAdmin, Kind: approvals.KindHuman})
	w.must(err)
	_, err = w.s.approvals.Confirm(ws, narrow.ID, approvals.Actor{ID: SampleAdmin2, Kind: approvals.KindHuman})
	w.must(err)
	w.code(t, "a policy without the rule digest", w.formulaCallOn(w.b, 3, formulaRequestApproval, fresh), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
}

func TestNeitherTheAuthorNorTheRequesterMayApprove(t *testing.T) {
	w := approvalSetup(t)
	w.authority(t, "fa-top", SampleAdmin3, "USD", "5000")
	ok(t, "draft", w.run(w.c, fc(formulaDraft), formulaTarget, revisionFields("pricing", 2, "text", fmt.Sprintf(impactText, "3"))))
	ok(t, "check", w.run(w.c, fc(formulaCheck), formulaTarget, revisionFields("pricing", 2)))
	authored := w.impactAt(t, 2, 0)
	ok(t, "request on the authored revision", w.formulaCallOn(w.b, 2, formulaRequestApproval, authored))
	if read := w.get(w.c, "/pricing/revisions/2"); read.status != http.StatusOK || read.body["viewer_may_approve"] != false {
		t.Fatalf("the author %d %v", read.status, read.body["viewer_may_approve"])
	}
	ok(t, "impact by the approver", w.startImpact(w.c, "pricing", 1, 0))
	w.drain()
	requested := w.state(t, "pricing", 1).Impact.Subject
	ok(t, "request by the approver", w.formulaCall(w.c, formulaRequestApproval, requested))
	if w.revisionRead(t, w.c)["viewer_may_approve"] != false {
		t.Fatal("the requester may approve")
	}
	w.code(t, "the requester approves", w.formulaCall(w.c, formulaApprove, requested), http.StatusForbidden, string(commands.SelfApprovalDenied))
}
