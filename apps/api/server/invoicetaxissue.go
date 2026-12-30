package server

import (
	"math/big"
	"slices"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/invoicetax"
	"github.com/myblueton-sw/hybrid_billing/modules/issuance"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
)

type taxDetails struct{ s *Server }

func selfAmount(n int64) string { return correctionFormat(big.NewInt(n), 2) }

func (a taxDetails) Detail(ws, artifact string) (issuance.DetailFacts, error) {
	f := a.s.taxBook
	if f == nil || f.stopped || f.workspace != ws || !validPlanHash(artifact) {
		return issuance.DetailFacts{}, errTaxEvidence
	}
	for _, entry := range f.latest {
		if entry.Workspace != ws || entry.Digest != artifact || entry.ConfirmedBy == "" {
			continue
		}
		r, err := entry.receipt(true)
		p := r.Snapshot.Preview
		if err != nil || r.Status != "approved" || r.Snapshot.Preview.Evidence.ERP || r.Snapshot.Decision.Actor != entry.ConfirmedBy || p.Evidence.Scope.Workspace != ws || p.Evidence.Profile.Scale == nil || *p.Evidence.Profile.Scale != 2 {
			return issuance.DetailFacts{}, errTaxEvidence
		}
		rows := make([]issuance.NetRow, 0, len(p.Calculation.Lines))
		for _, l := range p.Calculation.Lines {
			if l.Split == nil {
				return issuance.DetailFacts{}, errTaxEvidence
			}
			rows = append(rows, issuance.NetRow{ID: l.ID, Amount: selfAmount(l.Split.Net)})
		}
		_, facts, err := issuance.NetDetail(ws, artifact, p.Evidence.Scope.Currency, 2, rows)
		if err != nil || facts.Total != selfAmount(p.Calculation.Total.Net) {
			return issuance.DetailFacts{}, errTaxEvidence
		}
		return facts, nil
	}
	return issuance.DetailFacts{}, errTaxEvidence
}

func selfNetDetail(b financialIssuanceSource) (issuance.Detail, error) {
	rows := make([]issuance.NetRow, 0, len(b.Rows))
	for _, row := range b.Rows {
		rows = append(rows, issuance.NetRow{ID: row.Line, Amount: row.Net})
	}
	_, v, err := issuance.NetDetail(b.Workspace, b.TaxApproval, b.Subject.Currency, b.Scale, rows)
	if err != nil {
		return issuance.Detail{}, err
	}
	return issuance.Detail{Artifact: b.TaxApproval, Digest: v.Digest, Rows: v.Rows, Total: v.Total}, nil
}

func (s *Server) bindSelfTax(b *financialIssuanceSource, actor string) error {
	f := s.taxBook
	external, err := organizations.RequiresExternalInvoice(b.BillingProfile)
	if err != nil || b.BillingProfile.Path != b.Document.Path {
		return errTaxEvidence
	}
	if !external {
		return nil
	}
	if f == nil || f.stopped || s.checkpoint != nil || b.Adjustment != nil || b.Workspace != f.workspace || s.answer.User() != actor || s.answer.Workspace() != b.Workspace {
		return errTaxEvidence
	}
	entry := f.latest[b.FinalRequest]
	if entry.ConfirmedBy == "" {
		return errTaxEvidence
	}
	r, err := f.executeLocked(s.caller, taxOperation{Action: "read", Request: b.FinalRequest, ChargeDigest: b.FinalDigest, Expected: entry.Digest, Revision: entry.Revision})
	if err != nil || r.Status != "approved" || r.Snapshot.Preview.Evidence.ERP || r.Snapshot.Preview.Evidence.Scope.Digest != b.CandidateDigest {
		return errTaxEvidence
	}
	if !slices.Contains(b.Contributors, entry.Preparer) {
		b.Contributors = append(b.Contributors, entry.Preparer)
	}
	return applySelfTax(b, r.Digest, r.Snapshot.Preview)
}

func applySelfTax(b *financialIssuanceSource, digest string, p taxPreview) error {
	if b.Scale != 2 || b.Subject.Currency != "USD" {
		return errTaxEvidence
	}
	return applyScaledSelfTax(b, digest, p)
}

func applyScaledSelfTax(b *financialIssuanceSource, digest string, p taxPreview) error {
	scale, ok := selfCurrencyScale(b.Subject.Currency)
	if !ok || scale != b.Scale {
		return errTaxEvidence
	}
	amount := func(n int64) string { return correctionFormat(big.NewInt(n), scale) }
	doc := p.Calculation
	profile := p.Evidence.Profile
	if profile.Scale == nil || *profile.Scale != scale || b.Subject.Currency != profile.Currency || doc.Total == nil || len(doc.Lines) != len(b.Rows) || doc.Total.Net <= 0 || doc.Total.Tax < 0 || doc.Total.Gross <= 0 || !validPlanHash(digest) {
		return errTaxEvidence
	}
	byID := map[string]invoicetax.Result{}
	for _, l := range doc.Lines {
		if l.Split == nil || l.Split.Net <= 0 || l.Split.Tax < 0 || l.ID == monthlyDocumentLine {
			return errTaxEvidence
		}
		byID[l.ID] = l
	}
	allocations := map[string]invoicetax.Allocation{}
	for _, a := range p.Allocations {
		allocations[a.LineID] = a
	}
	discounted := len(p.Evidence.Discounts) > 0
	if discounted && (len(allocations) != len(b.Rows) || len(p.Allocations) != len(b.Rows)) || !discounted && len(p.Allocations) != 0 {
		return errTaxEvidence
	}
	rows := slices.Clone(b.Rows)
	for i, row := range rows {
		l, ok := byID[row.Line]
		if !ok {
			return errTaxEvidence
		}
		delete(byID, row.Line)
		quote := l.QuoteMinor
		if discounted {
			a, ok := allocations[row.Line]
			if !ok || a.AdjustedMinor != quote || a.ShareMinor < 0 || a.OriginalMinor-a.ShareMinor != quote {
				return errTaxEvidence
			}
			quote = a.OriginalMinor
		}
		if row.Net != amount(quote) || row.Tax != "0" {
			return errTaxEvidence
		}
		rows[i].Net, rows[i].Tax = amount(l.Split.Net), amount(l.Split.Tax)
	}
	if len(byID) != 0 {
		return errTaxEvidence
	}
	fixed := func(v int64) string {
		if scale == 0 {
			return amount(v)
		}
		whole, fraction, _ := strings.Cut(amount(v), ".")
		return whole + "." + fraction + strings.Repeat("0", scale-len(fraction))
	}
	b.Rows, b.Net, b.Tax = rows, fixed(doc.Total.Net), fixed(doc.Total.Tax)
	b.TaxApproval, b.TaxGross = digest, amount(doc.Total.Gross)
	return nil
}

func selfCurrencyScale(currency string) (int, bool) {
	scale, ok := map[string]int{"KRW": 0, "USD": 2, "AED": 2, "SAR": 2}[currency]
	return scale, ok
}
