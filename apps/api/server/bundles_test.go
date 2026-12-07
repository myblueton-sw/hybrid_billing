package server

import (
	"bytes"
	"log/slog"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/decisionledger"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/inputauthority"
)

func TestActivationIssuesTheAdministrationAndBothDataBundles(t *testing.T) {
	n := newBundleWorld(t)
	want := []string{decisionledger.BundleAdministration, decisionledger.BundlePreparer, decisionledger.BundleApprover}
	if len(n.s.bundles.order) != 3 {
		t.Fatalf("issues %v", n.s.bundles.order)
	}
	for i, id := range n.s.bundles.order {
		issue := n.s.bundles.issues[id]
		if id != "bundle-"+string(rune('1'+i)) || issue.Bundle != want[i] || issue.Recipient != EmptyAdmin || issue.Origin != decisionledger.BundleOriginActivation ||
			issue.State != issueActive || !issue.NotAfter.Equal(issue.NotBefore.Add(installationGrants)) {
			t.Errorf("issue %s %+v", id, issue)
		}
	}
	admin := n.s.bundles.issues["bundle-1"]
	if !slices.Equal(admin.Grants, []string{"installation-" + EmptyAdmin, "installation-console"}) {
		t.Errorf("the administration issue adopts %v", admin.Grants)
	}
	approver := n.s.bundles.issues["bundle-3"]
	for _, id := range approver.Grants {
		g, ok := n.s.grantView(id)
		if !ok || g.Closed || !strings.HasPrefix(id, "bundle-3-") || g.Terms.Scope.WorkspaceID != EmptyWorkspace || !fullScope(g.Terms) {
			t.Errorf("approver grant %s %+v", id, g)
		}
	}
	for bundle, rights := range map[string][]gate.Action{
		decisionledger.BundlePreparer: {gate.ImportSources, gate.DeclareMappings, gate.RunNormalization, gate.RunReconciliation},
		decisionledger.BundleApprover: {gate.VerifyExtractions, gate.PublishInputs, gate.AdoptMappings, gate.ConfirmInput, gate.ViewCost},
	} {
		terms := n.s.bundleTerms(bundle)
		got := []gate.Action{}
		for _, term := range terms {
			got = append(got, term.Action)
		}
		if !slices.Equal(got, rights) || !n.holds(EmptyAdmin, terms) || n.holds(n.bUser, terms) {
			t.Errorf("%s rights %v", bundle, got)
		}
	}
	evidence := n.s.bundleTerms(decisionledger.BundleApprover)[4]
	if evidence.Kind != inputauthority.ResourceKind || !slices.Equal(evidence.Fields, []string{inputauthority.EvidenceField}) ||
		n.s.bundleTerms(decisionledger.BundleApprover)[3].Kind != inputauthority.ResourceKind {
		t.Errorf("approver input terms %+v", evidence)
	}
	for _, term := range n.s.bundleTerms(decisionledger.BundleAdministration) {
		if term.Action != gate.AdministerInstallation {
			t.Errorf("administration carries %s", term.Action)
		}
	}
	if len(bundleLines(n.world, decisionledger.BundleIssueIntent)) != 3 || len(bundleLines(n.world, decisionledger.BundleIssueConfirmed)) != 3 {
		t.Error("activation issues are not ledgered")
	}
	sample := setup(t, SeedSample).ready()
	if len(sample.s.bundles.order) != 0 || len(openBundleGrants(sample)) != 0 {
		t.Error("the sample seed issued bundles")
	}
}

func TestBundleActivationFaultsAreLoggedAndKeepTheAdministrator(t *testing.T) {
	var logs bytes.Buffer
	f := setupWith(t, func(cfg *Config) { cfg.Seed = SeedNone; cfg.Log = slog.New(slog.NewJSONHandler(&logs, nil)) })
	f.s.fault = func(at string) bool { return at == "bundle-issue" }
	a := f.firstAdmin(bundleFirst)
	f.s.fault = nil
	if !strings.Contains(logs.String(), "bundle grants failed at activation") {
		t.Error("a failed activation bundle is not logged")
	}
	if got := openBundleGrants(f); len(got) != 0 {
		t.Errorf("a failed issue left %v", got)
	}
	if len(bundleLines(f, decisionledger.BundleIssueAborted)) != 2 || len(bundleLines(f, decisionledger.RevokeGrant)) != 2 {
		t.Errorf("aborted %d revoked %d", len(bundleLines(f, decisionledger.BundleIssueAborted)), len(bundleLines(f, decisionledger.RevokeGrant)))
	}
	if !f.s.dir.holds(EmptyAdmin, f.s.clock()) {
		t.Error("the administrator lost the installation right")
	}
	n := bundleWorld{world: f, a: a}
	n.bUser, n.b = noneSecondAdmin(f, a, bundleSecond)
	f.code(t, "granting a bundle the granter does not hold", n.grantBundle(a, n.bUser, decisionledger.BundlePreparer, "5"), 422, string(commands.PrerequisiteFailed))
	if got := n.grantBundle(a, n.bUser, decisionledger.BundleAdministration, "5"); got.status != 200 {
		t.Errorf("granting the administration bundle %s", got.raw)
	}
}

func TestGrantBundleRules(t *testing.T) {
	n := newBundleWorld(t)
	declare := func(a actor) reply {
		return n.cmd(a, nz(mappingDeclareKind), normalizeTarget, map[string]string{"provider": "sample-provider-09", "source_version": syntheticCloud, "expected": "0"})
	}
	n.code(t, "an ungranted administrator declaring", declare(n.b), 403, string(commands.PermissionDenied))
	n.code(t, "a non-administrator recipient", n.grantBundle(n.a, n.mUser, decisionledger.BundlePreparer, "5"), 422, string(commands.InvalidRequest))
	n.code(t, "an unknown recipient", n.grantBundle(n.a, "user-unknown", decisionledger.BundlePreparer, "5"), 422, string(commands.InvalidRequest))
	n.code(t, "the sample administrator id", n.grantBundle(n.a, SampleAdmin, decisionledger.BundlePreparer, "5"), 422, string(commands.InvalidRequest))
	if got := n.grantBundle(n.a, n.mUser, decisionledger.BundlePreparer, "5"); !strings.Contains(got.raw, "member") {
		t.Errorf("the refusal names no field: %s", got.raw)
	}
	n.code(t, "an unknown bundle", n.grantBundle(n.a, n.bUser, "everything", "5"), 422, string(commands.InvalidRequest))
	for _, days := range []string{"0", "31", "x", "-1", "01"} {
		n.code(t, "days "+days, n.grantBundle(n.a, n.bUser, decisionledger.BundlePreparer, days), 422, string(commands.InvalidRequest))
	}
	n.code(t, "self-granting the administration bundle", n.grantBundle(n.a, EmptyAdmin, decisionledger.BundleAdministration, "5"), 422, string(commands.PrerequisiteFailed))
	n.code(t, "a second preparer issue for the holder", n.grantBundle(n.a, EmptyAdmin, decisionledger.BundlePreparer, "5"), 422, string(commands.InvalidStage))
	n.code(t, "a member granting", n.grantBundle(n.m, n.bUser, decisionledger.BundlePreparer, "5"), 403, string(commands.PermissionDenied))
	n.code(t, "an administrator without the installation right", n.grantBundle(n.b, n.bUser, decisionledger.BundlePreparer, "5"), 403, string(commands.PermissionDenied))
	before := len(n.s.admin.Grants())
	if len(n.s.admin.Grants()) != before || len(n.s.bundles.order) != 3 {
		t.Fatal("a refusal changed state")
	}
	issue := n.granted(t, n.a, n.bUser, decisionledger.BundlePreparer)
	if issue != "bundle-4" || !n.holds(n.bUser, n.s.bundleTerms(decisionledger.BundlePreparer)) {
		t.Fatalf("issue %s", issue)
	}
	found := n.s.bundles.issues[issue]
	if found.Granter != EmptyAdmin || found.Reason != "synthetic reason" || len(found.Grants) != 8 || !strings.HasSuffix(found.Grants[0], "-"+n.bUser) ||
		!strings.HasSuffix(found.Grants[7], "-console") || !found.NotAfter.Equal(n.s.clock().Add(30*24*time.Hour)) {
		t.Errorf("%+v", found)
	}
	if got := declare(n.b); got.status != 200 {
		t.Errorf("the granted preparer declaring %s", got.raw)
	}
	n.code(t, "a duplicate issue", n.grantBundle(n.a, n.bUser, decisionledger.BundlePreparer, "5"), 422, string(commands.InvalidStage))
	n.granted(t, n.a, n.bUser, decisionledger.BundleAdministration)
	if !n.s.dir.holds(n.bUser, n.s.clock()) {
		t.Error("the administration bundle did not record a holder")
	}
	n.b = n.openNone(bundleSecond)
	n.code(t, "granting a bundle the granter does not hold", n.grantBundle(n.b, EmptyAdmin, decisionledger.BundleApprover, "5"), 422, string(commands.PrerequisiteFailed))
	n.code(t, "the administration bundle to oneself after a grant", n.grantBundle(n.b, n.bUser, decisionledger.BundleAdministration, "5"), 422, string(commands.PrerequisiteFailed))
	if got := n.run(n.a, "identity.suspend_user", n.bUser, nil); got.status != 200 {
		t.Fatalf("suspend %s", got.raw)
	}
	n.code(t, "a suspended recipient", n.grantBundle(n.a, n.bUser, decisionledger.BundleApprover, "5"), 422, string(commands.InvalidRequest))
	raw, _ := os.ReadFile(ledgerFile(n.world))
	for _, forbidden := range []string{"synthetic reason", bundleFirst, bundleSecond, "@example"} {
		if bytes.Contains(raw, []byte(forbidden)) {
			t.Errorf("the ledger holds %s", forbidden)
		}
	}
}

func TestSelfGrantOfADataBundleIsAllowed(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	got := f.run(root, "access.grant_bundle", bundlesTarget, map[string]string{"member": SampleAdmin, "bundle": decisionledger.BundlePreparer, "days": "3"})
	if got.status != 200 || field(got, "member") != SampleAdmin || field(got, "durable") != durableYes {
		t.Fatalf("self grant %s", got.raw)
	}
	f.code(t, "self-granting administration", f.run(root, "access.grant_bundle", bundlesTarget, map[string]string{"member": SampleAdmin, "bundle": decisionledger.BundleAdministration, "days": "3"}), 422, string(commands.PrerequisiteFailed))
	f.code(t, "the approver bundle without confirm_input", f.run(root, "access.grant_bundle", bundlesTarget, map[string]string{"member": SampleAdmin, "bundle": decisionledger.BundleApprover, "days": "3"}), 422, string(commands.PrerequisiteFailed))
	f.code(t, "a member recipient", f.run(root, "access.grant_bundle", bundlesTarget, map[string]string{"member": SampleMember, "bundle": decisionledger.BundlePreparer, "days": "3"}), 422, string(commands.InvalidRequest))
}

func TestRevokeBundleRules(t *testing.T) {
	var logs bytes.Buffer
	f := setupWith(t, func(cfg *Config) { cfg.Seed = SeedNone; cfg.Log = slog.New(slog.NewJSONHandler(&logs, nil)) })
	n := bundleWorldOf(f)
	issue := n.granted(t, n.a, n.bUser, decisionledger.BundleApprover)
	n.code(t, "an unknown issue", n.revokeBundle(n.a, "bundle-99"), 403, string(commands.PermissionDenied))
	n.code(t, "a grant id as an issue", n.revokeBundle(n.a, issue+"-confirm_input-console"), 403, string(commands.PermissionDenied))
	n.code(t, "one's own issue", n.revokeBundle(n.a, "bundle-2"), 422, string(commands.PrerequisiteFailed))
	got := n.revokeBundle(n.a, issue)
	if got.status != 200 || got.body["business_state"] != issueRevoked || field(got, "ledger") != ledgerOK {
		t.Fatalf("revoke %s", got.raw)
	}
	if n.holds(n.bUser, n.s.bundleTerms(decisionledger.BundleApprover)) || len(openBundleGrants(n.world)) != 18 {
		t.Errorf("open grants %v", openBundleGrants(n.world))
	}
	lines := bundleLines(n.world, decisionledger.RevokeGrant)
	last := lines[len(lines)-1].Decision
	if last.Target != issue+"-view_cost-console" || len(last.EndedGrants) != 9 || last.EndedGrants[0] != issue+"-verify_extractions-"+n.bUser ||
		!strings.HasSuffix(last.EndedGrants[4], "-"+n.bUser) || !strings.HasSuffix(last.EndedGrants[5], "-console") || last.RequestedBy != EmptyAdmin {
		t.Errorf("revocation line %+v", last)
	}
	n.code(t, "a revoked issue", n.revokeBundle(n.a, issue), 422, string(commands.InvalidStage))
	n.code(t, "renewing a revoked issue", n.renewBundle(n.a, issue, "5"), 422, string(commands.InvalidStage))
	again := n.granted(t, n.a, n.bUser, decisionledger.BundleApprover)
	if again == issue || !n.holds(n.bUser, n.s.bundleTerms(decisionledger.BundleApprover)) {
		t.Errorf("re-grant %s", again)
	}
	calls := 0
	n.s.fault = func(at string) bool {
		if at == "bundle-cascade" {
			calls++
			return calls == 3
		}
		return false
	}
	n.code(t, "a partial revocation", n.revokeBundle(n.a, again), 503, string(commands.DependencyUnavailable))
	n.s.fault = nil
	if state := n.s.bundles.issues[again].State; state != issuePartial {
		t.Errorf("state %s", state)
	}
	if !strings.Contains(logs.String(), "bundle_revoke_partial") || !strings.Contains(logs.String(), again+"-adopt_mappings-"+n.bUser) {
		t.Errorf("the partial revocation is not logged: %s", logs.String())
	}
	n.code(t, "renewing a partially revoked issue", n.renewBundle(n.a, again, "5"), 422, string(commands.InvalidStage))
	retried := n.revokeBundle(n.a, again)
	if retried.status != 200 || retried.body["business_state"] != issueRevoked {
		t.Fatalf("retry %s", retried.raw)
	}
	lines = bundleLines(n.world, decisionledger.RevokeGrant)
	if ended := lines[len(lines)-1].Decision.EndedGrants; len(ended) != 7 || slices.Contains(ended, again+"-verify_extractions-"+n.bUser) {
		t.Errorf("the retry re-selected %v", ended)
	}
}

func TestRevokingTheLastAnchorIsRefused(t *testing.T) {
	n := newBundleWorld(t)
	admin := n.granted(t, n.a, n.bUser, decisionledger.BundleAdministration)
	n.b = n.openNone(bundleSecond)
	until := n.s.clock().Add(48 * time.Hour).Format(time.RFC3339)
	if got := n.run(n.a, "identity.set_role_period", n.bUser, map[string]string{"end": endAt, fieldUntil: until}); got.status != 200 {
		t.Fatalf("role period %s", got.raw)
	}
	n.b = n.openNone(bundleSecond)
	n.code(t, "the last anchor's administration", n.revokeBundle(n.b, "bundle-1"), 422, string(commands.PrerequisiteFailed))
	if got := n.revokeBundle(n.b, "bundle-2"); got.status != 200 {
		t.Errorf("a data bundle of the last anchor %s", got.raw)
	}
	if got := n.revokeBundle(n.a, admin); got.status != 200 || n.s.dir.holds(n.bUser, n.s.clock()) {
		t.Errorf("revoking a non-anchor administration %s", got.raw)
	}
}

func TestRenewalKeepsRightsPastThirtyDays(t *testing.T) {
	n := newBundleWorld(t)
	issue := n.granted(t, n.a, n.bUser, decisionledger.BundleApprover)
	n.advance(29 * 24 * time.Hour)
	n = n.refresh()
	renewed := n.renewBundle(n.a, issue, "30")
	if renewed.status != 200 || field(renewed, "renews") != issue || field(renewed, "renewed_state") != issueRevoked || field(renewed, "revocation_ledger") != ledgerOK {
		t.Fatalf("renew %s", renewed.raw)
	}
	next := field(renewed, "issue")
	old := n.s.bundles.issues[issue]
	if old.State != issueRevoked || old.RenewedBy != next || n.s.bundles.issues[next].Renews != issue || n.s.bundles.issues[next].Origin != decisionledger.BundleOriginRenewal {
		t.Errorf("old %+v", old)
	}
	own := n.renewBundle(n.a, "bundle-1", "30")
	if own.status != 200 {
		t.Fatalf("own administration renewal %s", own.raw)
	}
	n.code(t, "renewing one's own replaced issue", n.renewBundle(n.a, "bundle-1", "30"), 422, string(commands.InvalidStage))
	n.advance(3 * 24 * time.Hour)
	n = n.refresh()
	if !n.holds(n.bUser, n.s.bundleTerms(decisionledger.BundleApprover)) || !n.s.dir.holds(EmptyAdmin, n.s.clock()) {
		t.Error("rights lapsed after renewal")
	}
	if n.holds(EmptyAdmin, n.s.bundleTerms(decisionledger.BundlePreparer)) {
		t.Error("an unrenewed activation bundle outlived thirty days")
	}
	if got := n.grantBundle(n.a, n.bUser, decisionledger.BundleAdministration, "5"); got.status != 200 {
		t.Errorf("the renewed administrator after day thirty %s", got.raw)
	}
	n.code(t, "granting an expired bundle", n.grantBundle(n.a, n.bUser, decisionledger.BundlePreparer, "5"), 422, string(commands.PrerequisiteFailed))
	expired := n.renewBundle(n.a, "bundle-2", "5")
	n.code(t, "renewing an expired bundle the granter no longer holds", expired, 422, string(commands.PrerequisiteFailed))
	n.b = n.openNone(bundleSecond)
	if got := n.renewBundle(n.b, "bundle-3", "5"); got.status != 200 {
		t.Errorf("another holder renewing an expired issue %s", got.raw)
	}
	if got := n.run(n.a, "identity.change_role", n.bUser, map[string]string{"role": "member"}); got.status != 200 {
		t.Fatalf("demote %s", got.raw)
	}
	n.code(t, "renewing for a demoted member", n.renewBundle(n.a, next, "5"), 422, string(commands.InvalidRequest))
}

func TestRenewalRefusesAnIssueThatAnotherActiveIssueReplaced(t *testing.T) {
	n := newBundleWorld(t)
	first := field(n.grantBundle(n.a, n.bUser, decisionledger.BundleApprover, "5"), "issue")
	n.advance(6 * 24 * time.Hour)
	n = n.refresh()
	second := n.grantBundle(n.a, n.bUser, decisionledger.BundleApprover, "5")
	if second.status != 200 {
		t.Fatalf("a fresh grant after expiry %s", second.raw)
	}
	n.code(t, "renewing an expired issue beside an active one", n.renewBundle(n.a, first, "5"), 422, string(commands.InvalidStage))
	n.s.bundles.issues[first].RenewedBy = "bundle-0"
	n.code(t, "renewing an issue already renewed", n.renewBundle(n.a, first, "5"), 422, string(commands.InvalidStage))
}
