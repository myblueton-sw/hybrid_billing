package intake

import (
	"errors"
	"fmt"
	"math/rand"
	"reflect"
	"sync"
	"testing"
)

func TestStatusAnnouncesEveryPublishRefusal(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.Manifests = 1 })
	h.register(base("empty", "d0", 1))
	if got := h.status(october).WouldRefuse; got != RefuseEmptyFirst {
		t.Errorf("a subject with nothing readable: %s", got)
	}
	if _, err := h.r.Publish(october, 0); !errors.Is(err, ErrRejected) {
		t.Errorf("an empty first manifest: %v", err)
	}
	h.sealRows("a", "d1", 1, []Record{rec("k1", "1", "USD")})
	if got := h.status(october).WouldRefuse; got != RefuseNone {
		t.Errorf("a readable subject: %s", got)
	}
	h.publish(october, 0)
	if got := h.status(october).WouldRefuse; got != RefuseNone {
		t.Errorf("an unchanged subject at its limit: %s", got)
	}
	h.sealRows("b", "d2", 1, []Record{rec("k2", "2", "USD")})
	if got := h.status(october).WouldRefuse; got != RefuseManifestLimit {
		t.Errorf("a changed subject at its limit: %s", got)
	}
	if _, err := h.r.Publish(october, 1); !errors.Is(err, ErrLimit) {
		t.Errorf("a manifest beyond the limit: %v", err)
	}
	h.sealRows("c", "d3", 1, []Record{rec("k2", "3", "USD")})
	if view := h.status(october); view.WouldRefuse != RefuseBlocked || view.Differs != Blocked {
		t.Errorf("a conflicting subject: %+v", view)
	}
	if _, err := h.r.Publish(october, 1); !errors.Is(err, ErrRejected) {
		t.Errorf("a blocked subject: %v", err)
	}
	view := h.status(october)
	view.Blockers[0].Key = "changed"
	if h.status(october).Blockers[0].Key == "changed" {
		t.Errorf("a caller changed the cached picture")
	}
}

func TestPublishRefusesExactlyWhatStatusAnnouncesAndTheCacheIsFresh(t *testing.T) {
	random := rand.New(rand.NewSource(1871))
	reached := map[string]int{}
	for round := 0; round < 160; round++ {
		behind, same := random.Intn(2) == 0, random.Intn(2) == 0
		h := newHarness(t, func(l *Limits) { l.Manifests, l.AllowBehind, l.AllowSameBytes = 2, !behind, !same })
		specs := []Spec{}
		for step := 0; step < 40; step++ {
			switch choice := random.Intn(10); {
			case choice < 4:
				id := fmt.Sprintf("a%d", step)
				document := fmt.Sprintf("d%d", random.Intn(3))
				chunk := []Record{rec(fmt.Sprintf("k%d", random.Intn(4)), fmt.Sprint(1+random.Intn(3)), "USD")}
				s := original(t, id, document, uint64(1+random.Intn(2)), chunk)
				if random.Intn(5) == 0 {
					s = base(id, document, 1)
				}
				if len(specs) > 0 && random.Intn(4) == 0 {
					s.Bytes = specs[random.Intn(len(specs))].Bytes
				}
				if _, _, err := h.r.Register(s); err != nil {
					continue
				}
				specs = append(specs, s)
				if s.Holds == Rows {
					h.r.Stage(october.WorkspaceID, id, 1, chunk)
				}
			case choice < 6 && len(specs) > 0:
				h.r.Seal(october.WorkspaceID, specs[random.Intn(len(specs))].ID)
			case choice < 7 && len(specs) > 0:
				h.r.Abandon(october.WorkspaceID, specs[random.Intn(len(specs))].ID, Superseded)
			case choice < 8 && len(specs) > 0:
				h.r.Retire(october.WorkspaceID, specs[random.Intn(len(specs))].ID, Reissued)
			default:
				view, err := h.r.Status(october)
				if err != nil {
					continue
				}
				_, err = h.r.Publish(october, view.Latest)
				if (err != nil) != (view.WouldRefuse != RefuseNone) {
					t.Fatalf("round %d step %d: publish %v; status announced %s", round, step, err, view.WouldRefuse)
				}
				reached[view.WouldRefuse]++
				for _, blocker := range view.Blockers {
					if blocker.What == DocumentBehind && !behind || blocker.What == SameBytesTwice && !same {
						t.Fatalf("round %d: %s blocked while its policy is off", round, blocker.What)
					}
					reached[blocker.What]++
				}
				if want := (Limits{AllowBehind: !behind, AllowSameBytes: !same}).policy().off(); !reflect.DeepEqual(view.BlockingOff, want) {
					t.Fatalf("round %d: blocking off %v, want %v", round, view.BlockingOff, want)
				}
			}
			ws := h.r.workspaces[october.WorkspaceID]
			if ws == nil || ws.subjects[october] == nil {
				continue
			}
			sub := ws.subjects[october]
			if cached, fresh := sub.current(h.r.profile, h.r.limits.policy()), sub.picture(h.r.profile, h.r.limits.policy()); !reflect.DeepEqual(cached, fresh) {
				t.Fatalf("round %d step %d: the cached picture differs from a fresh one", round, step)
			}
		}
	}
	for _, name := range []string{RefuseNone, RefuseBlocked, RefuseEmptyFirst, RefuseManifestLimit, DocumentBehind, SameBytesTwice} {
		if reached[name] < 5 {
			t.Errorf("%s was reached %d times", name, reached[name])
		}
	}
	t.Logf("%v", reached)
}

func TestTheGlobalCapacityHoldsAcrossWorkspaces(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.TotalRecords, l.TotalArtifacts = 50, 30 })
	var group sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		group.Add(1)
		go func() {
			defer group.Done()
			for index := 0; index < 10; index++ {
				at := october
				at.WorkspaceID = fmt.Sprintf("ws-%d", worker)
				chunk := []Record{rec(fmt.Sprintf("k%d-a", index), "1", "USD"), rec(fmt.Sprintf("k%d-b", index), "1", "USD")}
				s := original(t, fmt.Sprintf("a%d", index), fmt.Sprintf("d%d", index), 1, chunk)
				s.Subject = at
				if _, _, err := h.r.Register(s); err != nil {
					if !errors.Is(err, ErrLimit) {
						t.Errorf("register: %v", err)
					}
					continue
				}
				if _, err := h.r.Stage(at.WorkspaceID, s.ID, 1, chunk); err != nil && !errors.Is(err, ErrLimit) {
					t.Errorf("stage: %v", err)
				}
				if index%3 == 0 {
					h.r.Abandon(at.WorkspaceID, s.ID, Superseded)
				}
			}
		}()
	}
	group.Wait()
	artifacts, records := 0, 0
	for _, ws := range h.r.workspaces {
		artifacts += len(ws.artifacts)
		records += ws.records
	}
	if artifacts > 30 || artifacts != int(h.r.artifacts.Load()) || records > 50 || records != int(h.r.records.Load()) {
		t.Errorf("artifacts %d (counted %d), records %d (counted %d)", artifacts, h.r.artifacts.Load(), records, h.r.records.Load())
	}
	at := october
	at.WorkspaceID = "ws-late"
	late := original(t, "late", "dl", 1, []Record{rec("x", "1", "USD")})
	late.Subject = at
	if _, _, err := h.r.Register(late); !errors.Is(err, ErrLimit) {
		t.Errorf("a registration beyond the global artifacts: %v", err)
	}
	if h.r.artifacts.Load() != int64(artifacts) {
		t.Errorf("a refused registration kept its reservation")
	}
}

func TestReservationsAreReleasedOnEveryNonChange(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.TotalRecords, l.TotalArtifacts = 4, 3 })
	chunk := []Record{rec("k1", "1", "USD"), rec("k2", "1", "USD")}
	s := original(t, "a", "d1", 1, chunk)
	h.register(s)
	h.register(s)
	if h.r.artifacts.Load() != 1 {
		t.Errorf("a repeated registration reserved twice: %d", h.r.artifacts.Load())
	}
	if _, _, err := h.r.Register(func() Spec { c := s; c.Revision = 2; return c }()); !errors.Is(err, ErrConflict) || h.r.artifacts.Load() != 1 {
		t.Errorf("a conflicting registration: %v %d", err, h.r.artifacts.Load())
	}
	h.stage(s, chunk)
	h.stage(s, chunk)
	if h.r.records.Load() != 2 {
		t.Errorf("a repeated chunk reserved twice: %d", h.r.records.Load())
	}
	if _, err := h.r.Stage("ws9", "a", 1, chunk); !errors.Is(err, ErrNotFound) || h.r.records.Load() != 2 {
		t.Errorf("a chunk of an unknown workspace: %v %d", err, h.r.records.Load())
	}
	other := original(t, "b", "d2", 1, chunk, chunk)
	h.register(other)
	h.stage(other, chunk)
	if _, err := h.r.Stage(october.WorkspaceID, "b", 2, []Record{rec("k3", "1", "USD")}); !errors.Is(err, ErrLimit) {
		t.Errorf("a chunk beyond the global records: %v", err)
	}
	if err := h.r.Abandon(october.WorkspaceID, "b", Superseded); err != nil || h.r.records.Load() != 2 {
		t.Errorf("an abandonment did not release its records: %v %d", err, h.r.records.Load())
	}
}
