package server

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type vmOrgsIn map[string][]string

func (v vmOrgsIn) Known(workspace, organization string) vmhistory.OrgAnswer {
	for _, known := range v[workspace] {
		if known == organization {
			return vmhistory.OrgKnown
		}
	}
	return vmhistory.OrgNotFound
}

type vmStillRunning struct{}

func (vmStillRunning) Standing(_, _ string) vmhistory.Standing { return vmhistory.Running }

func vmPeriodQuery(organization string, from, to time.Time) string {
	return "?organization=" + organization + "&from=" + from.Format(time.RFC3339) + "&to=" + to.Format(time.RFC3339)
}

func vmQuantityWorld(t *testing.T) (world, *vmhistory.Registry) {
	t.Helper()
	f, r := vmBilledHost(t)
	f.setPassword(MemberLogin, pw)
	f.must(r.Admit("other-ws"))
	f.must(r.PutAsset("other-ws", "vc-2", vmhistory.Asset{ID: "h", Kind: vmhistory.Host, Created: vmCreated, Revision: 1, Origins: vmFed}))
	vmWireAll(f.s, r, vmOrgsIn{SampleWorkspace: {"org-1", "org-2"}, "other-ws": {"org-x"}})
	return f, r
}

func vmQuantityFields(t *testing.T, f world, a actor, statement, organization string, from, to time.Time) map[string]string {
	t.Helper()
	got := f.vmGet(a, "sources/vc-1/quantity-statements/draft"+vmPeriodQuery(organization, from, to))
	if got.status != http.StatusOK {
		t.Fatalf("the quantity draft: %d %s", got.status, got.raw)
	}
	return map[string]string{"statement": statement, "organization": organization, "from": from.Format(time.RFC3339), "to": to.Format(time.RFC3339), "digest": got.body["digest"].(string)}
}

func TestTheQuantitySealAcceptsTheDigestTheDraftReadShows(t *testing.T) {
	f, r := vmQuantityWorld(t)
	a, b, c := f.as(AdminLogin), f.as(Admin2Login), f.as(Admin3Login)
	source := vmSourceTarget + "vc-1"
	day := 24 * time.Hour
	both := vmQuantityFields(t, f, a, "q-1", "org-1", vmCreated, vmCreated.Add(2*day))
	draft := f.vmGet(a, "sources/vc-1/quantity-statements/draft"+vmPeriodQuery("org-1", vmCreated, vmCreated.Add(2*day)))
	lines := draft.body["lines"].([]any)
	if len(lines) != 3 || lines[0].(map[string]any)["sku"] != "vm.vcpu_hour" || lines[0].(map[string]any)["quantity"] != "96" || lines[0].(map[string]any)["id"] != nil {
		t.Fatalf("the draft lines %s", draft.raw)
	}
	f.code(t, "an administrator without the billing right", f.run(c, vmc("quantity_seal"), source, both), http.StatusForbidden, string(commands.PermissionDenied))
	stale := map[string]string{}
	for k, v := range both {
		stale[k] = v
	}
	stale["digest"] = "x"
	f.code(t, "a digest of another draft", f.run(a, vmc("quantity_seal"), source, stale), http.StatusConflict, string(commands.EvidenceStale))
	f.code(t, "a period of no whole days", f.run(a, vmc("quantity_seal"), source, map[string]string{"statement": "q-1", "organization": "org-1",
		"from": vmCreated.Add(time.Hour).Format(time.RFC3339), "to": vmCreated.Add(day).Format(time.RFC3339), "digest": "x"}), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	sealed := ok(t, "the seal", f.run(a, vmc("quantity_seal"), source, both))
	cpu := fmt.Sprint(2 * 2 * 86400)
	if sealed["state"] != vmSealed || sealed["statement"] != "q-1" || sealed["organization"] != "org-1" || sealed["cpu_seconds"] != cpu || sealed["citations"] != "1" ||
		sealed["exclusions"] != "0" || sealed["digest"] != both["digest"] || sealed["memory_byte_seconds"] == "0" || sealed["disk_byte_seconds"] == "0" {
		t.Fatalf("the seal %+v", sealed)
	}
	f.code(t, "the same statement by the second seeded administrator", f.run(b, vmc("quantity_seal"), source, both), http.StatusConflict, string(commands.RevisionConflict))
	if views, err := r.QuantityStatements(SampleWorkspace, "vc-1"); err != nil || len(views) != 1 || views[0].Actor != SampleAdmin {
		t.Fatalf("the sealed statements %+v %v", views, err)
	}
	first := vmQuantityFields(t, f, a, "q-1", "org-1", vmCreated, vmCreated.Add(day))
	f.code(t, "the same id for another period", f.run(a, vmc("quantity_seal"), source, first), http.StatusConflict, string(commands.RevisionConflict))
	first["statement"] = "q-2"
	f.code(t, "a claimed day again", f.run(a, vmc("quantity_seal"), source, first), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	other := vmQuantityFields(t, f, a, "q-3", "org-2", vmCreated, vmCreated.Add(2*day))
	if done := ok(t, "an organisation without VMs seals zero totals", f.run(b, vmc("quantity_seal"), source, other)); done["cpu_seconds"] != "0" || done["citations"] != "0" {
		t.Fatalf("%+v", done)
	}
}

func TestTheRepeatOfAQuantitySealIsIdenticalOnlyForItsActor(t *testing.T) {
	f, _ := vmQuantityWorld(t)
	a, b := f.as(AdminLogin), f.as(Admin2Login)
	source := vmSourceTarget + "vc-1"
	fields := vmQuantityFields(t, f, a, "q-1", "org-1", vmCreated, vmCreated.Add(24*time.Hour))
	first := ok(t, "the seal", f.run(a, vmc("quantity_seal"), source, fields))
	if again := ok(t, "the identical repeat", f.run(a, vmc("quantity_seal"), source, fields)); again["digest"] != first["digest"] || again["statement"] != "q-1" {
		t.Fatalf("%+v", again)
	}
	f.code(t, "the same statement by another actor", f.run(b, vmc("quantity_seal"), source, fields), http.StatusConflict, string(commands.RevisionConflict))
}

func TestTheEnergyDraftReadShowsTheDigestItsSealAcceptsAndQuantityIdsAreHeld(t *testing.T) {
	f, _ := vmQuantityWorld(t)
	vmWireCoverage(f.s, f.s.vmHistory.registry)
	a := f.as(AdminLogin)
	source := vmSourceTarget + "vc-1"
	day := 24 * time.Hour
	for n := range 2 {
		ok(t, "a record", f.run(a, vmc("attribution_record"), source, map[string]string{"record": fmt.Sprintf("att-%d", n), "host": "h", "day": vmDayText(n)}))
	}
	ok(t, "the quantity seal", f.run(a, vmc("quantity_seal"), source, vmQuantityFields(t, f, a, "q-1", "org-1", vmCreated, vmCreated.Add(day))))
	got := f.vmGet(a, "sources/vc-1/statements/draft"+vmPeriodQuery("org-1", vmCreated, vmCreated.Add(2*day)))
	if got.status != http.StatusOK || got.body["line"].(map[string]any)["sku"] != vmEnergySKU {
		t.Fatalf("the energy draft %d %s", got.status, got.raw)
	}
	seal := map[string]string{"organization": "org-1", "from": vmCreated.Format(time.RFC3339), "to": vmCreated.Add(2 * day).Format(time.RFC3339), "digest": got.body["digest"].(string)}
	for _, id := range []string{"q-1", "q-1.vcpu", "q-1.memory", "q-1.disk"} {
		seal["statement"] = id
		f.code(t, "an energy id held by a quantity statement: "+id, f.run(a, vmc("statement_seal"), source, seal), http.StatusConflict, string(commands.RevisionConflict))
	}
	seal["statement"] = "st-1"
	sealed := ok(t, "the energy seal with the read's digest", f.run(a, vmc("statement_seal"), source, seal))
	if sealed["digest"] != got.body["digest"] || sealed["citations"] != "2" {
		t.Fatalf("%+v", sealed)
	}
	quantity := vmQuantityFields(t, f, a, "st-1.memory", "org-1", vmCreated.Add(day), vmCreated.Add(2*day))
	f.code(t, "a quantity id whose line is an energy id", f.run(a, vmc("quantity_seal"), source, alterFields(quantity, "statement", "st-1")), http.StatusConflict,
		string(commands.RevisionConflict))
	ok(t, "another quantity id", f.run(a, vmc("quantity_seal"), source, quantity))
}

func alterFields(fields map[string]string, name, value string) map[string]string {
	out := map[string]string{}
	for k, v := range fields {
		out[k] = v
	}
	out[name] = value
	return out
}

func TestAnotherWorkspacesSourceOrOrganisationLooksExactlyMissing(t *testing.T) {
	f, _ := vmQuantityWorld(t)
	a := f.as(AdminLogin)
	day := 24 * time.Hour
	fields := vmQuantityFields(t, f, a, "q-1", "org-1", vmCreated, vmCreated.Add(day))
	theirs := f.run(a, vmc("quantity_seal"), vmSourceTarget+"vc-2", fields)
	missing := f.run(a, vmc("quantity_seal"), vmSourceTarget+"vc-9", fields)
	f.code(t, "another workspace's source", theirs, http.StatusForbidden, string(commands.PermissionDenied))
	f.code(t, "a missing source", missing, http.StatusForbidden, string(commands.PermissionDenied))
	foreign := f.run(a, vmc("quantity_seal"), vmSourceTarget+"vc-1", alterFields(fields, "organization", "org-x"))
	unknown := f.run(a, vmc("quantity_seal"), vmSourceTarget+"vc-1", alterFields(fields, "organization", "org-none"))
	f.code(t, "another workspace's organisation", foreign, http.StatusUnprocessableEntity, string(commands.InvalidStage))
	f.code(t, "an unknown organisation", unknown, http.StatusUnprocessableEntity, string(commands.InvalidStage))
	if fmt.Sprint(foreign.body["fields"], foreign.body["next_action"], foreign.body["retry"]) != fmt.Sprint(unknown.body["fields"], unknown.body["next_action"], unknown.body["retry"]) {
		t.Fatalf("the refusals differ: %s %s", foreign.raw, unknown.raw)
	}
	period := vmPeriodQuery("org-1", vmCreated, vmCreated.Add(day))
	for _, path := range []string{"sources/vc-2/quantity-statements?organization=org-1", "sources/vc-2/quantity-statements/draft" + period, "sources/vc-2/statements/draft" + period,
		"sources/vc-9/quantity-statements/draft" + period, "sources/vc-1/quantity-statements/draft" + vmPeriodQuery("org-x", vmCreated, vmCreated.Add(day)),
		"sources/vc-1/quantity-statements/draft" + vmPeriodQuery("org-none", vmCreated, vmCreated.Add(day))} {
		f.code(t, path, f.vmGet(a, path), http.StatusNotFound, string(commands.UnsupportedCommand))
	}
}

func TestQuantityReadsPageRequireTheOrganisationOutsideTheInstallationAndMarkSupersededCitations(t *testing.T) {
	f, _ := vmQuantityWorld(t)
	a := f.as(AdminLogin)
	day := 24 * time.Hour
	source := vmSourceTarget + "vc-1"
	ok(t, "the first seal", f.run(a, vmc("quantity_seal"), source, vmQuantityFields(t, f, a, "q-1", "org-1", vmCreated, vmCreated.Add(day))))
	ok(t, "the second seal", f.run(a, vmc("quantity_seal"), source, vmQuantityFields(t, f, a, "q-2", "org-2", vmCreated, vmCreated.Add(day))))
	for limit, status := range map[string]int{"0": http.StatusUnprocessableEntity, "100": http.StatusOK, "101": http.StatusUnprocessableEntity, "1": http.StatusOK} {
		got := f.vmGet(a, "sources/vc-1/quantity-statements?limit="+limit)
		if got.status != status {
			t.Errorf("limit %s: %d %s", limit, got.status, got.raw)
		}
	}
	page := f.vmGet(a, "sources/vc-1/quantity-statements?limit=1&after=1")
	rows := page.body["statements"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["id"] != "q-2" || fmt.Sprint(page.body["total"]) != "2" {
		t.Fatalf("the second page %s", page.raw)
	}
	listed := f.vmGet(a, "sources/vc-1/quantity-statements?organization=org-1").body["statements"].([]any)
	row := listed[0].(map[string]any)
	cited := row["statement"].(map[string]any)["citations"].([]any)[0].(map[string]any)
	lines := row["lines"].([]any)
	if len(listed) != 1 || cited["superseded"] != false || len(lines) != 3 || lines[2].(map[string]any)["id"] != "q-1.disk" || lines[0].(map[string]any)["class"] != "other" ||
		row["digest"] == nil || lines[1].(map[string]any)["remainder"] == nil {
		t.Fatalf("the statement row %v", row)
	}
	body := vmQuantityBody(vmhistory.QuantityStatementView{ID: "q-9", Statement: vmhistory.QuantityStatement{Organization: "org-1", Quantum: vmhistory.QuantityQuantum, CPUSeconds: "1",
		MemoryByteSeconds: "0", DiskByteSeconds: "0", Citations: []vmhistory.QuantityCitation{{VM: "vm", Key: "k", CPUSeconds: "1"}, {VM: "vm", Key: "l"}}}}, []bool{true, false})
	marks := body["statement"].(map[string]any)["citations"].([]any)
	if marks[0].(map[string]any)["superseded"] != true || marks[1].(map[string]any)["superseded"] != false || body["lines"].([]any)[0].(map[string]any)["remainder"] != "2800" {
		t.Fatalf("%v", body)
	}
	f.s.bootWorkspace = "other-ws"
	period := vmPeriodQuery("org-1", vmCreated, vmCreated.Add(day))
	for _, path := range []string{"sources/vc-1/quantity-statements", "sources/vc-1/quantity-statements?organization=", "sources/vc-1/quantity-statements/draft" + strings.Replace(period, "org-1", "", 1),
		"sources/vc-1/statements/draft" + strings.Replace(period, "org-1", "", 1)} {
		f.code(t, path, f.vmGet(a, path), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	}
	if got := f.vmGet(a, "sources/vc-1/quantity-statements?organization=org-2"); got.status != http.StatusOK || len(got.body["statements"].([]any)) != 1 {
		t.Fatalf("%d %s", got.status, got.raw)
	}
	f.s.bootWorkspace = SampleWorkspace
	f.code(t, "a draft without its period", f.vmGet(a, "sources/vc-1/quantity-statements/draft?organization=org-1"), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	f.code(t, "a draft of no whole days", f.vmGet(a, "sources/vc-1/quantity-statements/draft"+vmPeriodQuery("org-1", vmCreated.Add(time.Hour), vmCreated.Add(day))),
		http.StatusUnprocessableEntity, string(commands.InvalidStage))
}

func TestATemporaryStandingRefusesTheQuantitySealWithARetry(t *testing.T) {
	f, r := vmQuantityWorld(t)
	a := f.as(AdminLogin)
	fields := vmQuantityFields(t, f, a, "q-1", "org-1", vmCreated, vmCreated.Add(24*time.Hour))
	r.Wire(vmhistory.Ports{Collections: vmStillRunning{}, Uses: vmHostUses{ledger: f.s.energyUse.ledger}, Organisations: vmOrgsIn{SampleWorkspace: {"org-1"}}})
	fields = vmQuantityFields(t, f, a, "q-1", "org-1", vmCreated, vmCreated.Add(24*time.Hour))
	got := f.run(a, vmc("quantity_seal"), vmSourceTarget+"vc-1", fields)
	if got.status != http.StatusServiceUnavailable || got.body["code"] != string(commands.DependencyUnavailable) || got.body["retry"] != true {
		t.Fatalf("a seal over a running collection %s", got.raw)
	}
	r.Wire(vmhistory.Ports{Collections: vmEffective{}, Uses: vmHostUses{ledger: f.s.energyUse.ledger}, Organisations: vmOrgsIn{SampleWorkspace: {"org-1"}}})
	ok(t, "the seal once the collection completed", f.run(a, vmc("quantity_seal"), vmSourceTarget+"vc-1", vmQuantityFields(t, f, a, "q-1", "org-1", vmCreated, vmCreated.Add(24*time.Hour))))
	for err, want := range map[error]commands.Code{vmhistory.ErrQuantityUnavailable: commands.DependencyUnavailable, vmhistory.ErrUnavailable: commands.DependencyUnavailable,
		vmhistory.ErrCapacity: commands.PrerequisiteFailed, vmhistory.ErrLimit: commands.PrerequisiteFailed, vmhistory.ErrQuantityClaimed: commands.InvalidStage,
		vmhistory.ErrQuantityBasisUnsupported: commands.InvalidStage, vmhistory.ErrFactsChanged: commands.InvalidStage, vmhistory.ErrNotFound: commands.InvalidStage,
		vmhistory.ErrConflict: commands.RevisionConflict} {
		var failed *commands.Failure
		if !errors.As(mapVMHistory(err), &failed) || failed.Code != want {
			t.Errorf("%v: %v", err, mapVMHistory(err))
		}
	}
}

func TestTheStatementBoundsAreSettingsThatRefuseLargeDraftsAndSeals(t *testing.T) {
	f := setupWith(t, func(c *Config) { c.Access = DefaultAccessSettings(); c.Access.VMEnergyHostDays = 1 })
	r := vmOrgHost(t, f)
	vmWireCoverage(f.s, r)
	vmWireAll(f.s, r, vmOrgsKnown{})
	a := f.as(AdminLogin)
	day := 24 * time.Hour
	f.code(t, "a draft of two host-days", f.vmGet(a, "sources/vc-1/statements/draft"+vmPeriodQuery("org-1", vmCreated, vmCreated.Add(2*day))), http.StatusUnprocessableEntity,
		string(commands.InvalidRequest))
	if got := f.vmGet(a, "sources/vc-1/statements/draft"+vmPeriodQuery("org-1", vmCreated, vmCreated.Add(day))); got.status != http.StatusOK {
		t.Fatalf("one host-day %d %s", got.status, got.raw)
	}
	f.code(t, "a seal of two host-days", f.run(a, vmc("statement_seal"), vmSourceTarget+"vc-1", map[string]string{"statement": "st-1", "organization": "org-1",
		"from": vmCreated.Format(time.RFC3339), "to": vmCreated.Add(2 * day).Format(time.RFC3339), "digest": "x"}), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	access := DefaultAccessSettings()
	if got := access.vmHistoryLimits(); got.QuantityVMDays != 0 || got.EnergyHostDays != 0 {
		t.Fatalf("the defaults keep the recorded limits unchanged: %+v", got)
	}
	access.VMQuantityVMDays, access.VMEnergyHostDays = vmhistory.MinQuantityVMDays, vmhistory.MaxEnergyHostDays
	if got := access.vmHistoryLimits(); got.QuantityVMDays != 31 || got.EnergyHostDays != 20000 {
		t.Fatalf("%+v", got)
	}
	zero := DefaultAccessSettings()
	zero.VMQuantityVMDays, zero.VMEnergyHostDays = 0, 0
	s, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone, Access: zero})
	if err != nil {
		t.Fatalf("0 takes the default: %v", err)
	}
	if s.cfg.Access.VMQuantityVMDays != 15500 || s.cfg.Access.VMEnergyHostDays != 155 {
		t.Fatalf("%d %d", s.cfg.Access.VMQuantityVMDays, s.cfg.Access.VMEnergyHostDays)
	}
	s.Close()
}

func TestAStartBelowTheRaisedJournalDefaultsNamesBothSettingsAndTheirMinimums(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*AccessSettings)
		want   []string
	}{
		"the old explicit defaults": {func(a *AccessSettings) { a.VMWorkspaceJournalMiB, a.VMHistoryJournalMiB = 1024, 2048 },
			[]string{"vm_workspace_journal_mib 1024 MiB must be at least 1049 MiB", "vmhistory_journal_max_mib 2048 MiB at least vm_workspaces 2 × 1049 MiB = 2098 MiB"}},
		"the old explicit journal bound": {func(a *AccessSettings) { a.VMHistoryJournalMiB = 2048 },
			[]string{"vm_workspace_journal_mib 1056 MiB must be at least 1049 MiB", "vmhistory_journal_max_mib 2048 MiB at least vm_workspaces 2 × 1056 MiB = 2112 MiB"}},
	} {
		access := DefaultAccessSettings()
		c.change(&access)
		_, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone, Access: access})
		if !errors.Is(err, ErrConfig) {
			t.Fatalf("%s: %v", name, err)
		}
		for _, part := range c.want {
			if !strings.Contains(err.Error(), part) {
				t.Errorf("%s: %v does not say %q", name, err, part)
			}
		}
	}
	access := DefaultAccessSettings()
	access.VMWorkspaceJournalMiB, access.VMHistoryJournalMiB = 1049, 2098
	s, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone, Access: access})
	if err != nil {
		t.Fatalf("the stated minimums start: %v", err)
	}
	s.Close()
}

func TestQuantityLinesKeepTheDiskLineOutOfAnyConsumer(t *testing.T) {
	view := vmhistory.QuantityStatementView{ID: "q-1", Statement: vmhistory.QuantityStatement{Quantum: vmhistory.QuantityQuantum, CPUSeconds: "1", MemoryByteSeconds: "3865470566400",
		DiskByteSeconds: "3865470566400"}}
	made, err := vmQuantityLines(view, "KRW")
	if err != nil || len(made) != 2 {
		t.Fatalf("%+v %v", made, err)
	}
	if made[0].Line != (rating.Line{ID: "q-1.vcpu", Class: rating.Other, SKU: "vm.vcpu_hour", Quantity: "0.000277", Currency: "KRW"}) || made[0].Remainder != "2800" ||
		made[1].Line.SKU != "vm.memory_gib_hour" || made[1].Line.Quantity != "1" || made[1].Remainder != "0" {
		t.Fatalf("%+v", made)
	}
	if _, err := vmQuantityLines(vmhistory.QuantityStatementView{Statement: view.Statement}, "KRW"); err == nil {
		t.Fatal("a line without an id")
	}
	charge, err := decimal.NewProfile(decimal.ProfileSpec{ID: "charge", Revision: "1", InputIntegerDigits: 12, InputScale: 4, ResultIntegerDigits: 14, ResultScale: 4, IntermediateDigits: 60})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decimal.Parse(charge, made[0].Line.Quantity); !errors.Is(err, decimal.ErrInputBound) {
		t.Fatalf("a consumer with four input decimals refuses the line instead of rounding it: %v", err)
	}
}

func vmServerSources(t *testing.T) map[string]*ast.File {
	t.Helper()
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]*ast.File{}
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		out[name] = parsed
	}
	return out
}

func TestNoServerCodeFeedsVMStatementLinesToAConsumer(t *testing.T) {
	for name, parsed := range vmServerSources(t) {
		for _, declared := range parsed.Decls {
			function, _ := declared.(*ast.FuncDecl)
			ast.Inspect(declared, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				switch called := call.Fun.(type) {
				case *ast.Ident:
					if called.Name == "vmStatementLine" || called.Name == "vmQuantityLines" {
						t.Errorf("%s calls %s; no consumer may take vm statement lines until owner questions 3, 4, 10 and 11 are answered", name, called.Name)
					}
				case *ast.SelectorExpr:
					allowed := name == "vmqstatement.go" && function != nil && (function.Name.Name == "vmQuantityLines" || function.Name.Name == "vmQuantityRows")
					if called.Sel.Name == "QuantityLines" && !allowed {
						t.Errorf("%s calls vmhistory.QuantityLines outside the read rows", name)
					}
				}
				return true
			})
		}
	}
}

func TestNoCountableConnectorProfileExistsWhileQuantityStatementsWaitForDeduplication(t *testing.T) {
	if config := DefaultAccessSettings().connectorConfig(); len(config.Profiles) != 0 || config.AllowVerified {
		t.Fatalf("%+v", config)
	}
	for name, parsed := range vmServerSources(t) {
		connected := false
		for _, imported := range parsed.Imports {
			connected = connected || strings.HasSuffix(imported.Path.Value, "/modules/connectors\"")
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			switch typed := node.(type) {
			case *ast.CompositeLit:
				kind, ok := typed.Type.(*ast.SelectorExpr)
				if !ok || kind.Sel.Name != "Config" || fmt.Sprint(kind.X) != "connectors" {
					return true
				}
				for _, element := range typed.Elts {
					pair, ok := element.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					key, value := fmt.Sprint(pair.Key), fmt.Sprint(pair.Value)
					if key == "Profiles" || key == "AllowVerified" && value != "false" {
						t.Errorf("%s states %s %s; no countable or real profile may exist until cross-source deduplication (10a C5) is decided", name, key, value)
					}
				}
			case *ast.AssignStmt:
				for _, left := range typed.Lhs {
					if field, ok := left.(*ast.SelectorExpr); ok && connected && (field.Sel.Name == "Profiles" || field.Sel.Name == "AllowVerified") {
						t.Errorf("%s assigns %s", name, field.Sel.Name)
					}
				}
			}
			return true
		})
	}
}
