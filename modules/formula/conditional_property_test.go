package formula

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/big"
	"math/rand"
	"strconv"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

func (g *grower) choice(kind Type, depth int, margin bool) Node {
	compared := []Type{number, usd, hour, usdHour}[g.random.Intn(4)]
	left := g.node(compared, depth+2, false)
	right := left
	if g.random.Intn(4) != 0 {
		right = g.node(compared, depth+2, false)
	}
	test := op([]string{NodeLt, NodeLe, NodeEq}[g.random.Intn(3)], left, right)
	return when(test, g.node(kind, depth+1, margin), g.node(kind, depth+1, margin))
}

func (o *oracle) note(name string) {
	if o.met != nil {
		o.met[name]++
	}
}

func (o *oracle) choose(node Node) (*big.Rat, string, bool) {
	test := node.Operands[0]
	left, reason, over := o.eval(test.Operands[0])
	if over || reason != "" {
		o.note("a reason or a limit in a condition")
		return nil, reason, over
	}
	right, reason, over := o.eval(test.Operands[1])
	if over || reason != "" {
		o.note("a reason or a limit in a condition")
		return nil, reason, over
	}
	order := left.Cmp(right)
	holds := map[string]bool{NodeLt: order < 0, NodeLe: order <= 0, NodeEq: order == 0}[test.Kind]
	taken, skipped := node.Operands[1], node.Operands[2]
	if holds {
		o.note("the first branch")
	} else {
		taken, skipped = skipped, taken
		o.note("the second branch")
	}
	if test.Kind == NodeEq && holds {
		o.note("an equality that holds")
	}
	if _, hidden, over := o.eval(skipped); hidden != "" || over {
		o.note("a reason or a limit in the branch not taken")
		if o.row != nil && hidden == "variable_not_known" {
			o.note("an unknown row value in the branch not taken")
		}
	}
	value, reason, over := o.eval(taken)
	if o.row != nil && reason == "variable_not_known" {
		o.note("an unknown row value in the branch taken")
	}
	return value, reason, over
}

func chooses(node Node) bool {
	if node.Kind == NodeIf {
		return true
	}
	for _, operand := range node.Operands {
		if chooses(operand) {
			return true
		}
	}
	return false
}

func TestConditionalTreesAgainstAReference(t *testing.T) {
	profile := testProfile(t)
	random := rand.New(rand.NewSource(2070))
	types := []Type{number, usd, hour, usdHour}
	variables := []Variable{}
	for _, kind := range types {
		variables = append(variables, decl(pool[kind]+"1", kind), decl(pool[kind]+"2", kind))
	}
	texts := []string{"0", "1", "2", "3", "0.5", "-1", "-2.5", "10", "0.25", "7", "100", "0.1", "-0.75", "0.999", "123456.789"}
	quantums := []string{"1", "0.1", "0.01", "0.001", "0.0001"}
	names := []string{"toward_zero", "away_from_zero", "floor", "ceiling", "half_up", "half_even"}
	met := map[string]int{}
	for round := 0; round < 30000; round++ {
		limits := Limits{Variables: 8, Formulas: 2, Nodes: 400, Depth: 6, Digits: []int{6, 12, 40}[random.Intn(3)], Rows: 10, Work: 1000000}
		output, inner := types[random.Intn(4)], types[random.Intn(4)]
		g := &grower{random: random, depth: 6, reference: inner, conditionals: true}
		first := Formula{ID: "f", Target: "f", Rank: 1, Output: output, Quantum: quantums[random.Intn(5)], Mode: names[random.Intn(6)], Root: g.node(output, 1, false)}
		second := Formula{ID: "g", Target: "g", Rank: 1, Output: inner, Quantum: quantums[random.Intn(5)], Mode: names[random.Intn(6)], Root: (&grower{random: random, depth: 5, conditionals: true}).node(inner, 1, false)}
		compiled, found, err := Compile(profile, limits, setOf(variables, first, second))
		if err != nil || compiled == nil {
			t.Fatalf("round %d: a tree built to be well typed is refused: %v %v\n%+v", round, err, found, first)
		}
		o := &oracle{values: map[string]*big.Rat{}, digits: limits.Digits, met: met}
		inputs := []Input{}
		for _, variable := range variables {
			switch random.Intn(10) {
			case 0:
			case 1:
				inputs = append(inputs, Input{Name: variable.Name})
			default:
				text := texts[random.Intn(len(texts))]
				inputs = append(inputs, Input{Name: variable.Name, Value: text})
				o.values[variable.Name], _ = new(big.Rat).SetString(text)
			}
		}
		limit := false
		finish := func(formula Formula) (string, *big.Rat, string) {
			value, reason, over := o.eval(formula.Root)
			if over {
				limit = true
				return "", nil, ""
			}
			if reason != "" {
				return formula.ID + ":" + reason, nil, reason
			}
			units := roundRat(value, quanta[formula.Quantum], formula.Mode)
			text, err := decimal.New(profile, units, quanta[formula.Quantum])
			if err != nil {
				limit = true
				return "", nil, ""
			}
			seen := value
			if formula.Output.Kind == KindMoney {
				seen = new(big.Rat).SetFrac(units, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(quanta[formula.Quantum])), nil))
			}
			return formula.ID + "=" + text.String() + "(" + ratText(value) + ")", seen, ""
		}
		tail := ""
		if g.refers {
			tail, o.seen, o.reason = finish(second)
			tail = " " + tail
		}
		want := ""
		if !limit {
			head, _, reason := finish(first)
			want = head + tail
			if reason == "" {
				met["value"]++
			} else {
				met[reason]++
			}
		}
		result, err := compiled.Evaluate("f", inputs)
		if limit {
			met["limit"]++
			if kind(err) != "limit" {
				t.Fatalf("round %d: a limit error expected: %v %s", round, err, shown(result))
			}
			continue
		}
		label := Semantics
		if chooses(first.Root) || chooses(second.Root) {
			label = SemanticsV2
			met["a set with a choice"]++
		}
		if err != nil || shown(result) != want || result.Semantics != label {
			t.Fatalf("round %d: %v\n got %s %s\nwant %s %s\n%+v\n%+v\n%v", round, err, shown(result), result.Semantics, want, label, first, second, inputs)
		}
	}
	for name, least := range map[string]int{"value": 5000, "variable_not_known": 2000, "division_by_zero": 300, "margin_out_of_range": 500, "limit": 300,
		"the first branch": 5000, "the second branch": 5000, "an equality that holds": 1000, "a reason or a limit in a condition": 2000,
		"a reason or a limit in the branch not taken": 2000, "a set with a choice": 10000} {
		defer t.Logf("%s: %d", name, met[name])
		if met[name] < least {
			t.Errorf("%s met %d times", name, met[name])
		}
	}
}

func legacyDigest(set Set) string {
	sum := sha256.New()
	field := func(text string) {
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(len(text)))
		sum.Write(size[:])
		sum.Write([]byte(text))
	}
	kind := func(t Type) {
		field(t.Kind)
		field(t.Currency)
		field(t.Unit)
	}
	var node func(Node)
	node = func(n Node) {
		field(n.Kind)
		switch n.Kind {
		case NodeConstant:
			field(n.Number)
			kind(n.Type)
		case NodeVariable:
			field(n.Name)
		case NodeReference:
			field(n.Formula)
		default:
			node(n.Operands[0])
			node(n.Operands[1])
		}
	}
	field("formula_v1")
	field(strconv.Itoa(len(set.Variables)))
	for _, variable := range set.Variables {
		field(variable.Name)
		kind(variable.Type)
	}
	field(strconv.Itoa(len(set.Formulas)))
	for _, formula := range set.Formulas {
		field(formula.ID)
		field(formula.Target)
		field(strconv.Itoa(formula.Rank))
		kind(formula.Output)
		field(formula.Quantum)
		field(formula.Mode)
		node(formula.Root)
	}
	return hex.EncodeToString(sum.Sum(nil))
}

func firstBranches(node Node) Node {
	if node.Kind == NodeIf {
		return firstBranches(node.Operands[1])
	}
	out := node
	if len(node.Operands) > 0 {
		out.Operands = make([]Node, len(node.Operands))
		for index, operand := range node.Operands {
			out.Operands[index] = firstBranches(operand)
		}
	}
	return out
}

func TestDigestsAreDeterministicAndV1PrintsAreUnchanged(t *testing.T) {
	profile := testProfile(t)
	limits := Limits{Variables: 8, Formulas: 3, Nodes: 400, Depth: 6, Digits: 40, Rows: 10, Work: 1000000}
	random := rand.New(rand.NewSource(2071))
	types := []Type{number, usd, hour, usdHour}
	prints := map[string]string{}
	met := map[string]int{}
	for round := 0; round < 6000; round++ {
		g := &grower{random: random, depth: 6, reference: types[random.Intn(4)], conditionals: random.Intn(3) != 0}
		set := Set{}
		for _, kind := range types {
			set.Variables = append(set.Variables, decl(pool[kind]+"1", kind), decl(pool[kind]+"2", kind))
		}
		for index := 0; index < 1+random.Intn(3); index++ {
			output := types[random.Intn(4)]
			id := []string{"f", "g", "h"}[index]
			set.Formulas = append(set.Formulas, Formula{ID: id, Target: id, Rank: 1 + random.Intn(3), Output: output,
				Quantum: []string{"1", "0.01", "0.0001"}[random.Intn(3)], Mode: []string{"floor", "half_even"}[random.Intn(2)], Root: g.node(output, 1, false)})
		}
		copied, found := structure(profile, limits, set)
		if found != nil {
			t.Fatalf("round %d: %v", round, found)
		}
		digest := contentDigest(copied)
		shuffled := cloneSet(set)
		random.Shuffle(len(shuffled.Variables), func(a, b int) {
			shuffled.Variables[a], shuffled.Variables[b] = shuffled.Variables[b], shuffled.Variables[a]
		})
		random.Shuffle(len(shuffled.Formulas), func(a, b int) {
			shuffled.Formulas[a], shuffled.Formulas[b] = shuffled.Formulas[b], shuffled.Formulas[a]
		})
		again, _ := structure(profile, limits, shuffled)
		if contentDigest(again) != digest || contentDigest(copied) != digest {
			t.Fatalf("round %d: the digest depends on the order of declaration or on the call", round)
		}
		key := fmt.Sprintf("%+v", copied)
		if earlier, ok := prints[digest]; ok && earlier != key {
			t.Fatalf("round %d: two contents share a digest\n%s\n%s", round, earlier, key)
		}
		prints[digest] = key
		legacy := legacyDigest(copied)
		chosen := false
		for _, formula := range copied.Formulas {
			chosen = chosen || chooses(formula.Root)
		}
		if !chosen {
			met["v1"]++
			if digest != legacy {
				t.Fatalf("round %d: a v1 print changed", round)
			}
			continue
		}
		met["v2"]++
		if digest == legacy || semantics(copied) != SemanticsV2 {
			t.Fatalf("round %d: a set with a choice prints as v1", round)
		}
		flattened := cloneSet(copied)
		for index := range flattened.Formulas {
			flattened.Formulas[index].Root = firstBranches(flattened.Formulas[index].Root)
		}
		if contentDigest(flattened) != legacyDigest(flattened) {
			t.Fatalf("round %d: a set whose choices are removed does not print as v1", round)
		}
	}
	t.Logf("met %v, %d distinct prints", met, len(prints))
	if met["v1"] < 1500 || met["v2"] < 2500 || len(prints) < 5000 {
		t.Fatalf("met %v, %d distinct prints", met, len(prints))
	}
}
