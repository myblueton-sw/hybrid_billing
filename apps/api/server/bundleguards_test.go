package server

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/accesschange"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/decisionledger"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/inputauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/inputreview"
)

func TestBundleGrantsAreProtectedAndOffTheRequestCatalog(t *testing.T) {
	n := newBundleWorld(t)
	issue := n.granted(t, n.a, n.bUser, decisionledger.BundleApprover)
	confirm, _ := n.s.grantView(issue + "-confirm_input-" + n.bUser)
	publish, _ := n.s.grantView(issue + "-publish_inputs-" + n.bUser)
	if !protectedGrant(confirm) || !protectedGrant(publish) || confirm.Terms.Action != gate.ConfirmInput || gate.InstallationAction(confirm.Terms.Action) {
		t.Fatalf("protection %+v %+v", confirm, publish)
	}
	n.code(t, "a revoke request for confirm_input", n.cmd(n.a, "access.request_revoke", confirm.ID, nil), 422, string(commands.PrerequisiteFailed))
	n.code(t, "a revoke request for an installation right", n.cmd(n.a, "access.request_revoke", publish.ID, nil), 403, string(commands.PermissionDenied))
	rows, _ := n.s.ceiling()
	for _, row := range rows {
		if row.Kind == inputauthority.ResourceKind || row.Action == string(gate.ConfirmInput) {
			t.Errorf("the catalog offers %+v", row)
		}
	}
	f, err := n.s.accessFacts(n.a.verifier(n.world))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []accesschange.Change{{Kind: accesschange.ChangeAdd, Action: string(gate.ConfirmInput), ResourceKind: inputauthority.ResourceKind, Customer: "all"},
		{Kind: accesschange.ChangeAdd, Action: string(gate.ViewCost), ResourceKind: inputauthority.ResourceKind, Fields: []string{inputauthority.EvidenceField}, Customer: "all"}} {
		if _, ok := f.ceilingFor(c); ok {
			t.Errorf("a ceiling for %s", c.Action)
		}
	}
	ask := map[string]string{"subject": n.bUser, "action": string(gate.ConfirmInput), "kind": inputauthority.ResourceKind, "customer": "all", "days": "1"}
	n.code(t, "requesting confirm_input", n.cmd(n.a, "access.request_grant", grantsTarget, ask), 422, string(commands.InvalidRequest))
	if !protectedGrant(gate.GrantView{Grant: gate.Grant{ID: "bundle-9-view_cost-user", SubjectID: "user"}}) || protectedGrant(gate.GrantView{Grant: gate.Grant{ID: "grant-9", SubjectID: "user"}}) {
		t.Error("the bundle prefix decides protection")
	}
}

func TestBundleCommandsUnderAHoldAndABlockedLedger(t *testing.T) {
	n := newBundleWorld(t)
	issue := n.granted(t, n.a, n.bUser, decisionledger.BundlePreparer)
	other := n.granted(t, n.a, n.bUser, decisionledger.BundleApprover)
	n.s.domain.Lock()
	n.s.enterHold("commit_unknown")
	n.s.domain.Unlock()
	n.code(t, "grant during a hold", n.grantBundle(n.a, n.bUser, decisionledger.BundleAdministration, "5"), 503, string(commands.DependencyUnavailable))
	n.code(t, "renew during a hold", n.renewBundle(n.a, issue, "5"), 503, string(commands.DependencyUnavailable))
	if got := n.revokeBundle(n.a, issue); got.status != 200 {
		t.Errorf("revoke during a hold %s", got.raw)
	}
	n.s.hold = nil
	n.stoppedLedger()
	n.code(t, "grant with a blocked ledger", n.grantBundle(n.a, n.bUser, decisionledger.BundlePreparer, "5"), 503, string(commands.DependencyUnavailable))
	n.code(t, "renew with a blocked ledger", n.renewBundle(n.a, other, "5"), 503, string(commands.DependencyUnavailable))
	got := n.revokeBundle(n.a, other)
	if got.status != 200 || field(got, "ledger") != ledgerNot || n.holds(n.bUser, n.s.bundleTerms(decisionledger.BundleApprover)) {
		t.Errorf("revoke with a blocked ledger %s", got.raw)
	}
	if len(n.s.bundles.order) != 5 {
		t.Errorf("issues %v", n.s.bundles.order)
	}
}

func TestConcurrentGrantsIssueExactlyOne(t *testing.T) {
	n := newBundleWorld(t)
	replies := make([]reply, 8)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range replies {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			replies[i] = n.grantBundle(n.a, n.bUser, decisionledger.BundlePreparer, "5")
		}()
	}
	close(start)
	wg.Wait()
	won := 0
	for _, got := range replies {
		switch {
		case got.status == 200:
			won++
		case got.status == 409 || got.status == 503 || got.body["code"] == string(commands.InvalidStage):
		default:
			t.Errorf("unexpected %s", got.raw)
		}
	}
	active := 0
	for _, issue := range n.s.bundles.issues {
		if issue.Recipient == n.bUser && issue.State == issueActive {
			active++
		}
	}
	people := 0
	for _, id := range openBundleGrants(n.world) {
		if strings.HasSuffix(id, "-"+n.bUser) {
			people++
		}
	}
	if won != 1 || active != 1 || people != 4 {
		t.Errorf("won %d active %d grants %d", won, active, people)
	}
}

func TestBundleReplayIsNeutralAndEndsEarlierIssues(t *testing.T) {
	n := newBundleWorld(t)
	revoked := n.granted(t, n.a, n.bUser, decisionledger.BundlePreparer)
	if got := n.revokeBundle(n.a, revoked); got.status != 200 {
		t.Fatal(got.raw)
	}
	kept := n.granted(t, n.a, n.bUser, decisionledger.BundleApprover)
	g := n.restart(nil)
	check := func(name string, g world) {
		t.Helper()
		if len(g.s.bundles.order) != 5 || g.s.bundles.next != 5 {
			t.Fatalf("%s: issues %v next %d", name, g.s.bundles.order, g.s.bundles.next)
		}
		for id, issue := range g.s.bundles.issues {
			want := issueEnded
			if id == revoked {
				want = issueRevoked
			}
			if issue.State != want || issue.Reason != "" {
				t.Errorf("%s: %s %+v", name, id, issue)
			}
		}
		if got := openBundleGrants(g); len(got) != 0 {
			t.Errorf("%s: replay granted %v", name, got)
		}
		for _, grant := range g.s.admin.Grants() {
			if grant.SubjectID != "" {
				t.Errorf("%s: replay left a person grant %s", name, grant.ID)
			}
		}
	}
	check("restarted", g)
	g = g.restart(nil)
	t.Cleanup(func() { _ = g.s.Close() })
	check("restarted twice", g)
	h := bundleWorldOf(g)
	if !slices.Equal(h.s.bundles.order[5:], []string{"bundle-6", "bundle-7", "bundle-8"}) {
		t.Errorf("a fresh activation reused numbers %v", h.s.bundles.order)
	}
	for _, id := range []string{kept, "bundle-1", revoked} {
		h.code(t, "revoking "+id, h.revokeBundle(h.a, id), 422, string(commands.InvalidStage))
		h.code(t, "renewing "+id, h.renewBundle(h.a, id, "5"), 422, string(commands.InvalidStage))
	}
	if issue := h.granted(t, h.a, h.bUser, decisionledger.BundlePreparer); issue != "bundle-9" {
		t.Errorf("next issue %s", issue)
	}
}

func TestApproverBundleReachesConfirmInputOnSeedNone(t *testing.T) {
	n := newBundleWorld(t)
	decide := func(user actor, request gate.Request) bool {
		answer, err := n.s.identity.Boundary().Access(user.verifier(n.world), EmptyWorkspace)
		if err != nil {
			t.Fatal(err)
		}
		return n.s.gate.Decide(gate.Answer(answer), ConsoleClient, request).Allowed
	}
	confirm := gate.Request{Action: gate.ConfirmInput, Kind: inputauthority.ResourceKind, Resource: gate.Resource{WorkspaceID: EmptyWorkspace}}
	inspect := gate.Request{Action: gate.ViewCost, Kind: inputauthority.ResourceKind, Fields: []string{inputauthority.EvidenceField}, Resource: gate.Resource{WorkspaceID: EmptyWorkspace}}
	reviews := func(a actor) reply {
		return n.do(http.MethodGet, "/api/v1/input-reviews", "", func(r *http.Request) {
			r.AddCookie(a.cookie)
			r.Header.Set(csrfHeader, a.csrf)
		})
	}
	if decide(n.b, confirm) || decide(n.b, inspect) || !decide(n.a, confirm) || !decide(n.a, inspect) {
		t.Fatal("before the grant")
	}
	n.code(t, "listing reviews without the bundle", reviews(n.b), 403, string(commands.PermissionDenied))
	n.granted(t, n.a, n.bUser, decisionledger.BundleApprover)
	if !decide(n.b, confirm) || !decide(n.b, inspect) {
		t.Error("the approver bundle does not reach confirm_input")
	}
	if got := reviews(n.b); got.status == 403 {
		t.Errorf("listing reviews with the bundle %s", got.raw)
	}
}

func TestSeparationOfDutiesHoldsForOneHolderOfBothBundles(t *testing.T) {
	n := newBundleWorld(t)
	declare := map[string]string{"provider": "sample-provider-09", "source_version": syntheticCloud, "expected": "0"}
	if got := n.cmd(n.a, nz(mappingDeclareKind), normalizeTarget, declare); got.status != 200 {
		t.Fatalf("declare %s", got.raw)
	}
	adoption := map[string]string{"provider": "sample-provider-09", "source_version": syntheticCloud, "revision": "1"}
	if got := n.cmd(n.a, nz(mappingAdoptProposeKind), normalizeTarget, adoption); got.status != 200 {
		t.Fatalf("propose %s", got.raw)
	}
	n.code(t, "the proposer approving its adoption", n.cmd(n.a, nz(mappingAdoptApproveKind), normalizeTarget, adoption), 403, string(commands.SelfApprovalDenied))
	n.granted(t, n.a, n.bUser, decisionledger.BundleApprover)
	n.b = n.openNone(bundleSecond)
	if got := n.cmd(n.b, nz(mappingAdoptApproveKind), normalizeTarget, adoption); got.status != 200 {
		t.Errorf("a second identity approving %s", got.raw)
	}
}

func TestAnUnboundPreparerFailsClosedOutsideTheSample(t *testing.T) {
	f := setup(t, SeedSample).ready()
	h := inputReviewCommand{s: f.s, kind: "confirm_publish"}
	intent := inputreview.Intent{Workspace: SampleWorkspace, ID: "unbound-review", Actor: SampleAdmin2, Digest: strings.Repeat("a", 64), ExpectedScope: 1}
	if _, err := h.confirmInput(intent); errors.Is(err, inputreview.ErrRejected) {
		t.Errorf("the sample refused an unbound preparer early: %v", err)
	}
	f.s.cfg.Seed = SeedNone
	if _, err := h.confirmInput(intent); !errors.Is(err, inputreview.ErrRejected) {
		t.Errorf("an unbound preparer passed: %v", err)
	}
	f.s.cfg.Seed = SeedSample
}

func TestBundleChangesReachTheRecipientsAccessHistory(t *testing.T) {
	n := newBundleWorld(t)
	issue := n.granted(t, n.a, n.bUser, decisionledger.BundlePreparer)
	renewed := n.renewBundle(n.a, issue, "10")
	if renewed.status != 200 {
		t.Fatal(renewed.raw)
	}
	if got := n.revokeBundle(n.a, field(renewed, "issue")); got.status != 200 {
		t.Fatal(got.raw)
	}
	events := kindList(historyEvents(t, n.history(n.b, "")))
	for _, want := range []string{"access_changed:bundle_issued", "access_changed:bundle_renewed", "access_changed:bundle_revoked"} {
		if !strings.Contains(events, want) {
			t.Errorf("history %s lacks %s", events, want)
		}
	}
	if strings.Contains(kindList(historyEvents(t, n.history(n.m, ""))), "access_changed") {
		t.Error("another member sees the change")
	}
}

func TestBundleCommandsResolveOnlyInTheSessionWorkspace(t *testing.T) {
	n := newBundleWorld(t)
	for _, c := range []struct {
		kind, workspace, target string
		want                    commands.Resolution
	}{
		{bundleGrantKind, EmptyWorkspace, bundlesTarget, commands.Found},
		{bundleGrantKind, "other-workspace", bundlesTarget, commands.NotFound},
		{bundleGrantKind, EmptyWorkspace, "bundle-1", commands.NotFound},
		{bundleRevokeKind, EmptyWorkspace, "bundle-1", commands.Found},
		{bundleRevokeKind, "other-workspace", "bundle-1", commands.NotFound},
		{bundleRenewKind, EmptyWorkspace, "bundle-404", commands.NotFound},
		{bundleRenewKind, EmptyWorkspace, bundlesTarget, commands.NotFound},
	} {
		if _, got := (bundleCommand{s: n.s, kind: c.kind}).Resolve(c.workspace, c.target); got != c.want {
			t.Errorf("%s %s %s: %v", c.kind, c.workspace, c.target, got)
		}
	}
}
