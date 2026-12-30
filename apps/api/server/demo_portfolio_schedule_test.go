package server

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/demoload"
)

func scheduledTestRows() []scheduledInput {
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
	return input
}

func TestScheduledMSP(t *testing.T) {
	input := scheduledTestRows()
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
	scoped := ledgerCommand{Action: "pricing", Version: l.version(), Month: m, Customer: chosen.Owner, Contract: chosen.Contract, Service: chosen.Service, Rate: &zero, PolicyScope: "line", Policy: "usage"}
	scopedPreview, err := l.previewPricing(scoped)
	if err != nil || scopedPreview.Scope != "line" || scopedPreview.Method != "usage" || l.change(scoped, clock) != nil {
		t.Fatal("override", err)
	}
	q := portfolioQuery{Profile: "msp", Month: m, Slice: true, Sources: true, Page: 1}
	scopedView, err := l.view(q, SampleAdmin, portfolioMapping{})
	if err != nil || scopedView.Summary.Charge != scopedPreview.After.Month {
		t.Fatal("projected mismatch", err)
	}
	type count struct{ cents, qty, milli int64 }
	pools := map[string]count{}
	for _, row := range scopedView.Accounts {
		evidence := scopedView.Evidence[row.Account]
		parent := scopedView.SourceAccounts[row.Account]
		sum := pools[parent]
		sum.cents += row.Cost
		sum.qty += row.Facts[0].ConsumedQuantity
		sum.milli += evidence.Used + evidence.SharedUnits
		pools[parent] = sum
	}
	for _, x := range input {
		if x.Month == m && eligibleCycle(x.Provider) && pools[x.Account[5:]] != (count{x.Cents, x.Quantity, x.Quantity * 1000}) {
			t.Fatal("lost amounts", x.Account)
		}
	}
	scoped.Version = l.version()
	scoped.Service = "unassigned"
	if l.change(scoped, clock) == nil {
		t.Fatal("unknown service")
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
	t.Run("customer portal", func(t *testing.T) {
		grant := portalGrant{User: SampleMember, Workspace: SampleWorkspace, Customer: portalCustomer, Recipient: portfolioCustomer(1), Until: clock.Add(time.Hour)}
		if hidden, ok := l.customerGrant(grant, clock); !ok || len(hidden.Documents) != 0 {
			t.Fatal("unpublished document")
		}
		if err := command("publish"); err != nil {
			t.Fatal(err)
		}
		wrong := grant
		wrong.Customer = "C0002"
		if _, ok := l.customerGrant(wrong, clock); ok {
			t.Fatal("other customer")
		}
		shown, ok := l.customerGrant(grant, clock)
		if !ok || len(shown.Documents) != 5 {
			t.Fatal("publication", len(shown.Documents))
		}
		d := shown.Documents[0]
		info := d.sample.allocation
		if info == nil || info.Scope != "line" || info.Method != "usage" || info.Contract != chosen.Contract {
			t.Fatal("missing frozen allocation", info)
		}
		raw, err := invoiceCSV(shown, d, "")
		if err != nil || strings.Contains(string(raw), chosen.Account) || !strings.Contains(string(raw), "Allocated usage") {
			t.Fatal("unsafe or missing evidence")
		}
		c := portalCaseCommand{Document: d.sample.token, ID: "a8415154-4781-45a1-8061-46d746edc918", Kind: "dispute", Topic: "rate"}
		bad := c
		bad.Document = "unpublished"
		if _, ok := l.memberRequest(shown, bad, clock); ok {
			t.Fatal("unpublished case")
		}
		row, ok := l.memberRequest(shown, c, clock)
		if !ok {
			t.Fatal("customer request")
		}
		l.state.Cases = []portalCaseRow{row}
		if _, ok := l.memberRequest(shown, c, clock); ok {
			t.Fatal("duplicate request")
		}
		cmd := ledgerCommand{Action: "correct", Month: m, Account: chosen.Account, Customer: portalCustomer, Topic: "rate", Delta: -25, Version: l.version(), Number: d.Invoice.Number, Digest: d.sample.digest}
		if e := l.change(cmd, clock); e != nil {
			t.Fatal(e)
		}
		pending, ok := l.customerGrant(grant, clock)
		if !ok || len(pending.Documents) != 5 || pending.Documents[0].Invoice.Total != d.Invoice.Total || l.state.Cases[0].Reply != "" {
			t.Fatal("unapproved replacement")
		}
		cmd.Action = "approve"
		cmd.Version = l.version()
		input[0].Digest = cycleDigest("late correction")
		if l.correct(cmd, replayReviewUser, clock) != errSimulationConflict || l.version() != cmd.Version {
			t.Fatal("reissued with changed input")
		}
		input[0].Digest = before
		if l.correct(cmd, SampleAdmin, clock) == nil || l.correct(cmd, replayReviewUser, clock) != nil {
			t.Fatal("approval boundary")
		}
		l = load()
		final, ok := l.customerGrant(grant, clock)
		if !ok || len(final.Documents) != 6 {
			t.Fatal("reissue missing after restart")
		}
		replacement := final.Documents[0]
		if replacement.Replaces != d.Invoice.Number || len(replacement.Invoice.Lines) != 2 || replacement.Invoice.Lines[1].Amount != "-0.25" || l.state.Cases[0].Reply != "reissued" || l.state.Cases[0].Reissued != replacement.Invoice.Number {
			t.Fatal("incorrect adjustment or case")
		}
		c.ID = "70d3a506-e821-4bf6-bc22-dc96ad5a4806"
		c.Kind = "inquiry"
		if _, ok := l.memberRequest(final, c, clock); ok {
			t.Fatal("write on superseded invoice")
		}
		c.Document = replacement.sample.token
		if _, ok := l.memberRequest(final, c, clock); !ok {
			t.Fatal("missing current document")
		}
	})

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

func TestScopedPolicyOrder(t *testing.T) {
	a := customerAssignment{"C0001", "AI", "C0001-01"}
	rules := map[string]string{"service/AI": "equal", "customer/C0001": "usage", "contract/C0001-01": "equal", "line/C0001-01/AI": "usage"}
	for _, expected := range []struct{ scope, method, key string }{
		{"line", "usage", "line/C0001-01/AI"},
		{"contract", "equal", "contract/C0001-01"},
		{"customer", "usage", "customer/C0001"},
		{"service", "equal", "service/AI"},
		{"month", "usage", ""},
	} {
		scope, method := resolvePolicy(a, "usage", rules)
		if scope != expected.scope || method != expected.method {
			t.Fatal(scope, method)
		}
		delete(rules, expected.key)
	}
}

func TestMappedAI(t *testing.T) {
	a := newPortfolioAnalysis(3)
	fact := portfolioFact{portfolioUsage: portfolioUsage{ServiceName: "GPU Compute", BilledCost: 400, SkuId: "nebius-sku", ConsumedQuantity: 2, ConsumedUnit: "Hours"}}
	a.recordMapped(fact, false, "one")
	a.recordMapped(fact, true, "two")
	fact.ServiceName = "Workers"
	a.recordMapped(fact, true, "three")
	fact.ServiceCategory = "AI and Machine Learning"
	a.recordMapped(fact, true, "four")
	if a.AI != 1200 || a.Categories["mapped"].Cost != 800 || a.Categories["model"].Cost != 400 || a.Unattributed != 400 || len(a.GPU) != 2 || a.GPU[1].Allocation != "two" || a.GPU[1].ResourceId != "" {
		t.Fatal(a)
	}

	fact.ServiceName = "GPU Compute"
	a.recordMapped(fact, false, "five")
	fact.Tags = map[string]string{"purpose": "rag"}
	a.recordMapped(fact, true, "six")
	if a.AI != 2000 || a.Unattributed != 400 || a.Categories["accelerator"].Cost != 400 || a.Categories["support"].Cost != 400 || len(a.GPU) != 4 {
		t.Fatal(a)
	}
}

func TestScheduledLedgerReaders(t *testing.T) {
	now := time.Now()
	sim := openSimulation(t.TempDir())
	sim.background = true
	active := session{workspace: SampleWorkspace}
	if _, err := sim.ledger(active, now); err != errLedgerPending {
		t.Fatal("read started a cold rebuild", err)
	}
	sim.pollLedger(0, now)
	original := sim.ledgers[0]
	if original.failure != nil {
		t.Fatal(original.failure)
	}
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	sim.inputs = func() ([]scheduledInput, error) {
		close(started)
		<-release
		return nil, errSimulation
	}
	go func() {
		defer close(done)
		sim.tick(now)
	}()
	<-started
	if !sim.mu.TryLock() {
		close(release)
		<-done
		t.Fatal("reader blocked by archive verification")
	}
	current, err := sim.ledger(active, now)
	if current != original || err != nil {
		t.Error("lost verified snapshot", err)
	}
	original.state.Revision++
	sim.mu.Unlock()
	close(release)
	<-done
	if sim.ledgers[0] != original {
		t.Fatal("newer revision overwritten")
	}
	sim.inputs = func() ([]scheduledInput, error) { return nil, errSimulation }
	sim.refreshLedger(0, now)
	if _, err := sim.ledger(active, now); err == nil || sim.ledgers[0].state.Revision != original.state.Revision {
		t.Fatal("invalid source did not fence reads or lost revision")
	}
}
