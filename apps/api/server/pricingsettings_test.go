package server

import (
	"errors"
	"strings"
	"testing"
)

func TestPricingSettingsAreRegisteredWithTheDesignedRanges(t *testing.T) {
	want := map[string][3]int{
		"pricing_workspaces": {1, 1, 4096}, "pricing_records": {1000, 1, 100000}, "pricing_versions": {100, 1, 9999}, "rating_discounts_per_rule": {1, 1, 1000},
		"pricing_journal_mib": {256, 1, 1024}, "pricing_journal_reserve_mib": {16, 1, 1024},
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
	}
	if seen != len(want) || len(PricingSettingList()) != len(want) {
		t.Fatalf("%d pricing settings", seen)
	}
	defaults := DefaultAccessSettings()
	if err := defaults.validate(); err != nil {
		t.Fatal(err)
	}
	if defaults.RatingTypes != "basis_fee,flat,monthly_fee,formula,graduated,markup,pass_through,target_margin,unit_price,volume" || defaults.pricingRecordLimit() != 1000 {
		t.Fatal(defaults.RatingTypes, defaults.pricingRecordLimit())
	}
	zero := AccessSettings{}.withDefaults()
	if zero.pricingJournalSettings() != defaults.pricingJournalSettings() {
		t.Fatalf("0 is not the default: %+v", zero.pricingJournalSettings())
	}
	given := AccessSettings{PricingRecords: 7, RatingTypes: "flat"}.withDefaults()
	if given.PricingRecords != 7 || given.PricingWorkspaces != 0 || given.RatingTypes != "flat" {
		t.Fatalf("%+v", given.pricingJournalSettings())
	}
}

func TestPricingSettingsBoundsAndCapacity(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(*AccessSettings)
		want   string
	}{
		{"defaults", func(*AccessSettings) {}, ""},
		{"the lowest values", func(s *AccessSettings) {
			s.PricingWorkspaces, s.PricingRecords, s.PricingVersions, s.RatingDiscounts, s.PricingJournalReserveMiB, s.PricingJournalMiB = 1, 1, 1, 1, 1, 3
		}, ""},
		{"a journal below the smallest", func(s *AccessSettings) { s.PricingRecords, s.PricingJournalReserveMiB, s.PricingJournalMiB = 1, 1, 2 }, "pricing_journal_mib"},
		{"the highest values", func(s *AccessSettings) {
			s.PricingWorkspaces, s.PricingRecords, s.PricingVersions, s.RatingDiscounts, s.PricingJournalReserveMiB, s.PricingJournalMiB = 1, 100000, 9999, 1000, 806, 1024
		}, ""},
		{"a reserve one MiB short of every revocation", func(s *AccessSettings) {
			s.PricingRecords, s.PricingJournalReserveMiB, s.PricingJournalMiB = 100000, 805, 1024
		}, "pricing_journal_reserve_mib"},
		{"the most workspaces", func(s *AccessSettings) {
			s.PricingWorkspaces, s.PricingRecords, s.PricingJournalReserveMiB = 4096, 1, 33
		}, ""},
		{"the most workspaces with a small reserve", func(s *AccessSettings) {
			s.PricingWorkspaces, s.PricingRecords, s.PricingJournalReserveMiB = 4096, 1, 32
		}, "pricing_journal_reserve_mib"},
		{"a reserve that fills the journal", func(s *AccessSettings) { s.PricingJournalReserveMiB = 255 }, "pricing_journal_mib"},
		{"workspaces out of range", func(s *AccessSettings) { s.PricingWorkspaces = 4097 }, "pricing_workspaces"},
		{"records out of range", func(s *AccessSettings) { s.PricingRecords = 100001 }, "pricing_records"},
		{"versions out of range", func(s *AccessSettings) { s.PricingVersions = 10000 }, "pricing_versions"},
		{"discounts out of range", func(s *AccessSettings) { s.RatingDiscounts = 1001 }, "rating_discounts_per_rule"},
		{"a journal out of range", func(s *AccessSettings) { s.PricingJournalMiB = 1025 }, "pricing_journal_mib"},
		{"a reserve out of range", func(s *AccessSettings) { s.PricingJournalReserveMiB = 0 }, "pricing_journal_reserve_mib"},
		{"one rating type", func(s *AccessSettings) { s.RatingTypes = "pass_through" }, ""},
		{"an unknown rating type", func(s *AccessSettings) { s.RatingTypes = "pass_through,tiered" }, "rating_types"},
		{"a repeated rating type", func(s *AccessSettings) { s.RatingTypes = "flat,flat" }, "rating_types"},
		{"an empty rating type", func(s *AccessSettings) { s.RatingTypes = "flat," }, "rating_types"},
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
	}
	types, ok := parseRatingTypes("volume,flat")
	if !ok || len(types) != 2 || types[0] != "flat" {
		t.Fatal(types)
	}
	guards := setup(t, SeedSample).ready().s.pricingGuards()
	if len(guards.Types) != 10 || guards.Discounts != 1 || guards.Quanta["USD"] != "0.01" || guards.Quanta["JPY"] != "1" || len(guards.Quanta) != 4 {
		t.Fatalf("%+v", guards)
	}
}
