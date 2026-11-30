package intake

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheReplayRegistryIsBuiltOnlyByTheReproducer(t *testing.T) {
	root := filepath.Join("..", "..")
	var callers []string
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
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), "NewReplayRegistry(") {
			relative, _ := filepath.Rel(root, path)
			callers = append(callers, filepath.ToSlash(relative))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"modules/intake/extraction.go": true, "modules/evidencelink/reproduce.go": true}
	if len(callers) != len(want) {
		t.Fatalf("callers %v", callers)
	}
	for _, caller := range callers {
		if !want[caller] {
			t.Errorf("%s builds a replay registry", caller)
		}
	}
	data, err := os.ReadFile(filepath.Join(root, "modules", "evidencelink", "reproduce.go"))
	if err != nil || strings.Count(string(data), "NewReplayRegistry(") != 1 {
		t.Errorf("the reproducer builds %d replay registries: %v", strings.Count(string(data), "NewReplayRegistry("), err)
	}
}
