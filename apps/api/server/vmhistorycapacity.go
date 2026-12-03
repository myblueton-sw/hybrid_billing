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
	vmJournalBytesPerSourceYear = vmReadingsPerSourceYear*vmReadingJournalBytes + vmChangesPerDay*vmChangeBytes*365 + vmArtifactsPerSourceYear*2*vmMarkerBytes +
		vmRecollectedDays*vmRecollectedFacts*vmMarkerBytes + vmAggregateBytesPerSourceYear + vmAttributionBytesPerYear
)

var vmCapacitySettings = []string{"vm_workspace_journal_mib", "intake_vm_history_artifacts", "connector_collections", "vm_intake_journal_share", "vm_connector_journal_share",
	"intake_journal_max_mib", "connector_journal_max_mib"}

type VMJournalShare struct {
	Percent       int
	BoundBytes    int64
	ShareBytes    int64
	YearNeedBytes int64
}

type VMHistoryCapacity struct {
	JournalBoundBytes      int64
	WorkspaceBudgetBytes   int64
	WorkspaceCap           int
	Workspaces             int
	JournalBytes           int64
	JournalMeasured        bool
	HeldReadings           int64
	HeldReadingBytes       int64
	SourceYearJournalBytes int64
	ExhaustionDays         int64
	IntakeShare            VMJournalShare
	ConnectorShare         VMJournalShare
	Alert                  string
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
		Workspaces: admitted, SourceYearJournalBytes: vmJournalBytesPerSourceYear, IntakeShare: s.vmIntakeShare(), ConnectorShare: s.vmConnectorShare(), Alert: vmCapacityAlert()}
	for _, workspace := range held {
		out.HeldReadings += workspace.Readings
	}
	out.HeldReadingBytes = out.HeldReadings * vmReadingMemoryBytes
	if s.VMSources > 0 {
		out.ExhaustionDays = out.WorkspaceBudgetBytes * 365 / (int64(s.VMSources) * vmJournalBytesPerSourceYear)
	}
	return out
}
