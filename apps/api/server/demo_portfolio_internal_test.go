package server

import (
	"testing"
	"time"
)

func TestPortfolioInternalStatement(t *testing.T) {
	sim := openSimulation(t.TempDir())
	now := time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC)
	sim.pollLedger(0, now)
	sim.pollLedger(1, now)
	l := sim.ledgers[0]
	m, e := portfolioLoad(l.orgFile)
	if e != nil {
		t.Fatal(e)
	}
	for _, profile := range []string{"single_enterprise", "group"} {
		for _, month := range portfolioPeriods {
			q := portfolioQuery{Profile: profile, Month: month, Page: 1, Slice: true, Sources: true}
			read := func(q portfolioQuery) portfolioView {
				v, err := l.view(q, SampleAdmin, m)
				if err != nil {
					t.Fatal(profile, month, err)
				}
				return v
			}
			v := read(q)
			if len(v.Providers) != 19 || len(v.Other) != 0 {
				t.Fatal("provider scope", profile, len(v.Providers))
			}
			var sum, shares int64
			for _, provider := range v.Providers {
				cut := q
				cut.Provider = provider.ID
				p := read(cut)
				if p.Summary.Cost != provider.Cost || p.Summary.Transfer != provider.Transfer {
					t.Fatal("provider", provider.ID)
				}
				var accounts int64
				for _, a := range p.Accounts {
					accounts += a.Cost
				}
				if accounts != p.Summary.Cost {
					t.Fatal("accounts")
				}
				sum += p.Summary.Cost
				shares += p.Summary.Transfer
			}
			if sum != v.Summary.Cost || shares != v.Summary.Transfer {
				t.Fatal("provider sum")
			}
			multi := q
			multi.Scope = v.Units[0].ID + "|" + v.Units[1].ID
			cut := read(multi)
			if cut.Total != 2 || cut.Summary.Cost != cut.Rows[0].Cost+cut.Rows[1].Cost {
				t.Fatal("multi")
			}
			multi.Service = cut.Accounts[0].Service
			multi.ID = cut.Accounts[0].Owner
			multi.Provider = cut.Accounts[0].Provider
			if got := read(multi); got.Detail == nil || got.Detail.Cost != cut.Accounts[0].Cost || got.Analysis.History[len(got.Analysis.History)-1].Cost != got.Detail.Cost {
				t.Fatal("detail scope")
			}
			if month == "2026-02" {
				if _, _, err := l.internalMonth(profile, month, m); err == nil {
					t.Fatal("February")
				}
				continue
			}
			if month != "2026-01" {
				continue
			}
			rec, _, err := l.internalMonth(profile, month, m)
			if err != nil || rec.Basis.Cost != sum || profile == "group" && rec.Basis.Amount != shares || profile != "group" && rec.Basis.Amount != sum {
				t.Fatal(err)
			}
			cmd := ledgerCommand{Action: "submit-internal", Month: month, Version: l.version(), Digest: rec.Digest}
			if l.decideInternal(profile, cmd, SampleAdmin2, m, now) == nil || sim.ledgers[1].decideInternal(profile, cmd, SampleAdmin, m, now) == nil {
				t.Fatal("permissions")
			}
			if err = l.decideInternal(profile, cmd, SampleAdmin, m, now); err != nil {
				t.Fatal("submit", err)
			}
			queue, err := l.pendingInternal(m)
			if err != nil || len(queue) != 1 || queue[0].Digest != rec.Digest {
				t.Fatal("queue", err)
			}
			cmd.Action = "approve-internal"
			bad := cmd
			bad.Digest = "bad"
			if l.decideInternal(profile, bad, replayReviewUser, m, now) == nil || l.decideInternal(profile, cmd, SampleAdmin, m, now) == nil {
				t.Fatal("review scope")
			}
			if err = l.decideInternal(profile, cmd, replayReviewUser, m, now); err != nil {
				t.Fatal("approval", err)
			}
			if l.decideInternal(profile, cmd, replayReviewUser, m, now) == nil {
				t.Fatal("duplicate")
			}
			if e = l.internalView(&v, q, m, true); e != nil || v.Internal.Phase != "approved" || v.Rows[0].Document == "" {
				t.Fatal("replay", e)
			}
			if len(l.state.Months) != 0 {
				t.Fatal("external close")
			}
			saved := portfolioScope{Name: "Demo", Area: multi.Scope, Provider: multi.Provider, Business: multi.Service}
			if l.changeScope(profile, 1, saved, false) != nil || l.changeScope(profile, 1, saved, true) == nil {
				t.Fatal("saved view revision")
			}
			b, err := l.scopes(profile)
			if err != nil || len(b.Views) != 1 || b.Views[0] != saved || l.changeScope(profile, 2, saved, true) != nil {
				t.Fatal("scope storage")
			}
		}
	}
	if _, e := l.view(portfolioQuery{Profile: "single_enterprise", Month: "2026-02", Page: 1, Scope: "T01|T48"}, SampleAdmin3, m); e != errPortfolioDenied {
		t.Fatal("mixed grant")
	}
}
