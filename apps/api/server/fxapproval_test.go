package server

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

func fxApprovalSetup(t *testing.T) fxWorld {
	t.Helper()
	w := fxSetup(t, nil)
	if err := w.s.grantFX(SampleAdmin3, w.s.clock()); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w fxWorld) stagePolicy(t *testing.T, prefix, id, revision, required string) {
	t.Helper()
	proposed := ok(t, "stage policy proposal", w.run(w.a, prefix+".propose", id, map[string]string{"policy_revision": revision, "approvals": "1", "validity_hours": "24",
		"required": required}))
	ok(t, "stage policy confirmation", w.run(w.b, prefix+".confirm", id, map[string]string{"digest": proposed["digest"].(string)}))
}

func (w fxWorld) fxAuthority(t *testing.T, prefix, id, recipient, currency, limit string) {
	t.Helper()
	day := w.s.clock().UTC()
	proposed := ok(t, "authority proposal", w.run(w.a, prefix+".propose", id, map[string]string{"recipient": recipient, "currency": currency, "limit": limit,
		"from": day.Format(time.DateOnly), "to": day.Add(30 * 24 * time.Hour).Format(time.DateOnly)}))
	ok(t, "authority confirmation", w.run(w.b, prefix+".confirm", id, map[string]string{"digest": proposed["digest"].(string)}))
}

func (w fxWorld) fxVersion(t *testing.T, a actor, version int, effective string) string {
	t.Helper()
	recorded := ok(t, "version", w.run(a, fxc(fxPolicyRecord), fxTarget, fxPolicyFields(version, map[string]string{"effective": effective})))
	return recorded["digest"].(string)
}

func (w fxWorld) onVersion(a actor, kind string, version int, digest string, more ...string) reply {
	w.t.Helper()
	fields := map[string]string{"policy": "usd", "version": fmt.Sprint(version), "digest": digest}
	for index := 0; index+1 < len(more); index += 2 {
		fields[more[index]] = more[index+1]
	}
	return w.runWith(a, w.revision(w.a), fxc(kind), fxTarget, fields)
}

func (w fxWorld) versionView(t *testing.T, number int) fx.VersionView {
	t.Helper()
	found, err := w.s.fx.registry.Policy(w.s.Workspace(), "usd")
	if err != nil || len(found.Versions) < number {
		t.Fatalf("policy %+v %v", found, err)
	}
	return found.Versions[number-1]
}

func (w fxWorld) fxReady(t *testing.T) {
	t.Helper()
	w.stagePolicy(t, "fx_policy_approval_policy", "fxp-1", "1", "rule")
	w.fxAuthority(t, "fx_policy_approval_authority", "top", SampleAdmin3, "KRW", "5000")
}

const fxPolicyApprovalAuthority = "fx_policy_approval_authority"

func TestFXStageCommandsRequireExactlyTheirDigest(t *testing.T) {
	w := fxApprovalSetup(t)
	found := map[string]bool{}
	for _, entry := range w.s.commands.Catalogue() {
		if strings.HasPrefix(entry.ID, "fx_policy_approval_") || strings.HasPrefix(entry.ID, "fx_snapshot_approval_") {
			found[entry.ID] = true
			if entry.Permission.Action != gate.AdministerInstallation {
				t.Errorf("%s: %+v", entry.ID, entry.Permission)
			}
		}
	}
	if len(found) != 16 || !found["fx_policy_approval_policy.current"] || !found["fx_snapshot_approval_authority.revoke"] {
		t.Fatalf("stage commands %v", found)
	}
	for prefix, good := range map[string]string{"fx_policy_approval_policy": "rule", "fx_snapshot_approval_policy": "fx"} {
		for _, required := range []string{"result", "input,result", "fx,rule", "fx,result", "result,rule", map[string]string{"rule": "fx", "fx": "rule"}[good]} {
			w.code(t, prefix+" "+required, w.run(w.a, prefix+".propose", "p-"+strings.ReplaceAll(required, ",", "-"), map[string]string{"policy_revision": "1", "approvals": "1",
				"validity_hours": "24", "required": required}), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
		}
		w.stagePolicy(t, prefix, "good-"+good, "1", good)
	}
	for stage, want := range map[string]string{approvals.StageFXPolicy: "rule", approvals.StageFXSnapshot: "fx"} {
		if policy, err := w.s.approvals.PolicyOf(w.s.Workspace(), stage); err != nil || strings.Join(policy.Required, ",") != want {
			t.Errorf("%s %+v %v", stage, policy, err)
		}
	}
	for _, required := range []string{"rule", "fx", "input"} {
		w.code(t, "charge "+required, w.run(w.a, "financial_policy.propose", "charge-"+required, map[string]string{"policy_revision": "2", "approvals": "1",
			"validity_hours": "24", "required": required}), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	}
	for _, stage := range []string{approvals.StageCharge, approvals.StageERPFinal} {
		if policy, err := w.s.approvals.PolicyOf(w.s.Workspace(), stage); err != nil || strings.Join(policy.Required, ",") != "input,result" || policy.Revision != 1 {
			t.Errorf("existing stage %s %+v %v", stage, policy, err)
		}
	}
	got := w.call("fx_policy_approval_policy.current", `{"request_id":"fx-policy-read","target_id":"`+approvals.StageFXPolicy+`","body":{}}`, w.a.cookie, w.a.csrf)
	if current := ok(t, "current", got); current["required"] != "rule" {
		t.Fatalf("current %v", current)
	}
}

func TestFXPolicyApprovalNeedsAStagePolicyAndTheTopAuthority(t *testing.T) {
	w := fxApprovalSetup(t)
	digest := w.fxVersion(t, w.a, 1, "2026-11-20")
	request := func(a actor) reply { return w.onVersion(a, fxPolicyRequestApproval, 1, digest) }
	w.code(t, "no stage policy", request(w.b), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	w.stagePolicy(t, "fx_policy_approval_policy", "fxp-1", "1", "rule")
	w.code(t, "no authority", request(w.b), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	w.fxAuthority(t, fxPolicyApprovalAuthority, "eur", SampleAdmin3, "EUR", "9000")
	w.code(t, "an authority in another currency", request(w.b), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	w.fxAuthority(t, fxPolicyApprovalAuthority, "top", SampleMember, "KRW", "5000")
	w.fxAuthority(t, fxPolicyApprovalAuthority, "low", SampleAdmin3, "KRW", "1000")
	w.code(t, "a member without the right", request(w.m), http.StatusForbidden, string(commands.PermissionDenied))
	w.code(t, "a tampered version digest", w.onVersion(w.b, fxPolicyRequestApproval, 1, strings.Repeat("a", 64)), http.StatusConflict, string(commands.EvidenceStale))
	w.code(t, "a missing version", w.onVersion(w.b, fxPolicyRequestApproval, 2, digest), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	fields := ok(t, "request", request(w.b))
	view := w.versionView(t, 1)
	id := fields["request"].(string)
	if fields["state"] != fxRequested || fields["request_state"] != approvals.StatePending || fields["amount"] != "5000" || fields["currency"] != "KRW" ||
		view.Request == nil || view.Request.Request != id || view.Request.Requester != SampleAdmin2 || view.Requests != 1 || view.State != fx.VersionAwaiting {
		t.Fatalf("request %v %+v", fields, view)
	}
	if entry := w.last(t); entry.Op.Kind != fx.OpApprovalRequest || entry.Op.Reference != id || entry.Op.Actor != SampleAdmin2 || entry.Actor != SampleAdmin2 {
		t.Fatalf("journal %+v", entry)
	}
	recorded, err := w.s.approvals.RequestOf(w.s.Workspace(), id)
	if err != nil || recorded.Subject.Stage != approvals.StageFXPolicy || recorded.Subject.Target != fxPolicyApprovalTarget(w.s.Workspace(), "usd", 1) ||
		!strings.HasPrefix(recorded.Subject.Target, "fxpv-") || len(recorded.Subject.Target) != 45 || recorded.Subject.Author != SampleAdmin ||
		len(recorded.Subject.Digests) != 1 || recorded.Subject.Digests["rule"] != digest || recorded.Requester != SampleAdmin2 {
		t.Fatalf("approvals subject %+v %v", recorded, err)
	}
	before := len(w.entries(t))
	if again := ok(t, "a repeated request", request(w.b)); again["request"] != id || len(w.entries(t)) != before {
		t.Fatalf("a repeat %v", again)
	}
	approve := func(a actor) reply { return w.onVersion(a, fxPolicyApprove, 1, digest) }
	w.code(t, "the author", approve(w.a), http.StatusForbidden, string(commands.SelfApprovalDenied))
	w.code(t, "the requester", approve(w.b), http.StatusForbidden, string(commands.SelfApprovalDenied))
	w.code(t, "an authority below the amount", approve(w.c), http.StatusForbidden, string(commands.PermissionDenied))
	w.code(t, "a member", approve(w.m), http.StatusForbidden, string(commands.PermissionDenied))
	for _, kind := range []string{approvals.KindAssistant, approvals.KindSystem} {
		if _, err := w.s.approvals.Decide(w.s.Workspace(), id, approvals.Decision{Verdict: approvals.VerdictApprove}, approvals.Actor{ID: SampleMember, Kind: kind}); err == nil ||
			err.Error() != (approvals.Refusal{Reason: approvals.ReasonAINotAllowed}).Error() {
			t.Errorf("%s actor: %v", kind, err)
		}
	}
	w.code(t, "an activation before the approval", w.onVersion(w.c, fxPolicyActivate, 1, digest), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	w.fxAuthority(t, fxPolicyApprovalAuthority, "top-2", SampleAdmin3, "KRW", "5000")
	w.code(t, "a tampered digest at approval", w.onVersion(w.c, fxPolicyApprove, 1, strings.Repeat("b", 64)), http.StatusConflict, string(commands.EvidenceStale))
	decided := ok(t, "approve", approve(w.c))
	if decided["request_state"] != approvals.StateApproved || decided["version_state"] != fx.VersionAwaiting || len(w.entries(t)) != before {
		t.Fatalf("approve %v", decided)
	}
}

func TestFXPolicyActivationExecutesEachVersionOnce(t *testing.T) {
	w := fxApprovalSetup(t)
	w.fxReady(t)
	first := w.fxVersion(t, w.a, 1, "2026-11-20")
	ok(t, "request", w.onVersion(w.b, fxPolicyRequestApproval, 1, first))
	ok(t, "approve", w.onVersion(w.c, fxPolicyApprove, 1, first))
	activate := func(a actor, version int, digest string) reply {
		return w.onVersion(a, fxPolicyActivate, version, digest)
	}
	w.code(t, "the author activates", activate(w.a, 1, first), http.StatusForbidden, string(commands.SelfApprovalDenied))
	w.code(t, "the requester activates", activate(w.b, 1, first), http.StatusForbidden, string(commands.SelfApprovalDenied))
	w.code(t, "a member activates", activate(w.m, 1, first), http.StatusForbidden, string(commands.PermissionDenied))
	w.code(t, "a tampered digest", activate(w.c, 1, strings.Repeat("c", 64)), http.StatusConflict, string(commands.EvidenceStale))
	done := ok(t, "activate", activate(w.c, 1, first))
	view := w.versionView(t, 1)
	entry := w.last(t)
	if done["version_state"] != fx.VersionApproved || view.State != fx.VersionApproved || view.Approval == nil || fmt.Sprint(view.Approval.Approvers) != "["+SampleAdmin3+"]" ||
		view.Approval.Reference != done["request"] || entry.Op.Kind != fx.OpPolicyApproval || entry.Actor != SampleAdmin3 || entry.Op.Reference != done["request"] {
		t.Fatalf("activation %v %+v %+v", done, view, entry)
	}
	execution, err := w.s.approvals.ExecutionOf(w.s.Workspace(), done["execution"].(string))
	if err != nil || execution.Outcome.Result != approvals.ResultSucceeded || execution.Actor != SampleAdmin3 || execution.Execution.Target != fxPolicyApprovalTarget(w.s.Workspace(), "usd", 1) {
		t.Fatalf("execution %+v %v", execution, err)
	}
	w.code(t, "a second activation", activate(w.c, 1, first), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	w.code(t, "a request after the activation", w.onVersion(w.b, fxPolicyRequestApproval, 1, first), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	again := execution.Execution
	again.ID = "fxex-again"
	if _, err := w.s.approvals.Execute(w.s.Workspace(), again, approvals.Actor{ID: SampleAdmin3, Kind: approvals.KindHuman}); err == nil ||
		err.Error() != (approvals.Refusal{Reason: approvals.ReasonAlreadyExecuted}).Error() {
		t.Fatalf("the target executed twice: %v", err)
	}
	second := w.fxVersion(t, w.b, 2, "2026-12-01")
	ok(t, "request of the later version", w.onVersion(w.a, fxPolicyRequestApproval, 2, second))
	ok(t, "approve the later version", w.onVersion(w.c, fxPolicyApprove, 2, second))
	if later := ok(t, "activate the later version", activate(w.c, 2, second)); later["version_state"] != fx.VersionApproved {
		t.Fatalf("later %v", later)
	}
}

func TestARejectedFXRequestIsResetByTheNextRequest(t *testing.T) {
	w := fxApprovalSetup(t)
	w.fxReady(t)
	digest := w.fxVersion(t, w.a, 1, "2026-11-20")
	first := ok(t, "request", w.onVersion(w.b, fxPolicyRequestApproval, 1, digest))
	w.code(t, "a rejection without a reason", w.onVersion(w.c, fxPolicyReject, 1, digest), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	w.code(t, "the requester rejects", w.onVersion(w.b, fxPolicyReject, 1, digest, "reason", "other"), http.StatusForbidden, string(commands.SelfApprovalDenied))
	rejected := ok(t, "reject", w.onVersion(w.c, fxPolicyReject, 1, digest, "reason", "missing_evidence"))
	if rejected["request_state"] != approvals.StateRejected {
		t.Fatalf("rejected %v", rejected)
	}
	w.code(t, "an activation of a rejected request", w.onVersion(w.c, fxPolicyActivate, 1, digest), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	second := ok(t, "a new request", w.onVersion(w.b, fxPolicyRequestApproval, 1, digest))
	entries := w.entries(t)
	reset, made := entries[len(entries)-2], entries[len(entries)-1]
	if second["request"] == first["request"] || second["request_state"] != approvals.StatePending || reset.Op.Kind != fx.OpApprovalReset ||
		reset.Op.Reference != first["request"] || made.Op.Kind != fx.OpApprovalRequest || made.Op.Reference != second["request"] || w.versionView(t, 1).Requests != 2 {
		t.Fatalf("second %v %+v %+v", second, reset, made)
	}
}

func TestALiveFXRequestIsWithdrawnOnlyByItsRequesterBeforeANewOne(t *testing.T) {
	w := fxApprovalSetup(t)
	w.fxReady(t)
	digest := w.fxVersion(t, w.a, 1, "2026-11-20")
	first := ok(t, "request", w.onVersion(w.b, fxPolicyRequestApproval, 1, digest))
	before := len(w.entries(t))
	w.code(t, "another holder displaces a pending request", w.onVersion(w.a, fxPolicyRequestApproval, 1, digest), http.StatusUnprocessableEntity,
		string(commands.InvalidStage))
	ok(t, "approve", w.onVersion(w.c, fxPolicyApprove, 1, digest))
	w.code(t, "another holder displaces an approved request", w.onVersion(w.a, fxPolicyRequestApproval, 1, digest), http.StatusUnprocessableEntity,
		string(commands.InvalidStage))
	if len(w.entries(t)) != before {
		t.Fatal("a refused displacement journaled")
	}
	w.fxAuthority(t, fxPolicyApprovalAuthority, "higher", SampleAdmin3, "KRW", "9000")
	second := ok(t, "a re-request by the requester", w.onVersion(w.b, fxPolicyRequestApproval, 1, digest))
	old, err := w.s.approvals.RequestOf(w.s.Workspace(), first["request"].(string))
	if err != nil || old.State != approvals.StateWithdrawn || old.EndedBy != SampleAdmin2 || second["request"] == first["request"] || second["amount"] != "9000" {
		t.Fatalf("the old request %+v %v %v", old, err, second)
	}
	ok(t, "reject", w.onVersion(w.c, fxPolicyReject, 1, digest, "reason", "other"))
	if third := ok(t, "a request by another holder after the end", w.onVersion(w.a, fxPolicyRequestApproval, 1, digest)); third["request_state"] != approvals.StatePending {
		t.Fatalf("third %v", third)
	}
}

func TestAPendingFXRequestLostAtRestartIsResetByTheNextRequest(t *testing.T) {
	w := fxApprovalSetup(t)
	w.fxReady(t)
	digest := w.fxVersion(t, w.a, 1, "2026-11-20")
	first := ok(t, "request", w.onVersion(w.b, fxPolicyRequestApproval, 1, digest))
	g := fxWorld{world: w.restart(nil)}
	g.a, g.b, g.c, g.m = g.as(AdminLogin), g.as(Admin2Login), g.as(Admin3Login), g.as(MemberLogin)
	if err := g.s.grantFX(SampleAdmin3, g.s.clock()); err != nil {
		t.Fatal(err)
	}
	if view := g.versionView(t, 1); view.Request == nil || view.Request.Request != first["request"] {
		t.Fatalf("the recorded request did not survive %+v", view)
	}
	if _, err := g.s.approvals.RequestOf(g.s.Workspace(), first["request"].(string)); err == nil {
		t.Fatal("the approvals request survived the restart")
	}
	g.code(t, "an approval of the lost request", g.onVersion(g.c, fxPolicyApprove, 1, digest), http.StatusConflict, string(commands.EvidenceStale))
	g.fxReady(t)
	again := ok(t, "the request after the restart", g.onVersion(g.b, fxPolicyRequestApproval, 1, digest))
	entries := g.entries(t)
	reset := entries[len(entries)-2]
	if again["request"] == first["request"] || reset.Op.Kind != fx.OpApprovalReset || reset.Actor != SampleAdmin2 || reset.Op.Reference != first["request"] {
		t.Fatalf("reset %v %+v", again, reset)
	}
	ok(t, "approve", g.onVersion(g.c, fxPolicyApprove, 1, digest))
	ok(t, "activate", g.onVersion(g.c, fxPolicyActivate, 1, digest))
}

func TestAnFXApprovalOfAnotherDigestIsRefusedAtActivation(t *testing.T) {
	w := fxApprovalSetup(t)
	w.fxReady(t)
	digest := w.fxVersion(t, w.a, 1, "2026-11-20")
	first := ok(t, "request", w.onVersion(w.b, fxPolicyRequestApproval, 1, digest))
	g := fxWorld{world: w.restart(nil)}
	g.a, g.b, g.c = g.as(AdminLogin), g.as(Admin2Login), g.as(Admin3Login)
	if err := g.s.grantFX(SampleAdmin3, g.s.clock()); err != nil {
		t.Fatal(err)
	}
	g.fxReady(t)
	ws := g.s.Workspace()
	tampered := approvals.Subject{ID: first["request"].(string), Stage: approvals.StageFXPolicy, Target: fxPolicyApprovalTarget(ws, "usd", 1), Author: SampleAdmin,
		Digests: map[string]string{"rule": strings.Repeat("d", 64)}, Amount: "5000", Currency: "KRW"}
	if _, err := g.s.approvals.Request(ws, tampered, approvals.Actor{ID: SampleAdmin2, Kind: approvals.KindHuman}); err != nil {
		t.Fatal(err)
	}
	if _, err := g.s.approvals.Decide(ws, tampered.ID, approvals.Decision{Verdict: approvals.VerdictApprove}, approvals.Actor{ID: SampleAdmin3, Kind: approvals.KindHuman}); err != nil {
		t.Fatal(err)
	}
	before := len(g.entries(t))
	g.code(t, "a tampered subject", g.onVersion(g.c, fxPolicyActivate, 1, digest), http.StatusConflict, string(commands.EvidenceStale))
	if view := g.versionView(t, 1); view.State != fx.VersionAwaiting || len(g.entries(t)) != before {
		t.Fatalf("a tampered approval activated %+v", view)
	}
}

func TestAnFXAppendFailureAfterExecutionReportsFailedAndStopsWrites(t *testing.T) {
	w := fxApprovalSetup(t)
	w.fxReady(t)
	digest := w.fxVersion(t, w.a, 1, "2026-11-20")
	requested := ok(t, "request", w.onVersion(w.b, fxPolicyRequestApproval, 1, digest))
	ok(t, "approve", w.onVersion(w.c, fxPolicyApprove, 1, digest))
	w.s.fault = func(at string) bool { return at == "fx-append" }
	w.code(t, "the failing activation", w.onVersion(w.c, fxPolicyActivate, 1, digest), http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
	w.s.fault = nil
	id := fxExecutionPrefix + requested["request"].(string)[len(fxRequestPrefix):]
	execution, err := w.s.approvals.ExecutionOf(w.s.Workspace(), id)
	if err != nil || execution.Outcome.Result != approvals.ResultFailed || execution.Outcome.Reason != "external_error" || !w.s.fx.registry.Failed() {
		t.Fatalf("execution %+v %v", execution, err)
	}
	w.code(t, "a write after the failure", w.run(w.a, fxc(fxPolicyRecord), fxTarget, fxPolicyFields(2, map[string]string{"effective": "2026-12-01"})),
		http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
	if view := w.versionView(t, 1); view.State != fx.VersionAwaiting || view.Approval != nil {
		t.Fatalf("the failed activation changed memory %+v", view)
	}
}

func TestFXApprovalCommandsBuildOnlyHumanSessionActors(t *testing.T) {
	data, err := os.ReadFile("fxapproval.go")
	if err != nil {
		t.Fatal(err)
	}
	body := string(data)
	if strings.Count(body, "approvals.Actor{") != 1 || !strings.Contains(body, "approvals.Actor{ID: user, Kind: approvals.KindHuman}") ||
		strings.Contains(body, "KindAssistant") || strings.Contains(body, "KindSystem") || strings.Count(body, "fxHuman(") != 6 {
		t.Errorf("fxapproval.go builds another actor")
	}
}
