package erpledger

import (
	"errors"
	"strings"
	"testing"
)

func TestApprovedTaxPreparation(t *testing.T) {
	f := newFixture(t)
	c := apiConnection("usd")
	c.Currency, c.Scale = "USD", 2
	f.connect(t, c)
	actor := human("author")
	sub := invoice("packet", "usd", line("a", "source-a", "100"), line("b", "source-b", "110"))
	sub.Lines[0].Tax, sub.Lines[1].Tax = "10", "11"
	sub.TaxCandidate, sub.TaxApproval, sub.TaxGross = strings.Repeat("a", 64), strings.Repeat("b", 64), "231"
	seal := func(s Submission) Submission { s.TaxBinding = TaxBinding("w1", s); return s }
	sub = seal(sub)
	deny := func(s Submission) {
		t.Helper()
		if _, err := f.r.CheckPreparation("w1", s, actor); err == nil {
			t.Fatal("check accepted")
		}
		if _, err := f.r.Prepare("w1", s, actor); err == nil {
			t.Fatal("prepare accepted")
		}
	}
	bad := sub
	bad.Lines = append([]Line(nil), sub.Lines...)
	bad.Lines[0].Tax, bad.Lines[1].Tax = "11", "10"
	deny(bad)
	bad = sub
	bad.TaxGross = "220"
	deny(seal(bad))
	bad = sub
	bad.TaxBinding = TaxBinding("other", sub)
	deny(bad)
	bad = sub
	bad.Connection = "api"
	deny(seal(bad))
	checked := must(f.r.CheckPreparation("w1", sub, actor))
	got := must(f.r.Prepare("w1", sub, actor))
	if checked.Total != got.Total || got.Total.Net != "210.00" || got.Total.Tax != "21.00" || must(f.r.Prepare("w1", sub, actor)).Digest != got.Digest {
		t.Fatal("totals or replay")
	}
	bad = sub
	bad.TaxApproval = strings.Repeat("c", 64)
	if _, err := f.r.Prepare("w1", seal(bad), actor); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	bad.Key = "another"
	deny(seal(bad))
}
