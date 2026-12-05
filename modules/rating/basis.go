package rating

import (
	"math/big"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/exact"
)

func (p parser) basis(spec Rule) (exact.Fraction, map[Class]bool, error) {
	if p.policy.Path != Direct {
		return exact.Fraction{}, nil, ErrInvalid
	}
	classes := map[Class]bool{}
	if len(spec.BasisClasses) != 1 || spec.BasisClasses[0] != CSPUsage && spec.BasisClasses[0] != PoolShare {
		return exact.Fraction{}, nil, ErrInvalid
	}
	classes[spec.BasisClasses[0]] = true
	rate, err := p.value(spec.Rate)
	if err != nil {
		return exact.Fraction{}, nil, err
	}
	return rate, classes, nil
}

func (r *rule) admits(class Class, eligible bool) bool {
	if r != nil && r.basis != nil {
		return r.basis[class]
	}
	return eligible
}

func (c *Compiled) basisSum(group []*entry) (decimal.Decimal, error) {
	sum, err := c.amount(bigZero)
	if err != nil {
		return decimal.Decimal{}, err
	}
	for _, made := range group {
		if sum, err = decimal.Add(c.profile, sum, made.cost); err != nil {
			return decimal.Decimal{}, bound(err)
		}
	}
	return sum, nil
}

func (c *Compiled) basisFee(held *rule, members []*entry, w *work) (*big.Int, error) {
	sum, err := c.basisSum(members)
	if err != nil {
		return nil, err
	}
	net, err := of(sum)
	if err != nil {
		return nil, err
	}
	w.step(StepBasisCosts, "", "", net.Text())
	value := net.Times(held.factor)
	w.step(StepBase, net.Text(), held.spec.Rate, value.Text())
	count, err := quanta(value, c.scale, c.policy.Mode)
	if err != nil {
		return nil, err
	}
	amount, err := c.amount(count)
	if err != nil {
		return nil, err
	}
	w.step(StepBaseAmount, value.Text(), c.policy.Quantum, amount.String())
	return count, w.charge(BasisFeeCharge, "", amount, false)
}
