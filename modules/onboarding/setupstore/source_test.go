package setupstore

import (
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"strings"
	"testing"
)

var wallClock = regexp.MustCompile(`\btime\.(Now|Since|Until|After|AfterFunc|Tick|NewTicker|NewTimer|Sleep)\(`)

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
			t.Fatalf("%s has a comment", name)
		}
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		if found := wallClock.FindString(string(data)); found != "" {
			t.Fatalf("%s reads the wall clock: %s", name, found)
		}
		for _, spec := range file.Imports {
			path := strings.Trim(spec.Path.Value, `"`)
			if strings.Contains(path, ".") && path != "github.com/myblueton-sw/hybrid_billing/modules/onboarding/cloudsetup" &&
				path != "github.com/myblueton-sw/hybrid_billing/packages/contracts/onboarding" {
				t.Fatalf("%s imports %s", name, path)
			}
		}
	}
}
