package rating

import (
	"fmt"
	"math/big"
	"math/rand"
	"strings"
	"testing"
)

func randomAmount(random *rand.Rand, whole int) string {
	text := fmt.Sprintf("%d", random.Intn(whole))
	if scale := random.Intn(5); scale > 0 {
		digits := fmt.Sprintf("%0*d", scale, random.Intn(pow(scale)))
		text += "." + digits
	}
	return text
}

func pow(scale int) int {
	out := 1
	for ; scale > 0; scale-- {
		out *= 10
	}
	return out
}

func halfEven(value *big.Rat) *big.Int {
	floor := new(big.Int).Div(value.Num(), value.Denom())
	rest := new(big.Rat).Sub(value, new(big.Rat).SetInt(floor))
	switch rest.Cmp(big.NewRat(1, 2)) {
	case 1:
		floor.Add(floor, big.NewInt(1))
	case 0:
		if floor.Bit(0) == 1 {
			floor.Add(floor, big.NewInt(1))
		}
	}
	return floor
}

type pool struct {
	lines   []Line
	weights []*big.Rat
}

func checkShares(t *testing.T, round int, out Result, lines []Line, weights []*big.Rat, total, quantum *big.Rat) {
	t.Helper()
	if len(out.Charges) != len(lines) {
		t.Fatalf("round %d: %d charges for %d lines", round, len(out.Charges), len(lines))
	}
	sum, all := new(big.Rat), new(big.Rat)
	for _, weight := range weights {
		all.Add(all, weight)
	}
	for index, charge := range out.Charges {
		if charge.Line != lines[index].ID || charge.Kind != Rated {
			t.Fatalf("round %d: charge %d is %+v", round, index, charge)
		}
		share := ratOf(charge.Amount)
		sum.Add(sum, share)
		ideal := new(big.Rat).Quo(new(big.Rat).Mul(total, weights[index]), all)
		gap := new(big.Rat).Sub(share, ideal)
		if gap.Abs(gap).Cmp(quantum) >= 0 {
			t.Fatalf("round %d: line %s gets %s, its proportional share is %s", round, charge.Line, charge.Amount, ideal.FloatString(6))
		}
	}
	if sum.Cmp(total) != 0 || ratOf(out.Total).Cmp(sum) != 0 {
		t.Fatalf("round %d: shares sum to %s, total %s, oracle %s", round, sum.RatString(), out.Total, total.RatString())
	}
}

func TestFormulaPoolsAgreeWithTheOracleAndTheBuiltInRules(t *testing.T) {
	random := rand.New(rand.NewSource(2075))
	met := map[string]int{}
	ids := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	for round := 0; round < 3000; round++ {
		count := 1 + random.Intn(len(ids))
		if random.Intn(2) == 0 {
			low, high := 1+random.Intn(200), 0
			high = low + 1 + random.Intn(2000)
			prices := []string{randomAmount(random, 20), randomAmount(random, 20), randomAmount(random, 20)}
			lines, weights := []Line{}, []*big.Rat{}
			volume := new(big.Rat)
			unit := ""
			for _, id := range random.Perm(len(ids))[:count] {
				quantity := randomAmount(random, []int{1, 50, 400, 3000}[random.Intn(4)])
				if random.Intn(6) == 0 {
					quantity = "0"
				}
				unit = "gb"
				if random.Intn(40) == 0 {
					unit = []string{"tb", ""}[random.Intn(2)]
				}
				lines = append(lines, usage(ids[id], quantity, unit))
			}
			sortLines(lines)
			mixed := false
			for _, line := range lines {
				weights = append(weights, ratOf(line.Quantity))
				volume.Add(volume, ratOf(line.Quantity))
				mixed = mixed || line.Unit != "gb"
			}
			set := wholeVolume(fmt.Sprint(low), fmt.Sprint(high), prices[0], prices[1], prices[2])
			out, err := withFormula(t, set, lines...)
			if err != nil {
				t.Fatalf("round %d: %v", round, err)
			}
			switch {
			case mixed:
				if out.Total != "0" || !strings.HasPrefix(steps(out, "pool"), "formula_held(") || !strings.Contains(steps(out, "pool"), HeldQuantityUnit) {
					t.Fatalf("round %d: mixed units %s", round, steps(out, "pool"))
				}
				met["mixed units held"]++
				continue
			case volume.Sign() == 0:
				if out.Total != "0" || !strings.Contains(steps(out, "pool"), HeldZeroWeight) {
					t.Fatalf("round %d: zero weight %s", round, steps(out, "pool"))
				}
				met["zero weight held"]++
				continue
			}
			price := prices[2]
			tier := "third"
			switch {
			case volume.Cmp(ratOf(fmt.Sprint(low))) <= 0:
				price, tier = prices[0], "first"
			case volume.Cmp(ratOf(fmt.Sprint(high))) <= 0:
				price, tier = prices[1], "second"
			}
			met["volume "+tier]++
			total := new(big.Rat).SetInt(halfEven(new(big.Rat).Mul(volume, ratOf(price))))
			checkShares(t, round, out, lines, weights, total, big.NewRat(1, 1))
			builtIn := rate(t, policy(Rule{ID: "pool", Level: Default, Type: Volume, Tiers: []Tier{{UpTo: fmt.Sprint(low), Price: Price{Amount: prices[0], Per: 1}},
				{UpTo: fmt.Sprint(high), Price: Price{Amount: prices[1], Per: 1}}, {Price: Price{Amount: prices[2], Per: 1}}}}), lines...)
			if charges(builtIn) != charges(out) || builtIn.Total != out.Total {
				t.Fatalf("round %d: the volume rule gives %s, the formula %s", round, charges(builtIn), charges(out))
			}
			continue
		}
		factor := randomAmount(random, 3)
		lines, weights := []Line{}, []*big.Rat{}
		spend := new(big.Rat)
		negative := false
		for _, id := range random.Perm(len(ids))[:count] {
			amount := randomAmount(random, []int{1, 100, 10000}[random.Intn(3)])
			if random.Intn(8) == 0 {
				amount = "0"
			}
			if random.Intn(25) == 0 && amount != "0" {
				amount = "-" + amount
			}
			lines = append(lines, cost(ids[id], amount))
		}
		sortLines(lines)
		for _, line := range lines {
			weights = append(weights, ratOf(line.Cost))
			spend.Add(spend, ratOf(line.Cost))
			negative = negative || ratOf(line.Cost).Sign() < 0
		}
		quantum := []string{"1", "0.01"}[random.Intn(2)]
		out, err := withFormulaAt(t, markupAt(factor, quantum), quantum, lines...)
		if err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		zero := true
		for _, weight := range weights {
			zero = zero && weight.Sign() == 0
		}
		switch {
		case negative:
			if out.Total != "0" || !strings.Contains(steps(out, "pool"), HeldNegativeCost) {
				t.Fatalf("round %d: negative cost %s", round, steps(out, "pool"))
			}
			met["negative cost held"]++
			continue
		case zero:
			if out.Total != "0" || !strings.Contains(steps(out, "pool"), HeldZeroWeight) {
				t.Fatalf("round %d: zero cost %s", round, steps(out, "pool"))
			}
			met["zero cost held"]++
			continue
		}
		step := ratOf(quantum)
		total := new(big.Rat).Mul(new(big.Rat).SetInt(halfEven(new(big.Rat).Quo(new(big.Rat).Mul(spend, ratOf(factor)), step))), step)
		checkShares(t, round, out, lines, weights, total, step)
		met["cost at "+quantum]++
		rateText := new(big.Rat).Sub(ratOf(factor), big.NewRat(1, 1))
		if rateText.Sign() >= 0 {
			markup := policy(byDefault(Markup, func(r *Rule) { r.ID, r.Rate = "pool", trimmed(rateText.FloatString(4)) }))
			markup.Quantum = quantum
			builtIn := rate(t, markup, lines...)
			if charges(builtIn) != charges(out) {
				t.Fatalf("round %d: the markup rule gives %s, the formula %s", round, charges(builtIn), charges(out))
			}
			met["markup compared"]++
		}
		met["cost rated"]++
	}
	t.Logf("met %v", met)
	for _, name := range []string{"volume first", "volume second", "volume third", "mixed units held", "zero weight held", "negative cost held", "zero cost held", "markup compared", "cost rated", "cost at 1", "cost at 0.01"} {
		if met[name] < 20 {
			t.Fatalf("met %v", met)
		}
	}
}

func sortLines(lines []Line) {
	for a := range lines {
		for b := a + 1; b < len(lines); b++ {
			if lines[b].ID < lines[a].ID {
				lines[a], lines[b] = lines[b], lines[a]
			}
		}
	}
}

func trimmed(text string) string {
	if strings.Contains(text, ".") {
		text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	}
	return text
}
