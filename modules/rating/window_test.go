package rating

import (
	"encoding/json"
	"strings"
	"testing"
)

var september = Period{From: "2026-09-01", To: "2026-10-01"}

var straddle = Period{From: "2026-09-15", To: "2026-10-15"}

func dated(rule Rule, from, to string) Rule {
	rule.ID, rule.From, rule.To = rule.ID+"-"+from+"-"+to, from, to
	return rule
}

func TestAPriceAppliesOnlyInItsWindow(t *testing.T) {
	p := policy(dated(marked("sku", SKU, "k1", "0.1"), "", "2026-10-01"), dated(marked("sku", SKU, "k1", "0.2"), "2026-10-01", ""), marked("service", Service, "s1", "0.5"), marked("rest", Default, "", "0.9"))
	line := Line{ID: "l1", Class: CSPUsage, SKU: "k1", Service: "s1", Cost: "100", Currency: "KRW"}
	if got := charges(rateIn(t, p, september, line)); got != "sku--2026-10-01/rated/l1=110" {
		t.Fatalf("September: %s", got)
	}
	if got := charges(rateIn(t, p, october, line)); got != "sku-2026-10-01-/rated/l1=120" {
		t.Fatalf("October: %s", got)
	}
	out := rateIn(t, p, straddle, line, Line{ID: "l2", Class: CSPUsage, Service: "s1", Cost: "10", Currency: "KRW"})
	if charges(out) != "service/rated/l2=15" || excluded(out) != "l1:price_not_effective" || len(out.Exclusions) != 1 || out.Exclusions[0] != (Count{Reason: PriceNotEffective, Lines: 1}) || !out.NoRuleHeld {
		t.Fatalf("a period across the change falls through to nothing: %s %s %v", charges(out), excluded(out), out.Exclusions)
	}
	ended := policy(dated(marked("sku", SKU, "k1", "0.1"), "2026-01-01", "2026-10-01"), marked("rest", Default, "", "0.9"))
	if got := excluded(rateIn(t, ended, october, line)); got != "l1:price_not_effective" {
		t.Fatalf("an ended price: %s", got)
	}
	if got := excluded(rateIn(t, ended, Period{From: "2025-12-01", To: "2026-01-01"}, line)); got != "l1:price_not_effective" {
		t.Fatalf("a price not yet started: %s", got)
	}
	for _, level := range []Level{Contract, Default} {
		keyless := policy(dated(marked("all", level, "", "0.1"), "", "2026-10-01"), dated(marked("all", level, "", "0.3"), "2026-10-01", ""))
		if got := charges(rateIn(t, keyless, october, cost("l1", "100"))); got != "all-2026-10-01-/rated/l1=130" {
			t.Fatalf("%s in October: %s", level, got)
		}
		if got := excluded(rateIn(t, keyless, straddle, cost("l1", "100"))); got != "l1:price_not_effective" {
			t.Fatalf("%s across the change: %s", level, got)
		}
	}
	tokens := alter(policy(dated(Rule{ID: "token", Level: SKU, Key: "gpt-4o", Type: UnitPrice, Price: Price{Amount: "2.5", Per: 1000000}}, "", "2026-10-01"), dated(Rule{ID: "token", Level: SKU, Key: "gpt-4o", Type: UnitPrice, Price: Price{Amount: "3", Per: 1000000}}, "2026-10-01", "")), func(p *Policy) { p.Quantum = "0.01" })
	used := Line{ID: "l1", Class: CSPUsage, SKU: "gpt-4o", Quantity: "3000000", Currency: "KRW"}
	if got := charges(rateIn(t, tokens, september, used)) + " " + charges(rateIn(t, tokens, october, used)); got != "token--2026-10-01/rated/l1=7.5 token-2026-10-01-/rated/l1=9" {
		t.Fatalf("AUD-AR-04 token prices per 1,000,000: %s", got)
	}
}

func TestWindowsAndClassesAndFees(t *testing.T) {
	p := policy(dated(marked("sku", SKU, "k1", "0.1"), "2026-10-01", ""))
	p.Eligible = []Class{CSPUsage}
	out := rateIn(t, p, september, Line{ID: "l1", Class: Licence, SKU: "k1", Cost: "1", Currency: "KRW"}, Line{ID: "l2", Class: CSPUsage, SKU: "k1", Cost: "1", Currency: "KRW"})
	if excluded(out) != "l1:class_not_eligible l2:price_not_effective" {
		t.Fatalf("the class test before the window: %s", excluded(out))
	}
	fee := direct(dated(feeRule("fee", Default, "", "0.1"), "2026-10-01", ""))
	out = rateIn(t, fee, september, cost("l1", "100"), Line{ID: "l2", Class: ServiceFee, Cost: "5", Currency: "KRW"})
	if excluded(out) != "l1:price_not_effective l2:class_not_eligible" || len(out.Basis) != 0 {
		t.Fatalf("a fee on a basis out of its window: %s", excluded(out))
	}
	if out = rateIn(t, fee, october, cost("l1", "100")); charges(out) != "fee-2026-10-01-/basis_fee/-=10" || basisOf(out) != "l1:fee-2026-10-01-" {
		t.Fatalf("a fee on a basis in its window: %s", charges(out))
	}
}

func TestRefusalsOfWindows(t *testing.T) {
	profile := profileOf(t, 12, 4, 14)
	base := marked("sku", SKU, "k1", "0.1")
	for name, p := range map[string]Policy{
		"overlapping windows":         policy(dated(base, "", "2026-11-01"), dated(base, "2026-10-01", "")),
		"an open rule beside windows": policy(base, dated(base, "2026-10-01", "")),
		"two open rules":              policy(base, alter(base, func(r *Rule) { r.ID = "other" })),
		"a window inside another":     policy(dated(base, "2026-01-01", "2027-01-01"), dated(base, "2026-10-01", "2026-11-01")),
		"two contract windows":        policy(dated(marked("c", Contract, "", "0.1"), "", "2026-11-01"), dated(marked("c", Contract, "", "0.2"), "2026-10-01", "")),
		"a malformed day":             policy(dated(base, "2026-10-1", "")),
		"a day that does not exist":   policy(dated(base, "", "2026-09-31")),
		"a start after the end":       policy(dated(base, "2026-11-01", "2026-10-01")),
		"an empty window":             policy(dated(base, "2026-10-01", "2026-10-01")),
		"a window on inclusions":      policy(dated(flatWith("rack", Group, "g1", "5", Inclusion{Level: Service, Key: "power"}), "2026-10-01", "")),
		"an inclusion beside windows": policy(flatWith("rack", Contract, "", "5", Inclusion{Level: Service, Key: "power"}), dated(marked("c", Contract, "", "0.1"), "2026-10-01", "")),
	} {
		_, err := Compile(profile, testLimits(), p)
		wantErr(t, err, ErrInvalid, name)
	}
	compiled, err := Compile(profile, testLimits(), policy(dated(base, "2026-10-01", "")))
	if err != nil {
		t.Fatal(err)
	}
	_, err = compiled.Rate([]Line{cost("l1", "1")})
	wantErr(t, err, ErrInvalid, "Rate with windows")
	if _, err = compiled.RateIn(october, []Line{cost("l1", "1")}); err != nil {
		t.Fatal(err)
	}
}

func TestWindowsComposeAndEncode(t *testing.T) {
	template := policy(dated(marked("t-group", Group, "g1", "0.1"), "", "2026-10-01"), dated(marked("t-group", Group, "g1", "0.3"), "2026-10-01", ""), dated(marked("t-rest", Default, "", "0.5"), "2026-10-01", ""))
	contract := policy(marked("c-rest", Default, "", "0.2"))
	made, err := Compose(contract, template)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, rule := range made.Rules {
		got = append(got, rule.ID+"["+rule.From+","+rule.To+")")
	}
	if strings.Join(got, " ") != "c-rest[,) t-group--2026-10-01[,2026-10-01) t-group-2026-10-01-[2026-10-01,)" {
		t.Fatalf("a contract rule shadows every window of a template place: %v", got)
	}
	line := Line{ID: "l1", Class: CSPUsage, Group: "g1", Cost: "100", Currency: "KRW"}
	if got := charges(rateIn(t, made, october, line)); got != "t-group-2026-10-01-/rated/l1=130" {
		t.Fatalf("a composed window: %s", got)
	}
	encoded, _ := json.Marshal(policy(marked("sku", SKU, "k1", "0.1")))
	if strings.Contains(string(encoded), `"From"`) || strings.Contains(string(encoded), `"To"`) {
		t.Fatalf("a rule without a window: %s", encoded)
	}
}
