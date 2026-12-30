package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/draftauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/issuance"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"reflect"
	"slices"
	"strconv"
	"time"
)

const selfSchema = "hb_self_charge_v1"

func (s *Server) selfConfiguration(ws string, c chargeCandidate) bool {
	a := s.financialIssuance
	if a == nil {
		return false
	}
	b := c.Envelope.Input.Normalized.Binding
	key, err := configurationScopeKey(ws, financialConfigurationSpec{Contract: b.Contract, ContractRevision: b.ContractRevision, BillingProfile: b.BillingProfile, BillingRevision: b.BillingRevision})
	if err != nil {
		return false
	}
	p, ok := a.configurations[a.configurationScopes[key]]
	region, known := selfRegion(c.Envelope.Input.Normalized.Document.Currency)
	return ok && known && p.Workspace == ws && region.matches(p.Spec)
}

func (s *Server) selfReserved(ws string, c chargeCandidate) bool {
	if s.financialIssuance == nil {
		return false
	}
	in := c.Envelope.Input
	for _, d := range s.financialIssuance.drafts {
		if d.Workspace != ws || d.Application == nil || !selfSetup(d.Application.Configuration.Spec) {
			continue
		}
		b := d.Application.Source.Basis
		if b.Contract.ContractID == in.Normalized.Binding.Contract && b.Period == in.Normalized.Binding.Period {
			return true
		}
	}
	return false
}

func selfRows(c chargeCandidate, proof *adjustmentProof) ([]financialERPResultRow, string, error) {
	bad := func() ([]financialERPResultRow, string, error) {
		return nil, "", commands.Fail(commands.PrerequisiteFailed)
	}
	d, err := adjustmentDraft(c.Envelope.Input.ID, c)
	if err != nil || d == nil {
		return bad()
	}
	scale, ok := selfCurrencyScale(d.Base.Currency)
	if !ok || len(d.Lines) > 100 {
		return bad()
	}
	charges := map[string]rating.Charge{}
	for _, l := range d.Lines {
		charges[l.ID] = rating.Charge{Amount: l.Amount}
	}
	if restateAdjustment(proof, c, charges, scale) != nil {
		return bad()
	}
	profile, err := claimsDecimalProfile()
	if err != nil {
		return bad()
	}
	sum := billRunZero()
	rows := []financialERPResultRow{}
	for i, l := range d.Lines {
		amount := charges[l.ID].Amount
		n, err := documentNumber(profile, amount, scale, true)
		if err != nil {
			return bad()
		}
		v, err := parseBillRunAmount(amount)
		if err != nil {
			return bad()
		}
		sum = sum.plus(v, 1)
		line := l.ID
		if line == monthlyDocumentLine {
			line = "line-" + monthlySource(c.Envelope.Input.Workspace, d.Contract, c.Envelope.Input.Normalized.Binding.Period)
		}
		rows = append(rows, financialERPResultRow{ID: "service-" + strconv.Itoa(i+1), Line: line, Quantity: l.Quantity, Net: n.String(), Tax: "0"})
	}
	return rows, sum.String(), nil
}

func (s *Server) selfChargeSource(ws, request, digest, actor string) (financialIssuanceSourceView, error) {
	sub, err := s.currentFinancialChargeLocked(ws, request, digest, actor)
	if err != nil {
		return financialIssuanceSourceView{}, err
	}
	return s.selfSourceFacts(ws, request, digest, sub, func(b *financialIssuanceSource) error { return s.bindSelfTax(b, actor) })
}
func (s *Server) selfSourceFacts(ws, request, digest string, sub approvals.Subject, bind func(*financialIssuanceSource) error) (financialIssuanceSourceView, error) {
	bad := func() (financialIssuanceSourceView, error) {
		return financialIssuanceSourceView{}, commands.Fail(commands.EvidenceStale)
	}
	r, b, err := s.financialChargeRecord(ws, request)
	scale, supported := selfCurrencyScale(sub.Currency)
	if err != nil || s.chargeProducer == nil || s.preserve == nil || !supported {
		return bad()
	}
	c, envelope, err := s.chargeProducer.candidates.financialRecord(ws, b.Candidate)
	if err != nil || c.Digest != b.CandidateDigest || !s.selfConfiguration(ws, c) || s.adjustmentPrepared(ws, c) {
		return bad()
	}
	in := c.Envelope.Input
	o := in.Normalized
	link := o.Binding
	if in.Workspace != ws || in.ID != b.Candidate || in.Customer != o.Contract.CustomerID || link.Contract != o.Contract.ContractID || o.Contract.Revision != link.ContractRevision || o.BillingProfile.ID != link.BillingProfile || o.Document.Currency != sub.Currency || !s.chargeProducer.candidates.sealable(c.Envelope.Schema, in, envelope) || s.pendingAdjustment(ws, link.Contract, link.Period) {
		return bad()
	}
	if label, e := s.preserve.sealedResult(ws, request, envelope); e != nil || label != c.Envelope.Schema {
		return bad()
	}
	proof, err := s.adjustmentForDocument(c)
	if err != nil {
		return bad()
	}
	projected := s.replayERP(c)
	if projected.Digest != c.Digest {
		return bad()
	}
	rows, total, err := selfRows(projected, proof)
	if err != nil || proof == nil && !sameAmount(total, sub.Amount) || proof != nil && !sameAmount(total, proof.Total) {
		return bad()
	}
	contributors := []string{r.Requester, r.Decisions[0].Actor}
	if proof != nil {
		e := s.adjustments.active(ws, link.Contract, link.Period)
		if e == nil {
			return bad()
		}
		for _, rec := range e.records {
			if !slices.Contains(contributors, rec.Actor) {
				contributors = append(contributors, rec.Actor)
			}
		}
	}
	profile, err := claimsDecimalProfile()
	if err != nil {
		return bad()
	}
	n, err := documentNumber(profile, total, scale, true)
	if err != nil {
		return bad()
	}
	zero := "0.00"
	if scale == 0 {
		zero = "0"
	}
	basis := financialIssuanceSource{Schema: selfSchema, Workspace: ws, Profile: selfProfile, FinalRequest: request, FinalDigest: digest, Subject: sub, Decision: r.Decisions[0], Contract: o.Contract, BillingProfile: o.BillingProfile, BillingRevision: link.BillingRevision, Document: o.Document, Candidate: in.ID, CandidateDigest: c.Digest, Customer: in.Customer, Period: link.Period, Net: documentFixed(n, scale), Tax: zero, Scale: scale, Rows: rows, Contributors: contributors, Adjustment: proof}
	if (s.taxBook != nil || sub.Currency != "USD") && bind(&basis) != nil {
		return bad()
	}
	hash, err := financialEvidenceDigest("issuance_source", basis)
	if err != nil {
		return bad()
	}
	return copyIssuanceSource(financialIssuanceSourceView{Basis: basis, Digest: hash}), nil
}

func (s *Server) draftSource(ws, request, digest, actor string) (financialIssuanceSourceView, error) {
	if _, ok := s.financialCharges[request]; ok {
		return s.selfChargeSource(ws, request, digest, actor)
	}
	return s.financialIssuanceSourceLocked(ws, request, digest, actor)
}

func (a *financialIssuance) selfSnapshot(p financialDraftRecord) (issuance.Snapshot, error) {
	d, err := a.documents.DocumentOf(p.Workspace, p.Spec.ID)
	v := d.Snapshot
	if err != nil || v.External || v.Number == "" || v.Workspace != p.Workspace || v.Class != issuance.ClassSelf || v.DraftDigest != p.Module.Digest || !reflect.DeepEqual(v.Draft, p.Draft) || v.IssuedAt.IsZero() {
		return issuance.Snapshot{}, commands.Fail(commands.EvidenceStale)
	}
	return v, nil
}

func documentClassMatches(mode, profile, class string) bool {
	return mode == selfMode && profile == selfProfile && class == issuance.ClassSelf || mode == "erp_issuance" && profile == "synthetic_erp_document_v1" && class == issuance.ClassERP
}

func expectedDocumentAmount(b financialIssuanceSource) string {
	if b.Schema == selfSchema && b.TaxApproval != "" {
		return b.TaxGross
	}
	if b.Schema == selfSchema && b.Adjustment != nil {
		return b.Adjustment.Total
	}
	return b.Subject.Amount
}

func (s *Server) issueSelfInvoice(ws, actor, id string) error {
	return s.authorizedSelfInvoice(ws, actor, id, "", false)
}

func (s *Server) authorizedSelfInvoice(ws, actor, id, job string, checkOnly bool) error {
	a := s.financialIssuance
	p := a.drafts[id]
	if p.Application == nil || !selfSetup(p.Application.Configuration.Spec) {
		return nil
	}
	basis := p.Application.Source.Basis
	period, err := time.Parse("2006-01", basis.Period)
	if err != nil {
		return refuse(commands.EvidenceStale)
	}
	month, err := gate.NewMonth(period.Year(), int(period.Month()))
	if err != nil {
		return refuse(commands.EvidenceStale)
	}
	auth := s.gate.Decide(s.answer, ConsoleClient, gate.Request{Action: gate.Issue, Kind: draftauthority.ResourceKind, Resource: gate.Resource{WorkspaceID: ws, CustomerID: basis.Customer, LegalEntityID: basis.Document.IssuerLegalEntityID, ContractID: basis.Contract.ContractID, Month: month, HasMonth: true}})
	if auth.Code == gate.AuthorityUnavailable {
		return refuse(commands.AuthorityUnavailable)
	}
	if !auth.Allowed {
		return refuse(commands.PermissionDenied)
	}
	if _, err := a.selfSnapshot(p); err == nil {
		if job != "" {
			return refuse(commands.EvidenceStale)
		}
		return nil
	}
	b := p.Application.Source.Basis
	v, e := s.selfChargeSource(ws, b.FinalRequest, b.FinalDigest, actor)
	if e != nil || !reflect.DeepEqual(v, p.Application.Source) || s.held() {
		return refuse(commands.EvidenceStale)
	}
	cfg := p.Application.Configuration
	current, e := a.ownedConfirmedConfiguration(ws, cfg.Spec.ID, cfg.Digest)
	if e != nil || !reflect.DeepEqual(current, cfg) {
		return refuse(commands.EvidenceStale)
	}
	if checkOnly {
		return nil
	}
	if s.claimInvoicePeriod(ws, b.Contract.ContractID, b.Period, id, p.Digest, job) != nil {
		return refuse(commands.PrerequisiteFailed)
	}
	if job != "" {
		_, err = a.documents.IssueApprovedSystem(ws, id, p.Module.Digest, issuance.Actor{ID: job, Kind: issuance.KindSystem})
	} else {
		_, err = a.documents.Issue(ws, id, issuance.Actor{ID: actor, Kind: issuance.KindHuman})
	}
	if err != nil {
		return refuse(commands.PrerequisiteFailed)
	}
	_, e = a.selfSnapshot(p)
	return e
}
