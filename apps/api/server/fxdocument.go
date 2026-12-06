package server

import (
	"strconv"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

func documentBilled(c chargeCandidate, subject approvals.Subject) (string, []rating.Charge, bool) {
	in, result, converted := c.Envelope.Input, c.Envelope.Result, c.Envelope.FXResult
	if in.FX == nil && converted == nil {
		return subject.Currency, result.Charges, result.Total == subject.Amount
	}
	if in.FX == nil || converted == nil || c.Envelope.Schema != chargeFXSchema || converted.Currency != subject.Currency || converted.Total != subject.Amount || result.Currency == subject.Currency {
		return "", nil, false
	}
	charges := converted.Charges
	if charges.Use != fx.UseBilling && charges.Use != fx.UseCorrection || charges.Snapshot != in.FX.Snapshot || charges.Held != 0 || len(charges.Lines) != len(result.Charges) || len(charges.Groups) != 1 {
		return "", nil, false
	}
	group := charges.Groups[0]
	if group.Currency != subject.Currency || group.Total != converted.Total || group.Lines != len(result.Charges) || !sameAmount(group.Source, result.Total) {
		return "", nil, false
	}
	billed := make([]rating.Charge, 0, len(result.Charges))
	for index, charge := range result.Charges {
		line := charges.Lines[index]
		if line.Line != "charge-"+strconv.Itoa(index+1) || line.Need != group.Need || line.Kind != fx.ResultConverted || line.Currency != subject.Currency {
			return "", nil, false
		}
		charge.Amount = line.Total
		billed = append(billed, charge)
	}
	return result.Currency, billed, true
}

func documentFXFacts(c chargeCandidate) (map[string]any, map[string]map[string]string) {
	converted := c.Envelope.FXResult
	if converted == nil || len(converted.Charges.Groups) != 1 || len(converted.Charges.Lines) != len(c.Envelope.Result.Charges) {
		return nil, nil
	}
	group := converted.Charges.Groups[0]
	header := map[string]any{"snapshot": converted.Charges.Snapshot, "snapshot_digest": converted.Charges.Digest, "content_digest": converted.Charges.ContentDigest, "use": converted.Charges.Use,
		"source_currency": c.Envelope.Result.Currency, "source_total": c.Envelope.Result.Total, "amounts": group.Amounts, "amount_once": group.AmountOnce, "amount_difference": group.AmountDifference,
		"fees": group.Fees, "fee_once": group.FeeOnce, "fee_difference": group.FeeDifference, "total": group.Total}
	rows := map[string]map[string]string{}
	for index, charge := range c.Envelope.Result.Charges {
		line := converted.Charges.Lines[index]
		rows[charge.Line] = map[string]string{"source_amount": charge.Amount, "converted_amount": line.Amount, "fee": line.Fee}
	}
	return header, rows
}
