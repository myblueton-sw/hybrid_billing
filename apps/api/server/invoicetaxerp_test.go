package server

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/erpledger"
	"github.com/myblueton-sw/hybrid_billing/modules/invoicetax"
)

func erpTaxBundle(c chargeCandidate, b financialDocumentBasis) taxBundle {
	v := fixtureTaxBundle(c)
	v.ERP, v.Jurisdiction = true, "fixture"
	if fee, ok := monthlyCharge(c); ok {
		in := c.Envelope.Input
		v.Lines = append(v.Lines, taxLineEvidence{ID: monthlyDocumentLine, Service: fee.Rule, RowDigest: monthlySource(in.Workspace, in.Normalized.Contract.ContractID, in.Normalized.Binding.Period), Category: "fee", Location: "loc", TaxPoint: in.From, Treatment: invoicetax.Taxable, Reason: "fee"})
	}
	for i := range v.Lines {
		e := &v.Lines[i]
		e.Jurisdiction = v.Jurisdiction
		for _, l := range b.Lines {
			if l.Line == e.ID {
				e.ERPProduct, e.ERPUnit, e.ERPQuantity, e.ERPCode = l.Product, l.Unit, l.Quantity, l.TaxCode
			}
		}
	}
	return v
}

func setERPAmounts(b *financialDocumentBasis, v taxPreview) {
	b.ExpectedNet, b.ExpectedTax, b.TaxGross = selfAmount(v.Calculation.Total.Net), selfAmount(v.Calculation.Total.Tax), selfAmount(v.Calculation.Total.Gross)
	for i, l := range b.Lines {
		for _, r := range v.Calculation.Lines {
			if l.Line == r.ID {
				b.Lines[i].Tax = selfAmount(r.Split.Tax)
			}
		}
	}
}

func taxDocumentWorld(t *testing.T) (documentWorld, *taxFixture) {
	t.Helper()
	w := explicitDocumentWorld(t)
	s := w.f.s
	s.documentERP = w.a
	b := w.basis
	c, err := s.chargeProducer.candidates.financialCandidate(SampleWorkspace, b.Candidate)
	w.f.must(err)
	h := &taxFixture{w: w.f, reader: w.consumer.verifier(w.f), decider: w.actors[AdminLogin].verifier(w.f), terms: erpTaxBundle(c, b), revision: 1, op: taxOperation{Request: b.Request, ChargeDigest: b.RequestDigest, Revision: 1}, dir: filepath.Join(t.TempDir(), "book")}
	if _, err := s.openTaxFreeze(h.dir, nil); err == nil {
		t.Fatal("missing resolver")
	}
	if _, err := w.prepare("failed-open"); err == nil || len(w.a.owners) != 0 {
		t.Fatal("open bypass")
	}
	h.open(t)
	w.f.must(h.book.close())
	if _, err := s.openTaxFreeze(h.dir, nil); err == nil {
		t.Fatal("reopen without resolver")
	}
	if _, err := w.prepare("failed-reopen"); err == nil || len(w.a.owners) != 0 {
		t.Fatal("reopen bypass")
	}
	h.open(t)
	t.Cleanup(func() { h.book.close() })
	if _, err := w.prepare("legacy"); err == nil {
		t.Fatal("legacy bypass")
	}
	r := h.call(t, h.reader, "prepare", "", "pending")
	r = h.call(t, h.decider, "confirm", r.Digest, "approved")
	if _, err := w.prepare("legacy"); err == nil {
		t.Fatal("legacy approval")
	}
	self := financialIssuanceSource{Workspace: b.Workspace, FinalRequest: b.Request, FinalDigest: b.RequestDigest, CandidateDigest: c.Digest, BillingProfile: c.Envelope.Input.Normalized.BillingProfile, Document: b.Document, Scale: 2}
	self.Subject.Currency = "USD"
	self.Rows, _, err = selfRows(c, nil)
	w.f.must(err)
	if err := inputAuthorityAs(w.f, w.consumer, func() error { return s.bindSelfTax(&self, SampleAdmin2) }); err == nil {
		t.Fatal("ERP receipt used for self")
	}
	b.ID = "tax-document"
	setERPAmounts(&b, r.Snapshot.Preview)
	build := func() (financialDocumentBasis, error) {
		var got financialDocumentBasis
		err := inputAuthorityAs(w.f, w.consumer, func() error {
			var e error
			got, e = w.a.buildDocumentPacketLocked(SampleWorkspace, b.ID, SampleAdmin2, packetJSON(t, packetFromBasis(b)))
			return e
		})
		return got, err
	}
	b.Lines[0].Tax, b.Lines[1].Tax = b.Lines[1].Tax, b.Lines[0].Tax
	if _, err := build(); err == nil {
		t.Fatal("equal-total tampering")
	}
	setERPAmounts(&b, r.Snapshot.Preview)
	b, err = build()
	w.f.must(err)
	if b.TaxApproval != r.Digest || b.TaxGross != "15" {
		t.Fatal("binding")
	}
	w.f.must(inputAuthorityAs(w.f, w.consumer, func() error {
		proposal, e := w.a.proposeDocumentLocked(b, SampleAdmin2, "Approved tax evidence")
		w.digest = proposal.Review.Digest
		return e
	}))
	w.f.must(inputAuthorityAs(w.f, w.actors[Admin3Login], func() error {
		_, e := w.a.decideDocumentLocked(SampleWorkspace, b.ID, w.digest, SampleAdmin3, "Verified split", false)
		return e
	}))
	w.basis = b
	return w, h
}
func TestInvoiceTaxERPJourney(t *testing.T) {
	w, h := taxDocumentWorld(t)
	h.terms.ERP = false
	if _, err := w.prepare("key"); err == nil || len(w.a.owners) != 0 {
		t.Fatal("route change")
	}
	h.terms.ERP = true
	h.revision++
	if _, err := w.prepare("key"); err == nil || len(w.a.owners) != 0 {
		t.Fatal("stale")
	}
	h.revision--
	w.a.afterPrepare = func() error { return errFinancialERPUncertain }
	if _, err := w.prepare("key"); err != errFinancialERPUncertain || len(w.a.owners) != 1 {
		t.Fatal("missing uncertain preparation", err)
	}
	w.a.afterPrepare = nil
	if _, err := w.prepare("other"); err == nil || len(w.a.owners) != 1 {
		t.Fatal("pending duplicate")
	}
	got, err := w.prepare("key")
	w.f.must(err)
	if got.State != erpledger.StatePrepared || got.Total.Net != "13.64" || got.Total.Tax != "1.36" || got.Submission.TaxApproval != w.basis.TaxApproval || got.Submission.TaxGross != "15" || got.Submission.TaxBinding == "" {
		t.Fatal(got.Total)
	}
	again, err := w.prepare("key")
	if err != nil || again.Digest != got.Digest {
		t.Fatal("retry", err)
	}
	if _, err := w.prepare("different"); err == nil || len(w.a.owners) != 1 {
		t.Fatal("duplicate")
	}
}

func testERPExplicitSplit(t *testing.T, b financialDocumentBasis, c chargeCandidate, s approvals.Subject, ev taxBundle) taxPreview {
	t.Helper()
	v, err := bindTaxQuotes(b.Workspace, c.Digest, c.Envelope, ev, b.Adjustment)
	if err != nil || v.Calculation.Total == nil {
		t.Fatal("quote", err)
	}
	setERPAmounts(&b, v)
	b.TaxApproval = strings.Repeat("a", 64)
	if _, _, err := documentSubmission(b, c, s, "legacy"); err == nil {
		t.Fatal("legacy conversion")
	}
	sub, total, err := documentWithTax(b, c, s, "key", &v)
	if err != nil || len(sub.Lines) != len(b.Lines) || !sameAmount(total.Net, b.ExpectedNet) || !sameAmount(total.Tax, b.ExpectedTax) {
		t.Fatal("split", err, total)
	}
	wrong := s
	wrong.Amount = "999"
	if _, _, err := documentWithTax(b, c, wrong, "key", &v); err == nil {
		t.Fatal("quote total")
	}
	if b.Adjustment != nil {
		bad := cloneDocumentValue(t, b)
		bad.Adjustment.Total = "999"
		if _, _, err := documentWithTax(bad, c, s, "key", &v); err == nil {
			t.Fatal("adjusted total")
		}
	}
	b.Connection.Connection.Scale = 3
	if _, _, err := documentWithTax(b, c, s, "key", &v); err == nil {
		t.Fatal("scale")
	}
	return v
}

func TestInvoiceTaxERPMixedAndAdjusted(t *testing.T) {
	b, c, s := documentFixtureValues(t)
	for i := range c.Envelope.Result.Charges {
		c.Envelope.Result.Charges[i].Amount = "110"
	}
	c.Envelope.Result.Total, s.Amount = "220", "220"
	ev := erpTaxBundle(c, b)
	ev.Terms[0].Basis = ""
	ev.Lines[0].Basis, ev.Lines[1].Basis = invoicetax.Inclusive, invoicetax.Exclusive
	v := testERPExplicitSplit(t, b, c, s, ev)
	if *v.Calculation.Total != (invoicetax.Amounts{Net: 21000, Tax: 2100, Gross: 23100}) {
		t.Fatal(v.Calculation.Total)
	}
	b.Adjustment = &adjustmentProof{ID: "edit", Subject: strings.Repeat("b", 64), Run: b.Candidate, Digest: c.Digest, Currency: "USD", Total: "210", Lines: []adjustmentLineProof{{ev.Lines[0].ID, "110", "110"}, {ev.Lines[1].ID, "110", "100"}}}
	v = testERPExplicitSplit(t, b, c, s, ev)
	if v.AdjustmentDigest == "" || v.Calculation.Total.Net != 20000 || v.Calculation.Total.Gross != 22000 {
		t.Fatal(v.Calculation.Total)
	}
	b.TaxApproval = strings.Repeat("a", 64)
	setERPAmounts(&b, v)
	b.Adjustment.Subject = strings.Repeat("c", 64)
	if _, _, err := documentWithTax(b, c, s, "key", &v); err == nil {
		t.Fatal("proof")
	}
	ev.Lines[0].Basis = ""
	blocked, err := bindTaxQuotes(b.Workspace, c.Digest, c.Envelope, ev, nil)
	if err == nil && blocked.Calculation.Total != nil {
		t.Fatal("unresolved")
	}
}

func TestInvoiceTaxERPDiscountAndHold(t *testing.T) {
	b, c, s := documentFixtureValues(t)
	ev := erpTaxBundle(c, b)
	offer := discountedTaxBundle(c)
	ev.Discounts = offer.Discounts
	for i := range ev.Lines {
		ev.Lines[i].DiscountID = "offer"
	}
	v := testERPExplicitSplit(t, b, c, s, ev)
	if v.Calculation.Total.Gross != 1350 || len(v.Allocations) != 2 {
		t.Fatal("discount")
	}
	b.TaxApproval = strings.Repeat("a", 64)
	setERPAmounts(&b, v)
	for _, change := range []func(*taxPreview){
		func(v *taxPreview) { v.Allocations[0].OriginalMinor++ },
		func(v *taxPreview) { v.Allocations[0].AdjustedMinor++ },
		func(v *taxPreview) { v.Calculation.Lines[0].Split = nil },
		func(v *taxPreview) { v.Calculation.Lines[0].ID = v.Calculation.Lines[1].ID },
		func(v *taxPreview) { v.Evidence.Lines[0].ERPCode = "different" },
		func(v *taxPreview) { v.Evidence.Lines[0].ERPQuantity = "7" },
		func(v *taxPreview) { v.Evidence.ERP = false },
	} {
		bad := cloneDocumentValue(t, v)
		change(&bad)
		if _, _, err := documentWithTax(b, c, s, "bad", &bad); err == nil {
			t.Fatal("inconsistent split")
		}
	}
	ev = erpTaxBundle(c, b)
	ev.Lines[0].Jurisdiction = "elsewhere"
	if _, err := bindTaxQuotes(b.Workspace, c.Digest, c.Envelope, ev, nil); err == nil {
		t.Fatal("foreign jurisdiction")
	}
	ev.Lines[0].Jurisdiction = ev.Jurisdiction
	ev.Lines[0].Treatment = invoicetax.Pending
	held, err := bindTaxQuotes(b.Workspace, c.Digest, c.Envelope, ev, nil)
	if err != nil || held.Calculation.Total != nil {
		t.Fatal("missing hold", err)
	}
	if _, _, err := documentWithTax(b, c, s, "pending", &held); err == nil {
		t.Fatal("pending submitted")
	}
}

func TestInvoiceTaxERPHostBoundary(t *testing.T) {
	for _, s := range []*Server{{bootWorkspace: SampleWorkspace}, {cfg: Config{Seed: SeedSample}}, {cfg: Config{Seed: SeedSample}, bootWorkspace: SampleWorkspace, checkpoint: &demoCheckpoint{}}} {
		if _, err := s.openTaxFreeze(t.TempDir(), (&taxFixture{}).resolve); err == nil || s.taxBook != nil {
			t.Fatal("ineligible host")
		}
	}
}
