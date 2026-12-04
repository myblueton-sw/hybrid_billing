package rating

import (
	"fmt"
	"math/big"
	"math/rand"
	"sort"
	"strings"
	"testing"
)

type feeCase struct {
	policy  Policy
	lines   []Line
	members []string
	net     int64
}

func feeCaseOf(rnd *rand.Rand) feeCase {
	pick := func(options ...string) string { return options[rnd.Intn(len(options))] }
	level := []Level{Default, Contract}[rnd.Intn(2)]
	made := feeCase{policy: direct(feeRule("fee", level, "", pick("0", "0.1", "0.175", "0.05", "1.5", "0.333", "0.0001")), marked("sku", SKU, "k1", "0.2"))}
	made.policy.Quantum = pick("1", "0.1", "0.01")
	made.policy.Mode = pick("toward_zero", "away_from_zero", "floor", "ceiling", "half_up", "half_even")
	for index, count := 0, rnd.Intn(10); index < count; index++ {
		line := Line{ID: fmt.Sprintf("l%03d", index*10), Class: Class(pick("csp_usage", "csp_usage", "csp_usage", "service_fee", "licence")), SKU: pick("", "", "", "k1"), Currency: "KRW"}
		value := rnd.Int63n(200000) - 20000
		if rnd.Intn(5) == 0 {
			value = -rnd.Int63n(100000)
		}
		line.Cost = cents(value)
		if line.Class == CSPUsage && line.SKU == "" {
			made.members = append(made.members, line.ID)
			made.net += value
		}
		made.lines = append(made.lines, line)
	}
	return made
}

func feeOf(out Result) string {
	for _, charge := range out.Charges {
		if charge.Kind == BasisFeeCharge {
			return charge.Amount
		}
	}
	return ""
}

func lineOnce(t *testing.T, seed int64, out Result, lines []Line) {
	t.Helper()
	appear := map[string]int{}
	for _, charge := range out.Charges {
		if charge.Line != "" {
			appear[charge.Line]++
		}
	}
	for _, each := range out.Covered {
		appear[each.Line]++
	}
	for _, each := range out.Excluded {
		appear[each.Line]++
	}
	for _, each := range out.Basis {
		appear[each.Line]++
	}
	for _, each := range out.Netted {
		appear[each.Line]++
	}
	for _, line := range lines {
		if appear[line.ID] != 1 {
			t.Fatalf("seed %d: the line %s appears %d times", seed, line.ID, appear[line.ID])
		}
	}
}

func TestAFeeAgainstAModel(t *testing.T) {
	reached := map[string]int{}
	for seed := int64(1); seed <= 3000; seed++ {
		rnd := rand.New(rand.NewSource(seed))
		made := feeCaseOf(rnd)
		out := rate(t, made.policy, made.lines...)
		lineOnce(t, seed, out, made.lines)
		basis := map[string]bool{}
		for _, each := range out.Basis {
			basis[each.Line] = true
			if each.Rule != "fee" {
				t.Fatalf("seed %d: %+v", seed, each)
			}
		}
		for _, charge := range out.Charges {
			if basis[charge.Line] {
				t.Fatalf("seed %d: the basis line %s charged", seed, charge.Line)
			}
		}
		for _, each := range out.Excluded {
			if each.Reason != ClassNotEligible && each.Reason != RuleHeld {
				t.Fatalf("seed %d: %+v", seed, each)
			}
		}
		if len(out.Basis) > 0 && len(out.Excluded) == 0 && !out.NoRuleHeld {
			t.Fatalf("seed %d: basis lines without exclusions and a held rule", seed)
		}
		switch {
		case len(made.members) == 0:
			reached["empty"]++
			if len(out.Basis) != 0 || feeOf(out) != "" {
				t.Fatalf("seed %d: a fee without a basis", seed)
			}
		case made.net < 0:
			reached["held"]++
			if len(out.Basis) != 0 || feeOf(out) != "" || out.NoRuleHeld || steps(out, "fee") != "held(;negative_basis)="+decimalText(made.net)+" | 0" {
				t.Fatalf("seed %d: a negative basis %d: %s", seed, made.net, steps(out, "fee"))
			}
		default:
			if len(out.Basis) != len(made.members) || !sort.SliceIsSorted(out.Basis, func(a, b int) bool { return out.Basis[a].Line < out.Basis[b].Line }) {
				t.Fatalf("seed %d: basis %v, the model %v", seed, out.Basis, made.members)
			}
			for _, id := range made.members {
				if !basis[id] {
					t.Fatalf("seed %d: %s not in the basis", seed, id)
				}
			}
			quantum := ratOf(made.policy.Quantum)
			value := new(big.Rat).Mul(ratOf(made.policy.Rules[0].Rate), big.NewRat(made.net, 100))
			want := new(big.Rat).Mul(new(big.Rat).SetInt(modelRound(new(big.Rat).Quo(value, quantum), made.policy.Mode)), quantum)
			got := ratOf("0")
			if fee := feeOf(out); fee != "" {
				got = ratOf(fee)
				reached["charged"]++
			} else {
				reached["zero"]++
			}
			if got.Cmp(want) != 0 || ratOf(out.Total).Cmp(sumOf(out)) != 0 {
				t.Fatalf("seed %d: fee %s, the model %s", seed, got.RatString(), want.RatString())
			}
		}
	}
	for _, need := range []string{"empty", "held", "charged", "zero"} {
		if reached[need] < 30 {
			t.Fatalf("reached %v", reached)
		}
	}
}

func decimalText(value int64) string {
	text := strings.TrimRight(strings.TrimRight(cents(value), "0"), ".")
	if text == "-0" || text == "" {
		return "0"
	}
	return text
}

func sumOf(out Result) *big.Rat {
	total := new(big.Rat)
	for _, charge := range out.Charges {
		total.Add(total, ratOf(charge.Amount))
	}
	return total
}

func TestAFeeIsTheSameOverAnyPartitionOfItsBasis(t *testing.T) {
	for seed := int64(1); seed <= 2000; seed++ {
		rnd := rand.New(rand.NewSource(seed))
		made := feeCaseOf(rnd)
		keyed := rnd.Intn(2) == 0
		var parted []Line
		for _, line := range made.lines {
			if line.Class != CSPUsage || line.SKU != "" {
				parted = append(parted, line)
				continue
			}
			whole := ratOf(line.Cost)
			left := new(big.Int).Div(new(big.Int).Mul(whole.Num(), big.NewInt(100)), whole.Denom()).Int64()
			for part, count := 0, 1+rnd.Intn(4); part < count; part++ {
				piece := line
				piece.ID = fmt.Sprintf("%s-%d", line.ID, part)
				value := left
				if part < count-1 {
					value = rnd.Int63n(100000) - 50000
				}
				left -= value
				piece.Cost = cents(value)
				if keyed {
					piece.Usage = line.ID
				}
				parted = append(parted, piece)
			}
		}
		rnd.Shuffle(len(parted), func(a, b int) { parted[a], parted[b] = parted[b], parted[a] })
		whole, split := rate(t, made.policy, made.lines...), rate(t, made.policy, parted...)
		lineOnce(t, seed, split, parted)
		if feeOf(whole) != feeOf(split) || whole.Total != split.Total || whole.NoRuleHeld != split.NoRuleHeld || (len(whole.Basis) == 0) != (len(split.Basis) == 0) {
			t.Fatalf("seed %d: whole %s %s, parted %s %s", seed, feeOf(whole), whole.Total, feeOf(split), split.Total)
		}
		if keyed && len(split.Basis) != len(whole.Basis) {
			t.Fatalf("seed %d: keyed parts listed %d times, the whole %d", seed, len(split.Basis), len(whole.Basis))
		}
	}
}
