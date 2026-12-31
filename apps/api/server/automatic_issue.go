package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/draftauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/issuance"
)

func (s *Server) automaticTax(b *financialIssuanceSource, sub approvals.Subject, operator string) error {
	f := s.taxBook
	entry := f.latest[b.FinalRequest]
	if entry.Workspace != b.Workspace || entry.Preparer == operator || entry.ConfirmedBy == "" || entry.ConfirmedBy == entry.Preparer || entry.ConfirmedBy != b.Decision.Actor {
		return errTaxEvidence
	}
	receipt, e := entry.receipt(true)
	if e != nil || receipt.Status != "approved" || receipt.Snapshot.Preview.Evidence.ERP {
		return errTaxEvidence
	}
	op := taxOperation{Request: b.FinalRequest, ChargeDigest: b.FinalDigest, Revision: entry.Revision}
	current, e := f.snapshotFacts(b.Workspace, op, sub, func(bundle taxBundle) (taxPreview, error) { return s.invoiceTaxFacts(b.Workspace, bundle) })
	if e != nil {
		return errTaxEvidence
	}
	hash, e := normalizedDigest(current)
	if e != nil || hash != entry.Digest {
		return errTaxEvidence
	}
	return applyConfirmedTax(b, entry.Preparer, receipt)
}

func (s *Server) autoDraft(m mandate, period string) (financialDraftObservation, string, bool) {
	a := s.financialIssuance
	p := m.Policy
	var result financialDraftObservation
	var cycle string
	ids, e := s.closing.registry.Cycles(p.Workspace)
	if e != nil {
		return result, "", false
	}
	for _, id := range ids {
		v, e := s.closing.registry.CycleOf(p.Workspace, id)
		if e != nil {
			return result, "", false
		}
		if v.Cycle.Period == period && slices.Contains(v.Targets, p.Contract) && !s.closing.closed(p.Workspace, id) {
			if cycle != "" {
				return result, "", false
			}
			cycle = id
		}
	}
	if cycle == "" {
		return result, "", false
	}
	found := false
	for id, d := range a.drafts {
		if d.Workspace != p.Workspace || d.Application == nil {
			continue
		}
		b := d.Application.Source.Basis
		if b.Contract.ContractID != p.Contract || b.Period != period {
			continue
		}
		observed, e := a.retainedDraft(p.Workspace, id)
		if e != nil {
			return result, "", false
		}
		if !observed.HasReview || observed.Review.State != "approved" {
			continue
		}
		if found {
			return result, "", false
		}
		found = true
		result = a.observeDraft(observed)
	}
	return result, cycle, found
}

func (s *Server) autoReady(m mandate, v scheduledInvoice, obs financialDraftObservation, period string) string {
	p := m.Policy
	a := s.financialIssuance
	d := obs.Draft
	cfg := d.Application.Configuration
	b := d.Application.Source.Basis
	if p.Route != nil && !m.Paused {
		if m.Managed {
			if _, ok := s.settingsRate(p, obs); !ok {
				return "route"
			}
		}
		if _, ok := deliveryLines(*p.Route, b); !ok {
			return "route"
		}
	}
	if !selfSetup(cfg.Spec) || cfg.Digest != p.Configuration || p.Customer != b.Customer || b.Document.IssuerLegalEntityID != p.Issuer || b.Subject.Currency != p.Currency || b.Adjustment != nil || !validPlanHash(b.TaxApproval) || b.Schema != selfSchema || d.Draft.Original != "" || obs.Review.Actor == p.Operator {
		return "scope"
	}
	if a.draftActor(p.Workspace, d.Submitter, draftauthority.Submit) != nil || a.draftActor(p.Workspace, obs.Review.Actor, draftauthority.Approve) != nil {
		return "review"
	}
	if s.validateIssueObservation(p.Workspace, v.cycle, period, p.Contract, d.Digest, obs) != nil {
		return "coverage"
	}
	if stale, err := s.issueEvidenceStale(p.Workspace, v.cycle, period, p.Contract, v.draft); err != nil || stale {
		return "stale"
	}
	if err := s.closing.registry.CheckComplete(p.Workspace, v.cycle, p.Contract, closing.StageIssue, closing.Evidence{Kind: closing.EvidenceInternal, Reference: v.draft}, closing.Actor{ID: p.Operator, Kind: closing.KindHuman}); err != nil {
		return "closing"
	}
	current, e := a.ownedConfirmedConfiguration(p.Workspace, cfg.Spec.ID, cfg.Digest)
	if e != nil || !reflect.DeepEqual(current, cfg) {
		return "configuration"
	}
	subject, e := s.currentChargeFacts(p.Workspace, b.FinalRequest, b.FinalDigest, approvals.Actor{ID: v.job, Kind: approvals.KindSystem})
	if e != nil {
		return "charge"
	}
	src, e := s.selfSourceFacts(p.Workspace, b.FinalRequest, b.FinalDigest, subject, func(next *financialIssuanceSource) error { return s.automaticTax(next, subject, p.Operator) })
	if e != nil || !reflect.DeepEqual(src, d.Application.Source) {
		return "tax"
	}
	return ""
}

func (s *Server) attemptAutomatic(m mandate, now time.Time) string {
	p := m.Policy
	r, ok := selfRegion(p.Currency)
	if !ok {
		return "scope"
	}
	loc, e := time.LoadLocation(r.Zone)
	if e != nil {
		return "zone"
	}
	local := now.In(loc)
	period := time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, loc).AddDate(0, -1, 0).Format("2006-01")
	due, e := m.Plan.due(period)
	if e != nil || local.Day() != due.Day() || now.Before(due) || period < p.First || period > p.Last {
		return "waiting"
	}
	if !s.activeMandate(m, period) {
		return "authority"
	}
	claim, _ := normalizedDigest([]string{p.Workspace, p.Contract, period})
	if state := automaticClaimState(s.cfg.InvoicePlanDir, claim); state != "" {
		return state
	}
	if s.demoOdoo != nil {
		return s.issueDemoOdoo(m, claim, now)
	}
	obs, cycle, ok := s.autoDraft(m, period)
	if !ok {
		return "awaiting_approval"
	}
	d := obs.Draft
	if m.Managed && period == p.First && d.Digest != m.SourceDigest {
		return "stale"
	}
	job := "monthly-" + claim
	v := scheduledInvoice{workspace: p.Workspace, operator: p.Operator, contract: p.Contract, draft: d.Spec.ID, digest: d.Digest, cycle: cycle, due: due, job: job}
	if _, armed := s.invoiceQueue[[2]string{p.Workspace, v.draft}]; armed {
		return "armed"
	}
	if reason := s.autoReady(m, v, obs, period); reason != "" {
		return reason
	}
	if _, err := s.financialIssuance.selfSnapshot(d); err == nil {
		return "issued"
	}
	if !s.activeMandate(m, period) || s.clock().In(loc).Format(time.DateOnly) != due.Format(time.DateOnly) {
		return "changed"
	}
	if s.claimInvoicePeriod(p.Workspace, p.Contract, period, v.draft, d.Digest, job) != nil {
		return "reconcile"
	}
	issued, e := s.financialIssuance.documents.IssueApprovedSystem(p.Workspace, v.draft, d.Module.Digest, issuance.Actor{ID: job, Kind: issuance.KindSystem})
	if e != nil || !s.recordScheduledInvoice(v) {
		return "reconcile"
	}
	s.counter++
	if !m.Paused && m.Policy.Route != nil && !s.queueDispatch(m, d, issued.Snapshot) {
		return "reconcile"
	}
	receipt := scheduledReceipt{Number: issued.Snapshot.Number, Draft: v.draft, DraftDigest: v.digest, SnapshotDigest: issued.Snapshot.Digest}
	raw, e := json.Marshal(receipt)
	if e != nil || exclusiveInvoiceFile(s.cfg.InvoicePlanDir, "complete-"+job+".json", raw) != nil {
		delete(s.automation.pending, job)
		return "reconcile"
	}
	return "issued"
}

func (s *Server) runAutomatic() {
	s.domain.Lock()
	defer s.domain.Unlock()
	defer func() {
		if recover() != nil {
			s.enterHold("automatic_invoice_interrupted")
		}
	}()
	if s.held() {
		return
	}
	if s.sweepRoles() {
		s.counter++
	}
	for contract, m := range s.automation.policies {
		if m.Reviewer == "" {
			continue
		}
		select {
		case <-s.stop:
			return
		default:
		}
		if !s.checkStanding(m) {
			continue
		}
		status := s.attemptAutomatic(m, s.clock())
		if s.automation.last[contract] != status {
			s.automation.last[contract] = status
			s.log.Info("automatic_invoice", "policy", m.Digest, "state", status)
		}
	}
}

func (s *Server) startAutomation() {
	s.automation = &automationState{policies: make(map[string]mandate), last: make(map[string]string), pending: make(map[string]dispatch)}
	s.automation.checks = make(map[string]*mappingCheck)
	if s.demoOdoo != nil {
		s.resumeDemoStatus(s.demoOdooOption())
	}
	s.workers.Add(3)
	go func() { defer s.workers.Done(); every(time.Second, s.stop, nil, s.runMappingCheck) }()
	go func() { defer s.workers.Done(); every(time.Second, s.stop, nil, s.runAutomatic) }()
	go func() { defer s.workers.Done(); every(time.Second, s.stop, nil, s.runDispatch) }()
}

func automaticClaimState(dir, key string) string {
	name := "claim-" + key + ".json"
	if _, e := os.Lstat(filepath.Join(dir, name)); os.IsNotExist(e) {
		return ""
	}
	var claim struct{ Workspace, Contract, Period, Draft, Digest, Job string }
	if !readPrivate(dir, name, &claim) {
		return "reconcile"
	}
	if claim.Job != "monthly-"+key {
		return "claimed"
	}
	var receipt scheduledReceipt
	if !readPrivate(dir, "complete-"+claim.Job+".json", &receipt) || receipt.Draft != claim.Draft || receipt.DraftDigest != claim.Digest || receipt.Number == "" || !validPlanHash(receipt.SnapshotDigest) {
		return "reconcile"
	}
	return "claimed"
}
