package formula

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/big"
	"math/rand"
	"strconv"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

func (o *oracle) total(node Node) (*big.Rat, string, bool) {
	sum := new(big.Rat)
	for _, row := range o.rows {
		o.row = row
		value, reason, over := o.eval(node.Operands[0])
		o.row = nil
		if over || reason != "" {
			o.note("a sum stopped by a row")
			return nil, reason, over
		}
		sum = new(big.Rat).Add(sum, value)
		if _, _, over := o.fits(sum); over {
			o.note("a sum over the digit limit")
			return nil, "", true
		}
	}
	if len(o.rows) == 0 {
		o.note("a sum over zero rows")
	}
	return sum, "", false
}

func sums(node Node) bool {
	if node.Kind == NodeSum {
		return true
	}
	for _, operand := range node.Operands {
		if sums(operand) {
			return true
		}
	}
	return false
}

func nodesOf(node Node, inSum bool) (int64, int64) {
	inner := inSum || node.Kind == NodeSum
	var outside, inside int64
	if inSum {
		inside = 1
	} else {
		outside = 1
	}
	for _, operand := range node.Operands {
		more, within := nodesOf(operand, inner)
		outside += more
		inside += within
	}
	return outside, inside
}

func referenced(node Node, into map[string]bool) {
	if node.Kind == NodeReference {
		into[node.Formula] = true
	}
	for _, operand := range node.Operands {
		referenced(operand, into)
	}
}

func workOf(set Set, id string, rows int64) int64 {
	byID := map[string]Formula{}
	for _, formula := range set.Formulas {
		byID[formula.ID] = formula
	}
	seen := map[string]bool{id: true}
	queue := []string{id}
	total := int64(0)
	for len(queue) > 0 {
		formula := byID[queue[0]]
		queue = queue[1:]
		outside, inside := nodesOf(formula.Root, false)
		total += outside + inside*rows
		next := map[string]bool{}
		referenced(formula.Root, next)
		for name := range next {
			if _, ok := byID[name]; ok && !seen[name] {
				seen[name] = true
				queue = append(queue, name)
			}
		}
	}
	return total
}

func rowVariables(types []Type) []Variable {
	out := []Variable{}
	for _, kind := range types {
		out = append(out, decl(pool[kind]+"r1", kind), decl(pool[kind]+"r2", kind))
	}
	return out
}

func TestSumsOverRandomRowsAgainstAReference(t *testing.T) {
	profile := testProfile(t)
	random := rand.New(rand.NewSource(2072))
	types := []Type{number, usd, hour, usdHour}
	variables := []Variable{}
	for _, kind := range types {
		variables = append(variables, decl(pool[kind]+"1", kind), decl(pool[kind]+"2", kind))
	}
	rowNames := rowVariables(types)
	named := map[string]bool{}
	for _, row := range rowNames {
		named[row.Name] = true
	}
	texts := []string{"0", "1", "2", "3", "0.5", "-1", "-2.5", "10", "0.25", "7", "100", "0.1", "-0.75", "0.999", "123456.789"}
	quantums := []string{"1", "0.1", "0.01", "0.001", "0.0001"}
	names := []string{"toward_zero", "away_from_zero", "floor", "ceiling", "half_up", "half_even"}
	met := map[string]int{}
	for round := 0; round < 30000; round++ {
		limits := Limits{Variables: 16, Formulas: 2, Nodes: 400, Depth: 6, Digits: []int{6, 12, 40}[random.Intn(3)], Rows: 6, Work: 100000000}
		output, inner := types[random.Intn(4)], types[random.Intn(4)]
		g := &grower{random: random, depth: 6, reference: inner, conditionals: true, rows: true}
		first := Formula{ID: "f", Target: "f", Rank: 1, Output: output, Quantum: quantums[random.Intn(5)], Mode: names[random.Intn(6)], Root: g.node(output, 1, false)}
		second := Formula{ID: "g", Target: "g", Rank: 1, Output: inner, Quantum: quantums[random.Intn(5)], Mode: names[random.Intn(6)], Root: (&grower{random: random, depth: 5, conditionals: true, rows: true}).node(inner, 1, false)}
		set := pooled(variables, rowNames, first, second)
		compiled, found, err := Compile(profile, limits, set)
		if err != nil || compiled == nil {
			t.Fatalf("round %d: a tree built to be well typed is refused: %v %v\n%+v", round, err, found, first)
		}
		o := &oracle{values: map[string]*big.Rat{}, named: named, digits: limits.Digits, met: met}
		inputs := []Input{}
		for _, variable := range variables {
			text := texts[random.Intn(len(texts))]
			inputs = append(inputs, Input{Name: variable.Name, Value: text})
			o.values[variable.Name], _ = new(big.Rat).SetString(text)
		}
		count := random.Intn(limits.Rows + 2)
		if random.Intn(8) == 0 {
			count = 0
		}
		rows := [][]Input{}
		for index := 0; index < count; index++ {
			row := []Input{}
			values := map[string]*big.Rat{}
			for _, variable := range rowNames {
				switch random.Intn(16) {
				case 0:
				case 1:
					row = append(row, Input{Name: variable.Name})
				default:
					text := texts[random.Intn(len(texts))]
					row = append(row, Input{Name: variable.Name, Value: text})
					values[variable.Name], _ = new(big.Rat).SetString(text)
				}
			}
			rows = append(rows, row)
			o.rows = append(o.rows, values)
		}
		result, err := compiled.EvaluateRows("f", inputs, rows)
		if count > limits.Rows {
			met["rows beyond the limit"]++
			if kind(err) != "limit" {
				t.Fatalf("round %d: %d rows: %v", round, count, err)
			}
			continue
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
		if limit {
			met["limit"]++
			if kind(err) != "limit" {
				t.Fatalf("round %d: a limit error expected: %v %s", round, err, shown(result))
			}
			continue
		}
		if sums(first.Root) {
			met["a target with a sum"]++
		}
		if err != nil || shown(result) != want || result.Semantics != SemanticsV2 {
			t.Fatalf("round %d: %v\n got %s %s\nwant %s\n%+v\n%+v\n%v\n%v", round, err, shown(result), result.Semantics, want, first, second, inputs, rows)
		}
	}
	for name, least := range map[string]int{"value": 5000, "variable_not_known": 2000, "division_by_zero": 100, "margin_out_of_range": 300, "limit": 300,
		"rows beyond the limit": 2000, "a target with a sum": 10000, "a sum over zero rows": 3000, "a sum stopped by a row": 3000, "a sum over the digit limit": 100,
		"an unknown row value in the branch taken": 300, "an unknown row value in the branch not taken": 300} {
		defer t.Logf("%s: %d", name, met[name])
		if met[name] < least {
			t.Errorf("%s met %d times", name, met[name])
		}
	}
}

func TestTheWorkOfRandomSetsAgainstAReference(t *testing.T) {
	profile := testProfile(t)
	random := rand.New(rand.NewSource(2073))
	types := []Type{number, usd, hour, usdHour}
	variables := []Variable{}
	for _, kind := range types {
		variables = append(variables, decl(pool[kind]+"1", kind), decl(pool[kind]+"2", kind))
	}
	rowNames := rowVariables(types)
	met := map[string]int{}
	for round := 0; round < 10000; round++ {
		output, inner := types[random.Intn(4)], types[random.Intn(4)]
		g := &grower{random: random, depth: 6, reference: inner, conditionals: random.Intn(2) == 0, rows: true}
		first := Formula{ID: "f", Target: "f", Rank: 1, Output: output, Quantum: "0.01", Mode: "floor", Root: g.node(output, 1, false)}
		second := Formula{ID: "g", Target: "g", Rank: 1, Output: inner, Quantum: "1", Mode: "floor", Root: (&grower{random: random, depth: 5, conditionals: true, rows: true}).node(inner, 1, false)}
		set := pooled(variables, rowNames, first, second)
		rows := int64(1 + random.Intn(50))
		f, g2 := workOf(set, "f", rows), workOf(set, "g", rows)
		budget := []int64{f - 1, f, f + 1, g2 - 1, g2, g2 + 1}[random.Intn(6)]
		if budget < 1 {
			budget = 1
		}
		limits := Limits{Variables: 16, Formulas: 2, Nodes: 400, Depth: 6, Digits: 40, Rows: int(rows), Work: int(budget)}
		compiled, found, err := Compile(profile, limits, set)
		if err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		expected := []string{}
		if f > budget {
			expected = append(expected, "too_much_work@f")
		}
		if g2 > budget {
			expected = append(expected, "too_much_work@g")
		}
		want := strings.Join(expected, " ")
		if got := codes(found); got != want {
			t.Fatalf("round %d: %q, want %q (work %d and %d, budget %d)\n%+v\n%+v", round, got, want, f, g2, budget, first, second)
		}
		if compiled == nil {
			met["refused"]++
			continue
		}
		met["accepted"]++
		bound := 1 + random.Intn(100000)
		if got, err := compiled.Work("f", bound); err != nil || got != workOf(set, "f", int64(bound)) {
			t.Fatalf("round %d: work over %d rows: %v %d, want %d", round, bound, err, got, workOf(set, "f", int64(bound)))
		}
		if g.refers {
			met["a reached formula"]++
		}
		if sums(first.Root) && chooses(first.Root) {
			met["a sum beside a choice"]++
		}
	}
	t.Logf("met %v", met)
	if met["refused"] < 2000 || met["accepted"] < 2000 || met["a reached formula"] < 800 || met["a sum beside a choice"] < 800 {
		t.Fatalf("met %v", met)
	}
}

func stepTwoADigest(set Set) string {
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
			for _, operand := range n.Operands {
				node(operand)
			}
		}
	}
	field("formula_v2")
	field(strconv.Itoa(len(set.Variables)))
	for _, variable := range set.Variables {
		field(variable.Name)
		kind(variable.Type)
	}
	field("0")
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

func TestDigestsWithRowsAndEarlierPrintsAreUnchanged(t *testing.T) {
	profile := testProfile(t)
	limits := Limits{Variables: 16, Formulas: 3, Nodes: 400, Depth: 6, Digits: 40, Rows: 10, Work: 100000000}
	random := rand.New(rand.NewSource(2074))
	types := []Type{number, usd, hour, usdHour}
	prints := map[string]string{}
	met := map[string]int{}
	for round := 0; round < 8000; round++ {
		declared := random.Intn(3) != 0
		g := &grower{random: random, depth: 6, reference: types[random.Intn(4)], conditionals: random.Intn(2) == 0, rows: declared && random.Intn(3) != 0}
		set := Set{}
		for _, kind := range types {
			set.Variables = append(set.Variables, decl(pool[kind]+"1", kind), decl(pool[kind]+"2", kind))
		}
		if declared {
			all := rowVariables(types)
			set.Rows = all[:2+random.Intn(len(all)-1)]
			if g.rows {
				set.Rows = all
			}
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
		for _, list := range [][]Variable{shuffled.Variables, shuffled.Rows} {
			random.Shuffle(len(list), func(a, b int) { list[a], list[b] = list[b], list[a] })
		}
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
		chosen, summing := false, false
		for _, formula := range copied.Formulas {
			chosen = chosen || chooses(formula.Root)
			summing = summing || sums(formula.Root)
		}
		label := semantics(copied)
		switch {
		case len(copied.Rows) > 0:
			met["rows"]++
			if summing {
				met["rows and a sum"]++
			}
			if label != SemanticsV2 || digest == stepTwoADigest(copied) {
				t.Fatalf("round %d: a set with rows prints as before", round)
			}
			bare := cloneSet(copied)
			bare.Rows = nil
			if !summing && contentDigest(bare) == digest {
				t.Fatalf("round %d: removing the rows keeps the digest", round)
			}
		case chosen:
			met["a choice without rows"]++
			if label != SemanticsV2 || digest != stepTwoADigest(copied) {
				t.Fatalf("round %d: a step 2a print changed", round)
			}
		default:
			met["v1"]++
			if label != Semantics || digest != legacyDigest(copied) {
				t.Fatalf("round %d: a v1 print changed", round)
			}
		}
	}
	t.Logf("met %v, %d distinct prints", met, len(prints))
	if met["v1"] < 800 || met["a choice without rows"] < 800 || met["rows"] < 3000 || met["rows and a sum"] < 1500 || len(prints) < 7000 {
		t.Fatalf("met %v, %d distinct prints", met, len(prints))
	}
}
