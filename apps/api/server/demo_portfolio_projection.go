package server

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

type sampleAccount struct {
	portfolioMoney
	Account, Provider, Name, Owner, Customer, Contract, Service, Reference, Version string
	Facts                                                                           []portfolioFact
}
type sampleOther struct {
	Provider, Name, Account, Version, Unit string
	Usage, Estimate                        int
}
type sampleChoice struct {
	Provider, Name, Account, Service, Owner, Customer string
}
type extraOption struct{ Provider, Name, Account string }
type portfolioInvoiceRow struct {
	Customer, Client, Manager, Provider, Name, Account, Contract, Service, Number, Original string
	Cost, Base, Total                                                                       int64
	Pending                                                                                 bool
}
type portfolioReport struct {
	Basis                                       *portfolioBasisTotals `json:",omitempty"`
	Trace                                       *costTrace            `json:",omitempty"`
	Focus                                       *focusQueryResult     `json:"focusQuery,omitempty"`
	Overrides                                   map[string]string     `json:",omitempty"`
	Policy                                      string                `json:",omitempty"`
	Direct, Shared                              int64
	Evidence                                    map[string]allocationEvidence `json:",omitempty"`
	ContractRates                               map[string]int                `json:",omitempty"`
	SourceAccounts                              map[string]string             `json:",omitempty"`
	Locked                                      bool                          `json:",omitempty"`
	InvoiceIndex                                []portfolioInvoiceRow         `json:",omitempty"`
	Training, Split, Final, Published           bool
	Invoices                                    []ledgerInvoice `json:",omitempty"`
	InvoiceCount, PortalCount                   int
	Adjustments                                 int64
	Supplemental                                []extraOption  `json:",omitempty"`
	Choices                                     []sampleChoice `json:",omitempty"`
	Whole                                       portfolioMoney
	WholeCustomers, WholeAccounts               int
	Tenant, Version, Phase, SettledAt, IssuedAt string
	Collected, Checked                          time.Time
	Filtered                                    portfolioMoney
	Accounts                                    []sampleAccount
	Other                                       []sampleOther
	AccountCount                                int
	CanInquire                                  bool
}

func sampleUnit(profile string, u portfolioUnit, i int) portfolioRow {
	r := portfolioRow{portfolioUnit: u, Status: "normal"}
	n := i + 1
	if profile == "single_enterprise" {
		fmt.Sscanf(u.ID, "T%d", &n)
	}
	switch profile {
	case "msp":
		r.Manager = fmt.Sprintf("OPS-%02d", 1+i%10)
		r.Rate = 6 + n%10
		r.Contracts = 1 + n%3
		r.Status = "ready"
	case "single_enterprise":
		r.Budget = 62500000 + 18750000*int64(n%5)
	case "group":
		r.Budget = 150000000 + 12000000*int64(n)
	case "personal":
		r.Budget = 3500 + 1400*int64(n)
	}
	return r
}

func portfolioSelection(raw string) func(string) bool {
	if raw == "" {
		return func(string) bool { return true }
	}
	options := map[string]bool{}
	for _, v := range strings.Split(raw, "|") {
		options[strings.ToLower(strings.TrimSpace(v))] = true
	}
	return func(value string) bool { return options[strings.ToLower(value)] }
}

func (l *sampleLedger) view(q portfolioQuery, actor string, m portfolioMapping) (portfolioView, error) {
	role := portfolioRole(actor)
	v := portfolioView{Role: role, Profile: q.Profile, Month: q.Month, Page: q.Page, Size: 20, States: map[string]int{}, Rows: []portfolioRow{}}
	h := slices.Index(portfolioPeriods, q.Month)
	if q.Documents && (actor != SampleAdmin || q.Profile != "msp" || !q.Slice || q.ID != "" || q.Sources || q.State != "issued" || q.Manager != "" || q.Search != "" || q.Sort != "" || q.Scope != "" || q.Page != 1) {
		return v, errPortfolioDenied
	}
	if role == "" || role != "all" && q.Profile != "single_enterprise" {
		return v, errPortfolioDenied
	}
	if h < 0 || !slices.Contains(portfolioProfiles, q.Profile) || q.Page < 1 || q.Page > 50 || len(q.Search) > 180 || !slices.Contains([]string{"", "cost", "name", "growth", "id"}, q.Sort) {
		return v, errSimulation
	}
	v.Tenant = strings.TrimPrefix(l.state.Tenant, SampleWorkspace+"/")
	v.Collected = l.state.Collected
	v.Checked = l.checked
	if role == "all" {
		v.Version = l.version()
		v.Revision = m.Revision
	}
	v.Analysis = newPortfolioAnalysis(h)
	assigned := assignedQuery{make([]assignedSum, h+1), map[string]assignedSum{}}
	directory, loadErr := l.directory(q.Profile)
	if loadErr != nil {
		return v, loadErr
	}
	units := directory.units(role)
	internal := internalProfile(q.Profile)
	if internal {
		v.Trace = &costTrace{}
		if h > 0 {
			v.Trace.PreviousMonth = portfolioPeriods[h-1]
		}
		v.Applied = map[string]appliedPolicy{}
		v.Managed = map[string]bool{}
	}
	enterprise := q.Profile == "single_enterprise"
	msp := q.Profile == "msp"
	if !msp {
		v.Units = units
	}
	if enterprise {
		v.Size = max(len(units), len(portfolioTeams))
	}
	close, closed := l.state.Months[q.Month]
	parents := map[string]bool{}
	if l.export.Origin != "" {
		v.Basis = &portfolioBasisTotals{}
		if role == "all" {
			v.Basis.Source = &l.sourceCosts[h]
		}
		v.SourceAccounts = map[string]string{}
	}
	if msp {
		if l.export.Origin != "" {
			v.Policy = l.policy(q.Month)
			v.Overrides = l.state.Overrides[q.Month]
			v.ContractRates = map[string]int{}
			v.Evidence = map[string]allocationEvidence{}
			v.Locked = close.Locked != nil
		}
		v.Phase = "open"
		if closed {
			v.Phase = "settled"
			v.SettledAt = stamp(close.At)
		}
		if len(close.Documents) > 0 {
			if close.Split || len(close.Automatic) == 0 {
				v.Phase = "issued"
			}
			v.Split = close.Split || len(close.Automatic) > 0
			v.Final = close.Final != nil
			v.Published = close.Published != nil
			v.InvoiceCount = len(close.Documents)
			for _, doc := range close.Documents {
				v.IssuedAt = stamp(doc.IssuedAt)
				break
			}
		}
	}
	rows := map[string]*portfolioRow{}
	scopeOK := portfolioSelection(q.Scope)
	if internalProfile(q.Profile) && q.Scope != "" {
		permitted := map[string]bool{}
		for _, u := range units {
			permitted[u.ID] = true
			if u.Division != "" {
				if q.Profile != "group" || u.Division == "Mirae Group" {
					permitted[u.Division] = true
				}
			}
		}
		if !validScopeItems(q.Scope, permitted) {
			return v, errPortfolioDenied
		}
	}
	for i, u := range units {
		if q.Scope != "" && !scopeOK(u.Division) && !scopeOK(u.ID) && !directory.includes(u.ID, scopeOK) {
			continue
		}
		r := sampleUnit(q.Profile, u, i)
		if internal && (directory.get(u.ID).Kind == "unit" || directory.get(u.ID).Kind == "org") {
			r.Budget = 0
		}
		rows[u.ID] = &r
	}
	if len(rows) == 0 || q.ID != "" && rows[q.ID] == nil {
		return v, errPortfolioDenied
	}
	wholeRows := map[string]portfolioMoney{}
	sliced := q.Slice && (q.Customer != "" || q.Account != "" || q.Service != "" || q.Provider != "")
	multiProvider := sliced && strings.Contains(q.Provider, "|")
	multiAccount := sliced && strings.Contains(q.Account, "|")
	multiService := sliced && strings.Contains(q.Service, "|")
	multiCustomer := sliced && msp && strings.Contains(q.Customer, "|")
	providerOK, accountOK, serviceOK, customerOK := portfolioSelection(q.Provider), portfolioSelection(q.Account), portfolioSelection(q.Service), portfolioSelection(q.Customer)
	name := strings.ToLower(strings.TrimSpace(q.Customer))
	searchName := name != "" && !strings.Contains(name, "|") && !(len(name) == 5 && name[0] == 'c' && customerNumber(strings.ToUpper(name)) > 0)
	matches := func(s *sampleReceipt, a customerAssignment) bool {
		return !sliced || providerOK(s.Provider) && (accountOK(s.Account) || s.sourceID != "" && accountOK(s.sourceID) || s.Parent != "" && accountOK(s.Parent)) && serviceOK(a.Service) && (customerOK(a.Customer) || searchName && strings.Contains(strings.ToLower(rows[a.Customer].Name), name))
	}
	plan, err := l.sharesThrough(h)
	if err != nil {
		return v, err
	}
	numbers := map[string][]string{}
	providers := map[string]portfolioService{}
	apps := map[string]portfolioService{}
	sources, err := directory.sources(l)
	if err != nil {
		return v, err
	}
	for i := range sources {
		s := &sources[i]
		if s.Profile != q.Profile {
			continue
		}
		if role != "all" && !slices.ContainsFunc(units, func(u portfolioUnit) bool { return u.ID == s.Owner }) {
			continue
		}
		a, rule := directory.resolve(s, q.Month, l.assignment(s, h, m))
		r := rows[a.Customer]
		s, money, evidence := l.evaluate(s, h, a, plan)
		if internal {
			money.Transfer = rule.share(money.Cost)
			if q.ID != "" && a.Customer == q.ID && r != nil && matches(s, a) {
				if role == "all" {
					v.Applied[s.Account] = rule
				} else {
					v.Applied[s.Account] = appliedPolicy{Percent: rule.Percent}
				}
			}
			if rule.Group != "" && role == "all" {
				v.Managed[s.Workload] = true
			}
		}
		if s.Meters != nil && r != nil && matches(s, a) && (q.ID == "" || q.ID == a.Customer) {
			v.Direct += evidence.Direct
			v.Shared += evidence.Shared
			if q.Sources || q.ID != "" {
				v.Evidence[s.Account] = evidence
			}
		}
		if _, exists := close.Documents[s.Account]; msp && (close.Split || exists && len(close.Automatic) > 0) {
			if a.Customer == portalCustomer {
				v.PortalCount++
			}
			line := postedLine{s.Account, s.References[h], a.Contract, a.Service, money.Cost, money.Charge}
			inv := close.invoice(q.Month, sampleBill{Customer: a.Customer}, line)
			diff := inv.Total - inv.Base
			v.Adjustments += diff
			money.Charge += diff
			money.Margin += diff
			if r != nil && matches(s, a) {
				numbers[a.Customer] = append(numbers[a.Customer], inv.Number)
				if q.Documents {
					v.InvoiceIndex = append(v.InvoiceIndex, portfolioInvoiceRow{
						Customer: a.Customer, Client: r.Name, Manager: r.Manager, Provider: s.Provider, Name: s.Name, Account: s.Account, Contract: a.Contract, Service: a.Service, Number: inv.Number, Original: inv.Original, Cost: money.Cost, Base: inv.Base, Total: inv.Total, Pending: inv.Pending,
					})
				}
				if q.ID == a.Customer {
					v.Invoices = append(v.Invoices, inv)
				}
			}
		}
		if r != nil {
			if v.Basis != nil && (q.ID == "" || q.ID == a.Customer) {
				v.SourceAccounts[s.Account] = s.Parent
			}
			full := wholeRows[a.Customer]
			full.add(money)
			wholeRows[a.Customer] = full
			v.WholeAccounts++
			if q.Slice {
				v.Choices = append(v.Choices, sampleChoice{s.Provider, s.Name, s.Account, a.Service, a.Customer, r.Name})
			}
			if !matches(s, a) {
				r = nil
			}
		}
		var priorOwner, priorKey, previousOwner string
		var previousRule appliedPolicy
		for j := 0; j <= h; j++ {
			if !s.active(j) {
				continue
			}
			assignment, priorRule := directory.resolve(s, portfolioPeriods[j], l.assignment(s, j, m))
			owner := assignment.Customer
			if j == h-1 {
				previousOwner, previousRule = owner, priorRule
			}
			if rows[owner] == nil {
				continue
			}
			if j == h-1 {
				full := wholeRows[owner]
				full.Prior += s.Cost[j]
				wholeRows[owner] = full
			}
			if !matches(s, assignment) {
				continue
			}
			if j == h-1 {
				priorOwner = owner
				priorKey = s.Workload
				if enterprise && priorRule.Group != "" {
					priorKey += "/" + owner
				}
				if msp {
					priorKey = assignment.Service
				}
				rows[owner].Prior += s.Cost[j]
				if r != nil && (q.ID == "" || q.ID == owner) {
					money.Prior = s.Cost[j]
				}
			}
			if q.ID != "" && q.ID != owner {
				continue
			}
			assigned.add(j, s.Provider, s.Cost[j])
			if multiProvider {
				v.Analysis.addSeries("provider", s.Provider, j, s.Cost[j])
			}
			if multiAccount {
				account := s.Account
				if s.sourceID != "" && accountOK(s.sourceID) {
					account = s.sourceID
				}
				if s.Parent != "" && accountOK(s.Parent) {
					account = s.Parent
				}
				v.Analysis.addSeries("account", account, j, s.Cost[j])
			}
			if multiService {
				v.Analysis.addSeries("service", assignment.Service, j, s.Cost[j])
			}
			if multiCustomer {
				v.Analysis.addSeries("customer", owner, j, s.Cost[j])
			}
			if j == h {
				for _, fact := range s.Facts[h] {
					if role != "all" {
						fact.Tags = maps.Clone(fact.Tags)
						delete(fact.Tags, "cost-center")
					}
					if s.Meters != nil {
						v.Analysis.recordMapped(fact, assignment.Service == "AI", s.Account)
					} else {
						v.Analysis.record(fact)
					}
				}
			}
		}
		if internal {
			current := r != nil && (q.ID == "" || q.ID == a.Customer)
			previous := priorOwner != "" && (q.ID == "" || q.ID == priorOwner)
			v.Trace.record(s, h, current, previous, a.Customer, previousOwner, rule, previousRule, role != "all", q.ID != "")
		}
		key := s.Workload
		if enterprise && rule.Group != "" {
			key += "/" + a.Customer
		}
		if msp {
			key = a.Service
		}
		app := apps[key]
		app.ID = key
		app.Name = a.Service
		b := providers[s.Provider]
		b.ID = s.Provider
		b.Name = s.Name
		if priorOwner != "" && (q.ID == "" || q.ID == priorOwner) {
			b.Prior += s.Cost[h-1]
			if priorKey != key {
				previous := apps[priorKey]
				previous.ID = priorKey
				previous.Name = s.Service
				if msp {
					previous.Name = priorKey
				}
				previous.Prior += s.Cost[h-1]
				apps[priorKey] = previous
			} else {
				app.Prior += s.Cost[h-1]
			}
		}
		if r != nil {
			current := money
			current.Prior = 0
			r.portfolioMoney.add(current)
			r.Services++
			if q.ID == "" || q.ID == a.Customer {
				v.AccountCount++
				if v.Basis != nil {
					parents[s.Parent] = true
				}
				b.portfolioMoney.add(current)
				app.portfolioMoney.add(current)
				app.Owner = a.Customer
				if q.ID != "" {
					name := s.Name
					if enterprise {
						name = a.Service
					}
					v.Lines = append(v.Lines, portfolioService{money, key, name, a.Customer, s.Provider, s.Account, a.Contract})
				}
				if q.Sources && providerOK(s.Provider) && (accountOK(s.Account) || s.sourceID != "" && accountOK(s.sourceID) || s.Parent != "" && accountOK(s.Parent)) && serviceOK(a.Service) {
					x := sampleAccount{money, s.Account, s.Provider, s.Name, a.Customer, r.Name, a.Contract, a.Service, s.References[h], s.Version, s.Facts[h]}
					if role != "all" {
						x.Facts = slices.Clone(s.Facts[h])
						for j := range x.Facts {
							x.Facts[j].Tags = maps.Clone(x.Facts[j].Tags)
							delete(x.Facts[j].Tags, "cost-center")
						}
					}
					v.Accounts = append(v.Accounts, x)
				}
			}
		}
		if b.Cost > 0 || b.Prior > 0 {
			providers[s.Provider] = b
		}
		if (enterprise || msp) && (app.Cost > 0 || app.Prior > 0) {
			apps[key] = app
		}
	}
	if v.Basis != nil {
		v.Basis.Accounts = len(parents)
	}
	if (q.Sources || q.Slice) && role == "all" && (msp || v.Basis != nil) && q.Scope == "" && q.ID == "" {
		for _, x := range l.export.Supplemental {
			if q.Slice {
				v.Supplemental = append(v.Supplemental, extraOption{x.Provider, x.Name, x.Account})
			}
			if q.Sources && (!q.Slice || q.Customer == "" && q.Service == "") && providerOK(x.Provider) && accountOK(x.Account) {
				v.Other = append(v.Other, sampleOther{x.Provider, x.Name, x.Account, x.Version, x.Unit, x.Periods[h].Usage, x.Periods[h].Estimate})
			}
		}
	}
	results := []portfolioRow{}
	search := strings.ToLower(strings.TrimSpace(q.Search))
	for _, u := range units {
		r := rows[u.ID]
		if r == nil {
			continue
		}
		full := wholeRows[u.ID]
		full.Budget = r.Budget
		v.Whole.add(full)
		if full.Cost > 0 {
			v.WholeCustomers++
		}
		if sliced && r.Services == 0 && !(internal && (r.Prior > 0 || q.ID == u.ID)) {
			v.Summary.Prior += r.Prior
			continue
		}
		if msp {
			if v.Policy != "" {
				for i := 1; i <= r.Contracts; i++ {
					id := fmt.Sprintf("%s-%02d", u.ID, i)
					v.ContractRates[id] = l.percent(q.Month, id)
				}
			}
			if list := numbers[u.ID]; len(list) > 0 {
				r.Document = strings.Join(list, ", ")
				r.Status = "issued"
			} else if doc, ok := close.Documents[u.ID]; ok {
				r.Document = doc.Number
				r.Status = "issued"
			} else if full.Cost == 0 {
				r.Status = "empty"
			} else if closed {
				r.Status = "settled"
			} else if h > 0 && full.Prior > 0 && full.Cost > full.Prior*2 {
				r.Status = "review"
			}
		} else {
			if internal && r.Budget == 0 {
				r.Status = "unbudgeted"
			} else if full.Cost > r.Budget {
				r.Status = "over"
			}
			if h < 3 && q.Profile == "personal" {
				r.Document = q.Month + "-" + u.ID
			}
		}
		v.Total++
		v.Summary.add(r.portfolioMoney)
		v.States[r.Status]++
		if u.ID == q.ID {
			v.Detail = r
		}
		if q.Manager != "" && r.Manager != q.Manager || q.State != "" && q.State != r.Status || !strings.Contains(strings.ToLower(u.ID+" "+u.Name+" "+u.Division+" "+r.Document), search) {
			continue
		}
		v.Filtered.add(r.portfolioMoney)
		results = append(results, *r)
	}
	for _, key := range slices.Sorted(maps.Keys(providers)) {
		v.Providers = append(v.Providers, providers[key])
	}
	slices.SortStableFunc(v.Providers, func(a, b portfolioService) int { return cmp.Compare(b.Cost, a.Cost) })
	for _, id := range slices.Sorted(maps.Keys(apps)) {
		v.Assignments = append(v.Assignments, apps[id])
	}
	if internal {
		total := v.Summary
		if v.Detail != nil {
			total = v.Detail.portfolioMoney
		}
		t := v.Trace
		if t.Current != total.Cost || t.Share != total.Transfer || t.Prior != total.Prior || h > 0 && t.Prior+t.Allocation+t.Usage+t.Other != t.Current {
			return v, errSimulation
		}
	}
	if v.Basis != nil && v.Basis.Source != nil && q.Scope == "" && v.Whole.Cost != *v.Basis.Source {
		return v, errSimulation
	}
	if err := assigned.project(&v); err != nil {
		return v, err
	}
	v.Analysis.finish()
	v.paginate(q, results)
	return v, nil
}
