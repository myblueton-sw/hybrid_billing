package server

import (
	"os"
	"testing"
	"time"
)

func TestSplitTrainingLedger(t *testing.T) {
	dir := t.TempDir()
	sim := openSimulation(dir)
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	sim.pollLedger(0, now)
	l := sim.ledgers[0]
	numbers := map[string]bool{}
	for _, month := range portfolioPeriods {
		change := func(action string) error {
			return l.change(ledgerCommand{Version: l.version(), Month: month, Action: action}, now)
		}
		for _, action := range []string{"settle", "split", "close", "publish"} {
			if e := change(action); e != nil {
				t.Fatal(month, action, e)
			}
			if change(action) == nil {
				t.Fatal("repeated", action)
			}
		}
		f := l.state.Months[month]
		count := 0
		for _, d := range f.Documents {
			if numbers[d.Number] {
				t.Fatal("reused number")
			}
			numbers[d.Number] = true
			if d.Draft.Contract == "C0001-01" {
				count++
			}
		}
		if count != 3 {
			t.Fatal("expected three invoices", count)
		}
		account := "C0001-redis"
		d := f.Documents[account]
		cmd := ledgerCommand{Action: "correct", Version: l.version(), Month: month, Account: account, Number: d.Number, Digest: d.Digest, Customer: portalCustomer, Topic: "rate", Delta: -100}
		if e := l.change(cmd, now); e != nil {
			t.Fatal(e)
		}
		cmd.Action = "approve"
		if l.correct(cmd, replayReviewUser, now) == nil {
			t.Fatal("stale")
		}
		cmd.Version = l.version()
		bad := cmd
		bad.Digest = ""
		if l.correct(bad, replayReviewUser, now) == nil {
			t.Fatal("missing digest")
		}
		if l.correct(cmd, SampleAdmin, now) == nil {
			t.Fatal("self approval")
		}
		if e := l.correct(cmd, replayReviewUser, now); e != nil {
			t.Fatal(e)
		}
		cmd.Version = l.version()
		if l.correct(cmd, replayReviewUser, now) == nil {
			t.Fatal("duplicate")
		}
		v, e := l.view(portfolioQuery{Profile: "msp", Month: month, ID: portalCustomer, Page: 1}, SampleAdmin, portfolioMapping{})
		if e != nil || len(v.Invoices) != 5 || v.Adjustments != -100 || v.Detail.Charge != f.Bills[0].Charge-100 || f.Documents[account].Digest != d.Digest {
			t.Fatal("reconciliation", e)
		}
	}
	info, e := os.Stat(l.file)
	if e != nil {
		t.Fatal(e)
	}
	t.Log("ledger bytes", info.Size())
	reboot := openSimulation(dir)
	reboot.pollLedger(0, now)
	if reboot.ledgers[0].failure != nil || reboot.ledgers[0].version() != l.version() {
		t.Fatal("restore")
	}
}

func TestPortfolioInvoiceIndex(t *testing.T) {
	sim := openSimulation(t.TempDir())
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	sim.pollLedger(0, now)
	l := sim.ledgers[0]
	month := portfolioPeriods[3]
	for _, action := range []string{"settle", "split"} {
		if e := l.change(ledgerCommand{Version: l.version(), Month: month, Action: action}, now); e != nil {
			t.Fatal(e)
		}
	}
	q := portfolioQuery{Profile: "msp", Month: month, State: "issued", Page: 1, Slice: true, Documents: true}
	v, e := l.view(q, SampleAdmin, portfolioMapping{})
	if e != nil || len(v.InvoiceIndex) != 6000 {
		t.Fatal(e, len(v.InvoiceIndex))
	}
	var total int64
	for _, x := range v.InvoiceIndex {
		total += x.Total
	}
	if total != v.Filtered.Charge {
		t.Fatal("index total")
	}
	q.Customer = portalCustomer
	q.Provider = "redis"
	v, e = l.view(q, SampleAdmin, portfolioMapping{})
	if e != nil || len(v.InvoiceIndex) != 1 || v.InvoiceIndex[0].Account != "C0001-redis" || v.InvoiceIndex[0].Total != v.Filtered.Charge || v.InvoiceIndex[0].Manager == "" {
		t.Fatal("scope", e)
	}
	if _, e = l.view(q, SampleAdmin2, portfolioMapping{}); e == nil {
		t.Fatal("restricted reader")
	}
	q.Search = "DEMO"
	if _, e = l.view(q, SampleAdmin, portfolioMapping{}); e == nil {
		t.Fatal("ambiguous search")
	}
}
