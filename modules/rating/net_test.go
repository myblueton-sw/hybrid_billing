package rating

import (
	"encoding/json"
	"strings"
	"testing"
)

func keyed(line Line, key string) Line {
	line.Usage = key
	return line
}

func netted(out Result) string {
	var parts []string
	for _, each := range out.Netted {
		parts = append(parts, each.Line+">"+each.Into)
	}
	return strings.Join(parts, " ")
}

func TestACostAndItsReversalOfOneUsageNetToZero(t *testing.T) {
	markup := policy(byDefault(Markup, func(r *Rule) { r.Rate = "0.2" }))
	margin := policy(byDefault(TargetMargin, func(r *Rule) { r.Margin = "0.2" }))
	for name, p := range map[string]Policy{"markup": markup, "margin": margin} {
		out := rate(t, p, keyed(cost("a", "100"), "u1"), keyed(cost("b", "-100"), "u1"))
		if charges(out) != "default/rated/a=0" || out.Total != "0" || netted(out) != "b>a" || excluded(out) != "" || out.Lines != 2 || !out.NoRuleHeld {
			t.Fatalf("%s: %s | %s | %s", name, charges(out), out.Total, netted(out))
		}
	}
	out := rate(t, markup, keyed(cost("a", "100"), "u1"), keyed(cost("b", "-100"), "u1"), keyed(cost("c", "30"), "u1"))
	if charges(out) != "default/rated/a=36" || netted(out) != "b>a c>a" {
		t.Fatalf("100, -100 and 30 under a markup of 20%%: %s", charges(out))
	}
	tenth := alter(margin, func(p *Policy) { p.Quantum = "0.1" })
	if out := rate(t, tenth, keyed(cost("a", "100"), "u1"), keyed(cost("b", "-100"), "u1"), keyed(cost("c", "30"), "u1")); charges(out) != "default/rated/a=37.5" {
		t.Fatalf("100, -100 and 30 under a target margin of 20%%: %s", charges(out))
	}
	if out := rate(t, markup, cost("a", "100"), cost("b", "-100")); out.Total != "20" || out.Netted != nil {
		t.Fatalf("lines without a usage key are not netted: %s", out.Total)
	}
	if out := rate(t, markup, keyed(cost("a", "100"), "u1"), keyed(cost("b", "-100"), "u2")); out.Total != "20" || out.Netted != nil {
		t.Fatalf("lines of different usages are not netted: %s", out.Total)
	}
	if out := rate(t, markup, keyed(cost("a", "50"), "u1"), keyed(cost("b", "-80"), "u1")); charges(out) != "default/passed_at_cost/a=-30" || out.Total != "-30" {
		t.Fatalf("a net credit is passed at cost: %s", charges(out))
	}
}

func TestQuantitiesOfOneUsageNet(t *testing.T) {
	units := policy(byDefault(UnitPrice, func(r *Rule) { r.Price = Price{Amount: "3", Per: 1} }))
	if out := rate(t, units, keyed(used("a", "10"), "u1"), keyed(used("b", "-4"), "u1"), used("c", "2")); charges(out) != "default/rated/a=18 default/rated/c=6" || out.Total != "24" || netted(out) != "b>a" {
		t.Fatalf("10 and -4 net to 6: %s", charges(out))
	}
	out := rate(t, units, keyed(used("a", "5"), "u1"), keyed(used("b", "-7"), "u1"), used("c", "2"))
	if out.NoRuleHeld || out.Charges != nil || excluded(out) != "a:rule_held c:rule_held" || netted(out) != "b>a" || steps(out, "default") != "held(;negative_net)=1 | 0" || out.Total != "0" {
		t.Fatalf("a net quantity below zero holds the rule: %s | %s | %s", charges(out), excluded(out), steps(out, "default"))
	}
	if out := rate(t, units, keyed(used("a", "-1"), "u1")); out.NoRuleHeld || steps(out, "default") != "held(;negative_net)=1 | 0" {
		t.Fatalf("one line of a usage below zero holds: %s", steps(out, "default"))
	}
	if out := rate(t, units, keyed(used("a", "3"), "u1"), keyed(used("b", "-3"), "u1")); charges(out) != "default/rated/a=0" || !out.NoRuleHeld {
		t.Fatalf("a net quantity of zero is rated: %s", charges(out))
	}
	markup := policy(byDefault(Markup, func(r *Rule) { r.Rate = "0.2" }))
	held := rate(t, markup, keyed(alter(cost("a", "10"), func(l *Line) { l.Quantity = "1" }), "u1"), keyed(alter(cost("b", "-10"), func(l *Line) { l.Quantity = "-2" }), "u1"))
	if held.NoRuleHeld || steps(held, "default") != "held(;negative_net)=1 | 0" {
		t.Fatalf("a net quantity below zero holds whatever the type: %s", steps(held, "default"))
	}
}

func TestNettingRefusesAndHolds(t *testing.T) {
	compiled, err := Compile(profileOf(t, 12, 4, 14), testLimits(), policy(byDefault(Markup, func(r *Rule) { r.Rate = "0.2" })))
	if err != nil {
		t.Fatal(err)
	}
	base := keyed(alter(cost("a", "100"), func(l *Line) { l.SKU, l.Service, l.Group, l.Unit = "sku-1", "svc-1", "grp-1", "gb" }), "u1")
	for name, other := range map[string]Line{
		"another class":   alter(base, func(l *Line) { l.Class = Licence }),
		"another SKU":     alter(base, func(l *Line) { l.SKU = "sku-2" }),
		"no SKU":          alter(base, func(l *Line) { l.SKU = "" }),
		"another service": alter(base, func(l *Line) { l.Service = "svc-2" }),
		"another group":   alter(base, func(l *Line) { l.Group = "grp-2" }),
		"another unit":    alter(base, func(l *Line) { l.Unit = "tb" }),
	} {
		other.ID, other.Cost = "b", "-100"
		if _, err := compiled.Rate([]Line{base, other}); err != ErrInvalid {
			t.Fatalf("%s: %v", name, err)
		}
	}
	for name, line := range map[string]Line{
		"a quantity below zero without a usage key": used("a", "-1"),
		"a malformed usage key":                     keyed(cost("a", "1"), "u 1"),
		"a usage key too long":                      keyed(cost("a", "1"), strings.Repeat("u", 129)),
	} {
		if _, err := compiled.Rate([]Line{line}); err != ErrInvalid {
			t.Fatalf("%s: %v", name, err)
		}
	}
	out := rate(t, policy(byDefault(Markup, func(r *Rule) { r.Rate = "0.2" })), keyed(cost("a", "100"), "u1"), keyed(cost("b", ""), "u1"), cost("c", "10"))
	if out.NoRuleHeld || excluded(out) != "a:cost_not_known c:rule_held" || netted(out) != "b>a" {
		t.Fatalf("an unknown member makes the net unknown: %s", excluded(out))
	}
	out = rate(t, policy(byDefault(Markup, func(r *Rule) { r.Rate = "0.2" })), keyed(cost("b", ""), "u1"), keyed(cost("a", "100"), "u1"))
	if excluded(out) != "a:cost_not_known" {
		t.Fatalf("an unknown member that is not the representative: %s", excluded(out))
	}
	units := policy(byDefault(UnitPrice, func(r *Rule) { r.Price = Price{Amount: "3", Per: 1} }))
	if out := rate(t, units, keyed(used("a", "4"), "u1"), keyed(used("b", ""), "u1")); out.NoRuleHeld || excluded(out) != "a:quantity_not_known" {
		t.Fatalf("an unknown quantity makes the net unknown: %s", excluded(out))
	}
	direct := alter(policy(byDefault(Markup, func(r *Rule) { r.Rate = "0.2" })), func(p *Policy) { p.Path, p.Eligible = Direct, nil })
	out = rate(t, direct, keyed(cost("a", "5"), "u1"), keyed(cost("b", "-5"), "u1"))
	if excluded(out) != "a:class_not_eligible" || netted(out) != "b>a" {
		t.Fatalf("a netted line appears once, also when its representative is excluded: %s | %s", excluded(out), netted(out))
	}
}

func TestNettedLinesAppearOnceInOrder(t *testing.T) {
	out := rate(t, policy(byDefault(PassThrough, nil)), keyed(cost("z", "1"), "u2"), keyed(cost("m", "2"), "u1"), keyed(cost("b", "3"), "u2"), keyed(cost("a", "4"), "u1"), cost("c", "5"))
	if netted(out) != "m>a z>b" || charges(out) != "default/rated/a=6 default/rated/b=4 default/rated/c=5" || out.Lines != 5 {
		t.Fatalf("%s | %s", netted(out), charges(out))
	}
}

func TestEncodingsWithoutUsageAreUnchanged(t *testing.T) {
	line, err := json.Marshal(cost("a", "1"))
	if err != nil || strings.Contains(string(line), "Usage") {
		t.Fatal(string(line), err)
	}
	result, err := json.Marshal(rate(t, policy(byDefault(PassThrough, nil)), cost("a", "1")))
	if err != nil || strings.Contains(string(result), "Netted") {
		t.Fatal(string(result), err)
	}
	if !strings.Contains(string(mustJSON(t, keyed(cost("a", "1"), "u1"))), `"Usage":"u1"`) {
		t.Fatal("a usage key is encoded")
	}
}

func mustJSON(t testing.TB, value any) []byte {
	t.Helper()
	out, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestNettingUnderAFormulaPoolUsesTheNet(t *testing.T) {
	out, err := withFormula(t, markupSet("1.1"), keyed(cost("a", "100"), "u1"), keyed(cost("b", "-40"), "u1"))
	if err != nil || out.Total != "66" || charges(out) != "pool/rated/a=66" || netted(out) != "b>a" {
		t.Fatalf("100 and -40 under a formula markup of 1.1: %v %s | %s", err, charges(out), out.Total)
	}
	out, err = withFormula(t, wholeVolume("1000", "2000", "10", "8", "6"), keyed(usage("a", "10", "gb"), "u1"), keyed(usage("b", "-4", "gb"), "u1"), usage("c", "1", "gb"))
	if err != nil || out.Total != "70" || charges(out) != "pool/rated/a=60 pool/rated/c=10" {
		t.Fatalf("10 and -4 under a formula price per gb: %v %s | %s", err, charges(out), out.Total)
	}
	out, err = withFormula(t, markupSet("1.1"), keyed(cost("a", "100"), "u1"), keyed(cost("b", ""), "u1"), cost("c", "10"))
	if err != nil || out.NoRuleHeld || excluded(out) != "a:cost_not_known c:rule_held" {
		t.Fatalf("an unknown member under a formula rule: %v %s", err, excluded(out))
	}
}

func TestTheRepresentativeCarriesTheNetText(t *testing.T) {
	compiled, err := Compile(profileOf(t, 12, 4, 14), testLimits(), policy(byDefault(PassThrough, nil)))
	if err != nil {
		t.Fatal(err)
	}
	var entries []*entry
	for _, line := range []Line{keyed(alter(cost("a", "100"), func(l *Line) { l.Quantity = "3" }), "u1"), keyed(alter(cost("b", "-40.5"), func(l *Line) { l.Quantity = "" }), "u1"), keyed(cost("c", "7"), "u2")} {
		made, formed := compiled.read(line)
		if !formed {
			t.Fatal(line.ID)
		}
		entries = append(entries, made)
	}
	kept, _, err := compiled.net(entries)
	if err != nil || len(kept) != 2 || kept[0].line.Cost != "59.5" || kept[0].line.Quantity != "" || kept[1].line.Cost != "7" {
		t.Fatalf("%v %+v %+v", err, kept[0].line, kept[1].line)
	}
}
