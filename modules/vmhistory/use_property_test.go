package vmhistory

import (
	"errors"
	"fmt"
	"math/rand"
	"testing"
	"time"
)

const useSeeds = 40

func usableNow(s *scene, id string, n int) (*AttributionView, bool) {
	days, err := s.r.Attributions("ws1", "vc-1", "host", dayText(n), dayText(n))
	if err != nil || len(days) != 1 {
		s.t.Fatalf("%v %+v", err, days)
	}
	return days[0].Record, days[0].Record != nil && days[0].Record.ID == id
}

func stated(s *scene, id string) Attribution {
	views, err := s.r.AttributionRecords("ws1", "vc-1", "host")
	if err != nil {
		s.t.Fatal(err)
	}
	for _, view := range views {
		if view.ID == id {
			return view.Attribution
		}
	}
	s.t.Fatalf("no record %s", id)
	return Attribution{}
}

func checkUse(t *testing.T, seed int, s *scene, id string, n int, given Attribution, reason string) bool {
	t.Helper()
	record, current := usableNow(s, id, n)
	got, err := s.r.UsableRecord("ws1", "vc-1", id, given)
	same := current && contentOf(record.Attribution) == contentOf(given) && record.Attribution.Revision == given.Revision && record.Attribution.UseExpected == given.UseExpected
	switch {
	case same && (err != nil || got.ID != id):
		t.Fatalf("seed %d %s: the current record %s was refused: %v", seed, reason, id, err)
	case !same && err == nil:
		t.Fatalf("seed %d %s: %s was used although the day shows %+v", seed, reason, id, record)
	case !same && !errors.Is(err, ErrStale) && !errors.Is(err, ErrRunning) && !errors.Is(err, ErrUnavailable):
		t.Fatalf("seed %d %s: %v", seed, reason, err)
	}
	return same
}

func TestANonCurrentDayIsNeverUsedAndTheRecheckCatchesAChange(t *testing.T) {
	standings := []Standing{Effective, Effective, Running, Unavailable}
	used, refused, caught := 0, 0, 0
	for seed := range useSeeds {
		random := rand.New(rand.NewSource(int64(seed)))
		s := newScene(t)
		s.chargeOn()
		s.energyHost("host", "8", 3, pulse)
		s.vm("vm-1", "2", "cust-a")
		s.place("p-vm-1", "vm-1", "host", at(-240), at(24*20))
		s.mapKey("map-a", "cust-a", "org-1", october.Add(-10*day), time.Time{})
		s.seal(3, "host", "vm-1")
		recorded := map[string]int{}
		revisions := 0
		for step := range 14 {
			n := random.Intn(3)
			switch random.Intn(5) {
			case 0:
				id := fmt.Sprintf("att-%d", step)
				if _, err := s.r.RecordAttribution("ws1", "vc-1", id, "host", dayText(n), "carol"); err == nil {
					recorded[id] = n
				}
			case 1:
				k := n*288 + random.Intn(288)
				_, _ = s.r.VoidReading("ws1", "vc-1", "host-e", granuleAt(k+1), 1, WithdrawnAtSource)
			case 2:
				s.standings["col-1"] = standings[random.Intn(len(standings))]
			case 3:
				revisions++
				for _, asset := range []string{"host", "vm-1"} {
					id := fmt.Sprintf("%s-r%d", asset, revisions)
					if _, err := s.r.ProposeAggregate("ws1", "vc-1", id, asset, dayText(n), "alice"); err == nil {
						_, _ = s.r.ApproveProposal("ws1", "vc-1", id, "bob", everyone)
					}
				}
			default:
				for id, day := range recorded {
					read, current := usableNow(s, id, day)
					if !current {
						continue
					}
					k := day*288 + random.Intn(288)
					if _, err := s.r.VoidReading("ws1", "vc-1", "host-e", granuleAt(k+1), 1, WithdrawnAtSource); err != nil {
						continue
					}
					if checkUse(t, seed, s, id, day, read.Attribution, "after a change between read and use") {
						t.Fatalf("seed %d: a void inside the day left %s usable", seed, id)
					}
					caught++
					break
				}
			}
			for id, day := range recorded {
				spec := stated(s, id)
				if checkUse(t, seed, s, id, day, spec, "as recorded") {
					used++
				} else {
					refused++
				}
				changed := spec
				changed.Energy = fmt.Sprint(len(spec.Energy))
				if checkUse(t, seed, s, id, day, changed, "with another amount") {
					t.Fatalf("seed %d: a stated amount that differs was used", seed)
				}
			}
		}
		delete(s.standings, "col-1")
		s.replayed(s.journal, s.settings, s.ports())
	}
	if used < 80 || refused < 100 || caught < 10 {
		t.Fatalf("coverage: %d used, %d refused, %d caught", used, refused, caught)
	}
	t.Logf("%d seeds: %d usable checks, %d refused, %d changes caught between read and use", useSeeds, used, refused, caught)
}
