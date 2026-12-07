package server

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"sort"
	"strings"
	"testing"
)

func TestInstallationGrantCallersAreFixed(t *testing.T) {
	want := []string{"governorbootstrap.go acceptNomination", "seed.go seedInstallationGrants", "signin.go activate"}
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			ast.Inspect(fn, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.SelectorExpr:
					if x.Sel.Name == "grantInstallation" {
						found[name+" "+fn.Name.Name] = true
					}
				case *ast.Ident:
					if x.Name == "grantInstallation" && fn.Name.Name != "grantInstallation" {
						found[name+" "+fn.Name.Name] = true
					}
				}
				return true
			})
		}
	}
	got := []string{}
	for site := range found {
		got = append(got, site)
	}
	sort.Strings(got)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("grantInstallation callers %v want %v", got, want)
	}
}
