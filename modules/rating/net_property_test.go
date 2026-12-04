package rating

import (
	"fmt"
	"math/big"
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

func cents(value int64) string {
	sign := ""
	if value < 0 {
		sign, value = "-", -value
	}
	return fmt.Sprintf("%s%d.%02d", sign, value/100, value%100)
}

func nettingPolicies() []Policy {
	return []Policy{
		policy(byDefault(PassThrough, nil)),
		policy(byDefault(Markup, func(r *Rule) { r.Rate = "0.2" })),
		policy(byDefault(TargetMargin, func(r *Rule) { r.Margin = "0.15" })),
		alter(policy(byDefault(UnitPrice, func(r *Rule) { r.Price = Price{Amount: "3.5", Per: 1} })), func(p *Policy) { p.Quantum = "0.01" }),
		policy(byDefault(Graduated, func(r *Rule) {
			r.Tiers = []Tier{{UpTo: "5", Price: Price{Amount: "2", Per: 1}}, {Price: Price{Amount: "1", Per: 1}}}
			r.Minimum = "3"
		})),
	}
}

type usageTotal struct {
	key        string
	cost, used int64
}

func usagesOf(rnd *rand.Rand) []usageTotal {
	out := make([]usageTotal, 1+rnd.Intn(5))
	for index := range out {
		out[index] = usageTotal{key: fmt.Sprintf("u%02d", index), cost: rnd.Int63n(200001) - 50000, used: rnd.Int63n(100001)}
	}
	return out
}

func whole(totals []usageTotal) []Line {
	lines := make([]Line, len(totals))
	for index, each := range totals {
		lines[index] = Line{ID: each.key + "-0", Class: CSPUsage, Cost: cents(each.cost), Quantity: cents(each.used), Currency: "KRW", Usage: each.key}
	}
	return lines
}

func split(rnd *rand.Rand, totals []usageTotal) []Line {
	var lines []Line
	for _, each := range totals {
		parts := 1 + rnd.Intn(5)
		costLeft, usedLeft := each.cost, each.used
		for part := 0; part < parts; part++ {
			c, u := costLeft, usedLeft
			if part < parts-1 {
				c, u = rnd.Int63n(200001)-100000, rnd.Int63n(200001)-100000
			}
			costLeft -= c
			usedLeft -= u
			lines = append(lines, Line{ID: fmt.Sprintf("%s-%d", each.key, part), Class: CSPUsage, Cost: cents(c), Quantity: cents(u), Currency: "KRW", Usage: each.key})
		}
	}
	return lines
}

func rateWith(t *testing.T, compiled *Compiled, lines []Line) Result {
	t.Helper()
	out, err := compiled.Rate(lines)
	if err != nil {
		t.Fatalf("rate: %v", err)
	}
	return out
}

func amounts(out Result) Result {
	out.Netted, out.Lines = nil, 0
	return out
}

func TestNettingIsInvariantUnderOrderAndPartition(t *testing.T) {
	rnd := rand.New(rand.NewSource(20261204))
	for round := 0; round < 3000; round++ {
		p := nettingPolicies()[round%len(nettingPolicies())]
		compiled, err := Compile(profileOf(t, 12, 4, 14), alter(testLimits(), func(l *Limits) { l.Lines = 50 }), p)
		if err != nil {
			t.Fatal(err)
		}
		totals := usagesOf(rnd)
		want := rateWith(t, compiled, whole(totals))
		parted := split(rnd, totals)
		got := rateWith(t, compiled, parted)
		if !reflect.DeepEqual(amounts(got), amounts(want)) {
			t.Fatalf("round %d: a usage cut into parts of any sign rates like the whole:\n got %s | %s\nwant %s | %s", round, charges(got), got.Total, charges(want), want.Total)
		}
		if got.Lines != len(parted) || len(got.Netted) != len(parted)-len(totals) {
			t.Fatalf("round %d: every line appears once: %d %d", round, got.Lines, len(got.Netted))
		}
		shuffled := append([]Line(nil), parted...)
		rnd.Shuffle(len(shuffled), func(a, b int) { shuffled[a], shuffled[b] = shuffled[b], shuffled[a] })
		if again := rateWith(t, compiled, shuffled); !reflect.DeepEqual(again, got) {
			t.Fatalf("round %d: the lines in another order", round)
		}
	}
}

func TestAnOriginalAndItsReversalNetToZero(t *testing.T) {
	rnd := rand.New(rand.NewSource(4051))
	for round := 0; round < 2000; round++ {
		p := nettingPolicies()[round%len(nettingPolicies())]
		compiled, err := Compile(profileOf(t, 12, 4, 14), testLimits(), p)
		if err != nil {
			t.Fatal(err)
		}
		totals := usagesOf(rnd)
		c, u := rnd.Int63n(10000000)-2000000, rnd.Int63n(10000000)
		reversed := append(whole(totals),
			Line{ID: "r-0", Class: CSPUsage, Cost: cents(c), Quantity: cents(u), Currency: "KRW", Usage: "rev"},
			Line{ID: "r-1", Class: CSPUsage, Cost: cents(-c), Quantity: cents(-u), Currency: "KRW", Usage: "rev"})
		zero := append(whole(totals), Line{ID: "r-0", Class: CSPUsage, Cost: "0", Quantity: "0", Currency: "KRW", Usage: "rev"})
		got, want := rateWith(t, compiled, reversed), rateWith(t, compiled, zero)
		if !reflect.DeepEqual(amounts(got), amounts(want)) || len(got.Netted) != 1 {
			t.Fatalf("round %d: an original and its reversal net to zero:\n got %s | %s\nwant %s | %s", round, charges(got), got.Total, charges(want), want.Total)
		}
	}
}

func TestACreditOfQuantityWithoutAUsageKeyIsRefused(t *testing.T) {
	rnd := rand.New(rand.NewSource(91))
	for round := 0; round < 1000; round++ {
		compiled, err := Compile(profileOf(t, 12, 4, 14), testLimits(), nettingPolicies()[round%len(nettingPolicies())])
		if err != nil {
			t.Fatal(err)
		}
		lines := whole(usagesOf(rnd))
		lines = append(lines, Line{ID: "credit", Class: CSPUsage, Cost: cents(-1 - rnd.Int63n(100000)), Quantity: cents(-1 - rnd.Int63n(100000)), Currency: "KRW"})
		if _, err := compiled.Rate(lines); err != ErrInvalid {
			t.Fatalf("round %d: %v", round, err)
		}
		lines[len(lines)-1].Usage = "credit"
		if _, err := compiled.Rate(lines); err != nil {
			t.Fatalf("round %d: the same credit with a usage key is rated: %v", round, err)
		}
	}
}

func TestANegativeNetQuantityHoldsTheRule(t *testing.T) {
	rnd := rand.New(rand.NewSource(17))
	for round := 0; round < 2000; round++ {
		p := nettingPolicies()[round%len(nettingPolicies())]
		compiled, err := Compile(profileOf(t, 12, 4, 14), testLimits(), p)
		if err != nil {
			t.Fatal(err)
		}
		totals := usagesOf(rnd)
		short := 1 + rnd.Intn(len(totals))
		for index := 0; index < short; index++ {
			totals[index].used = -1 - rnd.Int63n(100000)
		}
		lines := split(rnd, totals)
		out := rateWith(t, compiled, lines)
		trace := steps(out, "default")
		if out.NoRuleHeld || out.Charges != nil || out.Total != "0" || trace != fmt.Sprintf("held(;negative_net)=%d | 0", short) {
			t.Fatalf("round %d: %s | %s", round, trace, charges(out))
		}
		if len(out.Excluded) != len(totals) || strings.Count(excluded(out), ":rule_held") != len(totals) || len(out.Excluded)+len(out.Netted) != len(lines) {
			t.Fatalf("round %d: %s", round, excluded(out))
		}
	}
}

func TestNettingUnderAFormulaPoolAgainstAModel(t *testing.T) {
	profile := testProfile(t)
	markup := revisionOf(t, profile, formulaLimits(), markupSet("1.1"), 3)
	volume := revisionOf(t, profile, formulaLimits(), wholeVolume("1000", "2000", "10", "8", "6"), 3)
	compile := func(given FormulaRevision) *Compiled {
		compiled, err := CompileWith(profile, testLimits(), policy(formulaRule(given, "price")), []FormulaRevision{given})
		if err != nil {
			t.Fatal(err)
		}
		return compiled
	}
	byCost, byQuantity := compile(markup), compile(volume)
	rnd := rand.New(rand.NewSource(66))
	for round := 0; round < 2000; round++ {
		totals := usagesOf(rnd)
		cost, used := new(big.Rat), new(big.Rat)
		for index := range totals {
			totals[index].cost = rnd.Int63n(100000)
			cost.Add(cost, big.NewRat(totals[index].cost, 100))
			used.Add(used, big.NewRat(totals[index].used, 100))
		}
		parted := split(rnd, totals)
		for index := range parted {
			parted[index].Unit = "gb"
		}
		wholes := whole(totals)
		for index := range wholes {
			wholes[index].Unit = "gb"
		}
		price := big.NewRat(6, 1)
		switch {
		case used.Cmp(big.NewRat(1000, 1)) <= 0:
			price = big.NewRat(10, 1)
		case used.Cmp(big.NewRat(2000, 1)) <= 0:
			price = big.NewRat(8, 1)
		}
		for _, c := range []struct {
			compiled *Compiled
			want     *big.Rat
		}{{byCost, new(big.Rat).Mul(cost, big.NewRat(11, 10))}, {byQuantity, new(big.Rat).Mul(used, price)}} {
			want := modelRound(c.want, "half_even").String()
			got, err := c.compiled.Rate(parted)
			if c.want.Sign() == 0 {
				continue
			}
			if err != nil || got.Total != want || !got.NoRuleHeld {
				t.Fatalf("round %d: a formula pool rates the net: %v %s want %s", round, err, got.Total, want)
			}
			if again := rateWith(t, c.compiled, wholes); !reflect.DeepEqual(amounts(again), amounts(got)) {
				t.Fatalf("round %d: a formula pool of parts rates like the whole", round)
			}
		}
	}
}
