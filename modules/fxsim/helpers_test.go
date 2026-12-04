package fxsim

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/fx"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

var (
	after  = time.Date(2025, 4, 1, 3, 0, 0, 0, time.UTC)
	before = time.Date(2023, 12, 1, 3, 0, 0, 0, time.UTC)
)

type moment struct {
	mu sync.Mutex
	at time.Time
}

func (m *moment) read() time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.at
}

func (m *moment) set(at time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.at = at
}

func registry(t testing.TB) *fx.Registry {
	t.Helper()
	profile, err := decimal.NewProfile(decimal.ProfileSpec{ID: "fxsim-test", Revision: "1", InputIntegerDigits: 14, InputScale: 8, ResultIntegerDigits: 16, ResultScale: 8, IntermediateDigits: 80})
	if err != nil {
		t.Fatal(err)
	}
	limits := fx.Limits{Keys: 1000, Revisions: 5, Policies: 10, Versions: 2, Needs: 300, Snapshots: 100, Lines: 10, Digits: 200, Page: 10, Calendars: 1, Holidays: 10, Attempts: 5, Workspaces: 1}
	clock := &moment{at: before}
	r, err := fx.NewRegistry(profile, limits, clock.read)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.RecordCalendarRevision("ws", "fxsim", fx.CalendarInput{Revision: 1, From: firstDay, To: lastDay, Weekend: weekend, Holidays: holidays, Evidence: "fxsim-fixture", Author: "clerk"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RecordCalendarApproval("ws", "fxsim", 1, []string{"boss"}, "ok"); err != nil {
		t.Fatal(err)
	}
	for _, p := range []struct {
		id, contract, source, target, construction string
	}{
		{"usd", "con-1", "USD", "KRW", fx.ConstructionDirect},
		{"jpy", "con-1", "JPY", "KRW", fx.ConstructionDirect},
		{"eur", "con-1", "EUR", "KRW", fx.ConstructionCross},
		{"inv", "con-inv", "USD", "KRW", fx.ConstructionInverse},
	} {
		v := fx.VersionInput{Version: 1, Effective: "2024-01-01", Author: "author", Method: fx.MethodDated, RateSource: Source, Series: Series, Construction: p.construction,
			Rule: fx.RulePreviousBusinessDay, MaxDays: 5, Calendar: "fxsim", Spread: "0", Fee: "0", QuoteScale: 6, QuoteMode: "half_even", Tolerance: "0.01",
			Quantum: "1", AmountMode: "half_even", Order: fx.Order}
		if p.construction == fx.ConstructionCross {
			v.Pivot = "USD"
		}
		attrs := fx.PolicyAttributes{Level: fx.LevelContract, Key: p.contract, Purpose: "billing", Source: p.source, Target: p.target}
		if _, err := r.RecordPolicyVersion("ws", p.id, attrs, v); err != nil {
			t.Fatalf("policy %s: %v", p.id, err)
		}
		if _, err := r.RecordPolicyApproval("ws", p.id, 1, fx.Approvals{Approvers: []string{"boss"}, Reference: "ok"}); err != nil {
			t.Fatalf("policy approval %s: %v", p.id, err)
		}
	}
	clock.set(after)
	return r
}

func simulator(t testing.TB, faults ...Fault) *Simulator {
	t.Helper()
	s, err := New(FaultPlan{Faults: faults})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func ask(base, quote, day string) fx.FetchRequest {
	return fx.FetchRequest{Source: Source, Series: Series, Base: base, Quote: quote, Date: day}
}

func fetchAndRecord(t testing.TB, r *fx.Registry, s *Simulator, request fx.FetchRequest, attempt int) fx.FetchAttemptView {
	t.Helper()
	out := r.Fetch(context.Background(), s, request)
	out.Attempt, out.Provider, out.Actor = attempt, "fxsim", "fx-fetch"
	view, err := r.RecordFetchOutcome("ws", out)
	if err != nil {
		t.Fatalf("record %+v: %v", out, err)
	}
	return view
}

func entry(t testing.TB, r *fx.Registry, id, contract, source, target, day string) fx.Entry {
	t.Helper()
	snap, err := r.Prepare("ws", id, "preparer", []fx.Need{{ID: "n", Purpose: "billing", Source: source, Target: target, Customer: "cust-1", Contract: contract, Date: day}})
	if err != nil {
		t.Fatalf("prepare %s: %v", id, err)
	}
	return snap.Entries[0]
}

func held(e fx.Entry) string {
	if e.Kind == fx.EntryRate {
		return "rate " + e.Observations[0].Value
	}
	return "held " + e.Reason
}
