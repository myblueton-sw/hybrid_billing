package server

import (
	"errors"
	"github.com/myblueton-sw/hybrid_billing/modules/onboarding"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"net/http"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/sourcesim"
)

func TestEvictionSurvivesARestartAndForgetsEmptiedBudgets(t *testing.T) {
	dir := t.TempDir() + "/d"
	w := mustStart(t, dir, collectStart, nil).ready()
	for _, id := range []string{"kept", "duplicate"} {
		if got, err := w.run(request(id, connectors.FetchCosts, september)); err != nil || got.State != connectors.Completed {
			t.Fatalf("%s: %+v %v", id, got, err)
		}
	}
	w.adapter(sourcesim.FaultPlan{WithdrawAt: 2})
	if got, _ := w.run(request("lost", connectors.FetchCosts, october)); got.State != connectors.Interrupted {
		t.Fatalf("the interrupted run: %+v", got)
	}
	if err := w.s.connectors.Abandon("w1", "lost", connectors.ByOperator); err != nil {
		t.Fatal(err)
	}
	septemberLine := lineageOf(w.view("kept").Subject)
	octoberLine := lineageOf(w.view("lost").Subject)
	spentSeptember := w.s.collector.spent(septemberLine)
	if w.s.evictCollections() != 0 {
		t.Errorf("an eviction inside the retention")
	}
	w.pass(3651 * collectDay)
	if got := w.s.evictCollections(); got != 2 {
		t.Fatalf("evicted %d", got)
	}
	for _, id := range []string{"duplicate", "lost"} {
		if _, err := w.s.connectors.Collection("w1", id); !errors.Is(err, connectors.ErrNotFound) {
			t.Errorf("%s was not evicted: %v", id, err)
		}
	}
	if w.s.collector.spent(octoberLine) != 0 || w.s.collector.spent(septemberLine) != spentSeptember {
		t.Errorf("budgets after the eviction: october %d september %d", w.s.collector.spent(octoberLine), w.s.collector.spent(septemberLine))
	}
	w.close()
	again := mustStart(t, dir, w.clock(), nil)
	defer again.close()
	if _, err := again.s.connectors.TombstoneOf("w1", "duplicate"); err != nil {
		t.Errorf("the tombstone after a restart: %v", err)
	}
	if _, err := again.s.connectors.Collection("w1", "kept"); err != nil {
		t.Errorf("the effective collection after a restart: %v", err)
	}
	if again.s.collector.spent(octoberLine) != 0 || again.s.collector.spent(septemberLine) != spentSeptember {
		t.Errorf("budgets after a restart: october %d september %d", again.s.collector.spent(octoberLine), again.s.collector.spent(septemberLine))
	}
	again.declare()
	if _, err := again.run(request("duplicate", connectors.FetchCosts, september)); err == nil {
		t.Fatal("a reader past its period still collects")
	}
	if err := again.s.roles.grant("w1", "conn-sim", sourcesim.Provider, onboarding.CollectorReader, "collector:conn-sim"); err != nil {
		t.Fatal(err)
	}
	var refusal connectors.Refusal
	if _, err := again.run(request("duplicate", connectors.FetchCosts, september)); !errors.As(err, &refusal) || refusal.Reason != connectors.ReasonTombstoned {
		t.Errorf("a run reusing a tombstoned id: %v", err)
	}
	if again.s.collectionReferenced("w1", "kept") {
		t.Errorf("a collection without an intake reference is referenced")
	}
}

func TestHoldsKeepCollectionsFromEviction(t *testing.T) {
	c := connectorSetup(t)
	c.bound(t)
	first := c.collect(t, "2026-09")
	second := c.collect(t, "2026-09")
	c.expect(t, "a hold", c.run(c.a, conn(holdKind), collectionTarget+second, nil), http.StatusOK, "")
	c.expect(t, "a release by the person who held it", c.run(c.a, conn(releaseKind), collectionTarget+second, nil), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	c.expect(t, "a release", c.run(c.b, conn(releaseKind), collectionTarget+second, nil), http.StatusOK, "")
	if view, _ := c.s.connectors.Collection(SampleWorkspace, second); view.Held {
		t.Errorf("the release did not release")
	}
	c.expect(t, "a hold again", c.run(c.a, conn(holdKind), collectionTarget+second, nil), http.StatusOK, "")
	*c.now = c.now.Add(3651 * 24 * time.Hour)
	if got := c.s.evictCollections(); got != 0 {
		t.Errorf("a held collection was evicted: %d", got)
	}
	if err := c.s.connectors.ReleaseHold(SampleWorkspace, second, connectors.Actor{ID: SampleAdmin2, Kind: connectors.ActorHuman}); err != nil {
		t.Fatal(err)
	}
	if got := c.s.evictCollections(); got != 1 {
		t.Errorf("a released collection was not evicted: %d", got)
	}
	if _, err := c.s.connectors.Collection(SampleWorkspace, first); err != nil {
		t.Errorf("the effective collection was evicted: %v", err)
	}
}

func TestTheProposalBookKeepsOnlyRecentClosedProposals(t *testing.T) {
	book := newConnectorBook()
	for index := 0; index < connectorsKept+50; index++ {
		p := &connectorProposal{workspace: "w1", kind: bindApproveKind}
		if !book.add(p) {
			t.Fatalf("proposal %d refused", index)
		}
		p.state = connectorApproved
	}
	pending := &connectorProposal{workspace: "w1", kind: bindApproveKind}
	book.add(pending)
	if len(book.records) > connectorsKept || book.records[pending.id] == nil {
		t.Errorf("the book holds %d records", len(book.records))
	}
}
