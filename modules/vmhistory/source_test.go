package vmhistory

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const modulePrefix = "github.com/myblueton-sw/hybrid_billing/"

var networkImports = []string{"net", "net/", "os/exec", "syscall", "crypto/tls", "plugin", "unsafe"}

var forbiddenImports = map[string][]string{
	"vmhistory":  {"os", "modules/vcentersim", "modules/energyuse", "modules/connectors", "modules/intake", "modules/hawkeye", "modules/costpool", "modules/reconcile", "modules/rating", "apps/"},
	"vcentersim": {"os", "modules/energyuse", "modules/intake", "modules/hawkeye", "modules/costpool", "modules/reconcile", "modules/rating", "apps/"},
	"energyuse":  {"os", "modules/vmhistory", "modules/vcentersim", "modules/connectors", "modules/intake", "modules/hawkeye", "modules/costpool", "modules/reconcile", "modules/rating", "apps/"},
}

func TestSourceRules(t *testing.T) {
	names, err := filepath.Glob("*.go")
	if err != nil || len(names) == 0 {
		t.Fatal(names, err)
	}
	for _, name := range names {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if lines := strings.Count(string(data), "\n"); lines > 1500 {
			t.Fatalf("%s has %d lines", name, lines)
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, data, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		if len(file.Comments) > 0 {
			t.Fatalf("%s has a comment", name)
		}
	}
}

func forbidden(module, path string) bool {
	for _, banned := range networkImports {
		if path == banned || strings.HasSuffix(banned, "/") && strings.HasPrefix(path, banned) {
			return true
		}
	}
	for _, banned := range forbiddenImports[module] {
		if !strings.Contains(banned, "/") {
			if path == banned {
				return true
			}
			continue
		}
		full := modulePrefix + strings.TrimSuffix(banned, "/")
		if path == full || strings.HasPrefix(path, full+"/") {
			return true
		}
	}
	return false
}

func TestTheVMHistoryModulesImportNoNetworkAndNoNeighbour(t *testing.T) {
	scanned := map[string]int{}
	for module := range forbiddenImports {
		directory := filepath.Join("..", module)
		entries, err := os.ReadDir(directory)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			name := entry.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(directory, name), nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			scanned[module]++
			for _, spec := range file.Imports {
				if path := strings.Trim(spec.Path.Value, `"`); forbidden(module, path) {
					t.Errorf("%s/%s imports %s", module, name, path)
				}
			}
		}
	}
	if scanned["vmhistory"] < 5 {
		t.Fatalf("scanned %v", scanned)
	}
	for path, want := range map[string]bool{"net": true, "net/http": true, "network": false, "os": true, "os/exec": true, "strings": false, modulePrefix + "modules/hawkeye": true, modulePrefix + "modules/hawkeyex": false,
		modulePrefix + "modules/vcentersim": true, modulePrefix + "apps/api/server": true, modulePrefix + "modules/appendjournal": false} {
		if forbidden("vmhistory", path) != want {
			t.Errorf("vmhistory importing %s", path)
		}
	}
	if !forbidden("energyuse", modulePrefix+"modules/vmhistory") || forbidden("vcentersim", modulePrefix+"modules/vmhistory") || !forbidden("vcentersim", modulePrefix+"modules/energyuse") {
		t.Error("the neighbour rules")
	}
}
