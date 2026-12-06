package marketplace

import "time"

type RemitState struct {
	Transaction string
	Settlement  string
	Revision    int
	Evidence    string
	State       string
	Author      string
	Approver    string
	WrittenAt   time.Time
	ApprovedAt  time.Time
}

type storedRemit struct {
	evidence   string
	state      string
	author     string
	approver   string
	writtenAt  time.Time
	approvedAt time.Time
}

func (r *Registry) settlementForm(f SettlementFacts) (SettlementFacts, bool) {
	out := f
	reversal := f.Kind == KindReversal
	texts := []*string{&out.Gross, &out.Fee, &out.Refund, &out.Tax, &out.Hold, &out.Net}
	for index, text := range texts {
		canonical, ok := r.amount(*text)
		if reversal || index == len(texts)-1 {
			_, canonical, ok = r.signedAmount(*text)
		}
		if !ok {
			return SettlementFacts{}, false
		}
		*text = canonical
	}
	if rank[f.State] == 0 || !validCurrency(f.Currency) || f.Kind != "" && f.Kind != KindSettlement && !reversal || f.Month != "" && !validMonth(f.Month) {
		return SettlementFacts{}, false
	}
	ref := f.Reverses
	if reversal != (validID(ref.Settlement) && ref.Revision >= 1 && ref.Revision <= 1000) || !reversal && ref != (SettlementRef{}) {
		return SettlementFacts{}, false
	}
	if out.Kind == KindSettlement {
		out.Kind = ""
	}
	if (f.State == SettlementExpected) != (f.Report == "") || !optionalID(f.Report) {
		return SettlementFacts{}, false
	}
	if f.State != SettlementPaid {
		return out, f.Payout == "" && f.Received == ""
	}
	received, ok := r.amount(f.Received)
	if !validID(f.Payout) || !ok {
		return SettlementFacts{}, false
	}
	out.Received = received
	return out, true
}

func (r *Registry) judgeSettlement(f SettlementFacts) (string, []string) {
	reasons := []string{}
	if !same(r.sum(f.Gross), r.sum(f.Fee, f.Refund, f.Tax, f.Hold, f.Net)) {
		reasons = append(reasons, ReasonNetNotPreserved)
	}
	if f.State == SettlementPaid && !same(r.sum(f.Received), r.sum(f.Net)) {
		reasons = append(reasons, ReasonReceivedDiffers)
	}
	if len(reasons) > 0 {
		return JudgedHeld, reasons
	}
	return JudgedConsistent, reasons
}

func (r *Registry) payoutReused(workspace string, own *stored, id, payout string) bool {
	for _, st := range r.workspaces[workspace].transactions {
		if st.t.Provider != own.t.Provider {
			continue
		}
		for other, s := range st.settlements {
			if st == own && other == id {
				continue
			}
			top := s.revisions[len(s.revisions)-1].facts
			if top.State == SettlementPaid && top.Payout == payout {
				return true
			}
		}
	}
	return false
}

func (r *Registry) reversalFits(st *stored, id string, f SettlementFacts) error {
	target := st.settlements[f.Reverses.Settlement]
	if target == nil || f.Reverses.Revision > len(target.revisions) {
		return ErrNotFound
	}
	original := target.revisions[f.Reverses.Revision-1].facts
	if f.Reverses.Revision != len(target.revisions) || original.Kind == KindReversal {
		return ErrRejected
	}
	for other, s := range st.settlements {
		for _, rev := range s.revisions {
			if other != id && rev.facts.Reverses.Settlement == f.Reverses.Settlement {
				return ErrRejected
			}
		}
	}
	mine, theirs := figures(f), figures(original)
	for index := range mine {
		if r.sum(mine[index]).Plus(r.sum(theirs[index])).Sign() != 0 {
			return ErrInvalid
		}
	}
	return nil
}

func figures(f SettlementFacts) [6]string {
	return [6]string{f.Gross, f.Fee, f.Refund, f.Tax, f.Hold, f.Net}
}

func (r *Registry) sameFigures(a, b SettlementFacts) bool {
	mine, theirs := figures(a), figures(b)
	for index := range mine {
		if !same(r.sum(mine[index]), r.sum(theirs[index])) {
			return false
		}
	}
	return true
}

func remittedAt(s *settlement) int {
	for number, remit := range s.remits {
		if remit.state == RemitApproved {
			return number
		}
	}
	return 0
}

func reversed(st *stored, id string) bool {
	for _, s := range st.settlements {
		for _, rev := range s.revisions {
			if rev.facts.Reverses.Settlement == id {
				return true
			}
		}
	}
	return false
}

func disposition(r *Registry, s *settlement, number int) string {
	if r.sum(s.revisions[number-1].facts.Net).Sign() >= 0 {
		return ""
	}
	if at := remittedAt(s); at != 0 && at <= number {
		return DispositionRemitted
	}
	return DispositionOpen
}

func (r *Registry) viewSettlement(transaction, id string, s *settlement, number int) SettlementView {
	rev := s.revisions[number-1]
	return SettlementView{Transaction: transaction, Settlement: id, Revision: number, Facts: rev.facts, Judged: rev.judged, Reasons: append([]string{}, rev.reasons...),
		Received: rev.facts.State == SettlementPaid && rev.judged == JudgedConsistent, Disposition: disposition(r, s, number), Digest: rev.digest, WrittenAt: rev.writtenAt}
}

func (r *Registry) RecordSettlement(workspace, id, settlementID string, number int, facts SettlementFacts) (SettlementView, error) {
	canonical, formed := r.settlementForm(facts)
	if !validID(workspace) || !validID(id) || !validID(settlementID) || number < 1 || number > 1000 || !formed {
		return SettlementView{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	st, err := r.find(workspace, id)
	if err != nil {
		return SettlementView{}, err
	}
	s := st.settlements[settlementID]
	count := 0
	if s != nil {
		count = len(s.revisions)
	}
	if number <= count {
		if s.revisions[number-1].facts != canonical {
			return SettlementView{}, ErrConflict
		}
		return r.viewSettlement(id, settlementID, s, number), nil
	}
	reversal := canonical.Kind == KindReversal
	if st.t.Role == RoleBuyer || canonical.Currency != st.t.Term.Currency || number > count+1 || st.voided() && s == nil && !reversal {
		return SettlementView{}, ErrRejected
	}
	if canonical.State == SettlementPaid && r.sum(canonical.Net).Sign() < 0 {
		return SettlementView{}, ErrRejected
	}
	if count > 0 {
		previous := s.revisions[count-1].facts
		if rank[canonical.State] < rank[previous.State] || canonical.Reverses != previous.Reverses || reversed(st, settlementID) {
			return SettlementView{}, ErrRejected
		}
		if at := remittedAt(s); at != 0 && !r.sameFigures(canonical, s.revisions[at-1].facts) {
			return SettlementView{}, ErrRejected
		}
	}
	if reversal {
		if err := r.reversalFits(st, settlementID, canonical); err != nil {
			return SettlementView{}, err
		}
	}
	if count >= r.limits.Revisions || s == nil && len(st.settlements) >= r.limits.Settlements {
		return SettlementView{}, ErrLimit
	}
	if s == nil {
		s = &settlement{}
		st.settlements[settlementID] = s
	}
	judged, reasons := r.judgeSettlement(canonical)
	if canonical.State == SettlementPaid && r.payoutReused(workspace, st, settlementID, canonical.Payout) {
		judged, reasons = JudgedHeld, append(reasons, ReasonPayoutReused)
	}
	rev := &settlementRevision{facts: canonical, judged: judged, reasons: reasons, writtenAt: now}
	rev.digest = settlementDigest(workspace, st.t, settlementID, number, canonical)
	s.revisions = append(s.revisions, rev)
	return r.viewSettlement(id, settlementID, s, number), nil
}

func (r *Registry) Settlement(workspace, id, settlementID string) (SettlementView, error) {
	if !validID(workspace) || !validID(id) || !validID(settlementID) {
		return SettlementView{}, ErrInvalid
	}
	r.enter()
	defer r.leave()
	st, err := r.find(workspace, id)
	if err != nil {
		return SettlementView{}, err
	}
	s := st.settlements[settlementID]
	if s == nil {
		return SettlementView{}, ErrNotFound
	}
	return r.viewSettlement(id, settlementID, s, len(s.revisions)), nil
}

func viewRemit(id, settlementID string, number int, m *storedRemit) RemitState {
	return RemitState{Transaction: id, Settlement: settlementID, Revision: number, Evidence: m.evidence, State: m.state, Author: m.author, Approver: m.approver,
		WrittenAt: m.writtenAt, ApprovedAt: m.approvedAt}
}

func (r *Registry) remitTarget(workspace, id, settlementID string, number int, actor string) (*stored, *settlement, error) {
	if !validID(workspace) || !validID(id) || !validID(settlementID) || number < 1 || number > 1000 || !validID(actor) {
		return nil, nil, ErrInvalid
	}
	st, err := r.find(workspace, id)
	if err != nil {
		return nil, nil, err
	}
	s := st.settlements[settlementID]
	if s == nil || number > len(s.revisions) {
		return nil, nil, ErrNotFound
	}
	return st, s, nil
}

func (r *Registry) Remit(workspace, id, settlementID string, number int, evidence, author string) (RemitState, error) {
	if !validDigest(evidence) {
		return RemitState{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	st, s, err := r.remitTarget(workspace, id, settlementID, number, author)
	if err != nil {
		return RemitState{}, err
	}
	if existing := s.remits[number]; existing != nil {
		if existing.evidence != evidence || existing.author != author {
			return RemitState{}, ErrConflict
		}
		return viewRemit(id, settlementID, number, existing), nil
	}
	rev := s.revisions[number-1]
	if number != len(s.revisions) || rev.judged != JudgedConsistent || r.sum(rev.facts.Net).Sign() >= 0 || remittedAt(s) != 0 || reversed(st, settlementID) {
		return RemitState{}, ErrRejected
	}
	if s.remits == nil {
		s.remits = map[int]*storedRemit{}
	}
	s.remits[number] = &storedRemit{evidence: evidence, state: RemitPending, author: author, writtenAt: now}
	return viewRemit(id, settlementID, number, s.remits[number]), nil
}

func (r *Registry) ApproveRemit(workspace, id, settlementID string, number int, approver string) (RemitState, error) {
	now := r.enter()
	defer r.leave()
	st, s, err := r.remitTarget(workspace, id, settlementID, number, approver)
	if err != nil {
		return RemitState{}, err
	}
	m := s.remits[number]
	switch {
	case m == nil:
		return RemitState{}, ErrNotFound
	case m.state == RemitApproved && m.approver == approver:
		return viewRemit(id, settlementID, number, m), nil
	case m.state == RemitApproved:
		return RemitState{}, ErrConflict
	case approver == m.author || number != len(s.revisions) || reversed(st, settlementID):
		return RemitState{}, ErrRejected
	}
	m.state, m.approver, m.approvedAt = RemitApproved, approver, now
	return viewRemit(id, settlementID, number, m), nil
}
