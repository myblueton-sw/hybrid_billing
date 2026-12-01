package server

import (
	"errors"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
)

func smallNormalize() AccessSettings {
	access := DefaultAccessSettings()
	access.NormalizeRunRows, access.NormalizeWorkspaceRows = candidateChunkRows, candidateChunkRows
	access.NormalizeRowsTotal = 2000000000
	return access
}

func TestNormalizeSettingsRanges(t *testing.T) {
	if len(NormalizeSettingList()) != 12 {
		t.Fatalf("normalize settings %d", len(NormalizeSettingList()))
	}
	for _, setting := range NormalizeSettingList() {
		for _, value := range []int{setting.Min, setting.Max} {
			access := smallNormalize()
			setting.Set(&access, value)
			if setting.Name == "normalize_run_rows" {
				access.NormalizeWorkspaceRows = value
			}
			if setting.Name == "normalize_rows_total" {
				access.NormalizeWorkspaceRows = min(access.NormalizeWorkspaceRows, value)
			}
			if err := access.validate(); err != nil {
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
	for name, change := range map[string]func(*AccessSettings){
		"normalize_workspace_rows": func(a *AccessSettings) { a.NormalizeWorkspaceRows = a.NormalizeRunRows - 1 },
		"normalize_rows_total":     func(a *AccessSettings) { a.NormalizeRowsTotal = a.NormalizeWorkspaceRows - 1 },
	} {
		access := DefaultAccessSettings()
		change(&access)
		if _, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone, Access: access}); !errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAllZeroNormalizeSettingsTakeTheConservativeDefaults(t *testing.T) {
	access := DefaultAccessSettings()
	for _, setting := range NormalizeSettingList() {
		setting.Set(&access, 0)
	}
	got := access.withDefaults().normalizeLimits()
	if got.Runs != 1000 || got.Rows != 2000000 || got.WorkspaceRows != 20000000 || got.Workspaces != 1000 || got.TotalRows != 200000000 || got.Chunks != 2000 {
		t.Errorf("defaults %+v", got)
	}
}

func TestOneNormalizeLimitsValueReachesTheProducerAndTheReproducer(t *testing.T) {
	access := DefaultAccessSettings()
	access.NormalizeRuns, access.NormalizeRunRows, access.NormalizeWorkspaceRows, access.NormalizeWorkspaces, access.NormalizeRowsTotal = 7, 2500, 9000, 11, 50000
	s, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone, Access: access})
	if err != nil {
		t.Fatal(err)
	}
	want := normalize.Limits{Targets: 10, Fields: 20, Mappings: 20, Revisions: 20, Runs: 7, Chunks: 3, ChunkRows: candidateChunkRows, Rows: 2500, WorkspaceRows: 9000, Workspaces: 11, TotalRows: 50000,
		Cells: 20, Text: 128, Findings: 1000, Unused: 20, Page: 100}
	if s.chargeProducer.limits != want {
		t.Errorf("limits %+v", s.chargeProducer.limits)
	}
	if s.preserve == nil || s.preserve.reproducer == nil {
		t.Fatal("no reproducer")
	}
}
