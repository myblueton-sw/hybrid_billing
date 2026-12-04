package formula

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"hash"
	"strconv"
)

type printer struct{ sum hash.Hash }

func (p printer) field(text string) {
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(text)))
	p.sum.Write(size[:])
	p.sum.Write([]byte(text))
}

func (p printer) number(value int) { p.field(strconv.Itoa(value)) }

func (p printer) kind(t Type) {
	p.field(t.Kind)
	p.field(t.Currency)
	p.field(t.Unit)
}

func (p printer) node(node Node) {
	p.field(node.Kind)
	switch node.Kind {
	case NodeConstant:
		p.field(node.Number)
		p.kind(node.Type)
	case NodeVariable:
		p.field(node.Name)
	case NodeReference:
		p.field(node.Formula)
	default:
		for _, operand := range node.Operands {
			p.node(operand)
		}
	}
}

func (p printer) hex() string { return hex.EncodeToString(p.sum.Sum(nil)) }

func uses(node Node) bool {
	if laterKinds[node.Kind] {
		return true
	}
	for _, operand := range node.Operands {
		if uses(operand) {
			return true
		}
	}
	return false
}

func semantics(set Set) string {
	if len(set.Rows) > 0 {
		return SemanticsV2
	}
	for _, formula := range set.Formulas {
		if uses(formula.Root) {
			return SemanticsV2
		}
	}
	return Semantics
}

func contentDigest(set Set) string {
	p := printer{sum: sha256.New()}
	label := semantics(set)
	p.field(label)
	p.number(len(set.Variables))
	for _, variable := range set.Variables {
		p.field(variable.Name)
		p.kind(variable.Type)
	}
	if label == SemanticsV2 {
		p.number(len(set.Rows))
		for _, row := range set.Rows {
			p.field(row.Name)
			p.kind(row.Type)
		}
	}
	p.number(len(set.Formulas))
	for _, formula := range set.Formulas {
		p.field(formula.ID)
		p.field(formula.Target)
		p.number(formula.Rank)
		p.kind(formula.Output)
		p.field(formula.Quantum)
		p.field(formula.Mode)
		p.node(formula.Root)
	}
	return p.hex()
}

func limitsDigest(profileID, profileRevision string, limits Limits) string {
	p := printer{sum: sha256.New()}
	p.field(limitsLabel)
	p.field(profileID)
	p.field(profileRevision)
	for _, value := range []int{limits.Variables, limits.Formulas, limits.Nodes, limits.Depth, limits.Digits, limits.Rows, limits.Work} {
		p.number(value)
	}
	return p.hex()
}

func subjectDigest(workspace, set string, revision int, content, limits string, impact Impact) string {
	p := printer{sum: sha256.New()}
	p.field(subjectLabel)
	p.field(workspace)
	p.field(set)
	p.number(revision)
	p.field(content)
	p.field(impact.Manifest)
	p.field(impact.ManifestDigest)
	p.number(impact.Epoch)
	p.field(impact.Coverage)
	p.number(impact.Evaluated)
	p.number(impact.Changed)
	p.number(impact.WithoutValue)
	p.number(impact.Failed)
	p.field(impact.ResultDigest)
	p.field(impact.Currency)
	p.field(impact.Absolute)
	p.field(impact.Requester)
	p.field(limits)
	p.number(len(impact.Differences))
	for _, difference := range impact.Differences {
		p.field(difference.Subject)
		p.field(difference.SubjectDigest)
		p.field(difference.State)
		p.field(difference.Baseline)
		p.field(difference.New)
		p.field(difference.Delta)
	}
	return p.hex()
}

func cloneNode(node Node) Node {
	out := node
	if len(node.Operands) > 0 {
		out.Operands = make([]Node, len(node.Operands))
		for index, operand := range node.Operands {
			out.Operands[index] = cloneNode(operand)
		}
	}
	return out
}

func cloneSet(set Set) Set {
	out := Set{Variables: append([]Variable{}, set.Variables...), Rows: append([]Variable{}, set.Rows...), Formulas: make([]Formula, len(set.Formulas))}
	for index, formula := range set.Formulas {
		out.Formulas[index] = formula
		out.Formulas[index].Root = cloneNode(formula.Root)
	}
	return out
}

func findingsDigest(findings []Finding) string {
	p := printer{sha256.New()}
	p.field(findingsLabel)
	p.number(len(findings))
	for _, finding := range findings {
		p.field(finding.Code)
		p.field(finding.Formula)
	}
	return p.hex()
}
