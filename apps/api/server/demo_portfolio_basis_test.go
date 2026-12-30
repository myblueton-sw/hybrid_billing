package server

import (
	"testing"
	"time"
)

func TestCommonBasis(t *testing.T) {
	input := scheduledTestRows()
	sim := openSimulation(t.TempDir())
	sim.inputs = func() ([]scheduledInput, error) { return input, nil }
	now := time.Date(2026, 3, 4, 0, 0, 0, 0, time.UTC)
	sim.pollLedger(0, now)
	l := sim.ledgers[0]
	if l.failure != nil || l.common == nil {
		t.Fatal("missing shared ledger", l.failure)
	}
	m, err := portfolioLoad(l.orgFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, profile := range []string{"msp", "group", "personal", "single_enterprise"} {
		book := l.common
		if profile == "msp" {
			book = l
		}
		for h, month := range portfolioPeriods {
			q := portfolioQuery{Profile: profile, Month: month, Page: 1, Slice: true, Sources: true}
			v, e := book.view(q, SampleAdmin, m)
			if e != nil || v.Basis == nil || v.Basis.Source == nil || v.Basis.Accounts != 38 {
				t.Fatal(profile, month, e)
			}
			var total int64
			costs := map[string]int64{}
			usage := map[string]int64{}
			for _, a := range v.Accounts {
				parent := "demo-" + v.SourceAccounts[a.Account]
				costs[parent] += a.Cost
				for _, f := range a.Facts {
					usage[parent] += f.ConsumedQuantity
				}
			}
			for _, src := range input {
				if src.Month != month || !eligibleCycle(src.Provider) {
					continue
				}
				total += src.Cents
				if costs[src.Account] != src.Cents || usage[src.Account] != src.Quantity {
					t.Fatal(profile, month, src.Account, costs[src.Account], usage[src.Account])
				}
			}
			if *v.Basis.Source != total || v.Summary.Cost != total || v.Analysis.History[h].Cost != total || len(costs) != 38 {
				t.Fatal("source mismatch", profile, month)
			}
			q.Account = "aws-01"
			sel, e := book.view(q, SampleAdmin, m)
			if e != nil || sel.Basis.Accounts != 1 || sel.Summary.Cost != costs["demo-aws-01"] || *sel.Basis.Source != total {
				t.Fatal("account filter", profile, month, e)
			}
			if profile == "single_enterprise" {
				q.Account = ""
				limited, e := book.view(q, SampleAdmin3, m)
				if e != nil || limited.Basis.Source != nil || limited.Basis.Accounts >= 38 || len(limited.SourceAccounts) != len(limited.Accounts) || limited.Summary.Cost >= total {
					t.Fatal("grant boundary", month, e)
				}
			}
		}
	}
	c := l.common
	if _, _, e := c.internalMonth("group", "2026-02", m); e == nil {
		t.Fatal("open month")
	}
	rec, _, e := c.internalMonth("group", "2026-01", m)
	if e != nil || rec.Basis.Cost != l.sourceCosts[2] {
		t.Fatal("internal basis", e)
	}
	cmd := ledgerCommand{Action: "submit-internal", Month: "2026-01", Version: c.version(), Digest: rec.Digest}
	if err := c.decideInternal("group", cmd, SampleAdmin, m, now); err != nil {
		t.Fatal("submit", err)
	}
	input[0].Digest = cycleDigest("different")
	cmd.Action = "approve-internal"
	if c.decideInternal("group", cmd, replayReviewUser, m, now) == nil {
		t.Fatal("stale source")
	}
}
