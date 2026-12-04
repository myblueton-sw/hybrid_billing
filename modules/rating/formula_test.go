package rating

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/formula"
)

func TestCompileRefusesAFormulaRule(t *testing.T) {
	profile := testProfile(t)
	given := revisionOf(t, profile, formulaLimits(), wholeVolume("100", "1000", "10", "8", "6"), 3)
	_, err := Compile(profile, testLimits(), policy(formulaRule(given, "price")))
	wantErr(t, err, ErrInvalid, "Compile with a formula rule")
	stray := byDefault(PassThrough, func(r *Rule) {
		r.Formula = &FormulaRef{Set: "pricing", Target: "price", Revision: 3, Digest: given.Digest}
	})
	_, err = Compile(profile, testLimits(), policy(stray))
	wantErr(t, err, ErrInvalid, "a formula reference on a pass-through rule")
	_, err = CompileWith(profile, testLimits(), policy(stray), []FormulaRevision{given})
	wantErr(t, err, ErrInvalid, "a formula reference on a pass-through rule with formulas")
	bare := byDefault(Formula, nil)
	_, err = CompileWith(profile, testLimits(), policy(bare), []FormulaRevision{given})
	wantErr(t, err, ErrInvalid, "a formula rule without a reference")
}

func TestEveryBindingRefusal(t *testing.T) {
	profile := testProfile(t)
	volume := wholeVolume("100", "1000", "10", "8", "6")
	good := revisionOf(t, profile, formulaLimits(), volume, 3)
	if _, err := CompileWith(profile, testLimits(), policy(formulaRule(good, "price")), []FormulaRevision{good}); err != nil {
		t.Fatalf("the good binding: %v", err)
	}
	withSet := func(change func(*formula.Set)) FormulaRevision {
		set := wholeVolume("100", "1000", "10", "8", "6")
		set.Rows = append([]formula.Variable{}, set.Rows...)
		set.Formulas = append([]formula.Formula{}, set.Formulas...)
		change(&set)
		return revisionOf(t, profile, formulaLimits(), set, 3)
	}
	cases := map[string]struct {
		given  []FormulaRevision
		rule   func(Rule) Rule
		policy func(Policy) Policy
		limits func(Limits) Limits
	}{
		"a scalar variable": {given: []FormulaRevision{withSet(func(s *formula.Set) {
			s.Variables = []formula.Variable{{Name: "rate", Type: plainNum}}
		})}},
		"a row of another name": {given: []FormulaRevision{withSet(func(s *formula.Set) {
			s.Rows = []formula.Variable{{Name: "usage", Type: gb}}
			s.Formulas[0].Root = fsum("usage")
		})}},
		"a cost row in another currency": {given: []FormulaRevision{revisionOf(t, profile, formulaLimits(), formula.Set{
			Rows: []formula.Variable{{Name: "cost", Type: formula.Type{Kind: formula.KindMoney, Currency: "USD"}}},
			Formulas: []formula.Formula{ff("price", krw, "1", fc("1", krw)),
				ff("spend", formula.Type{Kind: formula.KindMoney, Currency: "USD"}, "1", fsum("cost"))}}, 3)}},
		"a quantity row that is money": {given: []FormulaRevision{revisionOf(t, profile, formulaLimits(), formula.Set{
			Rows:     []formula.Variable{{Name: "quantity", Type: krw}},
			Formulas: []formula.Formula{ff("price", krw, "1", fsum("quantity"))}}, 3)}},
		"a cost row that is a number": {given: []FormulaRevision{revisionOf(t, profile, formulaLimits(), formula.Set{
			Rows:     []formula.Variable{{Name: "cost", Type: plainNum}},
			Formulas: []formula.Formula{ff("price", krw, "1", fo(formula.NodeMul, fsum("cost"), fc("1", krw)))}}, 3)}},
		"a missing target":                               {rule: func(r Rule) Rule { r.Formula.Target = "missing"; return r }},
		"an output that is not money":                    {rule: func(r Rule) Rule { r.Formula.Target = "volume"; return r }},
		"an output in another currency":                  {policy: func(p Policy) Policy { p.Currency = "USD"; return p }},
		"another quantum":                                {policy: func(p Policy) Policy { p.Quantum = "0.01"; return p }},
		"another mode":                                   {policy: func(p Policy) Policy { p.Mode = "half_up"; return p }},
		"work above the recorded work at the line bound": {limits: func(l Limits) Limits { l.Lines = 100001; return l }},
		"another revision":                               {rule: func(r Rule) Rule { r.Formula.Revision = 4; return r }},
		"another digest":                                 {rule: func(r Rule) Rule { r.Formula.Digest = strings.Repeat("a", 64); return r }},
		"a digest in capitals":                           {rule: func(r Rule) Rule { r.Formula.Digest = strings.ToUpper(r.Formula.Digest); return r }},
		"a short digest":                                 {rule: func(r Rule) Rule { r.Formula.Digest = r.Formula.Digest[:63]; return r }},
		"another set":                                    {rule: func(r Rule) Rule { r.Formula.Set = "other"; return r }},
		"a set that is no identifier":                    {rule: func(r Rule) Rule { r.Formula.Set = "a b"; return r }},
		"a target that is no identifier":                 {rule: func(r Rule) Rule { r.Formula.Target = ""; return r }},
		"revision zero":                                  {rule: func(r Rule) Rule { r.Formula.Revision = 0; return r }},
		"an included quantity":                           {rule: func(r Rule) Rule { r.Included = "1"; return r }},
		"tiers":                                          {rule: func(r Rule) Rule { r.Tiers = pinTiers(); return r }},
		"a discount":                                     {rule: func(r Rule) Rule { r.Discounts = []Discount{{Fixed: "1"}}; return r }},
		"a minimum":                                      {rule: func(r Rule) Rule { r.Minimum = "1"; return r }},
		"a maximum":                                      {rule: func(r Rule) Rule { r.Maximum = "1"; return r }},
		"a rate":                                         {rule: func(r Rule) Rule { r.Rate = "0.1"; return r }},
		"a margin":                                       {rule: func(r Rule) Rule { r.Margin = "0.1"; return r }},
		"a price":                                        {rule: func(r Rule) Rule { r.Price = Price{Amount: "1", Per: 1}; return r }},
		"an amount":                                      {rule: func(r Rule) Rule { r.Amount = "1"; return r }},
		"a revision given twice":                         {given: []FormulaRevision{good, good}},
		"a revision given but not bound": {given: []FormulaRevision{good, func() FormulaRevision {
			extra := good
			extra.Revision = 4
			return extra
		}()}},
		"no revision given": {given: []FormulaRevision{}},
		"a given digest unlike the compiled": {given: []FormulaRevision{func() FormulaRevision {
			changed := good
			changed.Digest = strings.Repeat("b", 64)
			return changed
		}()}, rule: func(r Rule) Rule { r.Formula.Digest = strings.Repeat("b", 64); return r }},
		"a compiled revision of another set": {given: []FormulaRevision{func() FormulaRevision {
			changed := good
			changed.Compiled = withSet(func(s *formula.Set) { s.Formulas[1].Rank = 2 }).Compiled
			return changed
		}()}},
		"no compiled revision": {given: []FormulaRevision{func() FormulaRevision {
			changed := good
			changed.Compiled = nil
			return changed
		}()}},
		"a negative epoch": {given: []FormulaRevision{func() FormulaRevision {
			changed := good
			changed.Epoch = -1
			return changed
		}()}},
		"a given set that is no identifier": {given: []FormulaRevision{func() FormulaRevision {
			changed := good
			changed.Set = ""
			return changed
		}()}},
		"a compiled revision of another profile": {given: []FormulaRevision{func() FormulaRevision {
			changed := good
			compiled, _, err := formula.Compile(profileNamed(t, "8"), formulaLimits(), volume)
			if err != nil {
				t.Fatal(err)
			}
			changed.Compiled = compiled
			return changed
		}()}},
	}
	for name, each := range cases {
		given := []FormulaRevision{good}
		if each.given != nil {
			given = each.given
		}
		bound := good
		if len(given) > 0 {
			bound = given[0]
		}
		made := formulaRule(bound, "price")
		if each.rule != nil {
			made = each.rule(made)
		}
		p := policy(made)
		if each.policy != nil {
			p = each.policy(p)
		}
		limits := testLimits()
		if each.limits != nil {
			limits = each.limits(limits)
		}
		if _, err := CompileWith(profile, limits, p, given); err == nil || !strings.Contains(err.Error(), "malformed") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestTheWorkBoundUsesTheLineLimit(t *testing.T) {
	profile := testProfile(t)
	small := formulaLimits()
	small.Rows = 4
	probe, _, err := formula.Compile(profile, formulaLimits(), wholeVolume("100", "1000", "10", "8", "6"))
	if err != nil {
		t.Fatal(err)
	}
	small.Work = int(mustWork(t, probe, 4))
	given := revisionOf(t, profile, small, wholeVolume("100", "1000", "10", "8", "6"), 3)
	limits := testLimits()
	limits.Lines = 4
	if _, err := CompileWith(profile, limits, policy(formulaRule(given, "price")), []FormulaRevision{given}); err != nil {
		t.Fatalf("at the recorded rows bound: %v", err)
	}
	limits.Lines = 5
	_, err = CompileWith(profile, limits, policy(formulaRule(given, "price")), []FormulaRevision{given})
	wantErr(t, err, ErrInvalid, "one line above the recorded work")
}

func mustWork(t testing.TB, compiled *formula.Compiled, rows int) int64 {
	t.Helper()
	work, err := compiled.Work("price", rows)
	if err != nil {
		t.Fatal(err)
	}
	return work
}

func TestAPoolPricedByTheWholeVolume(t *testing.T) {
	volume := wholeVolume("100", "1000", "10", "8", "6")
	cases := []struct {
		name  string
		lines []Line
		want  string
		total string
	}{
		{"60 gb at 10", []Line{usage("a", "20", "gb"), usage("b", "40", "gb")}, "pool/rated/a=200 pool/rated/b=400", "600"},
		{"600 gb at 8", []Line{usage("a", "100", "gb"), usage("b", "500", "gb")}, "pool/rated/a=800 pool/rated/b=4000", "4800"},
		{"6000 gb at 6", []Line{usage("a", "1000.5", "gb"), usage("b", "4999.5", "gb")}, "pool/rated/a=6003 pool/rated/b=29997", "36000"},
		{"100 gb at the bound", []Line{usage("a", "100", "gb")}, "pool/rated/a=1000", "1000"},
		{"one line at zero", []Line{usage("a", "0", "gb"), usage("b", "100.5", "gb")}, "pool/rated/a=0 pool/rated/b=804", "804"},
	}
	for _, each := range cases {
		out, err := withFormula(t, volume, each.lines...)
		if err != nil {
			t.Fatalf("%s: %v", each.name, err)
		}
		if got := charges(out); got != each.want || out.Total != each.total || !out.NoRuleHeld || len(out.Excluded) != 0 {
			t.Errorf("%s: %s total %s, excluded %s", each.name, got, out.Total, excluded(out))
		}
		digest := out.Formulas[0].Digest
		if got := steps(out, "pool"); got != "formula(pricing/3;"+digest+")="+each.total+" total(;)="+each.total+" | "+each.total {
			t.Errorf("%s trace: %s", each.name, got)
		}
		if len(out.Formulas) != 1 || out.Formulas[0] != (FormulaUse{Set: "pricing", Revision: 3, Digest: digest, Epoch: 2}) || out.Algorithm != "rating_v1" {
			t.Errorf("%s formulas: %+v", each.name, out.Formulas)
		}
	}
}

func TestAPoolPricedByCostIsDistributedByCost(t *testing.T) {
	out, err := withFormula(t, markupSet("1.1"), cost("a", "100"), cost("b", "33.33"))
	if err != nil {
		t.Fatal(err)
	}
	if got := charges(out); got != "pool/rated/a=110 pool/rated/b=37" || out.Total != "147" {
		t.Fatalf("%s %s", got, out.Total)
	}
	both := formula.Set{Rows: append(append([]formula.Variable{}, costRows...), usageRows...), Formulas: []formula.Formula{
		ff("price", krw, "1", fo(formula.NodeAdd, fsum("cost"), fo(formula.NodeMul, fsum("quantity"), fc("1", perGB))))}}
	out, err = withFormula(t, both, spent("a", "10", "1"), spent("b", "10", "3"))
	if err != nil {
		t.Fatal(err)
	}
	if got := charges(out); got != "pool/rated/a=6 pool/rated/b=18" {
		t.Fatalf("a set with both rows is distributed by quantity: %s", got)
	}
}

func held(t *testing.T, name string, set formula.Set, reason string, lines ...Line) {
	t.Helper()
	out, err := withFormula(t, set, lines...)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if out.NoRuleHeld || len(out.Charges) != 0 || out.Total != "0" || len(out.Formulas) != 1 {
		t.Errorf("%s: %s total %s", name, charges(out), out.Total)
	}
	want := []string{}
	for _, line := range lines {
		want = append(want, line.ID+":rule_held")
	}
	if got := excluded(out); got != strings.Join(want, " ") {
		t.Errorf("%s: excluded %s", name, got)
	}
	if got := steps(out, "pool"); got != "formula_held(pricing/3;"+out.Formulas[0].Digest+")="+reason+" | 0" {
		t.Errorf("%s: %s", name, got)
	}
}

func TestPoolsThatCannotBeDistributedAreHeld(t *testing.T) {
	volume := wholeVolume("100", "1000", "10", "8", "6")
	held(t, "zero weight", volume, HeldZeroWeight, usage("a", "0", "gb"), usage("b", "0", "gb"))
	held(t, "zero cost weight", markupSet("1.1"), HeldZeroWeight, cost("a", "0"))
	held(t, "a negative cost", markupSet("1.1"), HeldNegativeCost, cost("a", "100"), cost("b", "-1"))
	withCost := formula.Set{Rows: append(append([]formula.Variable{}, costRows...), usageRows...), Formulas: []formula.Formula{
		ff("price", krw, "1", fo(formula.NodeMul, fsum("quantity"), fc("1", perGB))), ff("spend", krw, "1", fsum("cost"))}}
	held(t, "a negative cost under a cost row weighted by quantity", withCost, HeldNegativeCost, spent("a", "-1", "3"))
	negative := formula.Set{Rows: costRows, Formulas: []formula.Formula{ff("price", krw, "1", fo(formula.NodeSub, fsum("cost"), fc("1000", krw)))}}
	held(t, "a negative output", negative, HeldNegativeOutput, cost("a", "10"))
	held(t, "a line of another unit", volume, HeldQuantityUnit, usage("a", "1", "gb"), usage("b", "1", "tb"))
	held(t, "a line without a unit", volume, HeldQuantityUnit, usage("a", "1", ""))
	held(t, "a pool of mixed units", volume, HeldQuantityUnit, usage("a", "1", "tb"), usage("b", "1", "tb"))
	divided := formula.Set{Rows: usageRows, Formulas: []formula.Formula{
		ff("volume", gb, "0.0001", fsum("quantity")),
		ff("over", gb, "0.0001", fo(formula.NodeSub, fr("volume"), fc("5", gb))),
		ff("price", krw, "1", fo(formula.NodeDiv, fo(formula.NodeMul, fr("volume"), fc("10", perGB)), fo(formula.NodeDiv, fr("over"), fr("over"))))}}
	held(t, "a formula reason", divided, "division_by_zero", usage("a", "2", "gb"), usage("b", "3", "gb"))
	out, err := withFormula(t, divided, usage("a", "2", "gb"), usage("b", "4", "gb"))
	if err != nil || out.Total != "60" {
		t.Fatalf("the same set without the reason: %v %s", err, out.Total)
	}
}

func TestAnUnknownRowValueHoldsBeforeTheFormulaRuns(t *testing.T) {
	untaken := formula.Set{Rows: append(append([]formula.Variable{}, costRows...), usageRows...), Formulas: []formula.Formula{
		ff("volume", gb, "0.0001", fsum("quantity")),
		ff("price", krw, "1", fo(formula.NodeIf, fo(formula.NodeLe, fr("volume"), fc("1000000", gb)), fo(formula.NodeMul, fr("volume"), fc("1", perGB)), fsum("cost")))}}
	out, err := withFormula(t, untaken, usage("a", "2", "gb"), spent("b", "5", "3"))
	if err != nil {
		t.Fatal(err)
	}
	if got := excluded(out); got != "a:cost_not_known b:rule_held" || out.NoRuleHeld || out.Total != "0" || steps(out, "pool") != "held(;)=1 | 0" {
		t.Fatalf("an unknown cost only in an untaken branch: %s %s", got, steps(out, "pool"))
	}
	out, err = withFormula(t, wholeVolume("100", "1000", "10", "8", "6"), usage("a", "2", "gb"), cost("b", "5"))
	if err != nil {
		t.Fatal(err)
	}
	if got := excluded(out); got != "a:rule_held b:quantity_not_known" || steps(out, "pool") != "held(;)=1 | 0" || len(out.Formulas) != 1 {
		t.Fatalf("an unknown quantity: %s %s", got, steps(out, "pool"))
	}
	out, err = withFormula(t, markupSet("2"), usage("a", "2", "gb"))
	if err != nil {
		t.Fatal(err)
	}
	if got := excluded(out); got != "a:cost_not_known" {
		t.Fatalf("a set weighted by cost needs the cost: %s", got)
	}
}

func TestMoreLinesThanTheFormulaRowsAreRefused(t *testing.T) {
	profile := testProfile(t)
	small := formulaLimits()
	small.Rows = 2
	given := revisionOf(t, profile, small, wholeVolume("100", "1000", "10", "8", "6"), 3)
	limits := testLimits()
	limits.Lines = 2
	compiled, err := CompileWith(profile, limits, policy(formulaRule(given, "price")), []FormulaRevision{given})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := compiled.Rate([]Line{usage("a", "1", "gb"), usage("b", "1", "gb")}); err != nil {
		t.Fatalf("at the bound: %v", err)
	}
	wide := testLimits()
	wide.Lines = 3
	wideGiven := revisionOf(t, profile, alter(formulaLimits(), func(l *formula.Limits) { l.Rows = 2; l.Work = 100000 }), wholeVolume("100", "1000", "10", "8", "6"), 3)
	wideCompiled, err := CompileWith(profile, wide, policy(formulaRule(wideGiven, "price")), []FormulaRevision{wideGiven})
	if err != nil {
		t.Fatal(err)
	}
	_, err = wideCompiled.Rate([]Line{usage("a", "1", "gb"), usage("b", "1", "gb"), usage("c", "1", "gb")})
	wantErr(t, err, ErrLimit, "three lines against two formula rows")
}

func TestTheSameInputAndRevisionGiveTheSameBytes(t *testing.T) {
	profile := testProfile(t)
	lines := []Line{usage("b", "4999.5", "gb"), usage("a", "1000.5", "gb"), {ID: "c", Class: ServiceFee, Cost: "1", Currency: "KRW"}}
	var first []byte
	for round := 0; round < 3; round++ {
		given := revisionOf(t, profile, formulaLimits(), wholeVolume("100", "1000", "10", "8", "6"), 3)
		compiled, err := CompileWith(profile, testLimits(), policy(formulaRule(given, "price")), []FormulaRevision{given})
		if err != nil {
			t.Fatal(err)
		}
		out, err := compiled.Rate(lines)
		if err != nil {
			t.Fatal(err)
		}
		encoded, _ := json.Marshal(out)
		if first == nil {
			first = encoded
		} else if string(encoded) != string(first) {
			t.Fatalf("round %d differs", round)
		}
		lines[0], lines[1] = lines[1], lines[0]
	}
}

func TestRulesAndResultsWithoutFormulasKeepTheirJSON(t *testing.T) {
	rule := Rule{ID: "r", Level: Default, Type: Markup, Rate: "0.1", Discounts: []Discount{{Percent: "0.1"}}}
	encoded, _ := json.Marshal(rule)
	if string(encoded) != `{"ID":"r","Level":"default","Key":"","Type":"markup","Rate":"0.1","Margin":"","Price":{"Amount":"","Per":0},"Included":"","Tiers":null,"Amount":"","Discounts":[{"Percent":"0.1","Fixed":""}],"Minimum":"","Maximum":""}` {
		t.Errorf("rule: %s", encoded)
	}
	line, _ := json.Marshal(cost("a", "1"))
	if string(line) != `{"ID":"a","Class":"csp_usage","SKU":"","Service":"","Group":"","Cost":"1","Quantity":"","Currency":"KRW"}` {
		t.Errorf("line: %s", line)
	}
	out := rate(t, policy(byDefault(PassThrough, nil)), cost("a", "1"))
	result, _ := json.Marshal(out)
	if strings.Contains(string(result), "Formulas") {
		t.Errorf("result: %s", result)
	}
	ref, _ := json.Marshal(Rule{ID: "f", Level: Default, Type: Formula, Formula: &FormulaRef{Set: "s", Target: "t", Revision: 2, Digest: "d"}})
	if !strings.HasSuffix(string(ref), `"Maximum":"","Formula":{"Set":"s","Target":"t","Revision":2,"Digest":"d"}}`) {
		t.Errorf("a formula rule: %s", ref)
	}
}

func TestCompileWithoutFormulasMatchesCompile(t *testing.T) {
	profile := testProfile(t)
	for _, each := range pinCases() {
		plain, err := Compile(profile, testLimits(), each.policy)
		if err != nil {
			t.Fatal(err)
		}
		with, err := CompileWith(profile, testLimits(), each.policy, nil)
		if err != nil {
			t.Fatal(err)
		}
		a, _ := plain.Rate(each.lines)
		b, _ := with.Rate(each.lines)
		left, _ := json.Marshal(a)
		right, _ := json.Marshal(b)
		if string(left) != string(right) {
			t.Errorf("%s differs", each.name)
		}
	}
}

var formulaPins = map[string]string{
	"volume first": "608 710fc941a4d7b7386049f601d4f293367778e9ff010eaa3b25ae142e8ad1f14d",
	"volume third": "36000 5a79c97fd1724447c1067cd5f2d75d34cdc0e422639e53f2b3e22af6e21eaedb",
	"cost":         "147 3ee1ad5ce75bcc709130e2d7a21f7f128291ee31c6428670d5a78745c6cf81fd",
	"unit held":    "0 b3d20cc242d7ff9fb420de3a4ee31d45cd3c68bd75545c55e09c9b8bdd9525e8",
	"reason held":  "0 f893d886596793dd064a0cd1b1b18f5c18826d6c82f1f7e56f7afec74b1b4217",
	"unknown held": "0 0456d1de53262836139fc4d27cfd21041123dcd4a331d91d6b9fdeb4f9020c20",
}

func TestFormulaResultsArePinned(t *testing.T) {
	divided := formula.Set{Rows: usageRows, Formulas: []formula.Formula{
		ff("volume", gb, "0.0001", fsum("quantity")),
		ff("over", gb, "0.0001", fo(formula.NodeSub, fr("volume"), fc("5", gb))),
		ff("price", krw, "1", fo(formula.NodeDiv, fo(formula.NodeMul, fr("volume"), fc("10", perGB)), fo(formula.NodeDiv, fr("over"), fr("over"))))}}
	volume := wholeVolume("100", "1000", "10", "8", "6")
	cases := map[string]func() (Result, error){
		"volume first": func() (Result, error) {
			return withFormula(t, volume, usage("a", "20.5", "gb"), usage("b", "40.25", "gb"))
		},
		"volume third": func() (Result, error) {
			return withFormula(t, volume, usage("a", "1000.5", "gb"), usage("b", "4999.5", "gb"))
		},
		"cost":         func() (Result, error) { return withFormula(t, markupSet("1.1"), cost("a", "100"), cost("b", "33.33")) },
		"unit held":    func() (Result, error) { return withFormula(t, volume, usage("a", "1", "gb"), usage("b", "1", "tb")) },
		"reason held":  func() (Result, error) { return withFormula(t, divided, usage("a", "2", "gb"), usage("b", "3", "gb")) },
		"unknown held": func() (Result, error) { return withFormula(t, volume, usage("a", "2", "gb"), cost("b", "5")) },
	}
	for name, run := range cases {
		out, err := run()
		if err != nil {
			t.Fatal(err)
		}
		encoded, _ := json.Marshal(out)
		sum := sha256.Sum256(encoded)
		if got := out.Total + " " + hex.EncodeToString(sum[:]); got != formulaPins[name] {
			t.Errorf("%q: %q,", name, got)
		}
	}
}

func TestASetWithoutRowsIsDistributedByCost(t *testing.T) {
	fee := formula.Set{Formulas: []formula.Formula{ff("price", krw, "1", fc("90", krw))}}
	out, err := withFormula(t, fee, cost("a", "1"), cost("b", "2"))
	if err != nil {
		t.Fatal(err)
	}
	if got := charges(out); got != "pool/rated/a=30 pool/rated/b=60" {
		t.Fatalf("a fee distributed by cost: %s", got)
	}
	out, err = withFormula(t, fee, cost("a", "1"), usage("b", "2", "gb"))
	if err != nil {
		t.Fatal(err)
	}
	if got := excluded(out); got != "a:rule_held b:cost_not_known" || out.Total != "0" {
		t.Fatalf("a line without the cost the distribution needs: %s", got)
	}
}
