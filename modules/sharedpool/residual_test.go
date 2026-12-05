package sharedpool

import (
	"math/big"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/allocation"
)

func sealedAlone(t *testing.T, spec Spec, weights ...Weight) (*harness, RunView) {
	t.Helper()
	h := newHarness(t, nil)
	h.pool(spec)
	h.run(spec.Version, "r", Simulation, 1)
	h.stage(spec.Version, "r", 1, weights...)
	if state := h.seal(spec.Version, "r"); state == Sealed {
		h.publish(spec.Version, "r")
	}
	return h, h.view(spec.Version, "r")
}

func byAmount(amount string) Spec {
	spec := capped(1, 10, amount, "")
	spec.Denominator = ByAmount
	return spec
}

func TestTheFloorAndResidualRuleWorkedByHand(t *testing.T) {
	h, view := sealedAlone(t, capped(1, 10, "1000", "7"), w("a", Organization, "3"), w("b", Organization, "3"))
	if got := h.shares(1, "r"); got != ":residual=144(msp/1/residual) a=428(organization/3) b=428(organization/3)" || view.Residual != "144" || view.ResidualReason != BelowCapacity || view.Denominator != "7" || view.Algorithm != allocation.ResidualAlgorithm {
		t.Fatalf("1,000 over 3 and 3 of a capacity of 7: 428.57 each, 142.86 unused plus two units left over: %s %+v", got, view)
	}
	h, view = sealedAlone(t, capped(1, 10, "2", ""), w("a", Organization, "1"), w("b", Organization, "1"), w("c", Organization, "1"))
	if got := h.shares(1, "r"); got != ":residual=2(msp/0/residual) a=0(organization/1) b=0(organization/1) c=0(organization/1)" || view.ResidualReason != Rounding || sums(view) != "published amount=2 denominator=3 residual=2(rounding) msp=2 organization=0" {
		t.Fatalf("three equal weights and two units: the residual takes n-1 units at the bound of I5: %s %s", got, sums(view))
	}
	cents := capped(1, 10, "0.03", "")
	cents.Quantum = "0.01"
	h, _ = sealedAlone(t, cents, w("a", Organization, "1"), w("b", Organization, "1"), w("c", Organization, "1"), w("d", Organization, "1"))
	if got := h.shares(1, "r"); got != ":residual=0.03(msp/0/residual) a=0(organization/1) b=0(organization/1) c=0(organization/1) d=0(organization/1)" {
		t.Fatalf("four equal weights and three cents: (n-1) quanta to the residual: %s", got)
	}
	h, _ = sealedAlone(t, capped(1, 10, "4", "5"), w("a", Organization, "1"), w("b", Organization, "1"), w("c", Organization, "1"), w("d", Organization, "1"))
	got := h.shares(1, "r")
	if got != ":residual=4(msp/1/residual) a=0(organization/1) b=0(organization/1) c=0(organization/1) d=0(organization/1)" {
		t.Fatalf("four units over a capacity of five: %s", got)
	}
	exact := new(big.Rat).SetFrac64(4, 5)
	if over := new(big.Rat).Sub(big.NewRat(4, 1), exact); over.Cmp(big.NewRat(4, 1)) >= 0 || over.Cmp(big.NewRat(16, 5)) != 0 {
		t.Fatalf("I5: the residual exceeds its exact part by %s, less than n quanta", over.FloatString(2))
	}
	h, view = sealedAlone(t, byAmount("10"), w("a", Organization, "3.3"), w("b", Organization, "6.7"))
	if got := h.shares(1, "r"); got != ":residual=1(msp/0/residual) a=3(organization/3.3) b=6(organization/6.7)" || view.Denominator != "10" || view.WeightSum != "10" {
		t.Fatalf("weights that are the amount still leave rounding to the residual: %s %+v", got, view)
	}
	h, view = sealedAlone(t, byAmount("100"), w("a", Organization, "60"), w("b", Organization, "40"))
	if got := h.shares(1, "r"); got != ":residual=0(msp/0/residual) a=60(organization/60) b=40(organization/40)" || view.ResidualReason != Rounding {
		t.Fatalf("%s %+v", got, view)
	}
	for name, c := range map[string]struct {
		spec    Spec
		weights []Weight
		hold    string
		sum     string
	}{
		"weights that are not the amount":        {byAmount("100"), []Weight{w("a", Organization, "60"), w("b", Organization, "39")}, AttributionMismatch, "99"},
		"weights above the amount":               {byAmount("100"), []Weight{w("a", Organization, "60"), w("b", Organization, "40.0001")}, AttributionMismatch, "100.0001"},
		"an amount of zero before a mismatch":    {byAmount("0"), []Weight{w("a", Organization, "1")}, ZeroDenominator, "1"},
		"an amount of zero with weights of zero": {byAmount("0"), []Weight{w("a", Organization, "0")}, ZeroDenominator, "0"},
		"a weight not known before the amount":   {byAmount("0"), []Weight{w("a", Organization, "")}, WeightNotKnown, ""},
		"weights of zero when normalising":       {capped(1, 10, "100", ""), []Weight{w("a", Organization, "0")}, ZeroDenominator, "0"},
		"weights over the capacity":              {capped(1, 10, "100", "10"), []Weight{w("a", Organization, "10.0001")}, OverCapacity, "10.0001"},
		"a weight not known before the capacity": {capped(1, 10, "100", "10"), []Weight{w("a", Organization, "11"), w("b", MSP, "")}, WeightNotKnown, ""},
	} {
		h, view := sealedAlone(t, c.spec, c.weights...)
		if view.State != Held || view.Hold != c.hold || view.WeightSum != c.sum || view.Denominator != "" || view.Residual != "" {
			t.Fatalf("%s: %+v", name, view)
		}
		wantErr(t, second(h.r.Shares("ws1", "shared-1", 1, "r", "", 4)), ErrRejected, name)
		if c.hold == AttributionMismatch {
			wantErr(t, second(h.r.Settle("ws1", "shared-1", 1, "r", Alternative{Approver: "a", Reference: "d", Bearer: MSP})), ErrRejected, "a mismatch has no alternative")
		}
	}
	h, _ = sealedAlone(t, byAmount("0"), w("a", Organization, "0"))
	if state, err := h.r.Settle("ws1", "shared-1", 1, "r", Alternative{Approver: "a", Reference: "d", Bearer: Unattributed}); err != nil || state != Sealed {
		t.Fatal(state, err)
	}
	h.publish(1, "r")
	if got := h.shares(1, "r"); got != ":residual=0(unattributed/0/residual) a=0(organization/0)" {
		t.Fatal(got)
	}
	rows, err := h.r.Versions("ws1", "shared-1", 0, 1)
	if err != nil || len(rows) != 1 || rows[0].Algorithm != allocation.ResidualAlgorithm || allocation.ResidualAlgorithm != "floor_residual_v1" {
		t.Fatalf("%+v %v", rows, err)
	}
}
