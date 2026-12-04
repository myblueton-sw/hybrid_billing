package formula

import (
	"strings"
	"testing"
)

func rowSum(operand Node) Node { return Node{Kind: NodeSum, Operands: []Node{operand}} }

func rowsOf(rows ...[]string) [][]Input {
	out := [][]Input{}
	for _, row := range rows {
		out = append(out, in(row...))
	}
	return out
}

func pooled(variables, rows []Variable, formulas ...Formula) Set {
	return Set{Variables: variables, Rows: rows, Formulas: formulas}
}

func summed(t testing.TB, set Set, target string, inputs []Input, rows [][]Input) (string, error) {
	t.Helper()
	result, err := must(t, set).EvaluateRows(target, inputs, rows)
	if err != nil {
		return "", err
	}
	return shown(result), nil
}

func TestSumsOverRows(t *testing.T) {
	set := pooled(nil, vars(decl("q", gb)), fm("total", gb, rowSum(vr("q"))))
	cases := []struct {
		name string
		rows [][]Input
		want string
	}{
		{"zero rows", rowsOf(), "total=0(0)"},
		{"no rows at all", nil, "total=0(0)"},
		{"one row", rowsOf([]string{"q", "2.5"}), "total=2.5(5/2)"},
		{"rows up to the limit", rowsOf([]string{"q", "1"}, []string{"q", "2"}, []string{"q", "3"}, []string{"q", "4.255"}), "total=10.26(2051/200)"},
		{"a row without the value", rowsOf([]string{"q", "1"}, []string{}), "total:variable_not_known"},
		{"a row with an empty value", rowsOf([]string{"q", "1"}, []string{"q", ""}), "total:variable_not_known"},
		{"an unknown value in the first row", rowsOf([]string{"q", ""}, []string{"q", "1"}), "total:variable_not_known"},
	}
	for _, c := range cases {
		got, err := summed(t, set, "total", nil, c.rows)
		if err != nil || got != c.want {
			t.Errorf("%s: %v %s, want %s", c.name, err, got, c.want)
		}
	}
	if result, err := must(t, set).Evaluate("total", nil); err != nil || shown(result) != "total=0(0)" || result.Semantics != SemanticsV2 {
		t.Fatalf("evaluation without rows: %v %+v", err, result)
	}
	five := rowsOf([]string{"q", "1"}, []string{"q", "1"}, []string{"q", "1"}, []string{"q", "1"}, []string{"q", "1"})
	if _, err := summed(t, set, "total", nil, five); kind(err) != "limit" {
		t.Fatalf("one row beyond the limit: %v", err)
	}
	unread := rowsOf([]string{"bad name", "x"}, []string{"q", "y"}, []string{"a", "1"}, []string{"q", "1", "q", "2"}, []string{"q", "z"})
	if _, err := summed(t, set, "bad name", in("bad name", "x"), unread); kind(err) != "limit" {
		t.Fatalf("the count of rows is judged before any row is read: %v", err)
	}
}

func TestRowsAreJudgedLikeInputs(t *testing.T) {
	set := pooled(vars(decl("a", number)), vars(decl("q", number)), fm("f", number, op(NodeMul, vr("a"), rowSum(vr("q")))))
	if got, err := summed(t, set, "f", in("a", "2"), rowsOf([]string{"q", "1"}, []string{"q", "0.5"})); err != nil || got != "f=3(3)" {
		t.Fatalf("a scalar beside a sum: %v %s", err, got)
	}
	seven := []string{}
	for _, name := range []string{"q", "b", "c", "d", "e", "g", "h"} {
		seven = append(seven, name, "1")
	}
	cases := []struct {
		name   string
		inputs []Input
		rows   [][]Input
		want   string
	}{
		{"a row names a scalar", in("a", "1"), rowsOf([]string{"a", "1"}), "invalid"},
		{"an input names a row", in("q", "1"), rowsOf(), "invalid"},
		{"a row names nothing declared", in("a", "1"), rowsOf([]string{"x", "1"}), "invalid"},
		{"a row names a value twice", in("a", "1"), rowsOf([]string{"q", "1", "q", "2"}), "invalid"},
		{"a row value is not a number", in("a", "1"), rowsOf([]string{"q", "1"}, []string{"q", "x"}), "invalid"},
		{"a row name is not an identifier", in("a", "1"), rowsOf([]string{"q r", "1"}), "invalid"},
		{"a row value has too many digits", in("a", "1"), rowsOf([]string{"q", "1.0000001"}), "invalid"},
		{"a row holds more values than the limit", in("a", "1"), rowsOf(seven), "limit"},
		{"a malformed input before a malformed row", in("a", "x"), rowsOf([]string{"q", "y"}), "invalid"},
		{"a target that is not an identifier", in("a", "1"), rowsOf([]string{"q", "1"}), "invalid"},
	}
	for _, c := range cases {
		target := "f"
		if strings.Contains(c.name, "target") {
			target = "f g"
		}
		if _, err := summed(t, set, target, c.inputs, c.rows); kind(err) != c.want {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	if _, err := summed(t, set, "g", in("a", "1"), rowsOf([]string{"q", "1"})); kind(err) != "not_found" {
		t.Errorf("an unknown target: %v", err)
	}
}

func TestTheDigitLimitAppliesAfterEveryAddition(t *testing.T) {
	limits := testLimits()
	limits.Digits = 3
	compiled, found, err := Compile(testProfile(t), limits, pooled(nil, vars(decl("n", number)), fm("f", number, rowSum(vr("n")))))
	if err != nil || compiled == nil {
		t.Fatalf("compile: %v %v", err, found)
	}
	if _, err := compiled.EvaluateRows("f", nil, rowsOf([]string{"n", "999"}, []string{"n", "1"}, []string{"n", "-1"})); kind(err) != "limit" {
		t.Fatalf("a running total of 1000 that ends at 999: %v", err)
	}
	result, err := compiled.EvaluateRows("f", nil, rowsOf([]string{"n", "999"}, []string{"n", "-1"}, []string{"n", "1"}))
	if err != nil || shown(result) != "f=999(999)" {
		t.Fatalf("running totals within the limit: %v %s", err, shown(result))
	}
	if _, err := compiled.EvaluateRows("f", nil, rowsOf([]string{"n", "1000"})); kind(err) != "limit" {
		t.Fatalf("the first addition: %v", err)
	}
	if _, err := compiled.EvaluateRows("f", nil, rowsOf([]string{"n", "0.001"})); kind(err) != "limit" {
		t.Fatalf("a denominator of four digits: %v", err)
	}
}

func TestASumOfMoneyIsRoundedOnce(t *testing.T) {
	set := pooled(nil, vars(decl("cost", usd)), fm("f", usd, rowSum(vr("cost"))))
	three := rowsOf([]string{"cost", "0.004"}, []string{"cost", "0.004"}, []string{"cost", "0.004"})
	if got, err := summed(t, set, "f", nil, three); err != nil || got != "f=0.01(3/250)" {
		t.Fatalf("three amounts below the quantum: %v %s", err, got)
	}
	mixed := pooled(nil, vars(decl("cost", usd)), fm("f", usd, op(NodeAdd, rowSum(vr("cost")), con("1", krw))))
	if got := check(t, mixed); got != "type_mismatch@f" {
		t.Fatalf("a sum of dollars added to won: %s", got)
	}
	referenced := pooled(nil, vars(decl("cost", usd)), fm("g", usd, rowSum(vr("cost"))), fm("f", usd, op(NodeMul, ref("g"), con("3", number))))
	if got, err := summed(t, referenced, "f", nil, three); err != nil || got != "f=0.03(3/100) g=0.01(3/250)" {
		t.Fatalf("a referenced sum of money is seen at its quantum: %v %s", err, got)
	}
}

func volumeOverRows() Set {
	price := func(amount string) Node {
		return op(NodeMul, rowSum(vr("quantity")), con(amount, Type{Kind: KindPrice, Currency: "KRW", Unit: "gb"}))
	}
	formula := fm("price", krw, when(op(NodeLe, rowSum(vr("quantity")), con("1000", gb)), price("10"), price("8")))
	formula.Quantum = "1"
	return pooled(nil, vars(decl("quantity", gb)), formula)
}

func TestTheWholeVolumeExampleOverRows(t *testing.T) {
	set := volumeOverRows()
	cases := []struct {
		rows [][]Input
		want string
	}{
		{rowsOf([]string{"quantity", "500"}, []string{"quantity", "499"}), "price=9990(9990)"},
		{rowsOf([]string{"quantity", "500"}, []string{"quantity", "500"}), "price=10000(10000)"},
		{rowsOf([]string{"quantity", "500"}, []string{"quantity", "501"}), "price=8008(8008)"},
		{rowsOf([]string{"quantity", "250"}, []string{"quantity", "250"}, []string{"quantity", "250"}, []string{"quantity", "250.5"}), "price=8004(8004)"},
		{rowsOf([]string{"quantity", "999.95"}), "price=10000(19999/2)"},
		{rowsOf(), "price=0(0)"},
		{rowsOf([]string{"quantity", "600"}, []string{}), "price:variable_not_known"},
	}
	for _, c := range cases {
		if got, err := summed(t, set, "price", nil, c.rows); err != nil || got != c.want {
			t.Errorf("%v: %v %s, by hand %s", c.rows, err, got, c.want)
		}
	}
}

func TestBranchesInsideAndAroundASumAreLazy(t *testing.T) {
	a := vars(decl("a", number))
	q := vars(decl("q", number))
	inside := pooled(a, q, fm("f", number, rowSum(when(op(NodeLt, vr("a"), con("1", number)), vr("q"), con("0", number)))))
	around := pooled(a, q, fm("f", number, when(op(NodeLt, vr("a"), con("1", number)), rowSum(vr("q")), vr("a"))))
	tested := pooled(a, q, fm("f", number, rowSum(when(op(NodeLt, vr("q"), vr("a")), vr("q"), vr("a")))))
	guarded := pooled(a, q, fm("f", number, rowSum(when(op(NodeEq, vr("q"), con("0", number)), con("0", number), op(NodeDiv, vr("a"), vr("q"))))))
	exposed := pooled(a, q, fm("f", number, rowSum(when(op(NodeEq, vr("q"), con("0", number)), op(NodeDiv, vr("a"), vr("q")), con("0", number)))))
	unknown := rowsOf([]string{"q", "1"}, []string{})
	cases := []struct {
		name string
		set  Set
		a    string
		rows [][]Input
		want string
	}{
		{"an unknown row value in the branch taken", inside, "0", unknown, "f:variable_not_known"},
		{"an unknown row value in the branch not taken", inside, "2", unknown, "f=0(0)"},
		{"a sum with an unknown row value taken", around, "0", unknown, "f:variable_not_known"},
		{"a sum with an unknown row value not taken", around, "2", unknown, "f=2(2)"},
		{"an unknown row value in the condition", tested, "5", unknown, "f:variable_not_known"},
		{"row values in the condition", tested, "5", rowsOf([]string{"q", "1"}, []string{"q", "7"}), "f=6(6)"},
		{"a division by zero not taken in one row", guarded, "1", rowsOf([]string{"q", "0"}, []string{"q", "2"}), "f=0.5(1/2)"},
		{"a division by zero taken in one row", exposed, "1", rowsOf([]string{"q", "2"}, []string{"q", "0"}), "f:division_by_zero"},
	}
	for _, c := range cases {
		if got, err := summed(t, c.set, "f", in("a", c.a), c.rows); err != nil || got != c.want {
			t.Errorf("%s: %v %s, want %s", c.name, err, got, c.want)
		}
	}
}

func TestRowScopeFindings(t *testing.T) {
	a := vars(decl("a", number))
	q := vars(decl("q", gb), decl("n", number))
	cases := []struct {
		name string
		set  Set
		want string
	}{
		{"a sum of a row", pooled(a, q, fm("f", gb, rowSum(vr("q")))), ""},
		{"a sum of a row and a scalar", pooled(a, q, fm("f", gb, rowSum(op(NodeMul, vr("q"), vr("a"))))), ""},
		{"a sum of a scalar", pooled(a, nil, fm("f", number, rowSum(vr("a")))), ""},
		{"a sum of a constant", pooled(nil, q, fm("f", number, rowSum(con("1", number)))), ""},
		{"a row outside a sum", pooled(a, q, fm("f", gb, vr("q"))), "row_outside_sum@f"},
		{"a row beside a sum", pooled(a, q, fm("f", gb, op(NodeAdd, vr("q"), rowSum(vr("q"))))), "row_outside_sum@f"},
		{"a row in a condition outside a sum", pooled(a, q, fm("f", number, when(op(NodeLt, vr("n"), vr("a")), vr("a"), vr("a")))), "row_outside_sum@f"},
		{"a nested sum", pooled(a, q, fm("f", gb, rowSum(rowSum(vr("q"))))), "nested_sum@f"},
		{"a sum deep inside a sum", pooled(a, q, fm("f", gb, rowSum(op(NodeMul, vr("a"), rowSum(vr("q")))))), "nested_sum@f"},
		{"a row after a nested sum", pooled(a, q, fm("f", gb, rowSum(op(NodeAdd, rowSum(vr("q")), vr("q"))))), "nested_sum@f"},
		{"a reference in a sum", pooled(a, q, fm("g", number, vr("a")), fm("f", number, rowSum(op(NodeMul, vr("n"), ref("g"))))), "reference_in_sum@f"},
		{"a reference beside a sum", pooled(a, q, fm("g", number, vr("a")), fm("f", number, op(NodeMul, rowSum(vr("n")), ref("g")))), ""},
		{"a sum of a condition", pooled(a, q, fm("f", number, rowSum(op(NodeLt, vr("n"), vr("a"))))), "type_mismatch@f"},
		{"a sum of a condition as a condition", pooled(a, q, fm("f", number, when(rowSum(op(NodeLt, vr("n"), vr("a"))), vr("a"), vr("a")))), "type_mismatch@f"},
		{"a sum of another output", pooled(a, q, fm("f", number, rowSum(vr("q")))), "type_mismatch@f"},
		{"an unknown name in a sum", pooled(a, q, fm("f", number, rowSum(vr("x")))), "unknown_name@f"},
		{"an unknown reference in a sum", pooled(a, q, fm("f", number, rowSum(ref("x")))), "unknown_name@f reference_in_sum@f"},
		{"all three in order", pooled(a, q,
			fm("f", gb, vr("q")),
			fm("g", gb, rowSum(rowSum(vr("q")))),
			fm("h", number, rowSum(op(NodeMul, vr("n"), ref("i")))),
			fm("i", number, vr("a"))),
			"row_outside_sum@f nested_sum@g reference_in_sum@h"},
		{"after every earlier finding", pooled(a, q,
			fm("f", gb, op(NodeAdd, vr("q"), vr("x"))),
			fm("g", number, rowSum(rowSum(op(NodeAdd, vr("a"), con("1", usd))))),
			Formula{ID: "h", Target: "f", Rank: 1, Output: number, Quantum: "1", Mode: "floor", Root: op(NodeDiv, rowSum(ref("h")), con("0", number))}),
			"unknown_name@f type_mismatch@g constant_division_by_zero@h cycle@h rank_conflict@f rank_conflict@h row_outside_sum@f nested_sum@g reference_in_sum@h"},
	}
	for _, c := range cases {
		if got := check(t, c.set); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestRowDeclarationsAndASumOfOtherArityAreMalformed(t *testing.T) {
	a := vars(decl("a", number))
	q := vars(decl("q", number))
	one := con("1", number)
	cases := map[string]Set{
		"a sum of none":                 pooled(a, q, fm("f", number, Node{Kind: NodeSum})),
		"a sum of two":                  pooled(a, q, fm("f", number, Node{Kind: NodeSum, Operands: []Node{vr("q"), vr("q")}})),
		"a sum with a number":           pooled(a, q, fm("f", number, Node{Kind: NodeSum, Number: "1", Operands: []Node{vr("q")}})),
		"a sum with a name":             pooled(a, q, fm("f", number, Node{Kind: NodeSum, Name: "q", Operands: []Node{vr("q")}})),
		"a sum with a type":             pooled(a, q, fm("f", number, Node{Kind: NodeSum, Type: number, Operands: []Node{vr("q")}})),
		"a sum with a formula":          pooled(a, q, fm("f", number, Node{Kind: NodeSum, Formula: "g", Operands: []Node{vr("q")}})),
		"a malformed node in a sum":     pooled(a, q, fm("f", number, rowSum(con("x", number)))),
		"a malformed choice in a sum":   pooled(a, q, fm("f", number, rowSum(Node{Kind: NodeIf, Operands: []Node{one, one}}))),
		"a malformed comparison in sum": pooled(a, q, fm("f", number, rowSum(when(Node{Kind: NodeLe, Operands: []Node{one}}, one, one)))),
	}
	for name, set := range cases {
		if got := check(t, set); got != "malformed@f" {
			t.Errorf("%s: %q", name, got)
		}
	}
	declarations := map[string]Set{
		"a row of condition type":       pooled(a, vars(decl("q", condition)), fm("f", number, one)),
		"a row without a valid name":    pooled(a, vars(decl("q r", number)), fm("f", number, one)),
		"a row without a valid type":    pooled(a, vars(decl("q", Type{Kind: KindMoney})), fm("f", number, one)),
		"a row named like a variable":   pooled(a, vars(decl("a", number)), fm("f", number, one)),
		"two rows of one name":          pooled(a, vars(decl("q", number), decl("q", gb)), fm("f", number, one)),
		"a row named like a later row":  pooled(nil, vars(decl("q", number), decl("p", number), decl("q", number)), fm("f", number, one)),
		"a variable and a row with one": pooled(vars(decl("q", gb)), vars(decl("q", gb)), fm("f", number, one)),
	}
	for name, set := range declarations {
		if got := check(t, set); got != "malformed@" {
			t.Errorf("%s: %q", name, got)
		}
	}
	rows := []Variable{}
	for _, name := range []string{"r1", "r2", "r3"} {
		rows = append(rows, decl(name, number))
	}
	if got := check(t, pooled(vars(decl("a", number), decl("b", number), decl("c", number)), rows, fm("f", number, one))); got != "" {
		t.Errorf("six names: %q", got)
	}
	if got := check(t, pooled(vars(decl("a", number), decl("b", number), decl("c", number), decl("d", number)), rows, fm("f", number, one))); got != "too_many@" {
		t.Errorf("seven names, rows counted with variables: %q", got)
	}
}

func compiledWith(t testing.TB, limits Limits, set Set) (*Compiled, string) {
	t.Helper()
	compiled, found, err := Compile(testProfile(t), limits, set)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	return compiled, codes(found)
}

func TestTheWorkBudget(t *testing.T) {
	a := vars(decl("a", number), decl("b", number))
	q := vars(decl("q", number))
	scaled := fm("f", number, rowSum(op(NodeMul, vr("q"), vr("a"))))
	branches := fm("f", number, rowSum(when(op(NodeLt, vr("q"), vr("a")), vr("q"), op(NodeMul, vr("q"), vr("a")))))
	reached := pooled(a, q, fm("g", number, op(NodeAdd, vr("a"), vr("b"))), fm("f", number, op(NodeAdd, rowSum(vr("q")), ref("g"))))
	diamond := pooled(a, q,
		fm("k", number, op(NodeAdd, vr("a"), vr("b"))),
		fm("g", number, op(NodeMul, ref("k"), vr("a"))),
		fm("h", number, op(NodeMul, ref("k"), vr("b"))),
		fm("f", number, op(NodeAdd, ref("g"), op(NodeAdd, ref("h"), ref("g")))))
	cases := []struct {
		name string
		set  Set
		work int
		want string
	}{
		{"one node and three per row at the budget", pooled(a, q, scaled), 13, ""},
		{"one above the budget", pooled(a, q, scaled), 12, "too_much_work@f"},
		{"every branch of a choice counted at the budget", pooled(a, q, branches), 33, ""},
		{"every branch of a choice counted above the budget", pooled(a, q, branches), 32, "too_much_work@f"},
		{"a reached formula counted at the budget", reached, 10, ""},
		{"a reached formula counted above the budget", reached, 9, "too_much_work@f"},
		{"each reached formula counted once", diamond, 14, ""},
		{"each reached formula counted once above the budget", diamond, 13, "too_much_work@f"},
		{"a sum over no rows declared", pooled(a, nil, fm("f", number, rowSum(vr("a")))), 5, ""},
		{"a sum over no rows declared above", pooled(a, nil, fm("f", number, rowSum(vr("a")))), 4, "too_much_work@f"},
		{"a set without sums", pooled(a, nil, fm("f", number, op(NodeAdd, vr("a"), vr("b")))), 3, ""},
		{"a set without sums above", pooled(a, nil, fm("f", number, op(NodeAdd, vr("a"), vr("b")))), 2, "too_much_work@f"},
		{"after every other finding", pooled(a, q, fm("f", number, op(NodeAdd, vr("q"), rowSum(rowSum(vr("q")))))), 3, "row_outside_sum@f nested_sum@f too_much_work@f"},
	}
	for _, c := range cases {
		limits := testLimits()
		limits.Work = c.work
		if _, got := compiledWith(t, limits, c.set); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	compiled := must(t, pooled(a, q, branches))
	if compiled.Limits() != testLimits() {
		t.Fatalf("the recorded limits: %+v", compiled.Limits())
	}
	for rows, want := range map[int]int64{1: 9, 4: 33, 1000: 8001, 100000: 800001} {
		if got, err := compiled.Work("f", rows); err != nil || got != want {
			t.Errorf("work over %d rows: %v %d, want %d", rows, err, got, want)
		}
	}
	if got, err := compiled.Work("f", int(^uint(0)>>1)); err != nil || got != workCeiling {
		t.Errorf("work over the largest bound saturates: %v %d", err, got)
	}
	for name, call := range map[string]func() error{
		"no rows":          func() error { _, err := compiled.Work("f", 0); return err },
		"negative rows":    func() error { _, err := compiled.Work("f", -1); return err },
		"a malformed name": func() error { _, err := compiled.Work("f g", 1); return err },
	} {
		if kind(call()) != "invalid" {
			t.Errorf("%s: %v", name, call())
		}
	}
	if _, err := compiled.Work("g", 1); kind(err) != "not_found" {
		t.Errorf("an unknown target: %v", err)
	}
	ranked := pooled(a, q, Formula{ID: "f", Target: "t", Rank: 2, Output: number, Quantum: "1", Mode: "floor", Root: rowSum(vr("q"))},
		Formula{ID: "g", Target: "t", Rank: 1, Output: number, Quantum: "1", Mode: "floor", Root: vr("a")})
	if got, err := must(t, ranked).Work("t", 1000); err != nil || got != 1 {
		t.Errorf("the work of a target is the work of its first formula: %v %d", err, got)
	}
	if got, err := must(t, diamond).Work("f", 1000); err != nil || got != 14 {
		t.Errorf("work of the diamond: %v %d", err, got)
	}
}

func TestACheckRecordsTooMuchWork(t *testing.T) {
	limits := registryLimits()
	limits.Work = 12
	r, err := NewRegistry(testProfile(t), limits, (&testClock{now: start}).read)
	if err != nil {
		t.Fatal(err)
	}
	set := pooled(vars(decl("a", number)), vars(decl("q", number)), fm("f", number, rowSum(op(NodeMul, vr("q"), vr("a")))))
	if _, err := r.Draft("ws", "set", 1, "author", set); err != nil {
		t.Fatal(err)
	}
	view, err := r.RunCheck("ws", "set", 1, "checker")
	if err != nil || view.State != StateCheckFailed || codes(view.Findings) != "too_much_work@f" {
		t.Fatalf("check: %v %+v", err, view)
	}
}

func TestRowsPrintVersionTwo(t *testing.T) {
	r, _ := open(t)
	set := pooled(nil, vars(decl("q", gb)), fm("f", gb, rowSum(vr("q"))))
	view, err := r.Draft("ws", "rows", 1, "author", set)
	want := printed("formula_v2", "0", "1", "q", "quantity", "", "gb", "1",
		"f", "f", "1", "quantity", "", "gb", "0.01", "half_even", "sum", "variable", "q")
	if err != nil || view.Digest != want {
		t.Fatalf("a sum over rows: %v %s", err, view.Digest)
	}
	declared := pooled(vars(decl("a", number)), vars(decl("q", gb), decl("p", number)), fm("f", number, vr("a")))
	view, err = r.Draft("ws", "rows", 2, "author", declared)
	want = printed("formula_v2", "1", "a", "number", "", "", "2", "p", "number", "", "", "q", "quantity", "", "gb", "1",
		"f", "f", "1", "number", "", "", "0.01", "half_even", "variable", "a")
	if err != nil || view.Digest != want {
		t.Fatalf("rows declared without a sum or a choice: %v %s", err, view.Digest)
	}
	if semantics(declared) != SemanticsV2 || must(t, declared).semantics != SemanticsV2 {
		t.Fatalf("rows declared print as v1")
	}
	reordered := pooled(vars(decl("a", number)), vars(decl("p", number), decl("q", gb)), fm("f", number, vr("a")))
	if again, err := r.Draft("ws", "rows", 3, "author", reordered); err != nil || again.Digest != want {
		t.Fatalf("the print depends on the order of rows: %v %s", err, again.Digest)
	}
	moved := pooled(vars(decl("a", number), decl("p", number)), vars(decl("q", gb)), fm("f", number, vr("a")))
	if other, err := r.Draft("ws", "rows", 4, "author", moved); err != nil || other.Digest == want {
		t.Fatalf("a row moved to the variables keeps the digest: %v", err)
	}
	scalar := pooled(vars(decl("a", number)), nil, fm("f", number, rowSum(vr("a"))))
	if semantics(scalar) != SemanticsV2 {
		t.Fatalf("a sum without rows prints as v1")
	}
	if _, err := r.RunCheck("ws", "rows", 2, "checker"); err != nil {
		t.Fatal(err)
	}
	result, err := r.EvaluateRevision("ws", "rows", 2, "f", in("a", "4"))
	if err != nil || result.Semantics != SemanticsV2 || shown(result) != "f=4(4)" {
		t.Fatalf("the label of a result: %v %+v", err, result)
	}
}

func TestRowContentIsACopy(t *testing.T) {
	r, _ := open(t)
	set := pooled(nil, vars(decl("q", gb)), fm("f", gb, rowSum(vr("q"))))
	if _, err := r.Draft("ws", "set", 1, "author", set); err != nil {
		t.Fatal(err)
	}
	compiled := must(t, set)
	set.Rows[0].Name = "x"
	set.Formulas[0].Root.Operands[0].Name = "x"
	stored, err := r.Content("ws", "set", 1)
	if err != nil || len(stored.Rows) != 1 || stored.Rows[0].Name != "q" || stored.Formulas[0].Root.Operands[0].Name != "q" {
		t.Fatalf("stored: %v %+v", err, stored)
	}
	stored.Rows[0].Name = "y"
	if again, _ := r.Content("ws", "set", 1); again.Rows[0].Name != "q" {
		t.Fatalf("a read shares the rows: %+v", again)
	}
	if result, err := compiled.EvaluateRows("f", nil, rowsOf([]string{"q", "2"})); err != nil || shown(result) != "f=2(2)" {
		t.Fatalf("a compiled sum after the caller changed its set: %v %s", err, shown(result))
	}
}
