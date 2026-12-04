package formula

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

func syntaxLimits() Limits {
	return Limits{Variables: 20, Formulas: 20, Nodes: 50, Depth: 8, Digits: 40, Rows: 10, Work: 1000000}
}

func parseWith(t testing.TB, limits Limits, textBytes int, text string) (Set, string) {
	t.Helper()
	set, failure, err := Parse(testProfile(t), limits, textBytes, text)
	if err != nil {
		t.Fatalf("%q: %v", text, err)
	}
	if failure != nil {
		if set.Variables != nil || set.Rows != nil || set.Formulas != nil {
			t.Fatalf("%q: a refusal returned content", text)
		}
		return Set{}, failure.Code + "@" + strconv.Itoa(failure.Offset)
	}
	return set, ""
}

func parsed(t testing.TB, text string) Set {
	t.Helper()
	set, failure := parseWith(t, syntaxLimits(), MaxTextBytes, text)
	if failure != "" {
		t.Fatalf("%q: %s", text, failure)
	}
	return set
}

func refused(t testing.TB, text string) string {
	t.Helper()
	_, failure := parseWith(t, syntaxLimits(), MaxTextBytes, text)
	return failure
}

func digestOf(t testing.TB, set Set) string {
	t.Helper()
	copied, found := structure(testProfile(t), syntaxLimits(), set)
	if found != nil {
		t.Fatalf("%v", found)
	}
	return contentDigest(copied)
}

const head = "formula f target t rank 1 output number quantum 1 mode floor = "

func TestTheGrammarLiterally(t *testing.T) {
	cases := []struct {
		name, text, print string
	}{
		{"nothing", "", ""},
		{"only whitespace", " \t\r\n ", ""},
		{"a number variable", "variable a number;", "variable a number;\n"},
		{"a money variable", "variable a money(USD);", "variable a money(USD);\n"},
		{"a quantity variable", "variable a quantity(gb);", "variable a quantity(gb);\n"},
		{"a price variable", "variable a price(USD,gb);", "variable a price(USD, gb);\n"},
		{"a row", "row cost money ( KRW ) ;", "row cost money(KRW);\n"},
		{"a constant", head + "num(1.50)", head + "num(1.50);\n"},
		{"a typed constant", head + "num(-2,money(USD))", head + "num(-2, money(USD));\n"},
		{"a constant typed as a number", head + "num(7, number)", head + "num(7);\n"},
		{"a variable", head + "var(a)", head + "var(a);\n"},
		{"a reference", head + "ref(g)", head + "ref(g);\n"},
		{"add", head + "add(num(1),num(2))", head + "add(num(1), num(2));\n"},
		{"sub", head + "sub(num(1),num(2))", head + "sub(num(1), num(2));\n"},
		{"mul", head + "mul(num(1),num(2))", head + "mul(num(1), num(2));\n"},
		{"div", head + "div(num(1),num(2))", head + "div(num(1), num(2));\n"},
		{"min", head + "min(num(1),num(2))", head + "min(num(1), num(2));\n"},
		{"max", head + "max(num(1),num(2))", head + "max(num(1), num(2));\n"},
		{"gross_up", head + "gross_up(num(1),num(0.2))", head + "gross_up(num(1), num(0.2));\n"},
		{"lt", head + "if(lt(num(1),num(2)),num(3),num(4))", head + "if(lt(num(1), num(2)), num(3), num(4));\n"},
		{"le", head + "if(le(num(1),num(2)),num(3),num(4))", head + "if(le(num(1), num(2)), num(3), num(4));\n"},
		{"eq", head + "if(eq(num(1),num(2)),num(3),num(4))", head + "if(eq(num(1), num(2)), num(3), num(4));\n"},
		{"sum", head + "sum(var(q))", head + "sum(var(q));\n"},
		{"every mode", "formula f target t rank 999 output money(USD) quantum 0.0001 mode half_even = num(1, money(USD));",
			"formula f target t rank 999 output money(USD) quantum 0.0001 mode half_even = num(1, money(USD));\n"},
		{"statements in digest order",
			"formula b target t rank 2 output number quantum 0.1 mode ceiling = num(1);row r number;variable z number;row q number;variable y number;formula a target t rank 1 output number quantum 1 mode floor = num(2);",
			"variable y number;\nvariable z number;\nrow q number;\nrow r number;\nformula a target t rank 1 output number quantum 1 mode floor = num(2);\nformula b target t rank 2 output number quantum 0.1 mode ceiling = num(1);\n"},
		{"keywords as names",
			"variable variable number; row row number; formula formula target target rank 1 output number quantum 1 mode floor = add(var(variable), sum(var(row))); formula num target if rank 1 output number quantum 1 mode floor = ref(formula);",
			"variable variable number;\nrow row number;\nformula formula target target rank 1 output number quantum 1 mode floor = add(var(variable), sum(var(row)));\nformula num target if rank 1 output number quantum 1 mode floor = ref(formula);\n"},
		{"a unit and identifiers with every word byte", "variable A.b_c:d-9 quantity(x.Y_z:0-1);", "variable A.b_c:d-9 quantity(x.Y_z:0-1);\n"},
	}
	for _, each := range cases {
		if strings.HasPrefix(each.text, head) {
			each.text += ";"
		}
		set := parsed(t, each.text)
		if got := Print(set); got != each.print {
			t.Errorf("%s: printed %q, want %q", each.name, got, each.print)
		}
		if again := Print(parsed(t, each.print)); again != each.print {
			t.Errorf("%s: the canonical print is not a fixed point: %q", each.name, again)
		}
	}
	got := parsed(t, "variable b money(USD); row a price(USD, gb); "+head+"if(lt(var(b), num(1, money(USD))), num(2), sum(var(a)));")
	want := Set{
		Variables: []Variable{decl("b", usd)},
		Rows:      []Variable{decl("a", usdGB)},
		Formulas: []Formula{{ID: "f", Target: "t", Rank: 1, Output: number, Quantum: "1", Mode: "floor",
			Root: when(op(NodeLt, vr("b"), con("1", usd)), con("2", number), rowSum(vr("a")))}},
	}
	if Print(got) != Print(want) || digestOf(t, got) != digestOf(t, want) {
		t.Fatalf("parsed %+v", got)
	}
}

func TestEverySyntaxErrorHasItsCodeAndOffset(t *testing.T) {
	long := strings.Repeat("a", 129)
	cases := []struct {
		name, text, want string
	}{
		{"a byte outside the set", "variable a$ number;", "syntax_byte@10"},
		{"a byte outside the set at the start", "#", "syntax_byte@0"},
		{"a non-ASCII byte", "variable \xc3\xa9 number;", "syntax_byte@9"},
		{"a NUL byte", "variable a\x00 number;", "syntax_byte@10"},
		{"a vertical tab", "variable\va number;", "syntax_byte@8"},
		{"an unknown statement", "constant a number;", "syntax_unexpected@0"},
		{"a statement without its end", "variable a number", "syntax_unexpected@17"},
		{"an empty statement", ";", "syntax_unexpected@0"},
		{"punctuation as a name", "variable ( number;", "syntax_unexpected@9"},
		{"an unknown type", "variable a condition;", "syntax_unexpected@11"},
		{"a lowercase currency", "variable a money(usd);", "syntax_unexpected@17"},
		{"a long currency", "variable a money(USDT);", "syntax_unexpected@17"},
		{"a price without a unit", "variable a price(USD);", "syntax_unexpected@20"},
		{"a quantity without parentheses", "variable a quantity gb;", "syntax_unexpected@20"},
		{"an identifier of 129 bytes", "variable " + long + " number;", "syntax_unexpected@9"},
		{"a missing target", "formula f rank 1 output number quantum 1 mode floor = num(1);", "syntax_unexpected@10"},
		{"rank zero", "formula f target t rank 0 output number quantum 1 mode floor = num(1);", "syntax_unexpected@24"},
		{"rank with a leading zero", "formula f target t rank 01 output number quantum 1 mode floor = num(1);", "syntax_unexpected@24"},
		{"rank above 999", "formula f target t rank 1000 output number quantum 1 mode floor = num(1);", "syntax_unexpected@24"},
		{"a negative rank", "formula f target t rank -1 output number quantum 1 mode floor = num(1);", "syntax_unexpected@24"},
		{"an unknown quantum", "formula f target t rank 1 output number quantum 0.5 mode floor = num(1);", "syntax_unexpected@48"},
		{"an unknown mode", "formula f target t rank 1 output number quantum 1 mode up = num(1);", "syntax_unexpected@55"},
		{"a missing equals sign", "formula f target t rank 1 output number quantum 1 mode floor num(1);", "syntax_unexpected@61"},
		{"an unknown operator", head + "pow(num(1), num(2));", "syntax_unexpected@63"},
		{"a node kind spelled out", head + "constant(1);", "syntax_unexpected@63"},
		{"a condition kind as an operator", head + "condition(num(1));", "syntax_unexpected@63"},
		{"an operator without parentheses", head + "add;", "syntax_unexpected@66"},
		{"too few operands", head + "add(num(1));", "syntax_unexpected@73"},
		{"too many operands", head + "add(num(1), num(2), num(3));", "syntax_unexpected@81"},
		{"an if with two operands", head + "if(lt(num(1), num(2)), num(3));", "syntax_unexpected@92"},
		{"a sum with two operands", head + "sum(num(1), num(2));", "syntax_unexpected@73"},
		{"an empty call", head + "add();", "syntax_unexpected@67"},
		{"a number that cannot be read", head + "num(1e5);", "syntax_unexpected@67"},
		{"a number beyond the profile", head + "num(1.0000001);", "syntax_unexpected@67"},
		{"a number with a plus sign", head + "num(+1);", "syntax_byte@67"},
		{"a constant with a bad type", head + "num(1, money);", "syntax_unexpected@75"},
		{"a constant with two types", head + "num(1, number, number);", "syntax_unexpected@76"},
		{"a variable with a bad name", head + "var(());", "syntax_unexpected@67"},
		{"a reference with a type", head + "ref(g, number);", "syntax_unexpected@68"},
		{"infix arithmetic", head + "num(1) + num(2);", "syntax_byte@70"},
		{"a comment", head + "num(1); # note", "syntax_byte@71"},
		{"an expression that ends early", head + "add(num(1), ", "syntax_unexpected@75"},
		{"an unexpected token before a bad byte", "variable ; $", "syntax_unexpected@9"},
		{"a bad byte before an unexpected token", "variable $ ;", "syntax_byte@9"},
	}
	for _, each := range cases {
		if got := refused(t, each.text); got != each.want {
			t.Errorf("%s: %q gives %q, want %q", each.name, each.text, got, each.want)
		}
	}
}

func TestTheTextIsBoundedBeforeAnyByteIsRead(t *testing.T) {
	limits := syntaxLimits()
	statement := "variable a number;"
	exactly := statement + strings.Repeat(" ", MinTextBytes-len(statement))
	if set, failure := parseWith(t, limits, MinTextBytes, exactly); failure != "" || len(set.Variables) != 1 {
		t.Fatalf("at the limit: %s", failure)
	}
	for _, text := range []string{exactly + " ", "$" + exactly, strings.Repeat("(", MinTextBytes+1)} {
		if _, failure := parseWith(t, limits, MinTextBytes, text); failure != "syntax_too_long@0" {
			t.Fatalf("beyond the limit: %s", failure)
		}
	}
	if _, failure := parseWith(t, limits, MaxTextBytes, strings.Repeat(" ", MaxTextBytes)); failure != "" {
		t.Fatalf("at the largest limit: %s", failure)
	}
	if _, failure := parseWith(t, limits, MaxTextBytes, strings.Repeat(" ", MaxTextBytes+1)); failure != "syntax_too_long@0" {
		t.Fatalf("beyond the largest limit: %s", failure)
	}
	profile := testProfile(t)
	broken := limits
	broken.Work = 0
	for name, call := range map[string]func() (Set, *SyntaxError, error){
		"text limit below the range": func() (Set, *SyntaxError, error) { return Parse(profile, limits, MinTextBytes-1, "") },
		"text limit above the range": func() (Set, *SyntaxError, error) { return Parse(profile, limits, MaxTextBytes+1, "") },
		"limits that are not valid":  func() (Set, *SyntaxError, error) { return Parse(profile, broken, MaxTextBytes, "") },
		"a profile that is not valid": func() (Set, *SyntaxError, error) {
			return Parse(decimal.Profile{}, limits, MaxTextBytes, "")
		},
	} {
		if _, failure, err := call(); !errors.Is(err, ErrInvalid) || failure != nil {
			t.Fatalf("%s: %v %v", name, failure, err)
		}
	}
}

func TestACanonicalPrintBeyondTheLimitIsRefused(t *testing.T) {
	limits := syntaxLimits()
	compact := "formula f target t rank 1 output number quantum 1 mode floor=add(add(num(1),num(1)),add(num(1),num(1)));"
	for index := 10; len(Print(parsed(t, compact))) <= MinTextBytes; index++ {
		compact += "variable v" + strconv.Itoa(index) + " number;"
	}
	if len(compact) > MinTextBytes || len(Print(parsed(t, compact))) != MinTextBytes+1 {
		t.Fatalf("the compact text is %d bytes and prints %d", len(compact), len(Print(parsed(t, compact))))
	}
	if _, failure := parseWith(t, limits, MinTextBytes, compact); failure != "syntax_too_long@0" {
		t.Fatalf("a print of %d bytes from a text of %d: %s", len(Print(parsed(t, compact))), len(compact), failure)
	}
	printed := "variable a number;\nvariable b number;\n"
	for index := 10; index < 17; index++ {
		printed += "variable v" + strconv.Itoa(index) + " number;\n"
	}
	printed += head + "var(a);\n"
	if len(printed) != MinTextBytes || Print(parsed(t, printed)) != printed {
		t.Fatalf("the print is %d bytes", len(printed))
	}
	if _, failure := parseWith(t, limits, MinTextBytes, printed); failure != "" {
		t.Fatalf("a print of %d bytes: %s", len(printed), failure)
	}
}

func nested(kind string, depth int) string {
	text := "var(a)"
	for index := 1; index < depth; index++ {
		text = kind + "(" + text + ")"
	}
	return text
}

func TestNodesAndDepthAreCountedWhileParsing(t *testing.T) {
	prefix := "variable a number; row q number; " + head
	cases := []struct {
		name         string
		nodes, depth int
		root, want   string
	}{
		{"depth at the limit", 50, 4, nested(NodeSum, 4), ""},
		{"depth beyond the limit", 50, 4, "sum(sum(sum(sum(^var(a)))))", CodeTooDeep},
		{"depth inside a sum", 50, 4, "sum(add(var(q), add(var(q), sub(^var(q), var(q)))))", CodeTooDeep},
		{"depth inside an if branch", 50, 4, "if(lt(var(a), var(a)), num(1), add(var(a), add(var(a), add(^var(a), var(a)))))", CodeTooDeep},
		{"depth inside a comparison", 50, 4, "if(lt(add(var(a), add(^var(a), var(a))), var(a)), num(1), num(2))", CodeTooDeep},
		{"depth inside a sum inside an if", 50, 4, "if(lt(var(a), var(a)), sum(add(var(q), sum(^var(q)))), num(2))", CodeTooDeep},
		{"nodes at the limit", 8, 8, "if(lt(var(a), var(a)), add(var(a), num(1)), num(2))", ""},
		{"nodes beyond the limit", 8, 8, "if(lt(var(a), var(a)), add(var(a), num(1)), add(^num(2), num(3)))", CodeTooLarge},
		{"nodes inside a sum", 3, 8, "sum(add(var(q), ^var(q)))", CodeTooLarge},
		{"nodes beyond before depth", 8, 4, "add(add(var(a), var(a)), add(add(var(a), add(^var(a), var(a))), var(a)))", CodeTooLarge},
	}
	for _, each := range cases {
		limits := syntaxLimits()
		limits.Nodes, limits.Depth = each.nodes, each.depth
		marked := strings.Index(each.root, "^")
		root := strings.Replace(each.root, "^", "", 1)
		want := ""
		if each.want != "" {
			want = each.want + "@" + strconv.Itoa(len(prefix)+marked)
		}
		if _, got := parseWith(t, limits, MaxTextBytes, prefix+root+";"); got != want {
			t.Errorf("%s: %s, want %s", each.name, got, want)
		}
		_, found, err := Compile(testProfile(t), limits, parsed(t, prefix+root+";"))
		if each.want != "" && (err != nil || len(found) != 1 || found[0].Code != each.want) {
			t.Errorf("%s: compile finds %v %v", each.name, found, err)
		}
	}
	limits := syntaxLimits()
	limits.Nodes = 7
	two := prefix + "add(var(a), add(var(a), add(var(a), var(a))));" + strings.Replace(head, "formula f", "formula g", 1) + "add(var(a), add(var(a), add(var(a), var(a))));"
	if _, got := parseWith(t, limits, MaxTextBytes, two); got != "" {
		t.Fatalf("nodes are counted across formulas: %s", got)
	}
}

func TestAHundredThousandNestedCallsAreRefusedWithoutDeepRecursion(t *testing.T) {
	limits := syntaxLimits()
	text := head + strings.Repeat("add(", 100000) + "var(a)"
	if _, failure := parseWith(t, limits, MaxTextBytes, text); failure != "syntax_too_long@0" {
		t.Fatalf("%s", failure)
	}
	p := &parser{profile: testProfile(t), limits: limits, text: text}
	_, failure := p.set()
	if failure == nil || failure.Code != CodeTooDeep || failure.Offset != len(head)+4*limits.Depth {
		t.Fatalf("%v", failure)
	}
	if p.at > len(head)+4*(limits.Depth+1) {
		t.Fatalf("the parser read %d bytes", p.at)
	}
	fits := head + strings.Repeat("sum(", 800) + "var(a)" + strings.Repeat(")", 800) + ";"
	if _, failure := parseWith(t, limits, MaxTextBytes, fits); failure != "too_deep@"+strconv.Itoa(len(head)+4*limits.Depth) {
		t.Fatalf("%s", failure)
	}
}

func TestANumberLongerThanSixtyFourBytesIsRefusedBeforeItIsRead(t *testing.T) {
	wide, err := decimal.NewProfile(decimal.ProfileSpec{ID: "wide", Revision: "1", InputIntegerDigits: 40, InputScale: 30, ResultIntegerDigits: 40, ResultScale: 30, IntermediateDigits: 80})
	if err != nil {
		t.Fatal(err)
	}
	fits := "-" + strings.Repeat("9", 40) + "." + strings.Repeat("1", 22)
	beyond := fits + "1"
	if len(fits) != 64 || len(beyond) != 65 {
		t.Fatal("lengths")
	}
	if _, err := decimal.Parse(wide, beyond); err != nil {
		t.Fatalf("the profile itself refuses the longer number: %v", err)
	}
	for text, want := range map[string]string{fits: "", beyond: "syntax_unexpected@67"} {
		set, failure, err := Parse(wide, syntaxLimits(), MaxTextBytes, head+"num("+text+");")
		got := ""
		if failure != nil {
			got = failure.Code + "@" + strconv.Itoa(failure.Offset)
		}
		if err != nil || got != want {
			t.Fatalf("%d bytes: %s %v", len(text), got, err)
		}
		if want == "" && set.Formulas[0].Root.Number != text {
			t.Fatalf("%+v", set)
		}
	}
}

func TestIdentifiersUpToTheirLimit(t *testing.T) {
	name := strings.Repeat("n", maxIDBytes)
	set := parsed(t, "variable "+name+" quantity("+name+");")
	if set.Variables[0].Name != name || set.Variables[0].Type.Unit != name {
		t.Fatalf("%+v", set)
	}
	if got := refused(t, "variable a quantity("+name+"n);"); got != "syntax_unexpected@20" {
		t.Fatalf("%s", got)
	}
	if got := refused(t, head+"var("+name+"n));"); got != "syntax_unexpected@67" {
		t.Fatalf("%s", got)
	}
}

func TestAnErrorNamesItsCodeAndOffsetOnly(t *testing.T) {
	marker := "SECRETMARKER"
	for _, text := range []string{"variable " + marker + " $", marker + strings.Repeat("x", 200), "variable a " + marker + ";", strings.Repeat(marker, 400)} {
		_, failure, err := Parse(testProfile(t), syntaxLimits(), MaxTextBytes, text)
		if err != nil || failure == nil {
			t.Fatalf("%q: %v %v", text, failure, err)
		}
		message := failure.Error()
		if strings.Contains(message, marker) || strings.Contains(message, "SECRET") || len(message) > 64 {
			t.Fatalf("%q", message)
		}
		if message != "formula syntax "+failure.Code+" at byte "+strconv.Itoa(failure.Offset) {
			t.Fatalf("%q", message)
		}
	}
}

func TestConditionalsPrintTheirOperandsInOrder(t *testing.T) {
	a, b, c := vr("a"), vr("b"), vr("c")
	inner := when(op(NodeLe, a, b), c, a)
	set := setOf(vars(decl("a", number), decl("b", number), decl("c", number)),
		fm("f", number, when(op(NodeLt, inner, op(NodeEq, b, c).Operands[0]), when(op(NodeEq, b, c), b, c), inner)))
	text := Print(set)
	want := "variable a number;\nvariable b number;\nvariable c number;\n" +
		"formula f target f rank 1 output number quantum 0.01 mode half_even = " +
		"if(lt(if(le(var(a), var(b)), var(c), var(a)), var(b)), if(eq(var(b), var(c)), var(b), var(c)), if(le(var(a), var(b)), var(c), var(a)));\n"
	if text != want {
		t.Fatalf("%q", text)
	}
	again := parsed(t, text)
	if Print(again) != text || digestOf(t, again) != digestOf(t, set) {
		t.Fatalf("%+v", again)
	}
	root := again.Formulas[0].Root
	if root.Operands[0].Operands[0].Kind != NodeIf || root.Operands[0].Operands[0].Operands[1].Name != "c" ||
		root.Operands[1].Operands[1].Name != "b" || root.Operands[2].Operands[2].Name != "a" {
		t.Fatalf("operands out of order: %+v", root)
	}
	swapped := strings.Replace(text, "var(c), var(a)));", "var(a), var(c)));", 1)
	if digestOf(t, parsed(t, swapped)) == digestOf(t, set) {
		t.Fatal("swapped branches share a digest")
	}
}

func TestSumsAndRowsRoundTrip(t *testing.T) {
	set := pooled(vars(decl("a", number)), vars(decl("quantity", gb), decl("cost", usd)),
		fm("total", usd, op(NodeMul, vr("a"), rowSum(vr("cost")))),
		fm("volume", gb, rowSum(vr("quantity"))))
	text := Print(set)
	if !strings.Contains(text, "variable a number;\nrow cost money(USD);\nrow quantity quantity(gb);\n") {
		t.Fatalf("rows are not printed sorted: %q", text)
	}
	again := parsed(t, text)
	if Print(again) != text || digestOf(t, again) != digestOf(t, set) {
		t.Fatalf("%q", Print(again))
	}
	reordered := parsed(t, "row quantity quantity(gb); variable a number; row cost money(USD); "+
		"formula volume target volume rank 1 output quantity(gb) quantum 0.01 mode half_even = sum(var(quantity));"+
		"formula total target total rank 1 output money(USD) quantum 0.01 mode half_even = mul(var(a), sum(var(cost)));")
	if Print(reordered) != text || digestOf(t, reordered) != digestOf(t, set) {
		t.Fatalf("%q", Print(reordered))
	}
	onlyRows := parsed(t, "row q number; variable a number; formula f target f rank 1 output number quantum 1 mode floor = var(a);")
	copied, _ := structure(testProfile(t), syntaxLimits(), onlyRows)
	if semantics(copied) != SemanticsV2 || Print(onlyRows) != "variable a number;\nrow q number;\nformula f target f rank 1 output number quantum 1 mode floor = var(a);\n" {
		t.Fatalf("%s %q", semantics(copied), Print(onlyRows))
	}
	asVariable := parsed(t, "variable q number; variable a number; formula f target f rank 1 output number quantum 1 mode floor = var(a);")
	if digestOf(t, asVariable) == digestOf(t, onlyRows) {
		t.Fatal("a row and a variable share a digest")
	}
	compiled := must(t, parsed(t, Print(volume(con("1000", gb)))))
	result, err := compiled.Evaluate("price", in("quantity", "1001"))
	if err != nil || result.Outcome.Value != "8008" {
		t.Fatalf("%+v %v", result, err)
	}
}

func TestPrintDoesNotChangeTheSet(t *testing.T) {
	set := pooled(vars(decl("b", number), decl("a", number)), vars(decl("r", number), decl("q", number)),
		fm("g", number, vr("b")), fm("f", number, vr("a")))
	before := Print(set)
	if set.Variables[0].Name != "b" || set.Rows[0].Name != "r" || set.Formulas[0].ID != "g" {
		t.Fatalf("%+v", set)
	}
	if Print(set) != before {
		t.Fatal("two prints differ")
	}
}

func TestAQuantumIsReadUnderTheProfile(t *testing.T) {
	narrow := profileOf(t, 12, 2, 14)
	text := "formula f target t rank 1 output number quantum 0.001 mode floor = num(1);"
	_, failure, err := Parse(narrow, syntaxLimits(), MaxTextBytes, text)
	if err != nil || failure == nil || failure.Code != CodeSyntaxUnexpected || failure.Offset != 48 {
		t.Fatalf("%v %v", failure, err)
	}
	if _, failure, err := Parse(narrow, syntaxLimits(), MaxTextBytes, strings.Replace(text, "0.001", "0.01", 1)); err != nil || failure != nil {
		t.Fatalf("%v %v", failure, err)
	}
}

func TestARowAloneIsLabelledV2AfterAPrintAndAParse(t *testing.T) {
	set := pooled(vars(decl("a", number)), vars(decl("q", number)), fm("f", number, vr("a")))
	printed := Print(set)
	if printed != "variable a number;\nrow q number;\nformula f target f rank 1 output number quantum 0.01 mode half_even = var(a);\n" {
		t.Fatalf("%q", printed)
	}
	back := parsed(t, printed)
	copied, found := structure(testProfile(t), syntaxLimits(), back)
	if found != nil || semantics(copied) != SemanticsV2 || SemanticsV2 != "formula_v2" {
		t.Fatalf("%v %s", found, semantics(copied))
	}
	result, err := must(t, back).Evaluate("f", in("a", "2"))
	if err != nil || result.Semantics != "formula_v2" || digestOf(t, back) != digestOf(t, set) {
		t.Fatalf("%+v %v", result, err)
	}
}

func TestNumberTextKeepsItsWrittenForm(t *testing.T) {
	one := parsed(t, head+"num(1.5);")
	other := parsed(t, head+"num(1.50);")
	if Print(other) != head+"num(1.50);\n" || digestOf(t, one) == digestOf(t, other) {
		t.Fatalf("%q", Print(other))
	}
}
