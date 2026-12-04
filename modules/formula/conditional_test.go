package formula

import (
	"strings"
	"testing"
)

var condition = Type{Kind: KindCondition}

func when(test, then, otherwise Node) Node {
	return Node{Kind: NodeIf, Operands: []Node{test, then, otherwise}}
}

func volume(threshold Node) Set {
	price := func(amount string) Node {
		return op(NodeMul, vr("quantity"), con(amount, Type{Kind: KindPrice, Currency: "KRW", Unit: "gb"}))
	}
	formula := fm("price", krw, when(op(NodeLe, vr("quantity"), threshold), price("10"), price("8")))
	formula.Quantum = "1"
	return setOf(vars(decl("quantity", gb)), formula)
}

func TestTheWholeVolumeExample(t *testing.T) {
	set := volume(con("1000", gb))
	for quantity, want := range map[string]string{
		"999": "price=9990(9990)", "1000": "price=10000(10000)", "1001": "price=8008(8008)",
		"1000.5": "price=8004(8004)", "999.95": "price=10000(19999/2)", "0": "price=0(0)",
	} {
		if got := value(t, set, "price", "quantity", quantity); got != want {
			t.Errorf("%s gb: %s, by hand %s", quantity, got, want)
		}
	}
	if got := value(t, set, "price"); got != "price:variable_not_known" {
		t.Errorf("no quantity: %s", got)
	}
	if got := check(t, volume(con("1000", number))); got != "type_mismatch@price" {
		t.Errorf("a threshold written as a number against a quantity: %s", got)
	}
}

func TestComparisonsAreExact(t *testing.T) {
	ab := vars(decl("a", number), decl("b", number))
	pick := func(comparison string) Set {
		return setOf(ab, fm("f", number, when(op(comparison, vr("a"), vr("b")), con("1", number), con("0", number))))
	}
	cases := []struct{ a, b, lt, le, eq string }{
		{"1", "2", "1", "1", "0"},
		{"2", "1", "0", "0", "0"},
		{"2", "2.000", "0", "1", "1"},
		{"-0.000001", "0", "1", "1", "0"},
		{"-3", "-2.5", "1", "1", "0"},
		{"0.333333", "0.333334", "1", "1", "0"},
	}
	for _, c := range cases {
		for comparison, want := range map[string]string{NodeLt: c.lt, NodeLe: c.le, NodeEq: c.eq} {
			got := value(t, pick(comparison), "f", "a", c.a, "b", c.b)
			if got != "f="+want+"("+want+")" {
				t.Errorf("%s(%s, %s): %s", comparison, c.a, c.b, got)
			}
		}
	}
	thirds := setOf(ab,
		fm("third", number, op(NodeDiv, vr("a"), vr("b"))),
		fm("f", number, when(op(NodeEq, op(NodeMul, ref("third"), vr("b")), vr("a")), con("1", number), con("0", number))))
	if got := value(t, thirds, "f", "a", "1", "b", "3"); got != "f=1(1) third=0.33(1/3)" {
		t.Errorf("a share is seen exact: %s", got)
	}
}

func TestAnAmountIsComparedAsTheTreeHoldsIt(t *testing.T) {
	set := setOf(vars(decl("cost", usd)),
		fm("fee", usd, op(NodeMul, vr("cost"), con("0.015", number))),
		fm("f", number, when(op(NodeEq, ref("fee"), con("0.5", usd)), con("1", number), con("0", number))))
	if got := value(t, set, "f", "cost", "33.3"); got != "f=1(1) fee=0.5(999/2000)" {
		t.Errorf("a referenced amount is rounded before it is compared: %s", got)
	}
	exact := setOf(vars(decl("cost", usd)),
		fm("f", number, when(op(NodeEq, op(NodeMul, vr("cost"), con("0.015", number)), con("0.5", usd)), con("1", number), con("0", number))))
	if got := value(t, exact, "f", "cost", "33.3"); got != "f=0(0)" {
		t.Errorf("an amount inside the tree is exact: %s", got)
	}
}

func TestBranchesAreChosenLazily(t *testing.T) {
	abc := vars(decl("a", number), decl("b", number), decl("c", number))
	guarded := setOf(abc, fm("f", number, when(op(NodeEq, vr("b"), con("0", number)), con("0", number), op(NodeDiv, vr("a"), vr("b")))))
	exposed := setOf(abc, fm("f", number, when(op(NodeEq, vr("b"), con("0", number)), op(NodeDiv, vr("a"), vr("b")), con("0", number))))
	margin := setOf(abc, fm("f", number, when(op(NodeLt, vr("b"), con("1", number)), op(NodeGrossUp, vr("a"), vr("b")), vr("a"))))
	unknown := setOf(abc, fm("f", number, when(op(NodeLt, vr("a"), vr("b")), vr("a"), vr("c"))))
	inCondition := setOf(abc, fm("f", number, when(op(NodeLt, op(NodeDiv, vr("a"), vr("b")), con("1", number)), con("1", number), con("2", number))))
	cases := []struct {
		name   string
		set    Set
		inputs []string
		want   string
	}{
		{"a division by zero in the branch not taken", guarded, []string{"a", "1", "b", "0"}, "f=0(0)"},
		{"the division in the branch taken", guarded, []string{"a", "1", "b", "3"}, "f=0.33(1/3)"},
		{"a division by zero in the branch taken", exposed, []string{"a", "1", "b", "0"}, "f:division_by_zero"},
		{"a margin out of range not taken", margin, []string{"a", "5", "b", "1"}, "f=5(5)"},
		{"a margin in range taken", margin, []string{"a", "5", "b", "0.5"}, "f=10(10)"},
		{"a margin out of range taken", margin, []string{"a", "5", "b", "-0.5"}, "f:margin_out_of_range"},
		{"an unknown value not taken", unknown, []string{"a", "1", "b", "2"}, "f=1(1)"},
		{"an unknown value taken", unknown, []string{"a", "2", "b", "1"}, "f:variable_not_known"},
		{"an unknown value in the condition", unknown, []string{"b", "1", "c", "3"}, "f:variable_not_known"},
		{"an unknown right operand of the condition", unknown, []string{"a", "1", "c", "3"}, "f:variable_not_known"},
		{"a division by zero in the condition", inCondition, []string{"a", "1", "b", "0"}, "f:division_by_zero"},
		{"the condition holds", inCondition, []string{"a", "1", "b", "2"}, "f=1(1)"},
		{"the condition fails", inCondition, []string{"a", "2", "b", "2"}, "f=2(2)"},
	}
	for _, c := range cases {
		if got := value(t, c.set, "f", c.inputs...); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestReferencesInABranchNotTakenAreStillComputed(t *testing.T) {
	a := vars(decl("a", number), decl("b", number))
	cube := fm("g", number, op(NodeMul, op(NodeMul, vr("a"), vr("a")), vr("a")))
	viaReference := setOf(a, cube, fm("f", number, when(op(NodeLt, vr("b"), con("2", number)), con("5", number), ref("g"))))
	big := "999999999999"
	if _, err := must(t, viaReference).Evaluate("f", in("a", big, "b", "1")); kind(err) != "limit" {
		t.Fatalf("a limit error of a reference in the branch not taken: %v", err)
	}
	if got := value(t, viaReference, "f", "a", "2", "b", "1"); got != "f=5(5) g=8(8)" {
		t.Fatalf("a reference in the branch not taken: %s", got)
	}
	share := setOf(a, fm("g", number, op(NodeDiv, vr("a"), vr("b"))), fm("f", number, when(op(NodeEq, vr("b"), con("0", number)), con("0", number), ref("g"))))
	if got := value(t, share, "f", "a", "1", "b", "0"); got != "f=0(0) g:division_by_zero" {
		t.Fatalf("a reason of a reference in the branch not taken: %s", got)
	}
	inline := setOf(a, fm("f", number, when(op(NodeLt, vr("b"), con("2", number)), con("5", number), op(NodeMul, op(NodeMul, vr("a"), vr("a")), vr("a")))))
	if got := value(t, inline, "f", "a", big, "b", "1"); got != "f=5(5)" {
		t.Fatalf("digits in the branch not taken: %s", got)
	}
	if _, err := must(t, inline).Evaluate("f", in("a", big, "b", "3")); kind(err) != "limit" {
		t.Fatalf("digits in the branch taken: %v", err)
	}
	inTest := setOf(a, fm("f", number, when(op(NodeLt, op(NodeMul, op(NodeMul, vr("a"), vr("a")), vr("a")), vr("b")), con("5", number), con("6", number))))
	deeper := testLimits()
	deeper.Depth = 6
	compiled, found, err := Compile(testProfile(t), deeper, inTest)
	if err != nil || compiled == nil {
		t.Fatalf("compile: %v %v", err, found)
	}
	if _, err := compiled.Evaluate("f", in("a", big, "b", "3")); kind(err) != "limit" {
		t.Fatalf("digits in the condition: %v", err)
	}
}

func TestConditionsAreTyped(t *testing.T) {
	ab := vars(decl("a", number), decl("b", number), decl("m", usd), decl("q", hour))
	lt := op(NodeLt, vr("a"), vr("b"))
	one, two := con("1", number), con("2", number)
	cases := map[string]struct {
		output Type
		root   Node
		want   string
	}{
		"a choice of numbers":                     {number, when(lt, one, two), ""},
		"a choice of amounts":                     {usd, when(op(NodeEq, vr("m"), con("0", usd)), vr("m"), con("1", usd)), ""},
		"a comparison of quantities":              {number, when(op(NodeLe, vr("q"), con("3", hour)), one, two), ""},
		"a nested choice":                         {number, when(lt, when(op(NodeEq, vr("a"), one), one, two), two), ""},
		"a choice as an operand":                  {number, op(NodeAdd, when(lt, one, two), one), ""},
		"a comparison as the output":              {number, lt, "type_mismatch@f"},
		"a comparison as an operand":              {number, op(NodeAdd, lt, one), "type_mismatch@f"},
		"a comparison multiplied":                 {number, op(NodeMul, one, lt), "type_mismatch@f"},
		"a comparison grossed up":                 {number, op(NodeGrossUp, lt, con("0.1", number)), "type_mismatch@f"},
		"a comparison as a margin":                {number, op(NodeGrossUp, one, lt), "type_mismatch@f"},
		"a comparison of comparisons":             {number, when(op(NodeEq, lt, lt), one, two), "type_mismatch@f"},
		"a comparison as a branch":                {number, when(lt, lt, lt), "type_mismatch@f"},
		"a number as the condition":               {number, when(one, one, two), "type_mismatch@f"},
		"an amount as the condition":              {usd, when(vr("m"), vr("m"), vr("m")), "type_mismatch@f"},
		"branches of other types":                 {number, when(lt, one, vr("m")), "type_mismatch@f"},
		"branches of other currencies":            {usd, when(lt, vr("m"), con("1", krw)), "type_mismatch@f"},
		"a comparison of other types":             {number, when(op(NodeLt, vr("a"), vr("m")), one, two), "type_mismatch@f"},
		"a comparison of other units":             {number, when(op(NodeLe, vr("q"), con("3", gb)), one, two), "type_mismatch@f"},
		"a comparison of a number to a q":         {number, when(op(NodeEq, vr("q"), one), one, two), "type_mismatch@f"},
		"a choice of another output":              {usd, when(lt, one, two), "type_mismatch@f"},
		"an unknown name in the test":             {number, when(op(NodeLt, vr("x"), one), one, two), "unknown_name@f"},
		"an unknown name in a branch":             {number, when(lt, vr("x"), vr("m")), "unknown_name@f"},
		"a choice of comparisons as a test":       {number, when(when(lt, lt, lt), one, two), "type_mismatch@f"},
		"branches typed beside an unknown test":   {number, when(op(NodeLt, vr("x"), one), op(NodeAdd, one, vr("m")), two), "unknown_name@f type_mismatch@f"},
		"a branch checked beside an unknown test": {number, when(op(NodeLt, vr("x"), one), op(NodeDiv, one, con("0", number)), two), "unknown_name@f constant_division_by_zero@f"},
	}
	for name, c := range cases {
		if got := check(t, setOf(ab, fm("f", c.output, c.root))); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestADeclaredConditionAndAWrongArityAreMalformed(t *testing.T) {
	ab := vars(decl("a", number), decl("b", number))
	lt := op(NodeLt, vr("a"), vr("b"))
	one := con("1", number)
	cases := map[string]Set{
		"a condition constant":         setOf(ab, fm("f", number, when(con("1", condition), one, one))),
		"a condition output":           setOf(ab, fm("f", condition, lt)),
		"a choice of two":              setOf(ab, fm("f", number, Node{Kind: NodeIf, Operands: []Node{lt, one}})),
		"a choice of four":             setOf(ab, fm("f", number, Node{Kind: NodeIf, Operands: []Node{lt, one, one, one}})),
		"a choice of none":             setOf(ab, fm("f", number, Node{Kind: NodeIf})),
		"a comparison of one":          setOf(ab, fm("f", number, when(Node{Kind: NodeLe, Operands: []Node{one}}, one, one))),
		"a comparison of three":        setOf(ab, fm("f", number, when(Node{Kind: NodeEq, Operands: []Node{one, one, one}}, one, one))),
		"a comparison with a number":   setOf(ab, fm("f", number, when(Node{Kind: NodeLt, Number: "1", Operands: []Node{one, one}}, one, one))),
		"a choice with a name":         setOf(ab, fm("f", number, Node{Kind: NodeIf, Name: "a", Operands: []Node{lt, one, one}})),
		"a choice with a type":         setOf(ab, fm("f", number, Node{Kind: NodeIf, Type: number, Operands: []Node{lt, one, one}})),
		"a comparison with a formula":  setOf(ab, fm("f", number, when(Node{Kind: NodeEq, Formula: "g", Operands: []Node{one, one}}, one, one))),
		"a binary operation of three":  setOf(ab, fm("f", number, Node{Kind: NodeAdd, Operands: []Node{one, one, one}})),
		"an unknown kind of node":      setOf(ab, fm("f", number, Node{Kind: "and", Operands: []Node{lt, lt}})),
		"a malformed node in a branch": setOf(ab, fm("f", number, when(lt, one, con("x", number)))),
	}
	for name, set := range cases {
		if got := check(t, set); got != "malformed@f" {
			t.Errorf("%s: %q", name, got)
		}
	}
	if got := check(t, setOf(vars(decl("c", condition)), fm("f", number, con("1", number)))); got != "malformed@" {
		t.Errorf("a condition variable: %q", got)
	}
}

func TestConditionalsAreBoundedAndOrderedWithOtherFindings(t *testing.T) {
	a, b := vr("a"), vr("b")
	ab := vars(decl("a", number), decl("b", number))
	lt := op(NodeLt, a, b)
	fifteen := when(lt, when(lt, a, b), op(NodeAdd, op(NodeAdd, a, b), b))
	seventeen := when(lt, when(lt, a, b), op(NodeAdd, op(NodeAdd, a, b), op(NodeAdd, a, b)))
	five := when(lt, a, op(NodeAdd, op(NodeAdd, op(NodeAdd, a, b), b), b))
	cases := []struct {
		name string
		set  Set
		want string
	}{
		{"fifteen nodes", setOf(ab, fm("f", number, fifteen)), ""},
		{"seventeen nodes", setOf(ab, fm("f", number, seventeen)), "too_large@f"},
		{"depth five", setOf(ab, fm("f", number, five)), "too_deep@f"},
		{"too large before malformed", setOf(ab, fm("f", number, Node{Kind: NodeIf, Operands: []Node{lt, a}}), fm("g", number, seventeen)), "too_large@g malformed@f"},
		{"malformed before typing", setOf(ab, fm("f", number, Node{Kind: NodeIf, Operands: []Node{lt, a}}), fm("g", number, when(a, a, b))), "malformed@f"},
		{"typing in order", setOf(ab,
			fm("f", number, when(op(NodeLt, a, con("1", usd)), a, b)),
			fm("g", number, when(op(NodeLe, a, con("1", number)), op(NodeDiv, a, con("0", number)), vr("x"))),
			fm("h", number, when(lt, op(NodeGrossUp, a, con("1", number)), ref("h")))),
			"unknown_name@g type_mismatch@f constant_division_by_zero@g margin_out_of_range@h cycle@h"},
		{"a constant division by zero in a branch not taken is still refused", setOf(ab, fm("f", number, when(op(NodeLt, con("1", number), con("2", number)), a, op(NodeDiv, a, con("0", number))))), "constant_division_by_zero@f"},
		{"ranks with choices", setOf(ab, fm("f", number, when(lt, a, b)), Formula{ID: "g", Target: "f", Rank: 1, Output: number, Quantum: "1", Mode: "floor", Root: when(lt, b, a)}), "rank_conflict@f rank_conflict@g"},
	}
	for _, c := range cases {
		if got := check(t, c.set); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestTheLabelFollowsTheContent(t *testing.T) {
	r, _ := open(t)
	v1, err := r.Draft("ws", "one", 1, "author", plain("2"))
	if err != nil || v1.Digest != printed("formula_v1", "1", "cost", "money", "USD", "", "1",
		"price", "price", "1", "money", "USD", "", "0.01", "half_even", "mul", "variable", "cost", "constant", "2", "number", "", "") {
		t.Fatalf("a v1 print: %v %s", err, v1.Digest)
	}
	if v1.Digest != "6a30e8f3df0c8fce7b9610ddcde832d7b4a8292b7c1ece0eaf131868318bb6d1" {
		t.Errorf("a v1 digest moved: %s", v1.Digest)
	}
	v2, err := r.Draft("ws", "two", 1, "author", volume(con("1000", gb)))
	want := printed("formula_v2", "1", "quantity", "quantity", "", "gb", "0", "1",
		"price", "price", "1", "money", "KRW", "", "1", "half_even",
		"if", "le", "variable", "quantity", "constant", "1000", "quantity", "", "gb",
		"mul", "variable", "quantity", "constant", "10", "price", "KRW", "gb",
		"mul", "variable", "quantity", "constant", "8", "price", "KRW", "gb")
	if err != nil || v2.Digest != want {
		t.Fatalf("a v2 print: %v %s", err, v2.Digest)
	}
	if v2.Digest != "061ab46550466579c8fc48a12105edc78e246d3fba2e7a8c2a21dab8c2a05ff1" {
		t.Errorf("a v2 digest moved: %s", v2.Digest)
	}
	seen := map[string]bool{v2.Digest: true}
	for number, change := range []func(*Set){
		func(s *Set) { s.Formulas[0].Root.Operands[0].Kind = NodeLt },
		func(s *Set) { s.Formulas[0].Root.Operands[0].Kind = NodeEq },
		func(s *Set) {
			s.Formulas[0].Root.Operands[1], s.Formulas[0].Root.Operands[2] = s.Formulas[0].Root.Operands[2], s.Formulas[0].Root.Operands[1]
		},
	} {
		set := volume(con("1000", gb))
		change(&set)
		view, err := r.Draft("ws", "two", number+2, "author", set)
		if err != nil || seen[view.Digest] {
			t.Errorf("change %d: %v %s", number, err, view.Digest)
		}
		seen[view.Digest] = true
	}
	for _, set := range []string{"one", "two"} {
		if _, err := r.RunCheck("ws", set, 1, "checker"); err != nil {
			t.Fatal(err)
		}
	}
	first, err := r.EvaluateRevision("ws", "one", 1, "price", in("cost", "10"))
	if err != nil || first.Semantics != "formula_v1" {
		t.Fatalf("v1 result: %v %+v", err, first)
	}
	second, err := r.EvaluateRevision("ws", "two", 1, "price", in("quantity", "1001"))
	if err != nil || second.Semantics != "formula_v2" || shown(second) != "price=8008(8008)" || second.Digest != v2.Digest {
		t.Fatalf("v2 result: %v %+v", err, second)
	}
	nested := setOf(vars(decl("a", number)), fm("f", number, op(NodeAdd, vr("a"), when(op(NodeEq, vr("a"), con("0", number)), vr("a"), vr("a")))))
	if got := must(t, nested); got.semantics != SemanticsV2 {
		t.Errorf("a choice below the root: %s", got.semantics)
	}
	deep := setOf(vars(decl("a", number)), fm("g", number, vr("a")), fm("f", number, op(NodeMul, vr("a"), op(NodeAdd, vr("a"), when(op(NodeLe, vr("a"), ref("g")), vr("a"), vr("a"))))))
	if semantics(deep) != SemanticsV2 {
		t.Errorf("a choice in the second formula below two levels: %s", semantics(deep))
	}
	if semantics(plain("2")) != Semantics || semantics(Set{}) != Semantics {
		t.Errorf("a set without choices: %s", semantics(plain("2")))
	}
}

func TestConditionalContentIsACopy(t *testing.T) {
	r, _ := open(t)
	set := volume(con("1000", gb))
	if _, err := r.Draft("ws", "set", 1, "author", set); err != nil {
		t.Fatal(err)
	}
	set.Formulas[0].Root.Operands[2].Operands[1].Number = "1"
	stored, err := r.Content("ws", "set", 1)
	if err != nil || len(stored.Formulas[0].Root.Operands) != 3 || stored.Formulas[0].Root.Operands[2].Operands[1].Number != "8" {
		t.Fatalf("stored: %v %+v", err, stored)
	}
	stored.Formulas[0].Root.Operands[2].Operands[1].Number = "1"
	stored.Formulas[0].Root.Operands = stored.Formulas[0].Root.Operands[:2]
	again, _ := r.Content("ws", "set", 1)
	if len(again.Formulas[0].Root.Operands) != 3 || again.Formulas[0].Root.Operands[2].Operands[1].Number != "8" {
		t.Fatalf("a read shares the tree: %+v", again)
	}
	compiled := must(t, set)
	set.Formulas[0].Root.Operands[1] = con("0", krw)
	if got, err := compiled.Evaluate("price", in("quantity", "1")); err != nil || !strings.HasPrefix(shown(got), "price=10(") {
		t.Fatalf("a compiled choice after the caller changed its tree: %v %s", err, shown(got))
	}
}
