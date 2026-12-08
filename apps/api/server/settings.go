package server

import (
	"fmt"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/accesschange"
	"github.com/myblueton-sw/hybrid_billing/modules/bulkrevoke"
	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
)

const (
	SourceDefault   = "default"
	SourceStartFlag = "start_flag"
	SourceFixed     = "fixed"
)

type AccessSettings struct {
	RequestHours            int
	PendingPerProposer      int
	PendingPerWorkspace     int
	EndedKept               int
	RevocationsKept         int
	EndedShown              int
	LedgerMaxMiB            int
	Given                   map[string]bool
	AcceptNewLedger         bool
	AcceptTrustReset        bool
	CarryTrustFrom          string
	TrustGeneration         uint64
	RolePeriodMaxDays       int
	ClockSkewHours          int
	RoleWarningDays         int
	BulkMaxTargets          int
	BulkMaxMatching         int
	BulkRetainedMax         int
	BulkMinutes             int
	BulkPending             int
	BulkKept                int
	TargetListMax           int
	TargetListChange        int
	TargetListOpen          int
	TargetListCapacity      int
	TargetListMinutes       int
	UserFilterScan          int
	UserCountScan           int
	SessionQueryPage        int
	SessionQueryScan        int
	SessionQuerySeconds     int
	SessionSelectionPending int
	SessionSelectionTargets int
	SessionRecordBudget     int
	ClockBase               string
	HistoryDays             int
	HistoryMaxMiB           int
	HistoryClockGap         int
	AcceptShortening        int
	AcceptHistoryClock      string
	ReleaseMarker           string
	ReleaseReason           string
	CredentialOverlap       int
	CredentialOverlapMax    int

	ServicePurposeBytes        int
	ServiceDeclarationScopes   int
	ServiceDeclarationVersions int

	ServiceQueryPage      int
	ServiceQueryScan      int
	ServiceQuerySeconds   int
	CredentialWarningDays int

	JobLeaseSeconds       int
	JobLeaseLifeMinutes   int
	JobRetryAttempts      int
	JobBackoffBaseSeconds int
	JobBackoffCapSeconds  int
	JobQueueDelaySeconds  int
	JobRetentionDays      int
	JobTerminalKept       int
	JobChangeRing         int
	JobUnknownDisplay     string

	EventWorkspaces int
	EventCapacity   int
	OutboxStagedMax int
	JobLaneRetryMax int

	InboxRetentionHours int
	InboxSources        int
	InboxSeen           int
	InboxRevisions      int

	ERPObservationDays  int
	ERPObservations     int
	ERPReconcileSeconds int
	ERPReconcileBatch   int

	EvidenceRetentionDays int
	EvidenceRecheckHours  int
	EvidenceWorkspaces    int
	EvidenceArtifacts     int
	EvidenceBundles       int
	EvidenceHolds         int
	EvidenceGaps          int
	EvidenceStoreMiB      int
	EvidenceRecordDays    int
	EvidenceTombstones    int
	EvidenceRequiredRoles string
	EvidenceOpenGaps      string
	EvidenceHoldCopy      string

	ConnectorCallsPerMinute   int
	ConnectorConcurrency      int
	ConnectorCallBudget       int
	ConnectorMaxWaitSeconds   int
	ConnectorEvidenceDays     int
	ConnectorValidateAttempts int
	ConnectorCapabilities     int
	ConnectorCollections      int
	ConnectorParts            int
	ConnectorPages            int
	ConnectorJournalMiB       int
	ConnectorPushSkewSeconds  int
	ConnectorKeyLifeDays      int
	ConnectorCountStale       int
	ConnectorCountWithdrawn   int
	ConnectorRetentionDays    int
	ConnectorSubjectKey       string

	IntakeMaxFileMiB       int
	IntakeMaxRatio         int
	IntakeArtifacts        int
	IntakeRecords          int
	IntakeChunkRows        int
	IntakeManifests        int
	IntakeArtifactsTotal   int
	IntakeRecordsTotal     int
	IntakeUnsealedDays     int
	IntakeRetentionDays    int
	IntakeRefusalDays      int
	IntakeConcurrentChecks int
	IntakeBlockBehind      int
	IntakeBlockSameBytes   int
	IntakeJournalMiB       int
	IntakeAdmitUnscanned   int

	NormalizeRuns          int
	NormalizeRunRows       int
	NormalizeWorkspaceRows int
	NormalizeWorkspaces    int
	NormalizeRowsTotal     int
	NormalizeInputDigits   int
	NormalizeInputScale    int
	NormalizeJournalMiB    int
	NormalizeRetentionDays int
	NormalizeDiscardedDays int
	NormalizeSyncRows      int
	NormalizeSyncMiB       int
	RoleSetupDays          int
	RoleReaderDays         int
	ReconcileRuns          int
	ReconcileWorkspaces    int
	ReconcileParts         int
	ReconcileLines         int
	ReconcileRunsTotal     int
	ReconcileSyncRows      int
	ReconcileJournalMiB    int
	ReconcileRetentionDays int
	VMSources              int
	VMAssets               int
	VMSpans                int
	VMPlacements           int
	VMCounters             int
	VMReadings             int
	VMBatch                int
	VMPage                 int
	VMMaxPeriodDays        int
	VMMaxGapSeconds        int
	VMWorkspaces           int
	VMHistoryArtifacts     int
	VMHistoryJournalMiB    int
	VMWorkspaceJournalMiB  int
	VMIntakeJournalShare   int
	VMConnectorShare       int
	VMQuantityVMDays       int
	VMEnergyHostDays       int
	EnergyUses             int
	EnergyUseJournalMiB    int

	ContractWorkspaces        int
	ContractContracts         int
	ContractWrites            int
	ContractReserve           int
	ContractBatch             int
	ContractRevisions         int
	ContractProposals         int
	ContractJournalMiB        int
	ContractJournalReserveMiB int

	FXKeys              int
	FXRevisions         int
	FXAttempts          int
	FXPolicies          int
	FXVersions          int
	FXCalendars         int
	FXHolidays          int
	FXNeeds             int
	FXSnapshots         int
	FXLines             int
	FXDigits            int
	FXPage              int
	FXJournalMiB        int
	FXJournalReserveMiB int
	FXWorkspaces        int
	FXDeviationBPS      int
	FXLookbackDays      int
	FXOffsetMinutes     int
	FXCurrencyQuanta    string
	FXBooksCurrency     string
	FXProvider          string
	FXOwnerDecisions    string
	FXFetchInterval     int
	FXFetchBackoff      int
	FXFetchPairs        int
	FXFetchTimeout      int

	FormulaWorkspaces        int
	FormulaSets              int
	FormulaRevisions         int
	FormulaVariables         int
	FormulaFormulas          int
	FormulaNodes             int
	FormulaDepth             int
	FormulaDigits            int
	FormulaRows              int
	FormulaWork              int
	FormulaTextBytes         int
	FormulaHistory           int
	FormulaSubjects          int
	FormulaPage              int
	FormulaJournalMiB        int
	FormulaJournalReserveMiB int

	PricingWorkspaces        int
	PricingRecords           int
	PricingVersions          int
	RatingTypes              string
	RatingDiscounts          int
	PricingJournalMiB        int
	PricingJournalReserveMiB int

	ClaimsContracts         int
	ClaimsApplications      int
	ClaimsSources           int
	ClaimsReversals         int
	ClaimsBatch             int
	ClaimsHolds             int
	ClaimsDismissals        int
	ClaimsWorkspaces        int
	ClaimsJournalMiB        int
	ClaimsJournalReserveMiB int
}

type AccessSetting struct {
	Name    string
	Flag    string
	Unit    string
	Default int
	Min     int
	Max     int
	field   func(*AccessSettings) *int
}

func (a AccessSetting) Set(s *AccessSettings, value int) { *a.field(s) = value }

func (a AccessSetting) Value(s AccessSettings) int { return *a.field(&s) }

var accessSettings = []AccessSetting{
	{"access_request_hours", "access-request-hours", "hours", 168, 1, 720, func(s *AccessSettings) *int { return &s.RequestHours }},
	{"access_pending_per_proposer", "access-pending-per-proposer", "requests", 25, 1, 100, func(s *AccessSettings) *int { return &s.PendingPerProposer }},
	{"access_pending_per_workspace", "access-pending-per-workspace", "requests", 200, 1, 1000, func(s *AccessSettings) *int { return &s.PendingPerWorkspace }},
	{"access_ended_kept", "access-ended-kept", "requests", 1000, 50, 10000, func(s *AccessSettings) *int { return &s.EndedKept }},
	{"access_revocations_kept", "access-revocations-kept", "revocations", 1000, 50, 10000, func(s *AccessSettings) *int { return &s.RevocationsKept }},
	{"access_ended_shown", "access-ended-shown", "requests", 50, 1, 200, func(s *AccessSettings) *int { return &s.EndedShown }},
	{"decision_ledger_max_mib", "decision-ledger-max-mib", "MiB", 256, 1, 4096, func(s *AccessSettings) *int { return &s.LedgerMaxMiB }},
}

var identitySettings = []AccessSetting{
	{"role_period_max_days", "role-period-max-days", "days", 366, 1, 3660, func(s *AccessSettings) *int { return &s.RolePeriodMaxDays }},
	{"clock_skew_tolerance_hours", "clock-skew-tolerance-hours", "hours", 24, 1, 720, func(s *AccessSettings) *int { return &s.ClockSkewHours }},
	{"role_period_warning_days", "role-period-warning-days", "days", 14, 1, 90, func(s *AccessSettings) *int { return &s.RoleWarningDays }},
	{"bulk_revocation_max_targets", "bulk-revocation-max-targets", "people", 500, 1, 5000, func(s *AccessSettings) *int { return &s.BulkMaxTargets }},
	{"bulk_revocation_max_matching", "bulk-revocation-max-matching", "people", 5000, 1, 100000, func(s *AccessSettings) *int { return &s.BulkMaxMatching }},
	{"bulk_revocation_manifest_minutes", "bulk-revocation-manifest-minutes", "minutes", 30, 5, 1440, func(s *AccessSettings) *int { return &s.BulkMinutes }},
	{"bulk_revocation_pending", "bulk-revocation-pending", "lists", 20, 1, 200, func(s *AccessSettings) *int { return &s.BulkPending }},
	{"bulk_revocation_jobs_kept", "bulk-revocation-jobs-kept", "jobs", 100, 10, 1000, func(s *AccessSettings) *int { return &s.BulkKept }},
	{"bulk_revocation_retained_people_max", "bulk-revocation-retained-people-max", "people", 1100000, 10000, 20000000, func(s *AccessSettings) *int { return &s.BulkRetainedMax }},
}

var userSettings = []AccessSetting{
	{"user_filter_scan", "user-filter-scan", "people", 1000, 100, 10000, func(s *AccessSettings) *int { return &s.UserFilterScan }},
	{"user_count_scan", "user-count-scan", "people", 20000, 1000, 100000, func(s *AccessSettings) *int { return &s.UserCountScan }},
}

var historySettings = []AccessSetting{
	{"access_history_days", "access-history-days", "days", 90, 1, 1095, func(s *AccessSettings) *int { return &s.HistoryDays }},
	{"access_history_max_mib", "access-history-max-mib", "MiB", 256, 16, 1024, func(s *AccessSettings) *int { return &s.HistoryMaxMiB }},
	{"access_history_clock_gap_days", "access-history-clock-gap", "days", 7, 1, 365, func(s *AccessSettings) *int { return &s.HistoryClockGap }},
}

var credentialSettings = []AccessSetting{
	{"credential_overlap_minutes", "credential-overlap-minutes", "minutes", 1440, 10, 43200, func(s *AccessSettings) *int { return &s.CredentialOverlap }},
	{"credential_overlap_max_minutes", "credential-overlap-max-minutes", "minutes", 10080, 10, 43200, func(s *AccessSettings) *int { return &s.CredentialOverlapMax }},
}

var jobSettings = []AccessSetting{
	{"job_lease_seconds", "job-lease-seconds", "seconds", 30, 5, 600, func(s *AccessSettings) *int { return &s.JobLeaseSeconds }},
	{"job_lease_life_minutes", "job-lease-life-minutes", "minutes", 60, 1, 1440, func(s *AccessSettings) *int { return &s.JobLeaseLifeMinutes }},
	{"job_retry_attempts", "job-retry-attempts", "attempts", 3, 1, jobAttemptsMax, func(s *AccessSettings) *int { return &s.JobRetryAttempts }},
	{"job_backoff_base_seconds", "job-backoff-base-seconds", "seconds", 1, 1, 300, func(s *AccessSettings) *int { return &s.JobBackoffBaseSeconds }},
	{"job_backoff_cap_seconds", "job-backoff-cap-seconds", "seconds", 10, 1, 3600, func(s *AccessSettings) *int { return &s.JobBackoffCapSeconds }},
	{"job_queue_delay_target_seconds", "job-queue-delay-target-seconds", "seconds", 300, 10, 86400, func(s *AccessSettings) *int { return &s.JobQueueDelaySeconds }},
	{"job_terminal_retention_days", "job-terminal-retention-days", "days", 30, 1, 3650, func(s *AccessSettings) *int { return &s.JobRetentionDays }},
	{"job_terminal_kept", "job-terminal-kept", "jobs", 100, 1, 10000, func(s *AccessSettings) *int { return &s.JobTerminalKept }},
	{"job_change_ring", "job-change-ring", "changes", 100000, 1000, 10000000, func(s *AccessSettings) *int { return &s.JobChangeRing }},
}

var eventSettings = []AccessSetting{
	{"event_workspaces", "event-workspaces", "workspaces", 16, 1, 1000, func(s *AccessSettings) *int { return &s.EventWorkspaces }},
	{"event_capacity", "event-capacity", "events per workspace", 10000, 100, 1000000, func(s *AccessSettings) *int { return &s.EventCapacity }},
	{"outbox_staged_max", "outbox-staged-max", "entries per workspace", 1000, 10, 100000, func(s *AccessSettings) *int { return &s.OutboxStagedMax }},
	{"job_lane_retry_max", "job-lane-retry-max", "changes per workspace", 1000, 10, 100000, func(s *AccessSettings) *int { return &s.JobLaneRetryMax }},
	{"event_inbox_retention_hours", "event-inbox-retention-hours", "hours", 72, 1, 720, func(s *AccessSettings) *int { return &s.InboxRetentionHours }},
	{"event_inbox_sources", "event-inbox-sources", "sources per workspace", 16, 1, 10000, func(s *AccessSettings) *int { return &s.InboxSources }},
	{"event_inbox_seen", "event-inbox-seen", "event ids per workspace", 100000, 100, 10000000, func(s *AccessSettings) *int { return &s.InboxSeen }},
	{"event_inbox_revisions", "event-inbox-revisions", "subjects per workspace", 100000, 100, 10000000, func(s *AccessSettings) *int { return &s.InboxRevisions }},
}

var erpSettings = []AccessSetting{
	{"erp_observation_retention_days", "erp-observation-retention-days", "days", 90, 1, 3650, func(s *AccessSettings) *int { return &s.ERPObservationDays }},
	{"erp_observations", "erp-observations", "observations per workspace", 100000, 100, 10000000, func(s *AccessSettings) *int { return &s.ERPObservations }},
	{"erp_reconcile_round_seconds", "erp-reconcile-round-seconds", "seconds", 60, 10, 3600, func(s *AccessSettings) *int { return &s.ERPReconcileSeconds }},
	{"erp_reconcile_batch", "erp-reconcile-batch", "submissions per connection", 50, 1, 1000, func(s *AccessSettings) *int { return &s.ERPReconcileBatch }},
}

const (
	JobUnknownAlways   = "always"
	JobUnknownWhenIdle = "when_idle"
)

const (
	ClockBaseLedger = "ledger"
	ClockBaseWall   = "wall"
)

func AccessSettingList() []AccessSetting { return append([]AccessSetting(nil), accessSettings...) }

func IdentitySettingList() []AccessSetting { return append([]AccessSetting(nil), identitySettings...) }

func UserSettingList() []AccessSetting { return append([]AccessSetting(nil), userSettings...) }

func HistorySettingList() []AccessSetting { return append([]AccessSetting(nil), historySettings...) }

func CredentialSettingList() []AccessSetting {
	return append([]AccessSetting(nil), credentialSettings...)
}

func settingGroups() [][]AccessSetting {
	return [][]AccessSetting{accessSettings, identitySettings, targetListSettings, userSettings, historySettings, sessionQuerySettings, sessionSelectionSettings, serviceDeclarationSettings, serviceQuerySettings, credentialSettings, jobSettings, eventSettings, erpSettings, evidenceSettings, connectorSettings, intakeSettings, normalizeSettings, sourceRoleSettings, reconcileSettings, vmhistorySettings, energyUseSettings, contractSettings, fxSettings, formulaSettings, pricingSettings, claimsSettings}
}

func allSettings() []AccessSetting {
	out := []AccessSetting{}
	for _, group := range settingGroups() {
		out = append(out, group...)
	}
	return out
}

func AllAccessSettingList() []AccessSetting { return allSettings() }

func DefaultAccessSettings() AccessSettings {
	s := AccessSettings{Given: map[string]bool{}, JobUnknownDisplay: JobUnknownAlways, EvidenceRequiredRoles: defaultEvidenceRoles(), EvidenceOpenGaps: string(evidence.BindGaps), EvidenceHoldCopy: string(evidence.CopyOnHold), FXCurrencyQuanta: FXDefaultQuanta, FXProvider: FXProviderOff, FXOwnerDecisions: FXOwnerDecisionsPending, RatingTypes: PricingDefaultTypes(), ConnectorSubjectKey: string(connectors.KeySource)}
	for _, a := range allSettings() {
		a.Set(&s, a.Default)
	}
	return s
}

func numbersZero(s AccessSettings, list []AccessSetting) bool {
	for _, a := range list {
		if a.Value(s) != 0 {
			return false
		}
	}
	return true
}

func (s AccessSettings) withDefaults() AccessSettings {
	out := DefaultAccessSettings()
	for _, group := range settingGroups() {
		if !numbersZero(s, group) {
			for _, a := range group {
				a.Set(&out, a.Value(s))
			}
		}
	}
	if s.Given != nil {
		out.Given = s.Given
	}
	out.AcceptNewLedger, out.AcceptTrustReset, out.CarryTrustFrom, out.TrustGeneration, out.ClockBase = s.AcceptNewLedger, s.AcceptTrustReset, s.CarryTrustFrom, s.TrustGeneration, s.ClockBase
	out.AcceptShortening, out.AcceptHistoryClock, out.ReleaseMarker, out.ReleaseReason = s.AcceptShortening, s.AcceptHistoryClock, s.ReleaseMarker, s.ReleaseReason
	if s.JobUnknownDisplay != "" {
		out.JobUnknownDisplay = s.JobUnknownDisplay
	}
	out = out.vmStatementBounds()
	out.FXOffsetMinutes = s.FXOffsetMinutes
	if s.FXCurrencyQuanta != "" {
		out.FXCurrencyQuanta = s.FXCurrencyQuanta
	}
	for _, text := range []struct{ from, to *string }{{&s.EvidenceRequiredRoles, &out.EvidenceRequiredRoles}, {&s.EvidenceOpenGaps, &out.EvidenceOpenGaps}, {&s.EvidenceHoldCopy, &out.EvidenceHoldCopy}, {&s.ConnectorSubjectKey, &out.ConnectorSubjectKey}, {&s.FXProvider, &out.FXProvider}, {&s.FXOwnerDecisions, &out.FXOwnerDecisions}, {&s.FXBooksCurrency, &out.FXBooksCurrency}, {&s.RatingTypes, &out.RatingTypes}} {
		if *text.from != "" {
			*text.to = *text.from
		}
	}
	return out
}

func settingError(name string) error { return fmt.Errorf("%w: %s", ErrConfig, name) }

func (s AccessSettings) validate() error {
	for _, a := range allSettings() {
		if v := a.Value(s); v < a.Min || v > a.Max {
			return fmt.Errorf("%w: %d is outside %d to %d: %s", ErrConfig, v, a.Min, a.Max, a.Name)
		}
	}
	if name := s.evidenceTextError(); name != "" {
		return settingError(name)
	}
	if name := s.intakeError(); name != "" {
		return settingError(name)
	}
	if name := s.normalizeError(); name != "" {
		return settingError(name)
	}
	if name := s.reconcileError(); name != "" {
		return settingError(name)
	}
	if name := s.contractError(); name != "" {
		return settingError(name)
	}
	if name := s.formulaError(); name != "" {
		return settingError(name)
	}
	if err := s.vmHistoryStartError(); err != nil {
		return err
	}
	if name := s.vmSharedJournalError(); name != "" {
		return settingError(name)
	}
	if name := s.fxError(); name != "" {
		return settingError(name)
	}
	if name := s.pricingError(); name != "" {
		return settingError(name)
	}
	if name := s.claimsError(); name != "" {
		return settingError(name)
	}
	switch {
	case s.SessionRecordBudget < 1+3*s.SessionSelectionTargets:
		return settingError("session_record_references")
	case s.PendingPerWorkspace < s.PendingPerProposer:
		return settingError("access_pending_per_workspace")
	case s.EndedShown > s.EndedKept:
		return settingError("access_ended_shown")
	case s.RoleWarningDays > s.RolePeriodMaxDays:
		return settingError("role_period_warning_days")
	case s.ClockBase != "" && s.ClockBase != ClockBaseLedger && s.ClockBase != ClockBaseWall:
		return settingError("clock_base")
	case s.CredentialOverlapMax < s.CredentialOverlap:
		return settingError("credential_overlap_max_minutes")
	case s.JobBackoffCapSeconds < s.JobBackoffBaseSeconds:
		return settingError("job_backoff_cap_seconds")
	case s.JobLeaseLifeMinutes*60 < s.JobLeaseSeconds:
		return settingError("job_lease_life_minutes")
	case s.JobUnknownDisplay != JobUnknownAlways && s.JobUnknownDisplay != JobUnknownWhenIdle:
		return settingError("job_unknown_display")
	case s.ConnectorSubjectKey != string(connectors.KeySource) && s.ConnectorSubjectKey != string(connectors.KeyConnection):
		return settingError("connector_subject_key")
	case s.BulkMaxMatching < s.BulkMaxTargets:
		return settingError("bulk_revocation_max_matching")
	case s.TargetListCapacity < s.TargetListMax:
		return settingError("target_list_capacity")
	case s.RetainedPeople() > s.BulkRetainedMax:
		return fmt.Errorf("%w: bulk_revocation_retained_people_max %d is below %s = %d", ErrConfig, s.BulkRetainedMax, retainedFormula(s), s.RetainedPeople())
	case s.BulkKept > s.JobTerminalKept:
		return settingError("job_terminal_kept")
	}
	return nil
}

func (s AccessSettings) RetainedPeople() int {
	return (2*s.BulkKept + s.BulkPending) * s.BulkMaxMatching
}

func retainedFormula(s AccessSettings) string {
	return fmt.Sprintf("(2 × bulk_revocation_jobs_kept %d + bulk_revocation_pending %d) × bulk_revocation_max_matching %d", s.BulkKept, s.BulkPending, s.BulkMaxMatching)
}

var settingNotes = map[string]string{
	"job_backoff_cap_seconds":             "; at least job_backoff_base_seconds",
	"job_lease_life_minutes":              "; at least job_lease_seconds",
	"job_terminal_kept":                   "; finished jobs kept per workspace beyond job_terminal_retention_days",
	"bulk_revocation_retained_people_max": "; start is refused when (2 × bulk_revocation_jobs_kept + bulk_revocation_pending) × bulk_revocation_max_matching exceeds it",
	"vm_batch":                            "; start is refused when vm_batch × 256 bytes exceeds half of the journal line limit of 1 MiB",
	"vm_workspace_journal_mib":            "; start is refused when vm_workspace_journal_mib × vm_workspaces exceeds vmhistory_journal_max_mib, or when vm_workspace_journal_mib does not hold one year of vm_sources × 1099349750 bytes (readings, changes, markers, re-collection, daily aggregates, host-day attribution records and sealed statements of a reference source); the refusal names the minimum of both journal settings",
	"intake_vm_history_artifacts":         "; start is refused below vm_sources × 17885, one year of window artifacts",
	"vm_quantity_statement_vm_days":       "; candidate VM-days a quantity statement draft or seal counts before recomputing them under the server lock; above it they are refused (prerequisite_failed for the seal, invalid_request for the draft read); 0 takes the default",
	"vm_energy_statement_host_days":       "; host-days an energy statement draft or seal counts before recomputing them under the server lock; above it they are refused (prerequisite_failed for the seal, invalid_request for the draft read); 0 takes the default",
	"vm_intake_journal_share":             "; one year of VM history must fit: vm_workspaces × vm_sources × 17885 artifacts × 1024 bytes within this percent of intake_journal_max_mib",
	"vm_connector_journal_share":          "; one year of VM history must fit: vm_workspaces × vm_sources × 11534000 bytes within this percent of connector_journal_max_mib",
	"intake_journal_max_mib":              "; start is refused unless one year of VM history fits: vm_workspaces × vm_sources × 17885 artifacts × 1024 bytes within vm_intake_journal_share percent of it",
	"connector_journal_max_mib":           "; start is refused unless one year of VM history fits: vm_workspaces × vm_sources × 11534000 bytes within vm_connector_journal_share percent of it",
	"connector_collections":               "; start is refused below vm_sources × 1095, one year of VM history day collections per workspace",
	"vm_workspaces":                       "; start is refused unless one year of VM history fits within vm_intake_journal_share and vm_connector_journal_share: vm_workspaces × vm_sources × 17885 artifacts × 1024 bytes of intake_journal_max_mib and vm_workspaces × vm_sources × 11534000 bytes of connector_journal_max_mib",
	"vm_sources":                          "; start is refused unless one year of VM history fits within vm_intake_journal_share and vm_connector_journal_share (vm_workspaces × vm_sources × 17885 artifacts × 1024 bytes of intake_journal_max_mib; vm_workspaces × vm_sources × 11534000 bytes of connector_journal_max_mib) and connector_collections is at least vm_sources × 1095, and unless vm_workspace_journal_mib holds one year of vm_sources × 1099349750 bytes (refused as vm_sources)",
	"contract_workspaces":                 "; start is refused when lowered below what the contracts journal holds",
	"contract_contracts":                  "; contracts with a lifecycle or terms; a contract whose terms were proposed keeps its slot even when the proposal was withdrawn or closed and the contract never started; start is refused when lowered below what the contracts journal holds",
	"contract_writes":                     "; start is refused when lowered below what the contracts journal holds",
	"contract_reserve":                    "; start is refused when lowered below what the contracts journal holds",
	"contract_batch":                      "; start is refused when lowered below what the contracts journal holds",
	"contract_revisions":                  "; a terms proposal or approval beyond it is refused",
	"contract_proposals":                  "; proposal and decision records per contract, two held back for each new proposal's decision; start is refused when lowered below what the contracts journal holds; counted in the contracts journal capacity check",
	"contract_journal_mib":                "; start is refused unless contract_workspaces × contract_contracts × ((contract_writes + contract_reserve) × (max(1024 + contract_batch × 512, 4096) + 256) + contract_proposals × (24576 + 256)) bytes, 1 MiB for settings and seed records, and contract_journal_reserve_mib fit within contract_journal_mib",
	"contract_journal_reserve_mib":        "; ordinary contract writes stop this many MiB before contract_journal_mib; start is refused below contract_workspaces × contract_contracts × contract_reserve × (max(1024 + contract_batch × 512, 4096) + 256) bytes",
	"fx_needs":                            "; a snapshot record carries every need, so start is refused unless 4096 + fx_needs × 1024 + 256 bytes fit the journal line limit of 1 MiB",
	"fx_snapshots":                        "; a triggering record carries the mark of every linked snapshot, so start is refused unless 4096 + fx_snapshots × 320 + 256 bytes fit the journal line limit of 1 MiB; start is refused when lowered below what the FX journal holds",
	"fx_journal_mib":                      "; the whole FX journal is replayed at start, so this bounds restart time",
	"fx_workspaces":                       "; FX commands run only in the boot workspace; start is refused when lowered below what the FX journal holds",
	"fx_manual_deviation_bps":             "; a manual or file rate further than this from the feed value of its key, or else from the last approved value on an earlier date, is refused and cannot be approved",
	"fx_fetch_lookback_days":              "; how many days before a manual or file rate's date are searched for an approved reference when its key has no feed value",
	"fx_journal_reserve_mib":              "; ordinary FX records stop this many MiB before fx_journal_mib; snapshot withdrawals, cleared and stale marks may use it; below fx_journal_mib",
	"org_hierarchy_depth":                 "; ancestors on a dated hierarchy chain; 2 allows account → unit → legal entity and refuses account → unit → unit → legal entity",
}

func SettingNote(name string) string {
	if note, ok := claimsNotes[name]; ok {
		return note
	}
	return settingNotes[name]
}

func (s AccessSettings) limits() accesschange.Limits {
	return accesschange.Limits{Lifetime: time.Duration(s.RequestHours) * time.Hour, PerProposer: s.PendingPerProposer, PerWorkspace: s.PendingPerWorkspace,
		EndedKept: s.EndedKept, RevocationsKept: s.RevocationsKept}
}

func (s AccessSettings) bulkLimits() bulkrevoke.Limits {
	return bulkrevoke.Limits{MaxTargets: s.BulkMaxTargets, MaxMatching: s.BulkMaxMatching, Pending: s.BulkPending, Kept: s.BulkKept, Lifetime: time.Duration(s.BulkMinutes) * time.Minute}
}

type settingRow struct {
	Name    string `json:"name"`
	Value   int    `json:"value"`
	Unit    string `json:"unit"`
	Default int    `json:"default"`
	Min     int    `json:"min"`
	Max     int    `json:"max"`
	Source  string `json:"source"`
}

func (s *Server) settingRows() []settingRow { return s.rowsOf(accessSettings) }

func (s *Server) bulkSettingRows() []settingRow {
	return append(s.rowsOf(identitySettings), s.rowsOf(userSettings)...)
}

func (s *Server) rowsOf(list []AccessSetting) []settingRow {
	out := []settingRow{}
	for _, a := range list {
		source := SourceDefault
		if s.cfg.Access.Given[a.Name] {
			source = SourceStartFlag
		}
		out = append(out, settingRow{Name: a.Name, Value: a.Value(s.cfg.Access), Unit: a.Unit, Default: a.Default, Min: a.Min, Max: a.Max, Source: source})
	}
	return out
}

var sessionQuerySettings = []AccessSetting{
	{"session_query_page_size", "session-query-page-size", "rows", 50, 1, 100, func(s *AccessSettings) *int { return &s.SessionQueryPage }},
	{"session_query_scan", "session-query-scan", "sessions", 1000, 100, 10000, func(s *AccessSettings) *int { return &s.SessionQueryScan }},
	{"session_query_lifetime_seconds", "session-query-lifetime-seconds", "seconds", 300, 30, 3600, func(s *AccessSettings) *int { return &s.SessionQuerySeconds }},
}

func SessionQuerySettingList() []AccessSetting {
	return append([]AccessSetting(nil), sessionQuerySettings...)
}

var sessionSelectionSettings = []AccessSetting{
	{"session_selection_pending", "session-selection-pending", "views per caller", 2, 1, 8, func(s *AccessSettings) *int { return &s.SessionSelectionPending }},
	{"session_selection_max_targets", "session-selection-max-targets", "targets", 10000, 64, 10000, func(s *AccessSettings) *int { return &s.SessionSelectionTargets }},
	{"session_record_references", "session-record-references", "references", 50000, 256, 1000000, func(s *AccessSettings) *int { return &s.SessionRecordBudget }},
}

func SessionSelectionSettingList() []AccessSetting {
	return append([]AccessSetting(nil), sessionSelectionSettings...)
}
