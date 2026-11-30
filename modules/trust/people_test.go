package trust

import (
	"strings"
	"testing"
	"time"
)

func TestPeopleNameEveryProposerAndApprover(t *testing.T) {
	f := setup(t)
	f.connect("w1", "c1", print("a"))
	f.key("w1", "c1", "v1", "one", start, start.Add(time.Hour))
	people, err := f.r.People("w1", "c1")
	if err != nil || strings.Join(people, ",") != strings.Join(sortedIDs(ann.ID, bob.ID), ",") {
		t.Fatalf("%v %v", people, err)
	}
	if _, err := f.r.People("w2", "c1"); err != ErrNotFound {
		t.Errorf("another workspace: %v", err)
	}
	if _, err := f.r.People("w1", ""); err != ErrInvalid {
		t.Error(err)
	}
}

func sortedIDs(ids ...string) []string {
	if ids[0] > ids[1] {
		ids[0], ids[1] = ids[1], ids[0]
	}
	return ids
}
