package server

import (
	"errors"
	"math/big"
	"regexp"
	"sort"
	"strings"
)

const (
	billRunMarginAbsent = "different_currencies_no_recorded_conversion"
	billRunAmountBytes  = 80
)

var (
	errBillRunAmount  = errors.New("an amount is not exact decimal text")
	billRunAmountForm = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?$`)
	billRunTen        = big.NewInt(10)
)

type billRunAmount struct {
	unscaled *big.Int
	scale    int
}

func parseBillRunAmount(text string) (billRunAmount, error) {
	if len(text) > billRunAmountBytes || !billRunAmountForm.MatchString(text) {
		return billRunAmount{}, errBillRunAmount
	}
	whole, fraction, _ := strings.Cut(strings.TrimPrefix(text, "-"), ".")
	unscaled, _ := new(big.Int).SetString(whole+fraction, 10)
	if strings.HasPrefix(text, "-") {
		unscaled.Neg(unscaled)
	}
	return billRunAmount{unscaled: unscaled, scale: len(fraction)}, nil
}

func (a billRunAmount) at(scale int) *big.Int {
	return new(big.Int).Mul(a.unscaled, new(big.Int).Exp(billRunTen, big.NewInt(int64(scale-a.scale)), nil))
}

func (a billRunAmount) plus(b billRunAmount, sign int) billRunAmount {
	scale := max(a.scale, b.scale)
	other := b.at(scale)
	if sign < 0 {
		other.Neg(other)
	}
	return billRunAmount{unscaled: new(big.Int).Add(a.at(scale), other), scale: scale}
}

func (a billRunAmount) String() string {
	value, scale := new(big.Int).Set(a.unscaled), a.scale
	quotient, remainder := new(big.Int), new(big.Int)
	for scale > 0 && value.Sign() != 0 {
		quotient.QuoRem(value, billRunTen, remainder)
		if remainder.Sign() != 0 {
			break
		}
		value.Set(quotient)
		scale--
	}
	if value.Sign() == 0 {
		return "0"
	}
	text := new(big.Int).Abs(value).Text(10)
	if scale > 0 {
		if len(text) <= scale {
			text = strings.Repeat("0", scale-len(text)+1) + text
		}
		text = text[:len(text)-scale] + "." + text[len(text)-scale:]
	}
	if value.Sign() < 0 {
		return "-" + text
	}
	return text
}

func billRunZero() billRunAmount { return billRunAmount{unscaled: new(big.Int)} }

type billRunMoney struct {
	Currency string `json:"currency"`
	Amount   string `json:"amount"`
}

type billRunMargin struct {
	Currency  string `json:"currency"`
	CostBasis string `json:"cost_basis"`
	Charge    string `json:"charge"`
	Cost      string `json:"cost,omitzero"`
	Margin    string `json:"margin,omitzero"`
	Absent    string `json:"absent_reason,omitzero"`
}

type billRunFigure struct {
	currency string
	basis    string
	charge   string
	cost     string
	costable bool
}

func billRunCandidateCost(v chargeCandidate) (string, bool, error) {
	result := v.Envelope.Result
	total := billRunZero()
	for _, line := range v.Envelope.Input.Lines {
		if line.Currency != result.Currency {
			return "", false, nil
		}
		cost, err := parseBillRunAmount(line.Cost)
		if err != nil {
			return "", false, err
		}
		total = total.plus(cost, 1)
	}
	return total.String(), true, nil
}

type billRunSum struct {
	charge   billRunAmount
	cost     billRunAmount
	costable bool
}

func billRunFigures(figures []billRunFigure) ([]billRunMoney, []billRunMargin, error) {
	charges := map[string]billRunAmount{}
	sums := map[[2]string]*billRunSum{}
	for _, f := range figures {
		charge, err := parseBillRunAmount(f.charge)
		if err != nil {
			return nil, nil, err
		}
		prior, ok := charges[f.currency]
		if !ok {
			prior = billRunZero()
		}
		charges[f.currency] = prior.plus(charge, 1)
		key := [2]string{f.currency, f.basis}
		sum := sums[key]
		if sum == nil {
			sum = &billRunSum{charge: billRunZero(), cost: billRunZero(), costable: true}
			sums[key] = sum
		}
		sum.charge = sum.charge.plus(charge, 1)
		if !f.costable {
			sum.costable = false
			continue
		}
		cost, err := parseBillRunAmount(f.cost)
		if err != nil {
			return nil, nil, err
		}
		sum.cost = sum.cost.plus(cost, 1)
	}
	money := []billRunMoney{}
	for currency, amount := range charges {
		money = append(money, billRunMoney{Currency: currency, Amount: amount.String()})
	}
	sort.Slice(money, func(a, b int) bool { return money[a].Currency < money[b].Currency })
	margins := []billRunMargin{}
	for key, sum := range sums {
		row := billRunMargin{Currency: key[0], CostBasis: key[1], Charge: sum.charge.String()}
		if sum.costable {
			row.Cost, row.Margin = sum.cost.String(), sum.charge.plus(sum.cost, -1).String()
		} else {
			row.Absent = billRunMarginAbsent
		}
		margins = append(margins, row)
	}
	sort.Slice(margins, func(a, b int) bool {
		if margins[a].Currency != margins[b].Currency {
			return margins[a].Currency < margins[b].Currency
		}
		return margins[a].CostBasis < margins[b].CostBasis
	})
	return money, margins, nil
}
