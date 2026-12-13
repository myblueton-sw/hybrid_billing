package server

import (
	"math/big"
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
	if in.FX == nil || converted == nil || c.Envelope.Schema != chargeFXSchema && c.Envelope.Schema != chargeBillingSchema || converted.Currency != subject.Currency || converted.Total != subject.Amount || result.Currency == subject.Currency {
		return "", nil, false
	}
	charges := converted.Charges
	if charges.Use != fx.UseBilling && charges.Use != fx.UseCorrection || charges.Snapshot != in.FX.Snapshot || charges.Held != 0 || len(charges.Lines) != len(result.Charges) || len(charges.Groups) != 1 {
		return "", nil, false
	}
	group := charges.Groups[0]
	if group.Currency != subject.Currency || group.Total != converted.Total || group.Lines != len(result.Charges) || !sameAmount(group.Source, result.Total) || !documentSums(charges.Lines, group) {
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

func documentSums(lines []fx.Converted, group fx.Group) bool {
	amounts, fees := new(big.Rat), new(big.Rat)
	for _, line := range lines {
		amount, okA := new(big.Rat).SetString(line.Amount)
		fee, okF := new(big.Rat).SetString(line.Fee)
		total, okT := new(big.Rat).SetString(line.Total)
		if !okA || !okF || !okT || new(big.Rat).Add(amount, fee).Cmp(total) != 0 {
			return false
		}
		amounts.Add(amounts, amount)
		fees.Add(fees, fee)
	}
	return sameAmount(amounts.RatString(), group.Amounts) && sameAmount(fees.RatString(), group.Fees) && sameAmount(new(big.Rat).Add(amounts, fees).RatString(), group.Total)
}

func documentRate(lines []fx.Converted) map[string]any {
	if len(lines) == 0 || lines[0].Rate == nil {
		return nil
	}
	first := *lines[0].Rate
	for _, line := range lines[1:] {
		if line.Rate == nil || *line.Rate != first {
			return nil
		}
	}
	return map[string]any{"level": first.Level, "policy": first.Policy, "version": first.Version, "method": first.Method, "date": first.Date, "date_used": first.DateUsed, "month": first.Month,
		"quoted_rate": first.QuotedRate, "unit": first.Unit, "sales_rate": first.SalesRate, "fee": first.Fee, "quantum": first.Quantum, "amount_mode": first.AmountMode}
}

func documentFXFacts(c chargeCandidate) (map[string]any, []map[string]string) {
	converted := c.Envelope.FXResult
	if converted == nil || len(converted.Charges.Groups) != 1 || len(converted.Charges.Lines) != len(c.Envelope.Result.Charges) {
		return nil, nil
	}
	group := converted.Charges.Groups[0]
	header := map[string]any{"snapshot": converted.Charges.Snapshot, "snapshot_digest": converted.Charges.Digest, "content_digest": converted.Charges.ContentDigest, "use": converted.Charges.Use,
		"source_currency": c.Envelope.Result.Currency, "source_total": c.Envelope.Result.Total, "amounts": group.Amounts, "amount_once": group.AmountOnce, "amount_difference": group.AmountDifference,
		"fees": group.Fees, "fee_once": group.FeeOnce, "fee_difference": group.FeeDifference, "total": group.Total}
	if rate := documentRate(converted.Charges.Lines); rate != nil {
		header["rate"] = rate
	}
	rows := make([]map[string]string, 0, len(c.Envelope.Result.Charges))
	for index, charge := range c.Envelope.Result.Charges {
		line := converted.Charges.Lines[index]
		rows = append(rows, map[string]string{"source_amount": charge.Amount, "converted_amount": line.Amount, "fee": line.Fee})
	}
	return header, rows
}

func explainFXFacts(c chargeCandidate) map[string]any {
	header, _ := documentFXFacts(c)
	if header == nil || c.Envelope.Input.FX == nil {
		return nil
	}
	header["currency"] = c.Envelope.FXResult.Currency
	return header
}
