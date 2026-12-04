package server

import (
	"fmt"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/decisionledger"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

type vmCommandWorld struct {
	world
	a, b, c, m actor
	r          *vmhistory.Registry
}

func vmc(name string) string { return vmHistoryCommand + name }

func vmWireAll(s *Server, r *vmhistory.Registry, orgs vmhistory.Organisations) {
	r.Wire(vmhistory.Ports{Collections: vmEffective{}, Uses: vmHostUses{ledger: s.energyUse.ledger}, Organisations: orgs})
}

func vmCommandSetup(t *testing.T, charge string) vmCommandWorld {
	t.Helper()
	f := setupWith(t, func(c *Config) {})
	f.setPassword(MemberLogin, pw)
	f.setPassword(AdminLogin, pw)
	r := vmHostFacts(t, f, charge)
	vmWireAll(f.s, r, vmOrganisations{orgs: f.s.orgs})
	return vmCommandWorld{world: f, a: f.as(AdminLogin), b: f.as(Admin2Login), c: f.as(Admin3Login), m: f.as(MemberLogin), r: r}
}

func vmScopeFields(proposal, scope string, from, to time.Time) map[string]string {
	return map[string]string{"proposal": proposal, "scope": scope, "host": "h", "from": from.Format(time.RFC3339), "to": to.Format(time.RFC3339)}
}

func vmDecide(proposal, digest string) map[string]string {
	return map[string]string{"proposal": proposal, "digest": digest}
}

func TestVMHistoryCommandsCarryTheirRightsAndHoldRows(t *testing.T) {
	f := setup(t, SeedSample).ready()
	count := 0
	for _, entry := range f.s.commands.Catalogue() {
		if !strings.HasPrefix(entry.ID, vmHistoryCommand) || entry.ID == vmc(vmAbandonKind) {
			continue
		}
		count++
		want := gate.ApproveVMHistoryChanges
		if entry.ID == vmc("statement_seal") || entry.ID == vmc("quantity_seal") || entry.ID == vmc("attribution_record") || strings.HasPrefix(entry.ID, vmc("energy_")) {
			want = gate.RecordVMBilling
		}
		approval := strings.HasSuffix(entry.ID, "_approve")
		if entry.Permission.Action != want || entry.Permission.Kind != gate.InstallationKind || !entry.Mutating || !entry.Rationale || entry.Approval ||
			approval != (len(entry.Refusals) == 2 && entry.Refusals[0] == commands.SelfApprovalDenied && entry.Refusals[1] == commands.ApprovalStale) {
			t.Errorf("%s: %+v", entry.ID, entry)
		}
		rule := holdTable[entry.ID]
		if strings.HasSuffix(entry.ID, "_withdraw") != (rule.rule == holdAllow) || !f.s.stepUp(entry.ID) {
			t.Errorf("%s hold %+v", entry.ID, rule)
		}
	}
	if count != 29 {
		t.Fatalf("vm history commands %d", count)
	}
	now := f.s.clock()
	for _, right := range gate.VMHistoryRights() {
		if !gate.InstallationAction(right) || !f.s.holdsRight(SampleAdmin, right, now) || !f.s.holdsRight(SampleAdmin2, right, now) || f.s.holdsRight(SampleAdmin3, right, now) ||
			f.s.holdsRight(SampleMember, right, now) {
			t.Errorf("%s holders", right)
		}
		request := gate.Request{Action: right, Kind: gate.InstallationKind, Resource: gate.Resource{WorkspaceID: "other-ws"}}
		if f.s.admin.ExplainInstallation(SampleAdmin, ConsoleClient, request, now).Allowed {
			t.Errorf("%s reaches another workspace", right)
		}
	}
}

func TestAVMHistoryProposalNeedsTwoPeopleAndTheDigestTheApproverSaw(t *testing.T) {
	w := vmCommandSetup(t, "off")
	source := vmSourceTarget + "vc-1"
	proposed := w.run(w.a, vmc("host_scope_propose"), source, vmScopeFields("sp-1", "sc-1", vmCreated, vmCreated.Add(48*time.Hour)))
	ok(t, "the proposal", proposed)
	digest := fieldOf(proposed, "digest")
	if fieldOf(proposed, "state") != string(vmhistory.ProposalPending) || fieldOf(proposed, "kind") != string(vmhistory.ProposeHostScope) || len(digest) != 64 ||
		fieldOf(proposed, "proposer") != SampleAdmin {
		t.Fatalf("the proposal %s", proposed.raw)
	}
	approve := vmc("host_scope_approve")
	w.code(t, "an unknown proposal with a stale digest", w.run(w.b, approve, source, vmDecide("sp-9", "x")), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	w.code(t, "another family's approval", w.run(w.b, vmc("org_map_approve"), source, vmDecide("sp-1", digest)), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	w.code(t, "the proposer approves with a stale digest", w.run(w.a, approve, source, vmDecide("sp-1", "x")), http.StatusForbidden, string(commands.SelfApprovalDenied))
	w.code(t, "a stale digest", w.run(w.b, approve, source, vmDecide("sp-1", "x")), http.StatusConflict, string(commands.ApprovalStale))
	w.code(t, "an administrator without the right", w.run(w.c, approve, source, vmDecide("sp-1", digest)), http.StatusForbidden, string(commands.PermissionDenied))
	w.code(t, "a member", w.runWith(w.m, w.revision(w.a), vmc("host_scope_propose"), source, vmScopeFields("sp-3", "sc-3", vmCreated, vmCreated.Add(time.Hour))), http.StatusForbidden,
		string(commands.PermissionDenied))
	if scopes, _ := w.r.HostScopes(SampleWorkspace, "vc-1", "h"); len(scopes) != 0 {
		t.Fatalf("a refused approval wrote %+v", scopes)
	}
	approved := w.run(w.b, approve, source, vmDecide("sp-1", digest))
	ok(t, "the approval", approved)
	if fieldOf(approved, "state") != string(vmhistory.ProposalApproved) || fieldOf(approved, "approver") != SampleAdmin2 {
		t.Fatalf("the approval %s", approved.raw)
	}
	if scoped, err := w.r.HostScoped(SampleWorkspace, "vc-1", "h", vmCreated, vmCreated.Add(48*time.Hour)); err != nil || !scoped {
		t.Fatalf("the scope is live: %v %v", scoped, err)
	}
	w.code(t, "an approved proposal again", w.run(w.b, approve, source, vmDecide("sp-1", digest)), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	w.code(t, "an overlapping scope", w.run(w.a, vmc("host_scope_propose"), source, vmScopeFields("sp-2", "sc-2", vmCreated, vmCreated.Add(time.Hour))),
		http.StatusUnprocessableEntity, string(commands.InvalidStage))
	later := vmScopeFields("sp-2", "sc-2", vmCreated.Add(48*time.Hour), vmCreated.Add(72*time.Hour))
	ok(t, "a later scope", w.run(w.a, vmc("host_scope_propose"), source, later))
	later["scope"] = "sc-x"
	w.code(t, "the same proposal id for another scope", w.run(w.a, vmc("host_scope_propose"), source, later), http.StatusConflict, string(commands.RevisionConflict))
	withdraw := vmc("host_scope_withdraw")
	w.code(t, "another person withdraws", w.run(w.b, withdraw, source, map[string]string{"proposal": "sp-2"}), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	withdrawn := w.run(w.a, withdraw, source, map[string]string{"proposal": "sp-2"})
	if withdrawn.status != http.StatusOK || fieldOf(withdrawn, "state") != string(vmhistory.ProposalWithdrawn) {
		t.Fatalf("the withdrawal %s", withdrawn.raw)
	}
}

func TestVMHistoryCommandRefusalsFollowTheCommonOrder(t *testing.T) {
	w := vmCommandSetup(t, "off")
	r := w.r
	if err := r.Admit("other-ws"); err != nil {
		t.Fatal(err)
	}
	w.must(r.PutAsset("other-ws", "vc-2", vmhistory.Asset{ID: "h", Kind: vmhistory.Host, Created: vmCreated, Revision: 1, Origins: vmFed}))
	fields := vmScopeFields("sp-1", "sc-1", vmCreated, vmCreated.Add(time.Hour))
	propose := vmc("host_scope_propose")
	for name, target := range map[string]string{"another workspace's source": vmSourceTarget + "vc-2", "a missing source": vmSourceTarget + "vc-9",
		"the workspace target": vmWorkspaceTarget, "a bare source": "vc-1"} {
		w.code(t, name, w.run(w.a, propose, target, fields), http.StatusForbidden, string(commands.PermissionDenied))
	}
	w.code(t, "a zone on a source target", w.run(w.a, vmc("zone_propose"), vmSourceTarget+"vc-1", map[string]string{"zone": "UTC", "from": vmCreated.Format(time.RFC3339)}),
		http.StatusForbidden, string(commands.PermissionDenied))
	bad := vmScopeFields("sp-1", "sc-1", vmCreated, vmCreated.Add(time.Hour))
	bad["from"] = "yesterday"
	got := w.run(w.a, propose, vmSourceTarget+"vc-1", bad)
	if got.status != http.StatusUnprocessableEntity || got.body["code"] != string(commands.InvalidRequest) || !strings.Contains(got.raw, `"from"`) {
		t.Errorf("a malformed time %s", got.raw)
	}
	offGrid := vmScopeFields("sp-1", "sc-1", vmCreated.Add(time.Minute), vmCreated.Add(time.Hour))
	w.code(t, "a period off the grid", w.run(w.a, propose, vmSourceTarget+"vc-1", offGrid), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	w.must(w.s.vmHistory.journal.Close())
	if _, err := r.Propose(SampleWorkspace, "vc-1", vmhistory.Proposal{ID: "x", Kind: vmhistory.ProposeHostScope, Scope: &vmhistory.HostScope{ID: "x", Host: "h",
		Scope: vmhistory.ScopeNone, From: vmCreated, To: vmCreated.Add(time.Hour)}}, "alice"); err == nil || !r.Failed() {
		t.Fatalf("the registry did not stop: %v", err)
	}
	w.code(t, "a command after the stop", w.run(w.a, propose, vmSourceTarget+"vc-1", fields), http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
	w.code(t, "a member after the stop", w.runWith(w.m, w.revision(w.a), propose, vmSourceTarget+"vc-1", fields), http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
	w.code(t, "a zone after the stop", w.run(w.a, vmc("zone_withdraw"), vmWorkspaceTarget, map[string]string{"number": "2"}), http.StatusServiceUnavailable,
		string(commands.DependencyUnavailable))
	w.s.vmHistory.journal = nil
	w.s.vmHistory = nil
}

func TestAProposerWhoLostTheRightHasTheProposalClosedAtApproval(t *testing.T) {
	w := vmCommandSetup(t, "off")
	source := vmSourceTarget + "vc-1"
	proposed := w.run(w.a, vmc("host_scope_propose"), source, vmScopeFields("sp-1", "sc-1", vmCreated, vmCreated.Add(time.Hour)))
	ok(t, "the proposal", proposed)
	w.must(w.s.admin.RevokeGrant("vmhistory-"+string(gate.ApproveVMHistoryChanges)+"-"+SampleAdmin, 1))
	w.code(t, "a stale digest still comes first", w.run(w.b, vmc("host_scope_approve"), source, vmDecide("sp-1", "x")), http.StatusConflict, string(commands.ApprovalStale))
	closed := w.run(w.b, vmc("host_scope_approve"), source, vmDecide("sp-1", fieldOf(proposed, "digest")))
	if closed.status != http.StatusOK || fieldOf(closed, "state") != string(vmhistory.ProposalClosed) || fieldOf(closed, "reason") != vmhistory.RequesterLostRight {
		t.Fatalf("the closing approval %s", closed.raw)
	}
	if view, err := w.r.ProposalOf(SampleWorkspace, "vc-1", "sp-1"); err != nil || view.State != vmhistory.ProposalClosed || view.Closer != SampleAdmin2 {
		t.Fatalf("the closed proposal %+v %v", view, err)
	}
	if scopes, _ := w.r.HostScopes(SampleWorkspace, "vc-1", "h"); len(scopes) != 0 {
		t.Fatalf("a closed proposal applied %+v", scopes)
	}
}

func TestZoneAndProfileChangesRunThroughTwoPersonCommands(t *testing.T) {
	w := vmCommandSetup(t, "off")
	berlin, _ := time.LoadLocation("Europe/Berlin")
	local := w.s.clock().In(berlin)
	from := time.Date(local.Year(), local.Month(), local.Day()+2, 0, 0, 0, 0, berlin).UTC()
	w.code(t, "an unknown zone", w.run(w.b, vmc("zone_propose"), vmWorkspaceTarget, map[string]string{"zone": "Mars/Olympus", "from": from.Format(time.RFC3339)}),
		http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	w.code(t, "a start that is no local midnight", w.run(w.b, vmc("zone_propose"), vmWorkspaceTarget, map[string]string{"zone": "Europe/Berlin",
		"from": from.Add(time.Hour).Format(time.RFC3339)}), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	zone := w.run(w.a, vmc("zone_propose"), vmWorkspaceTarget, map[string]string{"zone": "Europe/Berlin", "from": from.Format(time.RFC3339)})
	if zone.status != http.StatusOK || fieldOf(zone, "number") != "2" || fieldOf(zone, "state") != string(vmhistory.ZoneProposed) {
		t.Fatalf("the zone proposal %s", zone.raw)
	}
	w.code(t, "a second pending zone", w.run(w.b, vmc("zone_propose"), vmWorkspaceTarget, map[string]string{"zone": "Asia/Seoul", "from": from.Format(time.RFC3339)}),
		http.StatusConflict, string(commands.RevisionConflict))
	decide := map[string]string{"number": "2", "digest": fieldOf(zone, "digest")}
	w.code(t, "the proposer", w.run(w.a, vmc("zone_approve"), vmWorkspaceTarget, decide), http.StatusForbidden, string(commands.SelfApprovalDenied))
	w.code(t, "another number", w.run(w.b, vmc("zone_approve"), vmWorkspaceTarget, map[string]string{"number": "3", "digest": decide["digest"]}),
		http.StatusUnprocessableEntity, string(commands.InvalidStage))
	if got := w.run(w.b, vmc("zone_approve"), vmWorkspaceTarget, decide); got.status != http.StatusOK || fieldOf(got, "state") != string(vmhistory.ZoneActive) {
		t.Fatalf("the zone approval %s", got.raw)
	}
	w.code(t, "a profile without a change", w.run(w.a, vmc("profile_propose"), vmWorkspaceTarget, map[string]string{"base": "1"}), http.StatusUnprocessableEntity,
		string(commands.InvalidStage))
	w.code(t, "a base that does not exist", w.run(w.a, vmc("profile_propose"), vmWorkspaceTarget, map[string]string{"base": "7", "energy_charge": "on"}),
		http.StatusUnprocessableEntity, string(commands.InvalidStage))
	got := w.run(w.a, vmc("profile_propose"), vmWorkspaceTarget, map[string]string{"base": "1", "still_seconds": "0"})
	if got.status != http.StatusUnprocessableEntity || !strings.Contains(got.raw, `"still_seconds"`) {
		t.Errorf("a still run of no seconds %s", got.raw)
	}
	profile := w.run(w.a, vmc("profile_propose"), vmWorkspaceTarget, map[string]string{"base": "1", "energy_charge": "on", "still_seconds": "1800"})
	if profile.status != http.StatusOK || fieldOf(profile, "version") != "2" || fieldOf(profile, "energy_charge") != "on" {
		t.Fatalf("the profile proposal %s", profile.raw)
	}
	if active, _ := w.r.ActiveProfile(); active.Profile.EnergyCharge != "off" {
		t.Fatal("a proposed profile is active")
	}
	w.code(t, "a stale profile digest", w.run(w.b, vmc("profile_approve"), vmWorkspaceTarget, map[string]string{"version": "2", "digest": "x"}), http.StatusConflict,
		string(commands.ApprovalStale))
	approved := w.run(w.b, vmc("profile_approve"), vmWorkspaceTarget, map[string]string{"version": "2", "digest": fieldOf(profile, "digest")})
	if active, _ := w.r.ActiveProfile(); approved.status != http.StatusOK || active.Version != 2 || active.Profile.EnergyCharge != "on" || active.Profile.StillSeconds != 1800 ||
		active.Approver != SampleAdmin2 {
		t.Fatalf("the profile approval %s %+v", approved.raw, active)
	}
	revision := w.revision(w.a)
	w.s.bootWorkspace = "elsewhere"
	w.code(t, "a profile change outside the installation workspace", w.runWith(w.a, revision, vmc("profile_propose"), vmWorkspaceTarget, map[string]string{"base": "2", "energy_charge": "off"}),
		http.StatusForbidden, string(commands.PermissionDenied))
	w.s.bootWorkspace = SampleWorkspace
}

func TestAnOrganisationMappingNamesAPartyOfTheSessionWorkspace(t *testing.T) {
	w := vmCommandSetup(t, "off")
	parties, err := w.s.orgs.Parties(SampleWorkspace)
	if err != nil || len(parties) == 0 {
		t.Fatalf("sample parties %v", err)
	}
	source := vmSourceTarget + "vc-1"
	mapping := func(proposal, organization string) map[string]string {
		return map[string]string{"proposal": proposal, "map": "map-" + proposal, "key": "key-" + proposal, "organization": organization, "from": vmCreated.Format(time.RFC3339)}
	}
	w.code(t, "an organisation nobody knows", w.run(w.a, vmc("org_map_propose"), source, mapping("m-1", "nobody")), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	proposed := ok(t, "a sample party", w.run(w.a, vmc("org_map_propose"), source, mapping("m-2", parties[0].ID)))
	approved := ok(t, "the approval", w.run(w.b, vmc("org_map_approve"), source, vmDecide("m-2", proposed["digest"].(string))))
	if maps, _ := w.r.OrgMaps(SampleWorkspace, "vc-1", "key-m-2"); approved["state"] != string(vmhistory.ProposalApproved) || len(maps) != 1 || maps[0].Map.Organization != parties[0].ID {
		t.Fatalf("the mapping %+v", maps)
	}
	w.r.Wire(vmhistory.Ports{Collections: vmEffective{}, Uses: vmHostUses{ledger: w.s.energyUse.ledger}})
	w.code(t, "no organisations port", w.run(w.a, vmc("org_map_propose"), source, mapping("m-3", parties[0].ID)), http.StatusServiceUnavailable,
		string(commands.DependencyUnavailable))
}

func TestABulkRevocationClosesTheRevokedProposersVMHistoryProposals(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	r := vmHostFacts(t, f, "off")
	vmWireAll(f.s, r, vmOrganisations{orgs: f.s.orgs})
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	source := vmSourceTarget + "vc-1"
	theirs := ok(t, "their scope", f.run(second, vmc("host_scope_propose"), source, vmScopeFields("sp-1", "sc-1", vmCreated, vmCreated.Add(time.Hour))))
	ok(t, "their profile", f.run(second, vmc("profile_propose"), vmWorkspaceTarget, map[string]string{"base": "1", "energy_charge": "on"}))
	berlin, _ := time.LoadLocation("Europe/Berlin")
	local := f.s.clock().In(berlin)
	from := time.Date(local.Year(), local.Month(), local.Day()+2, 0, 0, 0, 0, berlin).UTC()
	ok(t, "their zone", f.run(second, vmc("zone_propose"), vmWorkspaceTarget, map[string]string{"zone": "Europe/Berlin", "from": from.Format(time.RFC3339)}))
	ok(t, "my scope", f.run(root, vmc("host_scope_propose"), source, vmScopeFields("sp-2", "sc-2", vmCreated.Add(time.Hour), vmCreated.Add(2*time.Hour))))
	id, digest := f.prepared(t, root, "suspend_membership", SampleAdmin2)
	counted := ""
	for _, entry := range f.bulkRead(root, "/"+id).body["impact"].(map[string]any)["pending"].([]any) {
		if store := entry.(map[string]any); store["store"] == "vmhistory_proposals" {
			counted = fmt.Sprint(store["count"], " ", store["rechecked"])
		}
	}
	if counted != "3 true" {
		t.Fatalf("the impact counts the target's vm history proposals: %q", counted)
	}
	if got := f.execute(root, id, digest); got.status != http.StatusAccepted || field(got, "vm_history_closed") != "3" || field(got, "vm_history_close_failed") != "0" {
		t.Fatalf("execute %s", got.raw)
	}
	vmBulkRowCounts(t, f, root, id, 3, 0)
	closed, err := r.ProposalOf(SampleWorkspace, "vc-1", "sp-1")
	if err != nil || closed.State != vmhistory.ProposalClosed || closed.Closer != SampleAdmin || closed.Closing != vmhistory.RequesterLostRight {
		t.Fatalf("their scope %+v %v", closed, err)
	}
	if mine, _ := r.ProposalOf(SampleWorkspace, "vc-1", "sp-2"); mine.State != vmhistory.ProposalPending {
		t.Fatalf("a proposal of someone who keeps the right %+v", mine)
	}
	if _, err := r.PendingProfile(); err == nil {
		t.Fatal("their profile is still pending")
	}
	pending, _ := r.PendingProposals(SampleWorkspace)
	if len(pending) != 1 || pending[0].ID != "sp-2" {
		t.Fatalf("pending after the sweep %+v", pending)
	}
	f.code(t, "approving the closed proposal", f.run(root, vmc("host_scope_approve"), source, vmDecide("sp-1", theirs["digest"].(string))), http.StatusUnprocessableEntity,
		string(commands.InvalidStage))
	zones, _ := r.Zones(SampleWorkspace)
	replayed := vmReplayed(t, f, dir)
	again, _ := replayed.ProposalOf(SampleWorkspace, "vc-1", "sp-1")
	replayedZones, _ := replayed.Zones(SampleWorkspace)
	replayedPending, _ := replayed.PendingProposals(SampleWorkspace)
	if _, err := replayed.PendingProfile(); err == nil || !reflect.DeepEqual(again, closed) || !reflect.DeepEqual(replayedZones, zones) || !reflect.DeepEqual(replayedPending, pending) {
		t.Fatalf("replay differs: %+v %+v %+v", again, replayedZones, replayedPending)
	}
}

func vmBulkRowCounts(t *testing.T, f world, a actor, id string, closed, unclosed int) {
	t.Helper()
	recorded := false
	for _, rec := range f.s.ledger.Decisions() {
		if d := rec.Decision; d.Decision == decisionledger.BulkRevocationJob && d.Target == id {
			recorded = d.VMClosed == uint64(closed) && d.VMUnclosed == uint64(unclosed)
		}
	}
	if !recorded {
		t.Fatalf("the job record of %s does not hold %v closed and %v not closed", id, closed, unclosed)
	}
	for _, phase := range []string{"live", "replayed"} {
		if phase == "replayed" {
			f.s.rebuildJobs(f.s.ledger.Decisions())
		}
		row := f.bulkRead(a, "/"+id).body
		job, _ := row["job"].(map[string]any)
		if job == nil {
			job = row
		}
		if fmt.Sprint(job["vm_history_closed"]) != fmt.Sprint(closed) || fmt.Sprint(job["vm_history_close_failed"]) != fmt.Sprint(unclosed) {
			t.Fatalf("%s: the bulk row shows %v and %v", phase, job["vm_history_closed"], job["vm_history_close_failed"])
		}
	}
}

func vmReplayed(t *testing.T, f world, dir string) *vmhistory.Registry {
	t.Helper()
	f.must(f.s.vmHistory.journal.Close())
	settings := f.s.cfg.Access.vmHistoryJournalSettings()
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(dir, vmHistoryJournalDir), Name: vmHistoryJournalName, MaxBytes: settings.JournalBytes})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { journal.Close() })
	ops, err := readVMHistoryJournal(entries)
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := vmhistory.NewRegistry(settings.Limits, f.s.clock)
	if err != nil {
		t.Fatal(err)
	}
	f.must(replayed.Restore(ops, vmHistoryRecorder{journal: journal}, settings, vmhistory.DefaultProfile()))
	return replayed
}
