package sourceenvelope

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"
)

func refusal(t *testing.T, err error, reason string) {
	t.Helper()
	var r Refusal
	if !errors.As(err, &r) || r.Reason != reason || !errors.Is(err, ErrRejected) {
		t.Fatalf("want %s, got %v", reason, err)
	}
}

func blocked(t *testing.T, err error, rules ...string) {
	t.Helper()
	var b Blocked
	if !errors.As(err, &b) || !slices.Equal(b.Rules, rules) || !errors.Is(err, ErrBlocked) {
		t.Fatalf("want blocked %v, got %v", rules, err)
	}
}

func submit(t *testing.T, s *Store, c Connection, e Envelope) Reception {
	t.Helper()
	r, err := s.Submit(c, e)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func correction(id, of, revision string) Envelope {
	e := meterEnvelope(id)
	e.SupersedesID, e.CorrectionReason, e.SourceRevision, e.Quantity = of, "late_meter", revision, "2"
	return e
}

func TestNewStoreRefusesBadConfiguration(t *testing.T) {
	p := testProfile(t)
	now := func() time.Time { return time.Time{} }
	if _, err := NewStore(Config{Now: now}, wide()); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if _, err := NewStore(Config{Profile: p}, wide()); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	for _, l := range []Limits{{0, 1, 1, 1}, {1, 0, 1, 1}, {1, 1, 0, 1}, {1, 1, 1, 0}, {maxWorkspaces + 1, 1, 1, 1}, {1, maxSources + 1, 1, 1}, {1, 1, maxEnvelopes + 1, 1}, {1, 1, 1, maxCorrections + 1}} {
		if _, err := NewStore(Config{Profile: p, Now: now}, l); !errors.Is(err, ErrLimit) {
			t.Fatalf("%+v: %v", l, err)
		}
	}
}

func TestSubmitStoresAndMarksApplicationBlocked(t *testing.T) {
	s := testStore(t, wide())
	c := conn("ws-a", "urn:src:a")
	r := submit(t, s, c, costEnvelope("e1"))
	if r.Decision != DecisionStored || !r.View.Current || r.View.Revision != 1 || r.View.Connection != c.ID || r.View.Envelope.Amount != "12.34" {
		t.Fatalf("%+v", r)
	}
	if r.View.Application != ApplicationBlocked || !slices.Equal(r.View.Blocked, []string{RuleDataGrace, RuleCalculationLock, RuleIssuanceLock, RuleLateData}) {
		t.Fatalf("%+v", r.View)
	}
	got, err := s.Get(c, "usage", "e1")
	if err != nil || got.Digest != r.View.Digest {
		t.Fatal(got, err)
	}
	got.Blocked[0] = "changed"
	again, _ := s.Get(c, "usage", "e1")
	if again.Blocked[0] != RuleDataGrace {
		t.Fatal("view shares rule storage")
	}
}

func TestDuplicatesAreIdempotentAndConflictsRefused(t *testing.T) {
	s := testStore(t, wide())
	c := conn("ws-a", "urn:src:a")
	first := submit(t, s, c, meterEnvelope("e1"))
	same := meterEnvelope("e1")
	same.Quantity, same.EventTime = "1.5", "2026-10-31T16:00:00Z"
	other := c
	other.ID = "conn-other"
	dup := submit(t, s, other, same)
	if dup.Decision != DecisionDuplicate || dup.View.Digest != first.View.Digest || dup.View.Connection != c.ID {
		t.Fatalf("%+v", dup)
	}
	changed := meterEnvelope("e1")
	changed.Quantity = "3"
	if _, err := s.Submit(c, changed); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	corr := submit(t, s, c, correction("e2", "e1", "2"))
	if again := submit(t, s, c, correction("e2", "e1", "2")); again.Decision != DecisionDuplicate || again.View.Digest != corr.View.Digest {
		t.Fatalf("%+v", again)
	}
}

func TestReorderedArrivalGivesSameState(t *testing.T) {
	envs := []Envelope{meterEnvelope("e1"), meterEnvelope("e2"), meterEnvelope("e3")}
	envs[1].SourceRevision, envs[2].SourceRevision = "5", "3"
	c := conn("ws-a", "urn:src:a")
	digests := func(order []int) map[string][32]byte {
		s := testStore(t, wide())
		for _, i := range order {
			submit(t, s, c, envs[i])
		}
		out := map[string][32]byte{}
		for _, e := range envs {
			v, err := s.Get(c, "usage", e.SourceEventID)
			if err != nil {
				t.Fatal(err)
			}
			out[e.SourceEventID] = v.Digest
		}
		return out
	}
	want := digests([]int{0, 1, 2})
	for _, order := range [][]int{{2, 1, 0}, {1, 0, 2}, {2, 0, 1}} {
		if got := digests(order); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("%v: %v", order, got)
		}
	}
	s := testStore(t, wide())
	refusal(t, func() error { _, err := s.Submit(c, correction("e2", "e1", "2")); return err }(), ReasonUnknownPredecessor)
	submit(t, s, c, meterEnvelope("e1"))
	if r := submit(t, s, c, correction("e2", "e1", "2")); r.Decision != DecisionStored {
		t.Fatalf("%+v", r)
	}
}

func TestCorrectionRevisions(t *testing.T) {
	s := testStore(t, wide())
	c := conn("ws-a", "urn:src:a")
	submit(t, s, c, meterEnvelope("e1"))
	submit(t, s, c, correction("e2", "e1", "2"))
	submit(t, s, c, correction("e3", "e2", "3"))
	chain, err := s.Revisions(c, "usage", "e2")
	if err != nil || len(chain) != 3 {
		t.Fatal(chain, err)
	}
	for i, id := range []string{"e1", "e2", "e3"} {
		if chain[i].Envelope.SourceEventID != id || chain[i].Current != (i == 2) {
			t.Fatalf("%d: %+v", i, chain[i])
		}
	}
	if chain[0].SupersededBy != "e2" || chain[1].SupersededBy != "e3" || chain[2].SupersededBy != "" {
		t.Fatalf("%+v", chain)
	}
	refusal(t, func() error { _, err := s.Submit(c, correction("e4", "e1", "4")); return err }(), ReasonAlreadySuperseded)
	refusal(t, func() error { _, err := s.Submit(c, correction("e4", "e4", "4")); return err }(), ReasonSelfCorrection)
	refusal(t, func() error { _, err := s.Submit(c, correction("e4", "missing", "4")); return err }(), ReasonUnknownPredecessor)
	refusal(t, func() error { _, err := s.Submit(c, correction("e4", "e3", "3")); return err }(), ReasonRevisionNotNewer)
	for _, edit := range []func(*Envelope){
		func(e *Envelope) { e.ResourceID = "vm-2" },
		func(e *Envelope) { e.MeterID = "mem-hours" },
		func(e *Envelope) { e.Class, e.RequestID, e.AttemptID, e.WorkloadID = ClassRequest, "r", "a", "w" },
	} {
		e := correction("e4", "e3", "4")
		edit(&e)
		refusal(t, func() error { _, err := s.Submit(c, e); return err }(), ReasonIdentityChanged)
	}
	scoped := c
	scoped.Scopes = []string{"usage", "other"}
	e := correction("e4", "e3", "4")
	e.Scope = "other"
	refusal(t, func() error { _, err := s.Submit(scoped, e); return err }(), ReasonUnknownPredecessor)
	other := conn("ws-a", "urn:src:b")
	foreign := correction("e4", "e3", "4")
	foreign.SourceID = "urn:src:b"
	refusal(t, func() error { _, err := s.Submit(other, foreign); return err }(), ReasonUnknownPredecessor)
	if latest, _ := s.Get(c, "usage", "e3"); !latest.Current {
		t.Fatal("refused corrections changed the chain")
	}
}

func TestCorrectionStoreIsBounded(t *testing.T) {
	s := testStore(t, Limits{Workspaces: 1, Sources: 1, Envelopes: 10, Corrections: 1})
	c := conn("ws-a", "urn:src:a")
	submit(t, s, c, meterEnvelope("e1"))
	submit(t, s, c, correction("e2", "e1", "2"))
	if _, err := s.Submit(c, correction("e3", "e2", "3")); !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}
	submit(t, s, c, meterEnvelope("e4"))
}

func TestCrossTenantRefusal(t *testing.T) {
	s := testStore(t, wide())
	a := conn("ws-a", "urn:src:a")
	submit(t, s, a, meterEnvelope("e1"))
	b := conn("ws-b", "urn:src:a")
	refusal(t, func() error { _, err := s.Submit(b, meterEnvelope("e2")); return err }(), ReasonTenantMismatch)
	if _, err := s.Get(b, "usage", "e1"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := s.Revisions(b, "usage", "e1"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if err := s.Apply(b, "usage", "e1"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	other := conn("ws-a", "urn:src:b")
	refusal(t, func() error { _, err := s.Submit(other, meterEnvelope("e2")); return err }(), ReasonSourceMismatch)
	if _, err := s.Get(other, "usage", "e1"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	narrow := a
	narrow.Scopes = []string{"billing"}
	refusal(t, func() error { _, err := s.Submit(narrow, meterEnvelope("e2")); return err }(), ReasonScopeMismatch)
	if _, err := s.Get(narrow, "usage", "e1"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	e := meterEnvelope("e2")
	e.Workspace = "ws-b"
	refusal(t, func() error { _, err := s.Submit(a, e); return err }(), ReasonTenantMismatch)
	same := meterEnvelope("e1")
	same.Workspace, same.Quantity = "ws-b", "9"
	if r := submit(t, s, Connection{ID: "conn-b", Workspace: "ws-b", Source: "urn:src:a", Scopes: []string{"usage"}}, same); r.Decision != DecisionStored {
		t.Fatalf("%+v", r)
	}
	if v, _ := s.Get(a, "usage", "e1"); v.Envelope.Quantity != "1.5" {
		t.Fatal("tenants share envelopes")
	}
}

func TestConnectionIsValidated(t *testing.T) {
	s := testStore(t, wide())
	bad := []Connection{{}, {ID: "c", Workspace: "ws-a", Source: "urn:src:a"}, {ID: "c", Workspace: "ws-a", Source: "urn:src:a", Scopes: []string{"a b"}}, {ID: "c", Workspace: "", Source: "urn:src:a", Scopes: []string{"usage"}}, {ID: "c", Workspace: "ws-a", Source: "", Scopes: []string{"usage"}}, {ID: "c", Workspace: "ws-a", Source: "urn:src:a", Scopes: make([]string, maxScopes+1)}}
	for _, c := range bad {
		var fe FieldError
		if _, err := s.Submit(c, meterEnvelope("e1")); !errors.As(err, &fe) || fe.Field != "connection" {
			t.Fatalf("%+v: %v", c, err)
		}
		if _, err := s.Get(c, "usage", "e1"); !errors.As(err, &fe) {
			t.Fatal(err)
		}
	}
	if _, err := s.Get(conn("ws-a", "urn:src:a"), "usage", "a b"); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	e := meterEnvelope("e1")
	e.Quantity = ""
	if _, err := s.Submit(conn("ws-a", "urn:src:a"), e); err == nil || err.Error() != ErrInvalid.Error()+": quantity" {
		t.Fatal(err)
	}
	if got := (Refusal{Reason: ReasonTenantMismatch}).Error(); got != ErrRejected.Error()+": tenant_mismatch" {
		t.Fatal(got)
	}
	if got := (Blocked{Rules: []string{RuleDataGrace, RuleIssuanceLock}}).Error(); got != ErrBlocked.Error()+": data_grace_period,issuance_lock" {
		t.Fatal(got)
	}
}

func TestBlockedRules(t *testing.T) {
	s := testStore(t, wide())
	c := conn("ws-a", "urn:src:a")
	submit(t, s, c, meterEnvelope("e1"))
	blocked(t, s.Apply(c, "usage", "e1"), RuleDataGrace, RuleCalculationLock, RuleIssuanceLock, RuleLateData)
	if err := s.Apply(c, "usage", "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	unit := meterEnvelope("e2")
	unit.Unit = "min"
	_, err := s.Submit(c, unit)
	blocked(t, err, RuleUnitConversion)
	corr := correction("e3", "e1", "2")
	corr.Unit = "min"
	_, err = s.Submit(c, corr)
	blocked(t, err, RuleUnitConversion)
	kind := meterEnvelope("e4")
	kind.MeasurementKind = KindCumulative
	refusal(t, func() error { _, err := s.Submit(c, kind); return err }(), ReasonMeasurementMismatch)
	if _, err := s.Get(c, "usage", "e2"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	other := meterEnvelope("e5")
	other.MeterID, other.Unit = "mem-hours", "GiB-h"
	submit(t, s, c, other)
}

func TestCapacityLimits(t *testing.T) {
	s := testStore(t, Limits{Workspaces: 1, Sources: 1, Envelopes: 1, Corrections: 1})
	c := conn("ws-a", "urn:src:a")
	submit(t, s, c, meterEnvelope("e1"))
	if _, err := s.Submit(c, meterEnvelope("e2")); !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}
	e := meterEnvelope("e1")
	e.SourceID = "urn:src:b"
	if _, err := s.Submit(conn("ws-a", "urn:src:b"), e); !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}
	e = meterEnvelope("e1")
	e.Workspace = "ws-b"
	if _, err := s.Submit(conn("ws-b", "urn:src:a"), e); !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}
	if r := submit(t, s, c, meterEnvelope("e1")); r.Decision != DecisionDuplicate {
		t.Fatalf("%+v", r)
	}
}

func TestConcurrentSubmissionsUnderRace(t *testing.T) {
	s := testStore(t, Limits{Workspaces: 4, Sources: 4, Envelopes: 1000, Corrections: 1000})
	var wg sync.WaitGroup
	for _, ws := range []string{"ws-a", "ws-b"} {
		c := conn(ws, "urn:src:a")
		for w := 0; w < 4; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := 0; i < 50; i++ {
					e := meterEnvelope(fmt.Sprintf("e%d", i))
					e.Workspace = ws
					if _, err := s.Submit(c, e); err != nil {
						t.Error(err)
						return
					}
					if _, err := s.Get(c, "usage", e.SourceEventID); err != nil {
						t.Error(err)
						return
					}
				}
			}()
		}
	}
	wg.Wait()
	for _, ws := range []string{"ws-a", "ws-b"} {
		for i := 0; i < 50; i++ {
			v, err := s.Get(conn(ws, "urn:src:a"), "usage", fmt.Sprintf("e%d", i))
			if err != nil || v.Envelope.Workspace != ws {
				t.Fatal(v, err)
			}
		}
	}
}

func TestScopesDoNotRevealEachOther(t *testing.T) {
	s := testStore(t, wide())
	x := Connection{ID: "conn-x", Workspace: "ws-a", Source: "urn:src:a", Scopes: []string{"x"}}
	y := Connection{ID: "conn-y", Workspace: "ws-a", Source: "urn:src:a", Scopes: []string{"y"}}
	ex := meterEnvelope("e1")
	ex.Scope = "x"
	submit(t, s, x, ex)
	ey := meterEnvelope("e1")
	ey.Scope, ey.Quantity = "y", "7"
	if r := submit(t, s, y, ey); r.Decision != DecisionStored || r.View.Envelope.Scope != "y" {
		t.Fatalf("%+v", r)
	}
	ex2 := meterEnvelope("e2")
	ex2.Scope = "x"
	submit(t, s, x, ex2)
	cy := correction("e3", "e2", "2")
	cy.Scope, cy.ResourceID = "y", "vm-9"
	refusal(t, func() error { _, err := s.Submit(y, cy); return err }(), ReasonUnknownPredecessor)
	for _, call := range []func() error{
		func() error { _, err := s.Get(y, "x", "e2"); return err },
		func() error { _, err := s.Get(y, "y", "e2"); return err },
		func() error { _, err := s.Revisions(y, "x", "e2"); return err },
		func() error { return s.Apply(y, "x", "e2") },
	} {
		if err := call(); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	}
	if v, _ := s.Get(x, "x", "e1"); v.Envelope.Quantity != "1.5" {
		t.Fatal("scope y changed scope x")
	}
	if _, err := s.Get(x, "a b", "e1"); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
}

func TestMetersAreKeyedByScope(t *testing.T) {
	s := testStore(t, wide())
	both := Connection{ID: "conn", Workspace: "ws-a", Source: "urn:src:a", Scopes: []string{"x", "y"}}
	ex := meterEnvelope("e1")
	ex.Scope = "x"
	submit(t, s, both, ex)
	ey := meterEnvelope("e2")
	ey.Scope, ey.Unit, ey.MeasurementKind = "y", "min", KindCumulative
	submit(t, s, both, ey)
	again := meterEnvelope("e3")
	again.Scope, again.Unit = "x", "min"
	_, err := s.Submit(both, again)
	blocked(t, err, RuleUnitConversion)
	kind := meterEnvelope("e4")
	kind.Scope, kind.Unit = "y", "min"
	refusal(t, func() error { _, err := s.Submit(both, kind); return err }(), ReasonMeasurementMismatch)
}
