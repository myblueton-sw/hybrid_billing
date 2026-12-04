package server

import (
	"go/parser"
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
			"apps/api/server/energyusejournal.go": true, "apps/api/server/vmenergy.go": true, "apps/api/server/vmstatement.go": true},
		"vcentersim": {"apps/api/server/connectorsettings.go": true, "apps/api/server/vmcollect.go": true, "apps/api/server/vmwindow.go": true},
		"energyuse":  {"apps/api/server/energyusejournal.go": true, "apps/api/server/vmenergy.go": true},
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
