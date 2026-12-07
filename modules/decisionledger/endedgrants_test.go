package decisionledger

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestEndedGrantsAreRecordedOnlyOnAGrantRevocation(t *testing.T) {
	o := options(t)
	l := must(t, o)
	d := sample("1")
	d.EndedGrants = []string{"path-grant-b", "path-grant-c"}
	if _, err := l.Commit(d); err != nil {
		t.Fatal(err)
	}
	plain := sample("2")
	if _, err := l.Commit(plain); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Decision){
		"a duplicate id":     func(d *Decision) { d.EndedGrants = []string{"g-x", "g-x"} },
		"the target itself":  func(d *Decision) { d.EndedGrants = []string{d.Target} },
		"an empty id":        func(d *Decision) { d.EndedGrants = []string{""} },
		"a delegation":       func(d *Decision) { d.Decision = RevokeDelegation; d.EndedGrants = []string{"g-x"} },
		"an identity line":   func(d *Decision) { *d = identitySamples()[SuspendUser]; d.EndedGrants = []string{"g-x"} },
		"an increase intent": func(d *Decision) { *d = identitySamples()[IncreaseIntent]; d.EndedGrants = []string{"g-x"} },
		"a bundle intent":    func(d *Decision) { *d = bundleSamples()[BundleIssueIntent]; d.EndedGrants = []string{"g-x"} },
	} {
		bad := sample("3")
		change(&bad)
		if _, err := l.Commit(bad); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	got := l.Decisions()
	if len(got) != 2 || !slices.Equal(got[0].Decision.EndedGrants, d.EndedGrants) || got[1].Decision.EndedGrants != nil {
		t.Fatalf("decisions %+v", got)
	}
	l.Close()
	data, err := os.ReadFile(filepath.Join(o.Dir, RelativeFile))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(data, []byte(`"ended_grants"`)) != 1 || bytes.Count(data, []byte(`{"v":3,`)) != 1 {
		t.Fatalf("ended_grants written %d times", bytes.Count(data, []byte(`"ended_grants"`)))
	}
	again := must(t, o)
	defer again.Close()
	if r := again.Decisions(); len(r) != 2 || !slices.Equal(r[0].Decision.EndedGrants, d.EndedGrants) {
		t.Fatalf("reopened %+v", r)
	}
}
