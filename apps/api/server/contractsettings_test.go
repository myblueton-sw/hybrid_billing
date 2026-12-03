package server

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
)

func TestContractSettingsRanges(t *testing.T) {
	want := map[string][3]int{
		"contract_workspaces": {1, 1, 4096}, "contract_contracts": {200, 1, 100000}, "contract_writes": {200, 10, 100000}, "contract_reserve": {20, 1, 1000},
		"contract_batch": {8, 1, 64}, "contract_revisions": {20, 1, 1000}, "contract_proposals": {20, 1, 1000}, "contract_journal_mib": {512, 1, 4096},
		"contract_journal_reserve_mib": {24, 1, 1024},
	}
	if len(ContractSettingList()) != len(want) {
		t.Fatalf("contract settings %d", len(ContractSettingList()))
	}
	for _, setting := range ContractSettingList() {
		if got := [3]int{setting.Default, setting.Min, setting.Max}; got != want[setting.Name] || setting.Flag != strings.ReplaceAll(setting.Name, "_", "-") {
			t.Errorf("%s %v %s", setting.Name, got, setting.Flag)
		}
		for _, value := range []int{setting.Min, setting.Max} {
			access := DefaultAccessSettings()
			setting.Set(&access, value)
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
}

func TestAllZeroContractSettingsTakeTheConservativeDefaults(t *testing.T) {
	access := DefaultAccessSettings()
	for _, setting := range ContractSettingList() {
		setting.Set(&access, 0)
	}
	defaults := access.withDefaults()
	if got := defaults.contractLimits(); got != (contracts.Limits{Workspaces: 1, Contracts: 200, Writes: 200, Reserve: 20, Batch: 8}) || got != ContractLimits() {
		t.Errorf("%+v", got)
	}
	if defaults.ContractWorkspaces != 1 || defaults.ContractRevisions != 20 || defaults.ContractProposals != 20 || defaults.ContractJournalMiB != 512 || defaults.ContractJournalReserveMiB != 24 {
		t.Errorf("%+v", defaults)
	}
}

func TestContractLimitsReachTheLifecycleRegistry(t *testing.T) {
	access := DefaultAccessSettings()
	access.ContractContracts, access.ContractWrites, access.ContractReserve, access.ContractBatch = 6, 30, 3, 2
	f := setupWith(t, func(c *Config) { c.Access = access })
	want := contracts.Limits{Workspaces: 1, Contracts: 6, Writes: 30, Reserve: 3, Batch: 2}
	if f.s.lifecycleLimits != want {
		t.Fatalf("%+v", f.s.lifecycleLimits)
	}
	events := []contracts.Event{
		{ID: "e1", Kind: contracts.Start, From: contractDay(2026, 1, 1), Revision: 1},
		{ID: "e2", Kind: contracts.Suspend, From: contractDay(2026, 2, 1)},
		{ID: "e3", Kind: contracts.Resume, From: contractDay(2026, 3, 1)},
	}
	if _, err := f.s.lifecycles.Amend(SampleWorkspace, "c-limit", 0, "cw-l", nil, events, "", defaultContractPolicy()); !errors.Is(err, contracts.ErrLimit) {
		t.Errorf("the batch setting is not in force: %v", err)
	}
	if _, err := f.s.lifecycles.Amend(SampleWorkspace, "c-limit", 0, "cw-l", nil, events[:2], "", defaultContractPolicy()); err != nil {
		t.Errorf("a batch within the setting: %v", err)
	}
	if _, err := f.s.lifecycles.Amend(SampleWorkspace, "c-over", 0, "cw-o", nil, events[:1], "", defaultContractPolicy()); !errors.Is(err, contracts.ErrLimit) {
		t.Errorf("the contract setting is not in force: %v", err)
	}
}

func TestUnreadContractSettingsHaveNoServerReader(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") || name == "settings.go" || name == "contractsettings.go" {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, field := range []string{"ContractRevisions", "ContractProposals", "ContractJournalMiB", "ContractJournalReserveMiB"} {
			if strings.Contains(string(data), field) {
				t.Errorf("%s reads %s; its note says it is not yet in force", name, field)
			}
		}
	}
}
