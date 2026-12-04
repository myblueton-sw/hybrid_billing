package rating

import (
	"errors"
	"math/big"
	"sort"
	"strconv"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/formula"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

const (
	costRow     = "cost"
	quantityRow = "quantity"
)

type formulaKey struct {
	set      string
	revision int
}

type binding struct {
	revision FormulaRevision
	target   string
	cost     bool
	quantity bool
	unit     string
}

func validDigest(text string) bool {
	if len(text) != 64 {
		return false
	}
	for index := 0; index < len(text); index++ {
		c := text[index]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func (p parser) bind(ref FormulaRef) (*binding, error) {
	key := formulaKey{ref.Set, ref.Revision}
	given, ok := p.formulas[key]
	if !ok || given.Digest != ref.Digest {
		return nil, ErrInvalid
	}
	compiled := given.Compiled
	if len(compiled.Variables()) != 0 {
		return nil, ErrInvalid
	}
	made := &binding{revision: given, target: ref.Target}
	money := formula.Type{Kind: formula.KindMoney, Currency: p.policy.Currency}
	for _, row := range compiled.Rows() {
		switch {
		case row.Name == costRow && row.Type == money:
			made.cost = true
		case row.Name == quantityRow && row.Type.Kind == formula.KindQuantity:
			made.quantity, made.unit = true, row.Type.Unit
		default:
			return nil, ErrInvalid
		}
	}
	signature, err := compiled.Signature(ref.Target)
	if err != nil || signature.Output != money || signature.Quantum != p.policy.Quantum || signature.Mode != p.policy.Mode {
		return nil, ErrInvalid
	}
	work, err := compiled.Work(ref.Target, p.limits.Lines)
	if err != nil || work > int64(compiled.Limits().Work) {
		return nil, ErrInvalid
	}
	p.used[key] = true
	return made, nil
}

func CompileWith(profile decimal.Profile, limits Limits, policy Policy, formulas []FormulaRevision) (*Compiled, error) {
	given := map[formulaKey]FormulaRevision{}
	for _, each := range formulas {
		key := formulaKey{each.Set, each.Revision}
		if !validID(each.Set) || each.Revision < 1 || !validDigest(each.Digest) || each.Epoch < 0 || each.Compiled == nil {
			return nil, ErrInvalid
		}
		id, revision := each.Compiled.Profile()
		if each.Compiled.Digest() != each.Digest || id != profile.ID() || revision != profile.Revision() {
			return nil, ErrInvalid
		}
		if _, repeated := given[key]; repeated {
			return nil, ErrInvalid
		}
		given[key] = each
	}
	used := map[formulaKey]bool{}
	made, err := compile(profile, limits, policy, given, used)
	if err != nil {
		return nil, err
	}
	if len(used) != len(given) {
		return nil, ErrInvalid
	}
	return made, nil
}

func (r *rule) needsCost() bool {
	if r.bound != nil {
		return r.bound.cost || !r.bound.quantity
	}
	return r.spec.Type.costBased() || r.spec.Type == BasisFee
}

func (r *rule) needsQuantity() bool {
	if r.bound != nil {
		return r.bound.quantity
	}
	return r.spec.Type.quantityBased()
}

func (c *Compiled) quantaOf(text string) (*big.Int, bool) {
	body := strings.TrimPrefix(text, "-")
	whole, fraction, _ := strings.Cut(body, ".")
	if whole == "" || len(fraction) > c.scale {
		return nil, false
	}
	count, ok := new(big.Int).SetString(whole+fraction+strings.Repeat("0", c.scale-len(fraction)), 10)
	if !ok {
		return nil, false
	}
	if strings.HasPrefix(text, "-") {
		count.Neg(count)
	}
	return count, true
}

func evaluated(err error) error {
	if errors.Is(err, formula.ErrLimit) {
		return ErrLimit
	}
	return ErrSelfCheck
}

func (c *Compiled) priced(held *rule, members []*entry) (*work, string, error) {
	b := held.bound
	zero, err := c.amount(bigZero)
	if err != nil {
		return nil, "", err
	}
	w := &work{c: c, held: held, sum: zero, passed: bigZero}
	weights := make([]decimal.Decimal, len(members))
	rows := make([][]formula.Input, len(members))
	weighted := false
	for index, member := range members {
		if b.quantity && member.line.Unit != b.unit {
			return w, HeldQuantityUnit, nil
		}
		if held.needsCost() && member.cost.Sign() < 0 {
			return w, HeldNegativeCost, nil
		}
		weights[index] = member.cost
		if b.quantity {
			weights[index] = member.quantity
		}
		weighted = weighted || weights[index].Sign() != 0
		row := []formula.Input{}
		if b.cost {
			row = append(row, formula.Input{Name: costRow, Value: member.line.Cost})
		}
		if b.quantity {
			row = append(row, formula.Input{Name: quantityRow, Value: member.line.Quantity})
		}
		rows[index] = row
	}
	if !weighted {
		return w, HeldZeroWeight, nil
	}
	result, err := b.revision.Compiled.EvaluateRows(b.target, nil, rows)
	if err != nil {
		return nil, "", evaluated(err)
	}
	if result.Outcome.Reason != "" {
		return w, result.Outcome.Reason, nil
	}
	count, ok := c.quantaOf(result.Outcome.Value)
	if !ok {
		return nil, "", ErrSelfCheck
	}
	if count.Sign() < 0 {
		return w, HeldNegativeOutput, nil
	}
	amount, err := c.amount(count)
	if err != nil {
		return nil, "", err
	}
	w.step(StepFormula, b.label(), b.revision.Digest, amount.String())
	if err := w.spread(Rated, amount, members, weights); err != nil {
		return nil, "", err
	}
	if !amount.Equal(w.sum) {
		return nil, "", ErrSelfCheck
	}
	w.step(StepTotal, "", "", w.sum.String())
	return w, "", nil
}

func (b *binding) label() string {
	return b.revision.Set + "/" + strconv.Itoa(b.revision.Revision)
}

func uses(out *Result, b *binding) {
	use := FormulaUse{Set: b.revision.Set, Revision: b.revision.Revision, Digest: b.revision.Digest, Epoch: b.revision.Epoch}
	for _, each := range out.Formulas {
		if each == use {
			return
		}
	}
	out.Formulas = append(out.Formulas, use)
	sort.Slice(out.Formulas, func(a, d int) bool {
		if out.Formulas[a].Set != out.Formulas[d].Set {
			return out.Formulas[a].Set < out.Formulas[d].Set
		}
		return out.Formulas[a].Revision < out.Formulas[d].Revision
	})
}
