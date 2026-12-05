package allocation

import (
	"errors"
	"math/big"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

func residualRequest(t testing.TB, p decimal.Profile, total, quantum, residual string, list []Target) ResidualRequest {
	t.Helper()
	return ResidualRequest{Request: request(t, p, total, quantum, decimal.HalfEven, list), Residual: residual}
}

func TestFloorResidualCases(t *testing.T) {
	p := synthetic(t)
	for _, c := range []struct {
		name, total, quantum, residual string
		pairs                          []string
		want, leftover, component      string
	}{
		{"the residual takes every unit left", "100", "1", "msp", []string{"org-a", "1", "org-b", "1", "msp", "1"}, "msp=34 org-a=33 org-b=33", "1", "0"},
		{"largest remainder would favour an organisation", "100", "1", "msp", []string{"a", "1", "b", "1", "msp", "0"}, "a=50 b=50 msp=0", "0", "0"},
		{"a residual of weight zero", "101", "1", "msp", []string{"a", "1", "b", "1", "msp", "0"}, "a=50 b=50 msp=1", "1", "0"},
		{"several units to the residual", "10", "1", "z", []string{"a", "1", "b", "1", "c", "1", "d", "1", "z", "2"}, "a=1 b=1 c=1 d=1 z=6", "3", "0"},
		{"exact shares leave nothing", "1200000", "1", ":idle", []string{"org-a", "600", "org-b", "200", ":unattributed", "150", ":idle", "50"}, ":idle=60000 :unattributed=180000 org-a=720000 org-b=240000", "0", "0"},
		{"a negative total floors in magnitude", "-100", "1", "msp", []string{"a", "1", "b", "1", "msp", "1"}, "a=-33 b=-33 msp=-34", "-1", "0"},
		{"a total of zero", "0", "0.01", "msp", []string{"a", "1", "msp", "1"}, "a=0 msp=0", "0", "0"},
		{"a total off the quantum", "100.004", "0.01", "msp", []string{"a", "1", "b", "2", "msp", "0"}, "a=33.33 b=66.66 msp=0.01", "0.01", "0.004"},
		{"the residual alone", "7", "1", "msp", []string{"msp", "3"}, "msp=7", "0", "0"},
	} {
		got, err := FloorResidualV1(residualRequest(t, p, c.total, c.quantum, c.residual, targets(t, p, c.pairs...)))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if amounts(got.Result) != c.want || got.Leftover.String() != c.leftover || got.RoundingComponent.String() != c.component || got.Algorithm != ResidualAlgorithm || got.Residual != c.residual {
			t.Fatalf("%s: %s leftover %s component %s", c.name, amounts(got.Result), got.Leftover, got.RoundingComponent)
		}
	}
	if ResidualAlgorithm != "floor_residual_v1" || Algorithm != "largest_remainder_v1" {
		t.Fatal("algorithm names")
	}
}

func TestFloorResidualRefusals(t *testing.T) {
	p := synthetic(t)
	good := targets(t, p, "a", "1", "msp", "1")
	for _, c := range []struct {
		name string
		edit func(*ResidualRequest)
		want error
	}{
		{"no residual named", func(r *ResidualRequest) { r.Residual = "" }, ErrResidualTarget},
		{"a residual that is no target", func(r *ResidualRequest) { r.Residual = "msp-2" }, ErrResidualTarget},
		{"no targets", func(r *ResidualRequest) { r.Targets = nil }, ErrNoTargets},
		{"too many targets", func(r *ResidualRequest) { r.Limits.MaxTargets = 1 }, ErrTooManyTargets},
		{"no limits", func(r *ResidualRequest) { r.Limits = Limits{} }, ErrInvalidLimits},
		{"an encoding", func(r *ResidualRequest) { r.Encoding = "utf8" }, ErrInvalidEncoding},
		{"an identifier", func(r *ResidualRequest) { r.Targets = targets(t, p, "a b", "1", "msp", "1") }, ErrInvalidTargetID},
		{"a repeat", func(r *ResidualRequest) { r.Targets = targets(t, p, "msp", "1", "msp", "1") }, ErrDuplicateTargetID},
		{"a negative weight", func(r *ResidualRequest) { r.Targets = targets(t, p, "a", "-1", "msp", "2") }, ErrNegativeWeight},
		{"weights of zero", func(r *ResidualRequest) { r.Targets = targets(t, p, "a", "0", "msp", "0") }, ErrZeroTotalWeight},
		{"a tight intermediate", func(r *ResidualRequest) { r.Limits.MaxIntermediateDigits = 3 }, ErrIntermediateBound},
		{"a profile", func(r *ResidualRequest) { r.Profile = decimal.Profile{} }, decimal.ErrInvalidProfile},
	} {
		made := residualRequest(t, p, "1000", "1", "msp", good)
		c.edit(&made)
		if _, err := FloorResidualV1(made); !errors.Is(err, c.want) {
			t.Fatalf("%s: got %v, want %v", c.name, err, c.want)
		}
	}
}

func TestFloorResidualProperties(t *testing.T) {
	p := synthetic(t)
	r := rand.New(rand.NewPCG(7, 199))
	reached := map[string]int{}
	for index := 0; index < propertyCases; index++ {
		d := draw(r)
		order := r.Perm(len(d.ids))
		list := build(t, p, d, order, "")
		pick := d.ids[r.IntN(len(d.ids))]
		got, err := FloorResidualV1(ResidualRequest{Request: list, Residual: pick})
		reference, referenceErr := LargestRemainderV1(list)
		if (err == nil) != (referenceErr == nil) || err != nil && !errors.Is(err, referenceErr) {
			t.Fatalf("%+v: the refusal %v differs from the reference %v", d, err, referenceErr)
		}
		if err != nil {
			reached["refused"]++
			continue
		}
		if !got.Quantized.Equal(reference.Quantized) || !got.RoundingComponent.Equal(reference.RoundingComponent) || !got.Denominator.Equal(reference.Denominator) {
			t.Fatalf("%+v: the quantized total differs from the reference", d)
		}
		total := oracle(t, got.Quantized.String())
		quantum := oracle(t, d.quantum)
		weights := new(big.Rat)
		for _, weight := range d.weights {
			weights.Add(weights, oracle(t, weight))
		}
		sum := new(big.Rat)
		for position, share := range got.Shares {
			if position > 0 && strings.Compare(got.Shares[position-1].ID, share.ID) >= 0 {
				t.Fatalf("%+v: shares are not ordered", d)
			}
			amount := oracle(t, share.Amount.String())
			sum.Add(sum, amount)
			exact := new(big.Rat).Quo(new(big.Rat).Mul(total, oracle(t, share.Weight.String())), weights)
			if share.ID == pick {
				if new(big.Rat).Abs(amount).Cmp(new(big.Rat).Abs(exact)) < 0 {
					t.Fatalf("%+v: the residual %s is below its exact share", d, share.Amount)
				}
				continue
			}
			gap := new(big.Rat).Sub(new(big.Rat).Abs(exact), new(big.Rat).Abs(amount))
			if gap.Sign() < 0 || gap.Cmp(quantum) >= 0 {
				t.Fatalf("%+v: %s=%s is not the floor of %s", d, share.ID, share.Amount, exact.FloatString(6))
			}
			if gap.Sign() > 0 {
				reached["floored"]++
			}
		}
		if sum.Cmp(total) != 0 {
			t.Fatalf("%+v: the shares add to %s, not %s", d, sum.FloatString(6), total.FloatString(6))
		}
		left := new(big.Rat).Quo(oracle(t, got.Leftover.String()), quantum)
		if !left.IsInt() || left.Num().CmpAbs(big.NewInt(int64(len(d.ids)))) >= 0 || left.Sign()*total.Sign() < 0 {
			t.Fatalf("%+v: a leftover of %s", d, got.Leftover)
		}
		if left.Sign() != 0 {
			reached["leftover"]++
		}
		again, err := FloorResidualV1(ResidualRequest{Request: build(t, p, d, r.Perm(len(d.ids)), ""), Residual: pick})
		if err != nil || amounts(again.Result) != amounts(got.Result) || !again.Leftover.Equal(got.Leftover) {
			t.Fatalf("%+v: the order of targets changed the result", d)
		}
	}
	for key, least := range map[string]int{"refused": 30, "floored": 1000, "leftover": 1000} {
		if reached[key] < least {
			t.Errorf("%s reached %d times, want at least %d", key, reached[key], least)
		}
	}
}
