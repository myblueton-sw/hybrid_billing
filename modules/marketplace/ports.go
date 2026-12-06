package marketplace

import (
	"fmt"
	"sort"
	"time"
)

var (
	ErrPortUnavailable = fmt.Errorf("a port could not answer and nothing was changed: %w", ErrRejected)
	ErrPortAnswer      = fmt.Errorf("a port answer is malformed or does not fit this workspace, transaction and month: %w", ErrInvalid)
)

type Accounts interface {
	Customer(workspace, account, day string) (string, bool, error)
}

type Reconciliation interface {
	Ready(workspace, provider, account, month, currency string) (ReconcileAnswer, error)
}

type Usage interface {
	Counted(workspace, provider, account, month string) (bool, string, string, error)
}

type Contracts interface {
	StateOn(workspace, contract, day string) (string, bool, error)
}

type Ports struct {
	Accounts       Accounts
	Reconciliation Reconciliation
	Usage          Usage
	Contracts      Contracts
}

type ReconcileRun struct {
	ID      string
	Verdict string
}

type PurchaseLine struct {
	Category string
	Amount   string
	Currency string
}

type ReconcileAnswer struct {
	Ready         bool
	Runs          []ReconcileRun
	PurchaseLines []PurchaseLine
}

type AccountAnswer struct {
	Account   string
	Customer  string
	Mapped    bool
	Reconcile ReconcileAnswer
	Counted   bool
	Run       string
	Manifest  string
}

type Answers struct {
	Workspace     string
	Transaction   string
	Month         string
	Provider      string
	Currency      string
	Contract      string
	ContractState string
	Accounts      []AccountAnswer
}

var contractStates = map[string]bool{"not_started": true, ContractActive: true, "suspended": true, "lapsed": true, "ended": true}

type scope struct {
	provider string
	currency string
	contract string
	accounts []string
}

func scopeOf(st *stored, month string) scope {
	v := st.inForce(month)
	if v == nil {
		v = st.versions[0]
	}
	out := scope{provider: st.t.Provider, currency: st.t.Term.Currency, contract: v.v.Contract, accounts: []string{}}
	s := st.statements[month]
	if s == nil || currentOf(s).State != CurrentSealed {
		return out
	}
	seen := map[string]bool{}
	for _, line := range s.highest().facts.Lines {
		if !seen[line.Account] {
			seen[line.Account] = true
			out.accounts = append(out.accounts, line.Account)
		}
	}
	sort.Strings(out.accounts)
	return out
}

func monthDays(month string) []string {
	first, _ := time.Parse("2006-01", month)
	return []string{month + "-01", first.AddDate(0, 1, -1).Format("2006-01-02")}
}

func (r *Registry) reconcileForm(answer ReconcileAnswer) (ReconcileAnswer, bool) {
	out := ReconcileAnswer{Ready: answer.Ready, Runs: []ReconcileRun{}, PurchaseLines: []PurchaseLine{}}
	seen := map[string]bool{}
	for _, run := range answer.Runs {
		if !validID(run.ID) || !validID(run.Verdict) || seen[run.ID] {
			return ReconcileAnswer{}, false
		}
		seen[run.ID] = true
		out.Runs = append(out.Runs, run)
	}
	sort.Slice(out.Runs, func(a, b int) bool { return out.Runs[a].ID < out.Runs[b].ID })
	for _, line := range answer.PurchaseLines {
		_, amount, ok := r.signedAmount(line.Amount)
		if !ok || !validID(line.Category) || !validCurrency(line.Currency) {
			return ReconcileAnswer{}, false
		}
		line.Amount = amount
		out.PurchaseLines = append(out.PurchaseLines, line)
	}
	return out, !answer.Ready || len(out.Runs) > 0
}

func (r *Registry) askAccount(ports Ports, workspace, month string, sc scope, account string) (AccountAnswer, error) {
	if ports.Accounts == nil || ports.Reconciliation == nil || ports.Usage == nil {
		return AccountAnswer{}, ErrPortUnavailable
	}
	out := AccountAnswer{Account: account, Mapped: true}
	for index, day := range monthDays(month) {
		customer, ok, err := ports.Accounts.Customer(workspace, account, day)
		if err != nil {
			return AccountAnswer{}, ErrPortUnavailable
		}
		if ok && !validID(customer) || !ok && customer != "" {
			return AccountAnswer{}, ErrPortAnswer
		}
		if !ok || index > 0 && customer != out.Customer {
			out.Mapped = false
		}
		if index == 0 {
			out.Customer = customer
		}
	}
	if !out.Mapped {
		out.Customer = ""
	}
	answer, err := ports.Reconciliation.Ready(workspace, sc.provider, account, month, sc.currency)
	if err != nil {
		return AccountAnswer{}, ErrPortUnavailable
	}
	formed, ok := r.reconcileForm(answer)
	if !ok {
		return AccountAnswer{}, ErrPortAnswer
	}
	out.Reconcile = formed
	counted, run, manifest, err := ports.Usage.Counted(workspace, sc.provider, account, month)
	if err != nil {
		return AccountAnswer{}, ErrPortUnavailable
	}
	if counted != (validID(run) && validID(manifest)) || !counted && (run != "" || manifest != "") {
		return AccountAnswer{}, ErrPortAnswer
	}
	out.Counted, out.Run, out.Manifest = counted, run, manifest
	return out, nil
}

func askContract(ports Ports, workspace, month, contract string) (string, error) {
	if contract == "" {
		return ContractUnlinked, nil
	}
	if ports.Contracts == nil {
		return "", ErrPortUnavailable
	}
	result := ContractActive
	for _, day := range monthDays(month) {
		state, found, err := ports.Contracts.StateOn(workspace, contract, day)
		if err != nil {
			return "", ErrPortUnavailable
		}
		if found != contractStates[state] || !found && state != "" {
			return "", ErrPortAnswer
		}
		if !found {
			state = ContractMissing
		}
		if result == ContractActive {
			result = state
		}
	}
	return result, nil
}

func (r *Registry) Ask(ports Ports, workspace, transaction, month string) (Answers, error) {
	if !validID(workspace) || !validID(transaction) || !validMonth(month) {
		return Answers{}, ErrInvalid
	}
	r.enter()
	st, err := r.find(workspace, transaction)
	var sc scope
	if err == nil {
		sc = scopeOf(st, month)
	}
	r.leave()
	if err != nil {
		return Answers{}, err
	}
	out := Answers{Workspace: workspace, Transaction: transaction, Month: month, Provider: sc.provider, Currency: sc.currency, Contract: sc.contract, Accounts: []AccountAnswer{}}
	for _, account := range sc.accounts {
		answer, err := r.askAccount(ports, workspace, month, sc, account)
		if err != nil {
			return Answers{}, err
		}
		out.Accounts = append(out.Accounts, answer)
	}
	if out.ContractState, err = askContract(ports, workspace, month, sc.contract); err != nil {
		return Answers{}, err
	}
	return out, nil
}

func answersFit(st *stored, workspace, transaction, month string, a Answers) bool {
	sc := scopeOf(st, month)
	if a.Workspace != workspace || a.Transaction != transaction || a.Month != month || a.Provider != sc.provider || a.Currency != sc.currency || a.Contract != sc.contract {
		return false
	}
	if (a.Contract == "") != (a.ContractState == ContractUnlinked) || a.Contract != "" && !contractStates[a.ContractState] && a.ContractState != ContractMissing {
		return false
	}
	if len(a.Accounts) != len(sc.accounts) {
		return false
	}
	for index, answer := range a.Accounts {
		if answer.Account != sc.accounts[index] || answer.Reconcile.Ready && len(answer.Reconcile.Runs) == 0 || answer.Mapped != validID(answer.Customer) {
			return false
		}
	}
	return true
}

func (r *Registry) TermsAnswered(workspace, id, month string, a Answers) (TermsView, error) {
	if !validID(workspace) || !validID(id) || !validMonth(month) {
		return TermsView{}, ErrInvalid
	}
	r.enter()
	defer r.leave()
	st, err := r.find(workspace, id)
	if err != nil {
		return TermsView{}, err
	}
	if !answersFit(st, workspace, id, month, a) {
		return TermsView{}, ErrPortAnswer
	}
	out := termsFor(st, id, month)
	out.ContractState = a.ContractState
	return out, nil
}
