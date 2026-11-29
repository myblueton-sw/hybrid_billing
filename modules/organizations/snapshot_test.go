package organizations

import (
	"errors"
	"fmt"
	"sync"
	"testing"
)

func TestSnapshotHoldsOneWorkspaceAndItsPartiesOnly(t *testing.T) {
	r := seeded(t, ProfileGroup)
	workspace, parties, err := r.Snapshot("w1")
	if err != nil || workspace.ID != "w1" || workspace.State != Active || len(parties) != 7 {
		t.Fatalf("snapshot %+v %d %v", workspace, len(parties), err)
	}
	if unit := parties["unit-1"]; unit.Kind != InternalUnit || unit.ParentID != "customer-a" || unit.WorkspaceID != "w1" {
		t.Errorf("a unit %+v", unit)
	}
	if _, foreign := parties["foreign"]; foreign {
		t.Error("a party of another workspace is in the snapshot")
	}
	parties["seller"] = Party{ID: "seller", Kind: InternalUnit}
	if again, _, _ := r.Party("w1", "seller"); again.Kind != LegalEntity {
		t.Error("the snapshot shares storage with the registry")
	}
	if _, _, err := r.Snapshot("nowhere"); !errors.Is(err, ErrNotFound) {
		t.Errorf("an unknown workspace %v", err)
	}
	if _, _, err := r.Snapshot("bad id"); !errors.Is(err, ErrInvalid) {
		t.Errorf("an invalid workspace %v", err)
	}
	if _, err := r.PutWorkspace(Workspace{ID: "w2", Profile: ProfileGroup, State: Suspended}, 1); err != nil {
		t.Fatal(err)
	}
	if suspended, parties, err := r.Snapshot("w2"); err != nil || suspended.State != Suspended || len(parties) != 1 {
		t.Errorf("a suspended workspace %+v %v %v", suspended, parties, err)
	}
}

func TestSnapshotIsConsistentWhilePartiesAreAdded(t *testing.T) {
	r := seeded(t, ProfileGroup)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 300; i++ {
			if _, err := r.PutParty(Party{ID: fmt.Sprintf("le-%03d", i), WorkspaceID: "w1", Kind: LegalEntity, State: Active}, 0); err != nil {
				t.Error(err)
				return
			}
		}
	}()
	last := 0
	for i := 0; i < 300; i++ {
		_, parties, err := r.Snapshot("w1")
		if err != nil || len(parties) < last {
			t.Fatalf("snapshot shrank from %d to %d: %v", last, len(parties), err)
		}
		for id, p := range parties {
			if p.ID != id {
				t.Fatalf("snapshot entry %s holds %+v", id, p)
			}
		}
		last = len(parties)
	}
	wg.Wait()
}
