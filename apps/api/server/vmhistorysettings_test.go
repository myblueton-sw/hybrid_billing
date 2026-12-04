package server

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

func roomyVMHistory() AccessSettings {
	access := DefaultAccessSettings()
	access.VMSources, access.VMWorkspaces, access.VMHistoryArtifacts, access.VMHistoryJournalMiB, access.VMWorkspaceJournalMiB = 1, 1, 1000000, 4096, 1056
	access.IntakeJournalMiB, access.ConnectorJournalMiB, access.ConnectorCollections = 4096, 4096, 1000000
	return access
}

func TestVMHistorySettingsRanges(t *testing.T) {
	if len(VMHistorySettingList()) != 18 {
		t.Fatalf("vm history settings %d", len(VMHistorySettingList()))
	}
	unreachable := map[string]string{"vm_workspaces 4096": "vm_workspace_journal_mib", "vmhistory_journal_max_mib 1": "vm_workspace_journal_mib", "vm_workspace_journal_mib 1": "vm_sources", "vm_sources 55": "vm_sources"}
	for _, setting := range VMHistorySettingList() {
		for _, value := range []int{setting.Min, setting.Max} {
			access := roomyVMHistory()
			setting.Set(&access, value)
			err := access.validate()
			if share, known := unreachable[fmt.Sprintf("%s %d", setting.Name, value)]; known {
				if !errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), share) {
					t.Errorf("%s %d beyond the largest journal share: %v", setting.Name, value, err)
				}
				continue
			}
			if err != nil {
				t.Errorf("%s %d: %v", setting.Name, value, err)
			}
		}
		for _, value := range []int{setting.Min - 1, setting.Max + 1, 0} {
			access := DefaultAccessSettings()
			setting.Set(&access, value)
			if err := access.validate(); !errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), setting.Name) {
				t.Errorf("%s %d: %v", setting.Name, value, err)
			}
		}
	}
	if err := DefaultAccessSettings().validate(); err != nil {
		t.Fatalf("the provisional defaults: %v", err)
	}
}

func TestAllZeroVMHistorySettingsTakeTheConservativeDefaults(t *testing.T) {
	access := DefaultAccessSettings()
	for _, setting := range VMHistorySettingList() {
		setting.Set(&access, 0)
	}
	filled := access.withDefaults()
	if err := filled.validate(); err != nil {
		t.Fatal(err)
	}
	want := vmhistory.Limits{Sources: 1, Assets: 20000, Spans: 2000, Counters: 32, Readings: 200000, Batch: 2000, Page: 500, MaxPeriod: 366 * 24 * time.Hour, MaxGap: 900, Workspaces: 2, Placements: 2000}
	if got := filled.vmHistoryLimits(); got != want {
		t.Errorf("%+v", got)
	}
	if filled.VMHistoryArtifacts != 40000 || filled.VMHistoryJournalMiB != 2112 || filled.VMWorkspaceJournalMiB != 1056 || filled.VMIntakeJournalShare != 30 || filled.VMConnectorShare != 25 {
		t.Errorf("%+v", filled)
	}
}

func TestTheVMBatchDefaultIsPinnedWithinHalfAJournalLine(t *testing.T) {
	var batch AccessSetting
	for _, setting := range VMHistorySettingList() {
		if setting.Name == "vm_batch" {
			batch = setting
		}
	}
	if batch.Default != 2000 || batch.Min != 1 || batch.Max != 2048 || appendjournal.MaxLine != 1<<20 || batch.Max*vmBatchSanityFactBytes != appendjournal.MaxLine/2 {
		t.Fatalf("%+v", batch)
	}
	access := DefaultAccessSettings()
	access.VMBatch = 2049
	if err := access.validate(); !errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), "vm_batch") {
		t.Errorf("2049: %v", err)
	}
	if access.vmHistoryError() != "vm_batch" {
		t.Errorf("the capacity check alone does not refuse 2049: %q", access.vmHistoryError())
	}
	access.VMBatch = 2048
	if name := access.vmHistoryError(); name != "" {
		t.Errorf("2048: %s", name)
	}
}

func TestEachOverBudgetVMHistoryConfigurationIsRefusedAtStart(t *testing.T) {
	for name, change := range map[string]func(*AccessSettings){
		"vm_workspace_journal_mib": func(a *AccessSettings) {
			a.VMWorkspaceJournalMiB, a.VMWorkspaces, a.VMHistoryJournalMiB = 1057, 2, 2112
		},
		"intake_vm_history_artifacts": func(a *AccessSettings) { a.VMSources, a.VMHistoryArtifacts = 3, 3*vmArtifactsPerSourceYear-1 },
		"vm_sources":                  func(a *AccessSettings) { a.VMSources = 2 },
		"vm_sources ":                 func(a *AccessSettings) { a.VMWorkspaceJournalMiB = 1048 },
	} {
		name = strings.TrimSpace(name)
		access := DefaultAccessSettings()
		change(&access)
		if _, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone, Access: access}); !errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if DefaultAccessSettings().vmHistoryError() != "" || vmAggregateBytesPerSourceYear != 367354250 || vmAttributionBytesPerYear != 27375000 || vmStatementBytesPerSourceYear != 29823500 || vmJournalBytesPerSourceYear != 1099349750 {
		t.Fatal("the provisional defaults hold one source-year of 1099349750 bytes")
	}
	least := DefaultAccessSettings()
	least.VMWorkspaceJournalMiB = 1049
	if name := least.vmHistoryError(); name != "" {
		t.Fatalf("1049 MiB holds one source-year: %s", name)
	}
	access := DefaultAccessSettings()
	access.VMWorkspaceJournalMiB, access.VMWorkspaces, access.VMHistoryJournalMiB = 4096, 1, 4096
	access.VMSources, access.VMHistoryArtifacts = 3, 3*vmArtifactsPerSourceYear
	access.IntakeJournalMiB, access.ConnectorJournalMiB = 1024, 1024
	s, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone, Access: access})
	if err != nil {
		t.Fatalf("a configuration exactly at its budgets: %v", err)
	}
	s.Close()
}

func TestASharedJournalShareBelowAYearOfVMHistoryIsRefused(t *testing.T) {
	access := DefaultAccessSettings()
	access.VMWorkspaces, access.VMWorkspaceJournalMiB, access.VMSources = 1, 1024, 2
	if name := access.vmSharedJournalError(); name != "" {
		t.Fatalf("one workspace of two sources: %s", name)
	}
	for name, change := range map[string]func(*AccessSettings){
		"connector_collections":      func(a *AccessSettings) { a.ConnectorCollections = 2*vmCollectionsPerSourceYear - 1 },
		"vm_intake_journal_share":    func(a *AccessSettings) { a.VMIntakeJournalShare = 1 },
		"vm_connector_journal_share": func(a *AccessSettings) { a.VMConnectorShare = 1 },
	} {
		changed := access
		change(&changed)
		if got := changed.vmSharedJournalError(); got != name || !errors.Is(settingError(got), ErrConfig) {
			t.Errorf("%s: %q", name, got)
		}
	}
	share := access.vmIntakeShare()
	if share.YearNeedBytes != 2*17885*1024 || share.ShareBytes != 80530636 || share.BoundBytes != 256*mib {
		t.Errorf("%+v", share)
	}
	if connector := access.vmConnectorShare(); connector.YearNeedBytes != 2*(70*400*365+365*3*2*600) {
		t.Errorf("%+v", connector)
	}
	defaults := DefaultAccessSettings()
	if got, share := defaults.vmSharedJournalError(), defaults.vmIntakeShare(); got != "" || share.Percent != 30 || share.ShareBytes != 80530636 || share.YearNeedBytes != 36628480 {
		t.Errorf("the provisional defaults: %q %+v", got, share)
	}
}

func TestTheVMHistoryCapacityRead(t *testing.T) {
	access := DefaultAccessSettings()
	registry, err := vmhistory.NewRegistry(access.vmHistoryLimits(), func() time.Time { return time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC) })
	if err != nil {
		t.Fatal(err)
	}
	created := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	origins := []vmhistory.Origin{{Collection: "col", Artifact: "art"}}
	var held []vmhistory.Held
	for index, ws := range []string{"w1", "w2"} {
		if err := registry.PutAsset(ws, "vc", vmhistory.Asset{ID: "h", Kind: vmhistory.Host, Created: created, Revision: 1, Origins: origins}); err != nil {
			t.Fatal(err)
		}
		if _, err := registry.PutCounter(ws, "vc", vmhistory.Counter{ID: "c", Asset: "h", Unit: "kWh", MaxGap: 900, Quantity: vmhistory.QuantityEnergy, Kind: vmhistory.KindCumulative, Role: vmhistory.RolePrimary, Origins: origins}); err != nil {
			t.Fatal(err)
		}
		var readings []vmhistory.Reading
		for step := 0; step <= index+2; step++ {
			readings = append(readings, vmhistory.Reading{At: created.Add(time.Duration(step) * 300 * time.Second), Value: "1", Generation: 1, Revision: 1, Origins: origins})
		}
		if _, err := registry.PutReadings(ws, "vc", "c", readings); err != nil {
			t.Fatal(err)
		}
		count, err := registry.Held(ws)
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, count)
	}
	if err := registry.PutAsset("w3", "vc", vmhistory.Asset{ID: "h", Kind: vmhistory.Host, Created: created, Revision: 1, Origins: origins}); !errors.Is(err, vmhistory.ErrLimit) {
		t.Fatalf("a third workspace under vm_workspaces 2: %v", err)
	}
	got := access.vmHistoryCapacity(registry.Admitted(), held)
	if got.Workspaces != 2 || got.WorkspaceCap != 2 || got.HeldReadings != 7 || got.HeldReadingBytes != 7*400 || got.JournalMeasured || got.JournalBytes != 0 {
		t.Errorf("%+v", got)
	}
	if got.JournalBoundBytes != 2112*mib || got.WorkspaceBudgetBytes != 1056*mib || got.SourceYearJournalBytes != 1099349750 || got.ExhaustionDays != 367 ||
		got.StatementBytes != 29823500 || got.ClaimMemoryBytes != 32850000 || got.QuantityVMDays != 15500 || got.EnergyHostDays != 155 {
		t.Errorf("%+v", got)
	}
	if got.IntakeShare.Percent != 30 || got.ConnectorShare.Percent != 25 || got.IntakeShare.YearNeedBytes != 2*17885*1024 {
		t.Errorf("%+v %+v", got.IntakeShare, got.ConnectorShare)
	}
	for _, name := range []string{"vm_workspace_journal_mib", "intake_vm_history_artifacts", "connector_collections", "vm_intake_journal_share", "vm_connector_journal_share",
		"intake_journal_max_mib", "connector_journal_max_mib", "vmhistory_journal_max_mib", "4096", "capacity_exhausted", "restart"} {
		if !strings.Contains(got.Alert, name) {
			t.Errorf("the alert does not name %s: %s", name, got.Alert)
		}
	}
}
