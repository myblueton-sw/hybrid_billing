package formula

import (
	"sort"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/exact"
)

var quanta = map[string]int{"1": 0, "0.1": 1, "0.01": 2, "0.001": 3, "0.0001": 4}

type step struct {
	kind     string
	value    exact.Fraction
	variable int
	row      bool
	formula  int
	test     *step
	left     *step
	right    *step
}

type unit struct {
	id      string
	output  Type
	scale   int
	quantum string
	mode    string
	root    *step
	refs    []int
	outside int64
	inside  int64
}

type Compiled struct {
	semantics string
	digest    string
	declared  []Variable
	declRows  []Variable
	profile   decimal.Profile
	limits    Limits
	variables map[string]int
	rows      map[string]int
	units     []unit
	order     []int
	targets   map[string]int
}

type findings map[Finding]bool

func (f findings) add(code, formula string) { f[Finding{Code: code, Formula: formula}] = true }

func (f findings) list() []Finding {
	out := make([]Finding, 0, len(f))
	for finding := range f {
		out = append(out, finding)
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].Code != out[b].Code {
			return codeOrder[out[a].Code] < codeOrder[out[b].Code]
		}
		return out[a].Formula < out[b].Formula
	})
	return out
}

type walk struct {
	profile   decimal.Profile
	limits    Limits
	count     int
	malformed bool
}

func (w *walk) form(node Node) bool {
	switch {
	case node.Kind == NodeConstant:
		if len(node.Number) > maxNumberBytes || node.Name != "" || node.Formula != "" || !validType(node.Type) {
			return false
		}
		_, err := decimal.Parse(w.profile, node.Number)
		return err == nil
	case node.Kind == NodeVariable:
		return validID(node.Name) && node.Number == "" && node.Formula == "" && node.Type == Type{}
	case node.Kind == NodeReference:
		return validID(node.Formula) && node.Number == "" && node.Name == "" && node.Type == Type{}
	case arity[node.Kind] > 0:
		return len(node.Operands) == arity[node.Kind] && node.Number == "" && node.Name == "" && node.Formula == "" && node.Type == Type{}
	}
	return false
}

func (w *walk) copy(node Node, depth int) (Node, string) {
	w.count++
	if w.count > w.limits.Nodes {
		return Node{}, CodeTooLarge
	}
	if depth > w.limits.Depth {
		return Node{}, CodeTooDeep
	}
	out := Node{Kind: node.Kind, Number: node.Number, Type: node.Type, Name: node.Name, Formula: node.Formula}
	if !w.form(node) || (arity[node.Kind] == 0 && len(node.Operands) > 0) {
		w.malformed = true
	}
	if arity[node.Kind] > 0 && len(node.Operands) == arity[node.Kind] {
		out.Operands = make([]Node, 0, len(node.Operands))
		for _, operand := range node.Operands {
			child, code := w.copy(operand, depth+1)
			if code != "" {
				return Node{}, code
			}
			out.Operands = append(out.Operands, child)
		}
	}
	return out, ""
}

func structure(profile decimal.Profile, limits Limits, set Set) (Set, []Finding) {
	found := findings{}
	if len(set.Variables)+len(set.Rows) > limits.Variables || len(set.Formulas) > limits.Formulas {
		found.add(CodeTooMany, "")
		return Set{}, found.list()
	}
	out := Set{Variables: make([]Variable, 0, len(set.Variables)), Rows: make([]Variable, 0, len(set.Rows)), Formulas: make([]Formula, 0, len(set.Formulas))}
	names := map[string]bool{}
	declare := func(declared []Variable, into *[]Variable) {
		for _, variable := range declared {
			if !validID(variable.Name) || !validType(variable.Type) || names[variable.Name] {
				found.add(CodeMalformed, "")
				continue
			}
			names[variable.Name] = true
			*into = append(*into, variable)
		}
	}
	declare(set.Variables, &out.Variables)
	declare(set.Rows, &out.Rows)
	ids := map[string]bool{}
	for _, formula := range set.Formulas {
		if !validID(formula.ID) {
			found.add(CodeMalformed, "")
			continue
		}
		if ids[formula.ID] {
			found.add(CodeMalformed, "")
		}
		ids[formula.ID] = true
		w := &walk{profile: profile, limits: limits}
		root, code := w.copy(formula.Root, 1)
		if code != "" {
			found.add(code, formula.ID)
			continue
		}
		_, known := quanta[formula.Quantum]
		readable := false
		if known {
			_, err := decimal.Parse(profile, formula.Quantum)
			readable = err == nil
		}
		if w.malformed || !validID(formula.Target) || formula.Rank < 1 || formula.Rank > maxRank ||
			!validType(formula.Output) || !readable || !exact.ValidMode(formula.Mode) {
			found.add(CodeMalformed, formula.ID)
		}
		copied := formula
		copied.Root = root
		out.Formulas = append(out.Formulas, copied)
	}
	if len(found) > 0 {
		return Set{}, found.list()
	}
	sort.Slice(out.Variables, func(a, b int) bool { return out.Variables[a].Name < out.Variables[b].Name })
	sort.Slice(out.Rows, func(a, b int) bool { return out.Rows[a].Name < out.Rows[b].Name })
	sort.Slice(out.Formulas, func(a, b int) bool { return out.Formulas[a].ID < out.Formulas[b].ID })
	return out, nil
}

func rule(kind string, left, right Type) (Type, bool) {
	if left.Kind == KindCondition || right.Kind == KindCondition {
		return Type{}, false
	}
	switch kind {
	case NodeLt, NodeLe, NodeEq:
		return Type{Kind: KindCondition}, left == right
	case NodeAdd, NodeSub, NodeMin, NodeMax:
		return left, left == right
	case NodeMul:
		switch {
		case left.Kind == KindNumber:
			return right, true
		case right.Kind == KindNumber:
			return left, true
		case left.Kind == KindQuantity && right.Kind == KindPrice && left.Unit == right.Unit:
			return Type{Kind: KindMoney, Currency: right.Currency}, true
		case left.Kind == KindPrice && right.Kind == KindQuantity && left.Unit == right.Unit:
			return Type{Kind: KindMoney, Currency: left.Currency}, true
		}
	case NodeDiv:
		switch {
		case right.Kind == KindNumber:
			return left, true
		case left == right:
			return Type{Kind: KindNumber}, true
		case left.Kind == KindMoney && right.Kind == KindQuantity:
			return Type{Kind: KindPrice, Currency: left.Currency, Unit: right.Unit}, true
		case left.Kind == KindMoney && right.Kind == KindPrice && left.Currency == right.Currency:
			return Type{Kind: KindQuantity, Unit: right.Unit}, true
		}
	case NodeGrossUp:
		return left, right.Kind == KindNumber
	}
	return Type{}, false
}

type builder struct {
	profile   decimal.Profile
	variables map[string]Type
	slots     map[string]int
	rows      map[string]Type
	rowSlots  map[string]int
	inSum     bool
	outputs   map[string]Type
	indexes   map[string]int
	found     findings
	id        string
	refs      map[int]bool
	broken    bool
}

func (b *builder) build(node Node) (*step, Type, bool) {
	switch node.Kind {
	case NodeConstant:
		parsed, _ := decimal.Parse(b.profile, node.Number)
		value, ok := exact.Of(parsed)
		if !ok {
			b.broken = true
			return nil, Type{}, false
		}
		return &step{kind: NodeConstant, value: value}, node.Type, true
	case NodeVariable:
		if declared, ok := b.rows[node.Name]; ok {
			if !b.inSum {
				b.found.add(CodeRowOutsideSum, b.id)
			}
			return &step{kind: NodeVariable, variable: b.rowSlots[node.Name], row: true}, declared, true
		}
		declared, ok := b.variables[node.Name]
		if !ok {
			b.found.add(CodeUnknownName, b.id)
			return nil, Type{}, false
		}
		return &step{kind: NodeVariable, variable: b.slots[node.Name]}, declared, true
	case NodeReference:
		if b.inSum {
			b.found.add(CodeReferenceInSum, b.id)
		}
		output, ok := b.outputs[node.Formula]
		if !ok {
			b.found.add(CodeUnknownName, b.id)
			return nil, Type{}, false
		}
		b.refs[b.indexes[node.Formula]] = true
		return &step{kind: NodeReference, formula: b.indexes[node.Formula]}, output, true
	}
	if node.Kind == NodeIf {
		return b.choice(node)
	}
	if node.Kind == NodeSum {
		return b.total(node)
	}
	left, leftType, leftTyped := b.build(node.Operands[0])
	right, rightType, rightTyped := b.build(node.Operands[1])
	if node.Operands[1].Kind == NodeConstant {
		parsed, _ := decimal.Parse(b.profile, node.Operands[1].Number)
		margin, ok := exact.Of(parsed)
		if !ok {
			b.broken = true
			return nil, Type{}, false
		}
		if node.Kind == NodeDiv && margin.Sign() == 0 {
			b.found.add(CodeConstantZero, b.id)
		}
		if node.Kind == NodeGrossUp && (margin.Sign() < 0 || !margin.Less(exact.Whole(1))) {
			b.found.add(CodeMarginRange, b.id)
		}
	}
	if !leftTyped || !rightTyped {
		return nil, Type{}, false
	}
	result, ok := rule(node.Kind, leftType, rightType)
	if !ok {
		b.found.add(CodeTypeMismatch, b.id)
		return nil, Type{}, false
	}
	return &step{kind: node.Kind, left: left, right: right}, result, true
}

func (b *builder) choice(node Node) (*step, Type, bool) {
	test, testType, testTyped := b.build(node.Operands[0])
	left, leftType, leftTyped := b.build(node.Operands[1])
	right, rightType, rightTyped := b.build(node.Operands[2])
	if !testTyped || !leftTyped || !rightTyped {
		return nil, Type{}, false
	}
	if testType.Kind != KindCondition || leftType != rightType || leftType.Kind == KindCondition {
		b.found.add(CodeTypeMismatch, b.id)
		return nil, Type{}, false
	}
	return &step{kind: NodeIf, test: test, left: left, right: right}, leftType, true
}

func (b *builder) total(node Node) (*step, Type, bool) {
	if b.inSum {
		b.found.add(CodeNestedSum, b.id)
	}
	outer := b.inSum
	b.inSum = true
	operand, operandType, typed := b.build(node.Operands[0])
	b.inSum = outer
	if !typed {
		return nil, Type{}, false
	}
	if operandType.Kind == KindCondition {
		b.found.add(CodeTypeMismatch, b.id)
		return nil, Type{}, false
	}
	return &step{kind: NodeSum, left: operand}, operandType, true
}

func count(node Node, inSum bool) (int64, int64) {
	outside, inside := int64(1), int64(0)
	if inSum {
		outside, inside = 0, 1
	}
	for _, operand := range node.Operands {
		more, within := count(operand, inSum || node.Kind == NodeSum)
		outside, inside = outside+more, inside+within
	}
	return outside, inside
}

func added(left, right int64) int64 {
	if left > workCeiling-right {
		return workCeiling
	}
	return left + right
}

func (c *Compiled) work(chosen int, rows int64) int64 {
	reached := map[int]bool{chosen: true}
	stack := []int{chosen}
	total := int64(0)
	for len(stack) > 0 {
		index := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		u := c.units[index]
		scaled := workCeiling
		if u.inside == 0 || rows <= workCeiling/u.inside {
			scaled = u.inside * rows
		}
		total = added(total, added(u.outside, scaled))
		for _, ref := range u.refs {
			if !reached[ref] {
				reached[ref] = true
				stack = append(stack, ref)
			}
		}
	}
	return total
}

func (c *Compiled) Work(target string, rows int) (int64, error) {
	if !validID(target) || rows < 1 {
		return 0, ErrInvalid
	}
	chosen, ok := c.targets[target]
	if !ok {
		return 0, ErrNotFound
	}
	return c.work(chosen, int64(rows)), nil
}

func (c *Compiled) Limits() Limits { return c.limits }

type Signature struct {
	Formula string
	Output  Type
	Quantum string
	Mode    string
}

func (c *Compiled) Digest() string { return c.digest }

func (c *Compiled) Profile() (string, string) { return c.profile.ID(), c.profile.Revision() }

func (c *Compiled) Variables() []Variable { return append([]Variable{}, c.declared...) }

func (c *Compiled) Rows() []Variable { return append([]Variable{}, c.declRows...) }

func (c *Compiled) Signature(target string) (Signature, error) {
	if !validID(target) {
		return Signature{}, ErrInvalid
	}
	chosen, ok := c.targets[target]
	if !ok {
		return Signature{}, ErrNotFound
	}
	u := c.units[chosen]
	return Signature{Formula: u.id, Output: u.output, Quantum: u.quantum, Mode: u.mode}, nil
}

func Compile(profile decimal.Profile, limits Limits, set Set) (*Compiled, []Finding, error) {
	if !profile.Valid() || !limits.valid() {
		return nil, nil, ErrInvalid
	}
	copied, structural := structure(profile, limits, set)
	if structural != nil {
		return nil, structural, nil
	}
	return compile(profile, limits, copied)
}

func compile(profile decimal.Profile, limits Limits, set Set) (*Compiled, []Finding, error) {
	b := &builder{profile: profile, variables: map[string]Type{}, slots: map[string]int{}, rows: map[string]Type{}, rowSlots: map[string]int{}, outputs: map[string]Type{}, indexes: map[string]int{}, found: findings{}}
	for index, variable := range set.Variables {
		b.variables[variable.Name] = variable.Type
		b.slots[variable.Name] = index
	}
	for index, row := range set.Rows {
		b.rows[row.Name] = row.Type
		b.rowSlots[row.Name] = index
	}
	for index, formula := range set.Formulas {
		b.outputs[formula.ID] = formula.Output
		b.indexes[formula.ID] = index
	}
	type place struct {
		target string
		rank   int
	}
	places := map[place]int{}
	compiled := &Compiled{semantics: semantics(set), digest: contentDigest(set), declared: append([]Variable{}, set.Variables...), declRows: append([]Variable{}, set.Rows...), profile: profile, limits: limits, variables: b.slots, rows: b.rowSlots, units: make([]unit, len(set.Formulas)), targets: map[string]int{}}
	for index, formula := range set.Formulas {
		b.id, b.refs, b.inSum = formula.ID, map[int]bool{}, false
		root, output, typed := b.build(formula.Root)
		if typed && output != formula.Output {
			b.found.add(CodeTypeMismatch, formula.ID)
		}
		refs := make([]int, 0, len(b.refs))
		for ref := range b.refs {
			refs = append(refs, ref)
		}
		sort.Ints(refs)
		outside, inside := count(formula.Root, false)
		compiled.units[index] = unit{id: formula.ID, output: formula.Output, scale: quanta[formula.Quantum], quantum: formula.Quantum, mode: formula.Mode, root: root, refs: refs, outside: outside, inside: inside}
		places[place{formula.Target, formula.Rank}]++
		if best, ok := compiled.targets[formula.Target]; !ok || formula.Rank < set.Formulas[best].Rank {
			compiled.targets[formula.Target] = index
		}
	}
	waiting := make([]int, len(compiled.units))
	dependents := make([][]int, len(compiled.units))
	ready := []int{}
	for index, u := range compiled.units {
		waiting[index] = len(u.refs)
		for _, ref := range u.refs {
			dependents[ref] = append(dependents[ref], index)
		}
		if len(u.refs) == 0 {
			ready = append(ready, index)
		}
	}
	for len(ready) > 0 {
		index := ready[0]
		ready = ready[1:]
		compiled.order = append(compiled.order, index)
		for _, dependent := range dependents[index] {
			waiting[dependent]--
			if waiting[dependent] == 0 {
				ready = append(ready, dependent)
			}
		}
	}
	for index, left := range waiting {
		if left > 0 {
			b.found.add(CodeCycle, compiled.units[index].id)
		}
	}
	for index, formula := range set.Formulas {
		if places[place{formula.Target, formula.Rank}] > 1 {
			b.found.add(CodeRankConflict, formula.ID)
		}
		if compiled.work(index, int64(limits.Rows)) > int64(limits.Work) {
			b.found.add(CodeTooMuchWork, formula.ID)
		}
	}
	if b.broken {
		return nil, nil, ErrInvalid
	}
	if len(b.found) > 0 {
		return nil, b.found.list(), nil
	}
	return compiled, nil, nil
}
