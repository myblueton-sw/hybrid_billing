package server

import (
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

type correctionLive interface {
	document(workspace, actor, id string) (correctionDoc, bool, error)
	root(workspace string, d correctionDoc) (string, error)
	current(workspace string, d correctionDoc) (bool, error)
	evidence(workspace string, d correctionDoc) (bool, error)
}

type serverCorrectionLive struct {
	s *Server
}

func (l serverCorrectionLive) document(workspace, actor, id string) (correctionDoc, bool, error) {
	s := l.s
	a := s.financialIssuance
	if s.cfg.Seed != SeedSample || a == nil {
		return correctionDoc{}, false, refuse(commands.UnsupportedCapability)
	}
	if owned, ok := a.drafts[id]; !ok || owned.Workspace != workspace {
		return correctionDoc{}, false, refuse(commands.PermissionDenied)
	}
	p, err := a.inspectDraftRecord(workspace, actor, id)
	if err != nil {
		return correctionDoc{}, false, err
	}
	source, err := draftOriginSource(p.Draft)
	if err != nil {
		return correctionDoc{}, false, err
	}
	d := p.Draft.Draft
	b := source.Basis
	doc := correctionDoc{Draft: id, DraftDigest: p.Draft.Digest, Kind: d.Kind, Customer: d.Customer, Entity: d.Entity, Contract: d.Contract, Currency: d.Currency, Scale: d.Scale,
		Submitter: p.Draft.Module.Submitter, Approver: p.Draft.Module.Approver, Period: b.Period, Candidate: b.Candidate, CandidateDigest: b.CandidateDigest}
	total, ok := correctionParse(d.Total, d.Scale)
	if !ok {
		return correctionDoc{}, false, refuse(commands.EvidenceStale)
	}
	doc.Total = correctionFormat(total, d.Scale)
	for _, line := range d.Lines {
		amount, ok := correctionParse(line.Amount, d.Scale)
		if !ok {
			return correctionDoc{}, false, refuse(commands.EvidenceStale)
		}
		doc.Lines = append(doc.Lines, correctionDocLine{Amount: correctionFormat(amount, d.Scale), Tax: line.Tax})
	}
	if s.chargeProducer != nil {
		value, _, err := s.chargeProducer.candidates.financialRecord(workspace, b.Candidate)
		if err == nil && value.Envelope.Input.FX != nil {
			doc.FXSnapshot = value.Envelope.Input.FX.Snapshot
		}
	}
	issued := p.HasReview && p.Review.State == billRunIssuedReview && p.Module == billRunIssuedModule
	if issued && (b.TaxApproval != "" || b.ERPAcceptance != "" || b.ERPExternal != "" || b.TaxGross != "") {
		if !s.bindCreditBasis(b, &doc) {
			return correctionDoc{}, false, refuse(commands.EvidenceStale)
		}
	}
	return doc, issued, nil
}

func (l serverCorrectionLive) root(workspace string, d correctionDoc) (string, error) {
	s := l.s
	if !s.closingUsable() {
		return "", refuse(commands.DependencyUnavailable)
	}
	cycle := closingCyclePrefix + d.Period
	if !s.closing.closed(workspace, cycle) {
		return reasonRunNotClosed, nil
	}
	v, err := s.closing.registry.Item(workspace, cycle, d.Contract, closing.StageIssue, time.Time{})
	if err != nil {
		return reasonDocumentNotEvidence, nil
	}
	evidence, done := lastCompletion(v)
	if !done || evidence.Reference != d.Draft {
		return reasonDocumentNotEvidence, nil
	}
	covered, err := s.issueCandidates(workspace, cycle, d.Contract, d.Period)
	if err != nil {
		return "", err
	}
	if !coveredCandidate(covered, d.Candidate, d.CandidateDigest) {
		return reasonDocumentNotEvidence, nil
	}
	return "", nil
}

func (l serverCorrectionLive) current(workspace string, d correctionDoc) (bool, error) {
	_, current, _, err := l.s.billRunTargetCandidates(workspace, d.Contract, d.Period)
	if err != nil {
		return false, refuse(commands.DependencyUnavailable)
	}
	for _, ref := range current {
		if ref.id == d.Candidate && ref.digest == d.CandidateDigest {
			return true, nil
		}
	}
	return false, nil
}

func (l serverCorrectionLive) evidence(workspace string, d correctionDoc) (bool, error) {
	s := l.s
	if !s.closingUsable() {
		return false, refuse(commands.DependencyUnavailable)
	}
	v, err := s.closing.registry.Item(workspace, closingCyclePrefix+d.Period, d.Contract, closing.StageIssue, time.Time{})
	if err != nil {
		return false, nil
	}
	evidence, done := lastCompletion(v)
	return done && evidence.Reference == d.Draft, nil
}

var correctionProposalStores = []fallibleProposalStore{{name: "correction_requests", prefix: "correction", rechecked: false, tally: correctionRequestTally}}

func correctionRequestTally(s *Server) (map[string]int, error) {
	out := map[string]int{}
	h := s.corrections
	if h == nil {
		return out, nil
	}
	if !h.usable() || s.faulty("corrections-impact") {
		return nil, gate.ErrUnavailable
	}
	if sp := h.spaces[s.bootWorkspace]; sp != nil {
		for _, e := range sp.entries {
			if e.state == correctionStateRequested {
				out[e.request.Actor]++
			}
		}
	}
	return out, nil
}
