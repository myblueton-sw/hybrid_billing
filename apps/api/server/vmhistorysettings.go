package server

import (
	"fmt"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

const (
	vmBatchSanityFactBytes        = 256
	vmStreams                     = 3
	vmCollectionsPerSourceYear    = vmStreams * 365
	vmArtifactsPerSourceYear      = 365 + 8760 + 8760
	vmIntakeBytesPerArtifact      = 1024
	vmConnectorRecordsPerDay      = 70
	vmConnectorBytesPerRecord     = 400
	vmRestartsPerYear             = 365
	vmRestartOpBytes              = 600
	vmIntakeBytesPerSourceYear    = vmArtifactsPerSourceYear * vmIntakeBytesPerArtifact
	vmConnectorBytesPerSourceYear = vmConnectorRecordsPerDay*vmConnectorBytesPerRecord*365 + vmRestartsPerYear*vmStreams*2*vmRestartOpBytes
)

var vmhistorySettings = []AccessSetting{
	{"vm_sources", "vm-sources", "sources per workspace", 1, 1, 55, func(s *AccessSettings) *int { return &s.VMSources }},
	{"vm_assets", "vm-assets", "assets per source", 20000, 10, 1000000, func(s *AccessSettings) *int { return &s.VMAssets }},
	{"vm_spans", "vm-spans", "spans per asset", 2000, 10, 100000, func(s *AccessSettings) *int { return &s.VMSpans }},
	{"vm_placements", "vm-placements", "placements per asset", 2000, 10, 100000, func(s *AccessSettings) *int { return &s.VMPlacements }},
	{"vm_counters", "vm-counters", "counters per asset", 32, 2, 1000, func(s *AccessSettings) *int { return &s.VMCounters }},
	{"vm_readings", "vm-readings", "readings per counter", 200000, 1000, 2000000, func(s *AccessSettings) *int { return &s.VMReadings }},
	{"vm_batch", "vm-batch", "facts per batch and journal record", 2000, 1, 2048, func(s *AccessSettings) *int { return &s.VMBatch }},
	{"vm_page", "vm-page", "items per page", 500, 1, 1000, func(s *AccessSettings) *int { return &s.VMPage }},
	{"vm_max_period_days", "vm-max-period-days", "days", 366, 1, 366, func(s *AccessSettings) *int { return &s.VMMaxPeriodDays }},
	{"vm_max_gap_seconds", "vm-max-gap-seconds", "seconds", 900, 1, 86400, func(s *AccessSettings) *int { return &s.VMMaxGapSeconds }},
	{"vm_workspaces", "vm-workspaces", "workspaces", 2, 1, 4096, func(s *AccessSettings) *int { return &s.VMWorkspaces }},
	{"intake_vm_history_artifacts", "intake-vm-history-artifacts", "window artifacts per workspace", 40000, vmArtifactsPerSourceYear, 1000000, func(s *AccessSettings) *int { return &s.VMHistoryArtifacts }},
	{"vmhistory_journal_max_mib", "vmhistory-journal-max-mib", "MiB", 2112, 1, 4096, func(s *AccessSettings) *int { return &s.VMHistoryJournalMiB }},
	{"vm_workspace_journal_mib", "vm-workspace-journal-mib", "MiB per workspace", 1056, 1, 4096, func(s *AccessSettings) *int { return &s.VMWorkspaceJournalMiB }},
	{"vm_intake_journal_share", "vm-intake-journal-share", "percent of the intake journal", 30, 1, 50, func(s *AccessSettings) *int { return &s.VMIntakeJournalShare }},
	{"vm_connector_journal_share", "vm-connector-journal-share", "percent of the connectors journal", 25, 1, 50, func(s *AccessSettings) *int { return &s.VMConnectorShare }},
	{"vm_quantity_statement_vm_days", "vm-quantity-statement-vm-days", "candidate VM-days per quantity statement", vmhistory.DefaultQuantityVMDays, vmhistory.MinQuantityVMDays,
		vmhistory.MaxQuantityVMDays, func(s *AccessSettings) *int { return &s.VMQuantityVMDays }},
	{"vm_energy_statement_host_days", "vm-energy-statement-host-days", "host-days per energy statement", vmhistory.DefaultEnergyHostDays, vmhistory.MinEnergyHostDays,
		vmhistory.MaxEnergyHostDays, func(s *AccessSettings) *int { return &s.VMEnergyHostDays }},
}

func VMHistorySettingList() []AccessSetting {
	return append([]AccessSetting(nil), vmhistorySettings...)
}

func (s AccessSettings) vmHistoryError() string {
	switch {
	case s.VMBatch*vmBatchSanityFactBytes > appendjournal.MaxLine/2:
		return "vm_batch"
	case s.VMWorkspaceJournalMiB*s.VMWorkspaces > s.VMHistoryJournalMiB:
		return "vm_workspace_journal_mib"
	case s.VMHistoryArtifacts < s.VMSources*vmArtifactsPerSourceYear:
		return "intake_vm_history_artifacts"
	case s.VMSources > 0 && int64(s.VMWorkspaceJournalMiB)*mib*365/(int64(s.VMSources)*vmJournalBytesPerSourceYear) < 365:
		return "vm_sources"
	}
	return ""
}

func (s AccessSettings) vmJournalMinimums() (int64, int64) {
	least := (int64(s.VMSources)*vmJournalBytesPerSourceYear + mib - 1) / mib
	return least, max(least, int64(s.VMWorkspaceJournalMiB)) * int64(s.VMWorkspaces)
}

func (s AccessSettings) vmHistoryStartError() error {
	name := s.vmHistoryError()
	switch name {
	case "":
		return nil
	case "vm_workspace_journal_mib", "vm_sources":
		least, total := s.vmJournalMinimums()
		return fmt.Errorf("%w: vm_workspace_journal_mib %d MiB must be at least %d MiB, one year of vm_sources %d × %d bytes, and vmhistory_journal_max_mib %d MiB at least vm_workspaces %d × %d MiB = %d MiB, within 4096 MiB each (lower vm_sources or vm_workspaces otherwise); refused as %s",
			ErrConfig, s.VMWorkspaceJournalMiB, least, s.VMSources, vmJournalBytesPerSourceYear, s.VMHistoryJournalMiB, s.VMWorkspaces, max(least, int64(s.VMWorkspaceJournalMiB)), total, name)
	}
	return settingError(name)
}

func (s AccessSettings) vmStatementBounds() AccessSettings {
	if s.VMQuantityVMDays == 0 {
		s.VMQuantityVMDays = vmhistory.DefaultQuantityVMDays
	}
	if s.VMEnergyHostDays == 0 {
		s.VMEnergyHostDays = vmhistory.DefaultEnergyHostDays
	}
	return s
}

func vmBound(value, fallback int) int {
	if value == fallback {
		return 0
	}
	return value
}

func (s AccessSettings) vmSources() int64 { return int64(s.VMWorkspaces) * int64(s.VMSources) }

func (s AccessSettings) vmSharedJournalError() string {
	switch {
	case s.ConnectorCollections < s.VMSources*vmCollectionsPerSourceYear:
		return "connector_collections"
	case s.vmIntakeShare().ShareBytes < s.vmIntakeShare().YearNeedBytes:
		return "vm_intake_journal_share"
	case s.vmConnectorShare().ShareBytes < s.vmConnectorShare().YearNeedBytes:
		return "vm_connector_journal_share"
	}
	return ""
}

func (s AccessSettings) vmHistoryLimits() vmhistory.Limits {
	return vmhistory.Limits{Sources: s.VMSources, Assets: s.VMAssets, Spans: s.VMSpans, Counters: s.VMCounters, Readings: s.VMReadings, Batch: s.VMBatch, Page: s.VMPage,
		MaxPeriod: time.Duration(s.VMMaxPeriodDays) * 24 * time.Hour, MaxGap: int64(s.VMMaxGapSeconds), Workspaces: s.VMWorkspaces, Placements: s.VMPlacements,
		QuantityVMDays: vmBound(s.VMQuantityVMDays, vmhistory.DefaultQuantityVMDays), EnergyHostDays: vmBound(s.VMEnergyHostDays, vmhistory.DefaultEnergyHostDays)}
}
