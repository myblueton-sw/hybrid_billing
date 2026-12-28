package server

import (
	"fmt"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/demoload"
)

func TestScheduledMSP(t *testing.T) {
	var input []scheduledInput
	for _, p := range demoload.FocusProfiles() {
		for i := 1; i <= 2; i++ {
			for h, month := range portfolioPeriods {
				cents := int64(100003 + h*21 + i)
				if p.ID == "coreweave" {
					cents = 0
				}
				input = append(input, scheduledInput{Provider: p.ID, Account: fmt.Sprintf("demo-%s-%02d", p.ID, i), Month: month, Cents: cents, Quantity: 1237, ConsumedUnit: "hours", ServiceName: "test", Digest: cycleDigest(len(input))})
			}
		}
	}
	if _, e := scheduledExport(input[1:]); e == nil {
		t.Fatal("accepted incomplete source")
	}
	duplicate := append([]scheduledInput(nil), input...)
	duplicate[0] = duplicate[1]
	if _, e := scheduledExport(duplicate); e == nil {
		t.Fatal("accepted duplicate")
	}
	dir := t.TempDir()
	clock := time.Date(2026, 3, 4, 0, 0, 0, 0, time.UTC)
	load := func() *sampleLedger {
		s := openSimulation(dir)
		s.inputs = func() ([]scheduledInput, error) { return input, nil }
		s.pollLedger(0, clock)
		if s.ledgers[0].failure != nil {
			t.Fatal("ledger unavailable")
		}
		return s.ledgers[0]
	}
	l := load()
	for h, month := range portfolioPeriods {
		v, e := l.view(portfolioQuery{Profile: "msp", Month: month, Slice: true, Account: "aws-01", Page: 1, Sources: true}, SampleAdmin, portfolioMapping{})
		if e != nil || v.Summary.Cost != int64(100004+h*21) || v.AccountCount <= 1 || len(v.Other) != 0 {
			t.Fatal("source filter", month, e)
		}
		var quantity int64
		for _, a := range v.Accounts {
			if v.SourceAccounts[a.Account] != "aws-01" {
				t.Fatal("wrong source")
			}
			quantity += a.Facts[0].ConsumedQuantity
		}
		if quantity != 1237 {
			t.Fatal("lost units")
		}
	}
	m := portfolioPeriods[0]
	beforeVersion := l.version()
	chosen := l.export.Sources[0]
	rateDraft := 21
	proposal := ledgerCommand{Action: "preview-pricing", Version: beforeVersion, Month: portfolioPeriods[3], Customer: chosen.Owner, Contract: chosen.Contract, Rate: &rateDraft, Policy: "equal"}
	comparison, err := l.previewPricing(proposal)
	if err != nil || comparison.After.Contract == comparison.Before.Contract || l.version() != beforeVersion || len(l.state.Rates) != 0 || len(l.state.Policies) != 0 {
		t.Fatal("preview changed ledger or returned no change", err)
	}
	mismatch := proposal
	mismatch.Customer = "C0002"
	if _, err = l.previewPricing(mismatch); err == nil {
		t.Fatal("cross-customer preview")
	}
	proposal.Action = "pricing"
	if l.change(proposal, clock) != nil {
		t.Fatal("combined save")
	}
	if _, err = l.previewPricing(proposal); err != errSimulationConflict {
		t.Fatal("stale preview")
	}
	l = load()
	saved, err := l.freeze(3, clock)
	var expected pricingTotals
	for _, bill := range saved.Bills {
		expected.Month += bill.Charge
		if bill.Customer == chosen.Owner {
			expected.Customer = bill.Charge
			for _, line := range bill.Lines {
				if line.Contract == chosen.Contract {
					expected.Contract += line.Charge
				}
			}
		}
	}
	if err != nil || expected != comparison.After {
		t.Fatal("saved charges", err, expected, comparison)
	}
	practice := *l
	practice.state.Practice = true
	if practice.numberStart(3) == l.numberStart(3) || practice.numberStart(2) != l.numberStart(2) {
		t.Fatal("practice series")
	}

	zero, high := 0, 101
	policy := ledgerCommand{Action: "policy", Month: m, Policy: "equal", Version: l.version()}
	if l.change(policy, clock) != nil || l.change(policy, clock) != errSimulationConflict || l.policy(portfolioPeriods[1]) != "usage" {
		t.Fatal("policy version or month")
	}
	rate := ledgerCommand{Action: "rate", Month: m, Customer: "C0001", Contract: "C0001-01", Version: l.version()}
	if l.change(rate, clock) == nil {
		t.Fatal("missing rate")
	}
	rate.Rate = &high
	if l.change(rate, clock) == nil {
		t.Fatal("invalid rate")
	}
	rate.Rate = &zero
	rate.Customer = "C0002"
	if l.change(rate, clock) == nil {
		t.Fatal("wrong owner")
	}
	rate.Customer = "C0001"
	if l.change(rate, clock) != nil || l.percent(m, "C0001-01") != 0 || l.percent(m, "C0001-02") == 0 {
		t.Fatal("rate scope")
	}
	first := l.export.Sources[0]
	for _, other := range l.export.Sources[1:] {
		if other.Parent == first.Parent {
			if l.change(ledgerCommand{Action: "map", Month: m, Version: l.version(), Account: first.Account, Customer: other.Owner, Service: other.Service, Contract: other.Contract}, clock) == nil {
				t.Fatal("duplicate recipient")
			}
			break
		}
	}
	command := func(action string) error {
		return l.change(ledgerCommand{Month: portfolioPeriods[0], Action: action, Version: l.version()}, clock)
	}
	if command("close") == nil || command("settle") != nil || command("split") == nil || command("issue") == nil {
		t.Fatal("settlement order")
	}
	proposal.Version = l.version()
	proposal.Month = m
	if _, err = l.previewPricing(proposal); err != errSimulationConflict || l.change(proposal, clock) != errSimulationConflict {
		t.Fatal("settled price change")
	}
	policy.Policy = "usage"
	policy.Version = l.version()
	if l.change(policy, clock) != errSimulationConflict {
		t.Fatal("settled policy change")
	}
	before := input[0].Digest
	input[0].Digest = cycleDigest("late")
	if command("close") == nil {
		t.Fatal("changed receipt")
	}
	input[0].Digest = before
	if command("close") != nil || command("close") == nil || command("split") != nil || command("split") == nil {
		t.Fatal("close and issue guard")
	}
	v := l.version()
	l = load()
	month := l.state.Months[portfolioPeriods[0]]
	if l.policy(m) != "equal" || l.percent(m, "C0001-01") != 0 || l.version() != v || month.Locked == nil || month.Final == nil || len(month.Documents) != 6000 || len(month.Bills) != 1000 {
		t.Fatal("restart")
	}
}

func TestMeterAttribution(t *testing.T) {
	v := scheduledInput{Account: "demo-a", Provider: "x", ServiceName: "DB", ConsumedUnit: "h", Quantity: 10, Cents: 1001}
	rows := []*sampleReceipt{{Provider: "x", Parent: "a", Owner: "C0001", Account: "one"}, {Provider: "x", Parent: "a", Owner: "C0002", Account: "two"}}
	events := []meterReading{{"demo-a", "DB", "h", "", "C0002", 6000, false}, {"demo-a", "DB", "h", "sub-one", "", 2000, false}, {"demo-a", "DB", "h", "", "", 2000, true}}
	if allocateMeters(v, rows, events, 0, "sample") != nil {
		t.Fatal("attribution")
	}
	a, b := rows[0].Meters[0], rows[1].Meters[0]
	if a.Direct != 200 || b.Direct != 601 || a.Usage.Cost != 50 || b.Usage.Cost != 150 || a.Equal.Cost != 100 || b.Equal.Cost != 100 || a.Usage.Milli != 500 || b.Usage.Milli != 1500 {
		t.Fatal(a, b)
	}
	for _, change := range []func(*meterReading){
		func(x *meterReading) { x.Linked = "sub-one" },
		func(x *meterReading) { x.Tag = "C0001" },
		func(x *meterReading) { x.Tag = "" },
		func(x *meterReading) { x.Unit = "GB" },
		func(x *meterReading) { x.Parent = "other" },
		func(x *meterReading) { x.Product = "GPU" },
		func(x *meterReading) { x.Used-- },
	} {
		copy := append([]meterReading(nil), events...)
		change(&copy[0])
		if allocateMeters(v, rows, copy, 0, "sample") == nil {
			t.Fatal("unmatched reading")
		}
	}
	got, e := meterParts(1e12, []int64{9e14, 1e14})
	if e != nil || got[0] != 9e11 || got[1] != 1e11 {
		t.Fatal(got, e)
	}
}
