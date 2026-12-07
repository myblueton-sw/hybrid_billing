package pathauthority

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
		if len(file.Comments) != 0 {
			t.Fatalf("%s has a comment", name)
		}
		for _, spec := range file.Imports {
			path := strings.Trim(spec.Path.Value, `"`)
			if strings.Contains(path, ".") && !strings.HasPrefix(path, "github.com/myblueton-sw/hybrid_billing/modules/") {
				t.Fatalf("%s imports %s", name, path)
			}
		}
	}
}

func TestCapabilitiesAreTheFixedPathList(t *testing.T) {
	want := []string{"import-sources", "verify-extractions", "publish-inputs", "declare-mappings", "adopt-mappings", "run-normalization", "run-reconciliation"}
	got := Capabilities()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("capabilities %v", got)
	}
}
