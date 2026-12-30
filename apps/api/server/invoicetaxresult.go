package server

import (
	"reflect"
	"slices"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

func (f *taxFreeze) acceptERPReceipt(ws, raw, gross string) error {
	s := f.server
	s.domain.Lock()
	defer s.domain.Unlock()
	if f != s.taxBook || f.stopped || f.workspace != ws || s.held() || gross == "" || len(gross) > 64 {
		return errTaxEvidence
	}
	p, err := parseResultPacket(raw)
	if err != nil {
		return errTaxEvidence
	}
	key := p.Preparation
	state, ok := f.sales[key]
	if !ok || state.Ready == "" {
		return errTaxEvidence
	}
	packet := saleReceipt{Raw: raw, Gross: gross}
	if slices.Contains(state.History, packet) {
		return nil
	}
	if f.writeSale(saleEvent{Workspace: ws, Key: key, Action: "receipt", Receipt: &packet}) != nil {
		if !state.Held && f.writeSale(saleEvent{Workspace: ws, Key: key, Action: "hold"}) != nil {
			f.stopped = true
		}
		return errTaxEvidence
	}
	return nil
}

func (a *financialERP) investigateSaleLocked(ws, key, actor, previous, current, reference string) error {
	f := a.server.taxBook
	if f == nil || f.stopped || f.workspace != ws || a.server.documentERP != a || a.server.held() || a.resultPermission(ws, actor, gate.ViewCost) != nil || a.resultPermission(ws, actor, gate.ProposeERPResult) != nil || a.server.stepUpCheck(a.server.caller, actor, "result_evidence.propose", key) != "" {
		return errTaxEvidence
	}
	return f.writeSale(saleEvent{Workspace: ws, Key: key, Action: "investigate", Actor: actor, Reference: reference, Previous: previous, Digest: current})
}

func (a *financialERP) acceptedResult(b financialERPResultBasis, raw, proposer string) (string, error) {
	f := a.server.taxBook
	if f == nil && b.Document.TaxApproval == "" && b.Acceptance == "" {
		return "", nil
	}
	stale := commands.Fail(commands.EvidenceStale)
	if f == nil || f.stopped || a.server.documentERP != a || b.Workspace != f.workspace || b.Document.TaxApproval == "" || len(b.Comparison) != 0 {
		return "", stale
	}
	p := b.Packet
	state, ok := f.sales[p.Preparation]
	if !ok || state.Held || len(state.History) == 0 || state.Current == "" || p.External != state.External || p.Revision != state.Revision || p.PreparationDigest != state.Ready || b.Preparation.Digest != state.Ready || b.DocumentDigest != state.Reservation.Basis || !reflect.DeepEqual(state.Reservation.Submission, b.Preparation.Submission) {
		return "", stale
	}
	last := state.History[len(state.History)-1]
	digest, err := normalizedDigest(last)
	if err != nil || digest != state.Current || raw != last.Raw || b.SourceDigest != resultSourceDigest(raw) || p.Currency != b.Document.Document.Currency || p.Customer != b.Preparation.Submission.Customer || p.Period != b.Preparation.Submission.Period || p.Connection != b.Preparation.Submission.Connection {
		return "", stale
	}
	issues, total, err := compareResult(p, b.Document, b.Preparation)
	if err != nil || len(issues) != 0 || total != b.Total || total != b.Preparation.Total {
		return "", stale
	}
	gross, err := financialFinalGross(total, b.Document.Connection.Connection.Scale)
	if err != nil || gross != last.Gross || gross != b.Document.TaxGross || gross != b.Preparation.Submission.TaxGross {
		return "", stale
	}
	inv := state.Investigation
	if len(state.History) > 1 && (inv.Action != "investigate" || inv.Digest != state.Current || inv.Actor != proposer || a.resultStanding(b.Workspace, inv.Actor, gate.ViewCost) != nil || a.resultStanding(b.Workspace, inv.Actor, gate.ProposeERPResult) != nil) {
		return "", stale
	}
	seal, err := normalizedDigest(struct {
		Receipt       string
		Investigation saleEvent
	}{state.Current, inv})
	if err != nil || b.Acceptance != "" && b.Acceptance != seal {
		return "", stale
	}
	return seal, nil
}

func (a *financialERP) currentAcceptance(b financialERPResultBasis, r financialERPResultRecord) error {
	seal, err := a.acceptedResult(b, r.raw, r.review.Proposer)
	if err != nil || seal != b.Acceptance {
		return commands.Fail(commands.EvidenceStale)
	}
	return nil
}

func (f *taxFreeze) beginApplication(b financialERPResultBasis, actor, digest string, owned bool) error {
	key := b.Packet.Preparation
	state := f.sales[key]
	event := saleEvent{Workspace: b.Workspace, Key: key, Action: "intent", Reference: b.ID, Actor: actor, Digest: digest, Previous: state.Current}
	if owned {
		if state.Held || !reflect.DeepEqual(state.Intent, event) {
			return errTaxEvidence
		}
		return nil
	}
	return f.writeSale(event)
}

func (f *taxFreeze) finishApplication(b financialERPResultBasis, digest, receipt string) error {
	key := b.Packet.Preparation
	state := f.sales[key]
	if state.Held || state.Intent.Digest != digest {
		return errTaxEvidence
	}
	if state.Completion == receipt {
		return nil
	}
	return f.writeSale(saleEvent{Workspace: b.Workspace, Key: key, Action: "complete", Previous: digest, Digest: receipt})
}

func (a *financialERP) saleHistoryLocked(ws, key, actor string) ([]saleReceipt, error) {
	f := a.server.taxBook
	if f == nil || f.stopped || f.workspace != ws || a.server.documentERP != a || a.server.held() || a.resultPermission(ws, actor, gate.ViewCost) != nil {
		return nil, errTaxEvidence
	}
	s, ok := f.sales[key]
	if !ok {
		return nil, errTaxEvidence
	}
	return slices.Clone(s.History), nil
}
