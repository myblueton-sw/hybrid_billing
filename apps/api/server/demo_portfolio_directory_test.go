package server

import (
	"strings"
	"testing"
	"time"
)

func TestPortfolioDirectory(t *testing.T) {
	sim := openSimulation(t.TempDir())
	now := time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC)
	sim.pollLedger(0, now)
	sim.pollLedger(1, now)
	l := sim.ledgers[0]
	m, e := portfolioLoad(l.orgFile)
	if e != nil {
		t.Fatal(e)
	}
	for _, p := range []string{"group", "single_enterprise"} {
		t.Run(p, func(t *testing.T) {
			read := func(month string) portfolioView {
				v, err := l.view(portfolioQuery{Profile: p, Month: month, Page: 1, Slice: true, Sources: true}, SampleAdmin, m)
				if err != nil {
					t.Fatal(err)
				}
				return v
			}
			before := map[string]portfolioView{}
			for _, month := range portfolioPeriods {
				before[month] = read(month)
			}
			a := before["2025-12"].Accounts[0]
			b := before["2025-12"].Accounts[1]
			unit := managedEntry{Kind: "unit", Name: "Lab", Division: "Business"}
			if p == "group" {
				unit.Division = "Mirae Group"
			}
			group := managedEntry{Kind: "group", Name: "Edge", Accounts: []string{a.Account, b.Account}}
			policy := managedEntry{Kind: "policy", Name: "Lab share", From: "2025-12", Through: "2026-01", Target: "D0001", Group: "D0002", Percent: 27}
			save := func(rev int, x managedEntry) error { return l.changeDirectory(p, rev, "save-entry", x, m) }
			if sim.ledgers[1].changeDirectory(p, 1, "save-entry", unit, m) == nil {
				t.Fatal("other tenant")
			}
			for i, x := range []managedEntry{unit, group, policy} {
				if err := save(i+1, x); err != nil {
					t.Fatal(i, err)
				}
			}
			if save(2, unit) == nil {
				t.Fatal("revision")
			}
			overlap := policy
			overlap.From = "2026-01"
			overlap.Name = "overlap"
			if save(4, overlap) == nil {
				t.Fatal("overlap")
			}
			base := managedEntry{Kind: "policy", Name: "Base", From: "2025-11", Through: "2026-02", Target: a.Owner, Percent: 40}
			if e := save(4, base); e != nil {
				t.Fatal(e)
			}
			for _, month := range portfolioPeriods {
				after := read(month)
				if after.Summary.Cost != before[month].Summary.Cost {
					t.Fatal("conservation")
				}
				var sum, share int64
				for _, line := range after.Accounts {
					sum += line.Cost
					share += line.Transfer
					match := (month == "2025-12" || month == "2026-01") && (line.Account == a.Account || line.Account == b.Account)
					if match != (line.Owner == policy.Target) || match && line.Transfer != (line.Cost*27+50)/100 || line.Owner == base.Target && line.Transfer != (line.Cost*40+50)/100 {
						t.Fatal(month, line.Account)
					}
				}
				if sum != after.Summary.Cost || share != after.Summary.Transfer {
					t.Fatal("lines")
				}
				if month == "2026-02" {
					continue
				}
				r, _, err := l.internalMonth(p, month, m)
				if err != nil || r.Basis.Amount != share {
					t.Fatal("approval basis", err)
				}
				cmd := ledgerCommand{Action: "submit-internal", Version: l.version(), Digest: r.Digest, Month: month}
				if e := l.decideInternal(p, cmd, SampleAdmin, m, now); e != nil {
					t.Fatal(e)
				}
				base.ID = "D0004"
				base.Percent = 71
				if save(5, base) == nil {
					t.Fatal("pending basis changed")
				}
				cmd.Action = "approve-internal"
				if e := l.decideInternal(p, cmd, replayReviewUser, m, now); e != nil {
					t.Fatal(e)
				}
				if save(5, base) == nil {
					t.Fatal("approved basis changed")
				}
			}
			group.ID = "D0002"
			group.Accounts = group.Accounts[:1]
			if save(5, group) == nil {
				t.Fatal("indirect edit")
			}
			unit.ID = "D0001"
			unit.Name = "Other"
			if save(5, unit) == nil {
				t.Fatal("renamed recipient")
			}
			unit.ID = ""
			if err := save(5, unit); err != nil {
				t.Fatal(err)
			}
			unit.ID = "D0005"
			unit.Name = "Changed"
			if save(6, unit) != nil || l.changeDirectory(p, 7, "retire-entry", unit, m) != nil {
				t.Fatal("edit/retire")
			}
			if len(l.state.Months) != 0 {
				t.Fatal("MSP mutation")
			}
		})
	}
}

func TestPortfolioDirectoryRestrictedHistory(t *testing.T) {
	sim := openSimulation(t.TempDir())
	sim.pollLedger(0, time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC))
	l := sim.ledgers[0]
	m, e := portfolioLoad(l.orgFile)
	if e != nil {
		t.Fatal(e)
	}
	q := portfolioQuery{Profile: "single_enterprise", Month: "2026-02", Page: 1, Slice: true, Sources: true}
	read := func() portfolioView {
		v, err := l.view(q, SampleAdmin3, m)
		if err != nil || len(v.Accounts) < 2 {
			t.Fatal(err, len(v.Accounts))
		}
		return v
	}
	before := read()
	group := managedEntry{Kind: "group", Name: "Private", Accounts: []string{before.Accounts[0].Account}}
	move := managedEntry{Kind: "policy", Name: "External", Target: "T48", Group: "D0001", From: q.Month, Through: q.Month, Percent: 70}
	base := managedEntry{Kind: "policy", Name: "Private rate", Target: "T01", From: q.Month, Through: q.Month, Percent: 45}
	for i, x := range []managedEntry{group, move, base} {
		if err := l.changeDirectory(q.Profile, i+1, "save-entry", x, m); err != nil {
			t.Fatal(err)
		}
	}
	after := read()
	var prior int64
	for _, a := range after.Assignments {
		if strings.Contains(a.ID, "/T48") || a.Owner == "T48" {
			t.Fatal("hidden recipient")
		}
		prior += a.Prior
	}
	if prior != before.Summary.Prior || prior == 0 || after.Summary.Cost != before.Summary.Cost-before.Accounts[0].Cost {
		t.Fatal("period ownership")
	}
	q.ID = "T01"
	detail := read()
	if len(detail.Applied) == 0 {
		t.Fatal("missing rate")
	}
	for _, r := range detail.Applied {
		if r != (appliedPolicy{Percent: 45}) {
			t.Fatal("policy metadata")
		}
	}
}
