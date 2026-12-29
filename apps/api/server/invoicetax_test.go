package server

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/invoicetax"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

func fixtureTaxBundle(c chargeCandidate) taxBundle {
	in := c.Envelope.Input
	o := in.Normalized
	d := o.Document
	scale := 2
	b := taxBundle{
		Scope:   taxScope{in.Workspace, in.Customer, in.ID, c.Digest, o.Contract.ContractID, o.Contract.Revision, o.Contract.SellerID, d.IssuerLegalEntityID, d.BuyerLegalEntityID, d.Currency},
		Version: "synthetic-1",
		Profile: invoicetax.Profile{Currency: "USD", Scale: &scale, RatePPM: 100000, Rounding: invoicetax.HalfUp, Boundary: invoicetax.PerLine},
		Terms:   []taxTerm{{"2026-10-01", "2026-10-15", invoicetax.Inclusive}, {"2026-10-15", "2026-11-01", invoicetax.Exclusive}},
	}
	for i, l := range in.Lines {
		b.Lines = append(b.Lines, taxLineEvidence{ID: l.ID, RowDigest: o.Rows[i].Digest, Service: l.Service, Category: "compute", Location: "loc", TaxPoint: in.From, Treatment: invoicetax.Taxable, Reason: "fixture", Supplier: supplierTaxEvidence{
			Row: fmt.Sprintf("supplier-%d", i), Currency: "USD", Scale: "2", Placement: "excluded", Source: l.Cost, Net: l.Cost, Tax: "0", Gross: l.Cost, Recovery: "recoverable", PassThrough: "exclude",
		}})
	}
	return b
}

func TestInvoiceTaxEvidence(t *testing.T) {
	f, member, _, _, digest := subjectWorld(t)
	s := f.s
	root := f.as(AdminLogin)
	verifier := root.verifier(f)
	answer, _, err := s.identity.Boundary().Peek(verifier, SampleWorkspace)
	f.must(err)
	restricted, _, err := s.identity.Boundary().Peek(member.verifier(f), SampleWorkspace)
	f.must(err)
	c, err := s.chargeProducer.candidates.financialCandidate(SampleWorkspace, "subject-candidate")
	f.must(err)
	if c.Digest != digest || len(c.Envelope.Input.Lines) != 2 {
		t.Fatal("unexpected fixture")
	}
	preview := func(a gate.Answer, b taxBundle) (taxPreview, error) {
		s.domain.Lock()
		defer s.domain.Unlock()
		return s.invoiceTaxLocked(a, b)
	}
	refuseTax := func(a gate.Answer, b taxBundle) {
		t.Helper()
		got, e := preview(a, b)
		if e != errTaxEvidence || !reflect.DeepEqual(got, taxPreview{}) {
			t.Fatalf("expected empty refusal, got %v", e)
		}
	}
	b := fixtureTaxBundle(c)
	refuseTax(gate.Answer{}, b)
	refuseTax(restricted, b)
	b.Lines[1].TaxPoint = "2026-10-15"
	b.Lines[1].Basis = invoicetax.Exclusive
	first, err := preview(answer, b)
	if err != nil {
		t.Fatal(err)
	}
	var want invoicetax.Amounts
	for _, line := range first.Calculation.Lines {
		if line.ID == b.Lines[0].ID && line.Basis != invoicetax.Inclusive || line.ID == b.Lines[1].ID && line.Basis != invoicetax.Exclusive {
			t.Fatal("term boundary")
		}
		if line.Basis == invoicetax.Inclusive {
			want.Gross += line.QuoteMinor
			want.Net += (line.QuoteMinor*10 + 5) / 11
		} else {
			want.Net += line.QuoteMinor
			want.Gross += line.QuoteMinor + (line.QuoteMinor+5)/10
		}
	}
	want.Tax = want.Gross - want.Net
	if *first.Calculation.Total != want {
		t.Fatal("mixed total", first.Calculation.Total, want)
	}
	*b.Profile.Scale = 1
	b.Lines[0].Service = ""
	b.Terms[0].Basis = ""
	if *first.Evidence.Profile.Scale != 2 || first.Evidence.Lines[0].Service == "" || first.Evidence.Terms[0].Basis == "" {
		t.Fatal("input alias")
	}
	b = fixtureTaxBundle(c)
	b.Lines[0].TaxPoint = "2026-10-31"
	b.Lines[1].Treatment = invoicetax.Pending
	held, err := preview(answer, b)
	if err != nil || held.Calculation.Total != nil || len(held.Calculation.Lines) != 2 {
		t.Fatal("unresolved treatment", err)
	}
	b = fixtureTaxBundle(c)
	b.Terms[0].Basis = ""
	for i := range b.Lines {
		b.Lines[i].Basis = invoicetax.Exclusive
	}
	base, err := preview(answer, b)
	if err != nil {
		t.Fatal("explicit price", err)
	}
	for i := range b.Lines {
		v := &b.Lines[i].Supplier
		v.Placement = "separate"
		v.TaxRow = fmt.Sprintf("tax-%d", i)
		v.SeparateTax = "2"
		v.Tax = "2"
		if v.Net == "10.25" {
			v.Gross = "12.25"
		} else {
			v.Gross = "6.75"
		}
	}
	slices.Reverse(b.Lines)
	changed, err := preview(answer, b)
	if err != nil || !reflect.DeepEqual(base.Calculation, changed.Calculation) {
		t.Fatal("supplier tax changed sales tax", err)
	}
	for name, mutate := range map[string]func(*taxBundle){
		"foreign":        func(b *taxBundle) { b.Scope.Workspace = "foreign" },
		"missing":        func(b *taxBundle) { b.Scope.Candidate = "missing" },
		"stale":          func(b *taxBundle) { b.Scope.Digest = "old" },
		"revision":       func(b *taxBundle) { b.Scope.Revision++ },
		"buyer":          func(b *taxBundle) { b.Scope.Buyer = "payer" },
		"issuer":         func(b *taxBundle) { b.Scope.Issuer = "other" },
		"seller":         func(b *taxBundle) { b.Scope.Seller = "other" },
		"currency":       func(b *taxBundle) { b.Profile.Currency = "EUR" },
		"version":        func(b *taxBundle) { b.Version = "" },
		"prior":          func(b *taxBundle) { b.Lines[0].TaxPoint = "2026-09-30" },
		"next":           func(b *taxBundle) { b.Lines[0].TaxPoint = "2026-11-01" },
		"bad day":        func(b *taxBundle) { b.Lines[0].TaxPoint = "2026-10-32" },
		"ambiguous":      func(b *taxBundle) { b.Terms = append(b.Terms, b.Terms[0]) },
		"gap":            func(b *taxBundle) { b.Terms = b.Terms[1:] },
		"no basis":       func(b *taxBundle) { b.Terms[0].Basis = "" },
		"conflict":       func(b *taxBundle) { b.Lines[0].Basis = invoicetax.Exclusive },
		"service":        func(b *taxBundle) { b.Lines[0].Service = "other" },
		"category":       func(b *taxBundle) { b.Lines[0].Category = "" },
		"location":       func(b *taxBundle) { b.Lines[0].Location = "" },
		"swapped":        func(b *taxBundle) { b.Lines[0].RowDigest = b.Lines[1].RowDigest },
		"duplicate":      func(b *taxBundle) { b.Lines[0] = b.Lines[1] },
		"supplier reuse": func(b *taxBundle) { b.Lines[0].Supplier.Row = b.Lines[1].Supplier.Row },
		"absent":         func(b *taxBundle) { b.Lines = b.Lines[:1] },
	} {
		t.Run(name, func(t *testing.T) {
			bad := fixtureTaxBundle(c)
			mutate(&bad)
			got, e := preview(answer, bad)
			if e != errTaxEvidence || !reflect.DeepEqual(got, taxPreview{}) {
				t.Fatal("bad evidence accepted")
			}
		})
	}
	for name, edit := range map[string]func(*chargeEnvelope){
		"extra total": func(e *chargeEnvelope) { e.Result.Total = "15.01" },
		"monthly":     func(e *chargeEnvelope) { e.Input.Policy.Rules = []rating.Rule{{Type: rating.MonthlyFee}} },
		"precision": func(e *chargeEnvelope) {
			e.Result.Charges = slices.Clone(e.Result.Charges)
			e.Result.Charges[0].Amount = "10.251"
			e.Result.Charges[1].Amount = "4.749"
		},
	} {
		invalid := c.Envelope
		edit(&invalid)
		if got, err := bindInvoiceTax(SampleWorkspace, digest, invalid, fixtureTaxBundle(c)); err != errTaxEvidence || !reflect.DeepEqual(got, taxPreview{}) {
			t.Fatal(name)
		}
	}
	env := c.Envelope
	env.Input.Normalized.Document.PayerID = "other-payer"
	env.Input.Normalized.BillingProfile.PayerID = "other-payer"
	b = fixtureTaxBundle(c)
	if _, err := bindInvoiceTax(SampleWorkspace, digest, env, b); err != nil {
		t.Fatal("buyer and payer", err)
	}
	b.Scope.Buyer = "other-payer"
	if _, err := bindInvoiceTax(SampleWorkspace, digest, env, b); err != errTaxEvidence {
		t.Fatal("payer substituted")
	}
	other, _, err := s.identity.Boundary().Peek(f.as(Admin2Login).verifier(f), SampleWorkspace)
	f.must(err)
	if _, err := preview(other, fixtureTaxBundle(c)); err != nil {
		t.Fatal("control access", err)
	}
	f.must(s.admin.RevokeGrant("candidate-"+SampleAdmin2, 1))
	if s.identity.Boundary().Recheck(other) != nil || s.financialChargeBoundary("financial_charge.review", &commands.Call{Answer: other, Client: ConsoleClient}) != "" {
		t.Fatal("revocation must isolate cost access")
	}
	refuseTax(other, fixtureTaxBundle(c))
	f.must(s.identity.Boundary().EndSession(verifier))
	refuseTax(answer, fixtureTaxBundle(c))
}
