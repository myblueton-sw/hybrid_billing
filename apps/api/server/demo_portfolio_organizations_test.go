package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestGroupProductResponsibility(t *testing.T) {
	input := scheduledTestRows()
	sim := openSimulation(t.TempDir())
	sim.inputs = func() ([]scheduledInput, error) { return input, nil }
	now := time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC)
	sim.pollLedger(0, now)
	l := sim.ledgers[0].common
	m, e := portfolioLoad(l.orgFile)
	if e != nil {
		t.Fatal(e)
	}
	save := func(rev int, x managedEntry) error { return l.changeDirectory("group", rev, "save-entry", x, m) }
	org := managedEntry{Kind: "org", Name: "Platform", Division: "G01", From: portfolioPeriods[0], Through: portfolioPeriods[3]}
	team := org
	team.Name = "Search"
	team.Division = "D0001"
	team2 := team
	team2.Name = "Checkout"
	x := managedEntry{Kind: "split", Name: "Shared", Target: "G01", From: org.From, Through: org.Through, Percent: 80, Split: &serviceSplit{Source: "G01-aws", Owner: "D0001", Consumers: []orgShare{{"D0002", "Search", 40}, {"D0003", "Store", 60}}}}
	for i, item := range []managedEntry{org, team, team2, x} {
		if e := save(i+1, item); e != nil {
			t.Fatal(i, e)
		}
	}
	if save(5, x) == nil || l.changeDirectory("single_enterprise", 1, "save-entry", org, m) == nil {
		t.Fatal("overlap or wrong profile")
	}
	org.ID = "D0001"
	org.Division = "D0002"
	if save(5, org) == nil {
		t.Fatal("reparent")
	}
	x.ID = "D0004"
	x.Split.Consumers[1].Weight = 59
	if save(5, x) == nil {
		t.Fatal("incomplete")
	}
	x.Split.Consumers[1].Weight = 60
	x.Split.Consumers[1].Unit = "G02"
	if save(5, x) == nil {
		t.Fatal("other affiliate")
	}
	x.Split.Consumers[1].Unit = "D0002"
	if save(5, x) == nil {
		t.Fatal("duplicate")
	}
	x.Split.Consumers[1].Unit = "D0003"
	for h, month := range portfolioPeriods {
		q := portfolioQuery{Profile: "group", Month: month, Page: 1, Slice: true, Sources: true}
		if _, e := l.view(q, SampleAdmin3, m); e == nil {
			t.Fatal("restricted")
		}
		read := func(scope string) portfolioView {
			q.Scope = scope
			v, err := l.view(q, SampleAdmin, m)
			if err != nil {
				t.Fatal(month, scope, err)
			}
			return v
		}
		all := read("")
		if all.Summary.Cost != l.sourceCosts[h] || all.Analysis.History[h].Cost != all.Summary.Cost {
			t.Fatal("whole")
		}
		q.Account = x.Split.Source
		both := read("D0001|D0003")
		a, b := read("D0002"), read("D0003")
		c := both.Summary.Cost
		if c == 0 || a.Summary.Cost+b.Summary.Cost != c || a.Summary.Transfer+b.Summary.Transfer != (c*80+50)/100 || read("G01").Summary.Cost != c || len(both.Accounts) != 2 || both.Basis.Accounts != 1 {
			t.Fatal("rollup", month, c)
		}
		for _, s := range l.export.Sources {
			if s.Account == q.Account && s.Profile == "group" {
				if c != s.Cost[h] || both.Accounts[0].Facts[0].ConsumedQuantity+both.Accounts[1].Facts[0].ConsumedQuantity != s.Facts[h][0].ConsumedQuantity {
					t.Fatal("quantity")
				}
			}
		}
		q.Account = x.Split.Source + "|G02-aws"
		if read("D0001").Analysis.Breakdown["account"][x.Split.Source][h] != c {
			t.Fatal("split account series")
		}
		q.Account = x.Split.Source
		q.Service = "Store · Shared"
		if read("").Summary.Cost != b.Summary.Cost {
			t.Fatal("product selection")
		}
		q.ID = "D0003"
		detail := read("G01")
		if detail.Trace.Share != b.Summary.Transfer || len(detail.Trace.Accounts) != 1 || detail.Applied[detail.Trace.Accounts[0].Account].Product.Weight != 60 {
			t.Fatal("detail")
		}
		rec, _, err := l.internalMonth("group", month, m)
		if h == 3 {
			if err == nil {
				t.Fatal("open month")
			}
			continue
		}
		if err != nil || rec.Basis.Amount != all.Summary.Transfer || rec.Basis.Cost != l.sourceCosts[h] {
			t.Fatal("approval", err)
		}
		if h == 1 {
			cmd := ledgerCommand{Action: "submit-internal", Month: month, Version: l.version(), Digest: rec.Digest}
			if err := l.decideInternal("group", cmd, SampleAdmin, m, now); err != nil {
				t.Fatal(err)
			}
			x.Percent = 79
			if save(5, x) == nil {
				t.Fatal("submitted rule changed")
			}
			x.Percent = 80
			cmd.Action = "approve-internal"
			if err := l.decideInternal("group", cmd, replayReviewUser, m, now); err != nil {
				t.Fatal(err)
			}
			team.ID = "D0002"
			team.Name = "Renamed"
			if save(5, team) == nil {
				t.Fatal("approved path changed")
			}
		}
	}
}

func TestGroupLargeApproval(t *testing.T) {
	b := internalBasis{Profile: "group", Month: "2026-01", Currency: "USD"}
	for i := 1; i <= 117; i++ {
		b.Lines = append(b.Lines, internalLine{Unit: fmt.Sprintf("D%04d", i), Share: int64(i)})
		b.Amount += int64(i)
	}
	rec := internalRecord{Basis: b, Submitter: SampleAdmin, Reviewer: replayReviewUser, Approved: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)}
	if _, err := rec.publish(); err != nil {
		t.Fatal(err)
	}
}

func TestGroupSplitRequestDepth(t *testing.T) {
	good := `{"Entry":{"Split":{"Consumers":[{"Unit":"D0001","Weight":50,"Product":"A"}]}}}`
	decoder := func(data string) *json.Decoder { return json.NewDecoder(strings.NewReader(data)) }
	if !boundedJSONKeys(decoder(good), 0, 5) || uniqueJSONKeys(decoder(good), 0) {
		t.Fatal("split request depth")
	}
	for _, raw := range []string{`{"Entry":{"Split":{"Consumers":[{"Unit":"D0001","unit":"G01"}]}}}`, `{"Entry":{"Split":{"Consumers":[{"Product":{"id":"A"}}]}}}`} {
		if boundedJSONKeys(decoder(raw), 0, 5) {
			t.Fatal("ambiguous or excessive nesting")
		}
	}
}
