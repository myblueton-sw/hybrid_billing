package marketplace

type TermsView struct {
	Transaction   string
	Month         string
	Type          string
	Version       int
	State         string
	Start         string
	End           string
	Channel       string
	Collector     string
	Region        string
	Contract      string
	ContractState string
	Support       string
	Voided        bool
}

func (r *Registry) Terms(workspace, id, month string) (TermsView, error) {
	if !validID(workspace) || !validID(id) || !validMonth(month) {
		return TermsView{}, ErrInvalid
	}
	r.enter()
	defer r.leave()
	st, err := r.find(workspace, id)
	if err != nil {
		return TermsView{}, err
	}
	return termsFor(st, id, month), nil
}

func termsFor(st *stored, id, month string) TermsView {
	v := st.inForce(month)
	if v == nil {
		v = st.versions[0]
	}
	out := TermsView{Transaction: id, Month: month, Type: st.t.Type, Version: v.v.Number, Start: st.t.Term.Start, End: v.v.TermEnd, Channel: v.v.Channel,
		Collector: v.v.Collector, Region: v.v.Region, Contract: v.v.Contract, ContractState: ContractUnlinked, Support: v.v.Support, Voided: st.voided()}
	switch {
	case month < st.t.Term.Start:
		out.State = TermNotStarted
	case month > v.v.TermEnd:
		out.State = TermEnded
	default:
		out.State = TermActive
	}
	if v.v.Contract != "" {
		out.ContractState = ContractUnchecked
	}
	return out
}
