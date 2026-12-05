package sharedpool

import (
	"errors"
	"sort"

	"github.com/myblueton-sw/hybrid_billing/modules/allocation"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

func (held *run) unknown() int {
	count := 0
	for _, part := range held.chunks {
		for _, entry := range part.weights {
			if !entry.known {
				count++
			}
		}
	}
	return count
}

func (r *Registry) same(a, b decimal.Decimal) bool {
	order, err := decimal.Cmp(r.profile, a, b)
	return err == nil && order == 0
}

func (r *Registry) store(held *run, shares []Share, amounts []decimal.Decimal) bool {
	classes := map[Bearer]decimal.Decimal{}
	all, classed, others := r.zero, r.zero, r.zero
	residual, has := r.zero, false
	var err error
	for index, share := range shares {
		class, known := classes[share.Bearer]
		if !known {
			class = r.zero
		}
		if class, err = decimal.Add(r.profile, class, amounts[index]); err != nil {
			return false
		}
		classes[share.Bearer] = class
		if all, err = decimal.Add(r.profile, all, amounts[index]); err != nil {
			return false
		}
		if share.Residual {
			if residual, err = decimal.Add(r.profile, residual, amounts[index]); err != nil {
				return false
			}
			has = true
			continue
		}
		if others, err = decimal.Add(r.profile, others, amounts[index]); err != nil {
			return false
		}
	}
	byBearer := map[Bearer]string{}
	for class, sum := range classes {
		byBearer[class] = sum.String()
		if classed, err = decimal.Add(r.profile, classed, sum); err != nil {
			return false
		}
	}
	whole, err := decimal.Add(r.profile, others, residual)
	if err != nil || !r.same(all, held.home.amount) || !r.same(classed, held.home.amount) || !r.same(whole, held.home.amount) {
		return false
	}
	totals, fine := r.totals(shares, amounts, byBearer)
	if !fine {
		return false
	}
	held.shares, held.byBearer, held.totals = shares, byBearer, totals
	if has {
		held.residual = residual.String()
	}
	return true
}

func (r *Registry) Seal(workspaceID, name string, number int, id string, actor string) (State, error) {
	defer r.leave()
	if !r.enter() || !validID(actor) || !validID(workspaceID) || !validID(name) || number < 1 || !validID(id) {
		return "", ErrInvalid
	}
	held := r.lookup(workspaceID, name, number, id)
	if held == nil {
		return "", ErrNotFound
	}
	if held.judged {
		return held.state, nil
	}
	if held.state != Staging || len(held.chunks) != held.spec.total() {
		return "", ErrRejected
	}
	trial := *held
	state, err := r.trial(&trial)
	if err != nil {
		return "", err
	}
	if err := r.note(Op{Kind: OpSeal, Workspace: workspaceID, Actor: actor, Pool: name, Number: number, Run: id, State: state, Digest: trial.digest}); err != nil {
		return "", err
	}
	r.adopt(held, &trial)
	return state, nil
}

func (r *Registry) trial(made *run) (State, error) {
	home := made.home.home
	before := home.sequence
	state, err := r.judge(made)
	home.sequence = before
	return state, err
}

func (r *Registry) adopt(held, made *run) {
	*held = *made
	held.touch(r)
}

func (r *Registry) allocate(step basis, kind StepKind, entries []staged) (outcome, error) {
	for _, one := range entries {
		if !one.known {
			return outcome{hold: WeightNotKnown}, nil
		}
	}
	sum := r.zero
	var err error
	for _, one := range entries {
		if sum, err = decimal.Add(r.profile, sum, one.value); err != nil {
			return outcome{}, ErrLimit
		}
	}
	denominator := sum
	switch step.spec.Denominator {
	case ByCapacity:
		denominator = step.capacity
	case ByAmount:
		denominator = step.amount
	}
	order, err := decimal.Cmp(r.profile, sum, denominator)
	if err != nil {
		return outcome{}, ErrSelfCheck
	}
	hold := ""
	switch {
	case denominator.Sign() == 0:
		hold = ZeroDenominator
	case step.spec.Denominator == ByCapacity && order > 0:
		hold = OverCapacity
	case step.spec.Denominator == ByAmount && order != 0:
		hold = AttributionMismatch
	}
	if hold != "" {
		return outcome{hold: hold, sum: sum.String()}, nil
	}
	unused, err := decimal.Sub(r.profile, denominator, sum)
	if err != nil || unused.Sign() < 0 {
		return outcome{}, ErrSelfCheck
	}
	residual := residualOf(kind)
	targets := make([]allocation.Target, 0, len(entries)+1)
	shares := make([]Share, 0, len(entries)+1)
	for _, one := range entries {
		targets = append(targets, allocation.Target{ID: one.weight.Target, Weight: one.value})
		shares = append(shares, Share{Step: kind, Target: one.weight.Target, Bearer: one.weight.Bearer, Weight: one.weight.Weight})
	}
	targets = append(targets, allocation.Target{ID: residual, Weight: unused})
	shares = append(shares, Share{Step: kind, Target: residual, Bearer: step.spec.ResidualBearer, Weight: unused.String(), Residual: true})
	why := Rounding
	if unused.Sign() > 0 {
		why = BelowCapacity
	}
	result, err := allocation.FloorResidualV1(allocation.ResidualRequest{Request: allocation.Request{Profile: r.profile, Limits: allocation.Limits{MaxTargets: r.limits.Targets + 1, MaxIntermediateDigits: r.limits.Intermediate},
		Encoding: allocation.EncodingASCIIBytewiseV1, Total: step.amount, Quantum: step.quantum, Mode: decimal.HalfEven, Targets: targets}, Residual: residual})
	switch {
	case errors.Is(err, decimal.ErrResultBound) || errors.Is(err, decimal.ErrIntermediateBound) || errors.Is(err, allocation.ErrIntermediateBound):
		return outcome{}, ErrLimit
	case err != nil || result.Algorithm != allocation.ResidualAlgorithm || result.Residual != residual || len(result.Shares) != len(shares) || !r.same(result.Denominator, denominator) || result.RoundingComponent.Sign() != 0:
		return outcome{}, ErrSelfCheck
	}
	sort.Slice(shares, func(a, b int) bool { return shares[a].Target < shares[b].Target })
	amounts := make([]decimal.Decimal, len(shares))
	total, kept := r.zero, r.zero
	for index := range shares {
		share := result.Shares[index]
		if share.ID != shares[index].Target || share.Amount.Sign() < 0 {
			return outcome{}, ErrSelfCheck
		}
		shares[index].Amount, amounts[index] = share.Amount.String(), share.Amount
		if total, err = decimal.Add(r.profile, total, share.Amount); err != nil {
			return outcome{}, ErrLimit
		}
		if share.ID == residual {
			kept = share.Amount
		}
	}
	if !r.same(total, step.amount) {
		return outcome{}, ErrSelfCheck
	}
	return outcome{sum: sum.String(), shares: shares, amounts: amounts, view: StepView{WeightSum: sum.String(), Denominator: denominator.String(), Residual: kept.String(), ResidualReason: why}}, nil
}

func (r *Registry) settle(step basis, kind StepKind, entries []staged, alternative Alternative) outcome {
	shares := make([]Share, 0, len(entries)+1)
	for _, one := range entries {
		shares = append(shares, Share{Step: kind, Target: one.weight.Target, Bearer: one.weight.Bearer, Weight: one.weight.Weight, Amount: r.zero.String()})
	}
	shares = append(shares, Share{Step: kind, Target: residualOf(kind), Bearer: alternative.Bearer, Weight: r.zero.String(), Amount: step.amount.String(), Residual: true})
	sort.Slice(shares, func(a, b int) bool { return shares[a].Target < shares[b].Target })
	amounts := make([]decimal.Decimal, len(shares))
	for index, share := range shares {
		amounts[index] = r.zero
		if share.Residual {
			amounts[index] = step.amount
		}
	}
	return outcome{shares: shares, amounts: amounts, view: StepView{Residual: step.amount.String(), ResidualReason: RecordedAlternative}}
}

func (r *Registry) judge(held *run) (State, error) {
	var shares []Share
	var amounts []decimal.Decimal
	var views []StepView
	single := len(held.home.steps) == 0
	prior := map[string]decimal.Decimal{}
	for _, step := range held.home.bases() {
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
		var got outcome
		var err error
		if alternative, found := held.settled[kind]; found {
			got = r.settle(step, kind, entries, alternative)
		} else if got, err = r.allocate(step, kind, entries); err != nil {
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
	held.state, held.judged, held.residualWhy = Sealed, true, PerStep
	if single {
		held.residualWhy, held.denominator = views[0].ResidualReason, views[0].Denominator
		if views[0].ResidualReason != RecordedAlternative {
			held.weightSum = views[0].WeightSum
		}
	} else {
		held.views = views
	}
	held.digest = r.digest(held)
	held.touch(r)
	return Sealed, nil
}
