package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/erpledger"
	"github.com/myblueton-sw/hybrid_billing/modules/invoicetax"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

func (a *financialERP) erpTaxReceipt(b financialDocumentBasis) (taxReceipt, error) {
	s := a.server
	f := s.taxBook
	if f == nil || f.stopped || s.checkpoint != nil || s.documentERP != a || s.answer.Workspace() != b.Workspace || f.workspace != b.Workspace {
		return taxReceipt{}, errTaxEvidence
	}
	e := f.latest[b.Request]
	if e.ConfirmedBy == "" {
		return taxReceipt{}, errTaxEvidence
	}
	r, err := f.executeLocked(s.caller, taxOperation{Action: "read", Request: b.Request, ChargeDigest: b.RequestDigest, Expected: e.Digest, Revision: e.Revision})
	v := r.Snapshot.Preview
	if err != nil || r.Status != "approved" || !v.Evidence.ERP || v.Evidence.Scope.Digest != b.CandidateDigest || v.Evidence.Scope.Candidate != b.Candidate || v.Calculation.Total == nil {
		return taxReceipt{}, errTaxEvidence
	}
	return r, nil
}

func (a *financialERP) boundSubmission(b financialDocumentBasis, c chargeCandidate, subject approvals.Subject, key string) (erpledger.Submission, erpledger.Amounts, error) {
	if a.server.taxBook == nil {
		return documentSubmission(b, c, subject, key)
	}
	r, err := a.erpTaxReceipt(b)
	if err != nil || b.TaxApproval != r.Digest {
		return erpledger.Submission{}, erpledger.Amounts{}, errCandidateInvalid
	}
	return documentWithTax(b, c, subject, key, &r.Snapshot.Preview)
}

func applyERPTax(b financialDocumentBasis, charges map[string]rating.Charge, v taxPreview) bool {
	ev, doc := v.Evidence, v.Calculation
	n := len(b.Lines)
	conn := b.Connection.Connection
	if !ev.ERP || !validPlanHash(b.TaxApproval) || ev.Scope.Workspace != b.Workspace || ev.Scope.Digest != b.CandidateDigest || ev.Scope.Candidate != b.Candidate || ev.Scope.Currency != "USD" || ev.Profile.Currency != "USD" || conn.Currency != "USD" || conn.Scale != 2 || ev.Profile.Scale == nil || *ev.Profile.Scale != 2 || doc.Total == nil || len(ev.Lines) != n || len(doc.Lines) != n || len(charges) != n {
		return false
	}
	if selfAmount(doc.Total.Net) != b.ExpectedNet || selfAmount(doc.Total.Tax) != b.ExpectedTax || selfAmount(doc.Total.Gross) != b.TaxGross {
		return false
	}
	proof := ""
	if b.Adjustment != nil {
		h, err := normalizedDigest(b.Adjustment)
		if err != nil || len(ev.Discounts) != 0 {
			return false
		}
		proof = h
	}
	if proof != v.AdjustmentDigest {
		return false
	}
	terms := map[string]taxLineEvidence{}
	splits := map[string]invoicetax.Result{}
	shares := map[string]invoicetax.Allocation{}
	for _, l := range ev.Lines {
		terms[l.ID] = l
	}
	for _, l := range doc.Lines {
		splits[l.ID] = l
	}
	for _, l := range v.Allocations {
		shares[l.LineID] = l
	}
	discounted := len(ev.Discounts) > 0
	if discounted && (len(shares) != n || len(v.Allocations) != n) || !discounted && len(v.Allocations) != 0 {
		return false
	}
	for _, line := range b.Lines {
		t, ok := terms[line.Line]
		l := splits[line.Line]
		ch := charges[line.Line]
		if !ok || l.Split == nil || l.Split.Net <= 0 || l.Split.Tax < 0 || l.Currency != conn.Currency || l.Basis != taxBasis(ev.Terms, t) || l.Treatment != t.Treatment || line.Product != t.ERPProduct || line.Unit != t.ERPUnit || line.Quantity != t.ERPQuantity || line.TaxCode != t.ERPCode || line.Tax != selfAmount(l.Split.Tax) {
			return false
		}
		quote := l.QuoteMinor
		if discounted {
			share, ok := shares[line.Line]
			if !ok || share.DiscountID != t.DiscountID || share.AdjustedMinor != quote || share.ShareMinor < 0 || share.OriginalMinor-share.ShareMinor != quote {
				return false
			}
			quote = share.OriginalMinor
		}
		if ch.Amount != selfAmount(quote) {
			return false
		}
		ch.Amount = selfAmount(l.Split.Net)
		charges[line.Line] = ch
		delete(terms, line.Line)
		delete(splits, line.Line)
	}
	return len(terms) == 0 && len(splits) == 0
}
