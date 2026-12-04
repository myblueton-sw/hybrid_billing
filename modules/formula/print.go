package formula

import (
	"sort"
	"strconv"
	"strings"
)

func printType(out *strings.Builder, t Type) {
	out.WriteString(t.Kind)
	switch t.Kind {
	case KindMoney:
		out.WriteString("(" + t.Currency + ")")
	case KindQuantity:
		out.WriteString("(" + t.Unit + ")")
	case KindPrice:
		out.WriteString("(" + t.Currency + ", " + t.Unit + ")")
	}
}

func printNode(out *strings.Builder, node Node) {
	switch node.Kind {
	case NodeConstant:
		out.WriteString("num(" + node.Number)
		if node.Type.Kind != KindNumber {
			out.WriteString(", ")
			printType(out, node.Type)
		}
	case NodeVariable:
		out.WriteString("var(" + node.Name)
	case NodeReference:
		out.WriteString("ref(" + node.Formula)
	default:
		out.WriteString(node.Kind + "(")
		for index, operand := range node.Operands {
			if index > 0 {
				out.WriteString(", ")
			}
			printNode(out, operand)
		}
	}
	out.WriteString(")")
}

func printDeclared(out *strings.Builder, word string, declared []Variable) {
	sorted := append([]Variable{}, declared...)
	sort.SliceStable(sorted, func(a, b int) bool { return sorted[a].Name < sorted[b].Name })
	for _, variable := range sorted {
		out.WriteString(word + " " + variable.Name + " ")
		printType(out, variable.Type)
		out.WriteString(";\n")
	}
}

func Print(set Set) string {
	var out strings.Builder
	printDeclared(&out, "variable", set.Variables)
	printDeclared(&out, "row", set.Rows)
	formulas := append([]Formula{}, set.Formulas...)
	sort.SliceStable(formulas, func(a, b int) bool { return formulas[a].ID < formulas[b].ID })
	for _, formula := range formulas {
		out.WriteString("formula " + formula.ID + " target " + formula.Target + " rank " + strconv.Itoa(formula.Rank) + " output ")
		printType(&out, formula.Output)
		out.WriteString(" quantum " + formula.Quantum + " mode " + formula.Mode + " = ")
		printNode(&out, formula.Root)
		out.WriteString(";\n")
	}
	return out.String()
}
