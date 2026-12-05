package rating

import (
	"math/big"
	"sort"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/exact"
)

type price struct {
	amount exact.Fraction
	per    int64
	text   string
}

type tier struct {
	upTo    exact.Fraction
	bounded bool
	price   price
}

type discount struct {
	percent bool
	rate    exact.Fraction
	fixed   *big.Int
	text    string
}

type rule struct {
	spec      Rule
	factor    exact.Fraction
	price     price
	included  exact.Fraction
	tiers     []tier
	amount    *big.Int
	discounts []discount
	minimum   *big.Int
	maximum   *big.Int
	bound     *binding
	basis     map[Class]bool
}

type Compiled struct {
	profile   decimal.Profile
	limits    Limits
	policy    Policy
	scale     int
	eligible  map[Class]bool
	rules     []*rule
	bySKU     map[string]*rule
	byService map[string]*rule
	byGroup   map[string]*rule
	contract  *rule
	included  map[Inclusion]*rule
	aliases   map[string][]Alias
	sellable  map[string]bool
	fallback  *rule
}

type parser struct {
	profile  decimal.Profile
	scale    int
	limits   Limits
	policy   Policy
	formulas map[formulaKey]FormulaRevision
	used     map[formulaKey]bool
}

func of(value decimal.Decimal) (exact.Fraction, error) {
	made, ok := exact.Of(value)
	if !ok {
		return exact.Fraction{}, ErrSelfCheck
	}
	return made, nil
}

func quanta(value exact.Fraction, scale int, mode string) (*big.Int, error) {
	count, ok := value.Quanta(scale, mode)
	if !ok {
		return nil, ErrSelfCheck
	}
	return count, nil
}

func (p parser) number(text string) (decimal.Decimal, bool) {
	if strings.HasPrefix(text, "-") {
		return decimal.Decimal{}, false
	}
	value, err := decimal.Parse(p.profile, text)
	return value, err == nil
}

func (p parser) value(text string) (exact.Fraction, error) {
	value, formed := p.number(text)
	if !formed {
		return exact.Fraction{}, ErrInvalid
	}
	return of(value)
}

func (p parser) quanta(text string) (*big.Int, error) {
	value, formed := p.number(text)
	if !formed || value.Scale() > p.scale {
		return nil, ErrInvalid
	}
	made, err := of(value)
	if err != nil {
		return nil, err
	}
	return quanta(made, p.scale, "toward_zero")
}

func (p parser) price(spec Price) (price, error) {
	if spec.Per != 1 && spec.Per != 1000 && spec.Per != 1000000 {
		return price{}, ErrInvalid
	}
	amount, err := p.value(spec.Amount)
	if err != nil {
		return price{}, err
	}
	return price{amount: amount, per: int64(spec.Per), text: spec.Amount}, nil
}

func (p parser) rule(spec Rule) (*rule, error) {
	made := &rule{spec: spec, included: exact.Whole(0)}
	made.spec.Tiers, made.spec.Discounts, made.spec.Formula, made.spec.BasisClasses = nil, nil, nil, nil
	made.spec.Includes = append([]Inclusion(nil), spec.Includes...)
	if (spec.Formula != nil) != (spec.Type == Formula) {
		return nil, ErrInvalid
	}
	keyed := spec.Level == SKU || spec.Level == Service || spec.Level == Group
	if !validID(spec.ID) || (!keyed && spec.Level != Contract && spec.Level != Default) || keyed != (spec.Key != "") || (keyed && !validID(spec.Key)) {
		return nil, ErrInvalid
	}
	if !includes(spec) {
		return nil, ErrInvalid
	}
	if !labelled(spec) {
		return nil, ErrInvalid
	}
	quantity := spec.Type.quantityBased()
	tiered := spec.Type == Graduated || spec.Type == Volume
	if (spec.Rate != "") != (spec.Type == Markup || spec.Type == BasisFee) || (len(spec.BasisClasses) > 0) != (spec.Type == BasisFee) || (spec.Margin != "") != (spec.Type == TargetMargin) || (spec.Amount != "") != (spec.Type == Flat) ||
		(spec.Price != Price{}) != (spec.Type == UnitPrice) || (len(spec.Tiers) > 0) != tiered || (spec.Included != "" && !quantity) {
		return nil, ErrInvalid
	}
	var err error
	switch spec.Type {
	case PassThrough:
	case Markup:
		rate, err := p.value(spec.Rate)
		if err != nil {
			return nil, err
		}
		made.factor = exact.Whole(1).Plus(rate)
	case TargetMargin:
		margin, err := p.value(spec.Margin)
		if err != nil {
			return nil, err
		}
		if !margin.Less(exact.Whole(1)) {
			return nil, ErrInvalid
		}
		made.factor = exact.Whole(1).Minus(margin)
	case UnitPrice:
		if made.price, err = p.price(spec.Price); err != nil {
			return nil, err
		}
	case Graduated, Volume:
		last := exact.Whole(0)
		for index, each := range spec.Tiers {
			parsed, err := p.price(each.Price)
			if err != nil {
				return nil, err
			}
			entry := tier{price: parsed}
			if index < len(spec.Tiers)-1 {
				bound, err := p.value(each.UpTo)
				if err != nil {
					return nil, err
				}
				if !last.Less(bound) {
					return nil, ErrInvalid
				}
				entry.upTo, entry.bounded = bound, true
				last = entry.upTo
			} else if each.UpTo != "" {
				return nil, ErrInvalid
			}
			made.tiers = append(made.tiers, entry)
		}
	case Formula:
		if len(spec.Discounts) > 0 || spec.Minimum != "" || spec.Maximum != "" {
			return nil, ErrInvalid
		}
		ref := *spec.Formula
		made.spec.Formula = &ref
		if made.bound, err = p.bind(ref); err != nil {
			return nil, err
		}
	case BasisFee:
		if made.factor, made.basis, err = p.basis(spec); err != nil {
			return nil, err
		}
	case Flat:
		if spec.Level == Default || (spec.Level == Contract && len(spec.Includes) == 0) {
			return nil, ErrInvalid
		}
		if made.amount, err = p.quanta(spec.Amount); err != nil {
			return nil, err
		}
	default:
		return nil, ErrInvalid
	}
	if spec.Included != "" {
		if made.included, err = p.value(spec.Included); err != nil {
			return nil, err
		}
	}
	for _, each := range spec.Discounts {
		entry := discount{}
		switch {
		case each.Percent != "" && each.Fixed == "":
			rate, err := p.value(each.Percent)
			if err != nil {
				return nil, err
			}
			if !rate.Less(exact.Whole(1)) {
				return nil, ErrInvalid
			}
			entry.percent, entry.rate, entry.text = true, rate, each.Percent
		case each.Fixed != "" && each.Percent == "":
			if entry.fixed, err = p.quanta(each.Fixed); err != nil {
				return nil, err
			}
			entry.text = each.Fixed
		default:
			return nil, ErrInvalid
		}
		made.discounts = append(made.discounts, entry)
	}
	if spec.Minimum != "" {
		if made.minimum, err = p.quanta(spec.Minimum); err != nil {
			return nil, err
		}
	}
	if spec.Maximum != "" {
		if made.maximum, err = p.quanta(spec.Maximum); err != nil {
			return nil, err
		}
	}
	if made.minimum != nil && made.maximum != nil && made.minimum.Cmp(made.maximum) > 0 {
		return nil, ErrInvalid
	}
	return made, nil
}

func Compile(profile decimal.Profile, limits Limits, policy Policy) (*Compiled, error) {
	return compile(profile, limits, policy, nil, nil)
}

func compile(profile decimal.Profile, limits Limits, policy Policy, formulas map[formulaKey]FormulaRevision, used map[formulaKey]bool) (*Compiled, error) {
	if !limits.valid() {
		return nil, ErrInvalid
	}
	if !validID(policy.ID) || !validID(policy.Version) || !validCurrency(policy.Currency) || !validQuantum(policy.Quantum) || len(policy.Rules) == 0 {
		return nil, ErrInvalid
	}
	if policy.CostBasis != Billed && policy.CostBasis != Effective && policy.CostBasis != List && policy.CostBasis != Contracted {
		return nil, ErrInvalid
	}
	quantum, err := decimal.Parse(profile, policy.Quantum)
	if err != nil || !exact.ValidMode(policy.Mode) {
		return nil, ErrInvalid
	}
	made := &Compiled{profile: profile, limits: limits, policy: policy, scale: quantum.Scale(), eligible: map[Class]bool{}, bySKU: map[string]*rule{}, byService: map[string]*rule{}, byGroup: map[string]*rule{}}
	made.policy.Eligible, made.policy.Rules, made.policy.Aliases, made.policy.Sellable = nil, nil, nil, nil
	switch policy.Path {
	case Direct:
		if len(policy.Eligible) != 0 {
			return nil, ErrInvalid
		}
		made.eligible[ServiceFee] = true
	case Resale:
		for _, class := range policy.Eligible {
			if !class.known() || made.eligible[class] {
				return nil, ErrInvalid
			}
			made.eligible[class] = true
		}
	default:
		return nil, ErrInvalid
	}
	if len(policy.Rules) > limits.Rules {
		return nil, ErrLimit
	}
	reader := parser{profile: profile, scale: made.scale, limits: limits, policy: policy, formulas: formulas, used: used}
	ids := map[string]bool{}
	contracted := false
	for _, spec := range policy.Rules {
		if len(spec.Tiers) > limits.Tiers || len(spec.Discounts) > limits.Discounts {
			return nil, ErrLimit
		}
		entry, err := reader.rule(spec)
		if err != nil {
			return nil, err
		}
		if ids[spec.ID] {
			return nil, ErrInvalid
		}
		ids[spec.ID] = true
		index := map[Level]map[string]*rule{SKU: made.bySKU, Service: made.byService, Group: made.byGroup}[spec.Level]
		switch {
		case spec.Level == Default && made.fallback != nil, spec.Level == Contract && contracted, index != nil && index[spec.Key] != nil:
			return nil, ErrInvalid
		case spec.Level == Contract:
			contracted = true
			if len(spec.Includes) == 0 {
				made.contract = entry
			}
		case spec.Level == Default:
			made.fallback = entry
		default:
			index[spec.Key] = entry
		}
		made.rules = append(made.rules, entry)
	}
	if err := made.include(); err != nil {
		return nil, err
	}
	if err := made.readAliases(policy); err != nil {
		return nil, err
	}
	sort.Slice(made.rules, func(a, b int) bool { return made.rules[a].spec.ID < made.rules[b].spec.ID })
	return made, nil
}

func (c *Compiled) match(line Line) *rule {
	if found := c.inclusion(line); found != nil {
		return found
	}
	if found := c.bySKU[line.SKU]; line.SKU != "" && found != nil {
		return found
	}
	if found := c.byService[line.Service]; line.Service != "" && found != nil {
		return found
	}
	if c.contract != nil {
		return c.contract
	}
	if found := c.byGroup[line.Group]; line.Group != "" && found != nil {
		return found
	}
	return c.fallback
}

func labelled(spec Rule) bool {
	switch spec.Source {
	case "", FromContract:
		return true
	case FromTemplate:
		return (spec.Level == Group || spec.Level == Default) && len(spec.Includes) == 0
	}
	return false
}
