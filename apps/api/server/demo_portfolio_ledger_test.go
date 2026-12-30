package server

import (
	"os"
	"slices"
	"testing"
	"time"
)

func TestSampleTenantLedger(t *testing.T) {
	dir := t.TempDir()
	sim := openSimulation(dir)
	now := time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC)
	for i := range 2 {
		sim.pollLedger(i, now)
		if sim.ledgers[i].failure != nil {
			t.Fatal("import", i)
		}
	}
	l, other := sim.ledgers[0], sim.ledgers[1]
	if l.version() == other.version() || other.change(ledgerCommand{Action: "settle", Month: "2026-02", Version: l.version()}, now) != errSimulationConflict {
		t.Fatal("cross tenant")
	}
	for _, p := range portfolioProfiles {
		for _, month := range portfolioPeriods {
			q := portfolioQuery{Profile: p, Month: month, Page: 1, Sources: true}
			v, e := l.view(q, SampleAdmin, portfolioMapping{})
			legacy, legacyErr := portfolioRead(q, SampleAdmin, portfolioMapping{})
			if legacyErr != nil {
				t.Fatal(legacyErr)
			}
			if p == "single_enterprise" {
				legacy.Summary.Transfer = legacy.Summary.Cost
			}
			if e != nil || v.Summary != legacy.Summary || v.Analysis.AI != legacy.Analysis.AI || v.Summary.Cost != v.Analysis.History[len(v.Analysis.History)-1].Cost {
				t.Fatal(p, month, v.Summary, legacy.Summary, e)
			}
			var sum int64
			for _, x := range v.Accounts {
				sum += x.Cost
			}
			if sum != v.Summary.Cost {
				t.Fatal("accounts")
			}
			if p == "msp" {
				if len(v.Other) != 4 || len(v.Providers) != 19 {
					t.Fatal("catalog")
				}
				q.Provider = "aws"
				v, _ = l.view(q, SampleAdmin, portfolioMapping{})
				if len(v.Accounts) < 2 || v.Accounts[0].Account == v.Accounts[1].Account {
					t.Fatal("accounts per provider")
				}
				if _, e = l.view(q, SampleAdmin2, portfolioMapping{}); e != errPortfolioDenied {
					t.Fatal("restricted")
				}
			}
		}
	}
	q := portfolioQuery{Profile: "msp", Month: "2026-02", Page: 1, Sources: true}
	before, _ := l.view(q, SampleAdmin, portfolioMapping{})
	x := before.Accounts[0]
	cmd := ledgerCommand{Action: "map", Month: q.Month, Account: x.Account, Customer: "C0002", Contract: "C0002-01", Service: "Analytics", Version: l.version()}
	if e := l.change(cmd, now); e != nil {
		t.Fatal(e)
	}
	if l.change(cmd, now) != errSimulationConflict {
		t.Fatal("stale revision")
	}
	q.Account = x.Account
	after, _ := l.view(q, SampleAdmin, portfolioMapping{})
	if after.Accounts[0].Owner != "C0002" || after.Summary.Cost != before.Summary.Cost || after.Accounts[0].Reference != x.Reference {
		t.Fatal("map")
	}
	for _, action := range []string{"settle", "issue"} {
		if e := l.change(ledgerCommand{Action: action, Month: q.Month, Version: l.version()}, now); e != nil {
			t.Fatal(action, e)
		}
		cmd.Version = l.version()
		if l.change(cmd, now) != errSimulationConflict {
			t.Fatal("closed")
		}
	}
	f := l.state.Months[q.Month]
	if len(f.Documents) != 1000 || l.change(ledgerCommand{Action: "issue", Month: q.Month, Version: l.version()}, now) != errSimulationConflict {
		t.Fatal("issue")
	}
	for _, b := range f.Bills {
		doc := f.Documents[b.Customer]
		if doc.Draft.Total != sampleAmount(b.Charge) || len(doc.Draft.Lines) != len(b.Lines) {
			t.Fatal("snapshot")
		}
	}
	reboot := openSimulation(dir)
	reboot.pollLedger(0, now.Add(time.Minute))
	restored := reboot.ledgers[0]
	if restored.failure != nil || restored.version() != l.version() || !slices.Equal(restored.state.Cases, l.state.Cases) || restored.state.Months[q.Month].Digest != f.Digest {
		t.Fatal("replay", restored.failure)
	}
	if len(other.state.Months) != 0 {
		t.Fatal("tenant isolation")
	}
	if e := os.WriteFile(l.file, []byte("{}"), 0600); e != nil {
		t.Fatal(e)
	}
	reboot.pollLedger(0, now.Add(2*time.Minute))
	if reboot.ledgers[0].failure == nil {
		t.Fatal("corruption")
	}
}

func TestPortfolioFilters(t *testing.T) {
	sim := openSimulation(t.TempDir())
	now := time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC)
	sim.pollLedger(0, now)
	l := sim.ledgers[0]
	m := portfolioMapping{}
	for _, profile := range portfolioProfiles {
		q := portfolioQuery{Profile: profile, Page: 1, Month: "2026-02", Slice: true, Sources: true}
		all, err := l.view(q, SampleAdmin, m)
		if err != nil || len(all.Choices) == 0 || all.Summary != all.Whole {
			t.Fatal(profile, err, all.Summary, all.Whole)
		}
		if profile == "msp" {
			a, b := all.Accounts[0], all.Accounts[len(all.Accounts)-1]
			multi := q
			multi.Provider = a.Provider + "|" + b.Provider
			multi.Service = a.Service + "|" + b.Service
			multi.Customer = a.Owner + "|" + b.Owner
			multi.Account = a.Account + "|" + b.Account + "|" + a.Account
			selected, e := l.view(multi, SampleAdmin, m)
			if e != nil || len(selected.Accounts) != 2 || selected.Summary.Cost != a.Cost+b.Cost || selected.Analysis.History[3].Cost != a.Cost+b.Cost || selected.Whole != all.Whole {
				t.Fatal("multi", e, selected.Summary, len(selected.Accounts))
			}
			parts := selected.Analysis.Breakdown
			if len(parts) != 4 || len(parts["account"]) != 2 || parts["account"][a.Account][3] != a.Cost || parts["account"][b.Account][3] != b.Cost {
				t.Fatal("account series", parts)
			}
			for axis, series := range parts {
				for j, point := range selected.Analysis.History {
					var total int64
					for _, costs := range series {
						total += costs[j]
					}
					if total != point.Cost {
						t.Fatal(axis, point.Month, total, point.Cost)
					}
				}
			}
		}
		first := all.Choices[0]
		q.Provider = first.Provider
		q.Service = first.Service
		q.Account = first.Account
		if profile == "msp" {
			q.Customer = first.Owner
		}
		v, err := l.view(q, SampleAdmin, m)
		if err != nil || len(v.Analysis.Breakdown) != 0 || len(v.Accounts) != 1 || v.Whole != all.Summary || v.Summary.Cost != v.Accounts[0].Cost || v.Filtered.Charge != v.Accounts[0].Charge || v.Summary.Cost != v.Analysis.History[3].Cost {
			t.Fatal(profile, err, len(v.Accounts), v.Summary, v.Whole)
		}
		q.Account = "not-an-account"
		v, err = l.view(q, SampleAdmin, m)
		if err != nil || v.Rows == nil || v.Matches != 0 || v.Summary.Cost != 0 || v.Whole != all.Summary {
			t.Fatal(profile, err, v.Summary)
		}
	}
	q := portfolioQuery{Profile: "msp", Page: 1, Month: "2026-02", Slice: true, Sources: true, Provider: "aws", Service: "Analytics", Customer: "Bank"}
	v, err := l.view(q, SampleAdmin, m)
	if err != nil || len(v.Other) != 0 || len(v.Supplemental) != 4 || v.AccountCount != 4 || v.Summary.Cost != 325966 || v.WholeAccounts != 6000 || v.WholeCustomers != 1000 {
		t.Fatal(err, v.AccountCount, v.Summary)
	}
	r := v.Accounts[0]
	q.Account = r.Account
	q.Customer = r.Owner
	if err = l.change(ledgerCommand{Action: "map", Version: l.version(), Month: q.Month, Account: q.Account, Customer: "C0002", Contract: "C0002-01", Service: "Commerce"}, now); err != nil {
		t.Fatal(err)
	}
	v, err = l.view(q, SampleAdmin, m)
	if err != nil || v.Summary.Cost != 0 || v.Summary.Prior != r.Prior || v.Analysis.History[2].Cost != r.Prior || r.Prior == 0 {
		t.Fatal(err, v.Summary, r.Prior)
	}
	q.Customer = ""
	q.Service = ""
	v, err = l.view(q, SampleAdmin, m)
	if err != nil || len(v.Accounts) != 1 || v.Accounts[0].Prior != r.Prior {
		t.Fatal("account history")
	}
	q.Provider = v.Supplemental[0].Provider
	q.Account = v.Supplemental[0].Account
	v, err = l.view(q, SampleAdmin, m)
	if err != nil || len(v.Other) != 1 || v.Other[0].Account != q.Account || v.Summary.Cost != 0 {
		t.Fatal("supplemental match")
	}
	q.Sources = false
	v, err = l.view(q, SampleAdmin, m)
	if err != nil || len(v.Other) > 0 {
		t.Fatal("supplemental amounts in list")
	}
	q = portfolioQuery{Profile: "single_enterprise", Page: 1, Month: "2026-02", Slice: true, Sources: true}
	v, err = l.view(q, SampleAdmin3, m)
	if err != nil || len(v.Choices) == 0 {
		t.Fatal(err)
	}
	for _, c := range v.Choices {
		if c.Owner != v.Units[0].ID {
			t.Fatal("choice outside team")
		}
	}
}
