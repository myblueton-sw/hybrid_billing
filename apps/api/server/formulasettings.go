package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/formula"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

var formulaSettings = []AccessSetting{
	{"formula_workspaces", "formula-workspaces", "workspaces", 1, 1, 4096, func(s *AccessSettings) *int { return &s.FormulaWorkspaces }},
	{"formula_sets", "formula-sets", "sets per workspace", 50, 1, 100000, func(s *AccessSettings) *int { return &s.FormulaSets }},
	{"formula_revisions", "formula-revisions", "revisions per set", 100, 1, 999999, func(s *AccessSettings) *int { return &s.FormulaRevisions }},
	{"formula_variables", "formula-variables", "scalar and row variables per set", 20, 1, 1000, func(s *AccessSettings) *int { return &s.FormulaVariables }},
	{"formula_formulas", "formula-formulas", "formulas per set", 20, 1, 1000, func(s *AccessSettings) *int { return &s.FormulaFormulas }},
	{"formula_nodes", "formula-nodes", "nodes per formula", 200, 1, 10000, func(s *AccessSettings) *int { return &s.FormulaNodes }},
	{"formula_depth", "formula-depth", "nesting levels", 20, 1, 100, func(s *AccessSettings) *int { return &s.FormulaDepth }},
	{"formula_digits", "formula-digits", "digits", 200, 1, 10000, func(s *AccessSettings) *int { return &s.FormulaDigits }},
	{"formula_rows", "formula-rows", "rows", 10000, 1, 100000, func(s *AccessSettings) *int { return &s.FormulaRows }},
	{"formula_work", "formula-work", "work units per formula", 2000000, 1, 100000000, func(s *AccessSettings) *int { return &s.FormulaWork }},
	{"formula_text_bytes", "formula-text-bytes", "bytes", 4096, formula.MinTextBytes, formula.MaxTextBytes, func(s *AccessSettings) *int { return &s.FormulaTextBytes }},
	{"formula_history", "formula-history", "impacts per revision", 5, 1, 1000, func(s *AccessSettings) *int { return &s.FormulaHistory }},
	{"formula_impact_subjects", "formula-impact-subjects", "subjects per impact", 10000, 1, 100000, func(s *AccessSettings) *int { return &s.FormulaSubjects }},
	{"formula_page", "formula-page", "items per page", 100, 1, 1000, func(s *AccessSettings) *int { return &s.FormulaPage }},
	{"formula_journal_mib", "formula-journal-mib", "MiB", 256, 1, 1024, func(s *AccessSettings) *int { return &s.FormulaJournalMiB }},
	{"formula_journal_reserve_mib", "formula-journal-reserve-mib", "MiB", 16, 1, 1024, func(s *AccessSettings) *int { return &s.FormulaJournalReserveMiB }},
}

func FormulaSettingList() []AccessSetting { return append([]AccessSetting(nil), formulaSettings...) }

func formulaProfileSpec() decimal.ProfileSpec {
	return decimal.ProfileSpec{ID: "formula-prelaunch", Revision: "1", InputIntegerDigits: 14, InputScale: 8, ResultIntegerDigits: 16, ResultScale: 8, IntermediateDigits: 80}
}

func (s AccessSettings) formulaLimits() formula.RegistryLimits {
	return formula.RegistryLimits{Limits: formula.Limits{Variables: s.FormulaVariables, Formulas: s.FormulaFormulas, Nodes: s.FormulaNodes, Depth: s.FormulaDepth,
		Digits: s.FormulaDigits, Rows: s.FormulaRows, Work: s.FormulaWork}, Sets: s.FormulaSets, Revisions: s.FormulaRevisions, History: s.FormulaHistory,
		Page: s.FormulaPage, Subjects: s.FormulaSubjects, TextBytes: s.FormulaTextBytes, Workspaces: s.FormulaWorkspaces}
}

func formulaImpactBytes(subjects int) int64 {
	parts := (int64(subjects) + formula.PartSize - 1) / formula.PartSize
	return formulaStartMax + formulaHeaderMax + 2*formulaLineOverhead + parts*(formulaPartMax+formulaLineOverhead)
}

func (s AccessSettings) formulaError() string {
	reserve := int64(s.FormulaJournalReserveMiB) * mib
	withdrawals := int64(s.FormulaWorkspaces) * int64(s.FormulaSets) * (formulaCommandMax + formulaLineOverhead)
	switch {
	case reserve < withdrawals:
		return "formula_journal_reserve_mib"
	case reserve+formulaImpactBytes(s.FormulaSubjects)+formulaFixedBytes > int64(s.FormulaJournalMiB)*mib:
		return "formula_journal_mib"
	}
	return ""
}
