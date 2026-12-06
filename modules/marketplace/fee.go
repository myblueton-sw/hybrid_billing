package marketplace

import (
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/exact"
)

type FeeSchedule struct {
	ID        string
	Version   string
	Provider  string
	Agreement string
	Product   string
	Channel   string
	Region    string
	First     string
	Last      string
	Rate      string
	Fixed     string
	Currency  string
	Evidence  string
}

type FeeState struct {
	Schedule      FeeSchedule
	EffectiveLast string
	Author        string
	Approver      string
	Digest        string
	WrittenAt     time.Time
	ApprovedAt    time.Time
}

type FeeExpectation struct {
	Transaction string
	Month       string
	Currency    string
	Gross       string
	Schedule    string
	Version     string
	Digest      string
	Quantum     string
	Expected    string
	Findings    []string
}

type FeeCheck struct {
	Expectation FeeExpectation
	Settlement  string
	Revision    int
	Reported    string
	Findings    []string
}

type feeKey struct{ id, version string }

type storedFee struct {
	s          FeeSchedule
	last       string
	author     string
	approver   string
	digest     string
	writtenAt  time.Time
	approvedAt time.Time
}

func wildcard(text string) bool { return text == FeeAny || validID(text) }

func (r *Registry) feeForm(f FeeSchedule) (FeeSchedule, bool) {
	rate, okR := r.amount(f.Rate)
	fixed, okF := r.amount(f.Fixed)
	if !validID(f.ID) || !validID(f.Version) || !validID(f.Provider) || !wildcard(f.Agreement) || !wildcard(f.Product) || !channels[f.Channel] || !wildcard(f.Region) {
		return FeeSchedule{}, false
	}
	if !validMonth(f.First) || !validMonth(f.Last) || f.Last < f.First || !okR || !okF || !validCurrency(f.Currency) || !validDigest(f.Evidence) {
		return FeeSchedule{}, false
	}
	value, _ := decimal.Parse(r.profile, rate)
	if value.Scale() > maxRateScale || !r.sum(rate).Less(exact.Whole(1)) {
		return FeeSchedule{}, false
	}
	if quantum, known := r.quanta.Quantum(f.Currency); known {
		fixedValue, _ := decimal.Parse(r.profile, fixed)
		if fixedValue.Scale() > quanta[quantum] {
			return FeeSchedule{}, false
		}
	}
	f.Rate, f.Fixed = rate, fixed
	return f, true
}

func sameSelector(a, b FeeSchedule) bool {
	return a.Provider == b.Provider && a.Agreement == b.Agreement && a.Product == b.Product && a.Channel == b.Channel && a.Region == b.Region && a.Currency == b.Currency
}

func viewFee(f *storedFee) FeeState {
	return FeeState{Schedule: f.s, EffectiveLast: f.last, Author: f.author, Approver: f.approver, Digest: f.digest, WrittenAt: f.writtenAt, ApprovedAt: f.approvedAt}
}

func (r *Registry) ProposeFee(workspace string, f FeeSchedule, author string) (FeeState, error) {
	canonical, formed := r.feeForm(f)
	if !validID(workspace) || !validID(author) || !formed {
		return FeeState{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	s := r.space(workspace, false)
	if s != nil && s.fees[feeKey{canonical.ID, canonical.Version}] != nil {
		existing := s.fees[feeKey{canonical.ID, canonical.Version}]
		if existing.s != canonical || existing.author != author {
			return FeeState{}, ErrConflict
		}
		return viewFee(existing), nil
	}
	if s != nil && len(s.fees) >= r.limits.Policies {
		return FeeState{}, ErrLimit
	}
	s = r.space(workspace, true)
	if s.fees == nil {
		s.fees = map[feeKey]*storedFee{}
	}
	item := &storedFee{s: canonical, last: canonical.Last, author: author, digest: feeDigest(workspace, canonical, author), writtenAt: now}
	s.fees[feeKey{canonical.ID, canonical.Version}] = item
	return viewFee(item), nil
}

func (r *Registry) ApproveFee(workspace, id, version, approver string) (FeeState, error) {
	if !validID(workspace) || !validID(id) || !validID(version) || !validID(approver) {
		return FeeState{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	s := r.space(workspace, false)
	if s == nil || s.fees[feeKey{id, version}] == nil {
		return FeeState{}, ErrNotFound
	}
	f := s.fees[feeKey{id, version}]
	if f.approver != "" {
		if f.approver != approver {
			return FeeState{}, ErrConflict
		}
		return viewFee(f), nil
	}
	if approver == f.author {
		return FeeState{}, ErrRejected
	}
	superseded := []*storedFee{}
	for _, other := range s.fees {
		if other.approver == "" || !sameSelector(other.s, f.s) || other.s.First > f.s.Last || f.s.First > other.last {
			continue
		}
		if other.s.ID != f.s.ID || other.s.First >= f.s.First || f.s.Last < other.last {
			return FeeState{}, ErrRejected
		}
		superseded = append(superseded, other)
	}
	for _, other := range superseded {
		other.last = monthBefore(f.s.First)
	}
	f.approver, f.approvedAt = approver, now
	return viewFee(f), nil
}

func (r *Registry) FeeState(workspace, id, version string) (FeeState, error) {
	if !validID(workspace) || !validID(id) || !validID(version) {
		return FeeState{}, ErrInvalid
	}
	r.enter()
	defer r.leave()
	s := r.space(workspace, false)
	if s == nil || s.fees[feeKey{id, version}] == nil {
		return FeeState{}, ErrNotFound
	}
	return viewFee(s.fees[feeKey{id, version}]), nil
}

func specificity(f FeeSchedule) int {
	score := 0
	for index, field := range []string{f.Agreement, f.Product, f.Region} {
		if field != FeeAny {
			score += 4 >> index
		}
	}
	return score
}

func matches(field, value string) bool { return field == FeeAny || field == value }

func (s *space) feeFor(st *stored, month, currency string) *storedFee {
	v := st.inForce(month)
	if v == nil {
		return nil
	}
	var best *storedFee
	for _, f := range s.fees {
		sc := f.s
		if f.approver == "" || sc.Provider != st.t.Provider || sc.Channel != v.v.Channel || sc.Currency != currency || month < sc.First || month > f.last ||
			!matches(sc.Agreement, st.t.Agreement) || !matches(sc.Product, st.t.References.Product) || !matches(sc.Region, v.v.Region) {
			continue
		}
		if best == nil || specificity(sc) > specificity(best.s) {
			best = f
		}
	}
	return best
}

func expectedFee(gross, rate, fixed exact.Fraction, scale int) (exact.Fraction, bool) {
	units, ok := gross.Times(rate).Quanta(scale, roundingMode)
	if !ok {
		return exact.Fraction{}, false
	}
	share, ok := exact.Units(units, scale)
	if !ok {
		return exact.Fraction{}, false
	}
	if gross.Sign() < 0 {
		return share.Minus(fixed), true
	}
	return share.Plus(fixed), true
}

func (r *Registry) signedAmount(text string) (exact.Fraction, string, bool) {
	if len(text) > maxNumberBytes {
		return exact.Fraction{}, "", false
	}
	value, err := decimal.Parse(r.profile, text)
	if err != nil {
		return exact.Fraction{}, "", false
	}
	made, _ := exact.Of(value)
	return made, value.String(), true
}

func (r *Registry) expectation(s *space, st *stored, month, currency string, gross exact.Fraction, grossText string) (FeeExpectation, error) {
	out := FeeExpectation{Transaction: st.t.ID, Month: month, Currency: currency, Gross: grossText, Findings: []string{}}
	f := s.feeFor(st, month, currency)
	if f == nil {
		out.Findings = append(out.Findings, FindingFeeScheduleMissing)
		return out, nil
	}
	out.Schedule, out.Version, out.Digest = f.s.ID, f.s.Version, f.digest
	quantum, known := r.quanta.Quantum(currency)
	if !known {
		out.Findings = append(out.Findings, HoldCurrencyQuantumUnknown)
		return out, nil
	}
	expected, ok := expectedFee(gross, r.sum(f.s.Rate), r.sum(f.s.Fixed), quanta[quantum])
	text, formatted := format(expected)
	if !ok || !formatted {
		return FeeExpectation{}, ErrSelfCheck
	}
	out.Quantum, out.Expected = quantum, text
	return out, nil
}

func (r *Registry) ExpectedFee(workspace, transaction, month, currency, gross string) (FeeExpectation, error) {
	value, grossText, parsed := r.signedAmount(gross)
	if !validID(workspace) || !validID(transaction) || !validMonth(month) || !validCurrency(currency) || !parsed {
		return FeeExpectation{}, ErrInvalid
	}
	r.enter()
	defer r.leave()
	st, err := r.find(workspace, transaction)
	if err != nil {
		return FeeExpectation{}, err
	}
	return r.expectation(r.space(workspace, false), st, month, currency, value, grossText)
}

func (r *Registry) CheckFee(workspace, transaction, settlementID string) (FeeCheck, error) {
	if !validID(workspace) || !validID(transaction) || !validID(settlementID) {
		return FeeCheck{}, ErrInvalid
	}
	r.enter()
	defer r.leave()
	st, err := r.find(workspace, transaction)
	if err != nil {
		return FeeCheck{}, err
	}
	s := st.settlements[settlementID]
	if s == nil {
		return FeeCheck{}, ErrNotFound
	}
	top := s.revisions[len(s.revisions)-1]
	facts := top.facts
	if top.judged != JudgedConsistent || facts.Month == "" {
		return FeeCheck{}, ErrRejected
	}
	expectation, err := r.expectation(r.space(workspace, false), st, facts.Month, facts.Currency, r.sum(facts.Gross), facts.Gross)
	if err != nil {
		return FeeCheck{}, err
	}
	out := FeeCheck{Expectation: expectation, Settlement: settlementID, Revision: len(s.revisions), Reported: facts.Fee, Findings: append([]string{}, expectation.Findings...)}
	if expectation.Expected != "" && !same(r.sum(expectation.Expected), r.sum(facts.Fee)) {
		out.Findings = append(out.Findings, FindingFeeDiffers)
	}
	return out, nil
}
