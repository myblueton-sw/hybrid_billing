package server

import (
	"fmt"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

const (
	vmReferenceSeries             = 50
	vmSamplesPerSourceDay         = vmReferenceSeries * 288
	vmReadingJournalBytes         = 120
	vmReadingMemoryBytes          = 400
	vmChangesPerDay               = 200
	vmChangeBytes                 = 300
	vmMarkerBytes                 = 100
	vmRecollectedDays             = 12
	vmRecollectedFacts            = 1100 + vmSamplesPerSourceDay
	vmReadingsPerSourceYear       = vmSamplesPerSourceDay * 365
	vmReferenceHosts              = 50
	vmReferenceVMs                = 500
	vmHostAggregateBytes          = 767
	vmVMAggregateBytes            = 1373
	vmAggregateApprovalBytes      = 112
	vmAggregateFrameBytes         = 2 * vmhistory.RecordFrame
	vmAttributionBytes            = 1300
	vmAttributionBytesPerYear     = vmReferenceHosts * 365 * (vmAttributionBytes + vmhistory.RecordFrame)
	vmAggregateBytesPerSourceYear = vmReferenceHosts*365*(vmHostAggregateBytes+vmAggregateApprovalBytes+vmAggregateFrameBytes) +
		vmReferenceVMs*365*(vmVMAggregateBytes+vmAggregateApprovalBytes+vmAggregateFrameBytes)
	vmEnergyUseRecordBytes        = 650
	vmEnergyUseBytesPerYear       = vmReferenceHosts * 365 * vmEnergyUseRecordBytes
	vmReferenceOrganisations      = 10
	vmEnergyCitationBytes         = 155
	vmQuantityRunBytes            = 240
	vmStatementEnvelopeBytes      = 400
	vmQuantityClaimMemoryBytes    = 180
	vmStatementBytesPerSourceYear = vmReferenceOrganisations*vmReferenceHosts*365*vmEnergyCitationBytes + vmReferenceVMs*12*vmQuantityRunBytes +
		2*vmReferenceOrganisations*12*vmStatementEnvelopeBytes
	vmClaimMemoryPerSourceYear  = vmReferenceVMs * 365 * vmQuantityClaimMemoryBytes
	vmJournalBytesPerSourceYear = vmReadingsPerSourceYear*vmReadingJournalBytes + vmChangesPerDay*vmChangeBytes*365 + vmArtifactsPerSourceYear*2*vmMarkerBytes +
		vmRecollectedDays*vmRecollectedFacts*vmMarkerBytes + vmAggregateBytesPerSourceYear + vmAttributionBytesPerYear + vmStatementBytesPerSourceYear
)

var vmCapacitySettings = []string{"vm_workspace_journal_mib", "intake_vm_history_artifacts", "connector_collections", "vm_intake_journal_share", "vm_connector_journal_share",
	"intake_journal_max_mib", "connector_journal_max_mib", "energy_uses", "energyuse_journal_mib"}

type VMJournalShare struct {
	Percent       int   `json:"percent,omitempty"`
	BoundBytes    int64 `json:"bound_bytes,omitempty"`
	ShareBytes    int64 `json:"share_bytes,omitempty"`
	YearNeedBytes int64 `json:"year_need_bytes,omitempty"`
}

type VMEnergyUseCapacity struct {
	JournalBoundBytes      int64 `json:"journal_bound_bytes,omitempty"`
	JournalBytes           int64 `json:"journal_bytes,omitempty"`
	JournalMeasured        bool  `json:"journal_measured,omitempty"`
	UsesPerWorkspace       int   `json:"uses_per_workspace,omitempty"`
	ActiveUses             int   `json:"active_uses,omitempty"`
	ReleasedUses           int   `json:"released_uses,omitempty"`
	SourceYearJournalBytes int64 `json:"source_year_journal_bytes,omitempty"`
}

type VMHistoryCapacity struct {
	JournalBoundBytes      int64               `json:"journal_bound_bytes,omitempty"`
	WorkspaceBudgetBytes   int64               `json:"workspace_budget_bytes,omitempty"`
	WorkspaceCap           int                 `json:"workspace_cap,omitempty"`
	Workspaces             int                 `json:"workspaces,omitempty"`
	JournalBytes           int64               `json:"journal_bytes,omitempty"`
	JournalMeasured        bool                `json:"journal_measured,omitempty"`
	HeldReadings           int64               `json:"held_readings,omitempty"`
	HeldReadingBytes       int64               `json:"held_reading_bytes,omitempty"`
	HeldProposals          int                 `json:"held_proposals,omitempty"`
	SourceYearJournalBytes int64               `json:"source_year_journal_bytes,omitempty"`
	StatementBytes         int64               `json:"statement_source_year_bytes,omitempty"`
	ClaimMemoryBytes       int64               `json:"claim_memory_source_year_bytes,omitempty"`
	QuantityVMDays         int                 `json:"quantity_statement_vm_days,omitempty"`
	EnergyHostDays         int                 `json:"energy_statement_host_days,omitempty"`
	ExhaustionDays         int64               `json:"exhaustion_days,omitempty"`
	IntakeShare            VMJournalShare      `json:"intake_share,omitempty"`
	ConnectorShare         VMJournalShare      `json:"connector_share,omitempty"`
	EnergyUse              VMEnergyUseCapacity `json:"energy_use,omitempty"`
	Alert                  string              `json:"alert,omitempty"`
}

func journalShare(percent, boundMiB int, need int64) VMJournalShare {
	bound := int64(boundMiB) * mib
	return VMJournalShare{Percent: percent, BoundBytes: bound, ShareBytes: bound * int64(percent) / 100, YearNeedBytes: need}
}

func (s AccessSettings) vmIntakeShare() VMJournalShare {
	return journalShare(s.VMIntakeJournalShare, s.IntakeJournalMiB, s.vmSources()*vmIntakeBytesPerSourceYear)
}

func (s AccessSettings) vmConnectorShare() VMJournalShare {
	return journalShare(s.VMConnectorShare, s.ConnectorJournalMiB, s.vmSources()*vmConnectorBytesPerSourceYear)
}

func vmCapacityAlert() string {
	return fmt.Sprintf("vm history capacity_exhausted: raise %s in the installation settings within vmhistory_journal_max_mib (at most 4096 MiB) and restart; beyond 4096 MiB nothing clears it until retention (D06) is decided",
		strings.Join(vmCapacitySettings, ", "))
}

func (s AccessSettings) vmHistoryCapacity(admitted int, held []vmhistory.Held) VMHistoryCapacity {
	out := VMHistoryCapacity{JournalBoundBytes: int64(s.VMHistoryJournalMiB) * mib, WorkspaceBudgetBytes: int64(s.VMWorkspaceJournalMiB) * mib, WorkspaceCap: s.VMWorkspaces,
		Workspaces: admitted, SourceYearJournalBytes: vmJournalBytesPerSourceYear, StatementBytes: vmStatementBytesPerSourceYear, ClaimMemoryBytes: vmClaimMemoryPerSourceYear,
		QuantityVMDays: s.VMQuantityVMDays, EnergyHostDays: s.VMEnergyHostDays, IntakeShare: s.vmIntakeShare(), ConnectorShare: s.vmConnectorShare(), Alert: vmCapacityAlert()}
	for _, workspace := range held {
		out.HeldReadings += workspace.Readings
		out.HeldProposals += workspace.Proposals
	}
	out.EnergyUse = VMEnergyUseCapacity{JournalBoundBytes: int64(s.EnergyUseJournalMiB) * mib, UsesPerWorkspace: s.EnergyUses, SourceYearJournalBytes: vmEnergyUseBytesPerYear}
	out.HeldReadingBytes = out.HeldReadings * vmReadingMemoryBytes
	if s.VMSources > 0 {
		out.ExhaustionDays = out.WorkspaceBudgetBytes * 365 / (int64(s.VMSources) * vmJournalBytesPerSourceYear)
	}
	return out
}
