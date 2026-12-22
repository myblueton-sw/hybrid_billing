package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/issuance"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/demoload"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

func TestReplayNet(t *testing.T) {
	var c chargeCandidate
	f := demoload.DatasetFile{ReplayLines: []demoload.ReplayLine{{SKU: "sku", Discount: "0.1"}}}
	in := &c.Envelope.Input
	in.Lines = []rating.Line{{ID: "compute", SKU: "sku"}}
	in.Policy.Rules = []rating.Rule{{}, {ID: "contract-discount", Level: rating.SKU, Key: "sku", Discounts: []rating.Discount{{Percent: "0.1"}}}}
	res := &c.Envelope.Result
	res.Quantum = "0.01"
	res.Total = "766.94"
	res.Charges = []rating.Charge{{Line: "compute", Rule: "contract-discount", Kind: rating.Rated, Amount: "852.16"}, {Rule: "contract-discount", Kind: rating.DiscountCharge, Amount: "-85.22"}}
	rows, discount, ok := replayNet(c, f)
	if !ok || discount != "-85.22" || len(rows) != 1 || rows[0].Amount != "766.94" || res.Charges[0].Amount != "852.16" {
		t.Fatal(rows, discount, ok)
	}
	res.Total = "766.95"
	if _, _, ok := replayNet(c, f); ok {
		t.Fatal("mismatched total")
	}
	res.Total = "766.94"
	res.Charges[1].Rule = "unrelated"
	if _, _, ok := replayNet(c, f); ok {
		t.Fatal("unrelated discount")
	}
	res.Charges[1].Rule = "contract-discount"
	res.Total = "1619.1"
	in.Lines = append(in.Lines, rating.Line{ID: "other", SKU: "sku"})
	res.Charges = append(res.Charges, rating.Charge{Line: "other", Rule: "contract-discount", Kind: rating.Rated, Amount: "852.16"})
	if _, _, ok := replayNet(c, f); ok {
		t.Fatal("ambiguous target")
	}
}

func TestReplayBundle(t *testing.T) {
	c := chargeCandidate{Digest: "sealed"}
	f := demoload.DatasetFile{Period: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), Account: demoload.DemoAccount{Key: "north-aws", Customer: "sample-le-north", ID: "aws"}}
	in := &c.Envelope.Input
	in.Workspace = SampleWorkspace
	in.ID = "focus-2027-01-candidate"
	in.Customer = f.Account.Customer
	in.Normalized.Contract.ContractID = "sample-contract-01"
	in.Normalized.Binding.Contract = "sample-contract-01"
	in.Policy.Rules = []rating.Rule{{ID: "pass"}, {ID: "contract-discount", Level: rating.SKU, Key: "rds", Discounts: []rating.Discount{{Percent: "0.03"}}}}
	r := &c.Envelope.Result
	r.Quantum = "0.01"
	r.Total = "94"
	r.Charges = []rating.Charge{{Kind: rating.Rated, Line: "rds", Rule: "contract-discount", Amount: "100"}, {Kind: rating.PassedAtCost, Rule: "pass", Line: "credit", Amount: "-3"}, {Kind: rating.Rated, Rule: "pass", Line: "free", Amount: "0"}, {Kind: rating.DiscountCharge, Rule: "contract-discount", Amount: "-3"}}
	for _, id := range []string{"rds", "credit", "free"} {
		in.Lines = append(in.Lines, rating.Line{ID: id, SKU: id, Currency: "USD"})
		in.Normalized.Rows = append(in.Normalized.Rows, normalizedRowOrigin{Line: id, Key: normalize.RowKey{Kind: normalize.EventKeys, Key: id}})
		f.ReplayLines = append(f.ReplayLines, demoload.ReplayLine{SKU: id})
	}
	f.ReplayLines[0].Discount = "0.03"
	got := replayBundle(c, f)
	if got.Digest != c.Digest || len(got.Envelope.Result.Charges) != 1 || got.Envelope.Result.Charges[0].Amount != "94" || len(r.Charges) != 4 || len(in.Normalized.Rows) != 3 {
		t.Fatal("bundle reconciliation")
	}
	rows := in.Normalized.Rows
	rows[0], rows[1] = rows[1], rows[0]
	if replayBundle(c, f).Envelope.Input.Lines[0].ID != got.Envelope.Input.Lines[0].ID {
		t.Fatal("unstable source")
	}
	in.Normalized.Rows = rows[:2]
	if replayBundle(c, f).Digest != "" {
		t.Fatal("partial bundle")
	}
	in.Normalized.Rows = rows
	rows[1].Key = rows[0].Key
	if replayBundle(c, f).Digest != "" {
		t.Fatal("duplicate economic source")
	}
}

func TestReplayIssuedAmounts(t *testing.T) {
	r := replayRecipients[0]
	d := financialDraftRecord{Workspace: SampleWorkspace, Digest: strings.Repeat("a", 64), Spec: financialDraftSpec{ID: "test-document"}, Draft: issuance.Draft{ID: "test-document", Customer: r.customer, Contract: r.contract, Currency: "USD", Scale: 2, Total: "11", Lines: []issuance.Line{{Amount: "10"}, {Amount: "1", Tax: true}}}}
	valid := func() bool { return replayIssuedAmounts(d, "test-document", r, "10.00", "1.00", "USD") }
	if !valid() {
		t.Fatal("valid document denied")
	}
	for _, mutate := range []func(*financialDraftRecord){
		func(p *financialDraftRecord) { p.Draft.ID = "other" },
		func(p *financialDraftRecord) { p.Draft.Currency = "EUR" },
		func(p *financialDraftRecord) { p.Draft.Customer = "other" },
		func(p *financialDraftRecord) { p.Draft.Contract = "other" },
		func(p *financialDraftRecord) { p.Workspace = "other" },
		func(p *financialDraftRecord) { p.Digest = "short" },
		func(p *financialDraftRecord) { p.Draft.Total = "11.01" },
		func(p *financialDraftRecord) { p.Draft.Lines = []issuance.Line{{Amount: "11"}} },
	} {
		before := d
		mutate(&d)
		if valid() {
			t.Fatal("accepted unbound invoice")
		}
		d = before
	}
}
