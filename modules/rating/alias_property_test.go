package rating

import (
	"math/big"
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

func decimalOf(value *big.Rat) string {
	text := strings.TrimRight(strings.TrimRight(value.FloatString(4), "0"), ".")
	if text == "-0" {
		return "0"
	}
	return text
}

func withAliases(p Policy) Policy {
	p.Aliases = []Alias{{Alias: "a-k1", Key: "k1", From: "2026-01-01"}, {Alias: "a-k2", Key: "k2", To: "2027-01-01"}, {Alias: "a-k9", Key: "k9"}, {Alias: "old-k1", Key: "k1", To: "2026-10-01"}}
	return p
}

func TestAnAliasRatesLikeItsKey(t *testing.T) {
	profile := profileOf(t, 12, 4, 14)
	reached := 0
	for seed := int64(1); seed <= 3000; seed++ {
		rnd := rand.New(rand.NewSource(seed))
		made := generate(rnd)
		compiled, err := Compile(profile, testLimits(), withAliases(made.policy))
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		want, err := compiled.RateIn(october, made.lines)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		plain, err := Compile(profile, testLimits(), made.policy)
		if err != nil {
			t.Fatal(err)
		}
		if bare, err := plain.Rate(made.lines); err != nil || !reflect.DeepEqual(bare, want) {
			t.Fatalf("seed %d: aliases that no line uses changed the result", seed)
		}
		renamed := append([]Line(nil), made.lines...)
		for index := range renamed {
			if renamed[index].SKU != "" && rnd.Intn(2) == 0 {
				renamed[index].SKU = "a-" + renamed[index].SKU
				reached++
			}
		}
		got, err := compiled.RateIn(october, renamed)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("seed %d: aliased lines rated otherwise: %v", seed, err)
		}
	}
	if reached < 2000 {
		t.Fatalf("aliased %d lines", reached)
	}
}

func TestNettingAcrossAliases(t *testing.T) {
	profile := profileOf(t, 12, 4, 14)
	parts := []string{"1", "-0.5", "2.25", "-30", "0"}
	split := 0
	for seed := int64(1); seed <= 3000; seed++ {
		rnd := rand.New(rand.NewSource(seed))
		made := generate(rnd)
		compiled, err := Compile(profile, testLimits(), withAliases(made.policy))
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		want, err := compiled.RateIn(october, made.lines)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		var parted []Line
		for _, line := range made.lines {
			if line.SKU == "" || line.Cost == "" || line.Quantity == "" || rnd.Intn(3) == 0 {
				parted = append(parted, line)
				continue
			}
			first, second := line, line
			first.Usage, second.Usage = "u-"+line.ID, "u-"+line.ID
			second.ID = line.ID + "z"
			cost, quantity := ratOf(parts[rnd.Intn(len(parts))]), ratOf(parts[rnd.Intn(len(parts))])
			second.Cost, second.Quantity = decimalOf(cost), decimalOf(quantity)
			first.Cost = decimalOf(new(big.Rat).Sub(ratOf(line.Cost), cost))
			first.Quantity = decimalOf(new(big.Rat).Sub(ratOf(line.Quantity), quantity))
			for _, part := range []*Line{&first, &second} {
				if rnd.Intn(2) == 0 {
					part.SKU = "a-" + part.SKU
				}
			}
			parted = append(parted, first, second)
			split++
		}
		rnd.Shuffle(len(parted), func(a, b int) { parted[a], parted[b] = parted[b], parted[a] })
		got, err := compiled.RateIn(october, parted)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		got.Netted, got.Lines = nil, want.Lines
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("seed %d: usages cut across an alias and its key rated otherwise\n%+v\n%+v", seed, got, want)
		}
	}
	if split < 3000 {
		t.Fatalf("split %d lines", split)
	}
}
