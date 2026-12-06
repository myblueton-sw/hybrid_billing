package marketplace

import (
	"sort"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/exact"
)

const (
	DefaultCurrencyQuanta = "EUR:0.01,JPY:1,KRW:1,USD:0.01"
	maxQuantaCurrencies   = 64
	roundingMode          = "toward_zero"
)

type Quanta struct {
	made    bool
	version string
	table   map[string]string
}

func NewQuanta(version string, table map[string]string) (Quanta, error) {
	if !validID(version) || len(table) == 0 || len(table) > maxQuantaCurrencies {
		return Quanta{}, ErrInvalid
	}
	copied := map[string]string{}
	for currency, quantum := range table {
		if _, ok := quanta[quantum]; !ok || !validCurrency(currency) {
			return Quanta{}, ErrInvalid
		}
		copied[currency] = quantum
	}
	return Quanta{made: true, version: version, table: copied}, nil
}

func ParseQuanta(version, text string) (Quanta, error) {
	if len(text) > maxQuantaCurrencies*12 {
		return Quanta{}, ErrInvalid
	}
	table := map[string]string{}
	for _, entry := range strings.Split(text, ",") {
		currency, quantum, found := strings.Cut(entry, ":")
		if _, seen := table[currency]; !found || seen {
			return Quanta{}, ErrInvalid
		}
		table[currency] = quantum
	}
	return NewQuanta(version, table)
}

func (q Quanta) Version() string { return q.version }

func (q Quanta) Text() string {
	entries := make([]string, 0, len(q.table))
	for currency, quantum := range q.table {
		entries = append(entries, currency+":"+quantum)
	}
	sort.Strings(entries)
	return strings.Join(entries, ",")
}

func (q Quanta) Quantum(currency string) (string, bool) {
	quantum, ok := q.table[currency]
	return quantum, ok
}

func roundOnce(value exact.Fraction, scale int) (exact.Fraction, exact.Fraction, bool) {
	units, ok := value.Quanta(scale, roundingMode)
	if !ok {
		return exact.Fraction{}, exact.Fraction{}, false
	}
	amount, ok := exact.Units(units, scale)
	if !ok {
		return exact.Fraction{}, exact.Fraction{}, false
	}
	return amount, value.Minus(amount), true
}

func RoundCharge(c Charge, q Quanta) (Charge, error) {
	if !q.made || c.view.Label != ChargeLabel || len(c.exact) != len(c.view.Lines) {
		return Charge{}, ErrInvalid
	}
	view := c.View()
	view.Label, view.Currency, view.QuantaVersion = ChargeLabelV2, c.currency, q.version
	quantum, known := q.table[c.currency]
	if view.Hold == "" && !known {
		view.Hold = HoldCurrencyQuantumUnknown
		view.Lines, view.Recognitions = []ChargeLine{}, []Recognition{}
		view.Total, view.ChargedTotal, view.Margin = "", "", ""
	}
	if view.Hold != "" {
		view.Digest = chargeDigestV2(view)
		return Charge{made: true, view: view, currency: c.currency}, nil
	}
	view.Quantum = quantum
	scale := quanta[quantum]
	total, exactTotal, residueTotal := exact.Whole(0), exact.Whole(0), exact.Whole(0)
	for index, value := range c.exact {
		amount, residue, ok := roundOnce(value, scale)
		if !ok {
			return Charge{}, ErrSelfCheck
		}
		amountText, okA := format(amount)
		residueText, okR := format(residue)
		if !okA || !okR {
			return Charge{}, ErrSelfCheck
		}
		line := &view.Lines[index]
		line.Exact, line.Amount, line.Residue = line.Amount, amountText, residueText
		total, exactTotal, residueTotal = total.Plus(amount), exactTotal.Plus(value), residueTotal.Plus(residue)
	}
	if exactTotal.Minus(c.total).Sign() != 0 {
		return Charge{}, ErrSelfCheck
	}
	if total.Sign() < 0 {
		view.Quantum = ""
		return negative(view, c.currency, chargeDigestV2), nil
	}
	totalText, okT := format(total)
	residueText, okR := format(residueTotal)
	marginText, okM := format(total.Minus(c.cost))
	if !okT || !okR || !okM {
		return Charge{}, ErrSelfCheck
	}
	view.ExactTotal, view.Total, view.Residue, view.Margin = view.Total, totalText, residueText, marginText
	view.Digest = chargeDigestV2(view)
	return Charge{made: true, view: view, currency: c.currency}, nil
}

func ConversionLines(c Charge) ([]ConversionLine, error) {
	if !c.made {
		return nil, ErrInvalid
	}
	if c.view.Hold != "" {
		return nil, ErrRejected
	}
	out := make([]ConversionLine, 0, len(c.view.Lines))
	for _, line := range c.view.Lines {
		value := line.Amount
		if c.view.Label == ChargeLabelV2 {
			value = line.Exact
		}
		out = append(out, ConversionLine{Source: line.Source, Kind: line.Kind, Exact: value, Currency: c.currency})
	}
	return out, nil
}
