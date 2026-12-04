package formula

import (
	"sort"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/exact"
)

type computed struct {
	exact  exact.Fraction
	seen   exact.Fraction
	value  string
	reason string
}

type run struct {
	compiled *Compiled
	values   []*exact.Fraction
	rows     [][]*exact.Fraction
	row      []*exact.Fraction
	results  []computed
}

func (r *run) within(value exact.Fraction) (exact.Fraction, string, error) {
	if value.Digits() > r.compiled.limits.Digits {
		return exact.Fraction{}, "", ErrLimit
	}
	return value, "", nil
}

func (r *run) divided(left, right exact.Fraction) (exact.Fraction, string, error) {
	value, ok := left.Over(right)
	if !ok {
		return exact.Fraction{}, "", ErrInvalid
	}
	return r.within(value)
}

func truth(holds bool) exact.Fraction {
	if holds {
		return exact.Whole(1)
	}
	return exact.Whole(0)
}

func (r *run) eval(s *step) (exact.Fraction, string, error) {
	switch s.kind {
	case NodeConstant:
		return s.value, "", nil
	case NodeVariable:
		values := r.values
		if s.row {
			values = r.row
		}
		if s.variable >= len(values) || values[s.variable] == nil {
			return exact.Fraction{}, ReasonNotKnown, nil
		}
		return *values[s.variable], "", nil
	case NodeSum:
		return r.total(s)
	case NodeReference:
		result := r.results[s.formula]
		return result.seen, result.reason, nil
	case NodeIf:
		test, reason, err := r.eval(s.test)
		if err != nil || reason != "" {
			return exact.Fraction{}, reason, err
		}
		if test.Sign() != 0 {
			return r.eval(s.left)
		}
		return r.eval(s.right)
	}
	left, reason, err := r.eval(s.left)
	if err != nil || reason != "" {
		return exact.Fraction{}, reason, err
	}
	right, reason, err := r.eval(s.right)
	if err != nil || reason != "" {
		return exact.Fraction{}, reason, err
	}
	switch s.kind {
	case NodeAdd:
		return r.within(left.Plus(right))
	case NodeSub:
		return r.within(left.Minus(right))
	case NodeMul:
		return r.within(left.Times(right))
	case NodeDiv:
		if right.Sign() == 0 {
			return exact.Fraction{}, ReasonDivideByZero, nil
		}
		return r.divided(left, right)
	case NodeLt:
		return truth(left.Less(right)), "", nil
	case NodeLe:
		return truth(!right.Less(left)), "", nil
	case NodeEq:
		return truth(!left.Less(right) && !right.Less(left)), "", nil
	case NodeMin:
		if right.Less(left) {
			return r.within(right)
		}
		return r.within(left)
	case NodeMax:
		if left.Less(right) {
			return r.within(right)
		}
		return r.within(left)
	}
	if right.Sign() < 0 || !right.Less(exact.Whole(1)) {
		return exact.Fraction{}, ReasonMarginRange, nil
	}
	return r.divided(left, exact.Whole(1).Minus(right))
}

func (r *run) total(s *step) (exact.Fraction, string, error) {
	sum := exact.Whole(0)
	for _, row := range r.rows {
		r.row = row
		value, reason, err := r.eval(s.left)
		r.row = nil
		if err != nil || reason != "" {
			return exact.Fraction{}, reason, err
		}
		if sum, _, err = r.within(sum.Plus(value)); err != nil {
			return exact.Fraction{}, "", err
		}
	}
	return sum, "", nil
}

func (r *run) outcome(index int) Outcome {
	u, result := r.compiled.units[index], r.results[index]
	out := Outcome{Formula: u.id, Type: u.output, Reason: result.reason}
	if result.reason == "" {
		out.Value, out.Exact = result.value, result.exact.Text()
	}
	return out
}

func formed(profile decimal.Profile, inputs []Input) bool {
	given := map[string]bool{}
	for _, input := range inputs {
		if !validID(input.Name) || given[input.Name] || len(input.Value) > maxNumberBytes {
			return false
		}
		given[input.Name] = true
		if input.Value == "" {
			continue
		}
		if _, err := decimal.Parse(profile, input.Value); err != nil {
			return false
		}
	}
	return true
}

func (c *Compiled) read(inputs []Input, slots map[string]int) ([]*exact.Fraction, error) {
	if len(inputs) > c.limits.Variables {
		return nil, ErrLimit
	}
	if !formed(c.profile, inputs) {
		return nil, ErrInvalid
	}
	values := make([]*exact.Fraction, len(slots))
	for _, input := range inputs {
		slot, declared := slots[input.Name]
		if !declared {
			return nil, ErrInvalid
		}
		if input.Value != "" {
			parsed, _ := decimal.Parse(c.profile, input.Value)
			value, ok := exact.Of(parsed)
			if !ok {
				return nil, ErrInvalid
			}
			values[slot] = &value
		}
	}
	return values, nil
}

func (c *Compiled) Evaluate(target string, inputs []Input) (Result, error) {
	return c.EvaluateRows(target, inputs, nil)
}

func (c *Compiled) EvaluateRows(target string, inputs []Input, rows [][]Input) (Result, error) {
	if len(rows) > c.limits.Rows {
		return Result{}, ErrLimit
	}
	values, err := c.read(inputs, c.variables)
	if err != nil {
		return Result{}, err
	}
	rowValues := make([][]*exact.Fraction, len(rows))
	for index, row := range rows {
		if rowValues[index], err = c.read(row, c.rows); err != nil {
			return Result{}, err
		}
	}
	if !validID(target) {
		return Result{}, ErrInvalid
	}
	chosen, ok := c.targets[target]
	if !ok {
		return Result{}, ErrNotFound
	}
	needed := make([]bool, len(c.units))
	needed[chosen] = true
	stack := []int{chosen}
	for len(stack) > 0 {
		index := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, ref := range c.units[index].refs {
			if !needed[ref] {
				needed[ref] = true
				stack = append(stack, ref)
			}
		}
	}
	r := &run{compiled: c, values: values, rows: rowValues, results: make([]computed, len(c.units))}
	for _, index := range c.order {
		if !needed[index] {
			continue
		}
		u := c.units[index]
		value, reason, err := r.eval(u.root)
		if err != nil {
			return Result{}, err
		}
		result := computed{reason: reason}
		if reason == "" {
			units, ok := value.Quanta(u.scale, u.mode)
			if !ok {
				return Result{}, ErrInvalid
			}
			rounded, err := decimal.New(c.profile, units, u.scale)
			if err != nil {
				return Result{}, ErrLimit
			}
			result.exact, result.seen, result.value = value, value, rounded.String()
			if u.output.Kind == KindMoney {
				if result.seen, ok = exact.Units(units, u.scale); !ok {
					return Result{}, ErrInvalid
				}
			}
		}
		r.results[index] = result
	}
	out := Result{Semantics: c.semantics, ProfileID: c.profile.ID(), ProfileRevision: c.profile.Revision(), Target: target, Outcome: r.outcome(chosen), Reached: []Outcome{}}
	for index := range c.units {
		if needed[index] && index != chosen {
			out.Reached = append(out.Reached, r.outcome(index))
		}
	}
	sort.Slice(out.Reached, func(a, b int) bool { return out.Reached[a].Formula < out.Reached[b].Formula })
	return out, nil
}
