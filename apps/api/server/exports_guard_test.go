package server

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

func sourceExportConfirmation(filename string, fn *ast.FuncDecl, sel *ast.SelectorExpr) bool {
	if sel.Sel.Name != "Confirm" || fn.Recv == nil || len(fn.Recv.List) != 1 || len(fn.Recv.List[0].Names) != 1 {
		return false
	}
	owner, ok := sel.X.(*ast.SelectorExpr)
	if !ok || owner.Sel.Name != "registry" {
		return false
	}
	base, ok := owner.X.(*ast.Ident)
	if !ok {
		return false
	}
	switch {
	case filename == "exportscommands.go" && fn.Name.Name == "Apply":
		typ, ok := fn.Recv.List[0].Type.(*ast.Ident)
		return ok && typ.Name == "exportConfirmHandler" && base.Name == "host"
	case filename == "exportsjournal.go" && fn.Name.Name == "replay":
		star, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
		if !ok {
			return false
		}
		typ, ok := star.X.(*ast.Ident)
		return ok && typ.Name == "exportsHost" && base.Name == fn.Recv.List[0].Names[0].Name
	}
	return false
}

func TestExportConfirmationExceptionIsExact(t *testing.T) {
	for _, tc := range []struct {
		name, file, receiver, function, expression string
		want                                       bool
	}{
		{"command", "exportscommands.go", "h exportConfirmHandler", "Apply", "host.registry.Confirm", true},
		{"replay", "exportsjournal.go", "h *exportsHost", "replay", "h.registry.Confirm", true},
		{"renamed", "exportsjournal.go", "host *exportsHost", "replay", "host.registry.Confirm", true},
		{"file", "other.go", "h exportConfirmHandler", "Apply", "host.registry.Confirm", false},
		{"function", "exportscommands.go", "h exportConfirmHandler", "other", "host.registry.Confirm", false},
		{"handler", "exportscommands.go", "h exportGenerateHandler", "Apply", "host.registry.Confirm", false},
		{"pointer", "exportscommands.go", "h *exportConfirmHandler", "Apply", "host.registry.Confirm", false},
		{"local", "exportscommands.go", "h exportConfirmHandler", "Apply", "other.registry.Confirm", false},
		{"owner", "exportscommands.go", "h exportConfirmHandler", "Apply", "host.approvals.Confirm", false},
		{"value", "exportsjournal.go", "h exportsHost", "replay", "h.registry.Confirm", false},
		{"identifier", "exportsjournal.go", "h *exportsHost", "replay", "other.registry.Confirm", false},
		{"deeper", "exportsjournal.go", "h *exportsHost", "replay", "h.other.registry.Confirm", false},
		{"method", "exportsjournal.go", "h *exportsHost", "replay", "h.registry.Dispatch", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file, err := parser.ParseFile(token.NewFileSet(), tc.file, "package server; func ("+tc.receiver+") "+tc.function+"() { _ = "+tc.expression+" }", 0)
			if err != nil {
				t.Fatal(err)
			}
			fn := file.Decls[0].(*ast.FuncDecl)
			sel := fn.Body.List[0].(*ast.AssignStmt).Rhs[0].(*ast.SelectorExpr)
			if got := sourceExportConfirmation(tc.file, fn, sel); got != tc.want {
				t.Fatal("export confirmation exception", got, tc.want)
			}
		})
	}
}
