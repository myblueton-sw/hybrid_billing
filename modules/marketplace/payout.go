package marketplace

import (
	"sort"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/exact"
)

type PayoutEntry struct {
	Transaction string
	Settlement  string
	Revision    int
	Amount      string
}

type Payout struct {
	ID        string
	Provider  string
	Currency  string
	Date      string
	Amount    string
	Members   []PayoutEntry
	Clawbacks []PayoutEntry
	Evidence  string
}

type PayoutView struct {
	Payout    Payout
	Expected  string
	Judged    string
	Findings  []string
	Digest    string
	WrittenAt time.Time
}

type storedPayout struct {
	p         Payout
	expected  string
	findings  []string
	digest    string
	writtenAt time.Time
}

type payoutClaim struct {
	payout   string
	revision int
}

type claim struct {
	s      *settlement
	rev    *settlementRevision
	number int
	member bool
}

func validDate(text string) bool {
	parsed, err := time.Parse("2006-01-02", text)
	return err == nil && parsed.Format("2006-01-02") == text && validMonth(text[:7])
}

func (r *Registry) payoutForm(p Payout) (Payout, bool) {
	amount, ok := r.amount(p.Amount)
	if !ok || !validID(p.ID) || !validID(p.Provider) || !validCurrency(p.Currency) || !validDate(p.Date) || !validDigest(p.Evidence) || len(p.Members) == 0 {
		return Payout{}, false
	}
	out := p
	out.Amount = amount
	seen := map[[2]string]bool{}
	lists := [2][]PayoutEntry{}
	for index, list := range [][]PayoutEntry{p.Members, p.Clawbacks} {
		formed := make([]PayoutEntry, 0, len(list))
		for _, e := range list {
			value, ok := r.amount(e.Amount)
			key := [2]string{e.Transaction, e.Settlement}
			if !ok || !validID(e.Transaction) || !validID(e.Settlement) || e.Revision < 1 || e.Revision > 1000 || seen[key] {
				return Payout{}, false
			}
			seen[key] = true
			e.Amount = value
			formed = append(formed, e)
		}
		sort.Slice(formed, func(a, b int) bool {
			return formed[a].Transaction < formed[b].Transaction || formed[a].Transaction == formed[b].Transaction && formed[a].Settlement < formed[b].Settlement
		})
		lists[index] = formed
	}
	out.Members, out.Clawbacks = lists[0], lists[1]
	return out, true
}

func (r *Registry) payoutClaims(sp *space, p Payout) ([]claim, error) {
	out := []claim{}
	for index, list := range [][]PayoutEntry{p.Members, p.Clawbacks} {
		member := index == 0
		for _, e := range list {
			st := sp.transactions[e.Transaction]
			if st == nil || st.settlements[e.Settlement] == nil || e.Revision > len(st.settlements[e.Settlement].revisions) {
				return nil, ErrNotFound
			}
			s := st.settlements[e.Settlement]
			rev := s.revisions[e.Revision-1]
			net, amount := r.sum(rev.facts.Net), r.sum(e.Amount)
			if rev.facts.Currency != p.Currency || member && (net.Sign() <= 0 || !same(net, amount)) || !member && (net.Sign() >= 0 || net.Plus(amount).Sign() != 0) {
				return nil, ErrInvalid
			}
			if st.t.Provider != p.Provider || e.Revision != len(s.revisions) {
				return nil, ErrRejected
			}
			if member && (rev.facts.Payout != p.ID || s.member != nil) {
				return nil, ErrRejected
			}
			if !member && (rev.judged != JudgedConsistent || s.offset != nil || remittedAt(s) != 0 || reversed(st, e.Settlement)) {
				return nil, ErrRejected
			}
			out = append(out, claim{s: s, rev: rev, number: e.Revision, member: member})
		}
	}
	return out, nil
}

func (r *Registry) payoutExpected(p Payout) exact.Fraction {
	total := exact.Whole(0)
	for _, e := range p.Members {
		total = total.Plus(r.sum(e.Amount))
	}
	for _, e := range p.Clawbacks {
		total = total.Minus(r.sum(e.Amount))
	}
	return total
}

func viewPayout(m *storedPayout) PayoutView {
	p := m.p
	p.Members, p.Clawbacks = append([]PayoutEntry{}, p.Members...), append([]PayoutEntry{}, p.Clawbacks...)
	judged := JudgedConsistent
	if len(m.findings) > 0 {
		judged = JudgedHeld
	}
	return PayoutView{Payout: p, Expected: m.expected, Judged: judged, Findings: append([]string{}, m.findings...), Digest: m.digest, WrittenAt: m.writtenAt}
}

func explained(rev *settlementRevision) {
	kept := []string{}
	for _, reason := range rev.reasons {
		if reason != ReasonPayoutReused {
			kept = append(kept, reason)
		}
	}
	rev.reasons = kept
	if len(kept) == 0 {
		rev.judged = JudgedConsistent
	}
}

func (r *Registry) RecordPayout(workspace string, p Payout) (PayoutView, error) {
	canonical, formed := r.payoutForm(p)
	if !validID(workspace) || !formed {
		return PayoutView{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	sp := r.space(workspace, false)
	if sp == nil {
		return PayoutView{}, ErrNotFound
	}
	digest := payoutDigest(workspace, canonical)
	if existing := sp.payouts[canonical.ID]; existing != nil {
		if existing.digest != digest {
			return PayoutView{}, ErrConflict
		}
		return viewPayout(existing), nil
	}
	if len(sp.payouts) >= r.limits.Policies || len(canonical.Members)+len(canonical.Clawbacks) > r.limits.Lines {
		return PayoutView{}, ErrLimit
	}
	claims, err := r.payoutClaims(sp, canonical)
	if err != nil {
		return PayoutView{}, err
	}
	expected := r.payoutExpected(canonical)
	text, ok := format(expected)
	if !ok {
		return PayoutView{}, ErrSelfCheck
	}
	findings := []string{}
	if !same(expected, r.sum(canonical.Amount)) {
		findings = append(findings, FindingPayoutDiffers)
	}
	if sp.payouts == nil {
		sp.payouts = map[string]*storedPayout{}
	}
	stored := &storedPayout{p: canonical, expected: text, findings: findings, digest: digest, writtenAt: now}
	sp.payouts[canonical.ID] = stored
	for _, c := range claims {
		at := &payoutClaim{payout: canonical.ID, revision: c.number}
		if c.member {
			c.s.member = at
			explained(c.rev)
			continue
		}
		c.s.offset = at
	}
	return viewPayout(stored), nil
}

func (r *Registry) Payout(workspace, id string) (PayoutView, error) {
	if !validID(workspace) || !validID(id) {
		return PayoutView{}, ErrInvalid
	}
	r.enter()
	defer r.leave()
	sp := r.space(workspace, false)
	if sp == nil || sp.payouts[id] == nil {
		return PayoutView{}, ErrNotFound
	}
	return viewPayout(sp.payouts[id]), nil
}

func (r *Registry) Payouts(workspace, after string) ([]PayoutView, error) {
	if !validID(workspace) || !optionalID(after) {
		return nil, ErrInvalid
	}
	r.enter()
	defer r.leave()
	out := []PayoutView{}
	sp := r.space(workspace, false)
	if sp == nil {
		return out, nil
	}
	ids := []string{}
	for id := range sp.payouts {
		if id > after {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		if len(out) == r.limits.Lines {
			break
		}
		out = append(out, viewPayout(sp.payouts[id]))
	}
	return out, nil
}

func payoutHeld(sp *space, at *payoutClaim) bool {
	return len(sp.payouts[at.payout].findings) > 0
}

func settlementFindings(sp *space, s *settlement, number int) []string {
	f := s.revisions[number-1].facts
	out := []string{}
	if f.State == SettlementPaid {
		switch {
		case sp.payouts[f.Payout] == nil:
			out = append(out, FindingPayoutUnrecorded)
		case s.member == nil || s.member.revision != number || number != len(s.revisions):
			out = append(out, FindingPayoutMemberMissing)
		case payoutHeld(sp, s.member):
			out = append(out, FindingPayoutDiffers)
		}
	}
	if s.offset != nil && s.offset.revision <= number && payoutHeld(sp, s.offset) {
		out = append(out, FindingPayoutDiffers)
	}
	return out
}

func offsetFinal(sp *space, s *settlement) bool {
	return s.offset != nil && !payoutHeld(sp, s.offset)
}

func closedAt(s *settlement) int {
	switch {
	case s.offset != nil:
		return s.offset.revision
	case s.member != nil:
		return s.member.revision
	}
	return remittedAt(s)
}
