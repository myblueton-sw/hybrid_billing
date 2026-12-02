package server

import "github.com/myblueton-sw/hybrid_billing/modules/reconcile"

const (
	reconcilePage   = 100
	reconcileListed = 1000
)

var reconcileSettings = []AccessSetting{
	{"reconcile_runs", "reconcile-runs", "runs per workspace", 1000, 10, 100000, func(s *AccessSettings) *int { return &s.ReconcileRuns }},
	{"reconcile_workspaces", "reconcile-workspaces", "workspaces", 1000, 1, 100000, func(s *AccessSettings) *int { return &s.ReconcileWorkspaces }},
	{"reconcile_parts", "reconcile-parts", "parts per run", 10000, 1, 1000000, func(s *AccessSettings) *int { return &s.ReconcileParts }},
	{"reconcile_lines", "reconcile-lines", "lines per run", 1000, 1, 100000, func(s *AccessSettings) *int { return &s.ReconcileLines }},
	{"reconcile_runs_total", "reconcile-runs-total", "runs in the installation", 100000, 10, 10000000, func(s *AccessSettings) *int { return &s.ReconcileRunsTotal }},
	{"reconcile_sync_rows", "reconcile-sync-rows", "rows in one synchronous computation", 10000, 1, 1000000, func(s *AccessSettings) *int { return &s.ReconcileSyncRows }},
	{"reconcile_journal_max_mib", "reconcile-journal-max-mib", "MiB", 256, 1, 4096, func(s *AccessSettings) *int { return &s.ReconcileJournalMiB }},
	{"reconcile_retention_days", "reconcile-retention-days", "days", 3650, 30, 36500, func(s *AccessSettings) *int { return &s.ReconcileRetentionDays }},
}

func ReconcileSettingList() []AccessSetting {
	return append([]AccessSetting(nil), reconcileSettings...)
}

func (s AccessSettings) reconcileError() string {
	if s.ReconcileRunsTotal < s.ReconcileRuns {
		return "reconcile_runs_total"
	}
	return ""
}

func (s AccessSettings) reconcileLimits() reconcile.Limits {
	return reconcile.Limits{Runs: s.ReconcileRuns, Parts: s.ReconcileParts, Lines: s.ReconcileLines, Page: reconcilePage, Listed: reconcileListed,
		Workspaces: s.ReconcileWorkspaces, TotalRuns: s.ReconcileRunsTotal}
}
