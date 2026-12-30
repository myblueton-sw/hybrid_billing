package rating

import (
	"errors"
	"math/big"
	"sort"
	"strconv"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/allocation"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/exact"
)

var (
	bigZero = big.NewInt(0)
	bigOne  = big.NewInt(1)
)

type entry struct {
	line     Line
	cost     decimal.Decimal
	quantity decimal.Decimal
	costed   bool
	counted  bool
}

func bound(err error) error {
	if errors.Is(err, decimal.ErrResultBound) || errors.Is(err, decimal.ErrIntermediateBound) || errors.Is(err, allocation.ErrIntermediateBound) {
		return ErrLimit
	}
	return ErrSelfCheck
}

func (c *Compiled) amount(count *big.Int) (decimal.Decimal, error) {
	value, err := decimal.New(c.profile, new(big.Int).Set(count), c.scale)
	if err != nil {
		return decimal.Decimal{}, bound(err)
	}
	return value, nil
}

func (c *Compiled) share(total decimal.Decimal, ids []string, weights []decimal.Decimal) ([]decimal.Decimal, error) {
	out := make([]decimal.Decimal, len(ids))
	zero, err := c.amount(bigZero)
	if err != nil {
		return nil, err
	}
	weighted := false
	for index, weight := range weights {
		out[index] = zero
		weighted = weighted || weight.Sign() != 0
	}
	if !weighted {
		if total.Sign() != 0 {
			return nil, ErrSelfCheck
		}
		return out, nil
	}
	targets := make([]allocation.Target, len(ids))
	for index, id := range ids {
		targets[index] = allocation.Target{ID: id, Weight: weights[index]}
	}
	quantum, err := c.amount(bigOne)
	if err != nil {
		return nil, err
	}
	result, err := allocation.LargestRemainderV1(allocation.Request{Profile: c.profile, Limits: allocation.Limits{MaxTargets: c.limits.Lines, MaxIntermediateDigits: c.limits.Intermediate},
		Encoding: allocation.EncodingASCIIBytewiseV1, Total: total, Quantum: quantum, Mode: decimal.HalfEven, Targets: targets})
	if err != nil {
		return nil, bound(err)
	}
	if len(result.Shares) != len(ids) || result.RoundingComponent.Sign() != 0 {
		return nil, ErrSelfCheck
	}
	for index, part := range result.Shares {
		if part.ID != ids[index] {
			return nil, ErrSelfCheck
		}
		out[index] = part.Amount
	}
	return out, nil
}

type work struct {
	c       *Compiled
	held    *rule
	steps   []Step
	charges []Charge
	sum     decimal.Decimal
	passed  *big.Int
}

func (w *work) step(name, basis, parameter, outcome string) {
	w.steps = append(w.steps, Step{Name: name, Basis: basis, Parameter: parameter, Outcome: outcome})
}

func (w *work) charge(kind, line string, amount decimal.Decimal, always bool) error {
	if !always && amount.Sign() == 0 {
		return nil
	}
	sum, err := decimal.Add(w.c.profile, w.sum, amount)
	if err != nil {
		return bound(err)
	}
	w.sum = sum
	w.charges = append(w.charges, Charge{Rule: w.held.spec.ID, Kind: kind, Line: line, Amount: amount.String()})
	return nil
}

func (w *work) spread(kind string, total decimal.Decimal, members []*entry, weights []decimal.Decimal) error {
	ids := make([]string, len(members))
	for index, member := range members {
		ids[index] = member.line.ID
	}
	parts, err := w.c.share(total, ids, weights)
	if err != nil {
		return err
	}
	for index, part := range parts {
		if err := w.charge(kind, ids[index], part, true); err != nil {
			return err
		}
	}
	return nil
}

func (c *Compiled) base(held *rule, members []*entry, w *work) (*big.Int, error) {
	mode := c.policy.Mode
	if held.spec.Type == BasisFee {
		return c.basisFee(held, members, w)
	}
	if held.spec.Type == Flat || held.spec.Type == MonthlyFee {
		amount, err := c.amount(held.amount)
		if err != nil {
			return nil, err
		}
		w.step(StepBaseAmount, held.spec.Amount, "", amount.String())
		return new(big.Int).Set(held.amount), w.charge(FlatCharge, "", amount, false)
	}
	if held.spec.Type.costBased() {
		above, below := exact.Whole(0), exact.Whole(0)
		var rated, passed []*entry
		var ratedWeights, passedWeights []decimal.Decimal
		for _, member := range members {
			if member.cost.Sign() < 0 {
				size, err := decimal.Neg(c.profile, member.cost)
				if err != nil {
					return nil, bound(err)
				}
				value, err := of(member.cost)
				if err != nil {
					return nil, err
				}
				below = below.Plus(value)
				passed, passedWeights = append(passed, member), append(passedWeights, size)
				continue
			}
			value, err := of(member.cost)
			if err != nil {
				return nil, err
			}
			above = above.Plus(value)
			rated, ratedWeights = append(rated, member), append(ratedWeights, member.cost)
		}
		w.step(StepCostsAbove, "", "", above.Text())
		w.step(StepCostsBelow, "", "", below.Text())
		value, parameter := above, ""
		switch held.spec.Type {
		case Markup:
			value, parameter = above.Times(held.factor), held.spec.Rate
		case TargetMargin:
			divided, ok := above.Over(held.factor)
			if !ok {
				return nil, ErrSelfCheck
			}
			value, parameter = divided, held.spec.Margin
		}
		w.step(StepBase, above.Text(), parameter, value.Text())
		count, err := quanta(value, c.scale, mode)
		if err != nil {
			return nil, err
		}
		amount, err := c.amount(count)
		if err != nil {
			return nil, err
		}
		w.step(StepBaseAmount, value.Text(), c.policy.Quantum, amount.String())
		if err := w.spread(Rated, amount, rated, ratedWeights); err != nil {
			return nil, err
		}
		if w.passed, err = quanta(below, c.scale, mode); err != nil {
			return nil, err
		}
		credit, err := c.amount(w.passed)
		if err != nil {
			return nil, err
		}
		w.step(StepPassed, "", "", below.Text())
		w.step(StepPassedAmount, below.Text(), c.policy.Quantum, credit.String())
		return count, w.spread(PassedAtCost, credit, passed, passedWeights)
	}
	quantity := exact.Whole(0)
	weights := make([]decimal.Decimal, len(members))
	for index, member := range members {
		value, err := of(member.quantity)
		if err != nil {
			return nil, err
		}
		quantity = quantity.Plus(value)
		weights[index] = member.quantity
	}
	over := quantity.Minus(held.included)
	if over.Sign() < 0 {
		over = exact.Whole(0)
	}
	w.step(StepQuantity, "", "", quantity.Text())
	w.step(StepIncluded, "", "", held.included.Text())
	w.step(StepAboveIncluded, quantity.Text(), held.included.Text(), over.Text())
	value := exact.Whole(0)
	cost := func(part exact.Fraction, at price) (exact.Fraction, error) {
		priced, ok := part.Times(at.amount).Over(exact.Whole(at.per))
		if !ok {
			return exact.Fraction{}, ErrSelfCheck
		}
		return priced, nil
	}
	var err error
	switch held.spec.Type {
	case UnitPrice:
		if value, err = cost(over, held.price); err != nil {
			return nil, err
		}
	case Graduated:
		lower := exact.Whole(0)
		for _, each := range held.tiers {
			top := over
			if each.bounded && each.upTo.Less(over) {
				top = each.upTo
			}
			part := top.Minus(lower)
			if part.Sign() <= 0 {
				break
			}
			priced, err := cost(part, each.price)
			if err != nil {
				return nil, err
			}
			w.step(StepTier, part.Text(), each.price.text+"/"+strconv.FormatInt(each.price.per, 10), priced.Text())
			value = value.Plus(priced)
			lower = top
		}
	case Volume:
		for _, each := range held.tiers {
			if over.Sign() == 0 {
				break
			}
			if each.bounded && each.upTo.Less(over) {
				continue
			}
			if value, err = cost(over, each.price); err != nil {
				return nil, err
			}
			w.step(StepTier, over.Text(), each.price.text+"/"+strconv.FormatInt(each.price.per, 10), value.Text())
			break
		}
	}
	w.step(StepBase, over.Text(), "", value.Text())
	count, err := quanta(value, c.scale, mode)
	if err != nil {
		return nil, err
	}
	amount, err := c.amount(count)
	if err != nil {
		return nil, err
	}
	w.step(StepBaseAmount, value.Text(), c.policy.Quantum, amount.String())
	return count, w.spread(Rated, amount, members, weights)
}

func (c *Compiled) settle(held *rule, members []*entry) (*work, error) {
	zero, err := c.amount(bigZero)
	if err != nil {
		return nil, err
	}
	w := &work{c: c, held: held, sum: zero, passed: bigZero}
	left, err := c.base(held, members, w)
	if err != nil {
		return nil, err
	}
	for _, each := range held.discounts {
		before, err := c.amount(left)
		if err != nil {
			return nil, err
		}
		size := each.fixed
		if each.percent {
			units, ok := exact.Units(left, 0)
			if !ok {
				return nil, ErrSelfCheck
			}
			if size, err = quanta(units.Times(each.rate), 0, c.policy.Mode); err != nil {
				return nil, err
			}
		}
		if size.Cmp(left) > 0 {
			size = left
		}
		taken, err := c.amount(new(big.Int).Neg(size))
		if err != nil {
			return nil, err
		}
		left = new(big.Int).Sub(left, size)
		w.step(StepDiscount, before.String(), each.text, taken.String())
		if err := w.charge(DiscountCharge, "", taken, false); err != nil {
			return nil, err
		}
	}
	for _, limit := range []struct {
		name, kind, text string
		at               *big.Int
		below            int
	}{{StepMinimum, MinimumTopUp, held.spec.Minimum, held.minimum, -1}, {StepMaximum, MaximumCap, held.spec.Maximum, held.maximum, 1}} {
		if limit.at == nil {
			continue
		}
		before, err := c.amount(left)
		if err != nil {
			return nil, err
		}
		change := new(big.Int)
		if left.Cmp(limit.at) == limit.below {
			change.Sub(limit.at, left)
			left = limit.at
		}
		moved, err := c.amount(change)
		if err != nil {
			return nil, err
		}
		w.step(limit.name, before.String(), limit.text, moved.String())
		if err := w.charge(limit.kind, "", moved, false); err != nil {
			return nil, err
		}
	}
	whole, err := c.amount(new(big.Int).Add(left, w.passed))
	if err != nil {
		return nil, err
	}
	if !whole.Equal(w.sum) {
		return nil, ErrSelfCheck
	}
	w.step(StepTotal, "", "", w.sum.String())
	return w, nil
}

func (c *Compiled) read(line Line) (*entry, bool) {
	made := &entry{line: line}
	if !validID(line.ID) || !line.Class.known() || line.Currency != c.policy.Currency || (line.Usage != "" && !validID(line.Usage)) {
		return nil, false
	}
	for _, key := range []string{line.SKU, line.Service, line.Group} {
		if key != "" && !validID(key) {
			return nil, false
		}
	}
	var err error
	if line.Cost != "" {
		if made.cost, err = decimal.Parse(c.profile, line.Cost); err != nil {
			return nil, false
		}
		made.costed = true
	}
	if line.Quantity != "" {
		if made.quantity, err = decimal.Parse(c.profile, line.Quantity); err != nil || (line.Usage == "" && strings.HasPrefix(line.Quantity, "-")) {
			return nil, false
		}
		made.counted = true
	}
	return made, true
}

func (c *Compiled) Rate(lines []Line) (Result, error) {
	return c.RateIn(Period{}, lines)
}

func (p Period) fullMonth() bool {
	if !p.valid() || p.From[8:] != "01" || p.To[8:] != "01" {
		return false
	}
	monthIndex := func(day string) int {
		year, _ := strconv.Atoi(day[:4])
		month, _ := strconv.Atoi(day[5:7])
		return 12*year + month
	}
	return monthIndex(p.To) == monthIndex(p.From)+1
}

func (c *Compiled) RateIn(period Period, lines []Line) (Result, error) {
	if c == nil || !c.profile.Valid() || (period != Period{} && !period.valid()) || (period == Period{} && (len(c.aliases) > 0 || c.windows)) {
		return Result{}, ErrInvalid
	}
	if c.monthly && !period.fullMonth() {
		return Result{}, ErrInvalid
	}
	if len(lines) > c.limits.Lines {
		return Result{}, ErrLimit
	}
	entries := make([]*entry, 0, len(lines))
	seen := map[string]bool{}
	for _, line := range lines {
		made, formed := c.read(line)
		if c.sellable["Used"] {
			formed = formed && line.Class == CSPUsage && (line.Outcome == "Used" || line.Outcome == "Unused")
		} else if formed && line.Outcome != "" && (!outcomes[line.Outcome] || len(c.sellable) == 0) {
			formed = false
		}
		if !formed || seen[line.ID] {
			return Result{}, ErrInvalid
		}
		seen[line.ID] = true
		entries = append(entries, made)
	}
	sort.Slice(entries, func(a, b int) bool { return entries[a].line.ID < entries[b].line.ID })
	entries, gone := c.alias(period, entries)
	entries, netted, err := c.net(entries)
	if err != nil {
		return Result{}, err
	}
	out := Result{Netted: netted, PolicyID: c.policy.ID, Version: c.policy.Version, Currency: c.policy.Currency, CostBasis: c.policy.CostBasis, Path: c.policy.Path, Quantum: c.policy.Quantum, Mode: c.policy.Mode,
		ProfileID: c.profile.ID(), ProfileRevision: c.profile.Revision(), Algorithm: Algorithm, Lines: len(lines), NoRuleHeld: true}
	reasons := map[string]int{}
	exclude := func(line, reason string) {
		out.Excluded = append(out.Excluded, Excluded{Line: line, Reason: reason})
		reasons[reason]++
	}
	for _, line := range lines {
		if gone[line.ID] {
			exclude(line.ID, AliasNotEffective)
		}
	}
	members := map[*rule][]*entry{}
	for _, made := range entries {
		if made.line.Outcome != "" && !c.sellable[made.line.Outcome] {
			out.NotSold = append(out.NotSold, Unsold{Line: made.line.ID, Outcome: made.line.Outcome})
			continue
		}
		held, late := c.match(made.line, period)
		judge := held
		if judge == nil {
			judge = late
		}
		switch {
		case !judge.admits(made.line.Class, c.eligible[made.line.Class]):
			exclude(made.line.ID, ClassNotEligible)
		case late != nil:
			exclude(made.line.ID, PriceNotEffective)
		case held == nil:
			exclude(made.line.ID, NoRule)
		default:
			members[held] = append(members[held], made)
		}
	}
	total, err := c.amount(bigZero)
	if err != nil {
		return Result{}, err
	}
	for _, held := range c.rules {
		group := members[held]
		if len(group) == 0 && held.spec.Type != MonthlyFee {
			continue
		}
		if held.bound != nil {
			uses(&out, held.bound)
		}
		unknown := 0
		for _, made := range group {
			if (held.needsCost() && !made.costed) || (held.needsQuantity() && !made.counted) {
				unknown++
			}
		}
		if unknown > 0 {
			out.NoRuleHeld = false
			for _, made := range group {
				switch {
				case held.needsCost() && !made.costed:
					exclude(made.line.ID, CostNotKnown)
				case held.needsQuantity() && !made.counted:
					exclude(made.line.ID, QuantityNotKnown)
				default:
					exclude(made.line.ID, RuleHeld)
				}
			}
			out.Traces = append(out.Traces, held.trace([]Step{{Name: StepHeld, Outcome: strconv.Itoa(unknown)}}, "0"))
			continue
		}
		if below := short(group); below > 0 {
			out.NoRuleHeld = false
			for _, made := range group {
				exclude(made.line.ID, RuleHeld)
			}
			out.Traces = append(out.Traces, held.trace([]Step{{Name: StepHeld, Parameter: HeldNegativeNet, Outcome: strconv.Itoa(below)}}, "0"))
			continue
		}
		if held.basis != nil {
			sum, err := c.basisSum(group)
			if err != nil {
				return Result{}, err
			}
			if sum.Sign() < 0 {
				out.NoRuleHeld = false
				for _, made := range group {
					exclude(made.line.ID, RuleHeld)
				}
				out.Traces = append(out.Traces, held.trace([]Step{{Name: StepHeld, Parameter: HeldNegativeBasis, Outcome: sum.String()}}, "0"))
				continue
			}
			for _, made := range group {
				out.Basis = append(out.Basis, BasisLine{Line: made.line.ID, Rule: held.spec.ID})
			}
		}
		if held.bound != nil {
			done, reason, err := c.priced(held, group)
			if err != nil {
				return Result{}, err
			}
			if reason != "" {
				out.NoRuleHeld = false
				for _, made := range group {
					exclude(made.line.ID, RuleHeld)
				}
				out.Traces = append(out.Traces, held.trace([]Step{{Name: StepFormulaHeld, Basis: held.bound.label(), Parameter: held.bound.revision.Digest, Outcome: reason}}, "0"))
				continue
			}
			out.Charges = append(out.Charges, done.charges...)
			out.Traces = append(out.Traces, held.trace(done.steps, done.sum.String()))
			if total, err = decimal.Add(c.profile, total, done.sum); err != nil {
				return Result{}, bound(err)
			}
			continue
		}
		done, err := c.settle(held, group)
		if err != nil {
			return Result{}, err
		}
		if held.spec.Type == Flat {
			for _, made := range group {
				out.Covered = append(out.Covered, Covered{Line: made.line.ID, Rule: held.spec.ID})
			}
		}
		out.Charges = append(out.Charges, done.charges...)
		out.Traces = append(out.Traces, held.trace(done.steps, done.sum.String()))
		if total, err = decimal.Add(c.profile, total, done.sum); err != nil {
			return Result{}, bound(err)
		}
	}
	sort.Slice(out.Excluded, func(a, b int) bool { return out.Excluded[a].Line < out.Excluded[b].Line })
	sort.Slice(out.Covered, func(a, b int) bool { return out.Covered[a].Line < out.Covered[b].Line })
	sort.Slice(out.Basis, func(a, b int) bool { return out.Basis[a].Line < out.Basis[b].Line })
	for _, reason := range []string{ClassNotEligible, NoRule, CostNotKnown, QuantityNotKnown, AliasNotEffective, PriceNotEffective, RuleHeld} {
		if reasons[reason] > 0 {
			out.Exclusions = append(out.Exclusions, Count{Reason: reason, Lines: reasons[reason]})
		}
	}
	out.Total = total.String()
	return out, nil
}

func (r *rule) trace(steps []Step, total string) Trace {
	if r.spec.Source != "" {
		steps = append([]Step{{Name: StepSource, Outcome: r.spec.Source}}, steps...)
	}
	return Trace{Rule: r.spec.ID, Steps: steps, Total: total}
}
