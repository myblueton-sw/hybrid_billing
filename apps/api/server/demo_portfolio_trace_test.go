package server

import (
	"testing"
	"time"
)

func TestCostTraceMeasurement(t *testing.T) {
	fact := func(q, c int64) portfolioFact {
		return portfolioFact{portfolioUsage: portfolioUsage{ServiceName: "GPU", SkuId: "H100", ConsumedUnit: "hours", ConsumedQuantity: q, BilledCost: c}}
	}
	for _, tc := range []struct{ q, c, n, want int64 }{{2, 3, 3, 2}, {2, 3, 1, -2}, {2, -3, 1, 2}, {32000000000, 9000000000, 48000000000, 4500000000}} {
		if measuredEffect(fact(tc.q, tc.c), fact(tc.n, 1)) != tc.want {
			t.Fatal(tc)
		}
	}
	s := sampleReceipt{Owner: "T01", Cost: [4]int64{300, 550}}
	s.Facts[0] = []portfolioFact{fact(2, 300)}
	s.Facts[1] = []portfolioFact{fact(3, 550)}
	v := costTrace{}
	v.record(&s, 1, true, true, "T01", "T01", appliedPolicy{Percent: 25}, appliedPolicy{Percent: 15}, false, true)
	if v.Usage != 150 || v.Other != 100 || v.RateEffect != 55 || v.Share != 138 || v.Allocation != 0 {
		t.Fatal(v)
	}
	for _, old := range [][]portfolioFact{{fact(2, 150), fact(2, 150)}, {fact(0, 300)}, nil} {
		v = costTrace{}
		s.Facts[0] = old
		v.record(&s, 1, true, true, "T01", "T01", appliedPolicy{Percent: 25}, appliedPolicy{Percent: 15}, false, true)
		if v.Usage != 0 || v.Other != 250 || v.Accounts[0].Facts[0].UsageEffect != nil {
			t.Fatal("unmeasured", v)
		}
	}
}

func TestCostTraceScope(t *testing.T) {
	sim := openSimulation(t.TempDir())
	sim.pollLedger(0, time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC))
	l := sim.ledgers[0]
	m, e := portfolioLoad(l.orgFile)
	if e != nil {
		t.Fatal(e)
	}
	for _, profile := range []string{"single_enterprise", "group"} {
		q := portfolioQuery{Profile: profile, Month: "2025-11", Slice: true, Page: 1}
		read := func(actor string) *costTrace {
			v, e := l.view(q, actor, m)
			if e != nil || v.Trace == nil {
				t.Fatal(profile, q.Month, e)
			}
			return v.Trace
		}
		actor, unit, target := SampleAdmin3, "T01", "T48"
		if profile == "group" {
			actor, unit, target = SampleAdmin, "G01", "G02"
		}
		q.ID = unit
		first := read(actor)
		if first.PreviousMonth != "" || first.Allocation != 0 || len(first.Accounts) == 0 {
			t.Fatal("first")
		}
		q.Account = first.Accounts[0].Account
		for i, x := range []managedEntry{
			{Kind: "group", Name: "Pool", Accounts: []string{q.Account}},
			{Kind: "policy", Name: "Private", From: "2025-12", Through: "2025-12", Group: "D0001", Target: target, Percent: 33},
		} {
			if err := l.changeDirectory(profile, i+1, "save-entry", x, m); err != nil {
				t.Fatal(err)
			}
		}
		q.Month = "2025-12"
		out := read(actor)
		if out.Current != 0 || out.Prior == 0 || out.Allocation != -out.Prior || out.Departures != 1 || len(out.Accounts) != 1 || len(out.Accounts[0].Facts) > 0 {
			t.Fatal("departure")
		}
		if actor == SampleAdmin3 && out.Accounts[0].Beneficiary != "" {
			t.Fatal("exposed recipient")
		}
		q.ID = ""
		both := read(SampleAdmin)
		if both.Moves != 1 || both.Allocation != 0 || both.Current == 0 || len(both.Accounts) != 0 {
			t.Fatal("in scope change")
		}
		q.ID = target
		moved := read(SampleAdmin).Accounts[0]
		if moved.Source != unit || moved.Beneficiary != target || moved.Percent != 33 || moved.PriorPercent == 0 || moved.PriorSourceCost == nil || *moved.PriorSourceCost != out.Prior {
			t.Fatal("source")
		}
		q.ID = unit
		q.Month = "2026-01"
		in := read(actor)
		if in.Arrivals != 1 || in.Usage != 0 || in.Allocation != in.Current || in.Current <= 0 {
			t.Fatal("arrival")
		}
		x := in.Accounts[0]
		if actor == SampleAdmin3 && (x.Previous != "" || x.PriorSourceCost != nil || x.PriorPercent != 0) {
			t.Fatal("history")
		}
		var sum int64
		for _, f := range x.Facts {
			sum += f.BilledCost
			if actor == SampleAdmin3 && (f.Tags["cost-center"] != "" || f.PriorQuantity != nil) {
				t.Fatal("hidden fact")
			}
		}
		if sum != in.Current {
			t.Fatal("source amount")
		}
		q.Month = "2026-02"
		latest := read(actor)
		if latest.Prior != in.Current || latest.Allocation != 0 || latest.Current != latest.Prior+latest.Usage+latest.Other {
			t.Fatal("continuing")
		}
	}
}
