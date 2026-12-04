package server

import (
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

func TestOnlyListedFilesImportTheVMHistoryModules(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	const prefix = "github.com/myblueton-sw/hybrid_billing/modules/"
	allowed := map[string]map[string]bool{
		"vmhistory": {"apps/api/server/vmhistorysettings.go": true, "apps/api/server/vmhistorycapacity.go": true, "apps/api/server/vmhistoryjournal.go": true,
			"apps/api/server/vmcollect.go": true, "apps/api/server/vmwindow.go": true, "apps/api/server/vmshares.go": true,
			"apps/api/server/energyusejournal.go": true, "apps/api/server/vmenergy.go": true, "apps/api/server/vmstatement.go": true,
			"apps/api/server/vmhistorycmds.go": true, "apps/api/server/vmproposals.go": true, "apps/api/server/vmchanges.go": true, "apps/api/server/vmreads.go": true,
			"apps/api/server/vmqstatement.go": true, "apps/api/server/vmscreenreads.go": true},
		"vcentersim": {"apps/api/server/connectorsettings.go": true, "apps/api/server/vmcollect.go": true, "apps/api/server/vmwindow.go": true},
		"energyuse": {"apps/api/server/energyusejournal.go": true, "apps/api/server/vmenergy.go": true, "apps/api/server/vmhistoryjournal.go": true,
			"apps/api/server/vmbilling.go": true},
	}
	owners := map[string]string{"modules/vmhistory": "vmhistory", "modules/vcentersim": "vcentersim", "modules/energyuse": "energyuse"}
	found := map[string]int{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := entry.Name()
		if entry.IsDir() {
			if path != root && (strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		relative, _ := filepath.Rel(root, path)
		relative = filepath.ToSlash(relative)
		for _, spec := range file.Imports {
			imported := strings.Trim(spec.Path.Value, `"`)
			module, ok := strings.CutPrefix(imported, prefix)
			if !ok || allowed[module] == nil {
				continue
			}
			if owner := owners[filepath.ToSlash(filepath.Dir(relative))]; owner == module || owner == "vcentersim" && module == "vmhistory" {
				continue
			}
			if !allowed[module][relative] {
				t.Errorf("%s imports %s", relative, imported)
				continue
			}
			found[relative]++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for module, files := range allowed {
		for file := range files {
			if found[file] == 0 {
				t.Errorf("%s is listed for %s but does not import it", file, module)
			}
		}
	}
}

func TestVMHistoryEvictionHasNoServerCaller(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	known := map[string]bool{"s.connectors.Evict": true, "s.jobs.Evict": true}
	unwired := map[string]bool{"Evict": true, "Evictions": true, "MinRetention": true, "Eviction": true, "EvictedDay": true, "Tombstone": true, "Evicted": true, "OpEvict": true, "RawEvicted": true, "ErrEvicted": true}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		vmhistory := ""
		for _, spec := range file.Imports {
			if strings.HasSuffix(strings.Trim(spec.Path.Value, `"`), "/modules/vmhistory") {
				vmhistory = "vmhistory"
				if spec.Name != nil {
					vmhistory = spec.Name.Name
				}
			}
		}
		ast.Inspect(file, func(node ast.Node) bool {
			selector, ok := node.(*ast.SelectorExpr)
			if !ok || !unwired[selector.Sel.Name] {
				return true
			}
			var text strings.Builder
			if err := printer.Fprint(&text, set, selector); err != nil {
				t.Fatal(err)
			}
			if ident, named := selector.X.(*ast.Ident); named && vmhistory != "" && ident.Name == vmhistory || selector.Sel.Name == "Evict" && !known[text.String()] || selector.Sel.Name == "Evictions" {
				t.Errorf("%s:%d uses %s; vm history eviction stays unwired (HYB-201 step 11, D06)", name, set.Position(selector.Pos()).Line, text.String())
			}
			return true
		})
	}
}
