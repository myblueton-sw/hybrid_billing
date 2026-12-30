package server

import (
	"math/big"
	"reflect"
	"slices"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/invoicetax"
)

const creditRule = "synthetic_cumulative_gross_half_up_v1"

type creditFacts struct {
	ID, Point, Jurisdiction, Treatment, Basis string
}
type creditComponent struct {
	Facts    creditFacts
	Net, Tax int
}
type creditBasis struct {
	Approval, Rule, Profile, External, Acceptance string
	Components                                    []creditComponent
}
type creditProof struct{ Reference, Digest string }

func (s *Server) bindCreditBasis(b financialIssuanceSource, d *correctionDoc) bool {
	f := s.taxBook
	scale, supported := selfCurrencyScale(d.Currency)
	if f == nil || f.stopped || f.workspace != b.Workspace || !supported || b.Scale != scale || d.Scale != b.Scale || b.ERPAcceptance != "" && scale != 2 {
		return false
	}
	basis := &creditBasis{Approval: b.TaxApproval, Rule: creditRule, External: b.ERPExternal, Acceptance: b.ERPAcceptance}
	aliases := map[string]string{}
	if b.ERPAcceptance != "" {
		if s.documentERP == nil || b.TaxApproval != "" || b.ApplicationReceipt == "" {
			return false
		}
		_, r, err := s.documentERP.resultRecord(b.Workspace, b.Result, b.ResultDigest)
		if err != nil {
			return false
		}
		state := f.sales[r.Packet.Preparation]
		lines := r.Preparation.Submission.Lines
		if r.Acceptance != b.ERPAcceptance || r.Packet.External != b.ERPExternal || state.Held || state.Completion != b.ApplicationReceipt || state.External != b.ERPExternal || state.Revision != r.Packet.Revision || len(lines) != len(r.Document.Lines) {
			return false
		}
		basis.Approval = r.Document.TaxApproval
		for i, l := range lines {
			aliases[l.ID] = r.Document.Lines[i].Line
		}
	}
	entry := f.confirmed[basis.Approval]
	if entry.Workspace != b.Workspace || entry.ConfirmedBy == "" || entry.Digest != basis.Approval {
		return false
	}
	receipt, err := entry.receipt(true)
	p := receipt.Snapshot.Preview
	ev := p.Evidence
	scope := ev.Scope
	if err != nil || receipt.Status != "approved" || receipt.Snapshot.Decision.Actor != entry.ConfirmedBy || ev.ERP != (b.ERPAcceptance != "") || scope.Workspace != b.Workspace || scope.Contract != d.Contract || scope.Customer != d.Customer || scope.Issuer != d.Entity || scope.Currency != d.Currency || scope.Candidate != d.Candidate || scope.Digest != d.CandidateDigest || ev.Profile.Scale == nil || *ev.Profile.Scale != d.Scale || len(ev.Lines) != len(b.Rows) || len(p.Calculation.Lines) != len(b.Rows) {
		return false
	}
	basis.Profile, err = normalizedDigest(struct {
		Version, Jurisdiction string
		Profile               invoicetax.Profile
	}{ev.Version, ev.Jurisdiction, ev.Profile})
	if err != nil {
		return false
	}
	terms := map[string]taxLineEvidence{}
	splits := map[string]invoicetax.Result{}
	for _, l := range ev.Lines {
		terms[l.ID] = l
	}
	for _, l := range p.Calculation.Lines {
		splits[l.ID] = l
	}
	rows := slices.Clone(b.Rows)
	slices.SortFunc(rows, func(a, b financialERPResultRow) int { return strings.Compare(a.ID, b.ID) })
	amount := func(v int64) string { return correctionFormat(big.NewInt(v), d.Scale) }
	index := 0
	for _, row := range rows {
		id := row.Line
		if ev.ERP {
			id = aliases[id]
		}
		t, l := terms[id], splits[id]
		a := l.Split
		if t.ID != id || l.ID != id || id == "" || a == nil || !sameAmount(row.Net, amount(a.Net)) || !sameAmount(row.Tax, amount(a.Tax)) || a.Net <= 0 || a.Tax < 0 || a.Gross <= 0 || a.Gross-a.Net != a.Tax || index >= len(d.Lines) || d.Lines[index].Amount != amount(a.Net) {
			return false
		}
		c := creditComponent{Facts: creditFacts{id, t.TaxPoint, t.Jurisdiction, string(l.Treatment), string(l.Basis)}, Net: index, Tax: -1}
		index++
		if a.Tax > 0 {
			if index >= len(d.Lines) || d.Lines[index].Amount != amount(a.Tax) {
				return false
			}
			c.Tax = index
			index++
		}
		basis.Components = append(basis.Components, c)
	}
	d.TaxBasis = basis
	return validCreditBasis(*d)
}

func validCreditBasis(d correctionDoc) bool {
	b := d.TaxBasis
	if b == nil || !validPlanHash(b.Approval) || !validPlanHash(b.Profile) || b.Rule != creditRule || (b.External != "") != (b.Acceptance != "") {
		return false
	}
	seen := map[string]bool{}
	i := 0
	for _, c := range b.Components {
		f := c.Facts
		if f.ID == "" || seen[f.ID] || f.Point == "" || !validRequestID(f.Jurisdiction) || f.Basis == "" || f.Treatment == "" || c.Net != i || i >= len(d.Lines) || d.Lines[i].Tax {
			return false
		}
		seen[f.ID] = true
		i++
		if c.Tax != -1 {
			if c.Tax != i || i >= len(d.Lines) || !d.Lines[i].Tax {
				return false
			}
			i++
		}
	}
	for _, l := range d.Lines {
		if n, ok := correctionParse(l.Amount, d.Scale); !ok || n.Sign() <= 0 {
			return false
		}
	}
	return i > 0 && i == len(d.Lines)
}

func creditDigest(r correctionRecord, module string) (string, error) {
	return normalizedDigest(struct {
		Label, Module string
		Request       correctionRecord
	}{"tax_credit_v1", module, r})
}

func (h *correctionHost) creditEvidence(r correctionRecord) (creditProof, bool) {
	r.ERPProof = nil
	r.At = ""
	digest, err := creditDigest(r, "")
	if err != nil || h.lookupCredit == nil {
		return creditProof{}, false
	}
	proof, err := h.lookupCredit(r.Workspace, r.Original.TaxBasis.External, r.Evidence, digest)
	return proof, err == nil && validRequestID(proof.Reference) && proof.Digest == digest
}

func (h *correctionHost) currentCredit(r correctionRecord) bool {
	if r.Original == nil || r.Original.TaxBasis == nil || r.Original.TaxBasis.External == "" {
		return r.ERPProof == nil
	}
	p, ok := h.creditEvidence(r)
	return ok && r.ERPProof != nil && p == *r.ERPProof
}

func validTaxCredit(sp *correctionSpace, st *correctionDocState, r correctionRecord, approval bool) bool {
	d := st.doc
	b := d.TaxBasis
	next := r.Replacement
	for id, e := range sp.entries {
		if approval && id == r.ID || e.state == correctionStateWithdrawn {
			continue
		}
		other := e.request
		if (b != nil || other.Original.TaxBasis != nil) && (other.Evidence == r.Evidence || r.ERPProof != nil && other.ERPProof != nil && other.ERPProof.Reference == r.ERPProof.Reference) {
			return false
		}
	}
	if b == nil {
		return r.Reversal == nil && r.Original.TaxBasis == nil && r.ERPProof == nil && (next == nil || next.TaxBasis == nil)
	}
	if !reflect.DeepEqual(d, *r.Original) || !validCreditBasis(d) || !validRequestID(r.Evidence) || (r.ERPProof != nil) != (b.External != "") {
		return false
	}
	if p := r.ERPProof; p != nil {
		raw := r
		raw.ERPProof = nil
		raw.At = ""
		digest, err := creditDigest(raw, "")
		if err != nil || p.Digest != digest || !validRequestID(p.Reference) {
			return false
		}
	}
	if next != nil {
		if !reflect.DeepEqual(r.Reversal, st.creditReversal()) {
			return false
		}
		if !validCreditBasis(*next) || next.TaxBasis.Profile != b.Profile || (next.TaxBasis.External != "") != (b.External != "") || b.External != "" && next.TaxBasis.External == b.External || len(next.TaxBasis.Components) != len(b.Components) || sp.docs[next.Draft] != nil || approval && sp.replacements[next.Draft] != r.ID {
			return false
		}
		byID := map[string]creditComponent{}
		for _, c := range next.TaxBasis.Components {
			byID[c.Facts.ID] = c
		}
		for _, c := range b.Components {
			n := byID[c.Facts.ID]
			if n.Facts != c.Facts || creditAmount(*next, n.Net).Cmp(st.remaining(c.Net)) > 0 || n.Tax >= 0 && (c.Tax < 0 || creditAmount(*next, n.Tax).Cmp(st.remaining(c.Tax)) > 0) {
				return false
			}
		}
		return true
	}
	if r.Reversal != nil {
		return false
	}
	used := make([]*big.Int, len(st.credited))
	for i, n := range st.credited {
		used[i] = new(big.Int).Set(n)
	}
	for _, l := range r.Lines {
		v, ok := correctionParse(l.Amount, d.Scale)
		if !ok || v.Sign() <= 0 || l.Line < 0 || l.Line >= len(used) || v.Cmp(st.remaining(l.Line)) > 0 {
			return false
		}
		used[l.Line].Add(used[l.Line], v)
	}
	for _, c := range b.Components {
		if c.Tax < 0 {
			continue
		}
		tax := creditAmount(d, c.Tax)
		gross := new(big.Int).Add(creditAmount(d, c.Net), tax)
		v := new(big.Int).Add(used[c.Net], used[c.Tax])
		v.Mul(v, tax).Add(v, new(big.Int).Rsh(gross, 1)).Quo(v, gross)
		if v.Cmp(used[c.Tax]) != 0 {
			return false
		}
	}
	return true
}

func creditAmount(d correctionDoc, i int) *big.Int {
	n, _ := correctionParse(d.Lines[i].Amount, d.Scale)
	return n
}

func (st *correctionDocState) creditReversal() []correctionLineRecord {
	var lines []correctionLineRecord
	for i, l := range st.doc.Lines {
		if v := st.remaining(i); v.Sign() > 0 {
			lines = append(lines, correctionLineRecord{Line: i, Amount: correctionFormat(v, st.doc.Scale), Tax: l.Tax})
		}
	}
	return lines
}
