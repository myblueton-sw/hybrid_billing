package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/energyuse"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

func vmRows(t *testing.T, got reply, name string) []map[string]any {
	t.Helper()
	if got.status != http.StatusOK {
		t.Fatalf("%s: %d %s", name, got.status, got.raw)
	}
	listed, _ := got.body[name].([]any)
	out := []map[string]any{}
	for _, each := range listed {
		out = append(out, each.(map[string]any))
	}
	return out
}

func TestThePendingProposalsReadCarriesTheDigestTheApprovalAccepts(t *testing.T) {
	f, r := vmBilledHost(t)
	a, b := f.as(AdminLogin), f.as(Admin2Login)
	source := vmSourceTarget + "vc-1"
	ok(t, "a scope proposal", f.run(a, vmc("host_scope_propose"), source, vmScopeFields("sp-1", "sc-1", vmCreated.Add(96*time.Hour), vmCreated.Add(97*time.Hour))))
	for _, stream := range []vmhistory.Stream{vmhistory.StreamInventory, vmhistory.StreamEvents, vmhistory.StreamSamples} {
		if _, err := r.PutCheckpoint(SampleWorkspace, "vc-1", vmhistory.Checkpoint{Stream: stream, From: vmCreated.Add(48 * time.Hour), To: vmCreated.Add(72 * time.Hour), Collection: "col-1"}); err != nil {
			t.Fatal(err)
		}
	}
	proposed := ok(t, "a daily aggregate", f.run(a, vmc("aggregate_propose"), source, map[string]string{"proposal": "agg-r", "asset": "vm", "day": vmDayText(2)}))
	f.must(r.Admit("other-ws"))
	f.must(r.PutAsset("other-ws", "vc-1", vmhistory.Asset{ID: "h", Kind: vmhistory.Host, Created: vmCreated, Revision: 1, Origins: vmFed}))
	if _, err := r.Propose("other-ws", "vc-1", vmhistory.Proposal{ID: "agg-x", Kind: vmhistory.ProposeHostScope, Scope: &vmhistory.HostScope{ID: "sc-x", Host: "h",
		Scope: vmhistory.ScopeNone, From: vmCreated, To: vmCreated.Add(time.Hour)}}, "alice"); err != nil {
		t.Fatal(err)
	}
	all := vmRows(t, f.vmGet(b, "sources/vc-1/proposals"), "proposals")
	if len(all) != 2 || all[0]["proposal"] != "agg-r" || all[1]["proposal"] != "sp-1" || all[1]["family"] != vmFamilyScope || all[1]["asset"] != "" {
		t.Fatalf("the pending proposals %v", all)
	}
	filtered := f.vmGet(b, "sources/vc-1/proposals?family=aggregate&limit=1")
	rows := vmRows(t, filtered, "proposals")
	row := rows[0]
	summary := row["summary"].(map[string]any)
	if len(rows) != 1 || fmt.Sprint(filtered.body["total"]) != "1" || row["family"] != vmFamilyAggregate || row["kind"] != string(vmhistory.ProposeAggregate) || row["asset"] != "vm" || row["day"] != vmDayText(2) ||
		row["proposer"] != SampleAdmin || row["proposed"] == "" || row["digest"] != proposed["digest"] || summary["configuration_result"] == "" ||
		fmt.Sprint(summary["revision"]) != "1" || summary["supersedes"] != "" || row["stated"].(map[string]any)["aggregate"] == nil {
		t.Fatalf("the aggregate row %v", row)
	}
	f.code(t, "an unknown family", f.vmGet(b, "sources/vc-1/proposals?family=span"), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	f.code(t, "another workspace's source", f.vmGet(b, "sources/vc-2/proposals"), http.StatusNotFound, string(commands.UnsupportedCommand))
	if next := vmRows(t, f.vmGet(b, "sources/vc-1/proposals?after=2"), "proposals"); len(next) != 0 {
		t.Fatalf("past the end %v", next)
	}
	approved := ok(t, "the approval from the read", f.run(b, vmc("aggregate_approve"), source, vmDecide("agg-r", row["digest"].(string))))
	if approved["state"] != string(vmhistory.ProposalApproved) {
		t.Fatalf("the approval %+v", approved)
	}
	if left := vmRows(t, f.vmGet(b, "sources/vc-1/proposals"), "proposals"); len(left) != 1 || left[0]["proposal"] != "sp-1" {
		t.Fatalf("after the approval %v", left)
	}
}

func TestTheAttributionReadCarriesTheDigestEnergyTakeAccepts(t *testing.T) {
	f, r := vmBilledHost(t)
	a := f.as(AdminLogin)
	source := vmSourceTarget + "vc-1"
	f.s.energyUse.ledger.Wire(energyuse.Ports{HawkEye: vmHostScopes{registry: r}})
	pending := ok(t, "a record whose use waits", f.run(a, vmc("attribution_record"), source, map[string]string{"record": "att-0", "host": "h", "day": vmDayText(0)}))
	if pending["state"] != vmUsePending {
		t.Fatalf("the record %+v", pending)
	}
	days := vmRows(t, f.vmGet(a, "sources/vc-1/hosts/h/attribution?from="+vmDayText(0)+"&to="+vmDayText(1)), "days")
	record, _ := days[0]["record"].(map[string]any)
	if len(days) != 2 || record == nil || record["digest"] != pending["digest"] || days[1]["record"] != nil {
		t.Fatalf("the attribution days %v", days)
	}
	vmWireCoverage(f.s, r)
	taken := ok(t, "the take with the read's digest", f.run(a, vmc("energy_take"), source, map[string]string{"record": "att-0", "digest": record["digest"].(string)}))
	if taken["state"] != vmTakenState || taken["record"] != "att-0" {
		t.Fatalf("the take %+v", taken)
	}
}

func TestTheSourcesReadNamesTheZoneSyntheticSourcesAndTheViewersRights(t *testing.T) {
	f, _ := vmBilledHost(t)
	a, c := f.as(AdminLogin), f.as(Admin3Login)
	marked := vmSourceRows([]vmhistory.SourceView{{Name: "synthetic-vcenter:lab"}, {Name: "synthetic-vcenter"}, {Name: "vcenter:synthetic-vcenter:lab"}})
	if fmt.Sprint(marked[0].(map[string]any)["synthetic"], marked[1].(map[string]any)["synthetic"], marked[2].(map[string]any)["synthetic"]) != "true false false" {
		t.Fatalf("the synthetic marks %v", marked)
	}
	got := f.vmGet(a, "sources")
	rows := vmRows(t, got, "sources")
	rights := fmt.Sprint(got.body["rights"])
	if len(rows) != 1 || rows[0]["name"] != "vc-1" || rows[0]["synthetic"] != false || got.body["billing_zone"] != vmhistory.DefaultZone ||
		fmt.Sprint(got.body["billing_zone_next"]) != "map[]" || rights != "map[approve_vm_history_changes:true record_vm_billing:true]" {
		t.Fatalf("the sources read %s", got.raw)
	}
	f.code(t, "an administrator without either right", f.vmGet(c, "sources"), http.StatusForbidden, string(commands.PermissionDenied))
	f.s.bootWorkspace = "other-ws"
	f.code(t, "changed installation workspace", f.vmGet(a, "sources"), http.StatusUnauthorized, string(commands.Unauthenticated))
	held := map[string]bool{string(gate.ApproveVMHistoryChanges): true, string(gate.RecordVMBilling): true}
	restrictVMApproval(held, SampleWorkspace, f.s.bootWorkspace)
	if held[string(gate.ApproveVMHistoryChanges)] || !held[string(gate.RecordVMBilling)] {
		t.Fatal("incorrect cross-workspace VM rights")
	}
	f.s.bootWorkspace = SampleWorkspace
	f.must(f.s.admin.RevokeGrant("vmhistory-"+string(gate.ApproveVMHistoryChanges)+"-"+SampleAdmin, 1))
	if got := f.vmGet(a, "sources"); fmt.Sprint(got.body["rights"]) != "map[approve_vm_history_changes:false record_vm_billing:true]" {
		t.Fatalf("one right %s", got.raw)
	}
	if !strings.Contains(fmt.Sprint(vmReadPaths()["/vmhistory/sources"]), "billing_zone") {
		t.Fatal("the sources read does not document billing_zone")
	}
}

func TestTheSourcesReadNamesTheBillingZoneInEffectAndTheNextOne(t *testing.T) {
	f, r := vmBilledHost(t)
	a := f.as(AdminLogin)
	now := f.s.clock()
	berlin, err := time.LoadLocation("Europe/Berlin")
	f.must(err)
	year, month, day := now.In(berlin).AddDate(0, 0, 2).Date()
	from := time.Date(year, month, day, 0, 0, 0, 0, berlin)
	if _, err := r.ProposeZone(SampleWorkspace, vmhistory.ZoneChange{Zone: "Europe/Berlin", From: from}, "alice"); err != nil {
		t.Fatal(err)
	}
	if got := f.vmGet(a, "sources"); got.body["billing_zone"] != vmhistory.DefaultZone || fmt.Sprint(got.body["billing_zone_next"]) != "map[]" {
		t.Fatalf("a pending zone is not next %s", got.raw)
	}
	if _, err := r.ApproveZone(SampleWorkspace, 2, "bob", vmAnyone); err != nil {
		t.Fatal(err)
	}
	got := f.vmGet(a, "sources")
	if got.body["billing_zone"] != vmhistory.DefaultZone || fmt.Sprint(got.body["billing_zone_next"]) != "map[from:"+from.UTC().Format(time.RFC3339)+" zone:Europe/Berlin]" {
		t.Fatalf("an approved later zone %s", got.raw)
	}
	seoul, err := time.LoadLocation("Asia/Seoul")
	f.must(err)
	year, month, day = from.In(seoul).AddDate(0, 0, 3).Date()
	later := time.Date(year, month, day, 0, 0, 0, 0, seoul)
	if _, err := r.ProposeZone(SampleWorkspace, vmhistory.ZoneChange{Zone: "Asia/Seoul", From: later}, "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ApproveZone(SampleWorkspace, 3, "bob", vmAnyone); err != nil {
		t.Fatal(err)
	}
	if got := f.vmGet(a, "sources"); fmt.Sprint(got.body["billing_zone_next"]) != "map[from:"+from.UTC().Format(time.RFC3339)+" zone:Europe/Berlin]" {
		t.Fatalf("two approved later zones %s", got.raw)
	}
	f.s.clock = func() time.Time { return from.Add(time.Hour) }
	if got := f.vmGet(a, "sources"); got.body["billing_zone"] != "Europe/Berlin" || fmt.Sprint(got.body["billing_zone_next"]) != "map[from:"+later.UTC().Format(time.RFC3339)+" zone:Asia/Seoul]" {
		t.Fatalf("the zone in effect %s", got.raw)
	}
	f.s.clock = func() time.Time { return later.Add(time.Hour) }
	if got := f.vmGet(a, "sources"); got.body["billing_zone"] != "Asia/Seoul" || fmt.Sprint(got.body["billing_zone_next"]) != "map[]" {
		t.Fatalf("the last zone in effect %s", got.raw)
	}
}
