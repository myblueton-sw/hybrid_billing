package server

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

var approvalReportSites = map[[2]string]string{
	{"formulaactivate.go", "activate"}:                "formulaHandler",
	{"formulaactivate.go", "formulaActivationFailed"}: "*Server",
	{"fxapproval.go", "fxExecute"}:                    "fxHandler",
}

func receiverType(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) != 1 {
		return ""
	}
	switch typ := fn.Recv.List[0].Type.(type) {
	case *ast.Ident:
		return typ.Name
	case *ast.StarExpr:
		if base, ok := typ.X.(*ast.Ident); ok {
			return "*" + base.Name
		}
	}
	return ""
}

func sourceApprovalReport(filename string, fn *ast.FuncDecl, sel *ast.SelectorExpr) bool {
	want, ok := approvalReportSites[[2]string{filename, fn.Name.Name}]
	if !ok || sel.Sel.Name != "Report" || receiverType(fn) != want {
		return false
	}
	owner, ok := sel.X.(*ast.SelectorExpr)
	if !ok || owner.Sel.Name != "approvals" {
		return false
	}
	base, ok := owner.X.(*ast.Ident)
	return ok && base.Name == "s"
}

func TestApprovalReportExceptionIsExact(t *testing.T) {
	for _, tc := range []struct {
		file, receiver, function, expression string
		want                                 bool
	}{
		{"formulaactivate.go", "h formulaHandler", "activate", "s.approvals.Report", true},
		{"formulaactivate.go", "s *Server", "formulaActivationFailed", "s.approvals.Report", true},
		{"fxapproval.go", "h fxHandler", "fxExecute", "s.approvals.Report", true},
		{"fxapproval.go", "h fxHandler", "fxExecute", "s.webhooks.Report", false},
		{"fxapproval.go", "h fxHandler", "fxExecute", "s.delivery.Report", false},
		{"fxapproval.go", "h fxHandler", "fxExecute", "other.approvals.Report", false},
		{"fxapproval.go", "h fxHandler", "fxExecute", "s.approvals.Confirm", false},
		{"fxapproval.go", "h *fxHandler", "fxExecute", "s.approvals.Report", false},
		{"fxapproval.go", "h fxHandler", "fxApprove", "s.approvals.Report", false},
		{"other.go", "h fxHandler", "fxExecute", "s.approvals.Report", false},
		{"formulaactivate.go", "h formulaHandler", "formulaActivationFailed", "s.approvals.Report", false},
		{"formulaactivate.go", "s Server", "formulaActivationFailed", "s.approvals.Report", false},
		{"formulaactivate.go", "h formulaHandler", "activate", "s.x.approvals.Report", false},
	} {
		file, err := parser.ParseFile(token.NewFileSet(), tc.file, "package server; func ("+tc.receiver+") "+tc.function+"(){ _ = "+tc.expression+" }", 0)
		if err != nil {
			t.Fatal(err)
		}
		fn := file.Decls[0].(*ast.FuncDecl)
		sel := fn.Body.List[0].(*ast.AssignStmt).Rhs[0].(*ast.SelectorExpr)
		if got := sourceApprovalReport(tc.file, fn, sel); got != tc.want {
			t.Fatal(tc, got)
		}
	}
}
