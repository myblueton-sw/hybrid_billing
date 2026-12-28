package rating

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

var october = Period{From: "2026-10-01", To: "2026-11-01"}

func rateIn(t testing.TB, p Policy, period Period, lines ...Line) Result {
	t.Helper()
	compiled, err := Compile(profileOf(t, 12, 4, 14), testLimits(), p)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	out, err := compiled.RateIn(period, lines)
	if err != nil {
		t.Fatalf("rate: %v", err)
	}
	return out
}

func aliased(aliases ...Alias) Policy {
	made := policy(marked("model", SKU, "gpt-4o", "0.2"), marked("family", Service, "s1", "0.5"))
	made.Aliases = aliases
	return made
}

func modelLine(id, sku, amount string) Line {
	return Line{ID: id, Class: CSPUsage, SKU: sku, Service: "s1", Cost: amount, Currency: "KRW"}
}

func TestAnAliasMapsOnlyForTheWholePeriod(t *testing.T) {
	out := rateIn(t, aliased(Alias{Alias: "gpt-latest", Key: "gpt-4o", From: "2026-09-01", To: "2026-12-01"}), october, modelLine("l1", "gpt-latest", "100"), modelLine("l2", "gpt-4o", "10"))
	if charges(out) != "model/rated/l1=120 model/rated/l2=12" || len(out.Excluded) != 0 {
		t.Fatalf("a mapped alias: %s %s", charges(out), excluded(out))
	}
	out = rateIn(t, aliased(Alias{Alias: "gpt-latest", Key: "gpt-4o", To: "2026-10-15"}), october, modelLine("l1", "gpt-latest", "100"), modelLine("l2", "gpt-4o", "10"))
	if charges(out) != "model/rated/l2=12" || excluded(out) != "l1:alias_not_effective" || len(out.Exclusions) != 1 || out.Exclusions[0] != (Count{Reason: AliasNotEffective, Lines: 1}) || !out.NoRuleHeld {
		t.Fatalf("an alias ending mid-period falls through to nothing: %s %s %v", charges(out), excluded(out), out.Exclusions)
	}
	moved := aliased(Alias{Alias: "gpt-latest", Key: "gpt-4", To: "2026-10-01"}, Alias{Alias: "gpt-latest", Key: "gpt-4o", From: "2026-10-01"})
	moved.Rules = append(moved.Rules, marked("old", SKU, "gpt-4", "0.1"))
	if got := charges(rateIn(t, moved, october, modelLine("l1", "gpt-latest", "100"))); got != "model/rated/l1=120" {
		t.Fatalf("October: %s", got)
	}
	if got := charges(rateIn(t, moved, Period{From: "2026-09-01", To: "2026-10-01"}, modelLine("l1", "gpt-latest", "100"))); got != "old/rated/l1=110" {
		t.Fatalf("September: %s", got)
	}
	if got := excluded(rateIn(t, moved, Period{From: "2026-09-15", To: "2026-10-15"}, modelLine("l1", "gpt-latest", "100"))); got != "l1:alias_not_effective" {
		t.Fatalf("a period across the change: %s", got)
	}
	keyed := func(line Line, usage string) Line {
		line.Usage = usage
		return line
	}
	out = rateIn(t, aliased(Alias{Alias: "gpt-latest", Key: "gpt-4o"}), october, keyed(modelLine("l1", "gpt-latest", "100"), "u1"), keyed(modelLine("l2", "gpt-4o", "-40"), "u1"))
	if charges(out) != "model/rated/l1=72" || len(out.Netted) != 1 || out.Netted[0] != (Netted{Line: "l2", Into: "l1"}) {
		t.Fatalf("an alias and its key net under one usage: %s %v", charges(out), out.Netted)
	}
	out = rateIn(t, aliased(Alias{Alias: "gpt-latest", Key: "gpt-4o", From: "2026-10-15"}), october, keyed(modelLine("l1", "gpt-latest", "100"), "u1"), keyed(modelLine("l2", "gpt-4o", "-40"), "u1"), modelLine("l3", "gpt-4o", "10"))
	if charges(out) != "model/rated/l3=12" || excluded(out) != "l1:alias_not_effective l2:alias_not_effective" || len(out.Netted) != 0 {
		t.Fatalf("an expired alias takes its whole usage: %s %s", charges(out), excluded(out))
	}
}

func TestRefusalsOfAliasesAndPeriods(t *testing.T) {
	profile := profileOf(t, 12, 4, 14)
	entry := Alias{Alias: "gpt-latest", Key: "gpt-4o", From: "2026-09-01", To: "2026-12-01"}
	for name, p := range map[string]Policy{
		"overlapping entries":       aliased(entry, Alias{Alias: "gpt-latest", Key: "gpt-4", From: "2026-11-01"}),
		"two open entries":          aliased(Alias{Alias: "a", Key: "gpt-4o"}, Alias{Alias: "a", Key: "gpt-4"}),
		"an entry inside another":   aliased(Alias{Alias: "a", Key: "gpt-4o"}, Alias{Alias: "a", Key: "gpt-4", From: "2026-10-01", To: "2026-11-01"}),
		"an alias of itself":        aliased(Alias{Alias: "gpt-4o", Key: "gpt-4o"}),
		"a chain":                   aliased(Alias{Alias: "a", Key: "b"}, Alias{Alias: "b", Key: "gpt-4o"}),
		"a malformed alias":         aliased(Alias{Alias: "gpt latest", Key: "gpt-4o"}),
		"no key":                    aliased(Alias{Alias: "a"}),
		"a malformed day":           aliased(Alias{Alias: "a", Key: "gpt-4o", From: "2026-10-1"}),
		"a day that does not exist": aliased(Alias{Alias: "a", Key: "gpt-4o", To: "2026-02-29"}),
		"a start after the end":     aliased(Alias{Alias: "a", Key: "gpt-4o", From: "2026-11-01", To: "2026-10-01"}),
		"an empty window":           aliased(Alias{Alias: "a", Key: "gpt-4o", From: "2026-10-01", To: "2026-10-01"}),
		"a SKU rule on an alias":    aliased(Alias{Alias: "gpt-4o", Key: "gpt-5"}),
		"an inclusion of an alias": alter(aliased(Alias{Alias: "a", Key: "gpt-4o"}), func(p *Policy) {
			p.Rules = append(p.Rules, flatWith("rack", Group, "g1", "5", Inclusion{Level: SKU, Key: "a"}))
		}),
		"an unknown sellable outcome": alter(policy(byDefault(PassThrough, nil)), func(p *Policy) { p.Sellable = []string{"partial"} }),
		"a sellable outcome twice":    alter(policy(byDefault(PassThrough, nil)), func(p *Policy) { p.Sellable = []string{"failed", "failed"} }),
	} {
		_, err := Compile(profile, testLimits(), p)
		wantErr(t, err, ErrInvalid, name)
	}
	if _, err := Compile(profile, testLimits(), aliased(Alias{Alias: "a", Key: "gpt-4o", To: "2024-03-01"}, Alias{Alias: "a", Key: "gpt-4", From: "2024-03-01", To: "2024-02-29"})); err == nil {
		t.Fatal("a reversed window in a leap year accepted")
	}
	compiled, err := Compile(profile, testLimits(), aliased(entry))
	if err != nil {
		t.Fatal(err)
	}
	_, err = compiled.Rate([]Line{modelLine("l1", "gpt-4o", "1")})
	wantErr(t, err, ErrInvalid, "Rate with aliases")
	plain, err := Compile(profile, testLimits(), policy(byDefault(PassThrough, nil)))
	if err != nil {
		t.Fatal(err)
	}
	for name, period := range map[string]Period{"a reversed period": {From: "2026-11-01", To: "2026-10-01"}, "an empty period": {From: "2026-10-01", To: "2026-10-01"}, "no end": {From: "2026-10-01"}, "no start": {To: "2026-10-01"}, "a malformed day": {From: "2026-1-01", To: "2026-11-01"}} {
		_, err := plain.RateIn(period, []Line{cost("l1", "1")})
		wantErr(t, err, ErrInvalid, name)
	}
	lines := []Line{cost("l1", "100"), cost("l2", "-3")}
	with, _ := plain.RateIn(october, lines)
	without, _ := plain.Rate(lines)
	if !reflect.DeepEqual(with, without) {
		t.Fatal("RateIn without aliases differs from Rate")
	}
}

func TestSellableOutcomes(t *testing.T) {
	sells := func(outcomes ...string) Policy {
		made := policy(byDefault(Markup, func(r *Rule) { r.Rate = "0.1" }))
		made.Sellable = outcomes
		return made
	}
	ran := func(outcome string, id string) Line {
		line := cost(id, "100")
		line.Outcome = outcome
		return line
	}
	out := rate(t, sells("succeeded"), ran("succeeded", "l1"), ran("failed", "l2"), cost("l3", "10"), ran("stream_incomplete", "l4"))
	if charges(out) != "default/rated/l1=110 default/rated/l3=11" || len(out.Excluded) != 0 || !reflect.DeepEqual(out.NotSold, []Unsold{{Line: "l2", Outcome: "failed"}, {Line: "l4", Outcome: "stream_incomplete"}}) || !out.NoRuleHeld {
		t.Fatalf("outcomes outside Sellable: %s %v", charges(out), out.NotSold)
	}
	out = rate(t, sells("succeeded", "failed"), ran("failed", "l2"))
	if charges(out) != "default/rated/l2=110" || len(out.NotSold) != 0 {
		t.Fatalf("a policy selling failed: %s", charges(out))
	}
	compiled, err := Compile(profileOf(t, 12, 4, 14), testLimits(), policy(byDefault(PassThrough, nil)))
	if err != nil {
		t.Fatal(err)
	}
	_, err = compiled.Rate([]Line{ran("succeeded", "l1")})
	wantErr(t, err, ErrInvalid, "an outcome without Sellable")
	sold, err := Compile(profileOf(t, 12, 4, 14), testLimits(), sells("succeeded"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = sold.Rate([]Line{ran("partial", "l1")})
	wantErr(t, err, ErrInvalid, "an unknown outcome")
	first, second := ran("succeeded", "l1"), ran("failed", "l2")
	first.Usage, second.Usage = "u1", "u1"
	_, err = sold.Rate([]Line{first, second})
	wantErr(t, err, ErrInvalid, "two outcomes under one usage")
	first, second = ran("failed", "l1"), ran("failed", "l2")
	first.Usage, second.Usage = "u1", "u1"
	second.Cost = "-30"
	out, err = sold.Rate([]Line{first, second})
	if err != nil || charges(out) != "" || !reflect.DeepEqual(out.NotSold, []Unsold{{Line: "l1", Outcome: "failed"}}) || len(out.Netted) != 1 {
		t.Fatalf("a netted usage not sold: %v %+v", err, out)
	}
}

func TestAliasesAndOutcomesComposeAndEncode(t *testing.T) {
	contract := aliased(Alias{Alias: "gpt-latest", Key: "gpt-4o"})
	contract.Sellable = []string{"succeeded"}
	for name, apply := range map[string]func(*Policy){"aliases": func(p *Policy) { p.Aliases = []Alias{{Alias: "x", Key: "y"}} }, "sellable outcomes": func(p *Policy) { p.Sellable = []string{"failed"} }} {
		template := policy(marked("t-group", Group, "g1", "0.3"))
		apply(&template)
		_, err := Compose(contract, template)
		wantErr(t, err, ErrInvalid, "a template with "+name)
	}
	made, err := Compose(contract, policy(marked("t-group", Group, "g1", "0.3")))
	if err != nil {
		t.Fatal(err)
	}
	made.Aliases[0].Key, made.Sellable[0] = "changed", "failed"
	if contract.Aliases[0].Key != "gpt-4o" || contract.Sellable[0] != "succeeded" {
		t.Fatal("the composed policy shares aliases or outcomes with the contract")
	}
	for value, names := range map[any][]string{"policy": {"Aliases", "Sellable"}, "line": {"Outcome"}, "result": {"NotSold"}} {
		encoded, _ := json.Marshal(map[any]any{"policy": policy(byDefault(PassThrough, nil)), "line": cost("l1", "1"), "result": rate(t, policy(byDefault(PassThrough, nil)), cost("l1", "1"))}[value])
		for _, name := range names {
			if strings.Contains(string(encoded), `"`+name+`"`) {
				t.Fatalf("an encoding without %s changed: %s", name, encoded)
			}
		}
	}
}

func TestCommitmentOutcomesAreExclusive(t *testing.T) {
	p := policy(byDefault(PassThrough, nil))
	p.Sellable = []string{"Used"}
	compiled, err := Compile(profileOf(t, 12, 4, 14), testLimits(), p)
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"", "succeeded", "unknown", "used"} {
		line := cost("usage", "100")
		line.Outcome = status
		if _, err := compiled.Rate([]Line{line}); err == nil {
			t.Fatalf("accepted status %q", status)
		}
	}
	for _, outcomes := range [][]string{{"Used", "succeeded"}, {"Unused"}, {"Used", "Unused"}} {
		p.Sellable = outcomes
		if _, err := Compile(profileOf(t, 12, 4, 14), testLimits(), p); err == nil {
			t.Fatalf("accepted %v", outcomes)
		}
	}
}
