package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/energyuse"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

const vmReads = "/api/v1/vmhistory/"

func (f world) vmGet(a actor, path string) reply {
	f.t.Helper()
	return f.do(http.MethodGet, vmReads+path, "", func(r *http.Request) {
		r.AddCookie(a.cookie)
		r.Header.Set(csrfHeader, a.csrf)
	})
}

func vmReadPathsOf(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile("boundary.go")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, m := range regexp.MustCompile(`"GET /api/v1(/vmhistory/[^"]+)"`).FindAllStringSubmatch(string(data), -1) {
		out = append(out, m[1])
	}
	sort.Strings(out)
	return out
}

func vmConcrete(template string) string {
	path := strings.NewReplacer("{source}", "vc-1", "{id}", "h").Replace(strings.TrimPrefix(template, "/vmhistory/"))
	switch {
	case strings.HasSuffix(path, "/usage"):
		return path + "?from=" + vmCreated.Format(time.RFC3339) + "&to=" + vmCreated.Add(24*time.Hour).Format(time.RFC3339)
	case strings.HasSuffix(path, "/attribution"):
		return path + "?from=" + vmDayText(0) + "&to=" + vmDayText(1)
	case strings.HasSuffix(path, "/draft"):
		return path + "?organization=org-1&from=" + vmCreated.Format(time.RFC3339) + "&to=" + vmCreated.Add(24*time.Hour).Format(time.RFC3339)
	}
	return path
}

func vmSealWorld(t *testing.T) (world, *vmhistory.Registry) {
	t.Helper()
	f, r := vmBilledHost(t)
	f.setPassword(MemberLogin, pw)
	a := f.as(AdminLogin)
	source := vmSourceTarget + "vc-1"
	for n := range 2 {
		ok(t, "a record", f.run(a, vmc("attribution_record"), source, map[string]string{"record": fmt.Sprintf("att-%d", n), "host": "h", "day": vmDayText(n)}))
	}
	ok(t, "the seal", f.run(a, vmc("statement_seal"), source, vmSealFields(t, f, "st-1", vmCreated, vmCreated.Add(48*time.Hour))))
	return f, r
}

func TestEveryVMHistoryReadIsDocumentedAndAdmitsOnlyTheVMRights(t *testing.T) {
	f, _ := vmSealWorld(t)
	a, c, m := f.as(AdminLogin), f.as(Admin3Login), f.as(MemberLogin)
	paths := vmReadPathsOf(t)
	documented := vmReadPaths()
	if len(paths) != 15 || len(documented) != len(paths) {
		t.Fatalf("routes %v documented %d", paths, len(documented))
	}
	reads := map[string]any{}
	doc, err := f.s.Document()
	f.must(err)
	f.must(json.Unmarshal(doc, &reads))
	listed := reads["x-reads"].(map[string]any)
	for _, path := range paths {
		entry, found := documented[path].(map[string]any)
		if !found || listed[path] == nil {
			t.Errorf("%s is not in x-reads", path)
			continue
		}
		get := entry["get"].(map[string]any)
		if fmt.Sprint(get["x-admission"]) != "[approve_vm_history_changes record_vm_billing]" || get["x-tenant"] == "" {
			t.Errorf("%s admission %v", path, get["x-admission"])
		}
		concrete := vmConcrete(path)
		if got := f.vmGet(a, concrete); got.status != http.StatusOK || got.body["server_revision"] == nil {
			t.Errorf("%s: %d %s", concrete, got.status, got.raw)
		}
		f.code(t, path+" without the right", f.vmGet(c, concrete), http.StatusForbidden, string(commands.PermissionDenied))
		f.code(t, path+" by a member", f.vmGet(m, concrete), http.StatusForbidden, string(commands.PermissionDenied))
		f.code(t, path+" without a session", f.do(http.MethodGet, vmReads+concrete, "", nil), http.StatusUnauthorized, string(commands.Unauthenticated))
		f.code(t, path+" without the CSRF header", f.do(http.MethodGet, vmReads+concrete, "", func(r *http.Request) { r.AddCookie(a.cookie) }), http.StatusForbidden, CodeCSRF)
		joined := "?"
		if strings.Contains(concrete, "?") {
			joined = "&"
		}
		f.code(t, path+" with an unknown parameter", f.vmGet(a, concrete+joined+"workspace=other-ws"), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	}
	f.workspaceAfterAccess = "other-ws"
	for _, path := range []string{"profile", "capacity"} {
		f.code(t, path+" outside the installation workspace", f.vmGet(a, path), http.StatusForbidden, string(commands.PermissionDenied))
	}
}

func TestVMHistoryReadsTreatAnotherWorkspacesIDsAsMissing(t *testing.T) {
	f, r := vmSealWorld(t)
	a := f.as(AdminLogin)
	f.must(r.Admit("other-ws"))
	f.must(r.PutAsset("other-ws", "vc-2", vmhistory.Asset{ID: "h", Kind: vmhistory.Host, Created: vmCreated, Revision: 1, Origins: vmFed}))
	for _, path := range []string{"sources/vc-2/assets", "sources/vc-2/assets/h", "sources/vc-1/assets/nope", "sources/vc-2/checkpoints", "sources/vc-2/statements",
		vmConcrete("/vmhistory/sources/vc-2/assets/{id}/usage"), "sources/vc-2/assets/h/aggregates", "sources/vc-2/proposals", vmConcrete("/vmhistory/sources/vc-2/hosts/{id}/attribution")} {
		f.code(t, path, f.vmGet(a, path), http.StatusNotFound, string(commands.UnsupportedCommand))
	}
	sources := f.vmGet(a, "sources").body["sources"].([]any)
	if len(sources) != 1 || sources[0].(map[string]any)["name"] != "vc-1" || fmt.Sprint(sources[0].(map[string]any)["statements"]) != "1" {
		t.Fatalf("the sources of the session's workspace %v", sources)
	}
	f.code(t, "a VM's attribution", f.vmGet(a, vmConcrete("/vmhistory/sources/vc-1/hosts/vm/attribution")), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	f.code(t, "a 32-day attribution", f.vmGet(a, "sources/vc-1/hosts/h/attribution?from="+vmDayText(0)+"&to="+vmDayText(31)), http.StatusUnprocessableEntity,
		string(commands.InvalidRequest))
	if got := f.vmGet(a, "sources/vc-1/hosts/h/attribution?from="+vmDayText(0)+"&to="+vmDayText(30)); got.status != http.StatusOK || len(got.body["days"].([]any)) != 31 {
		t.Fatalf("31 days %d %.300s", got.status, got.raw)
	}
	f.code(t, "a usage window without its end", f.vmGet(a, "sources/vc-1/assets/h/usage?from="+vmCreated.Format(time.RFC3339)), http.StatusUnprocessableEntity,
		string(commands.InvalidRequest))
}

func TestVMHistoryReadPagesTakeOneToAHundred(t *testing.T) {
	f, _ := vmSealWorld(t)
	a := f.as(AdminLogin)
	for _, path := range []string{"sources/vc-1/assets", "sources/vc-1/assets/h", "sources/vc-1/assets/h/aggregates", "sources/vc-1/proposals", "sources/vc-1/statements", "uses"} {
		for limit, status := range map[string]int{"0": http.StatusUnprocessableEntity, "100": http.StatusOK, "101": http.StatusUnprocessableEntity, "x": http.StatusUnprocessableEntity} {
			if got := f.vmGet(a, path+"?limit="+limit); got.status != status {
				t.Errorf("%s limit %s: %d %s", path, limit, got.status, got.raw)
			}
		}
	}
	page := f.vmGet(a, "sources/vc-1/assets?limit=1")
	if items := page.body["assets"].([]any); len(items) != 1 || items[0].(map[string]any)["id"] != "h" || page.body["more"] != true {
		t.Fatalf("the first page %s", page.raw)
	}
	next := f.vmGet(a, "sources/vc-1/assets?limit=1&after=h")
	if items := next.body["assets"].([]any); len(items) != 1 || items[0].(map[string]any)["id"] != "vm" || next.body["more"] != false {
		t.Fatalf("the next page %s", next.raw)
	}
	asset := f.vmGet(a, "sources/vc-1/assets/vm?limit=1")
	spans := asset.body["spans"].(map[string]any)["items"].([]any)
	placements := asset.body["placements"].(map[string]any)["items"].([]any)
	if len(spans) != 1 || spans[0].(map[string]any)["cpus"] != "2" || len(placements) != 1 || placements[0].(map[string]any)["host"] != "h" ||
		len(asset.body["asset"].(map[string]any)["origins"].([]any)) != 1 || asset.body["asset"].(map[string]any)["deleted"] != "" {
		t.Fatalf("the asset %s", asset.raw)
	}
	aggregates := f.vmGet(a, "sources/vc-1/assets/h/aggregates?limit=1&after=1")
	if fmt.Sprint(aggregates.body["total"]) != "2" || len(aggregates.body["aggregates"].([]any)) != 1 {
		t.Fatalf("aggregates %s", aggregates.raw)
	}
}

func TestAStoppedVMHistoryRegistryAnswers503AfterTheRightCheck(t *testing.T) {
	f, r := vmSealWorld(t)
	a, m := f.as(AdminLogin), f.as(MemberLogin)
	f.must(f.s.vmHistory.journal.Close())
	if _, err := r.Propose(SampleWorkspace, "vc-1", vmhistory.Proposal{ID: "x", Kind: vmhistory.ProposeHostScope, Scope: &vmhistory.HostScope{ID: "x", Host: "h",
		Scope: vmhistory.ScopeNone, From: vmCreated.Add(72 * time.Hour), To: vmCreated.Add(73 * time.Hour)}}, "alice"); err == nil || !r.Failed() {
		t.Fatalf("the registry did not stop: %v", err)
	}
	for _, path := range vmReadPathsOf(t) {
		concrete := vmConcrete(path)
		f.code(t, path, f.vmGet(a, concrete), http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
		f.code(t, path+" by a member", f.vmGet(m, concrete), http.StatusForbidden, string(commands.PermissionDenied))
	}
	f.s.vmHistory.journal = nil
	f.s.vmHistory = nil
}

func TestTheBillingCommandsRecordTakeAndReleaseUnderTheBillingRight(t *testing.T) {
	f, r := vmBilledHost(t)
	a, b, c := f.as(AdminLogin), f.as(Admin2Login), f.as(Admin3Login)
	source := vmSourceTarget + "vc-1"
	record := func(id string, day int) map[string]string {
		return map[string]string{"record": id, "host": "h", "day": vmDayText(day)}
	}
	f.code(t, "a record without the billing right", f.run(c, vmc("attribution_record"), source, record("att-0", 0)), http.StatusForbidden, string(commands.PermissionDenied))
	f.code(t, "another workspace's source", f.run(a, vmc("attribution_record"), vmSourceTarget+"vc-2", record("att-0", 0)), http.StatusForbidden, string(commands.PermissionDenied))
	first := ok(t, "a record", f.run(a, vmc("attribution_record"), source, record("att-0", 0)))
	if first["state"] != vmRecordedState || first["use"] != "use-1" || first["use_expected"] != "true" || first["energy"] != "288000000000" {
		t.Fatalf("the record %+v", first)
	}
	if again := ok(t, "an identical record", f.run(a, vmc("attribution_record"), source, record("att-0", 0))); again["use"] != "use-1" || again["digest"] != first["digest"] {
		t.Fatalf("a repeat %+v", again)
	}
	f.s.energyUse.ledger.Wire(energyuse.Ports{HawkEye: vmHostScopes{registry: r}})
	pending := ok(t, "a record whose use is refused", f.run(a, vmc("attribution_record"), source, record("att-1", 1)))
	if pending["state"] != vmUsePending || pending["use_refused"] != string(commands.DependencyUnavailable) || pending["use"] != nil {
		t.Fatalf("the pending record %+v", pending)
	}
	if views, _ := r.AttributionRecords(SampleWorkspace, "vc-1", "h"); len(views) != 2 {
		t.Fatalf("the record is kept although its use waits: %+v", views)
	}
	seal := vmSealFields(t, f, "st-1", vmCreated, vmCreated.Add(48*time.Hour))
	got := f.run(a, vmc("statement_seal"), source, seal)
	if got.status != http.StatusServiceUnavailable || got.body["code"] != string(commands.DependencyUnavailable) || got.body["retry"] != true {
		t.Fatalf("a seal over a pending use %s", got.raw)
	}
	uses := f.vmGet(a, "uses")
	if fmt.Sprint(uses.body["unreconciled_total"]) != "1" || fmt.Sprint(uses.body["total"]) != "1" {
		t.Fatalf("the uses read %s", uses.raw)
	}
	vmWireCoverage(f.s, r)
	take := map[string]string{"record": "att-1", "digest": "x"}
	f.code(t, "a take naming another digest", f.run(a, vmc("energy_take"), source, take), http.StatusConflict, string(commands.EvidenceStale))
	f.code(t, "a take of an unknown record", f.run(a, vmc("energy_take"), source, map[string]string{"record": "att-9", "digest": "x"}), http.StatusUnprocessableEntity,
		string(commands.InvalidStage))
	take["digest"] = pending["digest"].(string)
	f.code(t, "a take without the billing right", f.run(c, vmc("energy_take"), source, take), http.StatusForbidden, string(commands.PermissionDenied))
	taken := ok(t, "the take", f.run(a, vmc("energy_take"), source, take))
	if taken["state"] != vmTakenState || taken["use"] != "use-2" || taken["record"] != "att-1" || taken["microjoules"] != "288000000000" {
		t.Fatalf("the take %+v", taken)
	}
	f.code(t, "a release without the billing right", f.run(c, vmc("energy_release"), source, map[string]string{"use": "use-2"}), http.StatusForbidden,
		string(commands.PermissionDenied))
	f.code(t, "a release of an unknown use", f.run(a, vmc("energy_release"), source, map[string]string{"use": "use-9"}), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	f.s.domain.Lock()
	_, err := f.s.vmEnergyReleaseCommand(commands.Context{Workspace: SampleWorkspace, User: SampleAdmin, Fields: map[string]string{"use": "use-2"}}, "vc-3")
	f.s.domain.Unlock()
	if failure, refused := err.(*commands.Failure); !refused || failure.Code != commands.InvalidStage {
		t.Fatalf("a release through another source: %v", err)
	}
	released := ok(t, "a release before any seal", f.run(a, vmc("energy_release"), source, map[string]string{"use": "use-2"}))
	if released["state"] != vmReleasedState || released["record"] != "att-1" {
		t.Fatalf("the release %+v", released)
	}
	take["digest"] = pending["digest"].(string)
	ok(t, "a take again", f.run(b, vmc("energy_take"), source, take))
	ok(t, "the seal", f.run(a, vmc("statement_seal"), source, vmSealFields(t, f, "st-1", vmCreated, vmCreated.Add(48*time.Hour))))
	f.code(t, "the release of a cited use", f.run(a, vmc("energy_release"), source, map[string]string{"use": "use-1"}), http.StatusUnprocessableEntity,
		string(commands.InvalidStage))
	statements := f.vmGet(a, "sources/vc-1/statements?organization=org-1")
	rows := statements.body["statements"].([]any)
	if len(rows) != 1 {
		t.Fatalf("statements %s", statements.raw)
	}
	line := rows[0].(map[string]any)["line"].(map[string]any)
	if line["sku"] != vmEnergySKU || line["remainder_microjoules"] == nil || fmt.Sprint(rows[0].(map[string]any)["exclusions_withheld"]) != "0" {
		t.Fatalf("the statement line %s", statements.raw)
	}
	if none := f.vmGet(a, "sources/vc-1/statements?organization=org-2").body["statements"].([]any); len(none) != 0 {
		t.Fatalf("another organisation's statements %v", none)
	}
	uses = f.vmGet(a, "uses")
	if fmt.Sprint(uses.body["unreconciled_total"]) != "0" || fmt.Sprint(uses.body["total"]) != "3" {
		t.Fatalf("the uses read after the take %s", uses.raw)
	}
	capacity := f.vmGet(a, "capacity").body["capacity"].(map[string]any)
	energy := capacity["energy_use"].(map[string]any)
	if fmt.Sprint(energy["active_uses"]) != "2" || fmt.Sprint(energy["released_uses"]) != "1" || fmt.Sprint(energy["uses_per_workspace"]) != "100000" || energy["journal_measured"] != true ||
		capacity["journal_measured"] != true || capacity["alert"] == "" {
		t.Fatalf("the capacity read %v", capacity)
	}
}

func TestAStatementReadShowsOnlyTheExclusionsOfTheOrganisationsHosts(t *testing.T) {
	day := 24 * time.Hour
	view := vmhistory.StatementView{ID: "st-1", Source: "vc-1", Statement: vmhistory.Statement{Organization: "org-1", From: vmCreated, To: vmCreated.Add(2 * day), Microjoules: "3600001",
		Citations: []vmhistory.Citation{{Host: "h", Day: vmDayText(0), Record: "att-0", Revision: 1, Microjoules: "3600001"}},
		Excluded: []vmhistory.Exclusion{{Host: "h", Day: vmDayText(1), Reasons: []string{"use_pending"}}, {Host: "h2", Day: vmDayText(0), Reasons: []string{"host_incomplete"}},
			{Host: "h3", Day: vmDayText(0), Reasons: []string{"attribution_unrecorded"}}}}}
	body := vmStatementBody(view, map[string]bool{"h": true, "h3": true})
	excluded := body["statement"].(map[string]any)["excluded"].([]any)
	line := body["line"].(map[string]any)
	if len(excluded) != 2 || excluded[0].(map[string]any)["host"] != "h" || excluded[1].(map[string]any)["host"] != "h3" || body["exclusions_withheld"] != 1 ||
		line["quantity"] != "0.000001" || line["remainder_microjoules"] != "1" || body["digest"] != nil || strings.Contains(fmt.Sprint(body), "h2") {
		t.Fatalf("%v", body)
	}
}

func TestAReaderOutsideTheInstallationMustNameTheOrganisationOfTheStatements(t *testing.T) {
	f, _ := vmSealWorld(t)
	a := f.as(AdminLogin)
	if got := f.vmGet(a, "sources/vc-1/statements"); got.status != http.StatusOK || len(got.body["statements"].([]any)) != 1 {
		t.Fatalf("an installation reader lists every organisation: %d %.300s", got.status, got.raw)
	}
	f.workspaceAfterAccess = "other-ws"
	f.code(t, "no organisation", f.vmGet(a, "sources/vc-1/statements"), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	f.code(t, "an empty organisation", f.vmGet(a, "sources/vc-1/statements?organization="), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	for organization, want := range map[string]int{"org-1": 1, "org-2": 0} {
		got := f.vmGet(a, "sources/vc-1/statements?organization="+organization)
		if got.status != http.StatusOK || len(got.body["statements"].([]any)) != want || fmt.Sprint(got.body["total"]) != fmt.Sprint(want) {
			t.Fatalf("%s: %d %.300s", organization, got.status, got.raw)
		}
	}
}

func TestVMSnakeNamesFollowTheGoFields(t *testing.T) {
	for name, want := range map[string]string{"ID": "id", "InstanceUUID": "instance_uuid", "CPUs": "cpus", "CPU": "cpu", "NotStatedSeconds": "not_stated_seconds",
		"WindowStart": "window_start", "UseExpected": "use_expected", "boundary_rule": "boundary_rule", "MaxGap": "max_gap"} {
		if got := vmSnake(name); got != want {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestABulkRevocationReportsTheVMHistoryProposalsItCouldNotClose(t *testing.T) {
	f := setupWith(t, func(c *Config) {})
	r := vmHostFacts(t, f, "off")
	vmWireAll(f.s, r, vmOrganisations{orgs: f.s.orgs})
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	ok(t, "their scope", f.run(second, vmc("host_scope_propose"), vmSourceTarget+"vc-1", vmScopeFields("sp-1", "sc-1", vmCreated, vmCreated.Add(time.Hour))))
	id, digest := f.prepared(t, root, "suspend_membership", SampleAdmin2)
	f.must(f.s.vmHistory.journal.Close())
	if _, err := r.Propose(SampleWorkspace, "vc-1", vmhistory.Proposal{ID: "x", Kind: vmhistory.ProposeHostScope, Scope: &vmhistory.HostScope{ID: "x", Host: "h",
		Scope: vmhistory.ScopeNone, From: vmCreated.Add(2 * time.Hour), To: vmCreated.Add(3 * time.Hour)}}, "alice"); err == nil || !r.Failed() {
		t.Fatalf("the registry did not stop: %v", err)
	}
	got := f.execute(root, id, digest)
	if got.status != http.StatusAccepted || field(got, "vm_history_closed") != "0" || field(got, "vm_history_close_failed") != "1" {
		t.Fatalf("execute %s", got.raw)
	}
	vmBulkRowCounts(t, f, root, id, 0, 1)
	f.s.vmHistory.journal = nil
	f.s.vmHistory = nil
}

func TestEnergyUseLimitsAreSettings(t *testing.T) {
	if len(EnergyUseSettingList()) != 2 {
		t.Fatal(len(EnergyUseSettingList()))
	}
	for _, setting := range EnergyUseSettingList() {
		for _, value := range []int{setting.Min, setting.Max} {
			access := DefaultAccessSettings()
			setting.Set(&access, value)
			if err := access.validate(); err != nil {
				t.Errorf("%s %d: %v", setting.Name, value, err)
			}
		}
		for _, value := range []int{setting.Min - 1, setting.Max + 1} {
			access := DefaultAccessSettings()
			setting.Set(&access, value)
			if err := access.validate(); err == nil || !strings.HasSuffix(err.Error(), setting.Name) {
				t.Errorf("%s %d: %v", setting.Name, value, err)
			}
		}
	}
	access := DefaultAccessSettings()
	for _, setting := range EnergyUseSettingList() {
		setting.Set(&access, 0)
	}
	filled := access.withDefaults()
	if got := filled.energyUseSettings(); got.Limits.Uses != 100000 || got.JournalBytes != 256*mib || got.Limits.Workspaces != filled.VMWorkspaces {
		t.Fatalf("%+v", got)
	}
}
