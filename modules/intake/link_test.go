package intake

import (
	"errors"
	"fmt"
	"sync"
	"testing"
)

func linkedSpec(t testing.TB, id, document, collection string, chunk []Record) Spec {
	s := original(t, id, document, 1, chunk)
	s.Collection = collection
	return s
}

func TestRegistrationChecksTheCollection(t *testing.T) {
	h := newHarness(t, nil)
	chunk := []Record{rec("k1", "1", "USD")}
	h.links.set("col-missing", Link{})
	h.links.set("col-other", Link{Found: true})
	for name, test := range map[string]struct {
		spec Spec
		want error
	}{
		"missing":    {linkedSpec(t, "a1", "d1", "col-missing", chunk), ErrNotFound},
		"mismatched": {linkedSpec(t, "a2", "d2", "col-other", chunk), ErrRejected},
		"pushed bare": {func() Spec {
			s := original(t, "a3", "d3", 1, chunk)
			s.Uploader = Actor{ID: "conn-1", Kind: Connection}
			return s
		}(), ErrInvalid},
	} {
		if _, _, err := h.r.Register(test.spec); err != test.want {
			t.Errorf("%s: %v", name, err)
		}
	}
	h.links.set("col-stale", Link{Found: true, Matches: true, Effective: true, Stale: true})
	s := linkedSpec(t, "a4", "d4", "col-stale", chunk)
	h.register(s)
	view := h.view("a4")
	if view.Link == nil || *view.Link != (LinkState{Collection: "col-stale", Effective: true, Stale: true, At: start}) {
		t.Fatalf("%+v", view.Link)
	}
	view.Link.Collection = "changed"
	if h.view("a4").Link.Collection != "col-stale" {
		t.Error("a caller changed the link")
	}
	h.links.set("col-stale", Link{})
	if state, _, err := h.r.Register(s); err != nil || state != Staging {
		t.Errorf("a repeated registration after the collection went away: %v %v", state, err)
	}
	h.links.mu.Lock()
	h.links.fail = true
	h.links.mu.Unlock()
	if _, _, err := h.r.Register(linkedSpec(t, "a5", "d5", "col-5", chunk)); err != ErrRejected {
		t.Errorf("an unavailable linker: %v", err)
	}
	clock := &testClock{at: start}
	bare, err := NewRegistry(testLimits(), testProfile(t), clock.read)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := bare.Register(linkedSpec(t, "a6", "d6", "col-6", chunk)); err != ErrRejected {
		t.Errorf("no linker: %v", err)
	}
	if err := bare.UseLinker(nil); err != ErrInvalid {
		t.Error(err)
	}
	if err := bare.UseLinker(h.links); err != nil {
		t.Fatal(err)
	}
	if err := bare.UseLinker(h.links); err != ErrConflict {
		t.Error(err)
	}
	var missing *Registry
	if err := missing.UseLinker(h.links); err != ErrInvalid {
		t.Error(err)
	}
}

func TestStatusAndPublishRecheckTheLink(t *testing.T) {
	h := newHarness(t, nil)
	chunk := []Record{rec("k1", "1", "USD")}
	s := linkedSpec(t, "a1", "d1", "col-1", chunk)
	h.seal(s, chunk)
	h.sealRows("plain", "d2", 1, []Record{rec("k2", "2", "USD")})
	cases := []struct {
		name   string
		answer Link
		want   string
	}{
		{"retired after linking", Link{Found: true, Matches: true}, NotEffective},
		{"gone", Link{}, NotEffective},
		{"no longer matching", Link{Found: true, Effective: true, Countable: true}, NotEffective},
		{"synthetic", Link{Found: true, Matches: true, Effective: true}, NotCountable},
		{"stale", Link{Found: true, Matches: true, Effective: true, Stale: true}, NotCountable},
	}
	for _, c := range cases {
		h.links.set("col-1", c.answer)
		view := h.status(october)
		want := Blocker{What: c.want, Document: "d1", Collection: "col-1"}
		if view.Differs != Blocked || view.WouldRefuse != RefuseBlocked || view.BlockerTotal != 1 || view.Blockers[0] != want {
			t.Errorf("%s status: %+v", c.name, view)
		}
		out, err := h.r.Publish(october, 0)
		if err != ErrRejected || out.BlockerTotal != 1 || out.Blockers[0] != want {
			t.Errorf("%s publish: %+v %v", c.name, out, err)
		}
	}
	h.links.set("col-1", Link{Found: true, Matches: true, Effective: true, Countable: true, Stale: true})
	h.register(linkedSpec(t, "pending", "d3", "col-gone", []Record{rec("k3", "3", "USD")}))
	h.links.set("col-gone", Link{})
	if view := h.status(october); view.Differs == Blocked {
		t.Errorf("an unsealed linked artifact blocked the subject: %+v", view)
	}
	h.publish(october, 0)
	if records := h.all(october, 1); len(records) != 2 {
		t.Errorf("%+v", records)
	}
	h.fresh(october)
}

func TestTheLinkIsResolvedWithoutHoldingTheWorkspace(t *testing.T) {
	h := newHarness(t, nil)
	chunk := []Record{rec("k1", "1", "USD")}
	h.seal(linkedSpec(t, "a1", "d1", "col-1", chunk), chunk)
	count := 0
	h.links.mu.Lock()
	h.links.during = func(at Subject, collection string) {
		if _, err := h.r.Artifact("ws1", "a1"); err != nil {
			t.Errorf("a read inside the linker: %v", err)
		}
		if count < 2 {
			count++
			h.r.Register(base(fmt.Sprintf("late%d", count), fmt.Sprintf("dl%d", count), 1))
		}
	}
	h.links.mu.Unlock()
	if view := h.status(october); view.Staging != 2 || view.Differs == Blocked {
		t.Errorf("a status that raced two registrations: %+v", view)
	}
	h.links.mu.Lock()
	h.links.during = func(Subject, string) {
		count++
		h.r.Register(base(fmt.Sprintf("busy%d", count), fmt.Sprintf("db%d", count), 1))
	}
	h.links.mu.Unlock()
	if _, err := h.r.Status(october); err != ErrConflict {
		t.Errorf("a subject that never settles: %v", err)
	}
	if _, err := h.r.Publish(october, 0); err != ErrConflict {
		t.Errorf("a publication that never settles: %v", err)
	}
}

func TestLinkedPublicationsRaceSafely(t *testing.T) {
	h := newHarness(t, nil)
	var group sync.WaitGroup
	for worker := 0; worker < 4; worker++ {
		group.Add(1)
		go func() {
			defer group.Done()
			at := october
			at.WorkspaceID = fmt.Sprintf("ws-%d", worker%2)
			for index := 0; index < 20; index++ {
				chunk := []Record{rec(fmt.Sprintf("k%d-%d", worker, index), "1", "USD")}
				s := linkedSpec(t, fmt.Sprintf("a%d-%d", worker, index), fmt.Sprintf("d%d-%d", worker, index), fmt.Sprintf("col-%d", index%3), chunk)
				s.Subject = at
				if _, _, err := h.r.Register(s); err != nil {
					t.Errorf("register: %v", err)
					return
				}
				h.r.Stage(at.WorkspaceID, s.ID, 1, chunk)
				h.r.Seal(at.WorkspaceID, s.ID)
				h.links.set(fmt.Sprintf("col-%d", index%3), Link{Found: true, Matches: true, Effective: index%2 == 0, Countable: true})
				if view, err := h.r.Status(at); err != nil && !errors.Is(err, ErrConflict) {
					t.Errorf("status: %+v %v", view, err)
				}
				if latest, err := h.r.Status(at); err == nil {
					h.r.Publish(at, latest.Latest)
				}
			}
		}()
	}
	group.Wait()
}
