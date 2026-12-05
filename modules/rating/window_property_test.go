package rating

import (
	"math/rand"
	"reflect"
	"testing"
)

func TestAWindowCoveringThePeriodRatesLikeNoWindow(t *testing.T) {
	profile := profileOf(t, 12, 4, 14)
	wide := alter(testLimits(), func(l *Limits) { l.Rules = 24 })
	starts, ends := []string{"", "2026-01-01", "2026-10-01"}, []string{"", "2026-11-01", "2027-01-01"}
	reached := 0
	for seed := int64(1); seed <= 3000; seed++ {
		rnd := rand.New(rand.NewSource(seed))
		made := generate(rnd)
		plain, err := Compile(profile, testLimits(), made.policy)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		want, err := plain.Rate(made.lines)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		windowed := made.policy
		windowed.Rules = nil
		for _, rule := range made.policy.Rules {
			if rnd.Intn(3) > 0 {
				rule.From, rule.To = starts[rnd.Intn(len(starts))], ends[rnd.Intn(len(ends))]
				if rule.From != "" && rnd.Intn(2) == 0 {
					before := rule
					before.ID, before.From, before.To = "a-before-"+rule.ID, "", rule.From
					before.Rate, before.Type, before.Margin, before.Price, before.Tiers, before.Amount, before.Included = "9", Markup, "", Price{}, nil, "", ""
					windowed.Rules = append(windowed.Rules, before)
				}
				if rule.To != "" && rnd.Intn(2) == 0 {
					after := rule
					after.ID, after.From, after.To = "z-after-"+rule.ID, rule.To, ""
					after.Rate, after.Type, after.Margin, after.Price, after.Tiers, after.Amount, after.Included = "9", Markup, "", Price{}, nil, "", ""
					windowed.Rules = append(windowed.Rules, after)
				}
				reached++
			}
			windowed.Rules = append(windowed.Rules, rule)
		}
		compiled, err := Compile(profile, wide, windowed)
		if err != nil {
			t.Fatalf("seed %d: %v %+v", seed, err, windowed.Rules)
		}
		got, err := compiled.RateIn(october, made.lines)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("seed %d: windows covering the period changed the result: %v", seed, err)
		}
	}
	if reached < 5000 {
		t.Fatalf("windowed %d rules", reached)
	}
}

func TestAPeriodAcrossAChangeChargesNothing(t *testing.T) {
	profile := profileOf(t, 12, 4, 14)
	wide := alter(testLimits(), func(l *Limits) { l.Rules = 24 })
	for seed := int64(1); seed <= 3000; seed++ {
		rnd := rand.New(rand.NewSource(seed))
		made := generate(rnd)
		split := made.policy
		split.Rules = nil
		for _, rule := range made.policy.Rules {
			before, after := rule, rule
			before.ID, before.To = "a-"+rule.ID, "2026-10-01"
			after.ID, after.From = "b-"+rule.ID, "2026-10-01"
			split.Rules = append(split.Rules, before, after)
		}
		compiled, err := Compile(profile, wide, split)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		out, err := compiled.RateIn(straddle, made.lines)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if len(out.Charges) != 0 || len(out.Covered) != 0 || out.Total != "0" || len(out.Traces) != 0 || len(out.Excluded) != len(made.lines) {
			t.Fatalf("seed %d: a straddled period charged: %+v", seed, out)
		}
		plain, err := Compile(profile, testLimits(), made.policy)
		if err != nil {
			t.Fatal(err)
		}
		whole, err := plain.Rate(made.lines)
		if err != nil {
			t.Fatal(err)
		}
		reasons := map[string]string{}
		for _, each := range whole.Excluded {
			reasons[each.Line] = each.Reason
		}
		for _, each := range out.Excluded {
			want := reasons[each.Line]
			if want == "" || want == CostNotKnown || want == QuantityNotKnown || want == RuleHeld {
				want = PriceNotEffective
			}
			if each.Reason != want {
				t.Fatalf("seed %d: %+v, expected %s", seed, each, want)
			}
		}
		for half, period := range []Period{september, october} {
			got, err := compiled.RateIn(period, made.lines)
			if err != nil {
				t.Fatal(err)
			}
			prefix := []string{"a-", "b-"}[half]
			for _, charge := range got.Charges {
				if charge.Rule[:2] != prefix {
					t.Fatalf("seed %d: %s charged in %v", seed, charge.Rule, period)
				}
			}
		}
	}
}
