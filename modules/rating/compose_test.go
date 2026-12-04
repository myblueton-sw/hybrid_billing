package rating

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func marked(id string, level Level, key, rate string) Rule {
	return Rule{ID: id, Level: level, Key: key, Type: Markup, Rate: rate}
}

func TestEachLevelTakesTheLineInTurn(t *testing.T) {
	line := Line{ID: "l1", Class: CSPUsage, SKU: "k1", Service: "s1", Group: "g1", Cost: "100", Currency: "KRW"}
	rules := []Rule{marked("a-sku", SKU, "k1", "0.1"), marked("b-service", Service, "s1", "0.2"), marked("c-contract", Contract, "", "0.3"), marked("d-group", Group, "g1", "0.4"), marked("e-default", Default, "", "0.5")}
	want := []string{"a-sku/rated/l1=110", "b-service/rated/l1=120", "c-contract/rated/l1=130", "d-group/rated/l1=140", "e-default/rated/l1=150"}
	for index := range rules {
		out := rate(t, policy(rules[index:]...), line)
		if got := charges(out); got != want[index] {
			t.Fatalf("with %s first: got %s, want %s", rules[index].ID, got, want[index])
		}
	}
	out := rate(t, policy(rules[1:]...), line, Line{ID: "l2", Class: CSPUsage, Group: "g1", Cost: "10", Currency: "KRW"}, Line{ID: "l3", Class: CSPUsage, Service: "s9", Cost: "10", Currency: "KRW"})
	if got := charges(out); got != "b-service/rated/l1=120 c-contract/rated/l2=13 c-contract/rated/l3=13" {
		t.Fatalf("contract above group and default: %s", got)
	}
}

func TestTheContractLevel(t *testing.T) {
	_, err := Compile(profileOf(t, 12, 4, 14), testLimits(), policy(marked("a", Contract, "", "0.1"), marked("b", Contract, "", "0.2")))
	wantErr(t, err, ErrInvalid, "a second contract rule")
	_, err = Compile(profileOf(t, 12, 4, 14), testLimits(), policy(Rule{ID: "fee", Level: Contract, Type: Flat, Amount: "500"}, marked("other", SKU, "k1", "0")))
	wantErr(t, err, ErrInvalid, "a flat fee at contract level")
	_, err = Compile(profileOf(t, 12, 4, 14), testLimits(), policy(marked("a", Contract, "", "0.1"), marked("other", SKU, "k1", "0")))
	wantErr(t, err, nil, "a markup at contract level")
}

func composable() (Policy, Policy) {
	contract := policy(marked("c-group", Group, "g1", "0.1"), marked("c-sku", SKU, "k1", "0.2"))
	template := policy(marked("t-group", Group, "g1", "0.5"), marked("t-other", Group, "g2", "0.3"), marked("t-default", Default, "", "0.4"))
	template.ID, template.Version, template.Eligible = "tpl-1", "v7", []Class{CSPUsage}
	return contract, template
}

func TestComposeRefusals(t *testing.T) {
	for name, apply := range map[string]func(c, t *Policy){
		"a template rule at SKU level":      func(c, t *Policy) { t.Rules[1] = marked("t-other", SKU, "k2", "0.3") },
		"a template rule at service level":  func(c, t *Policy) { t.Rules[1] = marked("t-other", Service, "s2", "0.3") },
		"a template rule at contract level": func(c, t *Policy) { t.Rules[1] = marked("t-other", Contract, "", "0.3") },
		"a template rule at no level":       func(c, t *Policy) { t.Rules[1].Level = "" },
		"a currency":                        func(c, t *Policy) { t.Currency = "USD" },
		"a quantum":                         func(c, t *Policy) { t.Quantum = "0.1" },
		"a mode":                            func(c, t *Policy) { t.Mode = "half_up" },
		"a cost basis":                      func(c, t *Policy) { t.CostBasis = Effective },
		"a path":                            func(c, t *Policy) { t.Path = Direct },
		"an identifier the contract uses":   func(c, t *Policy) { t.Rules[1].ID = "c-sku" },
		"a shadowed identifier":             func(c, t *Policy) { t.Rules[0].ID = "c-group" },
		"an identifier twice in a template": func(c, t *Policy) { t.Rules[2].ID = "t-other" },
		"an identifier twice in a contract": func(c, t *Policy) { c.Rules[1].ID = "c-group" },
		"a labelled contract rule":          func(c, t *Policy) { c.Rules[0].Source = FromContract },
		"a labelled template rule":          func(c, t *Policy) { t.Rules[0].Source = FromTemplate },
	} {
		contract, template := composable()
		contract.Rules, template.Rules = append([]Rule(nil), contract.Rules...), append([]Rule(nil), template.Rules...)
		apply(&contract, &template)
		_, err := Compose(contract, template)
		wantErr(t, err, ErrInvalid, name)
	}
}

func TestTheContractWinsAtOneLevelAndKey(t *testing.T) {
	contract, template := composable()
	contract.Rules[1].Tiers, contract.Rules[1].Type, contract.Rules[1].Rate = []Tier{{Price: Price{Amount: "1", Per: 1}}}, Volume, ""
	before, _ := json.Marshal([]Policy{contract, template})
	made, err := Compose(contract, template)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, rule := range made.Rules {
		got = append(got, rule.ID+":"+rule.Source)
	}
	if strings.Join(got, " ") != "c-group:contract c-sku:contract t-default:template t-other:template" {
		t.Fatalf("composed rules: %v", got)
	}
	if made.ID != "pol-1" || made.Version != "v1" || !reflect.DeepEqual(made.Eligible, contract.Eligible) {
		t.Fatalf("composed header: %+v", made)
	}
	made.Rules[1].Tiers[0].Price.Amount, made.Eligible[0] = "9", Other
	if after, _ := json.Marshal([]Policy{contract, template}); string(after) != string(before) {
		t.Fatal("the composed policy shares storage with its inputs")
	}
	contract.Rules = append(contract.Rules, marked("c-default", Default, "", "0"))
	if made, _ = Compose(contract, template); len(made.Rules) != 4 || made.Rules[0].ID != "c-default" || made.Rules[3].ID != "t-other" {
		t.Fatalf("a contract default: %+v", made.Rules)
	}
	contract.Rules = []Rule{marked("c-only", Contract, "", "0")}
	if made, _ = Compose(contract, template); len(made.Rules) != 4 {
		t.Fatalf("a contract rule does not shadow group or default keys: %+v", made.Rules)
	}
}

func TestTheTraceShowsTheSource(t *testing.T) {
	contract, template := composable()
	made, err := Compose(contract, template)
	if err != nil {
		t.Fatal(err)
	}
	lines := []Line{{ID: "l1", Class: CSPUsage, Group: "g1", Cost: "100", Currency: "KRW"}, {ID: "l2", Class: CSPUsage, Group: "g2", Cost: "100", Currency: "KRW"}, cost("l3", "100")}
	out := rate(t, made, lines...)
	body := "costs_above_zero(;)=100 costs_below_zero(;)=0 base(100;0.3)=130 base_amount(130;1)=130 passed(;)=0 passed_amount(0;1)=0 total(;)=130 | 130"
	if got := charges(out); got != "c-group/rated/l1=110 t-default/rated/l3=140 t-other/rated/l2=130" {
		t.Fatalf("composed charges: %s", got)
	}
	if got := steps(out, "t-other"); got != "source(;)=template "+body {
		t.Fatalf("template trace: %s", got)
	}
	if got := steps(out, "c-group"); !strings.HasPrefix(got, "source(;)=contract costs_above_zero") {
		t.Fatalf("contract trace: %s", got)
	}
	plain := contract
	plain.Rules = []Rule{marked("c-group", Group, "g1", "0.1"), marked("t-default", Default, "", "0.4"), marked("t-other", Group, "g2", "0.3")}
	bare := rate(t, plain, lines...)
	if got := steps(bare, "t-other"); got != body {
		t.Fatalf("unlabelled trace: %s", got)
	}
	if charges(bare) != charges(out) || bare.Total != out.Total {
		t.Fatal("a label changed money")
	}
	encoded, _ := json.Marshal(plain)
	if strings.Contains(string(encoded), "Source") || strings.Contains(string(encoded), "source") {
		t.Fatalf("an unlabelled policy encodes a source: %s", encoded)
	}
	encoded, _ = json.Marshal(made.Rules[0])
	if !strings.HasSuffix(string(encoded), `"Source":"contract"}`) {
		t.Fatalf("a labelled rule: %s", encoded)
	}
}
