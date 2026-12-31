package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"testing"
)

func TestDemoInvoiceNettedSource(t *testing.T) {
	var c chargeCandidate
	c.Digest = "sealed"
	in, r := &c.Envelope.Input, &c.Envelope.Result
	in.Profile = candidateProfile()
	in.Profile.InputScale = 18
	in.Profile.ResultScale = 18
	in.SourceMode, in.Workspace, in.ID = "synthetic", SampleWorkspace, "run"
	r.Currency = "USD"
	for _, id := range []string{"a", "b", "c"} {
		in.Lines = append(in.Lines, rating.Line{ID: id, Usage: "meter", SKU: "plan", Cost: "1.000012", Quantity: "0.5", Currency: "USD"})
		in.Normalized.Rows = append(in.Normalized.Rows, normalizedRowOrigin{Line: id, Key: normalize.RowKey{Kind: normalize.EventKeys, Key: id}})
	}
	r.Netted = []rating.Netted{{Line: "b", Into: "a"}, {Line: "c", Into: "a"}}
	r.Charges = []rating.Charge{{Kind: rating.Rated, Line: "a", Amount: "3"}}
	r.Total = "3"
	got := demoNetted(c)
	p := got.Envelope.Input
	if got.Digest != c.Digest || len(p.Lines) != 1 || p.Lines[0].Cost != "3.000036" || p.Lines[0].Quantity != "1.5" || len(p.Normalized.Rows) != 1 || p.Normalized.Rows[0].Line != "a" || in.Lines[0].Cost != "1.000012" || len(in.Normalized.Rows) != 3 || got.Envelope.Result.Total != "3" {
		t.Fatal("source conservation")
	}
	in.Lines[1].Cost = ""
	if v := demoNetted(c); v.Digest == "" || v.Envelope.Input.Lines[0].Cost != "" {
		t.Fatal("missing cost")
	}
	in.Lines[1].SKU = "other"
	if demoNetted(c).Digest != "" {
		t.Fatal("unrelated SKU")
	}
	in.Lines[1].SKU = "plan"
	r.Netted[1].Line = "b"
	if demoNetted(c).Digest != "" {
		t.Fatal("duplicate edge")
	}
	r.Netted[1].Line = "c"
	r.Excluded = []rating.Excluded{{Line: "c"}}
	if demoNetted(c).Digest != "" {
		t.Fatal("excluded")
	}
}
