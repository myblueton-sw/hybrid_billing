package commitment

import "sort"

const (
	AdjustCredit      = "credit"
	AdjustRefund      = "refund"
	AdjustExchangeOut = "exchange_out"
	AdjustExchangeIn  = "exchange_in"

	PartRecurring = "recurring"
	PartAmortized = "amortized"
	PartPrepaid   = "prepaid"

	ReasonExchangeUnpaired      = "exchange_unpaired"
	ReasonPrepaidBalanceDiffers = "prepaid_balance_differs"

	roleAdjustment = "adjustment"
)

var adjustmentParts = map[string]map[string]bool{
	AdjustCredit:      {PartRecurring: true, PartAmortized: true},
	AdjustRefund:      {PartPrepaid: true},
	AdjustExchangeOut: {PartPrepaid: true},
	AdjustExchangeIn:  {PartPrepaid: true},
}

type Adjustment struct {
	Source      string
	Kind        string
	Part        string
	Amount      string
	Line        string
	Counterpart string
}

type SourceRef struct {
	CountKey string
	Run      string
	Manifest string
}

func exchange(kind string) bool { return kind == AdjustExchangeOut || kind == AdjustExchangeIn }

func (a Adjustment) role() string {
	if exchange(a.Kind) {
		return a.Kind
	}
	return roleAdjustment
}

func (f Facts) extended() bool {
	if len(f.Adjustments) > 0 || f.Remaining != "" || f.Source != (SourceRef{}) {
		return true
	}
	for _, line := range f.Lines {
		if line.Usage != "" {
			return true
		}
	}
	return false
}

func (r *Registry) factsForm(f Facts) (Facts, bool) {
	_, recurring, okR := r.amount(f.Recurring)
	_, amortized, okA := r.amount(f.Amortized)
	if !okR || !okA {
		return Facts{}, false
	}
	out := Facts{Recurring: recurring, Amortized: amortized, Lines: make([]Line, 0, len(f.Lines)), Adjustments: []Adjustment{}, Source: f.Source}
	extended := f.extended()
	seen := map[string]bool{}
	usedSources := map[string]bool{}
	for _, line := range f.Lines {
		_, rec, okR := r.amount(line.Recurring)
		_, am, okA := r.amount(line.Amortized)
		if !validID(line.Source) || seen[line.Source] || !validID(line.Commitment) || !okR || !okA {
			return Facts{}, false
		}
		seen[line.Source] = true
		switch line.Kind {
		case LineUsed:
			_, list, okL := r.amount(line.List)
			if !validID(line.Account) || !okL || (extended && !validID(line.Usage)) {
				return Facts{}, false
			}
			line.List = list
			usedSources[line.Source] = true
		case LineUnused:
			if line.Account != "" || line.List != "" || line.Usage != "" {
				return Facts{}, false
			}
		default:
			return Facts{}, false
		}
		line.Recurring, line.Amortized = rec, am
		out.Lines = append(out.Lines, line)
	}
	sort.Slice(out.Lines, func(a, b int) bool { return out.Lines[a].Source < out.Lines[b].Source })
	adjusted := map[string]bool{}
	for _, a := range f.Adjustments {
		_, amount, ok := r.amount(a.Amount)
		if !ok || !validID(a.Source) || adjusted[a.Source] || !adjustmentParts[a.Kind][a.Part] {
			return Facts{}, false
		}
		if (a.Line != "") && (a.Kind != AdjustCredit || !usedSources[a.Line]) {
			return Facts{}, false
		}
		if exchange(a.Kind) != (a.Counterpart != "") || (a.Counterpart != "" && !validID(a.Counterpart)) {
			return Facts{}, false
		}
		adjusted[a.Source] = true
		a.Amount = amount
		out.Adjustments = append(out.Adjustments, a)
	}
	sort.Slice(out.Adjustments, func(a, b int) bool { return out.Adjustments[a].Source < out.Adjustments[b].Source })
	if f.Remaining != "" {
		_, remaining, ok := r.amount(f.Remaining)
		if !ok {
			return Facts{}, false
		}
		out.Remaining = remaining
	}
	if f.Source != (SourceRef{}) && (!validID(f.Source.CountKey) || !validID(f.Source.Run) || !validID(f.Source.Manifest)) {
		return Facts{}, false
	}
	return out, true
}

func sameFacts(a, b Facts) bool {
	if a.Recurring != b.Recurring || a.Amortized != b.Amortized || a.Remaining != b.Remaining || a.Source != b.Source ||
		len(a.Lines) != len(b.Lines) || len(a.Adjustments) != len(b.Adjustments) {
		return false
	}
	for index := range a.Lines {
		if a.Lines[index] != b.Lines[index] {
			return false
		}
	}
	for index := range a.Adjustments {
		if a.Adjustments[index] != b.Adjustments[index] {
			return false
		}
	}
	return true
}

func copyFacts(f Facts) Facts {
	f.Lines = append([]Line{}, f.Lines...)
	f.Adjustments = append([]Adjustment{}, f.Adjustments...)
	return f
}

func (s *space) exchangeLinked(st *stored, a Adjustment) error {
	if a.Counterpart == st.c.ID {
		return ErrInvalid
	}
	if s.commitments[a.Counterpart] == nil {
		return ErrNotFound
	}
	if a.Kind != AdjustExchangeOut {
		for _, from := range st.exchangedFrom {
			if from == a.Counterpart {
				return nil
			}
		}
		return ErrRejected
	}
	for _, record := range st.versions {
		if record.v.Exchange == a.Counterpart {
			return nil
		}
	}
	return ErrRejected
}

func (s *space) unpaired(st *stored, rev *revision) bool {
	for _, a := range rev.facts.Adjustments {
		if !exchange(a.Kind) {
			continue
		}
		want := AdjustExchangeIn
		if a.Kind == AdjustExchangeIn {
			want = AdjustExchangeOut
		}
		matched := false
		for _, q := range s.commitments[a.Counterpart].periods {
			for _, other := range q.highest().facts.Adjustments {
				if other.Source == a.Source && other.Kind == want && other.Counterpart == st.c.ID && other.Amount == a.Amount {
					matched = true
				}
			}
		}
		if !matched {
			return true
		}
	}
	return false
}
