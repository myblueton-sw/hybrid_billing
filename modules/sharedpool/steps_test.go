package sharedpool

import (
	"errors"
	"fmt"
	"math/big"
	"strings"
	"testing"
)

func stepped(amount string, steps ...Step) Spec {
	spec := capped(1, 10, amount, "")
	spec.Denominator, spec.ResidualBearer, spec.Steps = "", "", steps
	return spec
}

func weighed(kind StepKind, amount string) Step {
	return Step{Kind: kind, Amount: amount, Denominator: ByWeights, ResidualBearer: MSP}
}

func (h *harness) stepRun(version int, id string, steps ...StepChunks) {
	h.t.Helper()
	if state, err := h.r.StartRun("ws1", "shared-1", version, RunSpec{ID: id, Purpose: Simulation, Steps: steps}, "starter"); err != nil || state != Staging {
		h.t.Fatalf("run %s: %v %v", id, state, err)
	}
}

func (h *harness) stageStep(version int, id string, kind StepKind, position int, weights ...Weight) {
	h.t.Helper()
	if state, err := h.r.StageStep("ws1", "shared-1", version, id, kind, position, weights, "starter"); err != nil || state != Staging {
		h.t.Fatalf("chunk %s/%d of %s: %v %v", kind, position, id, state, err)
	}
}

func (h *harness) totals(version int, id string) string {
	h.t.Helper()
	var parts []string
	after := ""
	for {
		page, err := h.r.Totals("ws1", "shared-1", version, id, after, h.r.limits.Page)
		if err != nil {
			h.t.Fatal(err)
		}
		for _, total := range page.Items {
			parts = append(parts, fmt.Sprintf("%s=%s(%s)", total.Target, total.Amount, total.Bearer))
		}
		if !page.More {
			return strings.Join(parts, " ")
		}
		after = page.Items[len(page.Items)-1].Target
	}
}

func TestStepsAreOpenedInTheFixedOrderAndAddUp(t *testing.T) {
	h := newHarness(t, nil)
	common := Step{Kind: Common, Amount: "100", ResidualBearer: MSP}
	for name, c := range map[string]struct {
		spec Spec
		want error
	}{
		"out of order":                    {stepped("300", weighed(Usage, "100"), weighed(Direct, "200")), ErrInvalid},
		"a kind repeated":                 {stepped("300", weighed(Direct, "100"), weighed(Direct, "200")), ErrInvalid},
		"an unknown kind":                 {stepped("300", weighed("other", "300")), ErrInvalid},
		"steps that do not add up":        {stepped("301", weighed(Direct, "100"), weighed(Usage, "200")), ErrStepsDoNotAddUp},
		"steps short of the amount":       {stepped("300", weighed(Direct, "100"), weighed(Usage, "199")), ErrStepsDoNotAddUp},
		"a negative step":                 {stepped("100", weighed(Direct, "200"), weighed(Usage, "-100")), ErrInvalid},
		"only zero steps":                 {stepped("0", weighed(Direct, "0")), ErrInvalid},
		"a step finer than the quantum":   {stepped("1", weighed(Direct, "0.5"), weighed(Usage, "0.5")), ErrInvalid},
		"a key outside common":            {stepped("100", Step{Kind: Direct, Amount: "100", Denominator: ByWeights, ResidualBearer: MSP, Key: ToResidual}), ErrInvalid},
		"common with a denominator":       {stepped("100", Step{Kind: Common, Amount: "100", Denominator: ByWeights, ResidualBearer: MSP}), ErrInvalid},
		"a prior key without weights":     {stepped("100", Step{Kind: Common, Amount: "100", ResidualBearer: MSP, Key: ProportionalToPrior}), ErrInvalid},
		"a prior key with nothing before": {stepped("100", weighed(Direct, "0"), Step{Kind: Common, Amount: "100", Denominator: ByWeights, ResidualBearer: MSP, Key: ProportionalToPrior}), ErrInvalid},
		"an unknown key":                  {stepped("100", Step{Kind: Common, Amount: "100", ResidualBearer: MSP, Key: "other"}), ErrInvalid},
		"an organisation residual":        {stepped("100", Step{Kind: Direct, Amount: "100", Denominator: ByWeights, ResidualBearer: Organization}), ErrInvalid},
		"a capacity without its mode":     {stepped("100", Step{Kind: Direct, Amount: "100", Denominator: ByWeights, Capacity: "5", ResidualBearer: MSP}), ErrInvalid},
		"a zero capacity":                 {stepped("100", Step{Kind: Direct, Amount: "100", Denominator: ByCapacity, Capacity: "0", ResidualBearer: MSP}), ErrInvalid},
		"a version basis beside steps":    {alter(stepped("100", common), func(s *Spec) { s.Denominator = ByWeights }), ErrInvalid},
		"a version bearer beside steps":   {alter(stepped("100", common), func(s *Spec) { s.ResidualBearer = MSP }), ErrInvalid},
		"seven steps":                     {stepped("700", weighed(Direct, "100"), weighed(Tag, "100"), weighed(Ratio, "100"), weighed(Usage, "100"), weighed(Reservation, "100"), common, common), ErrInvalid},
	} {
		before := h.r.dump()
		err := h.r.OpenPool(c.spec, "opener")
		wantErr(t, err, c.want, name)
		if errors.Is(err, ErrStepsDoNotAddUp) && (!errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "steps_do_not_add_up")) {
			t.Fatalf("%s: %v", name, err)
		}
		h.unchanged(before, name)
	}
	h.pool(stepped("600", weighed(Direct, "500"), weighed(Tag, "0"), weighed(Ratio, "0"), weighed(Usage, "0"), weighed(Reservation, "0"), common))
	spec, err := h.r.Pool("ws1", "shared-1", 1)
	if err != nil || len(spec.Steps) != 2 || spec.Steps[0].Kind != Direct || spec.Steps[1].Kind != Common || spec.Steps[1].Key != ToResidual {
		t.Fatalf("zero steps are omitted and the common key defaults to residual: %+v %v", spec.Steps, err)
	}
	if err := h.r.OpenPool(stepped("600", weighed(Direct, "500"), common), "opener"); err != nil {
		t.Fatalf("the omitted steps do not change the version print: %v", err)
	}
	wantErr(t, h.r.OpenPool(stepped("600", weighed(Direct, "400"), weighed(Usage, "100"), common), "opener"), ErrConflict, "other steps")
	wantErr(t, h.r.OpenPool(stepped("600", weighed(Tag, "500"), common), "opener"), ErrConflict, "another kind")
	wantErr(t, h.r.OpenPool(stepped("600", weighed(Direct, "500"), Step{Kind: Common, Amount: "100", Denominator: ByWeights, ResidualBearer: MSP, Key: ProportionalToPrior}), "opener"), ErrConflict, "another key")
	for name, c := range map[string]struct {
		spec RunSpec
		want error
	}{
		"a single count beside steps":     {RunSpec{ID: "r", Purpose: Simulation, Chunks: 1, Steps: []StepChunks{{Direct, 1}, {Common, 0}}}, ErrInvalid},
		"chunks for common":               {RunSpec{ID: "r", Purpose: Simulation, Steps: []StepChunks{{Direct, 1}, {Common, 1}}}, ErrInvalid},
		"no chunks for a step":            {RunSpec{ID: "r", Purpose: Simulation, Steps: []StepChunks{{Direct, 0}, {Common, 0}}}, ErrInvalid},
		"run steps out of order":          {RunSpec{ID: "r", Purpose: Simulation, Steps: []StepChunks{{Common, 0}, {Direct, 1}}}, ErrInvalid},
		"an omitted step declared":        {RunSpec{ID: "r", Purpose: Simulation, Steps: []StepChunks{{Direct, 1}, {Usage, 1}, {Common, 0}}}, ErrRejected},
		"an extra step declared":          {RunSpec{ID: "r", Purpose: Simulation, Steps: []StepChunks{{Direct, 1}, {Usage, 1}}}, ErrRejected},
		"a step missing":                  {RunSpec{ID: "r", Purpose: Simulation, Steps: []StepChunks{{Direct, 1}}}, ErrRejected},
		"a single basis for steps":        {RunSpec{ID: "r", Purpose: Simulation, Chunks: 1}, ErrRejected},
		"more chunks than the step limit": {RunSpec{ID: "r", Purpose: Simulation, Steps: []StepChunks{{Direct, 5}, {Common, 0}}}, ErrLimit},
	} {
		before := h.r.dump()
		wantErr(t, second(h.r.StartRun("ws1", "shared-1", 1, c.spec, "starter")), c.want, name)
		h.unchanged(before, name)
	}
	h.stepRun(1, "r", StepChunks{Direct, 2}, StepChunks{Common, 0})
	wantErr(t, second(h.r.StartRun("ws1", "shared-1", 1, RunSpec{ID: "r", Purpose: Simulation, Steps: []StepChunks{{Direct, 1}, {Common, 0}}}, "starter")), ErrConflict, "a different shape")
	wantErr(t, second(h.r.StageStep("ws1", "shared-1", 1, "r", Common, 1, []Weight{w("a", Organization, "1")}, "starter")), ErrInvalid, "a chunk for common")
	wantErr(t, second(h.r.StageStep("ws1", "shared-1", 1, "r", Usage, 1, []Weight{w("a", Organization, "1")}, "starter")), ErrRejected, "a chunk for an omitted step")
	wantErr(t, second(h.r.StageChunk("ws1", "shared-1", 1, "r", 1, []Weight{w("a", Organization, "1")}, "starter")), ErrRejected, "a single-basis chunk")
	h.stageStep(1, "r", Direct, 1, w("a", Organization, "1"))
	wantErr(t, second(h.r.StageStep("ws1", "shared-1", 1, "r", Direct, 2, []Weight{w("a", Organization, "1")}, "starter")), ErrRejected, "a target twice in one step")
	wantErr(t, second(h.r.Seal("ws1", "shared-1", 1, "r", "starter")), ErrRejected, "a declared chunk missing")
}

func TestStepsAreSealedInOrderWithAResidualEach(t *testing.T) {
	h := newHarness(t, nil)
	h.pool(stepped("1000", weighed(Direct, "600"), Step{Kind: Usage, Amount: "300", Denominator: ByCapacity, Capacity: "7", ResidualBearer: Unattributed}, Step{Kind: Common, Amount: "100", ResidualBearer: MSP}))
	h.stepRun(1, "r", StepChunks{Direct, 2}, StepChunks{Usage, 1}, StepChunks{Common, 0})
	h.stageStep(1, "r", Usage, 1, w("a", Organization, "3"), w("b", Organization, "3"))
	h.stageStep(1, "r", Direct, 2, w("b", Organization, "2"))
	h.stageStep(1, "r", Direct, 1, w("a", Organization, "1"))
	if state := h.seal(1, "r"); state != Sealed {
		t.Fatal(state)
	}
	h.publish(1, "r")
	view := h.view(1, "r")
	want := "direct/:residual:direct=0(msp/0/residual) direct/a=200(organization/1) direct/b=400(organization/2) usage/:residual:usage=44(unattributed/1/residual) usage/a=128(organization/3) usage/b=128(organization/3) common/:residual:common=100(msp/0/residual)"
	if got := h.shares(1, "r"); got != want {
		t.Fatalf("each step is allocated alone and keeps its own residual:\n%s\n%s", got, want)
	}
	if got := h.totals(1, "r"); got != ":residual:common=100(msp) :residual:direct=0(msp) :residual:usage=44(unattributed) a=328(organization) b=528(organization)" {
		t.Fatalf("I7: %s", got)
	}
	if got := sums(view); got != "published amount=1000 denominator= residual=144(per_step) msp=100 organization=856 unattributed=44" {
		t.Fatalf("I6: %s", got)
	}
	if len(view.Steps) != 3 || view.Steps[1] != (StepView{Kind: Usage, Amount: "300", Declared: 1, Staged: 1, WeightSum: "6", Denominator: "7", Residual: "44", ResidualReason: BelowCapacity}) || view.Steps[2].ResidualReason != CommonCost || view.Steps[0].ResidualReason != Rounding || view.Declared != 3 || view.Staged != 3 || view.Targets != 4 {
		t.Fatalf("%+v", view)
	}
	if len(view.Digest) != 64 {
		t.Fatalf("digest %q", view.Digest)
	}
	single, alone := sealedAlone(t, capped(1, 10, "2", ""), w("a", Organization, "1"), w("b", Organization, "1"), w("c", Organization, "1"))
	if len(alone.Digest) != 64 || alone.Digest != single.r.digest(single.r.lookup("ws1", "shared-1", 1, "r")) {
		t.Fatalf("a single-basis run has a digest too: %+v", alone)
	}
	h.stepRun(1, "again", StepChunks{Direct, 1}, StepChunks{Usage, 2}, StepChunks{Common, 0})
	h.stageStep(1, "again", Usage, 2, w("a", Organization, "3"))
	wantErr(t, second(h.r.StageStep("ws1", "shared-1", 1, "again", Direct, 1, []Weight{w("a", MSP, "1")}, "starter")), ErrRejected, "a bearer that changes across steps")
	h.stageStep(1, "again", Direct, 1, w("b", Organization, "2"), w("a", Organization, "1"))
	h.stageStep(1, "again", Usage, 1, w("b", Organization, "3"))
	h.seal(1, "again")
	h.publish(1, "again")
	if again := h.view(1, "again"); again.Digest != view.Digest {
		t.Fatalf("P5: re-cut and reordered chunks keep the digest: %s %s", again.Digest, view.Digest)
	}
	h.stepRun(1, "other", StepChunks{Direct, 1}, StepChunks{Usage, 1}, StepChunks{Common, 0})
	h.stageStep(1, "other", Direct, 1, w("b", Organization, "2"), w("a", Organization, "1"))
	h.stageStep(1, "other", Usage, 1, w("b", Organization, "3"), w("a", Organization, "2"))
	h.seal(1, "other")
	h.publish(1, "other")
	if other := h.view(1, "other"); other.Digest == view.Digest {
		t.Fatal("other weights give another digest")
	}
	held := h.r.lookup("ws1", "shared-1", 1, "r")
	label := held.home.algorithm
	held.home.algorithm = "other"
	relabelled := h.r.digest(held)
	held.home.algorithm = label
	residual := held.shares[0]
	held.shares[0].Amount = "1"
	moved := h.r.digest(held)
	held.shares[0] = residual
	if relabelled == view.Digest || moved == view.Digest || h.r.digest(held) != view.Digest {
		t.Fatal("the digest covers the algorithm label and the residual share")
	}
}

func TestTheCommonKey(t *testing.T) {
	h := newHarness(t, nil)
	h.pool(stepped("700", weighed(Direct, "600"), Step{Kind: Common, Amount: "100", ResidualBearer: MSP}))
	h.stepRun(1, "r", StepChunks{Direct, 1}, StepChunks{Common, 0})
	h.stageStep(1, "r", Direct, 1, w("a", Organization, "1"), w("b", Organization, "2"), w("m", MSP, "0"))
	h.seal(1, "r")
	h.publish(1, "r")
	if got := h.shares(1, "r"); got != "direct/:residual:direct=0(msp/0/residual) direct/a=200(organization/1) direct/b=400(organization/2) direct/m=0(msp/0) common/:residual:common=100(msp/0/residual)" {
		t.Fatalf("P9: under the residual key no organisation receives any common amount: %s", got)
	}
	if got := h.totals(1, "r"); got != ":residual:common=100(msp) :residual:direct=0(msp) a=200(organization) b=400(organization) m=0(msp)" {
		t.Fatal(got)
	}
	h.pool(alter(stepped("700", weighed(Direct, "600"), Step{Kind: Common, Amount: "100", Denominator: ByWeights, ResidualBearer: MSP, Key: ProportionalToPrior}), func(s *Spec) { s.Version = 2 }))
	h.stepRun(2, "r", StepChunks{Direct, 1}, StepChunks{Common, 0})
	h.stageStep(2, "r", Direct, 1, w("a", Organization, "1"), w("b", Organization, "2"), w("m", MSP, "3"))
	h.seal(2, "r")
	h.publish(2, "r")
	if got := h.shares(2, "r"); got != "direct/:residual:direct=0(msp/0/residual) direct/a=100(organization/1) direct/b=200(organization/2) direct/m=300(msp/3) common/:residual:common=1(msp/0/residual) common/a=33(organization/100) common/b=66(organization/200)" {
		t.Fatalf("the prior key weighs organisations by their earlier shares only: %s", got)
	}
	h.pool(alter(stepped("700", weighed(Direct, "600"), Step{Kind: Common, Amount: "100", Denominator: ByWeights, ResidualBearer: MSP, Key: ProportionalToPrior}), func(s *Spec) { s.Version = 3 }))
	h.stepRun(3, "r", StepChunks{Direct, 1}, StepChunks{Common, 0})
	h.stageStep(3, "r", Direct, 1, w("m", MSP, "3"))
	if state := h.seal(3, "r"); state != Held {
		t.Fatal(state)
	}
	if view := h.view(3, "r"); view.Hold != ZeroDenominator || view.HoldStep != Common || view.WeightSum != "0" {
		t.Fatalf("no earlier organisation share holds the common step: %+v", view)
	}
	if state, err := h.settled(3, "r", Settlement{Step: Common, Reference: "d", Bearer: MSP}); err != nil || state != Sealed {
		t.Fatalf("a zero denominator in common is settled to its own residual bearer: %s %v", state, err)
	}
}

func TestAHoldInOneStepHoldsTheRunAndNamesTheStep(t *testing.T) {
	steps := []Step{weighed(Direct, "100"), weighed(Tag, "100"), {Kind: Usage, Amount: "100", Denominator: ByCapacity, Capacity: "5", ResidualBearer: MSP}, {Kind: Reservation, Amount: "100", Denominator: ByAmount, ResidualBearer: MSP}}
	for name, c := range map[string]struct {
		weights map[StepKind][]Weight
		hold    string
		step    StepKind
		sum     string
	}{
		"over capacity":                        {map[StepKind][]Weight{Usage: {w("a", Organization, "6")}}, OverCapacity, Usage, "6"},
		"a mismatch":                           {map[StepKind][]Weight{Reservation: {w("a", Organization, "99")}}, AttributionMismatch, Reservation, "99"},
		"an unknown weight before a mismatch":  {map[StepKind][]Weight{Reservation: {w("a", Organization, "")}}, WeightNotKnown, Reservation, ""},
		"an earlier step judged first":         {map[StepKind][]Weight{Tag: {w("a", Organization, "0")}, Usage: {w("a", Organization, "")}}, ZeroDenominator, Tag, "0"},
		"an unknown weight in an earlier step": {map[StepKind][]Weight{Direct: {w("a", Organization, "")}, Tag: {w("a", Organization, "0")}}, WeightNotKnown, Direct, ""},
	} {
		h := newHarness(t, nil)
		h.pool(stepped("400", steps...))
		wantErr(t, second(h.r.StartRun("ws1", "shared-1", 1, RunSpec{ID: "r", Purpose: Simulation, Steps: []StepChunks{{Direct, 1}, {Tag, 1}, {Usage, 1}, {Reservation, 1}, {Common, 0}}}, "starter")), ErrRejected, "a step beyond the version")
		h.stepRun(1, "r", StepChunks{Direct, 1}, StepChunks{Tag, 1}, StepChunks{Usage, 1}, StepChunks{Reservation, 1})
		base := map[StepKind][]Weight{Direct: {w("a", Organization, "1")}, Tag: {w("a", Organization, "1")}, Usage: {w("a", Organization, "5")}, Reservation: {w("a", Organization, "100")}}
		for kind, weights := range c.weights {
			base[kind] = weights
		}
		for kind, weights := range base {
			h.stageStep(1, "r", kind, 1, weights...)
		}
		if state := h.seal(1, "r"); state != Held {
			t.Fatalf("%s: %s", name, state)
		}
		view := h.view(1, "r")
		if view.Hold != c.hold || view.HoldStep != c.step || view.WeightSum != c.sum || view.Residual != "" || view.Digest != "" {
			t.Fatalf("%s: %+v", name, view)
		}
		wantErr(t, second(h.r.Shares("ws1", "shared-1", 1, "r", "", 4)), ErrRejected, name)
		wantErr(t, second(h.r.Totals("ws1", "shared-1", 1, "r", "", 4)), ErrRejected, name)
	}
}

func TestTheResidualBoundOfEveryStepKind(t *testing.T) {
	prior := Step{Kind: Common, Amount: "2", Denominator: ByWeights, ResidualBearer: MSP, Key: ProportionalToPrior}
	for _, kind := range []StepKind{Direct, Tag, Ratio, Usage, Reservation, Common} {
		h := newHarness(t, nil)
		three := []Weight{w("a", Organization, "1"), w("b", Organization, "1"), w("c", Organization, "1")}
		var steps []Step
		var declared []StepChunks
		switch kind {
		case Common:
			steps = []Step{weighed(Direct, "3"), prior}
			declared = []StepChunks{{Direct, 1}, {Common, 0}}
		case Reservation:
			steps = []Step{{Kind: kind, Amount: "2", Denominator: ByAmount, ResidualBearer: MSP}}
			declared = []StepChunks{{kind, 1}}
			three = []Weight{w("a", Organization, "0.6667"), w("b", Organization, "0.6667"), w("c", Organization, "0.6666")}
		default:
			steps = []Step{weighed(kind, "2")}
			declared = []StepChunks{{kind, 1}}
		}
		amount := "2"
		if kind == Common {
			amount = "5"
		}
		h.pool(stepped(amount, steps...))
		h.stepRun(1, "r", declared...)
		h.stageStep(1, "r", steps[0].Kind, 1, three...)
		if state := h.seal(1, "r"); state != Sealed {
			t.Fatalf("%s: %s", kind, state)
		}
		h.publish(1, "r")
		held := h.r.lookup("ws1", "shared-1", 1, "r")
		var residual *big.Rat
		organisations := 0
		for _, share := range held.shares {
			if share.Step != kind {
				continue
			}
			if share.Residual {
				residual = ratOf(share.Amount)
			} else if share.Bearer == Organization {
				organisations++
			}
		}
		over := new(big.Rat).Sub(residual, new(big.Rat))
		if organisations != 3 || residual.Cmp(big.NewRat(2, 1)) != 0 || over.Sign() < 0 || over.Cmp(big.NewRat(3, 1)) >= 0 {
			t.Fatalf("I5 for %s: the residual %s takes n-1 units, within n quanta of its exact part, and no organisation receives a unit: %s", kind, residual.RatString(), h.shares(1, "r"))
		}
	}
	h := newHarness(t, nil)
	h.pool(stepped("5", Step{Kind: Common, Amount: "5", ResidualBearer: Unattributed}))
	h.stepRun(1, "r", StepChunks{Common, 0})
	h.seal(1, "r")
	h.publish(1, "r")
	if got := h.shares(1, "r"); got != "common/:residual:common=5(unattributed/0/residual)" {
		t.Fatalf("I5 for common under the residual key: no organisation target, so the residual is exactly the step amount: %s", got)
	}
}

func TestSharesPageAcrossStepsOneAtATime(t *testing.T) {
	h := newHarness(t, nil)
	h.pool(stepped("1000", weighed(Direct, "600"), Step{Kind: Usage, Amount: "300", Denominator: ByCapacity, Capacity: "7", ResidualBearer: Unattributed}, Step{Kind: Common, Amount: "100", Denominator: ByWeights, ResidualBearer: MSP, Key: ProportionalToPrior}))
	h.stepRun(1, "r", StepChunks{Direct, 1}, StepChunks{Usage, 1}, StepChunks{Common, 0})
	h.stageStep(1, "r", Direct, 1, w("a", Organization, "1"), w("b", Organization, "2"))
	h.stageStep(1, "r", Usage, 1, w("a", Organization, "3"), w("b", Organization, "3"))
	h.seal(1, "r")
	h.publish(1, "r")
	stored := h.r.lookup("ws1", "shared-1", 1, "r").shares
	var paged []Share
	after := ""
	for range len(stored) + 2 {
		page, err := h.r.Shares("ws1", "shared-1", 1, "r", after, 1)
		if err != nil || len(page.Items) > 1 {
			t.Fatalf("%+v %v", page, err)
		}
		paged = append(paged, page.Items...)
		if !page.More {
			break
		}
		after = page.Items[0].Key()
	}
	if shareText(paged) != shareText(stored) || len(paged) != len(stored) || len(stored) != 9 {
		t.Fatalf("pages of one cross every step and residual row without a skip or a repeat:\n%s\n%s", shareText(paged), shareText(stored))
	}
	for index, share := range stored {
		if paged[index] != share {
			t.Fatalf("row %d: %+v, stored %+v", index, paged[index], share)
		}
	}
	if stored[3].Target != ":residual:usage" || stored[2].Step != Direct || stored[6].Target != ":residual:common" {
		t.Fatalf("the pages cross a step boundary and residual rows: %s", shareText(stored))
	}
}
