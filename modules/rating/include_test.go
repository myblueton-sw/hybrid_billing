package rating

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func flatWith(id string, level Level, key, amount string, includes ...Inclusion) Rule {
	return Rule{ID: id, Level: level, Key: key, Type: Flat, Amount: amount, Includes: includes}
}

func covered(out Result) string {
	var parts []string
	for _, each := range out.Covered {
		parts = append(parts, each.Line+":"+each.Rule)
	}
	return strings.Join(parts, " ")
}

func TestAFlatFeeCoversWhatItIncludes(t *testing.T) {
	power := Inclusion{Level: Service, Key: "power"}
	p := policy(flatWith("rack", Contract, "", "500", power), marked("gpu", SKU, "gpu1", "0.2"), marked("other", Default, "", "0.5"))
	lines := []Line{
		{ID: "l1", Class: CSPUsage, SKU: "gpu1", Service: "power", Cost: "100", Currency: "KRW"},
		{ID: "l2", Class: CSPUsage, SKU: "gpu1", Service: "compute", Cost: "100", Currency: "KRW"},
		{ID: "l3", Class: CSPUsage, Service: "power", Cost: "40", Currency: "KRW"},
		cost("l4", "10"),
	}
	out := rate(t, p, lines...)
	if charges(out) != "gpu/rated/l2=120 other/rated/l4=15 rack/flat/-=500" || covered(out) != "l1:rack l3:rack" || out.Total != "635" || len(out.Excluded) != 0 {
		t.Fatalf("AUD-AR-10: %s | %s | %s", charges(out), covered(out), out.Total)
	}
	out = rate(t, policy(flatWith("rack", Contract, "", "500", power)), cost("l4", "10"))
	if charges(out) != "" || excluded(out) != "l4:no_rule" {
		t.Fatalf("a contract fee with inclusions is no catch-all: %s %s", charges(out), excluded(out))
	}
	both := policy(flatWith("by-sku", Group, "g9", "100", Inclusion{Level: SKU, Key: "k1"}), flatWith("by-service", Group, "g8", "200", Inclusion{Level: Service, Key: "s1"}))
	out = rate(t, both, Line{ID: "l1", Class: CSPUsage, SKU: "k1", Service: "s1", Cost: "1", Currency: "KRW"}, Line{ID: "l2", Class: CSPUsage, SKU: "k2", Service: "s1", Cost: "1", Currency: "KRW"}, Line{ID: "l3", Class: CSPUsage, Group: "g9", Cost: "1", Currency: "KRW"})
	if covered(out) != "l1:by-sku l2:by-service l3:by-sku" || charges(out) != "by-service/flat/-=200 by-sku/flat/-=100" {
		t.Fatalf("SKU before service, and the rule's own key: %s %s", covered(out), charges(out))
	}
	out = rate(t, policy(flatWith("own", Service, "power", "30", power)), Line{ID: "l1", Class: CSPUsage, Service: "power", Cost: "5", Currency: "KRW"})
	if covered(out) != "l1:own" || charges(out) != "own/flat/-=30" {
		t.Fatalf("a flat fee including its own key: %s %s", covered(out), charges(out))
	}
	p.Eligible = []Class{CSPUsage}
	out = rate(t, p, Line{ID: "l1", Class: Licence, Service: "power", Cost: "5", Currency: "KRW"})
	if excluded(out) != "l1:class_not_eligible" || charges(out) != "" {
		t.Fatalf("the class test before inclusion: %s", excluded(out))
	}
}

func TestOverlappingInclusionsAreRefused(t *testing.T) {
	profile := profileOf(t, 12, 4, 14)
	power := Inclusion{Level: Service, Key: "power"}
	for name, p := range map[string]Policy{
		"a service rule beside the inclusion": policy(flatWith("rack", Contract, "", "500", power), marked("power", Service, "power", "0.1")),
		"a SKU rule for an included SKU":      policy(flatWith("rack", Group, "g1", "500", Inclusion{Level: SKU, Key: "k1"}), marked("k1", SKU, "k1", "0.1")),
		"two flat fees including one key":     policy(flatWith("a", Group, "g1", "500", power), flatWith("b", Group, "g2", "100", power)),
		"one key twice in one fee":            policy(flatWith("a", Group, "g1", "500", power, power)),
		"a flat fee at an included key":       policy(flatWith("a", Group, "g1", "500", power), flatWith("b", Service, "power", "100")),
	} {
		_, err := Compile(profile, testLimits(), p)
		if !errors.Is(err, ErrInclusionOverlap) || !errors.Is(err, ErrInvalid) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	for name, p := range map[string]Policy{
		"a group inclusion":                    policy(flatWith("a", Group, "g1", "500", Inclusion{Level: Group, Key: "g2"})),
		"a contract inclusion":                 policy(flatWith("a", Group, "g1", "500", Inclusion{Level: Contract})),
		"a default inclusion":                  policy(flatWith("a", Group, "g1", "500", Inclusion{Level: Default})),
		"an unknown level":                     policy(flatWith("a", Group, "g1", "500", Inclusion{Level: "account", Key: "x"})),
		"an inclusion without a key":           policy(flatWith("a", Group, "g1", "500", Inclusion{Level: Service})),
		"a malformed key":                      policy(flatWith("a", Group, "g1", "500", Inclusion{Level: Service, Key: "po wer"})),
		"inclusions on a markup":               policy(alter(marked("m", Default, "", "0.1"), func(r *Rule) { r.Includes = []Inclusion{power} })),
		"a contract flat fee without them":     policy(flatWith("a", Contract, "", "500")),
		"a default flat fee with them":         policy(flatWith("a", Default, "", "500", power)),
		"a second contract rule":               policy(flatWith("a", Contract, "", "500", power), marked("m", Contract, "", "0.1")),
		"inclusions on a fee on a basis":       direct(alter(feeRule("fee", Default, "", "0.1"), func(r *Rule) { r.Includes = []Inclusion{power} })),
		"an inclusion on an unknown rule type": policy(alter(flatWith("a", Group, "g1", "500", power), func(r *Rule) { r.Type = "fixed" })),
	} {
		_, err := Compile(profile, testLimits(), p)
		if !errors.Is(err, ErrInvalid) || errors.Is(err, ErrInclusionOverlap) {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestInclusionsComposeAndEncode(t *testing.T) {
	power := Inclusion{Level: Service, Key: "power"}
	contract := policy(flatWith("rack", Contract, "", "500", power), marked("gpu", SKU, "gpu1", "0.2"))
	_, err := Compose(contract, policy(flatWith("t-rack", Group, "g1", "500", power)))
	wantErr(t, err, ErrInvalid, "a template flat fee with inclusions")
	made, err := Compose(contract, policy(flatWith("t-rack", Group, "g1", "70")))
	if err != nil {
		t.Fatal(err)
	}
	made.Rules[1].Includes[0].Key = "changed"
	if contract.Rules[0].Includes[0].Key != "power" {
		t.Fatal("the composed policy shares inclusions with the contract")
	}
	made.Rules[1].Includes[0].Key = "power"
	out := rate(t, made, Line{ID: "l1", Class: CSPUsage, SKU: "gpu1", Service: "power", Cost: "100", Currency: "KRW"}, Line{ID: "l2", Class: CSPUsage, Group: "g1", Cost: "1", Currency: "KRW"})
	if covered(out) != "l1:rack l2:t-rack" || charges(out) != "rack/flat/-=500 t-rack/flat/-=70" {
		t.Fatalf("a composed policy with a contract inclusion: %s %s", covered(out), charges(out))
	}
	profile := profileOf(t, 12, 4, 14)
	labelled := policy(alter(flatWith("t-rack", Group, "g1", "500", power), func(r *Rule) { r.Source = FromTemplate }))
	_, err = Compile(profile, testLimits(), labelled)
	if !errors.Is(err, ErrInvalid) || errors.Is(err, ErrInclusionOverlap) {
		t.Fatalf("a template-labelled rule with inclusions: %v", err)
	}
	labelled.Rules[0].Source = FromContract
	if _, err = Compile(profile, testLimits(), labelled); err != nil {
		t.Fatalf("a contract-labelled rule with inclusions: %v", err)
	}
	contract.Rules = append(contract.Rules, marked("power", Service, "power", "0.1"))
	if made, err = Compose(contract, policy(flatWith("t-rack", Group, "g1", "70"))); err != nil {
		t.Fatal(err)
	}
	_, err = Compile(profile, testLimits(), made)
	wantErr(t, err, ErrInclusionOverlap, "a contract rule at a key the contract includes")
	encoded, _ := json.Marshal(policy(flatWith("rack", Group, "g1", "5")))
	if strings.Contains(string(encoded), "Includes") {
		t.Fatalf("a flat fee without inclusions: %s", encoded)
	}
}
