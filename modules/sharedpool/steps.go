package sharedpool

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strconv"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type basis struct {
	spec     Step
	amount   decimal.Decimal
	quantum  decimal.Decimal
	capacity decimal.Decimal
}

func residualOf(kind StepKind) string {
	if kind == "" {
		return residualID
	}
	return residualID + ":" + string(kind)
}

func (r *Registry) openSteps(spec Spec, quantum, amount decimal.Decimal) ([]basis, error) {
	if spec.Capacity != "" || spec.Denominator != "" || spec.ResidualBearer != "" {
		return nil, ErrInvalid
	}
	out := make([]basis, 0, len(spec.Steps))
	sum := r.zero
	last := 0
	for _, step := range spec.Steps {
		rank := step.Kind.rank()
		value, formed := r.number(step.Amount)
		_, fraction, _ := strings.Cut(step.Amount, ".")
		if rank <= last || !formed || len(fraction) > maxAmountFraction || value.Scale() > quantum.Scale() || !step.ResidualBearer.residual() {
			return nil, ErrInvalid
		}
		last = rank
		made := basis{spec: step, amount: value, quantum: quantum}
		if step.Kind == Common {
			if step.Key == "" {
				made.spec.Key = ToResidual
			}
			switch {
			case made.spec.Key == ToResidual && step.Denominator == "" && step.Capacity == "":
			case made.spec.Key == ProportionalToPrior && step.Denominator == ByWeights && step.Capacity == "":
			default:
				return nil, ErrInvalid
			}
		} else {
			if step.Key != "" || !step.Denominator.known() || (step.Denominator == ByCapacity) != (step.Capacity != "") {
				return nil, ErrInvalid
			}
			if step.Denominator == ByCapacity {
				capacity, stated := r.number(step.Capacity)
				if !stated || capacity.Sign() <= 0 {
					return nil, ErrInvalid
				}
				made.capacity = capacity
			}
		}
		if value.Sign() == 0 {
			continue
		}
		var err error
		if sum, err = decimal.Add(r.profile, sum, value); err != nil {
			return nil, ErrLimit
		}
		out = append(out, made)
	}
	if !r.same(sum, amount) {
		return nil, ErrStepsDoNotAddUp
	}
	if len(out) == 0 {
		return nil, ErrInvalid
	}
	return out, nil
}

func (s RunSpec) shaped() bool {
	if len(s.Steps) == 0 {
		return s.Chunks >= 1
	}
	if s.Chunks != 0 {
		return false
	}
	last := 0
	for _, step := range s.Steps {
		rank := step.Kind.rank()
		if rank <= last || (step.Kind == Common) != (step.Chunks == 0) || step.Chunks < 0 {
			return false
		}
		last = rank
	}
	return true
}

func (s RunSpec) within(limit int) bool {
	if s.Chunks > limit {
		return false
	}
	for _, step := range s.Steps {
		if step.Chunks > limit {
			return false
		}
	}
	return true
}

func (s RunSpec) same(other RunSpec) bool {
	if s.ID != other.ID || s.Purpose != other.Purpose || s.Chunks != other.Chunks || len(s.Steps) != len(other.Steps) {
		return false
	}
	for index, step := range s.Steps {
		if step != other.Steps[index] {
			return false
		}
	}
	return true
}

func (s RunSpec) declared(kind StepKind) int {
	if kind == "" {
		return s.Chunks
	}
	for _, step := range s.Steps {
		if step.Kind == kind {
			return step.Chunks
		}
	}
	return 0
}

func (s RunSpec) total() int {
	count := s.Chunks
	for _, step := range s.Steps {
		count += step.Chunks
	}
	return count
}

func (home *version) fits(spec RunSpec) bool {
	if len(home.steps) == 0 {
		return len(spec.Steps) == 0
	}
	if len(spec.Steps) != len(home.steps) {
		return false
	}
	for index, step := range home.steps {
		if spec.Steps[index].Kind != step.spec.Kind {
			return false
		}
	}
	return true
}

func (held *run) stepEntries(kind StepKind) []staged {
	var out []staged
	for at, part := range held.chunks {
		if at.step == kind {
			out = append(out, part.weights...)
		}
	}
	return out
}

func (held *run) staged(kind StepKind) int {
	count := 0
	for at := range held.chunks {
		if at.step == kind {
			count++
		}
	}
	return count
}

type outcome struct {
	hold    string
	sum     string
	shares  []Share
	amounts []decimal.Decimal
	view    StepView
}

func (r *Registry) sealSteps(held *run) (State, error) {
	var shares []Share
	var amounts []decimal.Decimal
	var views []StepView
	prior := map[string]decimal.Decimal{}
	for _, step := range held.home.steps {
		kind := step.spec.Kind
		view := StepView{Kind: kind, Amount: step.spec.Amount, Declared: held.spec.declared(kind), Staged: held.staged(kind)}
		if kind == Common && step.spec.Key == ToResidual {
			shares = append(shares, Share{Step: Common, Target: residualOf(Common), Bearer: step.spec.ResidualBearer, Weight: r.zero.String(), Amount: step.amount.String(), Residual: true})
			amounts = append(amounts, step.amount)
			view.WeightSum, view.Denominator, view.Residual, view.ResidualReason = r.zero.String(), r.zero.String(), step.spec.Amount, CommonCost
			views = append(views, view)
			continue
		}
		entries := held.stepEntries(kind)
		if kind == Common {
			entries = nil
			for target, sum := range prior {
				entries = append(entries, staged{weight: Weight{Target: target, Bearer: Organization, Weight: sum.String()}, value: sum, known: true})
			}
		}
		got, err := r.allocate(step, kind, entries)
		if err != nil {
			return "", err
		}
		if got.hold != "" {
			held.state, held.judged, held.hold, held.holdStep, held.weightSum = Held, true, got.hold, kind, got.sum
			held.touch(r)
			return Held, nil
		}
		for index, share := range got.shares {
			shares = append(shares, share)
			amounts = append(amounts, got.amounts[index])
			if share.Bearer != Organization {
				continue
			}
			before, found := prior[share.Target]
			if !found {
				before = r.zero
			}
			if prior[share.Target], err = decimal.Add(r.profile, before, got.amounts[index]); err != nil {
				return "", ErrLimit
			}
		}
		view.WeightSum, view.Denominator, view.Residual, view.ResidualReason = got.view.WeightSum, got.view.Denominator, got.view.Residual, got.view.ResidualReason
		views = append(views, view)
	}
	if !r.store(held, shares, amounts) {
		return "", ErrSelfCheck
	}
	held.state, held.judged, held.views, held.residualWhy = Sealed, true, views, PerStep
	held.digest = r.digest(held)
	held.touch(r)
	return Sealed, nil
}

func (s Share) Key() string {
	if s.Step == "" {
		return s.Target
	}
	return strconv.Itoa(s.Step.rank()) + ":" + s.Target
}

func (r *Registry) totals(shares []Share, amounts []decimal.Decimal, byBearer map[Bearer]string) ([]Total, bool) {
	sums := map[string]decimal.Decimal{}
	bearers := map[string]Bearer{}
	for index, share := range shares {
		before, found := sums[share.Target]
		if !found {
			before = r.zero
		} else if bearers[share.Target] != share.Bearer {
			return nil, false
		}
		after, err := decimal.Add(r.profile, before, amounts[index])
		if err != nil {
			return nil, false
		}
		sums[share.Target], bearers[share.Target] = after, share.Bearer
	}
	out := make([]Total, 0, len(sums))
	classes := map[Bearer]decimal.Decimal{}
	for target, sum := range sums {
		out = append(out, Total{Target: target, Bearer: bearers[target], Amount: sum.String()})
		class, found := classes[bearers[target]]
		if !found {
			class = r.zero
		}
		var err error
		if classes[bearers[target]], err = decimal.Add(r.profile, class, sum); err != nil {
			return nil, false
		}
	}
	if len(classes) != len(byBearer) {
		return nil, false
	}
	for class, sum := range classes {
		if sum.String() != byBearer[class] {
			return nil, false
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Target < out[b].Target })
	return out, true
}

func (r *Registry) digest(held *run) string {
	fields := []string{held.home.algorithm, held.home.print, residualID}
	kinds := []StepKind{""}
	if len(held.home.steps) > 0 {
		kinds = kinds[:0]
		for _, step := range held.home.steps {
			kinds = append(kinds, step.spec.Kind)
		}
	}
	for _, kind := range kinds {
		entries := held.stepEntries(kind)
		sort.Slice(entries, func(a, b int) bool { return entries[a].weight.Target < entries[b].weight.Target })
		fields = append(fields, "step", string(kind), residualOf(kind), strconv.Itoa(len(entries)))
		for _, one := range entries {
			fields = append(fields, one.weight.Target, string(one.weight.Bearer), "="+one.weight.Weight)
		}
	}
	fields = append(fields, "shares", strconv.Itoa(len(held.shares)))
	for _, share := range held.shares {
		fields = append(fields, string(share.Step), share.Target, string(share.Bearer), share.Weight, share.Amount, strconv.FormatBool(share.Residual))
	}
	sum := sha256.Sum256([]byte(join(fields...)))
	return hex.EncodeToString(sum[:])
}
