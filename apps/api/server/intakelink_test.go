package server

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
)

func linkedIntakeSpec(at intake.Subject, id, collection string) intake.Spec {
	return intake.Spec{ID: id, Subject: at, Document: "doc-" + id, Kind: intake.EventKeys, Revision: 1, Bytes: fmt.Sprintf("%064x", len(id)), Role: intake.Original, Holds: intake.Empty,
		Size: 10, Expanded: 10, Location: "store-" + id, Collection: collection, Scan: intake.Passed, Syntax: intake.Passed, Bodies: intake.Passed,
		Sender: "Provider", Recipient: "Customer", OriginalNumber: "No-" + id, StatedTotals: map[string]string{"USD": "0"}, Uploader: intake.Actor{ID: "uploader-1", Kind: intake.Human}}
}

func TestTheIntakeLinkFollowsTheEffectiveCollection(t *testing.T) {
	w := newCollectWorld(t, nil).ready()
	if got, err := w.run(request("costs", connectors.FetchCosts, september)); err != nil || got.State != connectors.Completed {
		t.Fatalf("%+v %v", got, err)
	}
	view := w.view("costs")
	linker := intakeLinker{registry: w.s.connectors}
	at := intake.Subject{WorkspaceID: "w1", Provider: view.Subject.Provider, Scope: view.Subject.ScopeID, Period: "2026-09"}
	if got, err := linker.Link(at, "costs"); err != nil || got != (intake.Link{Found: true, Matches: true, Effective: true}) {
		t.Fatalf("a synthetic effective collection: %+v %v", got, err)
	}
	for name, change := range map[string]func(*intake.Subject){
		"another workspace": func(s *intake.Subject) { s.WorkspaceID = "w2" },
	} {
		other := at
		change(&other)
		if got, err := linker.Link(other, "costs"); err != nil || got.Found {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
	for name, change := range map[string]func(*intake.Subject){
		"period": func(s *intake.Subject) { s.Period = "2026-10" }, "period form": func(s *intake.Subject) { s.Period = "2026-9" },
		"scope": func(s *intake.Subject) { s.Scope = "other-scope" }, "provider": func(s *intake.Subject) { s.Provider = "other-provider" },
	} {
		other := at
		change(&other)
		if got, err := linker.Link(other, "costs"); err != nil || !got.Found || got.Matches || got.Effective {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
	if got, err := linker.Link(at, "missing"); err != nil || got.Found {
		t.Errorf("a missing collection: %+v %v", got, err)
	}
	if got, err := w.run(request("costs-again", connectors.FetchCosts, september)); err != nil || got.State != connectors.Completed {
		t.Fatalf("%+v %v", got, err)
	}
	if got, err := linker.Link(at, "costs-again"); err != nil || !got.Found || !got.Matches || got.Effective || got.Countable {
		t.Errorf("a completed collection that is not effective: %+v %v", got, err)
	}
	shifted := view
	shifted.Subject.PeriodStart = september.AddDate(0, 0, 14)
	if linkMatches(shifted, at) {
		t.Error("a collection starting mid-month matched the month")
	}
	shifted.Subject.PeriodStart, shifted.Subject.PeriodEnd = september, september.AddDate(0, 2, 0)
	if linkMatches(shifted, at) {
		t.Error("a two-month collection matched the month")
	}

	inputs := w.s.chargeProducer.intake
	if err := inputs.UseLinker(linker); !errors.Is(err, intake.ErrConflict) {
		t.Errorf("the server did not install its linker: %v", err)
	}
	spec := linkedIntakeSpec(at, "linked", "costs")
	if _, _, err := inputs.Register(spec); err != nil {
		t.Fatal(err)
	}
	if held, err := inputs.Artifact("w1", "linked"); err != nil || held.Link == nil || !held.Link.Effective || held.Link.Countable {
		t.Errorf("the recorded link %+v %v", held.Link, err)
	}
	if _, _, err := inputs.Register(linkedIntakeSpec(intake.Subject{WorkspaceID: "w2", Provider: at.Provider, Scope: at.Scope, Period: at.Period}, "foreign", "costs")); !errors.Is(err, intake.ErrNotFound) {
		t.Errorf("a collection of another workspace: %v", err)
	}
	if _, _, err := inputs.Register(linkedIntakeSpec(intake.Subject{WorkspaceID: "w1", Provider: at.Provider, Scope: at.Scope, Period: "2026-10"}, "late", "costs")); !errors.Is(err, intake.ErrRejected) {
		t.Errorf("a collection of another period: %v", err)
	}

	if err := w.s.connectors.SourceChanged("w1", "costs", 2); err != nil {
		t.Fatal(err)
	}
	if got, err := linker.Link(at, "costs"); err != nil || !got.Effective || !got.Stale || got.Countable {
		t.Errorf("a stale collection: %+v %v", got, err)
	}
	if err := w.s.connectors.Retire("w1", "costs", connectors.RetireByOperator); err != nil {
		t.Fatal(err)
	}
	if got, err := linker.Link(at, "costs"); err != nil || !got.Found || got.Matches || got.Effective {
		t.Errorf("a retired collection: %+v %v", got, err)
	}
	if held, _ := inputs.Artifact("w1", "linked"); held.Link == nil || !held.Link.Effective {
		t.Errorf("retiring the collection rewrote the recorded link: %+v", held.Link)
	}
}

func TestIntakeLinksAndConnectorEvictionDoNotDeadlock(t *testing.T) {
	w := newCollectWorld(t, nil).ready()
	if got, err := w.run(request("costs", connectors.FetchCosts, september)); err != nil || got.State != connectors.Completed {
		t.Fatalf("%+v %v", got, err)
	}
	view := w.view("costs")
	at := intake.Subject{WorkspaceID: "w1", Provider: view.Subject.Provider, Scope: view.Subject.ScopeID, Period: "2026-09"}
	inputs := w.s.chargeProducer.intake
	var group sync.WaitGroup
	done := make(chan struct{})
	go func() {
		defer close(done)
		for index := 0; index < 50; index++ {
			w.s.evictCollections()
		}
	}()
	for worker := 0; worker < 4; worker++ {
		group.Add(1)
		go func() {
			defer group.Done()
			for index := 0; index < 25; index++ {
				if _, _, err := inputs.Register(linkedIntakeSpec(at, fmt.Sprintf("a%d-%d", worker, index), "costs")); err != nil {
					t.Errorf("register: %v", err)
					return
				}
				inputs.Status(at)
				inputs.References("w1", "costs")
			}
		}()
	}
	finished := make(chan struct{})
	go func() {
		group.Wait()
		<-done
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(2 * time.Minute):
		t.Fatal("intake links and connector eviction deadlocked")
	}
}
