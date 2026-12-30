package server

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/invoicetax"
	"github.com/myblueton-sw/hybrid_billing/modules/issuance"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
)

func prepareSelfTax(t *testing.T, f world, id, hash string, discount bool) *taxFixture {
	t.Helper()
	c, err := f.s.chargeProducer.candidates.financialCandidate(SampleWorkspace, "subject-candidate")
	f.must(err)
	b := fixtureTaxBundle(c)
	region, _ := selfRegion(f.s.sampleCurrency())
	b.Profile.Currency, b.Profile.Scale = region.Currency, &region.Scale
	if f.s.automation != nil {
		switch region.Currency {
		case "USD":
			b.Profile.RatePPM = 82500
		case "AED":
			b.Profile.RatePPM = 50000
		case "SAR":
			b.Profile.RatePPM = 150000
		}
	}
	b.Jurisdiction = region.Code
	if region.Code == "US" {
		b.Jurisdiction = "US-CA-SF"
	}
	for i := range b.Lines {
		b.Lines[i].Jurisdiction = b.Jurisdiction
		b.Lines[i].Supplier.Currency = region.Currency
		if region.Scale == 0 {
			b.Lines[i].Supplier.Scale = "0"
		}
	}
	h := &taxFixture{w: f, reader: f.as(Admin2Login).verifier(f), decider: f.as(AdminLogin).verifier(f), terms: b, revision: 1, op: taxOperation{Request: id, ChargeDigest: hash, Revision: 1}, dir: filepath.Join(t.TempDir(), "ledger")}
	check := func(a actor, ok bool) {
		t.Helper()
		err := inputAuthorityAs(f, a, func() error { _, err := f.s.selfChargeSource(SampleWorkspace, id, hash, f.s.answer.User()); return err })
		if (err == nil) != ok {
			t.Fatal("source admission", ok, err)
		}
	}
	if f.s.cfg.InvoiceEvidenceDir != "" {
		h.book = f.s.taxBook
		h.storeEvidence(t)
		fields := map[string]string{"action": "prepare", "revision": "1", "charge_digest": hash}
		prepared := f.run(f.as(Admin2Login), "invoice_tax.freeze", id, fields)
		f.ok(t, "runtime tax preparation", prepared, "pending", "")
		fields["action"], fields["expected_digest"] = "confirm", field(prepared, "digest")
		f.ok(t, "runtime tax approval", f.run(f.as(AdminLogin), "invoice_tax.freeze", id, fields), "approved", "")
		grantSelfTaxReaders(t, f)
		return h
	}
	if _, err := f.s.openTaxFreeze(h.dir, nil); err == nil {
		t.Fatal("missing resolver")
	}
	check(f.as(AdminLogin), false)
	h.open(t)
	t.Cleanup(func() { h.book.close() })
	check(f.as(AdminLogin), false)
	d := h.call(t, h.reader, "prepare", "", "pending")
	check(f.as(AdminLogin), false)
	h.call(t, h.decider, "confirm", d.Digest, "approved")
	check(f.as(AdminLogin), true)
	check(f.as(MemberLogin), false)
	f.must(h.book.close())
	check(f.as(AdminLogin), false)
	if _, err := f.s.openTaxFreeze(t.TempDir(), h.resolve); err == nil {
		t.Fatal("directory switch")
	}
	h.open(t)
	check(f.as(AdminLogin), true)
	h.revision, h.op.Revision = 2, 2
	if discount {
		h.terms = discountedTaxBundle(c)
		h.terms.Jurisdiction = b.Jurisdiction
		for i := range h.terms.Lines {
			h.terms.Lines[i].Jurisdiction = b.Jurisdiction
		}
		h.terms.Discounts[0].Scope.Jurisdiction = b.Jurisdiction
	}
	latest := h.call(t, h.reader, "prepare", "", "pending")
	check(f.as(AdminLogin), false)
	if _, err := (taxDetails{f.s}).Detail(SampleWorkspace, d.Digest); err == nil {
		t.Fatal("superseded receipt")
	}
	h.call(t, h.decider, "confirm", latest.Digest, "approved")
	grantSelfTaxReaders(t, f)
	return h
}

func grantSelfTaxReaders(t *testing.T, f world) {
	t.Helper()
	for _, user := range []string{SampleMember, "journey-draft-reviewer"} {
		for _, g := range f.s.admin.Grants() {
			if g.SubjectID != SampleAdmin || g.Terms.Kind != approvalKind && g.Terms.Kind != candidateKind {
				continue
			}
			now := f.s.clock()
			f.must(f.s.admin.AddGrant(gate.Grant{ID: "read-" + user + g.Terms.Kind, SubjectID: user, Terms: g.Terms, Validity: gate.Validity{NotBefore: now, NotAfter: now.Add(time.Hour)}}))
		}
	}
}

func TestInvoiceTaxMixedSelf(t *testing.T) {
	scale := 2
	p := invoicetax.Profile{Currency: "USD", Scale: &scale, RatePPM: 100000, Rounding: invoicetax.HalfUp, Boundary: invoicetax.PerLine}
	doc, err := invoicetax.Calculate(p, []invoicetax.Line{{ID: "a", Currency: "USD", QuoteMinor: 11000, Basis: invoicetax.Inclusive, Treatment: invoicetax.Taxable, Reason: "sample"}, {ID: "b", Currency: "USD", QuoteMinor: 11000, Basis: invoicetax.Exclusive, Treatment: invoicetax.Taxable, Reason: "sample"}})
	if err != nil {
		t.Fatal(err)
	}
	v := taxPreview{Evidence: taxBundle{Profile: p}, Calculation: doc}
	b := financialIssuanceSource{Workspace: "ws", Schema: selfSchema, Customer: "buyer", Scale: 2, Rows: []financialERPResultRow{{ID: "service-1", Line: "b", Net: "110", Tax: "0"}, {ID: "service-2", Line: "a", Net: "110", Tax: "0"}}}
	b.Contract.ContractID = "contract"
	b.Document.IssuerLegalEntityID = "seller"
	b.Subject.Currency, b.Subject.Amount = "USD", "220"
	digest := strings.Repeat("a", 64)
	orig := b
	if err := applySelfTax(&b, digest, v); err != nil {
		t.Fatal(err)
	}
	kind := issuance.Kind{ID: "inv", Class: issuance.ClassSelf, Languages: []string{"en"}}
	draft := func(b financialIssuanceSource) (issuance.Draft, error) {
		return issuanceDraftFromEvidence(kind, selfMode, selfProfile, b, "invoice", "en")
	}
	d, err := draft(b)
	if err != nil || d.Detail == nil || d.Detail.Total != "210" || d.Detail.Digest == digest || d.Total != "231" || b.Tax != "21.00" || len(d.Lines) != 4 || d.Lines[0].Amount != "110" || d.Lines[1].Text != "Tax" || d.Lines[1].Amount != "11" || !d.Lines[1].Tax || d.Lines[2].Amount != "100" || d.Lines[3].Amount != "10" || !d.Lines[3].Tax || orig.Rows[1].Net != "110" {
		t.Fatal(d, err)
	}
	b.TaxGross = "220"
	if _, err := draft(b); err == nil {
		t.Fatal("quote gross")
	}
	b.TaxGross, b.TaxApproval = "", ""
	if _, err := draft(b); err == nil {
		t.Fatal("missing approval")
	}
	orig.Rows[0].Line = "a"
	if applySelfTax(&orig, digest, v) == nil {
		t.Fatal("duplicate")
	}
	orig.Rows[0].Line = "b"
	v.Calculation.Lines[0].Split = nil
	if applySelfTax(&orig, digest, v) == nil {
		t.Fatal("nil split")
	}
}

func TestInvoiceTaxDiscountedDetail(t *testing.T) {
	h := setupFreeze(t)
	d := h.call(t, h.reader, "prepare", "", "pending")
	r := h.call(t, h.decider, "confirm", d.Digest, "approved")
	v := r.Snapshot.Preview
	b := financialIssuanceSource{Workspace: SampleWorkspace, Scale: 2}
	b.Subject.Currency = "USD"
	for _, a := range v.Allocations {
		b.Rows = append(b.Rows, financialERPResultRow{Line: a.LineID, Net: selfAmount(a.OriginalMinor), Tax: "0"})
	}
	orig := b
	if applySelfTax(&b, d.Digest, v) != nil || b.TaxGross != "13.5" {
		t.Fatal("discount applied incorrectly")
	}
	detail, err := selfNetDetail(b)
	h.w.must(err)
	facts, err := (taxDetails{h.w.s}).Detail(SampleWorkspace, d.Digest)
	h.w.must(err)
	if facts.Total != detail.Total || facts.Digest != detail.Digest || facts.Rows != 2 {
		t.Fatal("detail mismatch")
	}
	v.Allocations[0].OriginalMinor++
	if applySelfTax(&orig, d.Digest, v) == nil {
		t.Fatal("forged original")
	}
}

func TestInvoiceTaxInternalBypass(t *testing.T) {
	s := Server{taxBook: &taxFreeze{stopped: true}}
	b := financialIssuanceSource{Net: "15.00", Tax: "0.00"}
	b.BillingProfile.Path, b.Document.Path = organizations.InternalChargeback, organizations.InternalChargeback
	if s.bindSelfTax(&b, "") != nil || b.TaxApproval != "" || b.Net != "15.00" || b.Tax != "0.00" {
		t.Fatal("internal taxed")
	}
	b.Document.Path = organizations.ExternalInvoice
	if s.bindSelfTax(&b, "") == nil {
		t.Fatal("path mismatch")
	}
}
