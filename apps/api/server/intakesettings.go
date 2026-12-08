package server

import (
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/sourcefile"
)

const (
	IntakeScannerNone      = "none"
	IntakeScannerSynthetic = "synthetic"
)

const (
	sourceArchiveEntries = 1000
	sourceRefusalsKept   = 10000
	sourceCellLimit      = 20000000
	sourceCellBytes      = 32768
	sourceSharedStrings  = 1000000
	candidateChunkRows   = 1000
	intakeListed         = 1000
	intakePageMax        = 100
)

var intakeSettings = []AccessSetting{
	{"intake_max_file_mib", "intake-max-file-mib", "MiB", 64, 1, 4096, func(s *AccessSettings) *int { return &s.IntakeMaxFileMiB }},
	{"intake_max_ratio", "intake-max-ratio", "expanded bytes per stored byte", 20, 1, 1000, func(s *AccessSettings) *int { return &s.IntakeMaxRatio }},
	{"intake_artifacts", "intake-artifacts", "artifacts per workspace", 10000, 1, 1000000, func(s *AccessSettings) *int { return &s.IntakeArtifacts }},
	{"intake_records", "intake-records", "records per workspace", 2000000, 1000, 100000000, func(s *AccessSettings) *int { return &s.IntakeRecords }},
	{"intake_chunk_rows", "intake-chunk-rows", "records per chunk", 10000, candidateChunkRows, 1000000, func(s *AccessSettings) *int { return &s.IntakeChunkRows }},
	{"intake_manifests", "intake-manifests", "manifests per subject", 1000, 1, 100000, func(s *AccessSettings) *int { return &s.IntakeManifests }},
	{"intake_artifacts_total", "intake-artifacts-total", "artifacts in the installation", 100000, 1, 100000000, func(s *AccessSettings) *int { return &s.IntakeArtifactsTotal }},
	{"intake_records_total", "intake-records-total", "records in the installation", 20000000, 1000, 1000000000, func(s *AccessSettings) *int { return &s.IntakeRecordsTotal }},
	{"intake_unsealed_days", "intake-unsealed-days", "days", 30, 1, 365, func(s *AccessSettings) *int { return &s.IntakeUnsealedDays }},
	{"intake_retention_days", "intake-retention-days", "days", 3650, 30, 36500, func(s *AccessSettings) *int { return &s.IntakeRetentionDays }},
	{"intake_refusal_days", "intake-refusal-days", "days", 30, 1, 365, func(s *AccessSettings) *int { return &s.IntakeRefusalDays }},
	{"intake_concurrent_checks", "intake-concurrent-checks", "files checked at once", 2, 1, 64, func(s *AccessSettings) *int { return &s.IntakeConcurrentChecks }},
	{"intake_block_behind", "intake-block-behind", "0 or 1", 1, 0, 1, func(s *AccessSettings) *int { return &s.IntakeBlockBehind }},
	{"intake_block_same_bytes", "intake-block-same-bytes", "0 or 1", 1, 0, 1, func(s *AccessSettings) *int { return &s.IntakeBlockSameBytes }},
	{"intake_journal_max_mib", "intake-journal-max-mib", "MiB", 256, 1, 4096, func(s *AccessSettings) *int { return &s.IntakeJournalMiB }},
	{"intake_admit_unscanned", "intake-admit-unscanned", "0 or 1", 0, 0, 1, func(s *AccessSettings) *int { return &s.IntakeAdmitUnscanned }},
}

func IntakeSettingList() []AccessSetting { return append([]AccessSetting(nil), intakeSettings...) }

func (s AccessSettings) intakeError() string {
	switch {
	case s.IntakeArtifactsTotal < s.IntakeArtifacts:
		return "intake_artifacts_total"
	case s.IntakeRecordsTotal < s.IntakeRecords:
		return "intake_records_total"
	case s.IntakeRecords < s.IntakeChunkRows:
		return "intake_chunk_rows"
	}
	return ""
}

func candidatePage(limits normalize.Limits) int {
	return min(limits.Page, intakePageMax)
}

func (s AccessSettings) intakeLimits(page int) intake.Limits {
	return intake.Limits{MaxSize: int64(s.IntakeMaxFileMiB) * mib, MaxRatio: int64(s.IntakeMaxRatio), Chunks: s.IntakeRecords, ChunkRecords: s.IntakeChunkRows,
		Artifacts: s.IntakeArtifacts, Records: s.IntakeRecords, Manifests: s.IntakeManifests, Page: page, Listed: intakeListed,
		TotalArtifacts: s.IntakeArtifactsTotal, TotalRecords: s.IntakeRecordsTotal, AllowBehind: s.IntakeBlockBehind == 0, AllowSameBytes: s.IntakeBlockSameBytes == 0,
		VMHistoryArtifacts: s.VMHistoryArtifacts, AdmitUnscanned: s.IntakeAdmitUnscanned == 1}
}

func (s AccessSettings) sourceFileLimits() sourcefile.Limits {
	size := int64(s.IntakeMaxFileMiB) * mib
	return sourcefile.Limits{MaxSize: size, MaxRatio: int64(s.IntakeMaxRatio), MaxExpanded: 4 * size, Entries: sourceArchiveEntries, Concurrent: s.IntakeConcurrentChecks,
		Refusals: sourceRefusalsKept, RefusalKeep: time.Duration(s.IntakeRefusalDays) * 24 * time.Hour,
		Rows: s.IntakeRecords, Cells: sourceCellLimit, CellBytes: sourceCellBytes, SharedStrings: sourceSharedStrings, SheetBytes: 4 * size}
}

func intakeScanner(choice, seed string) (sourcefile.Scanner, error) {
	switch {
	case choice == IntakeScannerNone, choice == "" && seed != SeedSample:
		return nil, nil
	case choice == IntakeScannerSynthetic && seed == SeedSample, choice == "" && seed == SeedSample:
		return sourcefile.Synthetic{}, nil
	}
	return nil, settingError("intake_scanner")
}

func intakeAdmission(settings AccessSettings, seed string) error {
	if settings.IntakeAdmitUnscanned != 0 && seed == SeedSample {
		return settingError("intake_admit_unscanned")
	}
	return nil
}
