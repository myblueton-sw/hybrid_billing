package rating

import (
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/formula"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

var (
	gb        = formula.Type{Kind: formula.KindQuantity, Unit: "gb"}
	krw       = formula.Type{Kind: formula.KindMoney, Currency: "KRW"}
	perGB     = formula.Type{Kind: formula.KindPrice, Currency: "KRW", Unit: "gb"}
	plainNum  = formula.Type{Kind: formula.KindNumber}
	costRows  = []formula.Variable{{Name: "cost", Type: krw}}
	usageRows = []formula.Variable{{Name: "quantity", Type: gb}}
)

func fc(text string, kind formula.Type) formula.Node {
	return formula.Node{Kind: formula.NodeConstant, Number: text, Type: kind}
}

func fv(name string) formula.Node { return formula.Node{Kind: formula.NodeVariable, Name: name} }

func fr(id string) formula.Node { return formula.Node{Kind: formula.NodeReference, Formula: id} }

func fo(kind string, operands ...formula.Node) formula.Node {
	return formula.Node{Kind: kind, Operands: operands}
}

func fsum(name string) formula.Node { return fo(formula.NodeSum, fv(name)) }

func ff(id string, output formula.Type, quantum string, root formula.Node) formula.Formula {
	return formula.Formula{ID: id, Target: id, Rank: 1, Output: output, Quantum: quantum, Mode: "half_even", Root: root}
}

func formulaLimits() formula.Limits {
	return formula.Limits{Variables: 6, Formulas: 6, Nodes: 30, Depth: 8, Digits: 40, Rows: 50, Work: 100000}
}

func wholeVolume(low, high, first, second, third string) formula.Set {
	at := func(amount string) formula.Node { return fo(formula.NodeMul, fr("volume"), fc(amount, perGB)) }
	price := fo(formula.NodeIf, fo(formula.NodeLe, fr("volume"), fc(low, gb)), at(first),
		fo(formula.NodeIf, fo(formula.NodeLe, fr("volume"), fc(high, gb)), at(second), at(third)))
	return formula.Set{Rows: usageRows, Formulas: []formula.Formula{ff("volume", gb, "0.0001", fsum("quantity")), ff("price", krw, "1", price)}}
}

func markupSet(factor string) formula.Set { return markupAt(factor, "1") }

func markupAt(factor, quantum string) formula.Set {
	return formula.Set{Rows: costRows, Formulas: []formula.Formula{ff("price", krw, quantum, fo(formula.NodeMul, fsum("cost"), fc(factor, plainNum)))}}
}

func revisionOf(t testing.TB, profile decimal.Profile, limits formula.Limits, set formula.Set, number int) FormulaRevision {
	t.Helper()
	compiled, found, err := formula.Compile(profile, limits, set)
	if err != nil || found != nil {
		t.Fatalf("formula compile: %v %v", err, found)
	}
	return FormulaRevision{Set: "pricing", Revision: number, Digest: compiled.Digest(), Epoch: 2, Compiled: compiled}
}

func formulaRule(given FormulaRevision, target string) Rule {
	return Rule{ID: "pool", Level: Default, Type: Formula, Formula: &FormulaRef{Set: given.Set, Target: target, Revision: given.Revision, Digest: given.Digest}}
}

func testProfile(t testing.TB) decimal.Profile { return profileOf(t, 12, 4, 14) }

func withFormula(t testing.TB, set formula.Set, lines ...Line) (Result, error) {
	t.Helper()
	return withFormulaAt(t, set, "1", lines...)
}

func withFormulaAt(t testing.TB, set formula.Set, quantum string, lines ...Line) (Result, error) {
	t.Helper()
	profile := testProfile(t)
	given := revisionOf(t, profile, formulaLimits(), set, 3)
	bound := policy(formulaRule(given, "price"))
	bound.Quantum = quantum
	compiled, err := CompileWith(profile, testLimits(), bound, []FormulaRevision{given})
	if err != nil {
		t.Fatalf("compile with: %v", err)
	}
	return compiled.Rate(lines)
}

func usage(id, quantity, unit string) Line {
	return Line{ID: id, Class: CSPUsage, Quantity: quantity, Currency: "KRW", Unit: unit}
}

func spent(id, amount, quantity string) Line {
	return Line{ID: id, Class: CSPUsage, Cost: amount, Quantity: quantity, Currency: "KRW", Unit: "gb"}
}

func profileNamed(t testing.TB, revision string) decimal.Profile {
	t.Helper()
	made, err := decimal.NewProfile(decimal.ProfileSpec{ID: "synthetic", Revision: revision, InputIntegerDigits: 12, InputScale: 4, ResultIntegerDigits: 14, ResultScale: 4, IntermediateDigits: 60})
	if err != nil {
		t.Fatal(err)
	}
	return made
}
