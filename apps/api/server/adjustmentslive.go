package server

import (
	"errors"
	"math/big"
	"slices"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/adjustments"
	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

func adjustmentNumber(text string, scale int) (*big.Int, error) {
	abs := strings.TrimPrefix(text, "-")
	n, ok := correctionParse(abs, min(scale, 4))
	if !ok {
		if _, valid := correctionParse(abs, 64); valid {
			return nil, correctionRefuse("scale_unsupported")
		}
		return nil, refuse(commands.InvalidRequest)
	}
	if abs != text {
		n.Neg(n)
	}
	return n, nil
}

func adjustmentAmounts(v adjustments.View, add adjustments.Entry, remove string) error {
	scale := v.Draft.Base.Scale
	lines := map[string]*big.Int{}
	for _, line := range v.Draft.Lines {
		n, err := adjustmentNumber(line.Amount, scale)
		if err != nil {
			return err
		}
		lines[line.ID] = n
	}
	apply := func(a adjustments.Entry) error {
		x := lines[a.Line]
		if x == nil {
			return correctionRefuse("line_unknown")
		}
		value := a.Amount
		if a.Kind == adjustments.EntryTargetTotal {
			value = a.Target
		}
		n, err := adjustmentNumber(value, scale)
		if err != nil {
			return err
		}
		if a.Kind == adjustments.EntryFixed {
			x.Add(x, n)
		} else {
			x.Set(n)
		}
		return nil
	}
	for _, e := range v.Entries {
		if e.Active && e.Entry.ID != remove {
			if err := apply(e.Entry); err != nil {
				return err
			}
		}
	}
	if add.Kind != "" {
		if err := apply(add); err != nil {
			return err
		}
	}
	total := new(big.Int)
	positive := true
	for _, x := range lines {
		total.Add(total, x)
		positive = positive && x.Sign() > 0
	}
	if total.Sign() < 0 {
		return correctionRefuse("negative_total")
	}
	if !positive {
		return correctionRefuse("nonpositive_line")
	}
	return nil
}

func validAdjustmentDraft(d adjustments.Draft) bool {
	if len(d.From) < 7 || d.Base.Scale < 0 || d.Base.Scale > 8 {
		return false
	}
	p, ok := correctionPeriod(d.From[:7])
	return ok && p.From == d.From && p.To == d.To && adjustmentAmounts(adjustments.View{Draft: d}, adjustments.Entry{}, "") == nil
}

func adjustmentDraft(id string, c chargeCandidate) (*adjustments.Draft, error) {
	in, result, fx := c.Envelope.Input, c.Envelope.Result, c.Envelope.FXResult
	b := in.Normalized.Binding
	p, ok := correctionPeriod(b.Period)
	fee, monthly := monthlyCharge(c)
	expected := len(in.Lines)
	if monthly {
		expected++
	}
	if !ok || len(in.Lines) == 0 || expected != len(result.Charges) || len(result.Excluded) != 0 {
		return nil, correctionRefuse("candidate_mismatch")
	}
	if expected > financialDocumentLimit {
		return nil, correctionRefuse("limit")
	}
	quantum, mode := result.Quantum, result.Mode
	sub := approvals.Subject{Currency: result.Currency, Amount: result.Total}
	if fx != nil {
		sub.Currency, sub.Amount = fx.Currency, fx.Total
		for i, line := range fx.Charges.Lines {
			if line.Rate == nil {
				return nil, correctionRefuse("fx_unsupported")
			}
			if i == 0 {
				quantum, mode = line.Rate.Quantum, line.Rate.AmountMode
			}
			if quantum != line.Rate.Quantum || mode != line.Rate.AmountMode {
				return nil, correctionRefuse("fx_unsupported")
			}
		}
	}
	_, billed, ok := documentBilled(c, sub)
	if !ok {
		return nil, correctionRefuse("fx_unsupported")
	}
	_, fraction, _ := strings.Cut(quantum, ".")
	base := adjustments.Base{Run: in.ID, Digest: c.Digest, Currency: sub.Currency, Scale: len(fraction), Mode: mode}
	d := &adjustments.Draft{ID: id, Customer: in.Customer, Contract: b.Contract, From: p.From, To: p.To, Base: base}
	quantities := map[string]string{}
	for _, line := range in.Lines {
		if line.ID == monthlyDocumentLine {
			return nil, correctionRefuse("candidate_mismatch")
		}
		if strings.HasPrefix(line.Quantity, "-") {
			return nil, correctionRefuse("negative_quantity")
		}
		quantities[line.ID] = line.Quantity
	}
	if monthly {
		quantities[monthlyDocumentLine] = "1"
	}
	sum := new(big.Int)
	for _, charge := range billed {
		if monthly && charge == fee {
			charge.Line, charge.Kind = monthlyDocumentLine, rating.Rated
		}
		q, ok := quantities[charge.Line]
		if !ok || charge.Kind != rating.Rated {
			return nil, correctionRefuse("candidate_mismatch")
		}
		delete(quantities, charge.Line)
		n, err := adjustmentNumber(charge.Amount, base.Scale)
		if err != nil {
			return nil, err
		}
		if n.Sign() <= 0 {
			return nil, correctionRefuse("nonpositive_line")
		}
		sum.Add(sum, n)
		d.Lines = append(d.Lines, adjustments.SourceLine{ID: charge.Line, Charge: charge.Rule, Quantity: q, Amount: charge.Amount})
	}
	total, err := adjustmentNumber(sub.Amount, base.Scale)
	if err != nil {
		return nil, err
	}
	if sum.Cmp(total) != 0 {
		return nil, correctionRefuse("candidate_mismatch")
	}
	return d, nil
}

func (s *Server) adjustmentCandidate(ws, id, digest string) (chargeCandidate, error) {
	unavailable := refuse(commands.DependencyUnavailable)
	if s.chargeProducer == nil || !s.closingUsable() || s.contracts == nil {
		return chargeCandidate{}, unavailable
	}
	c, _, err := s.chargeProducer.candidates.financialRecord(ws, id)
	if errors.Is(err, errCandidateMissing) || errors.Is(err, errCandidateInvalid) {
		return c, refuse(commands.PermissionDenied)
	}
	if err != nil {
		return c, unavailable
	}
	if c.Digest != digest {
		return c, refuse(commands.EvidenceStale)
	}
	b := c.Envelope.Input.Normalized.Binding
	_, refs, _, err := s.billRunTargetCandidates(ws, b.Contract, b.Period)
	if err != nil {
		return c, unavailable
	}
	if !slices.ContainsFunc(refs, func(ref closingCandidateRef) bool { return ref.id == id && ref.digest == digest }) {
		return c, correctionRefuse("candidate_not_current")
	}
	cycle := closingCyclePrefix + b.Period
	v, err := s.closing.registry.CycleOf(ws, cycle)
	if errors.Is(err, closing.ErrNotFound) || err == nil && !slices.Contains(v.Targets, b.Contract) {
		return c, correctionRefuse("target_missing")
	}
	if err != nil {
		return c, unavailable
	}
	if s.closing.closed(ws, cycle) {
		return c, correctionRefuse("run_closed")
	}
	for _, stage := range []string{closing.StageIssue, closing.StageApprove} {
		item, err := s.closing.registry.Item(ws, cycle, b.Contract, stage, time.Time{})
		if err != nil {
			return c, unavailable
		}
		if stage == closing.StageIssue && item.State == closing.ItemDone {
			return c, correctionRefuse("document_issued")
		}
		if item.State == closing.ItemWaived {
			return c, correctionRefuse("contract_waived")
		}
	}
	return c, nil
}

var adjustmentProposalStores = []fallibleProposalStore{{name: "adjustment_drafts", prefix: "adjustment", rechecked: false, tally: adjustmentTally}}

func adjustmentTally(s *Server) (map[string]int, error) {
	out := map[string]int{}
	if s.adjustments == nil {
		return out, nil
	}
	if !s.adjustments.usable() {
		return nil, gate.ErrUnavailable
	}
	for k, e := range s.adjustments.entries {
		if k.workspace == s.bootWorkspace && e.retirement != nil {
			out[e.retirement.Actor]++
		}
		if k.workspace == s.bootWorkspace && e.view.State == adjustments.StateOpen {
			out[e.view.Opener.ID]++
		}
	}
	return out, nil
}
func (s *Server) adjustmentCloseGate(ws, period string) error {
	if !s.adjustments.usable() {
		return refuse(commands.DependencyUnavailable)
	}
	for k, e := range s.adjustments.entries {
		if k.workspace == ws && e.view.Draft.From[:7] == period && e.view.State == adjustments.StateOpen {
			return correctionRefuse("adjustment_pending")
		}
	}
	return nil
}

func (s *Server) pendingAdjustment(ws, contract, period string) bool {
	if !s.adjustments.usable() {
		return true
	}
	for k, e := range s.adjustments.entries {
		d := e.view.Draft
		if k.workspace == ws && e.view.State == adjustments.StateOpen && d.Contract == contract && strings.HasPrefix(d.From, period+"-") {
			return true
		}
	}
	return false
}

func (s *Server) adjustmentPrepared(ws string, c chargeCandidate) bool {
	if f := s.taxBook; f != nil && ws == f.workspace && len(f.sales) > 0 {
		in := c.Envelope.Input
		projected := s.replayERP(c)
		if projected.Digest != c.Digest || f.reservedSources(c) || f.reservedSources(projected) {
			return true
		}
		for _, sale := range f.sales {
			if sale.overlaps(in.Customer, in.Normalized.Binding.Contract, in.Normalized.Binding.Period, c.Digest) {
				return true
			}
		}
	}
	a := s.documentERP
	if a == nil {
		return false
	}
	in := c.Envelope.Input
	scope := in.Normalized.Binding
	for k, o := range a.owners {
		if k[0] != ws || o.submission.Customer != in.Customer || o.submission.Period != scope.Period {
			continue
		}
		found := false
		for key, doc := range a.documents {
			if key[0] != ws || doc.review.Digest != o.basis {
				continue
			}
			_, b, err := a.governedDocument(ws, key[1], o.basis)
			if found || err != nil || b.Candidate == in.ID || b.Document == in.Normalized.Document && b.CandidateDigest == c.Digest {
				return true
			}
			other, _, err := s.chargeProducer.candidates.financialRecord(ws, b.Candidate)
			if err != nil || other.Envelope.Input.Normalized.Binding.Contract == scope.Contract {
				return true
			}
			found = true
		}
		if !found {
			return true
		}
	}
	return false
}
