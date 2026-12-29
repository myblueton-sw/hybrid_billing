package server

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
)

func taxResultWorld(t *testing.T) (documentWorld, *taxFixture, financialERPResultPacket) {
	t.Helper()
	w, h := taxDocumentWorld(t)
	w, p := resultWorldFromDocument(t, w)
	sub := w.a.owners[[2]string{SampleWorkspace, p.Preparation}].submission
	for i, l := range sub.Lines {
		p.Rows[i].Net, p.Rows[i].Tax = l.Net, l.Tax
	}
	return w, h, p
}

func taxResultRaw(t *testing.T, p financialERPResultPacket) string {
	t.Helper()
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func deniedTaxProposal(t *testing.T, w documentWorld, p financialERPResultPacket) {
	t.Helper()
	_, err := resultAs(w, Admin2Login, func(actor string) (financialERPResultView, error) {
		return w.a.proposeResultLocked(SampleWorkspace, "bad", actor, "Review receipt", taxResultRaw(t, p))
	})
	if err == nil {
		t.Fatal("unauthorized packet")
	}
}

func reopenSales(t *testing.T, h *taxFixture) {
	t.Helper()
	h.w.must(h.book.close())
	h.open(t)
}

func TestInvoiceTaxResultRecovery(t *testing.T) {
	w, h, p := taxResultWorld(t)
	f := w.f
	raw := taxResultRaw(t, p)
	deniedTaxProposal(t, w, p)
	if h.book.acceptERPReceipt("other", raw, "15") == nil {
		t.Fatal("foreign")
	}
	reopenSales(t, h)
	if _, err := w.prepare("resend"); err == nil {
		t.Fatal("timeout resend")
	}
	f.must(h.book.acceptERPReceipt(SampleWorkspace, raw, "15"))
	bad := cloneDocumentValue(t, p)
	bad.Rows[0].Tax, bad.Rows[1].Tax = bad.Rows[1].Tax, bad.Rows[0].Tax
	deniedTaxProposal(t, w, bad)
	v := confirmResult(t, w, proposeResult(t, w, p, "public-result"))
	h.revision++
	if _, err := applyResult(w, v); err == nil {
		t.Fatal("stale")
	}
	h.revision--
	w.a.afterResultWrite = func(string) error { return errors.New("lost acknowledgment") }
	if _, err := applyResult(w, v); !errors.Is(err, errFinancialERPResultUncertain) {
		t.Fatal(err)
	}
	w.a.afterResultWrite = nil
	reopenSales(t, h)
	f.must(h.book.acceptERPReceipt(SampleWorkspace, raw, "15"))
	applied, err := applyResult(w, v)
	f.must(err)
	reopenSales(t, h)
	again, err := applyResult(w, v)
	if err != nil || applied.ApplicationReceipt == "" || applied.ApplicationReceipt != again.ApplicationReceipt || len(h.book.sales[p.Preparation].History) != 1 {
		t.Fatal("duplicate", err)
	}
	policy := f.run(w.actors[AdminLogin], "erp_final_policy.propose", "http-final-policy", financialFields("2"))
	f.ok(t, "final policy", policy, "pending", "")
	f.ok(t, "confirm policy", f.run(w.actors[Admin2Login], "erp_final_policy.confirm", "http-final-policy", map[string]string{"digest": field(policy, "digest")}), "confirmed", "")
	provisionFinalHTTPRights(t, w)
	fields := financialAuthorityFields(f)
	fields["recipient"], fields["limit"] = SampleAdmin, "15"
	scope := f.run(w.actors[Admin2Login], "erp_final_authority.propose", "command-gross-limit", fields)
	f.ok(t, "limit", scope, "pending", "")
	f.ok(t, "confirm", f.run(w.actors[Admin3Login], "erp_final_authority.confirm", "command-gross-limit", map[string]string{"digest": field(scope, "digest")}), "confirmed", "")
	request := finalRequest(f, w.actors[Admin3Login], "issuance-final", v.Review.Digest)
	f.ok(t, "final", request, approvals.StatePending, "")
	digest := field(request, "digest")
	f.ok(t, "approve", f.run(w.actors[AdminLogin], "erp_final.approve", "issuance-final", map[string]string{"digest": digest}), approvals.StateApproved, "")
	source, err := readIssuanceSource(f, w.actors[Admin2Login], SampleWorkspace, digest, SampleAdmin2)
	f.must(err)
	b := source.Basis
	if b.ERPExternal != p.External || b.ERPAcceptance != v.Basis.Acceptance || b.ERPAcceptance == "" || b.Net != "13.64" || b.Tax != "1.36" || b.Subject.Amount != "15" {
		t.Fatal("source")
	}
	doc := correctionDoc{Scale: b.Scale, Contract: b.Contract.ContractID, Entity: b.Document.IssuerLegalEntityID, Customer: b.Customer, Currency: b.Subject.Currency, Candidate: b.Candidate, CandidateDigest: b.CandidateDigest}
	rows := slices.Clone(b.Rows)
	slices.SortFunc(rows, func(a, b financialERPResultRow) int { return strings.Compare(a.ID, b.ID) })
	for _, row := range rows {
		for i, v := range []string{row.Net, row.Tax} {
			n, ok := correctionParse(v, b.Scale)
			if !ok {
				t.Fatal("invalid row")
			}
			if n.Sign() > 0 {
				doc.Lines = append(doc.Lines, correctionDocLine{Amount: correctionFormat(n, b.Scale), Tax: i == 1})
			}
		}
	}
	if !f.s.bindCreditBasis(b, &doc) || doc.TaxBasis.Acceptance != b.ERPAcceptance {
		t.Fatal("ERP credit basis")
	}
	f.must(h.book.acceptERPReceipt(SampleWorkspace, raw, "16"))
	if f.s.bindCreditBasis(b, &doc) {
		t.Fatal("held sale")
	}
	if req := finalRequest(f, w.actors[Admin3Login], "after-conflict", v.Review.Digest); req.status < 400 {
		t.Fatal("final approval request after conflict")
	}
	if err := inputAuthorityAs(f, w.actors[AdminLogin], func() error {
		_, err := f.s.financialFinalSubjectLocked(SampleWorkspace, "after-hold", "public-result", v.Review.Digest, SampleAdmin)
		return err
	}); err == nil {
		t.Fatal("final subject after conflict")
	}
	if _, err := readIssuanceSource(f, w.actors[Admin2Login], SampleWorkspace, digest, SampleAdmin2); err == nil {
		t.Fatal("conflicting gross")
	}
	if got, err := w.ledger.DocumentOf(SampleWorkspace, p.Connection, p.External); err != nil || got.Document.Revision != 1 {
		t.Fatal("original lost")
	}
}

func TestInvoiceTaxResultInvestigation(t *testing.T) {
	w, h, p := taxResultWorld(t)
	bad := cloneDocumentValue(t, p)
	bad.Rows[0].Tax, bad.Rows[1].Tax = bad.Rows[1].Tax, bad.Rows[0].Tax
	w.f.must(h.book.acceptERPReceipt(SampleWorkspace, taxResultRaw(t, bad), "15"))
	deniedTaxProposal(t, w, bad)
	prior := h.book.sales[p.Preparation].Current
	p.Revision++
	w.f.must(h.book.acceptERPReceipt(SampleWorkspace, taxResultRaw(t, p), "15"))
	deniedTaxProposal(t, w, p)
	current := h.book.sales[p.Preparation].Current
	w.f.must(inputAuthorityAs(w.f, w.actors[Admin2Login], func() error {
		packets, err := w.a.saleHistoryLocked(SampleWorkspace, p.Preparation, SampleAdmin2)
		if err != nil || len(packets) != 2 || packets[0].Raw != taxResultRaw(t, bad) {
			return errTaxEvidence
		}
		packets[0].Raw = ""
		if _, err := w.a.saleHistoryLocked("other", p.Preparation, SampleAdmin2); err == nil {
			return errTaxEvidence
		}
		return nil
	}))
	investigate := func(login, old string) error {
		return inputAuthorityAs(w.f, w.actors[login], func() error {
			return w.a.investigateSaleLocked(SampleWorkspace, p.Preparation, w.f.s.answer.User(), old, current, "case-1")
		})
	}
	if investigate(Admin3Login, prior) == nil || investigate(Admin2Login, strings.Repeat("a", 64)) == nil {
		t.Fatal("investigation")
	}
	w.f.must(investigate(Admin2Login, prior))
	reopenSales(t, h)
	v := proposeResult(t, w, p, "corrected")
	if _, err := applyResult(w, v); err == nil {
		t.Fatal("missing confirmation")
	}
	v = confirmResult(t, w, v)
	w.f.must(h.book.acceptERPReceipt(SampleWorkspace, taxResultRaw(t, bad), "15"))
	if _, err := applyResult(w, v); err != nil {
		t.Fatal(err)
	}
	if len(h.book.sales[p.Preparation].History) != 2 {
		t.Fatal("lost original")
	}
}

func TestInvoiceTaxResultConflictDuringApplication(t *testing.T) {
	w, h, p := taxResultWorld(t)
	p.Revision = 2
	w.f.must(h.book.acceptERPReceipt(SampleWorkspace, taxResultRaw(t, p), "15"))
	v := confirmResult(t, w, proposeResult(t, w, p, "accepted"))
	w.a.afterResultWrite = func(string) error { return errors.New("timeout") }
	if _, err := applyResult(w, v); !errors.Is(err, errFinancialERPResultUncertain) {
		t.Fatal(err)
	}
	w.a.afterResultWrite = nil
	p.Revision = 1
	w.f.must(h.book.acceptERPReceipt(SampleWorkspace, taxResultRaw(t, p), "15"))
	reopenSales(t, h)
	s := h.book.sales[p.Preparation]
	if !s.Held || s.Completion != "" || s.Revision != 2 || len(s.History) != 2 {
		t.Fatal("conflict lost")
	}
	if _, err := applyResult(w, v); err == nil {
		t.Fatal("applied during conflict")
	}
}

func TestInvoiceTaxResultColdHost(t *testing.T) {
	w, h, p := taxResultWorld(t)
	raw := taxResultRaw(t, p)
	w.f.must(h.book.acceptERPReceipt(SampleWorkspace, raw, "15"))
	w.f.must(h.book.close())
	other := explicitDocumentWorld(t)
	other.f.s.documentERP = other.a
	f, err := other.f.s.openTaxFreeze(h.dir, h.resolve)
	other.f.must(err)
	defer f.close()
	other.f.must(f.acceptERPReceipt(SampleWorkspace, raw, "15"))
	state := f.sales[p.Preparation]
	if len(state.History) != 1 || state.History[0].Raw != raw || state.External != p.External || state.Ready != p.PreparationDigest {
		t.Fatal("restart receipt")
	}
	candidate, err := other.f.s.chargeProducer.candidates.financialCandidate(SampleWorkspace, other.basis.Candidate)
	other.f.must(err)
	if !other.f.s.adjustmentPrepared(SampleWorkspace, candidate) {
		t.Fatal("lost sale lock")
	}
	changed := cloneDocumentValue(t, candidate)
	changed.Digest = strings.Repeat("e", 64)
	changed.Envelope.Input.Normalized.Binding.Period = "2026-11"
	if !f.reservedSources(changed) || !other.f.s.adjustmentPrepared(SampleWorkspace, changed) {
		t.Fatal("rebound source bypass")
	}
	changed.Envelope.Input.Normalized.Binding.Period = candidate.Envelope.Input.Normalized.Binding.Period
	for i := range changed.Envelope.Input.Normalized.Rows {
		changed.Envelope.Input.Normalized.Rows[i].Digest = "changed"
	}
	if !f.reservedSources(changed) {
		t.Fatal("economic source bypass")
	}
	changed.Envelope.Input.Normalized.Binding.Period = "2026-11"
	changed.Envelope.Input.Normalized.Binding.Contract = "other-contract"
	if !f.reservedSources(changed) {
		t.Fatal("target-independent source bypass")
	}
	for i := range changed.Envelope.Input.Normalized.Rows {
		changed.Envelope.Input.Normalized.Rows[i].Key.Key = "independent"
	}
	if f.reservedSources(changed) {
		t.Fatal("unrelated rows blocked")
	}
	if _, err := other.prepare("another"); err == nil {
		t.Fatal("cold host resend")
	}
	p.PreparationDigest = strings.Repeat("f", 64)
	p.Revision++
	other.f.must(f.acceptERPReceipt(SampleWorkspace, taxResultRaw(t, p), "15"))
	state = f.sales[p.Preparation]
	if !state.Held || state.Revision != 1 || len(state.History) != 2 {
		t.Fatal("wrong preparation digest")
	}
}

func TestInvoiceTaxResultBounds(t *testing.T) {
	w, h, p := taxResultWorld(t)
	if h.book.fits(ordinaryTaxBytes) || !h.book.fits(1024) {
		t.Fatal("journal reserve")
	}
	for i := 1; i <= 8; i++ {
		p.Revision = i
		w.f.must(h.book.acceptERPReceipt(SampleWorkspace, taxResultRaw(t, p), "15"))
	}
	p.Revision++
	if h.book.acceptERPReceipt(SampleWorkspace, taxResultRaw(t, p), "15") == nil {
		t.Fatal("receipt overflow")
	}
	reopenSales(t, h)
	if state := h.book.sales[p.Preparation]; !state.Held || len(state.History) != 8 {
		t.Fatal("overflow hold")
	}
}

func TestInvoiceTaxResultStorageFailure(t *testing.T) {
	w, h, p := taxResultWorld(t)
	w.f.must(h.book.acceptERPReceipt(SampleWorkspace, taxResultRaw(t, p), "15"))
	v := confirmResult(t, w, proposeResult(t, w, p, "accepted"))
	w.f.must(h.book.journal.Close())
	if _, err := applyResult(w, v); err == nil || !h.book.stopped || len(w.a.resultApplications) != 0 {
		t.Fatal("intent failure")
	}
	if _, err := w.ledger.DocumentOf(SampleWorkspace, p.Connection, p.External); err == nil {
		t.Fatal("ledger write before intent")
	}
}

func TestInvoiceTaxResultReplayRefusesInvalidTransition(t *testing.T) {
	w, h, p := taxResultWorld(t)
	e := saleEvent{Workspace: SampleWorkspace, Key: p.Preparation, Action: "complete", Previous: strings.Repeat("a", 64), Digest: strings.Repeat("b", 64)}
	if h.book.writeSale(e) == nil {
		t.Fatal("completion before intent")
	}
	w.f.must(h.book.journal.Append(taxSaleKind, e))
	w.f.must(h.book.close())
	if bad, err := w.f.s.openTaxFreeze(h.dir, h.resolve); err == nil {
		bad.close()
		t.Fatal("replayed invalid transition")
	}
	if _, err := w.prepare("unbound"); err == nil {
		t.Fatal("resend after corrupt replay")
	}
}

func TestInvoiceTaxResultCurrencyAndGross(t *testing.T) {
	w, h, p := taxResultWorld(t)
	wrong := p
	wrong.Currency = "EUR"
	w.f.must(h.book.acceptERPReceipt(SampleWorkspace, taxResultRaw(t, wrong), "15"))
	deniedTaxProposal(t, w, wrong)
	p.Revision++
	w.f.must(h.book.acceptERPReceipt(SampleWorkspace, taxResultRaw(t, p), "16"))
	state := h.book.sales[p.Preparation]
	prior, err := normalizedDigest(state.History[0])
	w.f.must(err)
	w.f.must(inputAuthorityAs(w.f, w.actors[Admin2Login], func() error {
		return w.a.investigateSaleLocked(SampleWorkspace, p.Preparation, SampleAdmin2, prior, state.Current, "gross-check")
	}))
	deniedTaxProposal(t, w, p)
	if len(w.a.resultApplications) != 0 {
		t.Fatal("applied mismatched gross")
	}
}
