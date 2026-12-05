package sharedpool

import (
	"fmt"
	"math/big"
	"math/rand"
	"sort"
	"strings"
	"testing"
	"time"
)

type mStep struct {
	spec    Step
	amount  *big.Rat
	weights []Weight
}

type mShare struct {
	step     StepKind
	target   string
	bearer   Bearer
	weight   string
	amount   *big.Rat
	exact    *big.Rat
	residual bool
}

type stepCase struct {
	quantum *big.Rat
	spec    Spec
	kept    []mStep
}

var stepBearers = []Bearer{Organization, Organization, Organization, MSP, Unattributed}

func randomStepCase(rnd *rand.Rand) stepCase {
	quantum, text := big.NewRat(1, 1), "1"
	if rnd.Intn(3) == 0 {
		quantum, text = big.NewRat(1, 100), "0.01"
	}
	targets := []string{"a", "b", "c", "d", "e"}
	bearers := map[string]Bearer{}
	for _, target := range targets {
		bearers[target] = stepBearers[rnd.Intn(len(stepBearers))]
	}
	weightText := func() string {
		switch rnd.Intn(30) {
		case 0:
			return ""
		case 1, 2, 3, 4, 5, 6:
			return "0"
		case 7, 8, 9:
			return fmt.Sprintf("%d.%d", rnd.Intn(5), rnd.Intn(10))
		default:
			return fmt.Sprint(1 + rnd.Intn(9))
		}
	}
	made := stepCase{quantum: quantum}
	total := new(big.Rat)
	var steps []Step
	for _, kind := range stepOrder {
		if rnd.Intn(5) < 2 {
			continue
		}
		units := rnd.Intn(400)
		if rnd.Intn(8) == 0 {
			units = 0
		}
		amount := new(big.Rat).Mul(big.NewRat(int64(units), 1), quantum)
		step := Step{Kind: kind, Amount: decimalText(amount, quantum), ResidualBearer: stepBearers[3+rnd.Intn(2)]}
		var weights []Weight
		if kind == Common {
			if rnd.Intn(2) == 0 && len(made.kept) > 0 {
				step.Key, step.Denominator = ProportionalToPrior, ByWeights
			}
		} else {
			for _, target := range targets {
				if rnd.Intn(3) > 0 {
					weights = append(weights, Weight{Target: target, Bearer: bearers[target], Weight: weightText()})
				}
			}
			if len(weights) == 0 {
				weights = append(weights, Weight{Target: "a", Bearer: bearers["a"], Weight: weightText()})
			}
			sum := new(big.Rat)
			for _, weight := range weights {
				if weight.Weight != "" {
					sum.Add(sum, ratOf(weight.Weight))
				}
			}
			switch rnd.Intn(3) {
			case 0:
				step.Denominator = ByWeights
				if rnd.Intn(10) == 0 {
					for index := range weights {
						weights[index].Weight = "0"
					}
				}
			case 1:
				step.Denominator = ByCapacity
				capacity := new(big.Rat).Add(sum, big.NewRat(int64(rnd.Intn(6)), 1))
				if rnd.Intn(8) == 0 {
					capacity.Sub(sum, big.NewRat(1, 10))
				}
				if capacity.Sign() <= 0 {
					capacity = big.NewRat(1, 1)
				}
				step.Capacity = capacity.FloatString(1)
			default:
				step.Denominator = ByAmount
				if rnd.Intn(6) > 0 && units > 0 {
					weights = proportionalWeights(rnd, weights, amount)
				}
			}
		}
		total.Add(total, amount)
		steps = append(steps, step)
		if units > 0 {
			kept := step
			if kind == Common && kept.Key == "" {
				kept.Key = ToResidual
			}
			made.kept = append(made.kept, mStep{spec: kept, amount: amount, weights: weights})
		}
	}
	if len(made.kept) == 0 {
		if len(steps) == 0 || steps[len(steps)-1].Kind != Common {
			steps = append(steps, Step{Kind: Common, ResidualBearer: MSP})
		}
		last := &steps[len(steps)-1]
		last.Amount, last.Key, last.Denominator = decimalText(quantum, quantum), "", ""
		made.kept = append(made.kept, mStep{spec: Step{Kind: Common, Amount: last.Amount, ResidualBearer: last.ResidualBearer, Key: ToResidual}, amount: quantum})
		total.Add(total, quantum)
	}
	made.spec = stepped(decimalText(total, quantum), steps...)
	made.spec.Quantum = text
	return made
}

func proportionalWeights(rnd *rand.Rand, weights []Weight, amount *big.Rat) []Weight {
	out := append([]Weight(nil), weights...)
	left := new(big.Rat).Set(amount)
	for index := range out {
		if index == len(out)-1 {
			out[index].Weight = decimalText(left, big.NewRat(1, 10000))
			break
		}
		part := new(big.Rat).Mul(left, big.NewRat(int64(rnd.Intn(5)), 8))
		part = floorTo(part, big.NewRat(1, 10000))
		out[index].Weight = decimalText(part, big.NewRat(1, 10000))
		left.Sub(left, part)
	}
	return out
}

func (c stepCase) bearerOf(kind StepKind) (Bearer, bool) {
	for _, step := range c.kept {
		if step.spec.Kind == kind {
			return step.spec.ResidualBearer, true
		}
	}
	return "", false
}

func floorTo(value, quantum *big.Rat) *big.Rat {
	units := new(big.Int).Quo(new(big.Int).Mul(value.Num(), quantum.Denom()), new(big.Int).Mul(value.Denom(), quantum.Num()))
	return new(big.Rat).Mul(new(big.Rat).SetInt(units), quantum)
}

func decimalText(value, quantum *big.Rat) string {
	places := 0
	for scale := new(big.Rat).Set(quantum); !scale.IsInt(); scale.Mul(scale, big.NewRat(10, 1)) {
		places++
	}
	return value.FloatString(places)
}

func modelSteps(c stepCase, settled map[StepKind]Bearer) (string, StepKind, []mShare) {
	var out []mShare
	prior := map[string]*big.Rat{}
	for _, step := range c.kept {
		kind := step.spec.Kind
		residualTarget := residualOf(kind)
		if kind == Common && step.spec.Key == ToResidual {
			out = append(out, mShare{step: kind, target: residualTarget, bearer: step.spec.ResidualBearer, weight: "0", amount: step.amount, exact: step.amount, residual: true})
			continue
		}
		weights := step.weights
		if kind == Common {
			weights = nil
			for target, sum := range prior {
				weights = append(weights, Weight{Target: target, Bearer: Organization, Weight: sum.RatString()})
			}
		}
		if bearer, found := settled[kind]; found {
			var shares []mShare
			for _, weight := range weights {
				shares = append(shares, mShare{step: kind, target: weight.Target, bearer: weight.Bearer, weight: weight.Weight, amount: new(big.Rat), exact: new(big.Rat)})
				if weight.Bearer == Organization && prior[weight.Target] == nil {
					prior[weight.Target] = new(big.Rat)
				}
			}
			shares = append(shares, mShare{step: kind, target: residualTarget, bearer: bearer, amount: step.amount, exact: step.amount, residual: true})
			sort.Slice(shares, func(a, b int) bool { return shares[a].target < shares[b].target })
			out = append(out, shares...)
			continue
		}
		sum := new(big.Rat)
		for _, weight := range weights {
			if weight.Weight == "" {
				return WeightNotKnown, kind, nil
			}
			sum.Add(sum, ratOf(weight.Weight))
		}
		denominator := sum
		switch step.spec.Denominator {
		case ByCapacity:
			denominator = ratOf(step.spec.Capacity)
		case ByAmount:
			denominator = step.amount
		}
		switch {
		case denominator.Sign() == 0:
			return ZeroDenominator, kind, nil
		case step.spec.Denominator == ByCapacity && sum.Cmp(denominator) > 0:
			return OverCapacity, kind, nil
		case step.spec.Denominator == ByAmount && sum.Cmp(denominator) != 0:
			return AttributionMismatch, kind, nil
		}
		left := new(big.Rat).Set(step.amount)
		var shares []mShare
		for _, weight := range weights {
			exact := new(big.Rat).Quo(new(big.Rat).Mul(step.amount, ratOf(weight.Weight)), denominator)
			share := floorTo(exact, c.quantum)
			left.Sub(left, share)
			shares = append(shares, mShare{step: kind, target: weight.Target, bearer: weight.Bearer, weight: weight.Weight, amount: share, exact: exact})
			if weight.Bearer == Organization {
				before := prior[weight.Target]
				if before == nil {
					before = new(big.Rat)
				}
				prior[weight.Target] = new(big.Rat).Add(before, share)
			}
		}
		unused := new(big.Rat).Sub(denominator, sum)
		shares = append(shares, mShare{step: kind, target: residualTarget, bearer: step.spec.ResidualBearer, amount: left, exact: new(big.Rat).Quo(new(big.Rat).Mul(step.amount, unused), denominator), residual: true})
		sort.Slice(shares, func(a, b int) bool { return shares[a].target < shares[b].target })
		out = append(out, shares...)
	}
	return "", "", out
}

func cut(rnd *rand.Rand, weights []Weight, pieces int) [][]Weight {
	shuffled := append([]Weight(nil), weights...)
	rnd.Shuffle(len(shuffled), func(a, b int) { shuffled[a], shuffled[b] = shuffled[b], shuffled[a] })
	if pieces > len(shuffled) {
		pieces = len(shuffled)
	}
	out := make([][]Weight, pieces)
	for index, weight := range shuffled {
		out[index%pieces] = append(out[index%pieces], weight)
	}
	return out
}

func stageCase(t *testing.T, r *Registry, c stepCase, id string, rnd *rand.Rand) {
	t.Helper()
	var declared []StepChunks
	cuts := map[StepKind][][]Weight{}
	for _, step := range c.kept {
		if step.spec.Kind == Common {
			declared = append(declared, StepChunks{Common, 0})
			continue
		}
		cuts[step.spec.Kind] = cut(rnd, step.weights, 1+rnd.Intn(3))
		declared = append(declared, StepChunks{step.spec.Kind, len(cuts[step.spec.Kind])})
	}
	if _, err := r.StartRun("ws1", "shared-1", 1, RunSpec{ID: id, Purpose: Simulation, Steps: declared}, "starter"); err != nil {
		t.Fatalf("%s: %v %+v", id, err, declared)
	}
	type piece struct {
		kind     StepKind
		position int
		weights  []Weight
	}
	var pieces []piece
	for kind, parts := range cuts {
		for index, part := range parts {
			pieces = append(pieces, piece{kind, index + 1, part})
		}
	}
	sort.Slice(pieces, func(a, b int) bool {
		return pieces[a].kind.rank() < pieces[b].kind.rank() || pieces[a].kind == pieces[b].kind && pieces[a].position < pieces[b].position
	})
	rnd.Shuffle(len(pieces), func(a, b int) { pieces[a], pieces[b] = pieces[b], pieces[a] })
	for _, part := range pieces {
		if _, err := r.StageStep("ws1", "shared-1", 1, id, part.kind, part.position, part.weights, "starter"); err != nil {
			t.Fatalf("%s %s/%d: %v", id, part.kind, part.position, err)
		}
	}
}

func TestRandomStepVersionsAgainstABigRatModel(t *testing.T) {
	reached := map[string]int{}
	limits := Limits{Pools: 1, Versions: 1, Runs: 3, Chunks: 3, ChunkWeights: 5, Targets: 30, Page: 3, MaxPeriod: 40 * day, Intermediate: 40}
	for seed := int64(1); seed <= 300; seed++ {
		rnd := rand.New(rand.NewSource(seed))
		for round := 0; round < 6; round++ {
			c := randomStepCase(rnd)
			r, err := NewRegistry(limits, profileOf(t, 12, 4, 40), func() time.Time { return start })
			if err != nil {
				t.Fatal(err)
			}
			if err := r.OpenPool(c.spec, "opener"); err != nil {
				t.Fatalf("seed %d: %v %+v", seed, err, c.spec)
			}
			where := fmt.Sprintf("seed %d round %d", seed, round)
			stageCase(t, r, c, "first", rnd)
			state, err := r.Seal("ws1", "shared-1", 1, "first", "starter")
			settled := map[StepKind]Bearer{}
			var hold string
			var holdStep StepKind
			var want []mShare
			for {
				hold, holdStep, want = modelSteps(c, settled)
				view, _ := r.Run("ws1", "shared-1", 1, "first")
				if hold != "" && (err != nil || state != Held || view.Hold != hold || view.HoldStep != holdStep) {
					t.Fatalf("%s: model holds %s in %s, got %s %v %+v", where, hold, holdStep, state, err, view)
				}
				if hold != ZeroDenominator || rnd.Intn(4) == 0 {
					break
				}
				spec, _ := c.bearerOf(holdStep)
				settlement := Settlement{Step: holdStep, Bearer: spec, Reference: "decision-1"}
				if rnd.Intn(3) == 0 {
					settlement.Bearer, settlement.Deviation = map[Bearer]Bearer{MSP: Unattributed, Unattributed: MSP}[spec], true
				}
				if _, err := r.ProposeSettle("ws1", "shared-1", 1, "first", settlement, "proposer"); err != nil {
					t.Fatalf("%s: %+v %v", where, settlement, err)
				}
				state, err = r.ApproveSettle("ws1", "shared-1", 1, "first", "checker")
				settled[holdStep] = settlement.Bearer
				reached["settled/"+string(holdStep)]++
				if settlement.Deviation {
					reached["settled/deviation"]++
				}
			}
			if hold != "" {
				reached["hold/"+hold]++
				reached["hold/step/"+string(holdStep)]++
				continue
			}
			if err != nil || state != Sealed {
				t.Fatalf("%s: %s %v", where, state, err)
			}
			if _, err := r.Publish("ws1", "shared-1", 1, "first", shown); err != nil {
				t.Fatal(err)
			}
			checkStepShares(t, r, c, want, where, reached)
			stageCase(t, r, c, "second", rnd)
			state, _ = r.Seal("ws1", "shared-1", 1, "second", "starter")
			for state == Held {
				view, _ := r.Run("ws1", "shared-1", 1, "second")
				bearer, found := settled[view.HoldStep]
				spec, _ := c.bearerOf(view.HoldStep)
				if !found || view.Hold != ZeroDenominator {
					t.Fatalf("%s: the second cut holds otherwise: %+v", where, view)
				}
				if _, err := r.ProposeSettle("ws1", "shared-1", 1, "second", Settlement{Step: view.HoldStep, Bearer: bearer, Reference: "decision-1", Deviation: bearer != spec}, "proposer"); err != nil {
					t.Fatal(err)
				}
				state, _ = r.ApproveSettle("ws1", "shared-1", 1, "second", "checker")
			}
			r.Publish("ws1", "shared-1", 1, "second", shown)
			first, _ := r.Run("ws1", "shared-1", 1, "first")
			second, _ := r.Run("ws1", "shared-1", 1, "second")
			if first.Digest == "" || first.Digest != second.Digest {
				t.Fatalf("%s: P5 the digest changed under shuffling and re-cutting: %s %s", where, first.Digest, second.Digest)
			}
			reached["p5"]++
		}
	}
	least := map[string]int{"sealed": 800, "p5": 800, "p3/leftover": 3000, "p9": 200, "prior": 180, "i5/bound": 300, "hold/" + WeightNotKnown: 200, "hold/" + ZeroDenominator: 30, "hold/" + OverCapacity: 100, "hold/" + AttributionMismatch: 120, "hold/step/" + string(Common): 5, "settled/deviation": 30, "settled/" + string(Common): 10}
	for _, kind := range stepOrder {
		least["step/"+string(kind)] = 400
		if kind != Common {
			least["settled/"+string(kind)] = 15
		}
	}
	for key, floor := range least {
		if reached[key] < floor {
			t.Errorf("%s reached %d times, want at least %d", key, reached[key], floor)
		}
	}
	if t.Failed() {
		t.Logf("%v", reached)
	}
}

func checkStepShares(t *testing.T, r *Registry, c stepCase, want []mShare, where string, reached map[string]int) {
	t.Helper()
	held := r.lookup("ws1", "shared-1", 1, "first")
	if len(held.shares) != len(want) {
		t.Fatalf("%s: %d shares, model %d: %s", where, len(held.shares), len(want), shareText(held.shares))
	}
	reached["sealed"]++
	stepSums := map[StepKind]*big.Rat{}
	totals := map[string]*big.Rat{}
	classes := map[Bearer]*big.Rat{}
	organisations := map[StepKind]int{}
	residuals := map[StepKind]mShare{}
	whole := new(big.Rat)
	for index, share := range held.shares {
		model := want[index]
		amount := ratOf(share.Amount)
		if share.Step != model.step || share.Target != model.target || share.Bearer != model.bearer || share.Residual != model.residual || amount.Cmp(model.amount) != 0 {
			t.Fatalf("%s: share %d is %+v, model %+v %s", where, index, share, model, model.amount.RatString())
		}
		if amount.Sign() < 0 || !new(big.Rat).Quo(amount, c.quantum).IsInt() {
			t.Fatalf("%s: I3 %+v", where, share)
		}
		if stepSums[share.Step] == nil {
			stepSums[share.Step] = new(big.Rat)
		}
		stepSums[share.Step].Add(stepSums[share.Step], amount)
		if totals[share.Target] == nil {
			totals[share.Target] = new(big.Rat)
		}
		totals[share.Target].Add(totals[share.Target], amount)
		if classes[share.Bearer] == nil {
			classes[share.Bearer] = new(big.Rat)
		}
		classes[share.Bearer].Add(classes[share.Bearer], amount)
		whole.Add(whole, amount)
		if share.Residual {
			residuals[share.Step] = mShare{amount: amount, exact: model.exact}
			continue
		}
		if share.Bearer == Organization {
			organisations[share.Step]++
		}
		gap := new(big.Rat).Sub(model.exact, amount)
		if gap.Sign() < 0 || gap.Cmp(c.quantum) >= 0 {
			t.Fatalf("%s: I4 and P3 %+v exact %s", where, share, model.exact.RatString())
		}
		if gap.Sign() > 0 {
			reached["p3/leftover"]++
		}
	}
	if whole.Cmp(ratOf(c.spec.Amount)) != 0 {
		t.Fatalf("%s: I1 %s", where, whole.RatString())
	}
	for _, step := range c.kept {
		kind := step.spec.Kind
		reached["step/"+string(kind)]++
		if stepSums[kind] == nil || stepSums[kind].Cmp(step.amount) != 0 {
			t.Fatalf("%s: I2 for %s", where, kind)
		}
		kept, found := residuals[kind]
		if !found {
			t.Fatalf("%s: %s has no residual", where, kind)
		}
		over := new(big.Rat).Sub(kept.amount, kept.exact)
		bound := new(big.Rat).Mul(big.NewRat(int64(len(nonResidual(held.shares, kind))), 1), c.quantum)
		if over.Sign() < 0 || (over.Sign() > 0 || bound.Sign() > 0) && over.Cmp(bound) >= 0 {
			t.Fatalf("%s: I5 for %s: %s over %s, bound %s", where, kind, kept.amount.RatString(), kept.exact.RatString(), bound.RatString())
		}
		if bound.Sign() > 0 && new(big.Rat).Add(over, c.quantum).Cmp(bound) == 0 {
			reached["i5/bound"]++
		}
		if kind == Common && step.spec.Key == ToResidual {
			if organisations[Common] != 0 || len(nonResidual(held.shares, Common)) != 0 || kept.amount.Cmp(step.amount) != 0 {
				t.Fatalf("%s: P9 %s", where, shareText(held.shares))
			}
			reached["p9"]++
		}
		if kind == Common && step.spec.Key == ProportionalToPrior {
			reached["prior"]++
		}
	}
	if len(held.totals) != len(totals) {
		t.Fatalf("%s: I7 %+v", where, held.totals)
	}
	for _, total := range held.totals {
		if ratOf(total.Amount).Cmp(totals[total.Target]) != 0 {
			t.Fatalf("%s: I7 %+v", where, total)
		}
	}
	for class, sum := range classes {
		if ratOf(held.byBearer[class]).Cmp(sum) != 0 {
			t.Fatalf("%s: I6 %s", where, class)
		}
	}
	if len(classes) != len(held.byBearer) {
		t.Fatalf("%s: I6 %v", where, held.byBearer)
	}
	var lines []string
	for _, share := range held.shares {
		lines = append(lines, share.Key())
	}
	if !sort.StringsAreSorted(lines) {
		t.Fatalf("%s: shares are not in key order: %s", where, strings.Join(lines, " "))
	}
}

func nonResidual(shares []Share, kind StepKind) []Share {
	var out []Share
	for _, share := range shares {
		if share.Step == kind && !share.Residual {
			out = append(out, share)
		}
	}
	return out
}
