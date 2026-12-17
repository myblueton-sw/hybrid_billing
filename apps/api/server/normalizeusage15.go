package server

import (
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/sourcefile"
)

const (
	focusUsage15   = "focus-1.5-usage"
	focusTarget15  = "focus-1.5-subset"
	usageProfile15 = "focus-1.5-exact"
)

func focusVersion(v string) bool { return v == focusExport || v == focusUsage15 }
func (p *normalizedCharges) validUsage15(at intake.Subject, rows []sourcefile.Row) bool {
	start, end, ok := focusMonthWindow(at.Period)
	if !ok || p.usageRow15 == nil || !sampleLabel(at.Scope) || len(rows) == 0 {
		return false
	}
	for _, row := range rows {
		if len(row.Cells) != len(p.usage15.entries) || row.Cells["BillingAccountId"].Text != at.Scope || row.Cells["ChargeCategory"].Text != "Usage" || row.Cells["ChargeClass"].Text != "" || row.Cells["BillingPeriodStart"].Text != start || row.Cells["BillingPeriodEnd"].Text != end || row.Cells["ChargePeriodStart"].Text < start || row.Cells["ChargePeriodEnd"].Text > end {
			return false
		}
		values := make([]*string, len(p.usage15.entries))
		for i, entry := range p.usage15.entries {
			cell, present := row.Cells[entry.Source]
			if !present {
				return false
			}
			if entry.Source == "ChargeClass" {
				continue
			}
			if cell.Null || cell.Text == "" || entry.SourceKind == normalize.Cost && strings.HasPrefix(cell.Text, "-") || entry.SourceKind == normalize.Quantity && strings.HasPrefix(cell.Text, "-") {
				return false
			}
			values[i] = &cell.Text
		}
		if p.usageRow15("CostAndUsage", values) != nil {
			return false
		}
	}
	return true
}

func (s *Server) usageVersionConflict(at intake.Subject, usage bool) bool {
	if s.chargeProducer.usageRow15 == nil {
		return usage
	}
	for _, a := range s.workspaceArtifacts(at.WorkspaceID, &at) {
		if a.Spec.Role == intake.Original && (a.Spec.Profile == usageProfile15) != usage {
			return true
		}
	}
	return false
}
