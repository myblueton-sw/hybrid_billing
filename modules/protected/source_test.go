package protected

import (
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

func TestSourceRules(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") {
			continue
		}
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
			t.Fatalf("%s has comments", name)
		}
		if strings.Contains(string(data), "flo"+"at") {
			t.Fatalf("%s mentions binary fractions", name)
		}
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		for _, spec := range file.Imports {
			if strings.Contains(spec.Path.Value, ".") && !checkpointImport(name, spec.Path.Value) {
				t.Fatalf("%s imports %s", name, spec.Path.Value)
			}
		}
	}
}

func checkpointImport(file, path string) bool {
	return file == "democheckpoint.go" && path == `"github.com/myblueton-sw/hybrid_billing/internal/demostate"`
}

func TestCheckpointImportBoundary(t *testing.T) {
	const codec = `"github.com/myblueton-sw/hybrid_billing/internal/demostate"`
	if checkpointImport("draft.go", codec) || checkpointImport("democheckpoint.go", strings.Replace(codec, "demostate", "demostate/extra", 1)) {
		t.Fatal("checkpoint exception escaped its boundary")
	}
}
