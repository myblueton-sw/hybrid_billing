package server

import (
	"testing"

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
