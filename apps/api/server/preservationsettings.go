package server

import (
	"slices"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencestore"
)

const (
	evidenceInstances   = 8
	evidenceItems       = 1100
	evidenceHoldBundles = 1000
	evidenceRestricted  = 10000
	preservationPage    = 100
	evidenceListed      = 100
)

var evidenceSettings = []AccessSetting{
	{"evidence_retention_days", "evidence-retention-days", "days", 3650, 1, 36500, func(s *AccessSettings) *int { return &s.EvidenceRetentionDays }},
	{"evidence_remote_recheck_hours", "evidence-remote-recheck-hours", "hours", evidencestore.DefaultRecheckHours, evidencestore.MinRecheckHours, evidencestore.MaxRecheckHours, func(s *AccessSettings) *int { return &s.EvidenceRecheckHours }},
	{"evidence_workspaces", "evidence-workspaces", "workspaces", 16, 1, 1000, func(s *AccessSettings) *int { return &s.EvidenceWorkspaces }},
	{"evidence_artifacts", "evidence-artifacts", "artifacts per workspace", 100000, 100, 10000000, func(s *AccessSettings) *int { return &s.EvidenceArtifacts }},
	{"evidence_bundles", "evidence-bundles", "bundles per workspace", 10000, 1, 1000000, func(s *AccessSettings) *int { return &s.EvidenceBundles }},
	{"evidence_holds", "evidence-holds", "holds per workspace", 1000, 1, 100000, func(s *AccessSettings) *int { return &s.EvidenceHolds }},
	{"evidence_gaps", "evidence-gaps", "gaps per workspace", 10000, 1, 1000000, func(s *AccessSettings) *int { return &s.EvidenceGaps }},
	{"evidence_store_max_mib", "evidence-store-max-mib", "MiB", evidencestore.DefaultBudgetMiB, evidencestore.MinBudgetMiB, evidencestore.MaxBudgetMiB, func(s *AccessSettings) *int { return &s.EvidenceStoreMiB }},
	{"evidence_record_days", "evidence-record-days", "days", 365, 30, 36500, func(s *AccessSettings) *int { return &s.EvidenceRecordDays }},
	{"evidence_tombstones", "evidence-tombstones", "records", 1000000, 1000, 100000000, func(s *AccessSettings) *int { return &s.EvidenceTombstones }},
}

func EvidenceSettingList() []AccessSetting { return append([]AccessSetting(nil), evidenceSettings...) }

func defaultEvidenceRoles() string {
	var names []string
	for _, kind := range evidence.DefaultConfig().Required {
		names = append(names, string(kind))
	}
	return strings.Join(names, ",")
}

var evidenceKinds = []evidence.Kind{evidence.SourceOriginal, evidence.InputManifest, evidence.Mapping, evidence.Attribution, evidence.Policy, evidence.FX, evidence.Engine, evidence.Module,
	evidence.Result, evidence.Document, evidence.SourceExtraction, evidence.ExtractionVerification}

func evidenceRoles(text string) ([]evidence.Kind, bool) {
	var out []evidence.Kind
	seen := map[evidence.Kind]bool{}
	for _, name := range strings.Split(text, ",") {
		kind := evidence.Kind(name)
		if seen[kind] || !slices.Contains(evidenceKinds, kind) {
			return nil, false
		}
		seen[kind] = true
		out = append(out, kind)
	}
	return out, len(out) > 0
}

func (s AccessSettings) evidenceTextError() string {
	switch {
	case s.EvidenceOpenGaps != string(evidence.BindGaps) && s.EvidenceOpenGaps != string(evidence.RefuseGaps):
		return "evidence_confirm_open_gaps"
	case s.EvidenceHoldCopy != string(evidence.CopyOnHold) && s.EvidenceHoldCopy != string(evidence.ReportOnHold):
		return "evidence_hold_copy"
	}
	if _, ok := evidenceRoles(s.EvidenceRequiredRoles); !ok {
		return "evidence_required_roles"
	}
	return ""
}

func (s AccessSettings) evidenceLimits() evidence.Limits {
	return evidence.Limits{Workspaces: s.EvidenceWorkspaces, Tombstones: s.EvidenceTombstones, RecordDays: s.EvidenceRecordDays, Artifacts: s.EvidenceArtifacts, Bundles: s.EvidenceBundles,
		Holds: s.EvidenceHolds, Gaps: s.EvidenceGaps, Instances: evidenceInstances, Items: evidenceItems, HoldBundles: evidenceHoldBundles, Restricted: evidenceRestricted, Page: preservationPage, Listed: evidenceListed}
}

func (s AccessSettings) evidenceConfig() evidence.Config {
	roles, _ := evidenceRoles(s.EvidenceRequiredRoles)
	return evidence.Config{Required: roles, OpenGaps: evidence.GapRule(s.EvidenceOpenGaps), HoldCopy: evidence.CopyRule(s.EvidenceHoldCopy)}
}
