package server

import (
	"errors"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/formula"
)

func TestFormulaSettingsAreRegisteredWithTheDesignedRanges(t *testing.T) {
	want := map[string][3]int{
		"formula_workspaces": {1, 1, 4096}, "formula_sets": {50, 1, 100000}, "formula_revisions": {100, 1, 999999}, "formula_variables": {20, 1, 1000},
		"formula_formulas": {20, 1, 1000}, "formula_nodes": {200, 1, 10000}, "formula_depth": {20, 1, 100}, "formula_digits": {200, 1, 10000},
		"formula_rows": {10000, 1, 100000}, "formula_work": {2000000, 1, 100000000}, "formula_text_bytes": {4096, 256, 4096}, "formula_history": {5, 1, 1000},
		"formula_impact_subjects": {10000, 1, 100000}, "formula_page": {100, 1, 1000}, "formula_journal_mib": {256, 1, 1024}, "formula_journal_reserve_mib": {16, 1, 1024},
	}
	seen := 0
	for _, setting := range AllAccessSettingList() {
		if !strings.HasPrefix(setting.Name, "formula_") {
			continue
		}
		seen++
		if got := [3]int{setting.Default, setting.Min, setting.Max}; got != want[setting.Name] || setting.Flag != strings.ReplaceAll(setting.Name, "_", "-") {
			t.Errorf("%s: %v %s", setting.Name, got, setting.Flag)
		}
	}
	if seen != len(want) || len(FormulaSettingList()) != len(want) {
		t.Fatalf("%d formula settings", seen)
	}
	defaults := DefaultAccessSettings()
	if err := defaults.validate(); err != nil {
		t.Fatal(err)
	}
	limits := defaults.formulaLimits()
	if limits.TextBytes != 4096 || limits.Workspaces != 1 || limits.Subjects != 10000 || limits.Limits.Work != 2000000 {
		t.Fatalf("%+v", limits)
	}
}

func TestFormulaJournalCapacityIsCheckedAtSettingChange(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(*AccessSettings)
		want   string
	}{
		{"defaults", func(*AccessSettings) {}, ""},
		{"the default journal holds the largest impact", func(s *AccessSettings) { s.FormulaSubjects = 100000 }, ""},
		{"the default journal with the largest reserve", func(s *AccessSettings) { s.FormulaSubjects, s.FormulaJournalReserveMiB = 100000, 192 }, ""},
		{"the default journal with a reserve too large", func(s *AccessSettings) { s.FormulaSubjects, s.FormulaJournalReserveMiB = 100000, 193 }, "formula_journal_mib"},
		{"a reserve too small for every set's withdrawal", func(s *AccessSettings) { s.FormulaWorkspaces, s.FormulaSets = 4096, 1000 }, "formula_journal_reserve_mib"},
		{"a reserve that holds them", func(s *AccessSettings) {
			s.FormulaWorkspaces, s.FormulaSets, s.FormulaJournalReserveMiB, s.FormulaJournalMiB = 1024, 50, 213, 1024
		}, ""},
		{"one MiB short", func(s *AccessSettings) {
			s.FormulaWorkspaces, s.FormulaSets, s.FormulaJournalReserveMiB, s.FormulaJournalMiB = 1024, 50, 212, 1024
		}, "formula_journal_reserve_mib"},
		{"a reserve exactly the withdrawals", func(s *AccessSettings) {
			s.FormulaWorkspaces, s.FormulaSets, s.FormulaJournalReserveMiB, s.FormulaJournalMiB = 4096, 1, 17, 1024
		}, ""},
		{"a reserve one MiB below them", func(s *AccessSettings) {
			s.FormulaWorkspaces, s.FormulaSets, s.FormulaJournalReserveMiB, s.FormulaJournalMiB = 4096, 1, 16, 1024
		}, "formula_journal_reserve_mib"},
		{"four whole parts", func(s *AccessSettings) {
			s.FormulaSubjects, s.FormulaJournalReserveMiB, s.FormulaJournalMiB = 1000, 1, 3
		}, ""},
		{"a fifth, partial part", func(s *AccessSettings) {
			s.FormulaSubjects, s.FormulaJournalReserveMiB, s.FormulaJournalMiB = 1001, 1, 3
		}, "formula_journal_mib"},
		{"a journal too small for the largest impact", func(s *AccessSettings) { s.FormulaSubjects, s.FormulaJournalMiB = 100000, 79 }, "formula_journal_mib"},
		{"a journal that holds it", func(s *AccessSettings) { s.FormulaSubjects, s.FormulaJournalMiB = 100000, 80 }, ""},
		{"the smallest journal", func(s *AccessSettings) {
			s.FormulaSubjects, s.FormulaJournalReserveMiB, s.FormulaJournalMiB = 1, 1, 3
		}, ""},
		{"below the smallest journal", func(s *AccessSettings) {
			s.FormulaSubjects, s.FormulaJournalReserveMiB, s.FormulaJournalMiB = 1, 1, 2
		}, "formula_journal_mib"},
	} {
		access := DefaultAccessSettings()
		c.change(&access)
		err := access.validate()
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.want != "" && (!errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), ": "+c.want)):
			t.Errorf("%s: %v", c.name, err)
		}
	}
	for _, setting := range FormulaSettingList() {
		for _, value := range []int{setting.Min - 1, setting.Max + 1} {
			access := DefaultAccessSettings()
			setting.Set(&access, value)
			if err := access.validate(); !errors.Is(err, ErrConfig) {
				t.Errorf("%s %d: %v", setting.Name, value, err)
			}
		}
	}
}

func TestAFailedFormulaAppendStopsFurtherWrites(t *testing.T) {
	dir := t.TempDir() + "/data"
	clock := &formulaClock{now: formulaStart}
	s := mustFormulas(t, dir, clock, nil)
	defer s.Close()
	ws := s.Workspace()
	s.formula.journal.Close()
	if err := s.formulaWrite("actor", "reason", func(r *formula.Registry) error {
		return errOf(r.Draft(ws, "pricing", 1, "author", formulaSet(t, "2")))
	}); !errors.Is(err, formula.ErrJournal) || !s.formula.failed || !s.formula.registry.Failed() {
		t.Fatalf("%v", err)
	}
	if err := s.formulaWrite("actor", "reason", func(r *formula.Registry) error { return nil }); !errors.Is(err, formula.ErrJournal) {
		t.Fatalf("after a failure: %v", err)
	}
	if _, err := s.formula.registry.Revision(ws, "pricing", 1); err == nil {
		t.Fatal("a failed draft is visible")
	}
}

func TestTheFormulaJournalIsCappedAtTheLargestMeasuredSize(t *testing.T) {
	access := DefaultAccessSettings()
	if access.FormulaJournalMiB != 256 {
		t.Fatalf("default %d", access.FormulaJournalMiB)
	}
	access.FormulaJournalMiB = 1024
	if err := access.validate(); err != nil {
		t.Fatalf("the largest measured size: %v", err)
	}
	access.FormulaJournalMiB = 1025
	if err := access.validate(); !errors.Is(err, ErrConfig) || err.Error() != "configuration is invalid: 1025 is outside 1 to 1024: formula_journal_mib" {
		t.Fatalf("above the maximum: %v", err)
	}
	access = DefaultAccessSettings()
	access.FormulaJournalMiB = 4096
	_, err := New(Config{ServiceCatalog: testServiceCatalog(), Data: t.TempDir() + "/data", Seed: SeedNone, Passwords: fastPasswords(), Identity: IdentityLimits(), Access: access})
	if !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), "outside 1 to 1024: formula_journal_mib") {
		t.Fatalf("start above the maximum: %v", err)
	}
}
