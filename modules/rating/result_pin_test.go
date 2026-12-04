package rating

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
)

type pinCase struct {
	name   string
	policy Policy
	lines  []Line
}

func pinTiers() []Tier {
	return []Tier{{UpTo: "100", Price: Price{Amount: "2", Per: 1}}, {UpTo: "5000", Price: Price{Amount: "1500", Per: 1000}}, {Price: Price{Amount: "900000", Per: 1000000}}}
}

func pinMode(mode, quantum string, rules ...Rule) Policy {
	made := policy(rules...)
	made.Mode, made.Quantum = mode, quantum
	return made
}

func pinCases() []pinCase {
	cases := []pinCase{
		{name: "pass_through", policy: policy(byDefault(PassThrough, nil)), lines: []Line{cost("a", "100.5"), cost("b", "3.25"), cost("c", "0")}},
		{name: "markup", policy: policy(byDefault(Markup, func(r *Rule) { r.Rate = "0.2" })), lines: []Line{cost("a", "100"), cost("b", "33.33")}},
		{name: "target_margin", policy: policy(byDefault(TargetMargin, func(r *Rule) { r.Margin = "0.3" })), lines: []Line{cost("a", "10"), cost("b", "7.77")}},
		{name: "unit_price_included", policy: policy(byDefault(UnitPrice, func(r *Rule) { r.Price, r.Included = Price{Amount: "12.5", Per: 1}, "1" })), lines: []Line{used("a", "3.3"), used("b", "0.4")}},
		{name: "unit_price_per_thousand", policy: policy(byDefault(UnitPrice, func(r *Rule) { r.Price = Price{Amount: "7", Per: 1000} })), lines: []Line{used("a", "1234.567")}},
		{name: "unit_price_per_million", policy: policy(byDefault(UnitPrice, func(r *Rule) { r.Price = Price{Amount: "333", Per: 1000000} })), lines: []Line{used("a", "98765.4321"), used("b", "1")}},
		{name: "graduated", policy: policy(byDefault(Graduated, func(r *Rule) { r.Tiers, r.Included = pinTiers(), "10" })), lines: []Line{used("a", "7777.7777"), used("b", "12.5")}},
		{name: "graduated_first_tier", policy: policy(byDefault(Graduated, func(r *Rule) { r.Tiers = pinTiers() })), lines: []Line{used("a", "33.3333")}},
		{name: "volume", policy: policy(byDefault(Volume, func(r *Rule) { r.Tiers = pinTiers() })), lines: []Line{used("a", "4000"), used("b", "0.0007")}},
		{name: "volume_top_tier", policy: policy(byDefault(Volume, func(r *Rule) { r.Tiers, r.Included = pinTiers(), "2.5" })), lines: []Line{used("a", "123456.789")}},
		{name: "flat", policy: policy(Rule{ID: "flat", Level: SKU, Key: "sku-1", Type: Flat, Amount: "5000"}, byDefault(PassThrough, nil)),
			lines: []Line{{ID: "a", Class: CSPUsage, SKU: "sku-1", Currency: "KRW"}, {ID: "b", Class: CSPUsage, SKU: "sku-1", Currency: "KRW"}, cost("c", "9")}},
		{name: "discounts", policy: policy(byDefault(Markup, func(r *Rule) {
			r.Rate, r.Discounts = "0.1", []Discount{{Percent: "0.15"}, {Fixed: "100"}, {Percent: "0.333"}}
		})), lines: []Line{cost("a", "1234"), cost("b", "55.55")}},
		{name: "discount_above_left", policy: policy(byDefault(PassThrough, func(r *Rule) { r.Discounts = []Discount{{Fixed: "30"}, {Percent: "0.5"}} })), lines: []Line{cost("a", "25")}},
		{name: "minimum", policy: policy(byDefault(UnitPrice, func(r *Rule) { r.Price, r.Minimum, r.Maximum = Price{Amount: "3", Per: 1}, "500", "600" })), lines: []Line{used("a", "10")}},
		{name: "maximum", policy: policy(byDefault(UnitPrice, func(r *Rule) { r.Price, r.Minimum, r.Maximum = Price{Amount: "3", Per: 1}, "500", "600" })), lines: []Line{used("a", "1000")}},
		{name: "negative_costs", policy: policy(byDefault(Markup, func(r *Rule) { r.Rate = "0.25" })), lines: []Line{cost("a", "-10.5"), cost("b", "40"), cost("c", "-0.75")}},
		{name: "quantum_small", policy: pinMode("half_up", "0.0001", byDefault(TargetMargin, func(r *Rule) { r.Margin = "0.3" })), lines: []Line{cost("a", "10"), cost("b", "-1.2345")}},
		{name: "quantum_small_tie", policy: pinMode("half_even", "0.0001", byDefault(Markup, func(r *Rule) { r.Rate = "0.5" })), lines: []Line{cost("a", "1.0001"), cost("b", "1.0003")}},
		{name: "held", policy: policy(byDefault(UnitPrice, func(r *Rule) { r.Price = Price{Amount: "1", Per: 1} })), lines: []Line{used("a", "5"), cost("b", "7")}},
		{name: "levels", policy: policy(Rule{ID: "s", Level: SKU, Key: "k", Type: Markup, Rate: "0.05"}, Rule{ID: "v", Level: Service, Key: "svc", Type: UnitPrice, Price: Price{Amount: "0.75", Per: 1}},
			Rule{ID: "g", Level: Group, Key: "grp", Type: TargetMargin, Margin: "0.125"}),
			lines: []Line{{ID: "a", Class: CSPUsage, SKU: "k", Cost: "19.99", Currency: "KRW"}, {ID: "b", Class: CSPUsage, Service: "svc", Quantity: "13", Currency: "KRW"},
				{ID: "c", Class: Licence, Group: "grp", Cost: "71", Currency: "KRW"}, {ID: "d", Class: Other, Cost: "1", Currency: "KRW"}}},
	}
	for _, mode := range []string{"toward_zero", "away_from_zero", "floor", "ceiling", "half_up", "half_even"} {
		cases = append(cases,
			pinCase{name: mode + "_ties", policy: pinMode(mode, "1", byDefault(PassThrough, func(r *Rule) { r.Discounts = []Discount{{Percent: "0.5"}} })),
				lines: []Line{cost("a", "2.5"), cost("b", "-3.5"), cost("c", "-1")}},
			pinCase{name: mode + "_fractions", policy: pinMode(mode, "0.01", byDefault(TargetMargin, func(r *Rule) { r.Margin, r.Discounts = "0.7", []Discount{{Percent: "0.125"}} })),
				lines: []Line{cost("a", "1.01"), cost("b", "-2.345"), cost("c", "0.071")}},
		)
	}
	return cases
}

var pinned = map[string]string{
	"pass_through":             "104 048d9bf741c4f237e363c4a8d17d76f24ea5bdf08b85720f0cc6bdf879da6d15",
	"markup":                   "160 f54cd2c8d52091853f4cf42c2386f1f94c5c909f2f69e9f4c0d9254572a58fda",
	"target_margin":            "25 164e2a2585a5eecfa35a6735cd7ff94a7983cd33351c54cf25eae36c390d90af",
	"unit_price_included":      "34 b1c131b9e45b879cbc23614ec2e8a77f429095634f486d37a9d3beaa0817c218",
	"unit_price_per_thousand":  "9 11d4f28714663b0e8cd9885388dbaedb18a28512fc147e09ed405560a6680a06",
	"unit_price_per_million":   "33 740d85c60a63385e9bd18dd6c8c9705e0c09cad352337e408e190e450ad86016",
	"graduated":                "10052 879f9eb201f101ce9d5a817872ad07e5efdfb9f56b77667f2dbe238b0563af04",
	"graduated_first_tier":     "67 0b3a86c9199bcb5eb21435845fddf39e4ab3a0637e186512da3627f886f5ab07",
	"volume":                   "6000 4dd2918054b2b23d171e134ed4c3e10341ebef771e7b000d6cec77596f51dfc9",
	"volume_top_tier":          "111109 c52b3531abc63c0db67f743598e311c0264dcd9bd24e7cdc6ede4ef77f17c0fe",
	"flat":                     "5009 0d10ec96846859d5d1ae2b69402de836178f3b1ef8ab9fb8d3233ad2b6038966",
	"discounts":                "738 a98fb9e1a2d981ef1e96eaff37e7b2a840cf4035284b066500a67b9f11c0644c",
	"discount_above_left":      "0 151dd865df92388ad7c074b6d98a74c2aec1c79d419c24408a4d42a27ceda44c",
	"minimum":                  "500 80ec90d4ea9119a6888639efcdf8431bcfd9ea9e846e8521954f3be045a9c245",
	"maximum":                  "600 f03769d2a500a47f17a78ee175afafa432ede3adad370e326447aaad4f02f34d",
	"negative_costs":           "39 1283950a26b9e9a4f143e0e33ff769ff9d89d9a1bad7fb2785cccd1e158220aa",
	"quantum_small":            "13.0512 c75329a0cb63a05cdd45f709ef4e814ff374689f8d9037ae773d458e91d9ff24",
	"quantum_small_tie":        "3.0006 e58b4e8b060f52bd01c9f10662ec70ddd4906e6dd94240c262627b9cfe90680a",
	"held":                     "0 a35cd01b8749fb3282b391d8f9e828615fb70126defc0615a74433bd383fb986",
	"levels":                   "112 60c1038dca764dfe68cbab2f7564c3c92e525d8f446a3d0861ab684d0941900a",
	"toward_zero_ties":         "-3 721f0454d347293891dd3f83a32662bd9cd7943a2082a3a4825646c053519ebb",
	"toward_zero_fractions":    "0.81 a7a6aaebe2e1195ec5080bfb39c3fa438812db2e9cd1f5ebbac5e44d3a783733",
	"away_from_zero_ties":      "-4 0945896878fb78a3631b609cb2eeb1880b9ae71c3477e53983c9166319e6bca1",
	"away_from_zero_fractions": "0.8 f683df4334eda73bbec9a82d5bb15b5db0969511b4367180411faf5c2811de9b",
	"floor_ties":               "-4 815ce87bc7b65d5ede84ad034f7779fd81ea2b86159e77aeb0feb5ea517e6801",
	"floor_fractions":          "0.8 bd88faa507c82d7aa3b245226478003c536d8658fb71540d1f5cd375aae7450b",
	"ceiling_ties":             "-3 1c3089c592af359776663e97c87a1e385493f68bf7aa247497a22ca7fb2da859",
	"ceiling_fractions":        "0.81 b43185b15ceac4d6ad846f39d5fbe05bb4648e66a4d884347209e5c0f2feb829",
	"half_up_ties":             "-4 3681123de2f375b289a174f0c5f954258cc0bcdfcbb1f1c9aff2db730b2f0ddb",
	"half_up_fractions":        "0.8 061b13652f77549b9661503473731a6307471934216bebf8566053586cfe7f1c",
	"half_even_ties":           "-3 89b6ba503016bed0e1c8929daf874400d058d6e6d2f6eb5b1e0b62bae57976f4",
	"half_even_fractions":      "0.81 b0871b49bad33aa671f4b7816cf3086d2e41daef0a9670d2842af81887303e21",
}

func TestResultsArePinned(t *testing.T) {
	cases := pinCases()
	if len(cases) != len(pinned) {
		t.Fatalf("%d cases, %d pins", len(cases), len(pinned))
	}
	for _, each := range cases {
		out := rate(t, each.policy, each.lines...)
		encoded, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(encoded)
		if got := out.Total + " " + hex.EncodeToString(sum[:]); got != pinned[each.name] {
			t.Errorf("%s: %s", each.name, got)
		}
	}
}
