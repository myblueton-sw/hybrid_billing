package identityadmit_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

const (
	accessPath = "github.com/myblueton-sw/hybrid_billing/modules/customeraccess"
	sealPath   = accessPath + "/internal/seal"
)

func TestOnlyTheBindingMintsAdmittedValues(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	tree := filepath.Join(root, "modules", "customeraccess")
	binding := filepath.Join(tree, "identityadmit")
	sealImporters := map[string]bool{tree: true, binding: true}
	scanned, mints, seals := 0, 0, 0
	for _, top := range []string{"modules", "apps"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if name := entry.Name(); strings.HasPrefix(name, ".") || name == "node_modules" || name == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") {
				return nil
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				return err
			}
			scanned++
			dir := filepath.Dir(path)
			inTree := dir == tree || strings.HasPrefix(dir, tree+string(filepath.Separator))
			test := strings.HasSuffix(path, "_test.go")
			alias := ""
			for _, imported := range file.Imports {
				name := strings.Trim(imported.Path.Value, "\"`")
				switch name {
				case sealPath:
					if !inTree || !test && !sealImporters[dir] {
						t.Errorf("%s imports %s", path, name)
					}
					if !test {
						seals++
					}
				case accessPath:
					alias = "customeraccess"
					if imported.Name != nil {
						alias = imported.Name.Name
					}
				}
			}
			if alias == "" || alias == "_" {
				return nil
			}
			ast.Inspect(file, func(n ast.Node) bool {
				selector, ok := n.(*ast.SelectorExpr)
				if !ok || selector.Sel.Name != "Admit" {
					return true
				}
				if id, ok := selector.X.(*ast.Ident); !ok || id.Name != alias {
					return true
				}
				switch {
				case dir == binding && !test:
					mints++
				case inTree && test:
				default:
					t.Errorf("%s constructs customeraccess.Admitted", path)
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if scanned < 100 || mints == 0 || seals < 2 {
		t.Errorf("the scan read %d files, %d mints in the binding and %d seal imports", scanned, mints, seals)
	}
}
