package server

import (
	"bytes"
	"log/slog"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

var holdAllowed = []string{
	"access.reject_request", "access.request_revoke", "access.revoke_bundle", "access.revoke_delegation", "access.withdraw_request", "adjustment.decline", "adjustment.retire_cancel", "adjustment.withdraw", "bill_run.close_withdraw",
	"bulk_revocation.add_target_list", "bulk_revocation.add_targets", "bulk_revocation.discard", "bulk_revocation.execute", "bulk_revocation.prepare", "bulk_revocation.remove_targets",
	"charge_binding.revoke", "claim.release", "claim.reversal_cancel", "claim.revision_withdraw", "closing.waiver_withdraw", "connectors.binding_retire",
	"connectors.collection_abandon", "connectors.collection_hold", "connectors.source_connection_revoke", "connectors.source_key_retire", "contract.change_withdraw", "contract.policy_withdraw",
	"contract.settle_withdraw", "contract.start_withdraw", "contract.terms_withdraw", "correction.withdraw", "document_authority.reject", "document_authority.withdraw", "document_evidence.revoke",
	"erp_final.reject", "erp_final_authority.revoke", "erp_final_permission.reject", "erp_final_permission.withdraw", "erp_final_request_permission.reject", "erp_final_request_permission.withdraw",
	"financial_authority.revoke", "financial_charge.reject", "financial_permission.reject", "financial_permission.withdraw", "financial_request_permission.reject", "financial_request_permission.withdraw",
	"formula.reject", "formula.withdraw", "formula_authority.revoke", "fx.observation_void", "fx.policy_reject", "fx.policy_withdraw",
	"fx.snapshot_reject", "fx.snapshot_withdraw", "fx.void_approve", "fx_policy_approval_authority.revoke", "fx_snapshot_approval_authority.revoke", "identity.depart_user",
	"identity.remove_membership", "identity.revoke_invitation", "identity.suspend_membership", "identity.suspend_user", "input.reject", "input_authority.reject",
	"input_authority.withdraw", "installation.withdraw", "intake.source_abandon", "integrations.destination_revoke", "integrations.destination_stop", "integrations.event_source_unbind",
	"integrations.event_type_revoke", "integrations.letter_withdraw_dismiss", "integrations.letter_withdraw_redeliver", "integrations.plugin_disable", "integrations.plugin_stop", "integrations.plugin_withdraw",
	"integrations.subscription_pause", "integrations.subscription_revoke", "integrations.subscription_withdraw", "integrations.subscription_withdraw_resume", "issuance_draft_authority.reject", "issuance_draft_authority.withdraw",
	"issuance_protected_authority.reject", "issuance_protected_authority.withdraw", "issuance_term_authority.reject", "issuance_term_authority.withdraw", "jobs.cancel", "licenses.withdraw_key_change",
	"normalization.mapping_adopt_withdraw", "normalization.normalization_abandon", "normalization.normalization_discard", "normalization.normalized_run_replace_withdraw", "normalization.source_role_withdraw", "preservation.extend",
	"preservation.place_hold", "preservation.record_gap", "preservation.restrict", "preservation.withdraw", "pricing_authority.reject", "pricing_authority.withdraw",
	"pricing_policy.revoke", "pricing_template.revoke", "reconciliation.document_revision_correct_withdraw", "reconciliation.reconcile_profile_withdraw", "reconciliation.reconciliation_void_withdraw", "recovery.lock",
	"recovery.withdraw", "relationship.discard", "release_evidence.withdraw", "result_authority.reject", "result_authority.withdraw", "result_evidence.revoke",
	"retention.place_hold", "retention.stop_run", "retention.withdraw", "service.retire", "service.revoke_credential", "service.suspend",
	"target_list.discard", "target_list.exclude", "target_list.fix", "target_list.include", "view_group.discard_draft", "vmhistory.accept_loss_withdraw",
	"vmhistory.aggregate_withdraw", "vmhistory.collection_abandon", "vmhistory.host_scope_withdraw", "vmhistory.meter_group_withdraw", "vmhistory.org_map_withdraw", "vmhistory.profile_withdraw",
	"vmhistory.void_withdraw", "vmhistory.zone_withdraw",
}

var holdConditional = []string{"access.approve_request", "identity.change_role", "identity.set_role_period"}

var holdRefused = []string{
	"access.grant_bundle", "access.renew_bundle", "access.request_grant", "adjustment.add", "adjustment.open", "adjustment.release", "adjustment.remove", "adjustment.retire_approve", "adjustment.retire_request", "adjustment.submit", "bill_run.automation", "bill_run.close_approve", "bill_run.close_propose", "bill_run.issue_complete", "bill_run.schedule_issue", "charge_binding.approve",
	"charge_binding.propose", "charge_link.record", "claim.dismiss_approve", "claim.external_approve", "claim.external_record", "claim.restatement_dismiss",
	"claim.reversal_approve", "claim.reversal_record", "claim.revision_approve", "claim.revision_record", "closing.approval_policy_set", "closing.calendar_approve",
	"closing.calendar_propose", "closing.cycle_open", "closing.item_complete", "closing.item_hold", "closing.item_release", "closing.targets_add",
	"closing.waiver_approve", "closing.waiver_request", "connectors.binding_approve", "connectors.binding_propose", "connectors.capability_declare", "connectors.collection_adopt_approve",
	"connectors.collection_adopt_propose", "connectors.collection_release", "connectors.collection_resume", "connectors.collection_retire_approve", "connectors.collection_retire_propose", "connectors.collection_run",
	"connectors.source_connection_approve", "connectors.source_connection_propose", "connectors.source_key_add", "connectors.source_key_approve", "connectors.source_revision_correct_approve", "connectors.source_revision_correct_propose",
	"contract.change_approve", "contract.change_propose", "contract.end", "contract.evidence", "contract.policy_approve", "contract.policy_propose",
	"contract.renew", "contract.reopen", "contract.resume", "contract.settle", "contract.settle_approve", "contract.start_approve",
	"contract.start_propose", "contract.suspend", "contract.terms_approve", "contract.terms_propose", "contract.void", "contract.withdraw",
	"correction.approve", "correction.request", "cost_pool.approve", "cost_pool.asset_add", "cost_pool.asset_approve", "cost_pool.asset_register", "cost_pool.basis_set", "cost_pool.component_put",
	"cost_pool.measured_basis_set", "cost_pool.open", "cost_pool.withdraw",
	"document_authority.approve", "document_authority.propose_console", "document_authority.propose_human", "document_evidence.confirm", "document_evidence.propose", "erp_final.approve",
	"erp_final.request", "erp_final_authority.confirm", "erp_final_authority.propose", "erp_final_permission.approve", "erp_final_permission.propose", "erp_final_policy.confirm",
	"erp_final_policy.propose", "erp_final_request_permission.approve", "erp_final_request_permission.propose_console", "erp_final_request_permission.propose_human", "erp_preparation.prepare", "erp_result.apply", "export.confirm", "export.generate",
	"financial_authority.confirm", "financial_authority.propose", "financial_charge.approve", "financial_charge.request", "financial_permission.approve", "financial_permission.propose",
	"financial_policy.confirm", "financial_policy.propose", "financial_request_permission.approve", "financial_request_permission.propose_console", "financial_request_permission.propose_human", "formula.activate",
	"formula.approve", "formula.check", "formula.draft", "formula.impact_start", "formula.request_approval", "formula_authority.confirm",
	"formula_authority.propose", "formula_policy.confirm", "formula_policy.propose", "fx.calendar_approve", "fx.calendar_record", "fx.feed_configure",
	"fx.feed_run", "fx.observation_approve", "fx.observation_record", "fx.offset_set", "fx.policy_activate", "fx.policy_approve",
	"fx.policy_record", "fx.policy_request_approval", "fx.posting_record", "fx.quanta_set", "fx.snapshot_approve", "fx.snapshot_check",
	"fx.snapshot_prepare", "fx.snapshot_release", "fx.snapshot_request_approval", "fx_policy_approval_authority.confirm", "fx_policy_approval_authority.propose", "fx_policy_approval_policy.confirm",
	"fx_policy_approval_policy.propose", "fx_snapshot_approval_authority.confirm", "fx_snapshot_approval_authority.propose", "fx_snapshot_approval_policy.confirm", "fx_snapshot_approval_policy.propose", "identity.create_user",
	"identity.invite", "identity.issue_reset_link", "identity.issue_set_link", "identity.reinstate_membership", "identity.reinstate_user", "input.confirm_publish",
	"input.prepare", "input_authority.approve", "input_authority.propose_console", "input_authority.propose_human", "installation.approve", "installation.propose_plan",
	"intake.extraction_verify", "intake.source_publish", "intake.source_reattach", "intake.source_retire_approve", "intake.source_retire_propose", "intake.source_revision_withdraw_approve",
	"intake.source_revision_withdraw_propose", "intake.source_upload", "integrations.destination_approve", "integrations.destination_propose", "integrations.event_source_approve", "integrations.event_source_bind",
	"integrations.letter_approve_dismiss", "integrations.letter_approve_redeliver", "integrations.letter_request_dismiss", "integrations.letter_request_redeliver", "integrations.plugin_approve", "integrations.plugin_propose",
	"integrations.redelivery_reapprove", "integrations.subscription_approve", "integrations.subscription_approve_resume", "integrations.subscription_propose", "integrations.subscription_request_resume", "invoice_tax.freeze", "issuance_draft.approve",
	"issuance_draft.prepare_approval", "issuance_draft.submit", "issuance_draft_authority.approve", "issuance_draft_authority.propose_console", "issuance_draft_authority.propose_human", "issuance_protected_authority.approve",
	"issuance_protected_authority.propose_console", "issuance_protected_authority.propose_human", "issuance_setup.admit_channel", "issuance_setup.approve_term", "issuance_setup.approve_term_binding", "issuance_setup.attest_change_instruction",
	"issuance_setup.attest_change_verification", "issuance_setup.attest_channel_admission", "issuance_setup.attest_channel_registration", "issuance_setup.bind_term", "issuance_setup.confirm_configuration", "issuance_setup.confirm_protected_rules",
	"issuance_setup.decide_change", "issuance_setup.propose_configuration", "issuance_setup.propose_protected_rules", "issuance_setup.record_term", "issuance_setup.register_channel", "issuance_setup.request_change",
	"issuance_setup.verify_change", "issuance_setup.withdraw_change_instruction", "issuance_setup.withdraw_change_verification", "issuance_setup.withdraw_channel_admission", "issuance_setup.withdraw_channel_registration", "issuance_term_authority.approve",
	"issuance_term_authority.propose_console", "issuance_term_authority.propose_human", "jobs.resolution_approve", "jobs.resolution_propose", "licenses.activate", "licenses.approve_key_change",
	"licenses.initialize", "licenses.propose_compromise", "licenses.propose_key", "licenses.propose_retirement", "licenses.register", "licenses.select_mode",
	"normalization.mapping_adopt_approve", "normalization.mapping_adopt_propose", "normalization.mapping_declare", "normalization.normalization_close", "normalization.normalization_run", "normalization.normalized_run_replace_approve",
	"normalization.normalized_run_replace_propose", "normalization.source_role_grant", "onboarding.connection_check", "onboarding.connection_register", "onboarding.setup_answer", "onboarding.setup_exit",
	"onboarding.setup_retire", "onboarding.setup_start", "organization.billing_profile_create", "organization.party_create", "preservation.approve", "preservation.close_gap",
	"preservation.delete_artifact", "preservation.propose_release", "preservation.propose_shorten", "preservation.purge", "pricing_authority.approve", "pricing_authority.propose_console",
	"pricing_authority.propose_human", "pricing_policy.approve", "pricing_policy.capture", "pricing_policy.propose", "pricing_template.approve", "pricing_template.propose",
	"reconciliation.document_revision_correct_approve", "reconciliation.document_revision_correct_propose", "reconciliation.reconcile_profile_approve", "reconciliation.reconcile_profile_propose", "reconciliation.reconciliation_close", "reconciliation.reconciliation_complete",
	"reconciliation.reconciliation_line_add", "reconciliation.reconciliation_line_check", "reconciliation.reconciliation_open", "reconciliation.reconciliation_void_approve", "reconciliation.reconciliation_void_propose", "recovery.approve",
	"recovery.propose_unlock", "relationship.activate", "relationship.attribute_account", "relationship.propose", "release_evidence.approve", "release_evidence.retire_profile",
	"release_evidence.retire_requirement", "result_authority.approve", "result_authority.propose_console", "result_authority.propose_human", "result_evidence.confirm", "result_evidence.propose",
	"retention.approve", "retention.propose_policy", "retention.propose_release", "service.create", "service.declare", "service.issue_credential",
	"service.reinstate", "service.rotate_credential", "shared_pool.approve", "shared_pool.open", "shared_pool.publish", "shared_pool.review", "shared_pool.run_start", "shared_pool.seal",
	"shared_pool.settle_approve", "shared_pool.settle_propose", "shared_pool.stage", "shared_pool.withdraw", "trust.activate", "trust.approve", "trust.cancel", "trust.propose",
	"trust.reject", "trust.validate", "view_group.draft", "view_group.edit", "view_group.propose", "vmhistory.accept_loss_approve",
	"vmhistory.accept_loss_propose", "vmhistory.aggregate_approve", "vmhistory.aggregate_propose", "vmhistory.attribution_record", "vmhistory.energy_release", "vmhistory.energy_take",
	"vmhistory.host_scope_approve", "vmhistory.host_scope_propose", "vmhistory.meter_group_approve", "vmhistory.meter_group_propose", "vmhistory.org_map_approve", "vmhistory.org_map_propose",
	"vmhistory.profile_approve", "vmhistory.profile_propose", "vmhistory.quantity_seal", "vmhistory.statement_seal", "vmhistory.void_approve", "vmhistory.void_propose",
	"vmhistory.zone_approve", "vmhistory.zone_propose",
}

func TestHoldTableIsExplicitAndComplete(t *testing.T) {
	f := setup(t, SeedSample).ready()
	registered := []string{}
	for id, mutating := range f.s.mutating {
		if !mutating {
			continue
		}
		registered = append(registered, id)
		if _, ok := holdTable[id]; !ok {
			t.Errorf("registered command %s has no hold row", id)
		}
	}
	sort.Strings(registered)
	byRule := map[string][]string{}
	for id, rule := range holdTable {
		if !f.s.mutating[id] {
			t.Errorf("hold row %s is not a registered mutating command", id)
		}
		if rule.reason == "" {
			t.Errorf("hold row %s has no reason", id)
		}
		key := rule.rule
		if key == holdRoleDecrease || key == holdRevokeApproval || key == holdPeriodDecrease {
			key = "conditional"
		}
		byRule[key] = append(byRule[key], id)
	}
	for key, want := range map[string][]string{holdAllow: holdAllowed, "conditional": holdConditional, holdRefuse: holdRefused} {
		got := byRule[key]
		sort.Strings(got)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s rows\n%v\nwant\n%v", key, got, want)
		}
	}
	if len(registered) != 465 || len(holdTable) != 465 {
		t.Errorf("registered %d rows %d", len(registered), len(holdTable))
	}
	data, err := os.ReadFile("boundary.go")
	f.must(err)
	routes := regexp.MustCompile(`"(POST|PUT|PATCH|DELETE) (/[^"]+)"`).FindAllStringSubmatch(string(data), -1)
	for _, m := range routes {
		if rule, ok := holdRoutes[m[2]]; !ok || rule.reason == "" {
			t.Errorf("route %s %s has no hold row", m[1], m[2])
		}
	}
	for _, r := range postRoutes {
		if _, ok := holdRoutes[r.path]; !ok {
			t.Errorf("post route %s has no hold row", r.path)
		}
	}
	if len(routes) != len(holdRoutes) || len(holdRoutes) != 24 {
		t.Errorf("routes %d rows %d", len(routes), len(holdRoutes))
	}
	if f.s.holdAllows("synthetic.unknown", commands.Call{}, identity.Verifier{}) {
		t.Error("an unlisted command is allowed")
	}
}

func (f world) holdLogs(logs *bytes.Buffer, command string) int {
	n := 0
	for _, entry := range logLines(f.t, logs.String(), "trust_hold_refused") {
		if entry["command"] == command {
			n++
		}
	}
	return n
}

func TestHoldAllowsDecreasesOnly(t *testing.T) {
	var logs bytes.Buffer
	f := setupWith(t, func(c *Config) { c.Log = slog.New(slog.NewJSONHandler(&logs, nil)) })
	p := f.trustAdmins()
	f.setPassword(MemberLogin, pw)
	invited, _ := f.created(p.a, "invited@example.invalid", "member")
	_, link := f.created(p.a, "other@example.invalid", "member")
	pending := f.requestGrant(p.a, SampleMember, nil)
	withdrawn := f.requestGrant(p.a, SampleAdmin3, nil)
	resetRef := f.run(p.a, "identity.issue_reset_link", SampleMember, nil).body["fields"].(map[string]any)["link_ref"].(string)
	resetToken := linkToken(f.collect(p.a, resetRef).body["url"].(string))
	f.s.domain.Lock()
	f.s.enterHold("commit_unknown")
	f.s.domain.Unlock()
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	for _, id := range append(append([]string{}, holdRefused...), "access.request_grant") {
		got := f.run(root, id, "any-target", nil)
		f.code(t, id, got, 503, string(commands.DependencyUnavailable))
	}
	before := map[string]int{}
	f.advance(time.Minute)
	for _, id := range holdAllowed {
		before[id] = f.holdLogs(&logs, id)
		f.advance(time.Second)
		if got := f.run(root, id, "any-target", nil); got.body["code"] == string(commands.RateLimited) {
			t.Fatalf("%s was rate limited after passing the hold", id)
		}
		if f.holdLogs(&logs, id) != before[id] {
			t.Errorf("the hold refused %s", id)
		}
	}
	if got := f.run(root, "identity.revoke_invitation", invited, nil); got.status != 200 {
		t.Errorf("revoke invitation %s", got.raw)
	}
	if got := f.run(root, "access.withdraw_request", requestOf(withdrawn), nil); got.status != 200 {
		t.Errorf("withdraw %s", got.raw)
	}
	f.code(t, "an add approval", f.approveRequest(second, pending), 503, string(commands.DependencyUnavailable))
	if got := f.run(second, "access.reject_request", requestOf(pending), nil); got.status != 200 {
		t.Errorf("reject %s", got.raw)
	}
	revoke := f.run(root, "access.request_revoke", "reader-"+SampleAdmin2, nil)
	refusedApprovals := f.holdLogs(&logs, "access.approve_request")
	if got := f.approveRequest(f.as(Admin3Login), revoke); got.status != 202 || f.holdLogs(&logs, "access.approve_request") != refusedApprovals {
		t.Errorf("a revoke approval %s", got.raw)
	}
	f.code(t, "a role increase", f.run(root, "identity.change_role", SampleMember, map[string]string{"role": "administrator"}), 503, string(commands.DependencyUnavailable))
	if got := f.run(root, "identity.change_role", SampleAdmin2, map[string]string{"role": "member"}); got.status != 200 {
		t.Errorf("a role decrease %s", got.raw)
	}
	f.code(t, "a role without a value", f.run(root, "identity.change_role", SampleAdmin2, nil), 503, string(commands.DependencyUnavailable))
	if got := f.selfPost(root, "sessions/end", f.othersBody(root)); got.status != 202 {
		t.Errorf("ending sessions %s", got.raw)
	}
	if got := f.reauth(root, pw); got.status != 204 {
		t.Errorf("password confirmation %s", got.raw)
	}
	if got := f.signin(AdminLogin, pw); got.status != 200 {
		t.Errorf("sign-in during the hold %s", got.raw)
	}
	f.code(t, "a set link", f.redeem(link, pw), 503, string(commands.DependencyUnavailable))
	if _, err := f.s.passwords.Peek(link); err != nil {
		t.Errorf("a refused set link was consumed %v", err)
	}
	if got := f.redeem(resetToken, "another password for the member"); got.status != 204 {
		t.Errorf("a reset link %s", got.raw)
	}
	f.s.domain.Lock()
	f.s.hold = nil
	f.s.domain.Unlock()
	if got := f.redeem(link, pw); got.status != 204 {
		t.Errorf("the refused link is still usable %s", got.raw)
	}
}

func TestHoldStopsInvitationAcceptance(t *testing.T) {
	f := setup(t, SeedSample).ready()
	p := f.trustAdmins()
	if got := f.run(p.a, "identity.remove_membership", SampleAdmin3, nil); got.status != 200 {
		t.Fatal(got.raw)
	}
	if got := f.run(p.a, "identity.invite", SampleAdmin3, map[string]string{"role": "member"}); got.status != 200 {
		t.Fatal(got.raw)
	}
	f.s.domain.Lock()
	f.s.enterHold("commit_unknown")
	f.s.domain.Unlock()
	f.code(t, "sign-in without a membership", f.signin(Admin3Login, pw), 401, string(commands.Unauthenticated))
	if _, ok := f.s.dir.invitation(Admin3Login, f.s.clock()); !ok {
		t.Error("the invitation was accepted during the hold")
	}
	f.s.domain.Lock()
	f.s.hold = nil
	f.s.domain.Unlock()
	if got := f.signin(Admin3Login, pw); got.status != 200 {
		t.Errorf("after the hold %s", got.raw)
	}
}

func TestHoldRaceBetweenReserveAndCommit(t *testing.T) {
	f := setup(t, SeedSample).ready()
	link := f.links()[Admin2Login]
	f.s.pause = func() {
		f.s.pause = nil
		f.s.domain.Lock()
		f.s.enterHold("commit_unknown")
		f.s.domain.Unlock()
	}
	f.code(t, "a hold that starts while hashing", f.redeem(link, pw), 503, string(commands.DependencyUnavailable))
	if _, err := f.s.passwords.Peek(link); err != nil || f.s.passwords.Has(LoginKey(Admin2Login)) {
		t.Errorf("the link was consumed %v", err)
	}
	g := setup(t, SeedNone).ready()
	g.s.domain.Lock()
	g.s.enterHold("commit_unknown")
	g.s.domain.Unlock()
	g.code(t, "bootstrap during the hold", g.auth("redeem", `{"token":"`+g.links()[""]+`","password":"`+pw+`","login":"first@example.invalid","email":"first@example.invalid"}`, g.pre()), 503,
		string(commands.DependencyUnavailable))
	g.s.domain.Lock()
	g.s.hold = nil
	g.s.domain.Unlock()
	g.s.pause = func() {
		g.s.pause = nil
		g.s.domain.Lock()
		g.s.enterHold("commit_unknown")
		g.s.domain.Unlock()
	}
	g.code(t, "a hold that starts while the bootstrap hashes", g.auth("redeem", `{"token":"`+g.links()[""]+`","password":"`+pw+`","login":"first@example.invalid","email":"first@example.invalid"}`, g.pre()), 503,
		string(commands.DependencyUnavailable))
	if !g.s.boot.live {
		t.Error("the bootstrap link was used")
	}
}
