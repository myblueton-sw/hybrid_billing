package commitment

import (
	"sort"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/exact"
)

const (
	StatedProvided      = "provided"
	NotProvidedBySource = "not_provided_by_source"
)

type PrepaidMonth struct {
	Month       string
	Revision    int
	Sealed      bool
	Computed    string
	StatedState string
	Stated      string
	Difference  string
}

type PrepaidView struct {
	Commitment string
	Prepaid    string
	EndMonth   string
	Complete   bool
	Closing    string
	Months     []PrepaidMonth
}

func (r *Registry) net(f Facts) exact.Fraction {
	total := r.sum(f.Amortized)
	for _, a := range f.Adjustments {
		switch a.Kind {
		case AdjustRefund, AdjustExchangeOut:
			total = total.Plus(r.sum(a.Amount))
		case AdjustExchangeIn:
			total = total.Minus(r.sum(a.Amount))
		}
	}
	return total
}

func (st *stored) settledFacts(month string, p *period) *revision {
	if sealed := p.lastSealed(); sealed != nil {
		return sealed
	}
	top := p.highest()
	if !movedOnly(top) {
		return nil
	}
	group := []Version{}
	for _, record := range st.inForce(month) {
		group = append(group, record.v)
	}
	for _, line := range top.facts.Lines {
		if line.Kind == LineUsed && !covers(group, line.Account) {
			return nil
		}
	}
	return top
}

func (p *period) current() *revision {
	if sealed := p.lastSealed(); sealed != nil {
		return sealed
	}
	return p.highest()
}

func (r *Registry) prepaidExceeded(st *stored, month string, rev *revision) bool {
	counted := r.net(rev.facts)
	for other, q := range st.periods {
		if other == month || st.outsideTerm(other) {
			continue
		}
		largest := r.net(q.highest().facts)
		if sealed := q.lastSealed(); sealed != nil && largest.Less(r.net(sealed.facts)) {
			largest = r.net(sealed.facts)
		}
		counted = counted.Plus(largest)
	}
	return r.sum(st.c.Prepaid).Less(counted)
}

func (r *Registry) balanceDiffers(st *stored, month string, rev *revision) bool {
	if rev.facts.Remaining == "" {
		return false
	}
	balance := r.sum(st.c.Prepaid).Minus(r.net(rev.facts))
	earlier := 0
	for other, q := range st.periods {
		if other >= month {
			continue
		}
		sealed := st.settledFacts(other, q)
		if sealed == nil {
			return true
		}
		earlier++
		balance = balance.Minus(r.net(sealed.facts))
	}
	return earlier != monthIndex(month)-monthIndex(st.c.First) || !same(balance, r.sum(rev.facts.Remaining))
}

func (r *Registry) PrepaidBalance(workspace, id string) (PrepaidView, error) {
	if !validID(workspace) || !validID(id) {
		return PrepaidView{}, ErrInvalid
	}
	s, _, err := r.enter(workspace, false)
	if err != nil {
		return PrepaidView{}, err
	}
	defer s.mu.Unlock()
	st, err := s.find(id)
	if err != nil {
		return PrepaidView{}, err
	}
	months := []string{}
	for month := range st.periods {
		if !st.outsideTerm(month) {
			months = append(months, month)
		}
	}
	sort.Strings(months)
	view := PrepaidView{Commitment: id, Prepaid: st.c.Prepaid, EndMonth: st.endMonth(), Months: []PrepaidMonth{}}
	balance := r.sum(st.c.Prepaid)
	complete := len(months) == termLength(st.c.First, view.EndMonth)
	for _, month := range months {
		q := st.periods[month]
		rev := q.current()
		balance = balance.Minus(r.net(rev.facts))
		row := PrepaidMonth{Month: month, Revision: rev.number, Sealed: rev == q.highest() && rev.state == StateSealed && sameStamps(rev.versions, st.stamps(month)), StatedState: NotProvidedBySource}
		row.Computed, _ = format(balance)
		if rev.facts.Remaining != "" {
			row.StatedState, row.Stated = StatedProvided, rev.facts.Remaining
			row.Difference, _ = format(r.sum(rev.facts.Remaining).Minus(balance))
		}
		complete = complete && row.Sealed
		view.Months = append(view.Months, row)
	}
	view.Complete = complete
	view.Closing, _ = format(balance)
	return view, nil
}

func termLength(first, last string) int {
	a, b := monthIndex(first), monthIndex(last)
	return b - a + 1
}

func monthIndex(month string) int {
	year := int(month[0]-'0')*1000 + int(month[1]-'0')*100 + int(month[2]-'0')*10 + int(month[3]-'0')
	return year*12 + int(month[5]-'0')*10 + int(month[6]-'0')
}
