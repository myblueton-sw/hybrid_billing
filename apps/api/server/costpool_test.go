package server

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/costpool"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

const (
	costPoolFrom  = "2026-10-01T00:00:00Z"
	costPoolTo    = "2026-11-01T00:00:00Z"
	costPoolOther = "other-workspace"
)

func costPoolRun(f world, a actor, kind, target string, fields map[string]string) reply {
	f.t.Helper()
	return f.runWith(a, f.s.Revision(), costPoolCommand+kind, target, fields)
}

func costPoolGet(f world, a actor, path string) reply {
	return pricingGet(f, a, "/cost-pools"+path)
}

func costPoolOpenFields(version, covers string) map[string]string {
	fields := map[string]string{"version": version, "currency": "KRW", "period_start": costPoolFrom, "period_end": costPoolTo, "owner": "owner-1", "quantum": "1"}
	if covers != "" {
		fields["covers"] = covers
	}
	return fields
}

func costPoolVCenter(source string) string {
	return `[{"kind":"vcenter_source","source":"` + source + `"}]`
}

func costPoolApproval(version string) map[string]string {
	return map[string]string{"version": version, "reference": "approval-ref-1", "artifact": "doc-1", "digest": "abcdef0123456789", "retain_until": "2034-01-01T00:00:00Z", "final_days": "365"}
}

func costPoolAsset(t *testing.T, f world, id, pool string) {
	t.Helper()
	fields := map[string]string{"external": "ext-" + id, "pool": pool, "kind": "server", "method": "depreciation", "currency": "KRW", "cap": "1200000", "evidence": "invoice-" + id,
		"entries": `[{"from":"` + costPoolFrom + `","to":"` + costPoolTo + `","amount":"100000"}]`}
	f.ok(t, "register "+id, costPoolRun(f, f.as(AdminLogin), costPoolAssetRegister, id, fields), string(costpool.Pending), "")
	f.code(t, "self-approve "+id, costPoolRun(f, f.as(AdminLogin), costPoolAssetApprove, id, map[string]string{"revision": "1"}), 403, string(commands.SelfApprovalDenied))
	f.ok(t, "approve "+id, costPoolRun(f, f.as(Admin2Login), costPoolAssetApprove, id, map[string]string{"revision": "1"}), string(costpool.Approved), "")
}

func costPoolDraft(t *testing.T, f world, pool, source string) {
	t.Helper()
	a1 := f.as(AdminLogin)
	costPoolAsset(t, f, "srv-"+pool, pool)
	f.ok(t, "open "+pool, costPoolRun(f, a1, costPoolOpen, pool, costPoolOpenFields("1", costPoolVCenter(source))), string(costpool.Draft), "")
	f.ok(t, "asset "+pool, costPoolRun(f, a1, costPoolAssetAdd, pool, map[string]string{"version": "1", "asset": "srv-" + pool}), string(costpool.Draft), "")
	depreciation := `{"id":"dep-1","kind":"depreciation","asset":"srv-` + pool + `","evidence":"invoice-1","entry":"` + costPoolFrom + `"}`
	f.ok(t, "depreciation "+pool, costPoolRun(f, a1, costPoolComponentPut, pool, map[string]string{"version": "1", "component": depreciation}), string(costpool.Draft), "")
	power := `{"id":"pw-1","kind":"power","amount":"20001","evidence":"bill-1","power":{"grade":"estimated","source":"meter-1","pue":"1.4","from":"` + costPoolFrom + `","to":"` + costPoolTo + `"}}`
	f.ok(t, "power "+pool, costPoolRun(f, a1, costPoolComponentPut, pool, map[string]string{"version": "1", "component": power}), string(costpool.Draft), "")
	basis := `{"id":"b1","measure":"reserved_capacity","capacity":"10","targets":[{"id":"org-a","bearer":"organization","weight":"6"},{"id":"org-b","bearer":"organization","weight":"1"},` +
		`{"id":"msp","bearer":"msp","weight":"2","idle":true},{"id":"unattr","bearer":"unattributed","weight":"1"}]}`
	f.ok(t, "basis "+pool, costPoolRun(f, a1, costPoolBasisSet, pool, map[string]string{"version": "1", "basis": basis}), string(costpool.Draft), "")
}

func costPoolApproved(t *testing.T, f world, pool, source string) {
	t.Helper()
	costPoolDraft(t, f, pool, source)
	f.code(t, "the opener approves "+pool, costPoolRun(f, f.as(AdminLogin), costPoolApprove, pool, costPoolApproval("1")), 403, string(commands.SelfApprovalDenied))
	f.ok(t, "approve "+pool, costPoolRun(f, f.as(Admin2Login), costPoolApprove, pool, costPoolApproval("1")), string(costpool.ApprovalRecorded), "")
}

func TestCostPoolCatalogueRightsReasonsAndHoldRows(t *testing.T) {
	f := setup(t, SeedSample).ready()
	count := 0
	for _, entry := range f.s.commands.Catalogue() {
		kind, ok := strings.CutPrefix(entry.ID, costPoolCommand)
		if !ok {
			continue
		}
		count++
		refusals := "[]"
		if kind == costPoolApprove || kind == costPoolAssetApprove {
			refusals = "[self_approval_denied]"
		}
		if entry.Permission.Action != gate.AdministerInstallation || entry.Permission.Kind != gate.InstallationKind || !entry.Mutating || !entry.Rationale || entry.Approval || entry.Author ||
			fmt.Sprint(entry.Refusals) != refusals || !slices.Equal(entry.Reasons, costPoolReasons) || !f.s.stepUp(entry.ID) {
			t.Errorf("%s: %+v", entry.ID, entry)
		}
		if holdTable[entry.ID] != (holdRule{holdRefuse, reasonChange}) {
			t.Errorf("%s hold %+v", entry.ID, holdTable[entry.ID])
		}
	}
	if count != len(costPoolCommandOrder) || count != 9 {
		t.Fatalf("cost pool commands %d", count)
	}
	doc, err := f.s.Document()
	text := string(doc)
	if err != nil || !strings.Contains(text, "must not have opened or written the version") || !strings.Contains(text, `"/cost-pools/{id}"`) || !strings.Contains(text, "cover_in_other_pool") ||
		!strings.Contains(text, "x-body-json") {
		t.Fatal("cost pool document", err)
	}
}

func TestCostPoolFourEyesFiguresAndCoversNeverTwice(t *testing.T) {
	f := setup(t, SeedSample).ready()
	a1, a2 := f.as(AdminLogin), f.as(Admin2Login)
	costPoolDraft(t, f, "dc-1", "vc-1")
	draft := costPoolGet(f, a1, "/dc-1")
	calc := readObject(t, readObject(t, readObject(t, draft.body["pool"])["version"])["calculation"])
	if draft.status != 200 || calc["state"] != costPoolNotReady || fmt.Sprint(calc["reasons"]) != "[approval_not_recorded]" || readObject(t, readObject(t, draft.body["pool"])["version"])["figures"] != nil {
		t.Fatalf("draft %s", draft.raw)
	}
	f.code(t, "the opener approves", costPoolRun(f, a1, costPoolApprove, "dc-1", costPoolApproval("1")), 403, string(commands.SelfApprovalDenied))
	f.ok(t, "a second person approves", costPoolRun(f, a2, costPoolApprove, "dc-1", costPoolApproval("1")), string(costpool.ApprovalRecorded), "")
	f.ok(t, "the same approval again", costPoolRun(f, a2, costPoolApprove, "dc-1", costPoolApproval("1")), string(costpool.ApprovalRecorded), "")

	twice := costPoolRun(f, a1, costPoolOpen, "dc-2", costPoolOpenFields("1", costPoolVCenter("vc-1")))
	f.code(t, "a cover of another pool", twice, 422, string(commands.PrerequisiteFailed))
	wantReasons(t, "a cover of another pool", twice, "cover_in_other_pool")
	host := `[{"kind":"host","source":"vc-1","id":"esx-1"}]`
	f.code(t, "a host already covered by a source", costPoolRun(f, a1, costPoolOpen, "dc-2", costPoolOpenFields("1", host)), 422, string(commands.PrerequisiteFailed))
	wantReasons(t, "a host without inventory", costPoolRun(f, a1, costPoolOpen, "dc-3", costPoolOpenFields("1", `[{"kind":"host","source":"vc-9","id":"esx-1"}]`)), "cover_incomplete")
	f.ok(t, "another source", costPoolRun(f, a1, costPoolOpen, "dc-2", costPoolOpenFields("1", costPoolVCenter("vc-2"))), string(costpool.Draft), "")
	if got := costPoolGet(f, a1, ""); strings.Contains(got.raw, `"dc-3"`) {
		t.Fatalf("a refused open was listed %s", got.raw)
	}
	empty := readObject(t, readObject(t, readObject(t, costPoolGet(f, a1, "/dc-2").body["pool"])["version"])["calculation"])
	if empty["state"] != costPoolNotReady || fmt.Sprint(empty["reasons"]) != "[no_cost_components basis_not_set]" || readObject(t, empty["blockers"])["basis_set"] != false {
		t.Fatalf("empty draft %v", empty)
	}
	f.code(t, "malformed covers", costPoolRun(f, a1, costPoolOpen, "dc-4", costPoolOpenFields("1", `[{"kind":"vcenter_source","source":"vc-4","extra":"x"}]`)), 422, string(commands.InvalidRequest))

	detail := costPoolGet(f, a1, "/dc-1")
	if detail.status != 200 {
		t.Fatalf("detail %s", detail.raw)
	}
	version := readObject(t, readObject(t, detail.body["pool"])["version"])
	figures := readObject(t, version["figures"])
	if figures["total"] != "120001" || figures["unattributed"] != "12000" || figures["idle"] != "24001" || figures["residual_target"] != "msp" ||
		readObject(t, figures["by_kind"])["depreciation"] != "100000" || readObject(t, figures["by_kind"])["power"] != "20001" || readObject(t, figures["by_grade"])["estimated"] != "20001" {
		t.Fatalf("figures %v", figures)
	}
	sum := 0
	for _, raw := range version["shares"].([]any) {
		var amount int
		fmt.Sscan(readObject(t, raw)["amount"].(string), &amount)
		sum += amount
	}
	approval := readObject(t, version["approval"])
	standing := readObject(t, version["standing"])
	calc = readObject(t, version["calculation"])
	if sum != 120001 || approval["approver"] != SampleAdmin2 || approval["attestation"] != string(costpool.OperatorAttested) || standing["result"] != costpool.Current ||
		calc["state"] != costPoolReady || version["opener"] != SampleAdmin || len(version["components"].([]any)) != 2 || len(version["assets"].([]any)) != 1 {
		t.Fatalf("version %v", version)
	}
	registered := readObject(t, detail.body["pool"])["registered_assets"].([]any)
	if len(registered) != 1 || readObject(t, readObject(t, registered[0])["approved"])["approver"] != SampleAdmin2 || readObject(t, registered[0])["pending"] != nil {
		t.Fatalf("registered %v", registered)
	}
	list := costPoolGet(f, a1, "")
	pools := list.body["pools"].([]any)
	first, second := readObject(t, pools[0]), readObject(t, pools[1])
	if list.status != 200 || len(pools) != 2 || first["id"] != "dc-1" || first["total"] != "120001" || first["idle"] != "24001" || first["unattributed"] != "12000" ||
		first["calculation"] != costPoolReady || second["calculation"] != costPoolNotReady || second["total"] != nil {
		t.Fatalf("list %s", list.raw)
	}
}

func TestCostPoolReplayRestoresTheSameReads(t *testing.T) {
	f := setup(t, SeedSample).ready()
	costPoolApproved(t, f, "dc-1", "vc-1")
	costPoolDraft(t, f, "dc-2", "vc-2")
	f.ok(t, "withdraw", costPoolRun(f, f.as(AdminLogin), costPoolWithdraw, "dc-2", map[string]string{"version": "1", "reason": "operator"}), string(costpool.Withdrawn), "")
	reads := func(g world) []string {
		a := g.as(Admin3Login)
		out := []string{}
		for _, path := range []string{"", "/dc-1", "/dc-2", "/dc-1?version=1"} {
			got := costPoolGet(g, a, path)
			if got.status != 200 {
				t.Fatalf("%s: %s", path, got.raw)
			}
			out = append(out, got.raw)
		}
		return out
	}
	before := reads(f)
	g := f.restart(nil)
	if after := reads(g); !slices.Equal(before, after) {
		t.Fatalf("replay differs\n%v\n%v", before, after)
	}
	f.ok(t, "a write after restart", costPoolRun(g, g.as(AdminLogin), costPoolOpen, "dc-3", costPoolOpenFields("1", costPoolVCenter("vc-3"))), string(costpool.Draft), "")
	again := reads(g)
	h := g.restart(nil)
	if after := reads(h); !slices.Equal(again, after) || !strings.Contains(costPoolGet(h, h.as(AdminLogin), "").raw, `"dc-3"`) {
		t.Fatalf("second replay differs")
	}
}

func TestCostPoolTamperedJournalDoesNotStart(t *testing.T) {
	f := setup(t, SeedSample).ready()
	costPoolApproved(t, f, "dc-1", "vc-1")
	f.s.Close()
	dir := filepath.Join(f.s.cfg.Data, costPoolJournalDir)
	entries, _ := os.ReadDir(dir)
	changed := false
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(data), "20001") {
			changed = os.WriteFile(path, []byte(strings.Replace(string(data), "20001", "20002", 1)), 0o600) == nil
		}
	}
	if !changed {
		t.Fatal("no journal record to tamper")
	}
	if _, err := f.restartWith(nil); err == nil {
		t.Fatal("a tampered journal started")
	}
}

func TestCostPoolAppendFailureStopsWritesAndReads(t *testing.T) {
	f := setup(t, SeedSample).ready()
	a1 := f.as(AdminLogin)
	f.s.fault = func(step string) bool { return step == "costpool-append" }
	f.code(t, "failed append", costPoolRun(f, a1, costPoolOpen, "dc-1", costPoolOpenFields("1", "")), 503, string(commands.DependencyUnavailable))
	f.s.fault = nil
	f.code(t, "a later write", costPoolRun(f, a1, costPoolOpen, "dc-2", costPoolOpenFields("1", "")), 503, string(commands.DependencyUnavailable))
	f.code(t, "a later read", costPoolGet(f, a1, ""), 503, string(commands.DependencyUnavailable))
}

func TestCostPoolWorkspacesAreIsolatedInReadsAndCommands(t *testing.T) {
	f := setup(t, SeedSample).ready()
	from, to := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	f.s.domain.Lock()
	r := f.s.costPools.registry
	_, errOpen := r.Open(costpool.Spec{WorkspaceID: costPoolOther, Pool: "foreign-pool", Version: 1, Currency: "USD", PeriodStart: from, PeriodEnd: to, Owner: "other-owner", Quantum: "1",
		Covers: []costpool.Cover{{Kind: costpool.VCenterSource, Source: "vc-1"}}}, "x")
	_, errSame := r.Open(costpool.Spec{WorkspaceID: costPoolOther, Pool: "dc-1", Version: 1, Currency: "USD", PeriodStart: from, PeriodEnd: to, Owner: "other-owner", Quantum: "1"}, "x")
	_, errAsset := r.RegisterAsset(costPoolOther, costpool.Record{ID: "foreign-asset", External: "ext-foreign", Pool: "foreign-pool", Kind: costpool.Server, Method: costpool.Depreciation,
		Currency: "USD", Cap: "10", Evidence: "e", Entries: []costpool.Entry{{From: from, To: to, Amount: "1"}}}, "x")
	f.s.domain.Unlock()
	if errOpen != nil || errSame != nil || errAsset != nil {
		t.Fatal(errOpen, errSame, errAsset)
	}
	a1, a2 := f.as(AdminLogin), f.as(Admin2Login)
	costPoolApproved(t, f, "dc-1", "vc-1")
	list := costPoolGet(f, a1, "")
	if list.status != 200 || len(list.body["pools"].([]any)) != 1 || strings.Contains(list.raw, "foreign") || strings.Contains(list.raw, "other-owner") || strings.Contains(list.raw, "USD") {
		t.Fatalf("list %s", list.raw)
	}
	own := costPoolGet(f, a1, "/dc-1")
	if own.status != 200 || strings.Contains(own.raw, "other-owner") || strings.Contains(own.raw, "foreign") {
		t.Fatalf("own detail %s", own.raw)
	}
	foreign, missing := costPoolGet(f, a1, "/foreign-pool"), costPoolGet(f, a1, "/no-such-pool")
	noVersion := costPoolGet(f, a1, "/dc-1?version=7")
	for name, got := range map[string]reply{"foreign": foreign, "missing version": noVersion} {
		if got.status != 404 || got.body["code"] != string(commands.UnsupportedCommand) || fmt.Sprint(got.body["fields"], got.body["next_action"]) != fmt.Sprint(missing.body["fields"], missing.body["next_action"]) ||
			strings.Contains(got.raw, "foreign-pool") {
			t.Fatalf("%s: %s", name, got.raw)
		}
	}
	for name, pair := range map[string][2]reply{
		"approve":       {costPoolRun(f, a2, costPoolApprove, "foreign-pool", costPoolApproval("1")), costPoolRun(f, a2, costPoolApprove, "no-such-pool", costPoolApproval("1"))},
		"withdraw":      {costPoolRun(f, a1, costPoolWithdraw, "foreign-pool", map[string]string{"version": "1", "reason": "operator"}), costPoolRun(f, a1, costPoolWithdraw, "no-such-pool", map[string]string{"version": "1", "reason": "operator"})},
		"asset approve": {costPoolRun(f, a2, costPoolAssetApprove, "foreign-asset", map[string]string{"revision": "1"}), costPoolRun(f, a2, costPoolAssetApprove, "no-such-asset", map[string]string{"revision": "1"})},
	} {
		if pair[0].status != 403 || pair[0].body["code"] != string(commands.PermissionDenied) || pair[0].body["code"] != pair[1].body["code"] || pair[0].status != pair[1].status {
			t.Fatalf("%s: %s / %s", name, pair[0].raw, pair[1].raw)
		}
	}
	borrowed := costPoolRun(f, a1, costPoolOpen, "dc-5", costPoolOpenFields("1", ""))
	f.ok(t, "open dc-5", borrowed, string(costpool.Draft), "")
	wantReasons(t, "another workspace's asset", costPoolRun(f, a1, costPoolAssetAdd, "dc-5", map[string]string{"version": "1", "asset": "foreign-asset"}), "rejected")
	f.s.domain.Lock()
	view, err := r.Version(costPoolOther, "foreign-pool", 1)
	f.s.domain.Unlock()
	if err != nil || view.State != costpool.Draft || view.Spec.Owner != "other-owner" {
		t.Fatalf("the other workspace changed: %+v %v", view, err)
	}
	f.setPassword(MemberLogin, pw)
	member := f.as(MemberLogin)
	f.code(t, "a member reads", costPoolGet(f, member, ""), 403, string(commands.PermissionDenied))
	f.code(t, "a member writes", costPoolRun(f, member, costPoolOpen, "dc-6", costPoolOpenFields("1", "")), 403, string(commands.PermissionDenied))
	f.code(t, "an unknown query", costPoolGet(f, a1, "?limit=5"), 422, string(commands.InvalidRequest))
}

func TestCostPoolListShowsAmountsOnlyWhenReadyAndTheCurrentApprovedVersion(t *testing.T) {
	f := setup(t, SeedSample).ready()
	a1 := f.as(AdminLogin)
	costPoolApproved(t, f, "dc-1", "vc-1")
	f.ok(t, "a superseding draft", costPoolRun(f, a1, costPoolOpen, "dc-1", map[string]string{"version": "2", "currency": "KRW", "period_start": costPoolFrom, "period_end": costPoolTo,
		"owner": "owner-1", "quantum": "1", "supersedes": "1", "covers": costPoolVCenter("vc-1")}), string(costpool.Draft), "")
	row := readObject(t, costPoolGet(f, a1, "").body["pools"].([]any)[0])
	current := readObject(t, row["current_approved"])
	if whole(row["latest"]) != 2 || row["calculation"] != costPoolNotReady || row["total"] != nil || row["idle"] != nil || row["unattributed"] != nil ||
		whole(current["version"]) != 1 || current["total"] != "120001" || current["idle"] != "24001" || current["unattributed"] != "12000" || current["period_start"] != costPoolFrom {
		t.Fatalf("superseding draft row %v", row)
	}
	f.ok(t, "withdraw the approved version", costPoolRun(f, a1, costPoolWithdraw, "dc-1", map[string]string{"version": "1", "reason": "entered_in_error"}), string(costpool.Withdrawn), "")
	f.ok(t, "withdraw the draft", costPoolRun(f, a1, costPoolWithdraw, "dc-1", map[string]string{"version": "2", "reason": "operator"}), string(costpool.Withdrawn), "")
	row = readObject(t, costPoolGet(f, a1, "").body["pools"].([]any)[0])
	if row["calculation"] != costPoolWithdrawnCal || row["total"] != nil || row["idle"] != nil || row["unattributed"] != nil || row["current_approved"] != nil {
		t.Fatalf("withdrawn row %v", row)
	}
	detail := readObject(t, readObject(t, costPoolGet(f, a1, "/dc-1?version=1").body["pool"])["version"])
	if readObject(t, detail["calculation"])["state"] != costPoolWithdrawnCal || readObject(t, detail["standing"])["result"] != costpool.NotCurrent {
		t.Fatalf("withdrawn detail %v", detail)
	}
}

func TestCostPoolNotReadyNamesAMissingPowerScope(t *testing.T) {
	f := setup(t, SeedSample).ready()
	a1 := f.as(AdminLogin)
	f.ok(t, "open", costPoolRun(f, a1, costPoolOpen, "dc-9", costPoolOpenFields("1", "")), string(costpool.Draft), "")
	power := `{"id":"pw-1","kind":"power","amount":"10","evidence":"bill-1","power":{"grade":"estimated","source":"meter-1","pue":"1.4","from":"` + costPoolFrom + `","to":"` + costPoolTo + `"}}`
	f.ok(t, "power", costPoolRun(f, a1, costPoolComponentPut, "dc-9", map[string]string{"version": "1", "component": power}), string(costpool.Draft), "")
	basis := `{"id":"b1","measure":"reserved_capacity","capacity":"1","targets":[{"id":"msp","bearer":"msp","weight":"1"}]}`
	f.ok(t, "basis", costPoolRun(f, a1, costPoolBasisSet, "dc-9", map[string]string{"version": "1", "basis": basis}), string(costpool.Draft), "")
	calc := readObject(t, readObject(t, readObject(t, costPoolGet(f, a1, "/dc-9").body["pool"])["version"])["calculation"])
	if fmt.Sprint(calc["reasons"]) != "[power_scope_missing]" || readObject(t, calc["blockers"])["power_scope_missing"] != true {
		t.Fatalf("calculation %v", calc)
	}
	wantReasons(t, "approve without covers", costPoolRun(f, f.as(Admin2Login), costPoolApprove, "dc-9", costPoolApproval("1")), "power_scope_missing")
}

func TestCostPoolDraftsAndPendingAssetsAreCountedAsProposals(t *testing.T) {
	f := setup(t, SeedSample).ready()
	costPoolDraft(t, f, "dc-1", "vc-1")
	fields := map[string]string{"external": "ext-srv-9", "pool": "dc-1", "kind": "server", "method": "depreciation", "currency": "KRW", "cap": "10", "evidence": "invoice-9",
		"entries": `[{"from":"` + costPoolFrom + `","to":"` + costPoolTo + `","amount":"1"}]`}
	f.ok(t, "a pending asset by the second admin", costPoolRun(f, f.as(Admin2Login), costPoolAssetRegister, "srv-9", fields), string(costpool.Pending), "")
	f.s.domain.Lock()
	drafts, errDrafts := costPoolDraftTally(f.s)
	assets, errAssets := costPoolAssetTally(f.s)
	f.s.domain.Unlock()
	if errDrafts != nil || errAssets != nil || fmt.Sprint(drafts) != "map["+SampleAdmin+":1]" || fmt.Sprint(assets) != "map["+SampleAdmin2+":1]" {
		t.Fatalf("drafts %v %v, assets %v %v", drafts, errDrafts, assets, errAssets)
	}
	f.ok(t, "approve the draft", costPoolRun(f, f.as(Admin2Login), costPoolApprove, "dc-1", costPoolApproval("1")), string(costpool.ApprovalRecorded), "")
	f.s.fault = func(step string) bool { return step == "costpool-impact" }
	f.s.domain.Lock()
	drafts, errDrafts = costPoolDraftTally(f.s)
	f.s.fault = nil
	after, errAfter := costPoolDraftTally(f.s)
	f.s.domain.Unlock()
	if errDrafts == nil || errAfter != nil || len(after) != 0 {
		t.Fatalf("after approval %v %v %v", drafts, after, errAfter)
	}
}
