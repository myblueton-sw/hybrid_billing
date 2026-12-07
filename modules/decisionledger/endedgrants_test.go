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
		"a co-governor field": func(d *Decision) {
			*d = identitySamples()[IncreaseIntent]
			d.Increase = IncreaseCoGovernor
			d.EndedGrants = []string{"g-x"}
		},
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
	if bytes.Count(data, []byte(`"ended_grants"`)) != 1 {
		t.Fatalf("ended_grants written %d times", bytes.Count(data, []byte(`"ended_grants"`)))
	}
	again := must(t, o)
	defer again.Close()
	if r := again.Decisions(); len(r) != 2 || !slices.Equal(r[0].Decision.EndedGrants, d.EndedGrants) {
		t.Fatalf("reopened %+v", r)
	}
}

func TestACoGovernorIntentCarriesNoRoleOrEnd(t *testing.T) {
	l := must(t, options(t))
	defer l.Close()
	intent := func(role, until string) Decision {
		return Decision{Workspace: "sample-workspace", Decision: IncreaseIntent, Target: "user-g", TargetVersion: 1, RequestedBy: "user-a", Increase: IncreaseCoGovernor, Role: role, Until: until}
	}
	for name, c := range map[string]struct {
		d  Decision
		ok bool
	}{
		"co-governor":             {intent("", ""), true},
		"co-governor with a role": {intent("administrator", ""), false},
		"co-governor with an end": {intent("", NoEnd), false},
	} {
		if _, err := l.CommitBatch([]Decision{c.d}); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
	approved := intent("", "")
	approved.ApprovedBy = "user-b"
	if _, err := l.Commit(approved); err == nil {
		t.Error("a co-governor intent with an approver accepted")
	}
}
