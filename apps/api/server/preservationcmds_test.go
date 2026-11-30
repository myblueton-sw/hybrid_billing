package server

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/plugins"
)

var preservedRoles = []evidence.Kind{evidence.SourceOriginal, evidence.InputManifest, evidence.Mapping, evidence.Attribution, evidence.Policy, evidence.Engine, evidence.Result}

func keepBundle(t *testing.T, p *preservation, workspace, id, target string, until time.Time, change ...func(*evidence.BundleSpec)) evidence.BundleSpec {
	t.Helper()
	spec := evidence.BundleSpec{WorkspaceID: workspace, ID: id, Customer: "customer-1", Period: "2026-10", Target: target, RetainUntil: until}
	for _, kind := range preservedRoles {
		item := id + "-" + string(kind)
		if _, err := p.keep(workspace, preservedItem{ID: item, Kind: kind, Version: "v1", Body: []byte("secret-bytes-" + workspace + "-" + item)}); err != nil {
			t.Fatal(err)
		}
		spec.Items = append(spec.Items, evidence.Item{Role: kind, Artifact: item})
	}
	for _, c := range change {
		c(&spec)
	}
	if out, err := p.registry.Confirm(spec); err != nil || out.State != evidence.Confirmed {
		t.Fatalf("confirm %s: %+v %v", id, out, err)
	}
	return spec
}

func keepLoose(t *testing.T, p *preservation, workspace, id string) {
	t.Helper()
	if _, err := p.keep(workspace, preservedItem{ID: id, Kind: evidence.Result, Version: "v1", Body: []byte("secret-bytes-loose-" + id)}); err != nil {
		t.Fatal(err)
	}
}

func preservedWorld(t *testing.T) (world, *preservation) {
	t.Helper()
	f := setup(t, SeedSample).ready()
	p := f.s.preserve
	until := f.s.clock().AddDate(1, 0, 0)
	keepBundle(t, p, SampleWorkspace, "b1", "ft-one", until)
	keepBundle(t, p, otherSpace, "ob1", "ft-other", until)
	keepLoose(t, p, SampleWorkspace, "loose-1")
	keepLoose(t, p, otherSpace, "loose-x")
	return f, p
}

func pres(kind string) string { return preservationCommand + kind }

func reproduceCall(f world, a actor, target string, fields map[string]string) reply {
	n := keys.Add(1)
	if fields == nil {
		fields = map[string]string{}
	}
	body, _ := json.Marshal(map[string]any{"request_id": fmt.Sprintf("req-%d", n), "target_id": target, "rationale": "sample reason", "body": fields})
	return f.call(pres(preserveReplayKind), string(body), a.cookie, a.csrf)
}

func TestPreservationDefinitionsCarryTheirRights(t *testing.T) {
	f := setup(t, SeedSample).ready()
	want := map[string]string{
		"place_hold": "administer_installation", "propose_release": "administer_installation", "approve": "administer_installation", "withdraw": "administer_installation",
		"extend": "administer_installation", "propose_shorten": "administer_installation", "purge": "administer_installation", "delete_artifact": "administer_installation",
		"restrict": "administer_modules", "record_gap": "administer_installation", "close_gap": "administer_installation", "reproduce": "view",
	}
	seen := []string{}
	for _, d := range f.s.preservationDefinitions() {
		kind := strings.TrimPrefix(d.ID, preservationCommand)
		seen = append(seen, kind)
		replay := kind == preserveReplayKind
		if string(d.Permission.Action) != want[kind] || !d.Rationale || d.Mutating == replay || d.Author != (kind == preserveWithdrawKind) {
			t.Errorf("%s: %+v mutating %v author %v", d.ID, d.Permission, d.Mutating, d.Author)
		}
		if replay != (d.Permission.Kind == preservationKind) || replay != (len(d.Permission.Fields) == 1) {
			t.Errorf("%s: kind %s fields %v", d.ID, d.Permission.Kind, d.Permission.Fields)
		}
		if kind == preserveApproveKind && fmt.Sprint(d.Refusals) != "[self_approval_denied approval_stale]" {
			t.Errorf("approve refusals %v", d.Refusals)
		}
	}
	sort.Strings(seen)
	if strings.Join(seen, " ") != "approve close_gap delete_artifact extend place_hold propose_release propose_shorten purge record_gap reproduce restrict withdraw" {
		t.Errorf("commands %v", seen)
	}
	for _, e := range f.s.commands.Catalogue() {
		if strings.Contains(e.ID, "supersede") || strings.Contains(e.ID, "mark") {
			t.Errorf("catalogue exposes %s", e.ID)
		}
	}
}

func TestPreservationCommandsRefuseOtherCallers(t *testing.T) {
	f, p := preservedWorld(t)
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	member := f.withMember()
	f.ok(t, "place a hold", f.run(root, pres(preserveHoldKind), preservationBundle+"b1", map[string]string{"reason": "dispute"}), retentionHeld, "")
	release := f.run(root, pres(preserveReleaseKind), preservationHold+"ph-1", map[string]string{"reason": "placed_in_error"})
	f.ok(t, "propose a release", release, preservationProposed, "")
	proposal := field(release, "target")
	jw := jobWorld{f}
	service := jw.serviceAnswer()
	cases := []struct {
		kind, target string
		fields       map[string]string
	}{
		{preserveHoldKind, preservationBundle + "b1", map[string]string{"reason": "dispute"}},
		{preserveReleaseKind, preservationHold + "ph-1", map[string]string{"reason": "placed_in_error"}},
		{preserveApproveKind, proposal, nil},
		{preserveWithdrawKind, proposal, nil},
		{preserveExtendKind, preservationBundle + "b1", map[string]string{"until": f.at(400 * 24 * time.Hour)}},
		{preserveShortenKind, preservationBundle + "b1", nil},
		{preservePurgeKind, preservationBundle + "b1", map[string]string{"reason": "operator"}},
		{preserveDeleteKind, preservationArtifact + "loose-1", map[string]string{"reason": "operator"}},
		{preserveRestrictKind, preservationVersions, map[string]string{"kind": "engine", "version": "build-x", "reason": "unsafe"}},
		{preserveGapKind, preservationGaps, map[string]string{"customer": "c1", "period": "2026-10", "role": "result", "reason": "capture_failed", "owner": SampleAdmin, "path": "later"}},
		{preserveCloseKind, preservationGap + "pg-1", map[string]string{"artifact": "loose-1"}},
	}
	for _, c := range cases {
		if c.fields == nil {
			c.fields = map[string]string{}
		}
		f.code(t, c.kind+" by a member", f.runWith(member, f.s.Revision(), pres(c.kind), c.target, c.fields), 403, string(commands.PermissionDenied))
		values := []commands.Value{}
		for name, value := range c.fields {
			values = append(values, commands.Value{Name: name, Value: value})
		}
		if got := jw.direct(service, pres(c.kind), c.target, values...); got.Err == nil || got.Err.Code != commands.PermissionDenied {
			t.Errorf("%s by a service subject: %+v", c.kind, got.Err)
		}
		jw.handlerRefusesClients(t, preservationHandler{s: f.s, kind: c.kind}, c.target, c.fields)
	}
	jw.handlerRefusesClients(t, preservationHandler{s: f.s, kind: preserveReplayKind}, preservationBundle+"b1", nil)
	f.code(t, "reproduce by a member", reproduceCall(f, member, preservationBundle+"b1", nil), 403, string(commands.PermissionDenied))
	f.code(t, "reproduce without view", reproduceCall(f, f.as(Admin3Login), preservationBundle+"b1", nil), 403, string(commands.PermissionDenied))
	for name, target := range map[string]string{"bundle": preservationBundle + "ob1", "artifact": preservationArtifact + "loose-x"} {
		kind := map[string]string{"bundle": preservePurgeKind, "artifact": preserveDeleteKind}[name]
		f.code(t, "another workspace's "+name, f.run(root, pres(kind), target, map[string]string{"reason": "operator"}), 403, string(commands.PermissionDenied))
	}
	f.code(t, "another workspace's bundle hold", f.run(second, pres(preserveHoldKind), preservationBundle+"ob1", map[string]string{"reason": "dispute"}), 403, string(commands.PermissionDenied))
	f.code(t, "reproduce another workspace's bundle", reproduceCall(f, root, preservationBundle+"ob1", nil), 403, string(commands.PermissionDenied))
	if v, err := p.registry.Hold(SampleWorkspace, "ph-1"); err != nil || v.State != evidence.Active {
		t.Fatalf("a refusal released the hold: %+v %v", v, err)
	}
	if v, _ := p.registry.Artifact(SampleWorkspace, "loose-1"); v.State != evidence.Registered {
		t.Fatalf("a refusal deleted the artifact: %+v", v)
	}
	if rows, total, _ := p.registry.HoldList(otherSpace, 0, 10); total != 0 || len(rows) != 0 {
		t.Fatalf("a refusal placed a hold in another workspace: %+v", rows)
	}
}

func TestPreservationHoldReleaseNeedsTwoPeople(t *testing.T) {
	f, p := preservedWorld(t)
	root, second, third := f.as(AdminLogin), f.as(Admin2Login), f.as(Admin3Login)
	f.ok(t, "scope hold", f.run(root, pres(preserveHoldKind), preservationScope, map[string]string{"reason": "dispute", "customer": "customer-1", "period": "2026-10"}), retentionHeld, "")
	f.failed(t, "a scope hold without a period", f.run(root, pres(preserveHoldKind), preservationScope, map[string]string{"reason": "dispute", "customer": "customer-1"}), commands.InvalidRequest, "period")
	f.failed(t, "a bundle hold with a scope", f.run(root, pres(preserveHoldKind), preservationBundle+"b1", map[string]string{"reason": "dispute", "customer": "customer-1"}), commands.InvalidRequest, "customer")
	propose := func(a actor) reply {
		return f.run(a, pres(preserveReleaseKind), preservationHold+"ph-1", map[string]string{"reason": "matter_closed"})
	}
	got := propose(root)
	f.ok(t, "propose", got, preservationProposed, "")
	target := field(got, "target")
	f.code(t, "a second proposal", propose(second), 422, string(commands.InvalidStage))
	f.code(t, "self approval", f.run(root, pres(preserveApproveKind), target, nil), 403, string(commands.SelfApprovalDenied))
	f.code(t, "withdrawn by someone else", f.run(second, pres(preserveWithdrawKind), target, nil), 403, string(commands.PermissionDenied))
	if v, _ := p.registry.Hold(SampleWorkspace, "ph-1"); v.State != evidence.Active {
		t.Fatalf("one person released the hold: %+v", v)
	}
	f.code(t, "purge while held", f.run(root, pres(preservePurgeKind), preservationBundle+"b1", map[string]string{"reason": "operator"}), 422, string(commands.PrerequisiteFailed))
	f.ok(t, "a second person approves", f.run(third, pres(preserveApproveKind), target, nil), preservationApproved, "")
	if v, _ := p.registry.Hold(SampleWorkspace, "ph-1"); v.State != evidence.Released || v.Reason != evidence.MatterClosed {
		t.Fatalf("after approval %+v", v)
	}
	f.code(t, "approve twice", f.run(second, pres(preserveApproveKind), target, nil), 422, string(commands.InvalidStage))
	f.code(t, "release a released hold", propose(root), 422, string(commands.InvalidStage))
	f.ok(t, "list hold", f.run(root, pres(preserveHoldKind), preservationBundle+"b1", map[string]string{"reason": "dispute"}), retentionHeld, "")
	again := f.run(second, pres(preserveReleaseKind), preservationHold+"ph-2", map[string]string{"reason": "operator"})
	f.ok(t, "propose again", again, preservationProposed, "")
	f.ok(t, "the proposer withdraws", f.run(second, pres(preserveWithdrawKind), field(again, "target"), nil), preservationWithdrawn, "")
	f.code(t, "approve a withdrawn proposal", f.run(root, pres(preserveApproveKind), field(again, "target"), nil), 422, string(commands.InvalidStage))
	if v, _ := p.registry.Hold(SampleWorkspace, "ph-2"); v.State != evidence.Active || v.Spec.Placer != SampleAdmin {
		t.Fatalf("a withdrawn release changed the hold: %+v", v)
	}
}

func TestPreservationLostProposerRightClosesTheProposal(t *testing.T) {
	f, p := preservedWorld(t)
	root, second, third := f.as(AdminLogin), f.as(Admin2Login), f.as(Admin3Login)
	f.ok(t, "hold", f.run(root, pres(preserveHoldKind), preservationBundle+"b1", map[string]string{"reason": "dispute"}), retentionHeld, "")
	got := f.run(third, pres(preserveReleaseKind), preservationHold+"ph-1", map[string]string{"reason": "operator"})
	f.ok(t, "propose", got, preservationProposed, "")
	for _, store := range proposalStores {
		if store.name == "preservation_proposals" && store.count(f.s, SampleAdmin3) != 1 {
			t.Errorf("bulk impact counts %d preservation proposals", store.count(f.s, SampleAdmin3))
		}
	}
	f.mustOK(t, "suspend the proposer", f.run(root, "identity.suspend_membership", SampleAdmin3, nil))
	f.ok(t, "approve closes", f.run(second, pres(preserveApproveKind), field(got, "target"), nil), integrationClosed, "")
	if v, _ := p.registry.Hold(SampleWorkspace, "ph-1"); v.State != evidence.Active {
		t.Fatalf("a closed proposal released the hold: %+v", v)
	}
	if r := p.book.of(SampleWorkspace, field(got, "target")); r == nil || r.state != preservationClosed || r.approver != "" {
		t.Fatalf("proposal %+v", r)
	}
	f.code(t, "approve a closed proposal", f.run(root, pres(preserveApproveKind), field(got, "target"), nil), 422, string(commands.InvalidStage))
}

func TestPreservationPurgeDeleteAndShortenNeedTwoPeople(t *testing.T) {
	f, p := preservedWorld(t)
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	now := f.s.clock()
	keepBundle(t, p, SampleWorkspace, "b-short", "ft-short", now.Add(time.Hour))
	keepBundle(t, p, SampleWorkspace, "b-wrong", "ft-wrong", now.AddDate(1, 0, 0))
	keepBundle(t, p, SampleWorkspace, "b-right", "ft-wrong", now.AddDate(1, 0, 0), func(s *evidence.BundleSpec) {
		s.Supersedes, s.Correction = "b-wrong", evidence.ConfirmedInError
	})
	f.code(t, "purge under retention", f.run(root, pres(preservePurgeKind), preservationBundle+"b-short", map[string]string{"reason": "retention_ended"}), 422, string(commands.PrerequisiteFailed))
	f.code(t, "delete a named artifact", f.run(root, pres(preserveDeleteKind), preservationArtifact+"b1-result", map[string]string{"reason": "operator"}), 422, string(commands.PrerequisiteFailed))
	f.code(t, "shorten an uncorrected bundle", f.run(root, pres(preserveShortenKind), preservationBundle+"b1", nil), 422, string(commands.PrerequisiteFailed))
	shorten := f.run(root, pres(preserveShortenKind), preservationBundle+"b-wrong", nil)
	f.ok(t, "propose a shortening", shorten, preservationProposed, "")
	if field(shorten, "items") != "7" || field(shorten, "until") == "" {
		t.Fatalf("the preview is not shown %s", shorten.raw)
	}
	f.code(t, "self approval", f.run(root, pres(preserveApproveKind), field(shorten, "target"), nil), 403, string(commands.SelfApprovalDenied))
	f.ok(t, "approve the shortening", f.run(second, pres(preserveApproveKind), field(shorten, "target"), nil), preservationApproved, "")
	if v, _ := p.registry.Bundle(SampleWorkspace, "b-wrong"); v.Shortened.By != (evidence.Approval{Proposer: SampleAdmin, Approver: SampleAdmin2}) {
		t.Fatalf("shortened %+v", v.Shortened)
	}
	f.advance(2 * time.Hour)
	root, second = f.as(AdminLogin), f.as(Admin2Login)
	purge := f.run(root, pres(preservePurgeKind), preservationBundle+"b-short", map[string]string{"reason": "retention_ended"})
	f.ok(t, "propose a purge", purge, preservationProposed, "")
	f.ok(t, "approve the purge", f.run(second, pres(preserveApproveKind), field(purge, "target"), nil), preservationApproved, "")
	if v, _ := p.registry.Bundle(SampleWorkspace, "b-short"); v.State != evidence.Purged || v.PurgeReason != evidence.PurgeRetentionEnded {
		t.Fatalf("purged %+v", v)
	}
	del := f.run(second, pres(preserveDeleteKind), preservationArtifact+"loose-1", map[string]string{"reason": "wrong_registration"})
	f.ok(t, "propose a deletion", del, preservationProposed, "")
	f.code(t, "self approval of a deletion", f.run(second, pres(preserveApproveKind), field(del, "target"), nil), 403, string(commands.SelfApprovalDenied))
	f.ok(t, "approve the deletion", f.run(root, pres(preserveApproveKind), field(del, "target"), nil), preservationApproved, "")
	if v, _ := p.registry.Artifact(SampleWorkspace, "loose-1"); v.State != evidence.Deleted {
		t.Fatalf("deleted %+v", v)
	} else if _, err := p.bytesOf(v); err == nil {
		t.Fatal("the bytes of a deleted artifact are still readable")
	}
	keepBundle(t, p, SampleWorkspace, "b-late", "ft-late", now.AddDate(1, 0, 0))
	keepBundle(t, p, SampleWorkspace, "b-late2", "ft-late", now.AddDate(1, 0, 0), func(s *evidence.BundleSpec) {
		s.Supersedes, s.Correction = "b-late", evidence.ConfirmedInError
	})
	stale := f.run(root, pres(preserveShortenKind), preservationBundle+"b-late", nil)
	f.ok(t, "propose", stale, preservationProposed, "")
	f.advance(2 * time.Hour)
	second = f.as(Admin2Login)
	f.code(t, "an old preview", f.run(second, pres(preserveApproveKind), field(stale, "target"), nil), 409, string(commands.ApprovalStale))
	if r := p.book.of(SampleWorkspace, field(stale, "target")); r.state != preservationStale {
		t.Fatalf("a stale preview left the proposal %s", r.state)
	}
}

func TestPreservationSingleActorCommands(t *testing.T) {
	f, p := preservedWorld(t)
	root := f.as(AdminLogin)
	extend := f.run(root, pres(preserveExtendKind), preservationBundle+"b1", map[string]string{"until": f.at(800 * 24 * time.Hour)})
	f.ok(t, "extend", extend, "extended", "")
	f.failed(t, "extend into the past", f.run(root, pres(preserveExtendKind), preservationBundle+"b1", map[string]string{"until": f.at(-time.Hour)}), commands.InvalidRequest, "until")
	f.failed(t, "extend beyond the bound", f.run(root, pres(preserveExtendKind), preservationBundle+"b1", map[string]string{"until": f.at(36501 * 24 * time.Hour)}), commands.InvalidRequest, "until")
	gap := map[string]string{"customer": "customer-1", "period": "2026-10", "role": "result", "reason": "emergency_revocation", "owner": SampleAdmin2, "path": "secure-later"}
	got := f.run(root, pres(preserveGapKind), preservationGaps, gap)
	f.ok(t, "record a gap", got, string(evidence.GapOpen), "")
	gap["owner"] = "nobody"
	f.failed(t, "an unknown owner", f.run(root, pres(preserveGapKind), preservationGaps, gap), commands.InvalidRequest, "owner")
	gap["owner"], gap["reason"] = SampleAdmin, "copy_failed"
	f.failed(t, "a system reason", f.run(root, pres(preserveGapKind), preservationGaps, gap), commands.InvalidRequest, "reason")
	f.code(t, "close with another kind", f.run(root, pres(preserveCloseKind), field(got, "target"), map[string]string{"artifact": "b1-engine"}), 422, string(commands.PrerequisiteFailed))
	f.code(t, "close with an artifact no bundle of the period names", f.run(root, pres(preserveCloseKind), field(got, "target"), map[string]string{"artifact": "loose-1"}), 422, string(commands.PrerequisiteFailed))
	f.ok(t, "close", f.run(root, pres(preserveCloseKind), field(got, "target"), map[string]string{"artifact": "b1-result"}), string(evidence.GapClosed), "")
	if g, _ := p.registry.Gap(SampleWorkspace, field(got, "gap")); g.State != evidence.GapClosed || g.Spec.Owner != SampleAdmin2 || g.Artifact != "b1-result" {
		t.Fatalf("gap %+v", g)
	}
	f.ok(t, "restrict an engine", f.run(root, pres(preserveRestrictKind), preservationVersions, map[string]string{"kind": "engine", "version": "v1", "reason": "unsafe"}), "restricted", "")
	f.failed(t, "an engine with a plugin", f.run(root, pres(preserveRestrictKind), preservationVersions, map[string]string{"kind": "engine", "version": "v1", "plugin": "p", "reason": "unsafe"}),
		commands.InvalidRequest, "plugin")
	f.ok(t, "restrict a module", f.run(root, pres(preserveRestrictKind), preservationVersions, map[string]string{"kind": "module", "plugin": "sample-ledger-export", "version": "1.0.0", "reason": "unsafe"}),
		"restricted", "")
	if v, _ := p.registry.Artifact(SampleWorkspace, "b1-engine"); !v.Restricted {
		t.Fatal("the engine version is not restricted")
	}
	if seen, _ := p.registry.Inspect(SampleWorkspace, "b1"); seen.Rerun != evidence.IsolatedOnly {
		t.Fatalf("rerun %s", seen.Rerun)
	}
	f.setRights(t, SampleAdmin2, gate.AdministerInstallation)
	f.code(t, "restrict without administer_modules", f.run(f.as(Admin2Login), pres(preserveRestrictKind), preservationVersions, map[string]string{"kind": "engine", "version": "v2", "reason": "unsafe"}),
		403, string(commands.PermissionDenied))
}

func TestPreservationCommandsUnderATrustHold(t *testing.T) {
	f, _ := preservedWorld(t)
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	f.ok(t, "hold", f.run(root, pres(preserveHoldKind), preservationBundle+"b1", map[string]string{"reason": "dispute"}), retentionHeld, "")
	release := f.run(root, pres(preserveReleaseKind), preservationHold+"ph-1", map[string]string{"reason": "operator"})
	gap := f.run(root, pres(preserveGapKind), preservationGaps, map[string]string{"customer": "c1", "period": "p1", "role": "result", "reason": "capture_failed", "owner": SampleAdmin, "path": "later"})
	f.s.enterHold("synthetic-test")
	refused := map[string][2]string{
		preserveReleaseKind: {preservationHold + "ph-1", `{"reason":"operator"}`},
		preserveApproveKind: {field(release, "target"), `{}`},
		preservePurgeKind:   {preservationBundle + "b1", `{"reason":"operator"}`},
		preserveDeleteKind:  {preservationArtifact + "loose-1", `{"reason":"operator"}`},
		preserveShortenKind: {preservationBundle + "b1", `{}`},
		preserveCloseKind:   {field(gap, "target"), `{"artifact":"loose-1"}`},
	}
	for kind, c := range refused {
		var fields map[string]string
		_ = json.Unmarshal([]byte(c[1]), &fields)
		f.code(t, kind+" under a hold", f.run(second, pres(kind), c[0], fields), 503, string(commands.DependencyUnavailable))
	}
	f.ok(t, "place a hold under a trust hold", f.run(root, pres(preserveHoldKind), preservationScope, map[string]string{"reason": "dispute", "customer": "c1", "period": "p1"}), retentionHeld, "")
	f.ok(t, "extend under a trust hold", f.run(root, pres(preserveExtendKind), preservationBundle+"b1", map[string]string{"until": f.at(900 * 24 * time.Hour)}), "extended", "")
	f.ok(t, "record a gap under a trust hold", f.run(root, pres(preserveGapKind), preservationGaps, map[string]string{"customer": "c1", "period": "p1", "role": "result", "reason": "capture_failed", "owner": SampleAdmin, "path": "later"}), string(evidence.GapOpen), "")
	f.ok(t, "restrict under a trust hold", f.run(root, pres(preserveRestrictKind), preservationVersions, map[string]string{"kind": "engine", "version": "v9", "reason": "unsafe"}), "restricted", "")
	f.ok(t, "withdraw under a trust hold", f.run(root, pres(preserveWithdrawKind), field(release, "target"), nil), preservationWithdrawn, "")
	if got := reproduceCall(f, root, preservationBundle+"b1", nil); got.status != 200 {
		t.Errorf("reproduce under a trust hold %s", got.raw)
	}
}

func TestReproduceWithinIsBoundToTheBundlesTenant(t *testing.T) {
	f, _ := preservedWorld(t)
	root := f.as(AdminLogin)
	entry, err := f.s.pluginPropose(plugins.Change{Kind: plugins.ChangeWorkspace, Workspace: plugins.Workspace{ID: "verify-ws", Verification: true, Runtime: "verify-runtime"}}, sampleAdminPlugin, installSeedReason)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.pluginApprove(entry, sampleAdmin2Plugin, installSeedReason); err != nil {
		t.Fatal(err)
	}
	operational := reproduceCall(f, root, preservationBundle+"b1", nil)
	if operational.status != 200 || field(operational, "context") != "operational" || field(operational, "outcome") != "not_reproducible" || field(operational, "reason") != "not_linked" {
		t.Fatalf("operational %s", operational.raw)
	}
	within := reproduceCall(f, root, preservationBundle+"b1", map[string]string{"within": "verify-ws"})
	if within.status != 200 || field(within, "context") != "verification" || field(within, "within") != "verify-ws" {
		t.Fatalf("within %s", within.raw)
	}
	for _, name := range []string{"unknown-ws", SampleWorkspace, otherSpace} {
		f.failed(t, "within "+name, reproduceCall(f, root, preservationBundle+"b1", map[string]string{"within": name}), commands.InvalidRequest, "within")
	}
	f.s.domain.Lock()
	_, err = f.s.preservationReproduce(commands.Context{Workspace: otherSpace, User: SampleAdmin, Client: ConsoleClient, Target: preservationBundle + "ob1", Fields: map[string]string{"within": "verify-ws"}})
	fields, plain := f.s.preservationReproduce(commands.Context{Workspace: otherSpace, User: SampleAdmin, Client: ConsoleClient, Target: preservationBundle + "ob1", Fields: map[string]string{}})
	f.s.domain.Unlock()
	if failure, ok := err.(*commands.Failure); !ok || failure.Code != commands.InvalidRequest || fmt.Sprint(failure.Fields) != "[within]" {
		t.Fatalf("another tenant used the verification workspace: %v", err)
	}
	if plain != nil || fields["context"] != "operational" {
		t.Fatalf("another tenant's operational reproduction %v %v", fields, plain)
	}
	if f.s.verificationTenant("verify-ws") != SampleWorkspace || f.s.verificationTenant(otherSpace) != "" {
		t.Fatal("the verification workspace's tenant")
	}
}

func TestReproduceAnApprovedChargeInBothContexts(t *testing.T) {
	f, requester, decider, digest := chargeWorld(t)
	f.ok(t, "approve", approveCharge(t, f, requester, decider, "charge-one", digest, nil), "approved", "")
	entry, err := f.s.pluginPropose(plugins.Change{Kind: plugins.ChangeWorkspace, Workspace: plugins.Workspace{ID: "verify-ws", Verification: true, Runtime: "verify-runtime"}}, sampleAdminPlugin, installSeedReason)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.pluginApprove(entry, sampleAdmin2Plugin, installSeedReason); err != nil {
		t.Fatal(err)
	}
	root := f.as(AdminLogin)
	target := preservationBundle + bundleID(SampleWorkspace, "charge-one")
	for _, fields := range []map[string]string{nil, {"within": "verify-ws"}} {
		got := reproduceCall(f, root, target, fields)
		if got.status != 200 || field(got, "outcome") != "reproduced" {
			t.Fatalf("reproduce %v: %s", fields, got.raw)
		}
	}
	f.ok(t, "restrict the running engine", f.run(root, pres(preserveRestrictKind), preservationVersions, map[string]string{"kind": "engine", "version": f.s.preserve.rater.version, "reason": "unsafe"}), "restricted", "")
	if got := reproduceCall(f, root, target, nil); field(got, "outcome") != "not_reproducible" || field(got, "reason") != "restricted_operational" {
		t.Fatalf("restricted in operation %s", got.raw)
	}
	if got := reproduceCall(f, root, target, map[string]string{"within": "verify-ws"}); field(got, "outcome") != "reproduced" {
		t.Fatalf("restricted in the verification workspace %s", got.raw)
	}
}

func TestPluginMarksReachThePluginsRegistryOnlyThroughTheBridge(t *testing.T) {
	bridged := 0
	for _, src := range serverSources(t) {
		for _, decl := range src.file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			ast.Inspect(fn, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "MarkVulnerable" && sel.Sel.Name != "ConfirmMark" && sel.Sel.Name != "ClearMark" {
					return true
				}
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == "plugins" {
					return true
				}
				bridge := src.name == "evidencerestrict.go" && fn.Recv != nil && fn.Name.Name == sel.Sel.Name && selectorOn(sel.X, "plugins")
				if !bridge || sel.Sel.Name == "ClearMark" {
					t.Errorf("%s %s calls %s outside pluginEvidenceBridge", src.name, fn.Name.Name, sel.Sel.Name)
				}
				bridged++
				return true
			})
		}
	}
	if bridged != 2 {
		t.Errorf("bridge calls %d", bridged)
	}
}

func TestPreservationCommandsActOnlyAsHumans(t *testing.T) {
	for _, src := range serverSources(t) {
		if src.name != "preservationcmds.go" && src.name != "preservationreads.go" {
			continue
		}
		ast.Inspect(src.file, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok && (strings.Contains(lit.Value, "system") || strings.Contains(lit.Value, "assistant")) {
				t.Errorf("%s has the literal %s", src.name, lit.Value)
			}
			if sel, ok := n.(*ast.SelectorExpr); ok && (sel.Sel.Name == "KindSystem" || sel.Sel.Name == "KindAssistant" || sel.Sel.Name == "actor") {
				t.Errorf("%s names %s", src.name, sel.Sel.Name)
			}
			return true
		})
	}
}

func TestCloseGapMatchesTheGapAndNeedsTwoPeopleUnderRefuse(t *testing.T) {
	f, p := preservedWorld(t)
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	keepBundle(t, p, SampleWorkspace, "b-other", "ft-other-customer", f.s.clock().AddDate(1, 0, 0), func(s *evidence.BundleSpec) { s.Customer = "customer-9" })
	record := func() reply {
		return f.run(root, pres(preserveGapKind), preservationGaps, map[string]string{"customer": "customer-1", "period": "2026-10", "role": "result", "reason": "capture_failed", "owner": SampleAdmin, "path": "later"})
	}
	gap := field(record(), "target")
	for name, artifact := range map[string]string{"another kind": "b1-engine", "another customer": "b-other-result", "no bundle": "loose-1", "unknown": "none"} {
		got := f.run(root, pres(preserveCloseKind), gap, map[string]string{"artifact": artifact})
		if got.status != 422 {
			t.Errorf("%s: %s", name, got.raw)
		}
	}
	f.s.cfg.Access.EvidenceOpenGaps = string(evidence.RefuseGaps)
	proposal := f.run(root, pres(preserveCloseKind), gap, map[string]string{"artifact": "b1-result"})
	f.ok(t, "a proposal under refuse", proposal, preservationProposed, "")
	if g, _ := p.registry.Gap(SampleWorkspace, strings.TrimPrefix(gap, preservationGap)); g.State != evidence.GapOpen {
		t.Fatalf("one person closed the gap under refuse: %+v", g)
	}
	f.code(t, "a second proposal", f.run(second, pres(preserveCloseKind), gap, map[string]string{"artifact": "b1-result"}), 422, string(commands.InvalidStage))
	f.code(t, "self approval", f.run(root, pres(preserveApproveKind), field(proposal, "target"), nil), 403, string(commands.SelfApprovalDenied))
	f.ok(t, "a second person approves", f.run(second, pres(preserveApproveKind), field(proposal, "target"), nil), preservationApproved, "")
	if g, _ := p.registry.Gap(SampleWorkspace, strings.TrimPrefix(gap, preservationGap)); g.State != evidence.GapClosed || g.Artifact != "b1-result" {
		t.Fatalf("after approval %+v", g)
	}
	if got := f.preservationRead(root, "proposals"); !strings.Contains(got.raw, `"closing_artifact":"b1-result"`) {
		t.Errorf("proposals %s", got.raw)
	}
}

func TestReproduceWithinNeedsTheModulesRightAndIsBounded(t *testing.T) {
	f, p := preservedWorld(t)
	entry, err := f.s.pluginPropose(plugins.Change{Kind: plugins.ChangeWorkspace, Workspace: plugins.Workspace{ID: "verify-ws", Verification: true, Runtime: "verify-runtime"}}, sampleAdminPlugin, installSeedReason)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.pluginApprove(entry, sampleAdmin2Plugin, installSeedReason); err != nil {
		t.Fatal(err)
	}
	root := f.as(AdminLogin)
	if !p.book.enter(SampleWorkspace) {
		t.Fatal("the first slot")
	}
	f.failed(t, "a workspace already reproducing", reproduceCall(f, root, preservationBundle+"b1", nil), commands.DependencyUnavailable)
	p.book.leave(SampleWorkspace)
	for index := 0; index < reproductionsPerInstallation; index++ {
		if !p.book.enter("ws-" + strconv.Itoa(index)) {
			t.Fatalf("slot %d", index)
		}
	}
	f.failed(t, "the installation cap", reproduceCall(f, root, preservationBundle+"b1", nil), commands.DependencyUnavailable)
	for index := 0; index < reproductionsPerInstallation; index++ {
		p.book.leave("ws-" + strconv.Itoa(index))
	}
	if got := reproduceCall(f, root, preservationBundle+"b1", map[string]string{"within": "verify-ws"}); got.status != 200 {
		t.Fatalf("within with administer_modules %s", got.raw)
	}
	if p.book.busy != 0 || len(p.book.running) != 0 {
		t.Fatalf("a finished reproduction kept its slot %d %v", p.book.busy, p.book.running)
	}
	f.setRights(t, SampleAdmin, gate.AdministerInstallation)
	root = f.as(AdminLogin)
	f.code(t, "within without administer_modules", reproduceCall(f, root, preservationBundle+"b1", map[string]string{"within": "verify-ws"}), 403, string(commands.PermissionDenied))
	if got := reproduceCall(f, root, preservationBundle+"b1", nil); got.status != 200 {
		t.Fatalf("operational without administer_modules %s", got.raw)
	}
}

func TestHoldAndGapIdsArePerWorkspace(t *testing.T) {
	f, _ := preservedWorld(t)
	root := f.as(AdminLogin)
	f.s.domain.Lock()
	for index := 0; index < 3; index++ {
		ctx := commands.Context{Workspace: otherSpace, User: SampleAdmin, Client: ConsoleClient, Target: preservationScope, Fields: map[string]string{"reason": "dispute", "customer": "c" + strconv.Itoa(index), "period": "p1"}}
		if _, err := f.s.preservationHoldCommand(ctx); err != nil {
			t.Fatal(err)
		}
		f.s.preserve.book.gaps[otherSpace]++
	}
	f.s.domain.Unlock()
	hold := f.run(root, pres(preserveHoldKind), preservationScope, map[string]string{"reason": "dispute", "customer": "c1", "period": "p1"})
	gap := f.run(root, pres(preserveGapKind), preservationGaps, map[string]string{"customer": "c1", "period": "p1", "role": "result", "reason": "capture_failed", "owner": SampleAdmin, "path": "later"})
	if field(hold, "hold") != "ph-1" || field(gap, "gap") != "pg-1" {
		t.Fatalf("identifiers reveal another workspace's activity: %s %s", hold.raw, gap.raw)
	}
}
