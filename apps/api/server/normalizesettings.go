package server

import "github.com/myblueton-sw/hybrid_billing/modules/normalize"

var normalizeSettings = []AccessSetting{
	{"normalize_runs", "normalize-runs", "runs per workspace", 1000, 1, 100000, func(s *AccessSettings) *int { return &s.NormalizeRuns }},
	{"normalize_run_rows", "normalize-run-rows", "rows per run", 2000000, candidateChunkRows, 100000000, func(s *AccessSettings) *int { return &s.NormalizeRunRows }},
	{"normalize_workspace_rows", "normalize-workspace-rows", "rows per workspace", 20000000, candidateChunkRows, 1000000000, func(s *AccessSettings) *int { return &s.NormalizeWorkspaceRows }},
	{"normalize_workspaces", "normalize-workspaces", "workspaces", 1000, 1, 100000, func(s *AccessSettings) *int { return &s.NormalizeWorkspaces }},
	{"normalize_rows_total", "normalize-rows-total", "rows in the installation", 200000000, candidateChunkRows, 2000000000, func(s *AccessSettings) *int { return &s.NormalizeRowsTotal }},
	{"normalize_input_integer_digits", "normalize-input-integer-digits", "integer digits", 12, 1, 30, func(s *AccessSettings) *int { return &s.NormalizeInputDigits }},
	{"normalize_input_scale", "normalize-input-scale", "fractional digits", 4, 1, 18, func(s *AccessSettings) *int { return &s.NormalizeInputScale }},
	{"normalize_journal_max_mib", "normalize-journal-max-mib", "MiB", 256, 1, 4096, func(s *AccessSettings) *int { return &s.NormalizeJournalMiB }},
	{"normalize_retention_days", "normalize-retention-days", "days", 3650, 30, 36500, func(s *AccessSettings) *int { return &s.NormalizeRetentionDays }},
	{"normalize_discarded_days", "normalize-discarded-days", "days", 90, 1, 3650, func(s *AccessSettings) *int { return &s.NormalizeDiscardedDays }},
	{"normalize_sync_rows", "normalize-sync-rows", "rows in one synchronous run", 50000, 1, 1000000, func(s *AccessSettings) *int { return &s.NormalizeSyncRows }},
	{"normalize_sync_mib", "normalize-sync-mib", "MiB of originals in one synchronous run", 64, 1, 4096, func(s *AccessSettings) *int { return &s.NormalizeSyncMiB }},
}

func NormalizeSettingList() []AccessSetting {
	return append([]AccessSetting(nil), normalizeSettings...)
}

func (s AccessSettings) normalizeError() string {
	switch {
	case s.NormalizeWorkspaceRows < s.NormalizeRunRows:
		return "normalize_workspace_rows"
	case s.NormalizeRowsTotal < s.NormalizeWorkspaceRows:
		return "normalize_rows_total"
	}
	return ""
}

func (s AccessSettings) normalizeLimits() normalize.Limits {
	return normalize.Limits{Targets: 10, Fields: 40, Mappings: 20, Revisions: 20, Runs: s.NormalizeRuns, Chunks: (s.NormalizeRunRows + candidateChunkRows - 1) / candidateChunkRows,
		ChunkRows: candidateChunkRows, Rows: s.NormalizeRunRows, WorkspaceRows: s.NormalizeWorkspaceRows, Workspaces: s.NormalizeWorkspaces, TotalRows: s.NormalizeRowsTotal,
		Cells: 40, Text: 128, Findings: 1000, Unused: 20, Page: 100}
}
