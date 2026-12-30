package server

import (
	"slices"
	"testing"
	"time"
)

func TestGroupFocusReadings(t *testing.T) {
	data := scheduledTestRows()
	for i := range data {
		v := &data[i]
		if v.Account != "demo-aws-01" {
			continue
		}
		n := int64(300 + i)
		v.dimensions = []focusDimension{
			{SubAccount: "project", Resource: "a", Tags: map[string]string{"team": "search"}, Quantity: n, Rows: 28},
			{SubAccount: "project", Resource: "b", Tags: map[string]string{"team": "store"}, Quantity: v.Quantity - n, Rows: 28},
		}
		if !v.validDimensions() {
			t.Fatal("reconciliation")
		}
	}
	sim := openSimulation(t.TempDir())
	sim.inputs = func() ([]scheduledInput, error) { return slices.Clone(data), nil }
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
		e := l.changeDirectory("group", rev, "save-entry", x, m)
		if (e == nil) != ok {
			t.Fatalf("revision %d %s %v", rev, x.Kind, e)
		}
		if ok {
			rev++
		}
	}
	a := managedEntry{Kind: "org", Name: "Search", Division: "G01", From: portfolioPeriods[0], Through: portfolioPeriods[3]}
	save(a, true)
	a.Name = "Store"
	save(a, true)
	save(managedEntry{Kind: "product", Name: "Shop"}, true)
	svc := managedEntry{Kind: "service", Name: "Compute", Metric: "requests"}
	save(svc, true)
	f := focusSelector{Account: "demo-aws-01", SubAccount: "project", Tag: "team", Value: "search"}
	meter := managedEntry{Kind: "meter", Meter: &organizationMeter{ServiceID: "D0004", ProductID: "D0003", Unit: "D0001", Focus: &f}}
	save(meter, false)
	svc.ID = "D0004"
	svc.Metric = "hours"
	save(svc, true)
	meter.Meter.Values = map[string]*int64{portfolioPeriods[0]: new(int64)}
	save(meter, false)
	meter.Meter.Values = nil
	f.Resource = "b"
	save(meter, false)
	f.Resource = ""
	save(meter, true)
	meter.Meter.Unit = "D0002"
	f = focusSelector{Account: "demo-aws-01"}
	save(meter, false)
	f.Resource = "b"
	save(meter, true)
	rule := managedEntry{Kind: "split", Name: "Compute", Target: "G01", From: a.From, Through: a.Through, Percent: 80, Split: &serviceSplit{ServiceID: "D0004", Metered: true, Source: "G01-aws", Owner: "G01", Consumers: []orgShare{{"D0001", "D0003", 0}, {"D0002", "D0003", 0}}}}
	save(rule, true)
	d, e := l.directory("group")
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range data {
		if v.Account != "demo-aws-01" {
			continue
		}
		q := portfolioQuery{Profile: "group", Month: v.Month, Page: 1, Slice: true, Sources: true}
		all, e := l.view(q, SampleAdmin, m)
		if e != nil || all.Summary.Cost != l.sourceCosts[slices.Index(portfolioPeriods, v.Month)] {
			t.Fatal("duplicated source", e)
		}
		q.Account = "G01-aws"
		q.Scope = "D0001"
		q.ID = "D0001"
		line, e := l.view(q, SampleAdmin, m)
		if e != nil || len(line.Trace.Accounts) != 1 {
			t.Fatal(e)
		}
		p := line.Applied[line.Trace.Accounts[0].Account].Product
		if p.Meter.Focus.Rows != 28 || p.Meter.Focus.Receipt != v.Digest || p.Meter.Total != 1237 || p.Meter.Quantity != v.dimensions[0].Quantity || line.Summary.Cost != (p.SourceCost*p.Meter.Quantity+618)/1237 {
			t.Fatal("proof", p.Meter)
		}
	}
	if len(l.focusReadings()) != 8 || len((&sampleLedger{}).focusReadings()) != 0 {
		t.Fatal("scope")
	}
	rec, _, e := l.internalMonth("group", a.From, m)
	if e != nil {
		t.Fatal(e)
	}
	if l.decideInternal("group", ledgerCommand{Action: "submit-internal", Digest: rec.Digest, Month: a.From, Version: l.version()}, SampleAdmin, m, now) != nil {
		t.Fatal("submit")
	}
	changed := d.get("D0006")
	changed.Meter.Values = nil
	changed.Meter.Focus.Resource = "a"
	save(changed, false)
	for j, v := range data {
		if v.Account == "demo-aws-01" {
			data[j].dimensions = append([]focusDimension(nil), v.dimensions...)
			data[j].dimensions[0].Resource = "other"
			break
		}
	}
	if l.original.validInput() {
		t.Fatal("stale dimensions")
	}
}
