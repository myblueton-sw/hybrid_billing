package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
)

const (
	candidateChunkRows = 1000
	intakeListed       = 1000
	intakePageMax      = 100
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
		TotalArtifacts: s.IntakeArtifactsTotal, TotalRecords: s.IntakeRecordsTotal}
}
