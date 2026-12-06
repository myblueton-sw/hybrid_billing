package server

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
)

var stageProposalFaults = []string{"pricing-template-impact", "charge-binding-impact", "formula-policy-impact", "formula-authority-impact", "fx-policy-policy-impact",
	"fx-snapshot-policy-impact", "fx-policy-authority-impact", "fx-snapshot-authority-impact", "formula-request-impact", "fx-request-impact"}

func pendingImpact(t *testing.T, f world, a actor, effect, user string) map[string]int {
	t.Helper()
	id, _ := f.prepared(t, a, effect, user)
	counts := map[string]int{}
	for _, value := range f.bulkRead(a, "/"+id).body["impact"].(map[string]any)["pending"].([]any) {
		row := value.(map[string]any)
		counts[row["store"].(string)] += whole(row["count"])
	}
	return counts
}

func (w fxWorld) pendingStage(t *testing.T, a actor, prefix, id string, fields map[string]string) {
	t.Helper()
	ok(t, prefix+" pending", w.run(a, prefix+".propose", id, fields))
}

func TestARevokedActorsStageProposalsAndRequestsAreCounted(t *testing.T) {
	w := fxApprovalSetup(t)
	w.fxReady(t)
	digest := w.fxVersion(t, w.a, 1, "2026-11-20")
	ok(t, "request", w.onVersion(w.b, fxPolicyRequestApproval, 1, digest))
	day := w.s.clock().UTC()
	authority := map[string]string{"recipient": SampleAdmin3, "currency": "KRW", "limit": "100", "from": day.Format(time.DateOnly),
		"to": day.Add(30 * 24 * time.Hour).Format(time.DateOnly)}
	w.pendingStage(t, w.b, "fx_policy_approval_policy", "fxp-2", map[string]string{"policy_revision": "2", "approvals": "1", "validity_hours": "24", "required": "rule"})
	w.pendingStage(t, w.b, "fx_snapshot_approval_policy", "fxs-1", map[string]string{"policy_revision": "1", "approvals": "1", "validity_hours": "24", "required": "fx"})
	w.pendingStage(t, w.b, "fx_policy_approval_authority", "fxpa-2", authority)
	w.pendingStage(t, w.b, "fx_snapshot_approval_authority", "fxsa-1", authority)
	w.pendingStage(t, w.b, "formula_policy", "fp-2", map[string]string{"policy_revision": "2", "approvals": "1", "validity_hours": "24", "required": "input,result,rule"})
	w.pendingStage(t, w.b, "formula_authority", "fa-1", authority)
	w.pendingStage(t, w.a, "formula_authority", "fa-other", authority)
	counts := pendingImpact(t, w.world, w.a, "suspend_user", SampleAdmin2)
	for store, want := range map[string]int{"fx_policy_approval_policy_proposals": 1, "fx_snapshot_approval_policy_proposals": 1, "fx_policy_approval_authority_proposals": 1,
		"fx_snapshot_approval_authority_proposals": 1, "formula_policy_proposals": 1, "formula_authority_proposals": 1, "fx_approval_requests": 1, "formula_approval_requests": 0,
		"pricing_template_proposals": 0, "charge_binding_proposals": 0} {
		if counts[store] != want {
			t.Errorf("%s: %d, want %d (%v)", store, counts[store], want, counts)
		}
	}
	staged := w.stage(w.a, "", SampleAdmin2)
	for _, fault := range stageProposalFaults {
		w.s.fault = func(at string) bool { return at == fault }
		w.code(t, fault, w.prepare(w.a, field(staged, "draft"), "suspend_user"), http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
	}
	w.s.fault = nil
}

func TestARevokedActorsFormulaRequestIsCounted(t *testing.T) {
	w := approvalSetup(t)
	subject := w.impactBy(t, w.b, 1)
	w.authority(t, "fa-top", SampleAdmin3, "USD", "5000")
	ok(t, "request", w.formulaCall(w.b, formulaRequestApproval, subject))
	counts := pendingImpact(t, w.world, w.a, "suspend_user", SampleAdmin2)
	if counts["formula_approval_requests"] != 1 || counts["fx_approval_requests"] != 0 || counts["formula_authority_proposals"] != 0 {
		t.Fatal(counts)
	}
	ok(t, "reject", w.formulaCall(w.c, formulaReject, subject, "reason", "missing_evidence"))
	if tally, err := formulaRequestTally(w.s); err != nil || len(tally) != 0 {
		t.Fatal("a rejected request counted", tally, err)
	}
	if counts := pendingImpact(t, w.world, w.a, "suspend_user", SampleAdmin3); counts["formula_approval_requests"] != 0 {
		t.Fatal(counts)
	}
}

func TestPricingTemplateProposalsAreCountedApartFromPolicies(t *testing.T) {
	f, maker, _, spec, _ := policyHTTPWorld(t)
	prepared := policyRead(f, maker, "prepare", "pending-policy", map[string]string{"spec": spec})
	f.ok(t, "policy", policyMutate(f, maker, "propose", "pending-policy", policyProposalFields(prepared, spec)), pricingpolicy.Pending, "")
	f.ok(t, "template", proposeTemplate(f, maker, "pending-template", policySpecText(t, templateHTTPSpec()), nil), pricingpolicy.Pending, "")
	counts := pendingImpact(t, f, f.as(AdminLogin), "suspend_membership", SampleMember)
	if counts["pricing_policy_proposals"] != 1 || counts["pricing_template_proposals"] != 1 || counts["charge_binding_proposals"] != 0 {
		t.Fatal(counts)
	}
}

func TestARevokedProposersPendingStageProposalsCannotTakeEffect(t *testing.T) {
	w := fxApprovalSetup(t)
	day := w.s.clock().UTC()
	authority := func(limit string) map[string]string {
		return map[string]string{"recipient": SampleAdmin3, "currency": "KRW", "limit": limit, "from": day.Format(time.DateOnly), "to": day.Add(30 * 24 * time.Hour).Format(time.DateOnly)}
	}
	policy := ok(t, "control policy", w.run(w.b, "fx_snapshot_approval_policy.propose", "fxs-1", map[string]string{"policy_revision": "1", "approvals": "1",
		"validity_hours": "24", "required": "fx"}))
	ok(t, "control policy confirmation", w.run(w.a, "fx_snapshot_approval_policy.confirm", "fxs-1", map[string]string{"digest": policy["digest"].(string)}))
	control := ok(t, "control authority", w.run(w.b, "fx_snapshot_approval_authority.propose", "fxsa-1", authority("50")))
	ok(t, "control confirmation", w.run(w.a, "fx_snapshot_approval_authority.confirm", "fxsa-1", map[string]string{"digest": control["digest"].(string)}))
	pending := map[string]map[string]any{
		"formula_policy.fp-2": ok(t, "formula policy", w.run(w.b, "formula_policy.propose", "fp-2", map[string]string{"policy_revision": "2", "approvals": "1",
			"validity_hours": "24", "required": "input,result,rule"})),
		"fx_policy_approval_authority.fxpa-1": ok(t, "fx authority", w.run(w.b, "fx_policy_approval_authority.propose", "fxpa-1", authority("100"))),
	}
	counts := pendingImpact(t, w.world, w.a, "suspend_user", SampleAdmin2)
	if counts["fx_snapshot_approval_policy_proposals"] != 0 || counts["fx_snapshot_approval_authority_proposals"] != 0 || counts["formula_policy_proposals"] != 1 ||
		counts["fx_policy_approval_authority_proposals"] != 1 {
		t.Fatal("confirmed proposals counted as pending", counts)
	}
	id, digest := w.world.prepared(t, w.a, "suspend_user", SampleAdmin2)
	if got := w.execute(w.a, id, digest); got.status != 202 {
		t.Fatal(got.raw)
	}
	for key, proposed := range pending {
		prefix, target, _ := strings.Cut(key, ".")
		w.code(t, key, w.run(w.a, prefix+".confirm", target, map[string]string{"digest": proposed["digest"].(string)}), http.StatusForbidden, string(commands.PermissionDenied))
	}
}

func TestStageProposalStoresAreAllRechecked(t *testing.T) {
	if len(stageProposalStores) != 10 {
		t.Fatal(len(stageProposalStores))
	}
	for _, store := range stageProposalStores {
		if !store.rechecked {
			t.Errorf("%s is not rechecked", store.name)
		}
	}
}

func TestPendingRequestTallySkipsOnlyMissingRequests(t *testing.T) {
	f := setup(t, SeedSample).ready()
	stages := map[string]bool{approvals.StageFormula: true}
	if tally, err := pendingRequestTally(f.s, stages, []string{"formula-missing"}); err != nil || len(tally) != 0 {
		t.Fatal("a missing request", tally, err)
	}
	if _, err := pendingRequestTally(f.s, stages, []string{"formula-missing", "not a valid id"}); !errors.Is(err, approvals.ErrInvalid) {
		t.Fatal("an unreadable request was skipped", err)
	}
}
