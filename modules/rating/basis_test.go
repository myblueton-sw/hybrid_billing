package rating

import (
	"encoding/json"
	"strings"
	"testing"
)

func feeRule(id string, level Level, key, rate string) Rule {
	return Rule{ID: id, Level: level, Key: key, Type: BasisFee, Rate: rate, BasisClasses: []Class{CSPUsage}}
}

func direct(rules ...Rule) Policy {
	made := policy(rules...)
	made.Path, made.Eligible = Direct, nil
	return made
}

func basisOf(out Result) string {
	var parts []string
	for _, each := range out.Basis {
		parts = append(parts, each.Line+":"+each.Rule)
	}
	return strings.Join(parts, " ")
}

func TestAFeeOnTheCSPUsageOfADirectContract(t *testing.T) {
	out := rate(t, direct(feeRule("fee", Default, "", "0.1")), cost("l1", "600000"), cost("l2", "400000"))
	if charges(out) != "fee/basis_fee/-=100000" || out.Total != "100000" || basisOf(out) != "l1:fee l2:fee" || len(out.Excluded) != 0 || len(out.Exclusions) != 0 || !out.NoRuleHeld {
		t.Fatalf("the example: %s %s %s %v %v", charges(out), out.Total, basisOf(out), out.Excluded, out.NoRuleHeld)
	}
	if got := steps(out, "fee"); got != "basis_costs(;)=1000000 base(1000000;0.1)=100000 base_amount(100000;1)=100000 total(;)=100000 | 100000" {
		t.Fatalf("the trace: %s", got)
	}
}

func TestTheBasisIsRoundedOnceAndNetted(t *testing.T) {
	out := rate(t, direct(feeRule("fee", Default, "", "0.5")), cost("l1", "1"), cost("l2", "1"), cost("l3", "1"))
	if charges(out) != "fee/basis_fee/-=2" {
		t.Fatalf("rounded once: %s", charges(out))
	}
	out = rate(t, direct(feeRule("fee", Default, "", "0.1")), cost("l1", "1000"), cost("l2", "-400"))
	if charges(out) != "fee/basis_fee/-=60" || basisOf(out) != "l1:fee l2:fee" {
		t.Fatalf("a credit in the basis: %s %s", charges(out), basisOf(out))
	}
	credit := cost("l2", "-400")
	credit.Usage = "u1"
	first := cost("l1", "1000")
	first.Usage = "u1"
	out = rate(t, direct(feeRule("fee", Default, "", "0.1")), first, credit)
	if charges(out) != "fee/basis_fee/-=60" || basisOf(out) != "l1:fee" || len(out.Netted) != 1 || out.Netted[0] != (Netted{Line: "l2", Into: "l1"}) {
		t.Fatalf("a netted usage in the basis: %s %s %v", charges(out), basisOf(out), out.Netted)
	}
	out = rate(t, direct(feeRule("fee", Default, "", "0.1")), cost("l1", "0"), cost("l2", "4"))
	if charges(out) != "" || out.Total != "0" || basisOf(out) != "l1:fee l2:fee" || !out.NoRuleHeld {
		t.Fatalf("a fee of zero: %s %s %s", charges(out), out.Total, basisOf(out))
	}
	out = rate(t, direct(alter(feeRule("fee", Default, "", "0.1"), func(r *Rule) { r.Minimum = "5" })), cost("l1", "100"), cost("l2", "-100"))
	if charges(out) != "fee/minimum_top_up/-=5" || basisOf(out) != "l1:fee l2:fee" || !out.NoRuleHeld || len(out.Excluded) != 0 {
		t.Fatalf("a basis of zero: %s %s %s", charges(out), basisOf(out), excluded(out))
	}
}

func TestANegativeOrUnknownBasisHolds(t *testing.T) {
	out := rate(t, direct(feeRule("fee", Default, "", "0.1")), cost("l1", "100"), cost("l2", "-300"))
	if charges(out) != "" || out.Total != "0" || basisOf(out) != "" || excluded(out) != "l1:rule_held l2:rule_held" || out.NoRuleHeld {
		t.Fatalf("a negative basis: %s %s %s %v", charges(out), basisOf(out), excluded(out), out.NoRuleHeld)
	}
	if got := steps(out, "fee"); got != "held(;negative_basis)=-200 | 0" {
		t.Fatalf("the hold: %s", got)
	}
	out = rate(t, direct(feeRule("fee", Default, "", "0.1")), cost("l1", "100"), cost("l2", ""))
	if charges(out) != "" || basisOf(out) != "" || excluded(out) != "l1:rule_held l2:cost_not_known" || out.NoRuleHeld {
		t.Fatalf("an unknown cost: %s %s %s", charges(out), basisOf(out), excluded(out))
	}
}

func TestBoundsAndDiscountsOnAFee(t *testing.T) {
	lines := []Line{cost("l1", "1000"), cost("l2", "-400")}
	for _, each := range []struct {
		apply func(*Rule)
		want  string
	}{
		{func(r *Rule) { r.Minimum = "100" }, "fee/basis_fee/-=60 fee/minimum_top_up/-=40 | 100"},
		{func(r *Rule) { r.Maximum = "50" }, "fee/basis_fee/-=60 fee/maximum_cap/-=-10 | 50"},
		{func(r *Rule) { r.Discounts = []Discount{{Percent: "0.5"}, {Fixed: "10"}} }, "fee/basis_fee/-=60 fee/discount/-=-30 fee/discount/-=-10 | 20"},
	} {
		out := rate(t, direct(alter(feeRule("fee", Default, "", "0.1"), each.apply)), lines...)
		if got := charges(out) + " | " + out.Total; got != each.want || basisOf(out) != "l1:fee l2:fee" {
			t.Fatalf("got %s, want %s", got, each.want)
		}
	}
}

func TestClassesAroundAFee(t *testing.T) {
	fee := Line{ID: "l3", Class: ServiceFee, Cost: "50", Currency: "KRW"}
	sold := Line{ID: "l4", Class: ServiceFee, SKU: "k1", Cost: "50", Currency: "KRW"}
	used := Line{ID: "l5", Class: CSPUsage, SKU: "k1", Cost: "70", Currency: "KRW"}
	other := Line{ID: "l6", Class: Licence, Cost: "9", Currency: "KRW"}
	out := rate(t, direct(feeRule("fee", Default, "", "0.1"), marked("sku", SKU, "k1", "0.2")), cost("l1", "100"), fee, sold, used, other)
	if charges(out) != "fee/basis_fee/-=10 sku/rated/l4=60" || basisOf(out) != "l1:fee" || excluded(out) != "l3:class_not_eligible l5:class_not_eligible l6:class_not_eligible" {
		t.Fatalf("classes: %s %s %s", charges(out), basisOf(out), excluded(out))
	}
	out = rate(t, direct(feeRule("whole", Contract, "", "0.1"), feeRule("grp", Group, "g1", "0.5")), cost("l1", "100"), Line{ID: "l2", Class: CSPUsage, Group: "g1", Cost: "100", Currency: "KRW"})
	if charges(out) != "whole/basis_fee/-=20" || basisOf(out) != "l1:whole l2:whole" {
		t.Fatalf("a contract-level fee: %s %s", charges(out), basisOf(out))
	}
}

func TestRefusalsOfAFee(t *testing.T) {
	profile := profileOf(t, 12, 4, 14)
	if _, err := Compile(profile, testLimits(), direct(feeRule("fee", Default, "", "0.1"))); err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string]Policy{
		"under resale":                 policy(feeRule("fee", Default, "", "0.1")),
		"service fees as a basis":      direct(alter(feeRule("fee", Default, "", "0.1"), func(r *Rule) { r.BasisClasses = []Class{ServiceFee} })),
		"licences as a basis":          direct(alter(feeRule("fee", Default, "", "0.1"), func(r *Rule) { r.BasisClasses = []Class{Licence} })),
		"an unknown class":             direct(alter(feeRule("fee", Default, "", "0.1"), func(r *Rule) { r.BasisClasses = []Class{"usage"} })),
		"a basis class twice":          direct(alter(feeRule("fee", Default, "", "0.1"), func(r *Rule) { r.BasisClasses = []Class{CSPUsage, CSPUsage} })),
		"no basis class":               direct(alter(feeRule("fee", Default, "", "0.1"), func(r *Rule) { r.BasisClasses = nil })),
		"no rate":                      direct(alter(feeRule("fee", Default, "", "0.1"), func(r *Rule) { r.Rate = "" })),
		"a negative rate":              direct(alter(feeRule("fee", Default, "", "0.1"), func(r *Rule) { r.Rate = "-0.1" })),
		"an included quantity":         direct(alter(feeRule("fee", Default, "", "0.1"), func(r *Rule) { r.Included = "5" })),
		"a margin":                     direct(alter(feeRule("fee", Default, "", "0.1"), func(r *Rule) { r.Margin = "0.1" })),
		"an amount":                    direct(alter(feeRule("fee", Default, "", "0.1"), func(r *Rule) { r.Amount = "5" })),
		"a price":                      direct(alter(feeRule("fee", Default, "", "0.1"), func(r *Rule) { r.Price = Price{Amount: "1", Per: 1} })),
		"basis classes on a markup":    direct(alter(marked("m", Default, "", "0.1"), func(r *Rule) { r.BasisClasses = []Class{CSPUsage} })),
		"a template fee at SKU level":  direct(alter(feeRule("fee", SKU, "k1", "0.1"), func(r *Rule) { r.Source = FromTemplate })),
		"a malformed rate":             direct(alter(feeRule("fee", Default, "", "0.1"), func(r *Rule) { r.Rate = "10%" })),
		"a fee with a formula":         direct(alter(feeRule("fee", Default, "", "0.1"), func(r *Rule) { r.Formula = &FormulaRef{Set: "s", Target: "t", Revision: 1, Digest: "d"} })),
		"basis classes on a pass-thru": direct(alter(byDefault(PassThrough, nil), func(r *Rule) { r.BasisClasses = []Class{CSPUsage} })),
	} {
		_, err := Compile(profile, testLimits(), p)
		wantErr(t, err, ErrInvalid, name)
	}
}

func TestAFeeComposesAndEncodes(t *testing.T) {
	contract := direct(marked("sku", SKU, "k1", "0.2"))
	template := direct(feeRule("t-fee", Default, "", "0.1"))
	made, err := Compose(contract, template)
	if err != nil {
		t.Fatal(err)
	}
	made.Rules[1].BasisClasses[0] = Licence
	if template.Rules[0].BasisClasses[0] != CSPUsage {
		t.Fatal("the composed policy shares basis classes with the template")
	}
	made.Rules[1].BasisClasses[0] = CSPUsage
	out := rate(t, made, cost("l1", "300"))
	if charges(out) != "t-fee/basis_fee/-=30" || basisOf(out) != "l1:t-fee" || !strings.HasPrefix(steps(out, "t-fee"), "source(;)=template basis_costs(;)=300") {
		t.Fatalf("a composed fee: %s %s %s", charges(out), basisOf(out), steps(out, "t-fee"))
	}
	plain := rate(t, policy(byDefault(PassThrough, nil)), cost("l1", "300"))
	for _, value := range []any{plain, policy(byDefault(PassThrough, nil))} {
		encoded, _ := json.Marshal(value)
		if strings.Contains(string(encoded), `"Basis":[`) || strings.Contains(string(encoded), `"Basis":null`) || strings.Contains(string(encoded), "BasisClasses") {
			t.Fatalf("an encoding without a fee changed: %s", encoded)
		}
	}
	encoded, _ := json.Marshal(out)
	if !strings.Contains(string(encoded), `"Basis":[{"Line":"l1","Rule":"t-fee"}]`) {
		t.Fatalf("the basis list: %s", encoded)
	}
}

func shareFee(id string, level Level, rate string) Rule {
	return alter(feeRule(id, level, "", rate), func(r *Rule) { r.BasisClasses = []Class{PoolShare} })
}

func share(id, amount string) Line {
	return Line{ID: id, Class: PoolShare, Cost: amount, Currency: "KRW"}
}

func TestAFeeOnAPoolShare(t *testing.T) {
	out := rate(t, direct(shareFee("fee", Default, "0.1")), share("s1", "720000"))
	if charges(out) != "fee/basis_fee/-=72000" || out.Total != "72000" || basisOf(out) != "s1:fee" || len(out.Excluded) != 0 || !out.NoRuleHeld {
		t.Fatalf("the example: %s %s %s %v", charges(out), out.Total, basisOf(out), excluded(out))
	}
	if got := steps(out, "fee"); got != "basis_costs(;)=720000 base(720000;0.1)=72000 base_amount(72000;1)=72000 total(;)=72000 | 72000" {
		t.Fatalf("the trace: %s", got)
	}
	out = rate(t, direct(shareFee("fee", Default, "0.1")), share("s1", "720000"), share("s2", "240000"), cost("l1", "500"))
	if charges(out) != "fee/basis_fee/-=96000" || basisOf(out) != "s1:fee s2:fee" || excluded(out) != "l1:class_not_eligible" {
		t.Fatalf("usage beside shares: %s %s %s", charges(out), basisOf(out), excluded(out))
	}
	out = rate(t, direct(feeRule("fee", Default, "", "0.1")), share("s1", "720000"), cost("l1", "500"))
	if charges(out) != "fee/basis_fee/-=50" || basisOf(out) != "l1:fee" || excluded(out) != "s1:class_not_eligible" {
		t.Fatalf("a share beside a usage fee: %s %s %s", charges(out), basisOf(out), excluded(out))
	}
}

func TestAPoolShareUnderAnyOtherRuleIsNotEligible(t *testing.T) {
	sku := share("s2", "100")
	sku.SKU = "k1"
	for name, p := range map[string]Policy{
		"a resale markup":          policy(marked("m", Default, "", "0.1")),
		"a resale pass-through":    policy(byDefault(PassThrough, nil)),
		"a resale markup on a SKU": policy(byDefault(PassThrough, nil), marked("sku", SKU, "k1", "0.2")),
		"a direct markup":          direct(marked("m", Default, "", "0.1")),
		"a direct usage fee":       direct(feeRule("fee", Default, "", "0.1")),
		"a direct markup on a SKU": direct(shareFee("fee", Contract, "0.1"), marked("sku", SKU, "k1", "0.2")),
	} {
		out := rate(t, p, share("s1", "100"), sku)
		want := "s1:class_not_eligible s2:class_not_eligible"
		if name == "a direct markup on a SKU" {
			want = "s2:class_not_eligible"
		}
		if excluded(out) != want {
			t.Fatalf("%s: %s %s", name, excluded(out), charges(out))
		}
		for _, charge := range out.Charges {
			if charge.Line != "" {
				t.Fatalf("%s: a share charged as a line: %s", name, charges(out))
			}
		}
	}
}

func TestPoolShareRefusals(t *testing.T) {
	profile := profileOf(t, 12, 4, 14)
	if _, err := Compile(profile, testLimits(), direct(shareFee("fee", Default, "0.1"))); err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string]Policy{
		"eligible under resale":      alter(policy(marked("m", Default, "", "0.1")), func(p *Policy) { p.Eligible = []Class{CSPUsage, PoolShare} }),
		"only eligible under resale": alter(policy(marked("m", Default, "", "0.1")), func(p *Policy) { p.Eligible = []Class{PoolShare} }),
		"eligible under direct":      alter(direct(shareFee("fee", Default, "0.1")), func(p *Policy) { p.Eligible = []Class{PoolShare} }),
		"mixed with usage":           direct(alter(shareFee("fee", Default, "0.1"), func(r *Rule) { r.BasisClasses = []Class{CSPUsage, PoolShare} })),
		"mixed the other way":        direct(alter(shareFee("fee", Default, "0.1"), func(r *Rule) { r.BasisClasses = []Class{PoolShare, CSPUsage} })),
		"a share basis twice":        direct(alter(shareFee("fee", Default, "0.1"), func(r *Rule) { r.BasisClasses = []Class{PoolShare, PoolShare} })),
		"a share fee under resale":   policy(shareFee("fee", Default, "0.1")),
		"shares on a markup":         direct(alter(marked("m", Default, "", "0.1"), func(r *Rule) { r.BasisClasses = []Class{PoolShare} })),
	} {
		_, err := Compile(profile, testLimits(), p)
		wantErr(t, err, ErrInvalid, name)
	}
}
