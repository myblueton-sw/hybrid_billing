package server

import (
	"sort"

	"github.com/myblueton-sw/hybrid_billing/modules/fx"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

const (
	reportKindSale         = "sale"
	reportKindChargeback   = "chargeback"
	reportKindUnknown      = "unknown"
	reportPathResale       = "resale"
	reportPathDirect       = "direct"
	reportPathUnknown      = "unknown"
	reportPathMissing      = "issuance_path_unknown"
	reportNotSale          = "not_a_sale"
	reportNotResale        = "not_resale"
	reportChargeNotAbove   = "charge_not_positive"
	reportFXInconsistent   = "fx_record_inconsistent"
	reportSpreadMissing    = "spread_not_recorded"
	reportBilledMismatch   = "billed_record_inconsistent"
	reportBilledNoCurrency = "billing_currency_not_recorded"
	reportSnapshotMax      = 20
)

type reportMarginRead struct {
	Currency      string `json:"currency"`
	CostBasis     string `json:"cost_basis"`
	Kind          string `json:"kind"`
	Path          string `json:"path"`
	Charge        string `json:"charge"`
	Cost          string `json:"cost,omitzero"`
	Margin        string `json:"margin,omitzero"`
	Percent       string `json:"margin_percent,omitzero"`
	Absent        string `json:"absent_reason,omitzero"`
	PercentAbsent string `json:"percent_absent_reason,omitzero"`
}

type reportBilledRead struct {
	Currency     string `json:"currency"`
	Total        string `json:"total,omitzero"`
	Converted    string `json:"converted,omitzero"`
	NotConverted string `json:"not_converted,omitzero"`
	Absent       string `json:"absent_reason,omitzero"`
}

type reportFXRead struct {
	SourceCurrency string   `json:"source_currency"`
	Currency       string   `json:"currency"`
	Candidates     int      `json:"candidates"`
	Snapshots      []string `json:"snapshots"`
	Truncated      bool     `json:"snapshots_truncated,omitzero"`
	SourceTotal    string   `json:"source_total,omitzero"`
	AtQuoted       string   `json:"at_quoted,omitzero"`
	Spread         string   `json:"spread,omitzero"`
	Fee            string   `json:"fee,omitzero"`
	Billed         string   `json:"billed,omitzero"`
	RoundingAmount string   `json:"rounding_amount,omitzero"`
	RoundingFee    string   `json:"rounding_fee,omitzero"`
	Absent         string   `json:"absent_reason,omitzero"`
}

type reportFiguresRead struct {
	Candidates int                `json:"candidates"`
	Margin     []reportMarginRead `json:"margin"`
	Billed     []reportBilledRead `json:"billed"`
	FX         []reportFXRead     `json:"fx"`
}

type reportMarginKey struct{ currency, basis, kind, path string }

type reportMarginSum struct {
	charge   billRunAmount
	cost     billRunAmount
	costable bool
}

type reportBilledSum struct {
	converted, notConverted billRunAmount
	absent                  string
}

type reportFXKey struct{ source, target string }

type reportFXSum struct {
	candidates                                              int
	snapshots                                               map[string]bool
	source, atQuoted, spread, fee, billed, roundA, roundFee billRunAmount
	absent                                                  string
}

type reportFXParts struct {
	atQuoted, spread, fee, billed, roundA, roundFee billRunAmount
}

func reportKindOf(in chargeInput) string {
	switch in.Normalized.BillingProfile.Path {
	case organizations.ExternalInvoice:
		return reportKindSale
	case organizations.InternalChargeback:
		return reportKindChargeback
	}
	return reportKindUnknown
}

func reportPathOf(in chargeInput) string {
	switch in.Policy.Path {
	case rating.Resale:
		return reportPathResale
	case rating.Direct:
		return reportPathDirect
	}
	return reportPathUnknown
}

func reportSum(texts ...string) (billRunAmount, bool) {
	total := billRunZero()
	for _, text := range texts {
		value, err := parseBillRunAmount(text)
		if err != nil {
			return billRunAmount{}, false
		}
		total = total.plus(value, 1)
	}
	return total, true
}

func reportEqual(a, b billRunAmount) bool {
	return a.plus(b, -1).unscaled.Sign() == 0
}

func reportFXCheck(v chargeCandidate) (reportFXParts, string) {
	in, result, converted := v.Envelope.Input, v.Envelope.Result, v.Envelope.FXResult
	if in.FX == nil || converted == nil || len(converted.Charges.Groups) != 1 {
		return reportFXParts{}, reportFXInconsistent
	}
	g := converted.Charges.Groups[0]
	lines := converted.Charges.Lines
	if converted.Currency != g.Currency || converted.Currency != in.Normalized.BillingProfile.Currency || result.Currency == converted.Currency ||
		g.Lines != len(lines) || len(lines) != len(result.Charges) || !sameAmount(g.Source, result.Total) {
		return reportFXParts{}, reportFXInconsistent
	}
	amounts, atQuoted, fees := billRunZero(), billRunZero(), billRunZero()
	for _, line := range lines {
		if line.Kind != fx.ResultConverted || line.Currency != g.Currency {
			return reportFXParts{}, reportFXInconsistent
		}
		if line.AtQuoted == "" {
			return reportFXParts{}, reportSpreadMissing
		}
		amount, okAmount := reportSum(line.Amount)
		quoted, okQuoted := reportSum(line.AtQuoted)
		fee, okFee := reportSum(line.Fee)
		total, okTotal := reportSum(line.Total)
		if !okAmount || !okQuoted || !okFee || !okTotal || !reportEqual(total, amount.plus(fee, 1)) {
			return reportFXParts{}, reportFXInconsistent
		}
		amounts, atQuoted, fees = amounts.plus(amount, 1), atQuoted.plus(quoted, 1), fees.plus(fee, 1)
	}
	groupAmounts, okA := reportSum(g.Amounts)
	groupFees, okF := reportSum(g.Fees)
	groupTotal, okT := reportSum(g.Total)
	billed, okB := reportSum(converted.Total)
	roundA, okRA := reportSum(g.AmountDifference)
	roundFee, okRF := reportSum(g.FeeDifference)
	if !okA || !okF || !okT || !okB || !okRA || !okRF || !reportEqual(amounts, groupAmounts) || !reportEqual(fees, groupFees) ||
		!reportEqual(groupTotal, groupAmounts.plus(groupFees, 1)) || !reportEqual(groupTotal, billed) {
		return reportFXParts{}, reportFXInconsistent
	}
	return reportFXParts{atQuoted: atQuoted, spread: amounts.plus(atQuoted, -1), fee: fees, billed: billed, roundA: roundA, roundFee: roundFee}, ""
}

func reportFiguresOf(candidates []reportCandidate) (reportFiguresRead, error) {
	margins := map[reportMarginKey]*reportMarginSum{}
	billed := map[string]*reportBilledSum{}
	pairs := map[reportFXKey]*reportFXSum{}
	ordered := append([]reportCandidate(nil), candidates...)
	sort.SliceStable(ordered, func(a, b int) bool {
		if ordered[a].month != ordered[b].month {
			return ordered[a].month < ordered[b].month
		}
		return ordered[a].id < ordered[b].id
	})
	billedOf := func(currency string) *reportBilledSum {
		sum := billed[currency]
		if sum == nil {
			sum = &reportBilledSum{converted: billRunZero(), notConverted: billRunZero()}
			billed[currency] = sum
		}
		return sum
	}
	for _, c := range ordered {
		in, result := c.view.Envelope.Input, c.view.Envelope.Result
		charge, err := parseBillRunAmount(result.Total)
		if err != nil {
			return reportFiguresRead{}, err
		}
		key := reportMarginKey{currency: result.Currency, basis: string(result.CostBasis), kind: reportKindOf(in), path: reportPathOf(in)}
		sum := margins[key]
		if sum == nil {
			sum = &reportMarginSum{charge: billRunZero(), cost: billRunZero(), costable: true}
			margins[key] = sum
		}
		sum.charge = sum.charge.plus(charge, 1)
		cost, costable, err := billRunCandidateCost(c.view)
		if err != nil {
			return reportFiguresRead{}, err
		}
		if !costable {
			sum.costable = false
		} else if value, err := parseBillRunAmount(cost); err == nil {
			sum.cost = sum.cost.plus(value, 1)
		} else {
			return reportFiguresRead{}, err
		}
		profile := in.Normalized.BillingProfile.Currency
		if in.FX == nil && c.view.Envelope.FXResult == nil {
			switch {
			case profile == "":
				target := billedOf("")
				if target.absent == "" {
					target.absent = reportBilledNoCurrency
				}
			case result.Currency != profile:
				target := billedOf(profile)
				if target.absent == "" {
					target.absent = reportBilledMismatch
				}
			default:
				target := billedOf(profile)
				target.notConverted = target.notConverted.plus(charge, 1)
			}
			continue
		}
		targetCurrency := profile
		if c.view.Envelope.FXResult != nil && c.view.Envelope.FXResult.Currency != "" {
			targetCurrency = c.view.Envelope.FXResult.Currency
		}
		pairKey := reportFXKey{source: result.Currency, target: targetCurrency}
		pair := pairs[pairKey]
		if pair == nil {
			pair = &reportFXSum{snapshots: map[string]bool{}, source: billRunZero(), atQuoted: billRunZero(), spread: billRunZero(), fee: billRunZero(), billed: billRunZero(), roundA: billRunZero(), roundFee: billRunZero()}
			pairs[pairKey] = pair
		}
		pair.candidates++
		if in.FX != nil {
			pair.snapshots[in.FX.Snapshot] = true
		}
		parts, reason := reportFXCheck(c.view)
		billedCurrency := profile
		if billedCurrency == "" {
			billedCurrency = targetCurrency
		}
		target := billedOf(billedCurrency)
		if reason != "" {
			if pair.absent == "" {
				pair.absent = reason
			}
			if target.absent == "" {
				target.absent = reportFXInconsistent
			}
			continue
		}
		pair.source = pair.source.plus(charge, 1)
		pair.atQuoted, pair.spread, pair.fee = pair.atQuoted.plus(parts.atQuoted, 1), pair.spread.plus(parts.spread, 1), pair.fee.plus(parts.fee, 1)
		pair.billed, pair.roundA, pair.roundFee = pair.billed.plus(parts.billed, 1), pair.roundA.plus(parts.roundA, 1), pair.roundFee.plus(parts.roundFee, 1)
		target.converted = target.converted.plus(parts.billed, 1)
	}
	out := reportFiguresRead{Candidates: len(candidates), Margin: reportMarginRows(margins), Billed: []reportBilledRead{}, FX: []reportFXRead{}}
	for currency, sum := range billed {
		row := reportBilledRead{Currency: currency, Absent: sum.absent}
		if sum.absent == "" {
			row.Total, row.Converted, row.NotConverted = sum.converted.plus(sum.notConverted, 1).String(), sum.converted.String(), sum.notConverted.String()
		}
		out.Billed = append(out.Billed, row)
	}
	sort.Slice(out.Billed, func(a, b int) bool { return out.Billed[a].Currency < out.Billed[b].Currency })
	for key, sum := range pairs {
		out.FX = append(out.FX, reportFXRow(key, sum))
	}
	sort.Slice(out.FX, func(a, b int) bool {
		if out.FX[a].SourceCurrency != out.FX[b].SourceCurrency {
			return out.FX[a].SourceCurrency < out.FX[b].SourceCurrency
		}
		return out.FX[a].Currency < out.FX[b].Currency
	})
	return out, nil
}

func reportFXRow(key reportFXKey, sum *reportFXSum) reportFXRead {
	snapshots := []string{}
	for id := range sum.snapshots {
		snapshots = append(snapshots, id)
	}
	sort.Strings(snapshots)
	row := reportFXRead{SourceCurrency: key.source, Currency: key.target, Candidates: sum.candidates, Snapshots: snapshots, Absent: sum.absent}
	if len(snapshots) > reportSnapshotMax {
		row.Snapshots, row.Truncated = snapshots[:reportSnapshotMax], true
	}
	if sum.absent == "" {
		row.SourceTotal, row.AtQuoted, row.Spread, row.Fee = sum.source.String(), sum.atQuoted.String(), sum.spread.String(), sum.fee.String()
		row.Billed, row.RoundingAmount, row.RoundingFee = sum.billed.String(), sum.roundA.String(), sum.roundFee.String()
	}
	return row
}

func reportMarginRows(margins map[reportMarginKey]*reportMarginSum) []reportMarginRead {
	out := []reportMarginRead{}
	for key, sum := range margins {
		row := reportMarginRead{Currency: key.currency, CostBasis: key.basis, Kind: key.kind, Path: key.path, Charge: sum.charge.String()}
		if sum.costable {
			row.Cost = sum.cost.String()
		}
		switch {
		case key.kind == reportKindUnknown:
			row.Absent = reportPathMissing
		case key.kind == reportKindChargeback:
			row.Absent = reportNotSale
		case key.path != reportPathResale:
			row.Absent = reportNotResale
		case !sum.costable:
			row.Absent = billRunMarginAbsent
		default:
			margin := sum.charge.plus(sum.cost, -1)
			row.Margin = margin.String()
			if sum.charge.unscaled.Sign() > 0 {
				row.Percent, _ = margin.percentOf(sum.charge)
			} else {
				row.PercentAbsent = reportChargeNotAbove
			}
		}
		out = append(out, row)
	}
	sort.Slice(out, func(a, b int) bool {
		x, y := out[a], out[b]
		if x.Currency != y.Currency {
			return x.Currency < y.Currency
		}
		if x.CostBasis != y.CostBasis {
			return x.CostBasis < y.CostBasis
		}
		if x.Kind != y.Kind {
			return x.Kind < y.Kind
		}
		return x.Path < y.Path
	})
	return out
}
