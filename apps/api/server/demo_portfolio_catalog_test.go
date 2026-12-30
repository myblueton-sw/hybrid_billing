package server

import (
	"testing"
	"time"
)

func TestMeteredDirectory(t *testing.T) {
	input := scheduledTestRows()
	sim := openSimulation(t.TempDir())
	sim.inputs = func() ([]scheduledInput, error) { return input, nil }
	now := time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC)
	sim.pollLedger(0, now)
	l := sim.ledgers[0].common
	m, err := portfolioLoad(l.orgFile)
	if err != nil {
		t.Fatal(err)
	}
	rev := 1
	save := func(x managedEntry, ok bool) {
		t.Helper()
		err := l.changeDirectory("group", rev, "save-entry", x, m)
		if (err == nil) != ok {
			t.Fatalf("save %s revision %d: %v", x.Kind, rev, err)
		}
		if ok {
			rev++
		}
	}
	a := managedEntry{Kind: "org", Division: "G01", Name: "One", From: portfolioPeriods[0], Through: portfolioPeriods[3]}
	save(a, true)
	a.Name = "Two"
	save(a, true)
	product := managedEntry{Kind: "product", Name: "Search"}
	save(product, true)
	svc := managedEntry{Kind: "service", Name: "Compute", Metric: "requests"}
	save(svc, true)
	mk := func(id string, v ...int64) managedEntry {
		r := &organizationMeter{ServiceID: "D0004", ProductID: "D0003", Unit: id, Values: map[string]*int64{}}
		for j, n := range v {
			r.Values[portfolioPeriods[j]] = &n
		}
		return managedEntry{Kind: "meter", Meter: r}
	}
	save(mk("D0001", -1), false)
	save(mk("D0001", 1, 0, 3, 4), true)
	save(mk("D0001", 2), false)
	save(mk("D0002", 2, 3, 0), true)
	x := managedEntry{Kind: "split", Name: svc.Name, Target: "G01", From: a.From, Through: a.Through, Percent: 80, Split: &serviceSplit{ServiceID: "D0004", Metered: true, Source: "G01-aws", Owner: "G01", Consumers: []orgShare{{"D0002", "D0003", 0}, {"D0001", "D0003", 0}}}}
	save(x, false)
	b := mk("D0002", 2, 3, 0, 1)
	b.ID = "D0006"
	save(b, true)
	save(x, true)
	b.Meter.Values[portfolioPeriods[1]] = new(int64)
	save(b, false)
	*b.Meter.Values[portfolioPeriods[1]] = 3
	svc.ID = "D0004"
	svc.Metric = "hours"
	save(svc, false)
	product.ID = "D0003"
	if l.changeDirectory("group", rev, "retire-entry", product, m) == nil {
		t.Fatal("referenced product")
	}
	product.Name = "Discovery"
	save(product, true)
	for h, month := range portfolioPeriods {
		q := portfolioQuery{Profile: "group", Month: month, Slice: true, Page: 1, Sources: true, Account: "G01-aws", Scope: "G01"}
		v, e := l.view(q, SampleAdmin, m)
		if e != nil {
			t.Fatal(month, e)
		}
		c := v.Summary.Cost
		if c <= 0 || v.Summary.Transfer != (c*80+50)/100 || v.Trace.Current != c || v.Trace.Current != v.Trace.Prior+v.Trace.Allocation+v.Trace.Usage+v.Trace.Other && h > 0 {
			t.Fatal(month, c, v.Trace)
		}
		if h > 0 && (v.Trace.Allocation != 0 || v.Trace.Other != c-v.Trace.Prior) {
			t.Fatal("net assignment", month, v.Trace)
		}
		q.Scope = "D0001"
		s, e := l.view(q, SampleAdmin, m)
		if e != nil || s.Summary.Cost != []int64{(c + 1) / 3, 0, c, (4*c + 2) / 5}[h] {
			t.Fatal(month, e, s.Summary.Cost, c)
		}
		if h == 2 && (s.Trace.Allocation != v.Trace.Prior || s.Trace.Other != c-v.Trace.Prior) {
			t.Fatal("first positive reading", s.Trace)
		}
		if h == 3 && (s.Trace.Usage != 0 || s.Trace.Allocation >= 0) {
			t.Fatal(s.Trace)
		}
	}
	rec, _, err := l.internalMonth("group", portfolioPeriods[1], m)
	if err != nil {
		t.Fatal(err)
	}
	cmd := ledgerCommand{Action: "submit-internal", Month: portfolioPeriods[1], Version: l.version(), Digest: rec.Digest}
	if err := l.decideInternal("group", cmd, SampleAdmin, m, now); err != nil {
		t.Fatal(err)
	}
	a.ID = "D0001"
	a.Name = "renamed zero"
	save(a, false)
	*b.Meter.Values[portfolioPeriods[1]] = 4
	save(b, false)
	*b.Meter.Values[portfolioPeriods[1]] = 3
	*b.Meter.Values[portfolioPeriods[3]] = 9
	save(b, true)
}
