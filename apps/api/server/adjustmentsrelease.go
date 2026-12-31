package server

import (
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/adjustments"
	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

type adjustmentLineProof struct{ Line, Source, Adjusted string }
type adjustmentProof struct {
	ID, Subject, Run, Digest, Currency, Total, Difference string
	Lines                                                 []adjustmentLineProof
}

func (e *adjustmentHistory) subject(subject string) string {
	f := e.records[0].Fields
	if f["replaces"] == "" || subject == "" {
		return subject
	}
	return adjustmentHash("adjustment_replace_v1", subject, f["replaces"], f["replaces_subject"])
}
func (e *adjustmentHistory) proof() *adjustmentProof {
	v := e.view
	b := v.Draft.Base
	p := &adjustmentProof{ID: v.Draft.ID, Subject: e.subject(v.Subject), Run: b.Run, Digest: b.Digest, Currency: b.Currency, Total: v.Total, Difference: v.Adjustment}
	for _, l := range v.Lines {
		p.Lines = append(p.Lines, adjustmentLineProof{l.Line.ID, l.Line.Amount, l.Adjusted})
	}
	return p
}
func (e *adjustmentHistory) active() bool {
	return e != nil && e.view.State == adjustments.StateReleased && e.resolution == ""
}
func (h *adjustmentHost) active(ws, contract, period string) *adjustmentHistory {
	for k, e := range h.entries {
		if k.workspace == ws && e.active() && e.view.Draft.Contract == contract && e.view.Draft.From[:7] == period {
			return e
		}
	}
	return nil
}
func (h *adjustmentHost) replacement(ws string, d adjustments.Draft, f map[string]string) error {
	if f["replaces"] == "" {
		if f["replaces_subject"] != "" {
			return refuse(commands.InvalidRequest)
		}
		return nil
	}
	old := h.entry(ws, f["replaces"])
	if old == nil {
		return refuse(commands.PermissionDenied)
	}
	b := old.view.Draft
	if !old.active() || old.subject(old.view.Subject) != f["replaces_subject"] || d.Contract != b.Contract || d.Customer != b.Customer || d.From != b.From || d.Base.Currency != b.Base.Currency || d.Base.Run == b.Base.Run && d.Base.Digest == b.Base.Digest {
		return refuse(commands.EvidenceStale)
	}
	return nil
}
func (s *Server) adjustmentStale(ws string, e *adjustmentHistory) (bool, error) {
	if !s.closingUsable() || s.contracts == nil || s.chargeProducer == nil {
		return false, refuse(commands.DependencyUnavailable)
	}
	d := e.view.Draft
	period := d.From[:7]
	cycle := closingCyclePrefix + period
	if s.closing.closed(ws, cycle) {
		return false, nil
	}
	item, err := s.closing.registry.Item(ws, cycle, d.Contract, closing.StageApprove, time.Time{})
	if err != nil {
		return false, refuse(commands.DependencyUnavailable)
	}
	if item.State == closing.ItemWaived {
		return true, nil
	}
	_, refs, _, err := s.billRunTargetCandidates(ws, d.Contract, period)
	if err != nil {
		return false, refuse(commands.DependencyUnavailable)
	}
	for _, ref := range refs {
		if ref.id == d.Base.Run && ref.digest == d.Base.Digest {
			return false, nil
		}
	}
	return true, nil
}

func (s *Server) adjustmentBinding(ws, contract, period string) (*adjustmentProof, error) {
	if !s.adjustments.usable() || !s.closingUsable() {
		return nil, refuse(commands.DependencyUnavailable)
	}
	e := s.adjustments.active(ws, contract, period)
	var p *adjustmentProof
	if e != nil {
		p = e.proof()
	}
	if c := s.closing.close(ws, closingCyclePrefix+period); c != nil && c.State == closingCloseClosed {
		var frozen *adjustmentProof
		for _, customer := range c.Customers {
			if customer.Contract == contract {
				frozen = customer.Adjustment
			}
		}
		if !reflect.DeepEqual(p, frozen) {
			return nil, refuse(commands.DependencyUnavailable)
		}
		return frozen, nil
	}
	if e != nil {
		stale, err := s.adjustmentStale(ws, e)
		if err != nil {
			return nil, err
		}
		if stale {
			return nil, correctionRefuse("adjustment_superseded")
		}
	}
	return p, nil
}

func (s *Server) adjustmentForDocument(c chargeCandidate) (*adjustmentProof, error) {
	in := c.Envelope.Input
	b := in.Normalized.Binding
	p, err := s.adjustmentBinding(in.Workspace, b.Contract, b.Period)
	if err != nil {
		return nil, err
	}
	if p != nil && (p.Run != in.ID || p.Digest != c.Digest) {
		return nil, correctionRefuse("adjustment_missing")
	}
	return p, nil
}
func (s *Server) adjustmentDocumentCurrent(b financialDocumentBasis, c chargeCandidate) bool {
	p, err := s.adjustmentForDocument(c)
	return err == nil && reflect.DeepEqual(b.Adjustment, p)
}
func restateAdjustment(p *adjustmentProof, c chargeCandidate, charges map[string]rating.Charge, scale int) error {
	if p == nil {
		return nil
	}
	in := c.Envelope.Input
	if p.Run != in.ID || p.Digest != c.Digest || !validRequestID(p.ID) || !validPlanHash(p.Subject) || p.Currency != in.Normalized.Document.Currency || len(p.Lines) != len(charges) {
		return errCandidateInvalid
	}
	seen := map[string]bool{}
	sum := billRunZero()
	for _, line := range p.Lines {
		ch, ok := charges[line.Line]
		if line.Line == monthlyDocumentLine && !sameAmount(line.Adjusted, line.Source) || !ok || seen[line.Line] || ch.Amount != line.Source {
			return errCandidateInvalid
		}
		seen[line.Line] = true
		n, err := adjustmentNumber(line.Adjusted, scale)
		if err != nil || n.Sign() <= 0 {
			return errCandidateInvalid
		}
		amount, err := parseBillRunAmount(line.Adjusted)
		if err != nil {
			return errCandidateInvalid
		}
		sum = sum.plus(amount, 1)
		ch.Amount = amount.String()
		charges[line.Line] = ch
	}
	if !sameAmount(sum.String(), p.Total) {
		return errCandidateInvalid
	}
	return nil
}

func (s *Server) adjustmentPreflight(ws string, e *adjustmentHistory, c chargeCandidate) error {
	unavailable := correctionRefuse("document_path_unavailable")
	if s.cfg.Seed == SeedSample && s.selfConfiguration(ws, c) {
		if _, _, err := selfRows(c, e.proof()); err != nil {
			return unavailable
		}
		return nil
	}
	if s.cfg.Seed != SeedSample || s.documentERP == nil || s.financialIssuance == nil {
		return unavailable
	}
	conn, err := s.documentERP.documentContextERP(ws, c)
	if err != nil {
		return unavailable
	}
	v := e.view
	b := v.Draft.Base
	amount := c.Envelope.Result.Total
	if fx := c.Envelope.FXResult; fx != nil {
		amount = fx.Total
	}
	subject := approvals.Subject{Currency: b.Currency, Amount: amount, Digests: map[string]string{"result": c.Digest}}
	charges, _, err := documentCandidateShape(c, subject, conn)
	if err != nil {
		return unavailable
	}
	scale := conn.Connection.Scale
	for _, entry := range v.Entries {
		if !entry.Active {
			continue
		}
		text := entry.Entry.Amount
		if text == "" {
			text = entry.Entry.Target
		}
		if _, err := adjustmentNumber(text, scale); err != nil {
			return correctionRefuse("scale_unsupported")
		}
	}
	packet := financialDocumentPacket{Mode: "synthetic", Profile: "synthetic_individual_net_v1", Evidence: "adjustment", Request: strings.Repeat("a", maxRequestID), RequestDigest: c.Digest, Connection: conn.Connection.ID, ExpectedNet: v.Total, ExpectedTax: "0"}
	for _, l := range v.Lines {
		packet.Lines = append(packet.Lines, financialDocumentPacketLine{Line: l.Line.ID, Product: syntheticDocumentProduct, Quantity: "1", Unit: "unit", TaxCode: syntheticDocumentTax, Tax: "0", Evidence: "adjustment"})
	}
	raw, err := json.Marshal(packet)
	if err != nil {
		return unavailable
	}
	if _, err := parseDocumentPacket(string(raw)); err != nil {
		return unavailable
	}
	if err := restateAdjustment(e.proof(), c, charges, scale); err != nil {
		return unavailable
	}
	return nil
}

func (e *adjustmentHistory) releaseInput(r adjustmentRecord) (adjustments.Release, error) {
	rev, err := strconv.Atoi(r.Fields["revision"])
	if err != nil || strconv.Itoa(rev) != r.Fields["revision"] {
		return adjustments.Release{}, refuse(commands.InvalidRequest)
	}
	if e.view.State == adjustments.StateWithdrawn {
		return adjustments.Release{}, correctionRefuse("withdrawn")
	}
	if rev != e.view.Revision {
		return adjustments.Release{}, refuse(commands.EvidenceStale)
	}
	if adjustmentState(e.view) != "submitted" {
		return adjustments.Release{}, correctionRefuse("not_submitted")
	}
	if r.Fields["subject"] != e.subject(e.view.Subject) {
		return adjustments.Release{}, refuse(commands.EvidenceStale)
	}
	if e.involved(r.Actor) {
		return adjustments.Release{}, refuse(commands.SelfApprovalDenied)
	}
	a := adjustments.Actor{ID: r.Actor, Kind: adjustments.KindHuman}
	return adjustments.Release{Request: "adjustment-release:" + r.ID, Revision: rev, Subject: e.view.Subject, Base: e.view.Draft.Base, Approval: "adjustment-approval:" + r.ID, Approvers: []adjustments.Actor{a}}, nil
}
func (e *adjustmentHistory) retireDigest(r adjustmentRecord) string {
	d := e.view.Draft
	return adjustmentHash("adjustment_retire_v1", r.Workspace, closingCyclePrefix+d.From[:7], d.Contract, r.ID, r.Fields["subject"], r.Fields["request"], r.Actor, r.Rationale)
}
func (e *adjustmentHistory) checkRetire(r adjustmentRecord) error {
	f := r.Fields
	if !e.active() {
		return refuse(commands.InvalidStage)
	}
	if f["subject"] != e.subject(e.view.Subject) {
		return refuse(commands.EvidenceStale)
	}
	if r.Op == "retire_request" {
		for _, old := range e.records {
			if old.Op == r.Op && old.Fields["request"] == f["request"] {
				return refuse(commands.InvalidStage)
			}
		}
		return nil
	}
	q := e.retirement
	if q == nil {
		return refuse(commands.InvalidStage)
	}
	if q.Fields["request"] != f["request"] || e.retireDigest(*q) != f["request_digest"] {
		return refuse(commands.EvidenceStale)
	}
	if r.Op == "retire_approve" && q.Actor == r.Actor {
		return refuse(commands.SelfApprovalDenied)
	}
	if r.Op == "retire_cancel" && q.Actor != r.Actor {
		return refuse(commands.PermissionDenied)
	}
	return nil
}
func (s *Server) resolveAdjustment(e *adjustmentHistory, r adjustmentRecord) (map[string]string, error) {
	if err := e.checkRetire(r); err != nil {
		return nil, err
	}
	if r.Op != "retire_cancel" {
		stale, err := s.adjustmentStale(r.Workspace, e)
		if err != nil {
			return nil, err
		}
		if !stale {
			return nil, refuse(commands.EvidenceStale)
		}
	}
	return s.persistAdjustment(r)
}
func (s *Server) checkReplacement(ws string, d adjustments.Draft, f map[string]string) error {
	if err := s.adjustments.replacement(ws, d, f); err != nil {
		return err
	}
	if f["replaces"] != "" {
		stale, err := s.adjustmentStale(ws, s.adjustments.entry(ws, f["replaces"]))
		if err != nil {
			return err
		}
		if !stale {
			return refuse(commands.EvidenceStale)
		}
	}
	return nil
}
func adjustmentBlocked(err error) bool {
	var f *commands.Failure
	return errors.As(err, &f) && len(f.Fields) > 0 && strings.HasPrefix(f.Fields[0], "adjustment_")
}

func (s *Server) adjustmentFigures(ws, period string, row *billRunRowRead, current []closingCandidateRef, figures []billRunFigure) error {
	p, err := s.adjustmentBinding(ws, row.Contract, period)
	if err != nil && !adjustmentBlocked(err) {
		return err
	}
	if e := s.adjustments.active(ws, row.Contract, period); e != nil {
		v := e.view
		row.Adjustments = []map[string]string{{"id": v.Draft.ID, "candidate": v.Draft.Base.Run, "state": adjustmentState(v), "currency": v.Draft.Base.Currency, "total": v.Total, "difference": v.Adjustment, "subject": e.subject(v.Subject)}}
	}
	if err != nil {
		row.AdjustmentBlocked = true
		row.Margin = []billRunMargin{}
		return nil
	}
	row.adjustedFigures = append([]billRunFigure(nil), figures...)
	matched := false
	for i, ref := range current {
		f := &row.adjustedFigures[i]
		if fx := ref.view.Envelope.FXResult; fx != nil {
			f.currency, f.charge, f.costable, f.cost = fx.Currency, fx.Total, false, ""
		}
		if p != nil && ref.id == p.Run && ref.digest == p.Digest {
			if matched || p.Currency != f.currency {
				return errBillRunUnavailable
			}
			f.charge = p.Total
			matched = true
		}
	}
	if p != nil && !matched {
		return errBillRunUnavailable
	}
	row.Adjusted, row.Margin, err = billRunFigures(row.adjustedFigures)
	return err
}
