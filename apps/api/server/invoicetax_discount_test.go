package server

import (
	"reflect"
	"slices"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/invoicetax"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

func TestInvoiceTaxDiscount(t *testing.T) {
	f, member, _, _, digest := subjectWorld(t)
	s := f.s
	root, _, err := s.identity.Boundary().Peek(f.as(AdminLogin).verifier(f), SampleWorkspace)
	f.must(err)
	denied, _, err := s.identity.Boundary().Peek(member.verifier(f), SampleWorkspace)
	f.must(err)
	c, err := s.chargeProducer.candidates.financialCandidate(SampleWorkspace, "subject-candidate")
	f.must(err)
	setupBundle := func() taxBundle {
		b := fixtureTaxBundle(c)
		b.Jurisdiction = "test"
		for i := range b.Lines {
			b.Lines[i].Jurisdiction = b.Jurisdiction
			b.Lines[i].DiscountID = "offer"
		}
		b.Discounts = []invoicetax.Discount{{
			ID: "offer", Kind: "discount", Rule: invoicetax.Proportional, AmountMinor: 150,
			Scope:    invoicetax.DiscountScope{DocumentID: digest, Jurisdiction: b.Jurisdiction, Version: b.Version},
			Currency: "USD", Scale: "2", RatePPM: b.Profile.RatePPM, Boundary: b.Profile.Boundary, Basis: invoicetax.Inclusive, Treatment: invoicetax.Taxable,
		}}
		return b
	}
	run := func(a gate.Answer, b taxBundle) (taxPreview, error) {
		s.domain.Lock()
		defer s.domain.Unlock()
		return s.invoiceTaxLocked(a, b)
	}
	b := setupBundle()
	got, err := run(root, b)
	if err != nil || got.Calculation.Total == nil || got.Calculation.Total.Gross != 1350 || len(got.Allocations) != 2 {
		t.Fatal("discounted preview", err)
	}
	var total int64
	for i, a := range got.Allocations {
		l := got.Calculation.Lines[i]
		if a.LineID != l.ID || a.AdjustedMinor != l.Split.Gross || got.RatedCosts[l.ID] == "" {
			t.Fatal(a)
		}
		total += a.OriginalMinor
	}
	if total != 1500 || got.Allocations[0].ShareMinor+got.Allocations[1].ShareMinor != 150 {
		t.Fatal(got.Allocations)
	}
	b.Discounts[0].AmountMinor++
	if got.Evidence.Discounts[0].AmountMinor != 150 {
		t.Fatal("evidence alias")
	}
	for name, change := range map[string]func(*taxBundle){
		"workspace":    func(b *taxBundle) { b.Scope.Workspace = "foreign" },
		"document":     func(b *taxBundle) { b.Discounts[0].Scope.DocumentID = "foreign" },
		"stale":        func(b *taxBundle) { b.Version = "v2" },
		"jurisdiction": func(b *taxBundle) { b.Lines[0].Jurisdiction = "other" },
		"unassigned":   func(b *taxBundle) { b.Discounts = nil },
		"extra":        func(b *taxBundle) { b.Discounts = append(b.Discounts, b.Discounts[0], b.Discounts[0]) },
		"excess":       func(b *taxBundle) { b.Discounts[0].AmountMinor = 1501 },
		"basis":        func(b *taxBundle) { b.Lines[0].TaxPoint = "2026-10-31" },
	} {
		t.Run(name, func(t *testing.T) {
			bad := setupBundle()
			change(&bad)
			if out, e := run(root, bad); e != errTaxEvidence || !reflect.DeepEqual(out, taxPreview{}) {
				t.Fatal("partial or missing refusal")
			}
		})
	}
	if out, e := run(denied, setupBundle()); e != errTaxEvidence || !reflect.DeepEqual(out, taxPreview{}) {
		t.Fatal("unauthorized discount")
	}
	env := c.Envelope
	if _, e := bindInvoiceTax(SampleWorkspace, digest, env, setupBundle()); e != nil {
		t.Fatal("baseline", e)
	}
	env.Input.Policy.Rules = slices.Clone(env.Input.Policy.Rules)
	env.Input.Policy.Rules[0].Discounts = []rating.Discount{{Fixed: "1"}}
	if _, e := bindInvoiceTax(SampleWorkspace, digest, env, setupBundle()); e != errTaxEvidence {
		t.Fatal("stacked rule discount")
	}
	env = c.Envelope
	env.Result.Charges = slices.Clone(env.Result.Charges)
	env.Result.Charges[0].Kind = rating.DiscountCharge
	if _, e := bindInvoiceTax(SampleWorkspace, digest, env, setupBundle()); e != errTaxEvidence {
		t.Fatal("stacked discount charge")
	}
}
