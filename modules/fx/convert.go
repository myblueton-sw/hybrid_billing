package fx

import (
	"errors"
	"math/big"
	"sort"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/exact"
)

var ErrSelfCheck = errors.New("a rounding difference exceeds its bound of lines times the quantum")

const (
	UseBilling    = "billing"
	UseCorrection = "correction"
	UseAccounting = "accounting"
)

var uses = map[string]string{UseBilling: "billing", UseCorrection: "billing", UseAccounting: "accounting"}

func (r *Registry) Convert(workspace, id string, lines []Line) (Result, error) {
	out, err := r.convert(workspace, id, "", lines)
	return out.Result, err
}

func (r *Registry) ConvertCharges(workspace, id, use string, lines []Line) (Charges, error) {
	if _, known := uses[use]; !known {
		return Charges{}, ErrInvalid
	}
	return r.convert(workspace, id, use, lines)
}

func admits(use string, snap Snapshot) bool {
	if use == UseCorrection {
		return snap.Release != nil
	}
	return snap.State == SnapshotReleased
}

func (r *Registry) convert(workspace, id, use string, lines []Line) (Charges, error) {
	if len(lines) > r.limits.Lines {
		return Charges{}, ErrLimit
	}
	seen := map[string]bool{}
	amounts := make([]exact.Fraction, len(lines))
	for index, line := range lines {
		_, amount, formed := r.number(line.Amount)
		if !validID(line.ID) || seen[line.ID] || !validID(line.Need) || !formed || !validCurrency(line.Currency) ||
			(line.State != StateSource && line.State != StateAlreadyInTarget) {
			return Charges{}, ErrInvalid
		}
		seen[line.ID] = true
		amounts[index] = amount
	}
	if !validID(workspace) || !validID(id) {
		return Charges{}, ErrInvalid
	}
	r.enter()
	found, err := r.findSnapshot(workspace, id)
	admitted := err == nil && admits(use, found.snapshot)
	r.leave()
	if err != nil {
		return Charges{}, err
	}
	index := map[string]int{}
	for position, entry := range found.snapshot.Entries {
		index[entry.Need.ID] = position
	}
	for _, line := range lines {
		if _, ok := index[line.Need]; !ok {
			return Charges{}, ErrNotFound
		}
	}
	if !admitted {
		return Charges{}, ErrRejected
	}
	kinds := make([]string, len(lines))
	for position, line := range lines {
		entry := found.snapshot.Entries[index[line.Need]]
		switch {
		case use != "" && entry.Need.Purpose != uses[use]:
			return Charges{}, ErrRejected
		case entry.Kind == EntrySameCurrency && line.Currency == entry.Need.Source:
			kinds[position] = ResultSameCurrency
		case entry.Kind != EntrySameCurrency && line.State == StateAlreadyInTarget && line.Currency == entry.Need.Target:
			kinds[position] = ResultAlreadyInTarget
		case entry.Kind == EntryHeld && line.State == StateSource && line.Currency == entry.Need.Source:
			kinds[position] = ResultHeld
		case entry.Kind == EntryRate && line.State == StateSource && line.Currency == entry.Need.Source:
			kinds[position] = ResultConverted
		default:
			return Charges{}, ErrRejected
		}
	}
	out := Charges{Result: Result{Label: Label, Snapshot: id, ContentDigest: found.snapshot.ContentDigest, Digest: found.snapshot.Digest, Lines: make([]Converted, 0, len(lines))}, Use: use}
	sums := map[string]*sum{}
	for position, line := range lines {
		at := index[line.Need]
		entry := found.snapshot.Entries[at]
		result := Converted{Line: line.ID, Need: line.Need, Kind: kinds[position]}
		switch kinds[position] {
		case ResultSameCurrency, ResultAlreadyInTarget:
			result.Currency, result.Amount = line.Currency, line.Amount
		case ResultHeld:
			result.Reason = entry.Reason
			out.Held++
		default:
			rated := found.rates[at]
			exactAmount := amounts[position].Times(rated.sales)
			converted, err := r.round(exactAmount, rated.scale, entry.AmountMode)
			if err != nil {
				return Charges{}, err
			}
			atQuoted, err := r.round(amounts[position].Times(rated.perSource), rated.scale, entry.AmountMode)
			if err != nil {
				return Charges{}, err
			}
			fee, err := r.round(exactAmount.Times(rated.fee), rated.scale, entry.AmountMode)
			if err != nil {
				return Charges{}, err
			}
			total, err := decimal.New(r.profile, new(big.Int).Add(converted, fee), rated.scale)
			if err != nil {
				return Charges{}, ErrLimit
			}
			result.Currency, result.Exact = entry.Need.Target, exactAmount.Text()
			result.Amount, result.AtQuoted, result.Fee, result.Total = r.text(converted, rated.scale), r.text(atQuoted, rated.scale), r.text(fee, rated.scale), total.String()
			result.Rate = &Rate{Level: entry.Level, Policy: entry.Policy, Version: entry.Version, Method: entry.Method, Date: entry.Need.Date, DateUsed: entry.DateUsed, Month: entry.Month,
				QuotedRate: entry.QuotedRate, Unit: entry.Unit, SalesRate: entry.SalesRate, Fee: entry.Fee, Quantum: entry.Quantum, AmountMode: entry.AmountMode}
			made := sums[line.Need]
			if made == nil {
				made = &sum{source: exact.Whole(0), amounts: new(big.Int), fees: new(big.Int), rated: rated, entry: entry}
				sums[line.Need] = made
			}
			made.lines++
			made.source = made.source.Plus(amounts[position])
			made.amounts.Add(made.amounts, converted)
			made.fees.Add(made.fees, fee)
		}
		out.Lines = append(out.Lines, result)
	}
	needs := make([]string, 0, len(sums))
	for need := range sums {
		needs = append(needs, need)
	}
	sort.Strings(needs)
	for _, need := range needs {
		group, err := r.group(need, sums[need])
		if err != nil {
			return Charges{}, err
		}
		out.Groups = append(out.Groups, group)
	}
	return out, nil
}

type sum struct {
	lines   int
	source  exact.Fraction
	amounts *big.Int
	fees    *big.Int
	rated   rates
	entry   Entry
}

func (r *Registry) group(need string, s *sum) (Group, error) {
	exactTotal := s.source.Times(s.rated.sales)
	exactFee := exactTotal.Times(s.rated.fee)
	once, err := r.round(exactTotal, s.rated.scale, s.entry.AmountMode)
	if err != nil {
		return Group{}, err
	}
	feeOnce, err := r.round(exactFee, s.rated.scale, s.entry.AmountMode)
	if err != nil {
		return Group{}, err
	}
	amountDifference := new(big.Int).Sub(s.amounts, once)
	feeDifference := new(big.Int).Sub(s.fees, feeOnce)
	if !bounded(amountDifference, s.lines) || !bounded(feeDifference, s.lines) {
		return Group{}, ErrSelfCheck
	}
	texts := []*big.Int{s.amounts, once, amountDifference, s.fees, feeOnce, feeDifference, new(big.Int).Add(s.amounts, s.fees)}
	out := make([]string, len(texts))
	for position, units := range texts {
		value, err := decimal.New(r.profile, units, s.rated.scale)
		if err != nil {
			return Group{}, ErrLimit
		}
		out[position] = value.String()
	}
	return Group{Need: need, Currency: s.entry.Need.Target, Lines: s.lines, Source: s.source.Text(), Exact: exactTotal.Text(), ExactFee: exactFee.Text(),
		Amounts: out[0], AmountOnce: out[1], AmountDifference: out[2], Fees: out[3], FeeOnce: out[4], FeeDifference: out[5], Total: out[6]}, nil
}

func bounded(difference *big.Int, lines int) bool {
	return new(big.Int).Abs(difference).Cmp(big.NewInt(int64(lines))) <= 0
}

func (r *Registry) round(value exact.Fraction, scale int, mode string) (*big.Int, error) {
	if value.Digits() > r.limits.Digits {
		return nil, ErrLimit
	}
	units, _ := value.Quanta(scale, mode)
	if _, err := decimal.New(r.profile, units, scale); err != nil {
		return nil, ErrLimit
	}
	return units, nil
}

func (r *Registry) text(units *big.Int, scale int) string {
	value, _ := decimal.New(r.profile, units, scale)
	return value.String()
}
