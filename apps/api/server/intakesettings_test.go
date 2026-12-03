package server

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/sourcefile"
)

func smallIntake() AccessSettings {
	access := DefaultAccessSettings()
	access.IntakeArtifacts, access.IntakeRecords, access.IntakeChunkRows = 1, 1000, 1000
	access.IntakeArtifactsTotal, access.IntakeRecordsTotal = 100000000, 1000000000
	return access
}

func TestIntakeSettingsRanges(t *testing.T) {
	if len(IntakeSettingList()) != 15 {
		t.Fatalf("intake settings %d", len(IntakeSettingList()))
	}
	for _, setting := range IntakeSettingList() {
		for _, value := range []int{setting.Min, setting.Max} {
			access := smallIntake()
			if setting.Name == "intake_chunk_rows" {
				access.IntakeRecords = 100000000
			}
			setting.Set(&access, value)
			err := access.validate()
			if setting.Name == "intake_journal_max_mib" && value == setting.Min {
				if !errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), "vm_intake_journal_share") {
					t.Errorf("an intake journal below a year of vm history windows: %v", err)
				}
				continue
			}
			if err != nil {
				t.Errorf("%s %d: %v", setting.Name, value, err)
			}
		}
		for _, value := range []int{setting.Min - 1, setting.Max + 1} {
			access := DefaultAccessSettings()
			setting.Set(&access, value)
			if err := access.validate(); !errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), setting.Name) {
				t.Errorf("%s %d: %v", setting.Name, value, err)
			}
		}
	}
	for name, change := range map[string]func(*AccessSettings){
		"intake_artifacts_total": func(a *AccessSettings) { a.IntakeArtifactsTotal = a.IntakeArtifacts - 1 },
		"intake_records_total":   func(a *AccessSettings) { a.IntakeRecordsTotal = a.IntakeRecords - 1 },
		"intake_chunk_rows":      func(a *AccessSettings) { a.IntakeChunkRows = a.IntakeRecords + 1 },
	} {
		access := DefaultAccessSettings()
		change(&access)
		if _, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone, Access: access}); !errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestOneIntakeLimitsValueReachesTheProducer(t *testing.T) {
	access := DefaultAccessSettings()
	access.IntakeMaxFileMiB, access.IntakeMaxRatio, access.IntakeArtifacts, access.IntakeRecords = 2, 3, 40, 50000
	access.IntakeChunkRows, access.IntakeManifests, access.IntakeArtifactsTotal, access.IntakeRecordsTotal = 2000, 6, 70, 80000
	s, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone, Access: access})
	if err != nil {
		t.Fatal(err)
	}
	want := intake.Limits{MaxSize: 2 * mib, MaxRatio: 3, Chunks: 50000, ChunkRecords: 2000, Artifacts: 40, Records: 50000, Manifests: 6, Page: 100, Listed: 1000,
		TotalArtifacts: 70, TotalRecords: 80000, VMHistoryArtifacts: 40000}
	if s.chargeProducer.inputLimits != want {
		t.Errorf("limits %+v", s.chargeProducer.inputLimits)
	}
	defaults, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone})
	if err != nil {
		t.Fatal(err)
	}
	off := DefaultAccessSettings()
	off.IntakeBlockBehind, off.IntakeBlockSameBytes = 0, 0
	if got := off.intakeLimits(100); !got.AllowBehind || !got.AllowSameBytes {
		t.Errorf("blocking turned off %+v", got)
	}
	if got := defaults.chargeProducer.inputLimits; got.AllowBehind || got.AllowSameBytes || got.MaxSize != 64*mib || got.Records != 2000000 || got.TotalRecords != 20000000 || got.TotalArtifacts != 100000 {
		t.Errorf("default limits %+v", got)
	}
}

func testSourceFiles(t testing.TB) *sourcefile.Checker {
	t.Helper()
	files, err := sourcefile.New(DefaultAccessSettings().sourceFileLimits(), sourcefile.Synthetic{}, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestSourceFileLimitsFollowTheSettings(t *testing.T) {
	access := DefaultAccessSettings()
	access.IntakeMaxFileMiB, access.IntakeMaxRatio, access.IntakeConcurrentChecks, access.IntakeRefusalDays = 3, 7, 5, 9
	want := sourcefile.Limits{MaxSize: 3 * mib, MaxRatio: 7, MaxExpanded: 12 * mib, Entries: sourceArchiveEntries, Concurrent: 5, Refusals: sourceRefusalsKept, RefusalKeep: 9 * 24 * time.Hour,
		Rows: access.IntakeRecords, Cells: sourceCellLimit, CellBytes: sourceCellBytes, SharedStrings: sourceSharedStrings, SheetBytes: 12 * mib}
	if got := access.sourceFileLimits(); got != want {
		t.Errorf("limits %+v", got)
	}
}
