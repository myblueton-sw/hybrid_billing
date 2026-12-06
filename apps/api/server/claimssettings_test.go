package server

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/claims"
)

func TestClaimsSettingsAreRegisteredWithTheDesignedRanges(t *testing.T) {
	want := map[string][3]int{
		"claims_contracts": {1000, 1, 100000}, "claims_applications": {100000, 1, 1000000}, "claims_sources": {100000, 1, 1000000}, "claims_reversals": {10, 1, 1000},
		"claims_batch": {250, 1, 250}, "claims_holds": {10000, 1, 1000000}, "claims_dismissals": {10000, 1, 1000000}, "claims_workspaces": {1, 1, 4096},
		"claims_journal_mib": {256, 1, 4096}, "claims_journal_reserve_mib": {8, 1, 1024},
	}
	seen := 0
	for _, setting := range AllAccessSettingList() {
		if _, ok := want[setting.Name]; !ok {
			continue
		}
		seen++
		if got := [3]int{setting.Default, setting.Min, setting.Max}; got != want[setting.Name] || setting.Flag != strings.ReplaceAll(setting.Name, "_", "-") {
			t.Errorf("%s: %v %s", setting.Name, got, setting.Flag)
		}
		if SettingNote(setting.Name) == "" || SettingNote(setting.Name) != claimsNotes[setting.Name] {
			t.Errorf("%s has no note", setting.Name)
		}
	}
	if seen != len(want) || len(ClaimsSettingList()) != len(want) || len(claimsNotes) != len(want) {
		t.Fatalf("%d claims settings", seen)
	}
	if SettingNote("pricing_records") != "" || SettingNote("contract_journal_mib") == "" {
		t.Fatal("the notes of other settings changed")
	}
	defaults := DefaultAccessSettings()
	if err := defaults.validate(); err != nil {
		t.Fatal(err)
	}
	zero := AccessSettings{}.withDefaults()
	if zero.claimsJournalSettings() != defaults.claimsJournalSettings() {
		t.Fatalf("0 is not the default: %+v", zero.claimsJournalSettings())
	}
	given := AccessSettings{ClaimsBatch: 7}.withDefaults()
	if given.ClaimsBatch != 7 || given.ClaimsContracts != 0 {
		t.Fatalf("%+v", given.claimsJournalSettings())
	}
	limits := defaults.claimsLimits()
	if limits != (claims.Limits{Contracts: 1000, Revisions: claimsRevisions, Components: claimsComponents, Applications: 100000, Sources: 100000, Reversals: 10, Batch: 250,
		Holds: 10000, Dismissals: 10000, Workspaces: 1}) || claimsProfileName() != "synthetic-charge@1" {
		t.Fatalf("%+v %s", limits, claimsProfileName())
	}
}

func TestClaimsSettingsBoundsAndCapacity(t *testing.T) {
	profile, err := claimsDecimalProfile()
	if err != nil {
		t.Fatal(err)
	}
	lowest := func(s *AccessSettings) {
		s.ClaimsContracts, s.ClaimsApplications, s.ClaimsSources, s.ClaimsReversals, s.ClaimsBatch = 1, 1, 1, 1, 1
		s.ClaimsHolds, s.ClaimsDismissals, s.ClaimsWorkspaces, s.ClaimsJournalMiB, s.ClaimsJournalReserveMiB = 1, 1, 1, 4, 1
	}
	highest := func(s *AccessSettings) {
		s.ClaimsContracts, s.ClaimsApplications, s.ClaimsSources, s.ClaimsReversals, s.ClaimsBatch = 100000, 1000000, 1000000, 1000, 250
		s.ClaimsHolds, s.ClaimsDismissals, s.ClaimsWorkspaces, s.ClaimsJournalMiB, s.ClaimsJournalReserveMiB = 1000000, 1000000, 4096, 4096, 1024
	}
	for _, c := range []struct {
		name   string
		change func(*AccessSettings)
		want   string
	}{
		{"defaults", func(*AccessSettings) {}, ""},
		{"the lowest values", lowest, ""},
		{"the highest values", highest, ""},
		{"a journal below the smallest", func(s *AccessSettings) { lowest(s); s.ClaimsJournalMiB = 3 }, "claims_journal_mib"},
		{"a reserve that leaves one record and the settings", func(s *AccessSettings) { s.ClaimsJournalReserveMiB = 253 }, ""},
		{"a reserve that fills the journal", func(s *AccessSettings) { s.ClaimsJournalReserveMiB = 254 }, "claims_journal_mib"},
		{"more workspaces than the smallest share", func(s *AccessSettings) { s.ClaimsWorkspaces, s.ClaimsDismissals = 3, 2 }, "claims_workspaces"},
		{"as many workspaces as the smallest share", func(s *AccessSettings) { s.ClaimsWorkspaces, s.ClaimsSources = 2, 2 }, ""},
		{"contracts out of range", func(s *AccessSettings) { s.ClaimsContracts = 100001 }, "claims_contracts"},
		{"no contracts", func(s *AccessSettings) { s.ClaimsContracts = 0 }, "claims_contracts"},
		{"applications out of range", func(s *AccessSettings) { s.ClaimsApplications = 1000001 }, "claims_applications"},
		{"sources out of range", func(s *AccessSettings) { s.ClaimsSources = 1000001 }, "claims_sources"},
		{"reversals out of range", func(s *AccessSettings) { s.ClaimsReversals = 1001 }, "claims_reversals"},
		{"a batch above one journal line", func(s *AccessSettings) { s.ClaimsBatch = 251 }, "claims_batch"},
		{"no batch", func(s *AccessSettings) { s.ClaimsBatch = 0 }, "claims_batch"},
		{"holds out of range", func(s *AccessSettings) { s.ClaimsHolds = 1000001 }, "claims_holds"},
		{"dismissals out of range", func(s *AccessSettings) { s.ClaimsDismissals = 1000001 }, "claims_dismissals"},
		{"workspaces out of range", func(s *AccessSettings) { s.ClaimsWorkspaces = 4097 }, "claims_workspaces"},
		{"no workspaces", func(s *AccessSettings) { s.ClaimsWorkspaces = 0 }, "claims_workspaces"},
		{"a journal out of range", func(s *AccessSettings) { s.ClaimsJournalMiB = 4097 }, "claims_journal_mib"},
		{"a reserve out of range", func(s *AccessSettings) { s.ClaimsJournalReserveMiB = 1025 }, "claims_journal_reserve_mib"},
		{"no reserve", func(s *AccessSettings) { s.ClaimsJournalReserveMiB = 0 }, "claims_journal_reserve_mib"},
	} {
		access := DefaultAccessSettings()
		c.change(&access)
		err := access.validate()
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.want != "" && (!errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), ": "+c.want)):
			t.Errorf("%s: %v, want %s", c.name, err, c.want)
		}
		if c.want == "" {
			if _, err := claims.NewRegistry(profile, access.claimsLimits(), func() time.Time { return start }); err != nil {
				t.Errorf("%s: the module refuses the limits: %v", c.name, err)
			}
		}
	}
}
