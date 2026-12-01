package normalize

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func productionCalls(t *testing.T, call string) map[string]int {
	t.Helper()
	root := filepath.Join("..", "..")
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
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if count := strings.Count(string(data), call); count > 0 {
			relative, _ := filepath.Rel(root, path)
			found[filepath.ToSlash(relative)] = count
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestAdoptionApprovalHasOnlyItsKnownCallers(t *testing.T) {
	want := map[string]int{"apps/api/server/normalizemappings.go": 1, "apps/api/server/candidateseed.go": 1, "modules/evidencelink/reproduce.go": 1, "modules/normalize/journal.go": 1}
	if got := productionCalls(t, ".ApproveAdoption("); !reflect.DeepEqual(got, want) {
		t.Fatalf("callers %v", got)
	}
}

func TestRecordedMappingsAreDeclaredOnlyByTheSeedAndTheReproducer(t *testing.T) {
	want := map[string]int{"apps/api/server/candidateseed.go": 1, "modules/evidencelink/reproduce.go": 1}
	got := productionCalls(t, ".DeclareRecordedMapping")
	if !reflect.DeepEqual(got, want) {
		names := make([]string, 0, len(got))
		for name := range got {
			names = append(names, name)
		}
		sort.Strings(names)
		t.Fatalf("callers %v %v", names, got)
	}
}

func TestEvictionStaysUnwired(t *testing.T) {
	if got := productionCalls(t, "normal.Evict("); len(got) != 0 {
		t.Fatalf("normalize eviction is wired before keep covers bundles, holds and connector references: %v", got)
	}
}
