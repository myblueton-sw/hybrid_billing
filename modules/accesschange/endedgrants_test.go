package accesschange

import (
	"slices"
	"testing"
)

func TestEndedGrantsReachTheLedgerAndTheView(t *testing.T) {
	w := setup(t)
	ledger := &fakeLedger{}
	e := Effects{
		Deny: func() (Denied, error) {
			return Denied{Generation: 3, EndedGrants: []string{"bundle-1-a-u", "bundle-1-b-u"}}, nil
		},
		Ledger:  ledger,
		Cleanup: func(Denied) []Item { return nil },
	}
	v, err := w.r.Revoke(target("bundle-1-b-console"), e)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"bundle-1-a-u", "bundle-1-b-u"}
	if !slices.Equal(v.EndedGrants, want) || !slices.Equal(ledger.entries[0].EndedGrants, want) {
		t.Fatalf("view %v entry %v", v.EndedGrants, ledger.entries[0].EndedGrants)
	}
	listed := w.r.Revocations("w1")
	listed[0].EndedGrants[0] = "changed"
	if w.r.Revocations("w1")[0].EndedGrants[0] != "bundle-1-a-u" {
		t.Error("views alias the registry")
	}
}
