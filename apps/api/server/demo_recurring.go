package server

import (
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/internal/erpconnect"
	"github.com/myblueton-sw/hybrid_billing/modules/draftauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/issuance"
)

type monthlyRule struct {
	Contract, Mode, First, Last string
	Day, Hour, Minute           int
}
type approvedSchedule struct {
	monthlyRule
	Operator, Reviewer, Binding string
	Cohort                      *manualCohort `json:",omitempty"`
}
type scheduleBook struct {
	Revision int
	Rules    map[string]approvedSchedule
	Pending  *approvedSchedule
}
type recurringHost struct {
	binding, dir string
	customers    map[string]erpconnect.Scope
	registry     erpconnect.Registry
	revision     int
	jobs         []recurringJob
	cursor       [3]int
	queue        map[string]int
	next         map[string]time.Time
	results      map[string]erpconnect.Result
}
type recurringJob struct {
	Month, Contract, Account, Customer, Number, Key, Binding string
	Charge                                                   int64
	Issued                                                   time.Time
	ManualDigest                                             string
}
type scheduleResult struct {
	Month, Contract, Account, Number, Status, Entry string
	Charge                                          int64
}
type recurringPage struct {
	LedgerVersion string `json:",omitempty"`
	Version       string
	Reviewer      bool
	Periods       []string
	Rules         map[string]approvedSchedule
	Pending       *approvedSchedule
	Customers     map[string]string
	Results       []scheduleResult
	Locked        []string
	Manual        map[string]manualCohort `json:",omitempty"`
}

func (s *Server) startRecurring() error {
	raw := os.Getenv("HB_MSP_ODOO_MAPPING")
	if raw == "" {
		return nil
	}
	origin := os.Getenv("HB_MSP_ODOO_ORIGIN")
	token := os.Getenv("HB_MSP_ODOO_TOKEN")
	u, e := url.Parse(origin)
	if !s.issuanceDemo() || !s.cfg.PersistDemo || s.simulation == nil || s.simulation.inputs == nil || s.checkpoint == nil || e != nil || u.Scheme != "https" || u.Hostname() != "127.0.0.1" || u.Port() == "" || origin != "https://"+u.Host || token == "" {
		return ErrConfig
	}
	pem, e := os.ReadFile(os.Getenv("HB_MSP_ODOO_CA"))
	if e != nil {
		return ErrConfig
	}
	reg, e := erpconnect.WithPrivateCA(origin, "hyb538msp", token, pem)
	if e != nil {
		return ErrConfig
	}
	var mapping struct {
		Company, Product, Tax int64
		Customers             map[string]int64
	}
	if strictDecode([]byte(raw), &mapping) != nil || mapping.Company <= 0 || mapping.Product <= 0 || mapping.Tax <= 0 || len(mapping.Customers) != 1000 {
		return ErrConfig
	}
	host := &recurringHost{registry: reg, dir: filepath.Join(s.cfg.Data, "msp-odoo"), customers: map[string]erpconnect.Scope{}, next: map[string]time.Time{}, results: map[string]erpconnect.Result{}}
	if checkData(host.dir) != nil || !monthlyDir(host.dir) {
		return ErrConfig
	}
	seen := map[int64]bool{}
	for id, partner := range mapping.Customers {
		if customerNumber(id) == 0 || partner <= 0 || seen[partner] {
			return ErrConfig
		}
		seen[partner] = true
		host.customers[id] = erpconnect.Scope{Workspace: SampleWorkspace, Entity: "Mirae", Connection: "msp-" + id, Provider: "odoo19", Currency: "USD", Company: mapping.Company, Customer: partner, Product: mapping.Product, Tax: mapping.Tax}
	}
	host.binding = cycleDigest([]any{"hyb538msp", host.customers})
	start, _ := gate.NewMonth(2025, 11)
	end, _ := gate.NewMonth(2026, 3)
	terms := gate.Terms{Action: gate.Issue, Kind: draftauthority.ResourceKind, Period: gate.Months(start, end), Scope: gate.Scope{WorkspaceID: SampleWorkspace, Customer: gate.All(), Contract: gate.All(), LegalEntity: gate.One("Mirae")}}
	now := s.clock()
	for _, id := range []string{SampleAdmin, SampleAdmin2} {
		if s.admin.AddGrant(gate.Grant{ID: "msp-recurring-" + id, SubjectID: id, Terms: terms, Validity: gate.Validity{NotBefore: now, NotAfter: now.Add(demoGrantValidity)}}) != nil {
			return ErrConfig
		}
	}
	s.recurring = host
	s.workers.Add(1)
	go func() { defer s.workers.Done(); every(time.Second, s.stop, nil, s.runRecurring) }()
	return nil
}

func (r monthlyRule) valid() bool {
	if r.manual() {
		return true
	}
	if r.Contract != "*" {
		id, _, ok := strings.Cut(r.Contract, "-")
		if !ok || !(customerAssignment{id, businessServices[0], r.Contract}).valid() {
			return false
		}
	}
	if r.Mode == "exclude" || r.Mode == "inherit" && r.Contract != "*" {
		return r == (monthlyRule{Contract: r.Contract, Mode: r.Mode})
	}
	if r.Mode != "monthly" || !slices.Contains(portfolioPeriods, r.First) || !slices.Contains(portfolioPeriods, r.Last) || r.First > r.Last {
		return false
	}
	_, err := r.plan().due(r.First)
	return err == nil
}
func (r monthlyRule) plan() monthlyPlan {
	return monthlyPlan{SampleWorkspace, r.Contract, "USD", "UTC", r.Day, r.Hour, r.Minute}
}
func (a approvedSchedule) validRequest() bool {
	if a.manual() {
		return a.Cohort != nil && a.Cohort.Count > 0 && a.Cohort.Cents > 0 && validPlanHash(a.Cohort.Proof)
	}
	return a.Cohort == nil && a.monthlyRule.valid()
}
func (a approvedSchedule) valid() bool {
	return a.validRequest() && a.Operator == SampleAdmin && a.Reviewer == SampleAdmin2 && validPlanHash(a.Binding)
}
func (a approvedSchedule) eligible(contract, month string, now time.Time) bool {
	if !a.valid() || a.Mode != "monthly" || a.Contract != "*" && a.Contract != contract || month < a.First || month > a.Last {
		return false
	}
	at, err := a.plan().due(month)
	return err == nil && !now.Before(at)
}
func (l *sampleLedger) scheduleVersion(binding string) string {
	parts := []any{l.state.Tenant, l.state.Source, binding, l.state.Schedules}
	for _, m := range portfolioPeriods {
		if a := l.state.Months[m].Handoff; a != nil {
			parts = append(parts, a)
		}
	}
	return cycleDigest(parts)
}
func (l *sampleLedger) updateSchedules(user, action, version, binding string, r monthlyRule) error {
	if version != l.scheduleVersion(binding) {
		return errSimulationConflict
	}
	next := l.state
	book := scheduleBook{Rules: map[string]approvedSchedule{}}
	if next.Schedules != nil {
		book = *next.Schedules
		book.Rules = maps.Clone(book.Rules)
	}
	p := book.Pending
	f := next.Months[r.First]
	var cohort manualCohort
	if r.manual() && action != "reject" {
		cohort = f.cohort(r.First, false)
		if next.Tenant != SampleWorkspace+"/Mirae" || f.Handoff != nil || cohort.Count == 0 || !l.validInput() {
			return errSimulationConflict
		}
	}
	switch action {
	case "propose":
		if user != SampleAdmin || p != nil || !r.valid() {
			return errSimulation
		}
		book.Pending = &approvedSchedule{monthlyRule: r, Operator: user, Binding: binding}
		if r.manual() {
			book.Pending.Cohort = &cohort
		}
	case "approve", "reject":
		if p == nil || p.Operator != SampleAdmin || user != SampleAdmin2 || p.monthlyRule != r {
			return errPortfolioDenied
		}
		if action == "approve" {
			approved := *p
			approved.Reviewer = user
			if !approved.valid() || approved.Binding != binding {
				return errSimulationConflict
			}
			if r.manual() {
				if cohort != *approved.Cohort {
					return errSimulationConflict
				}
				next.Months = maps.Clone(next.Months)
				f.Handoff = &approved
				next.Months[r.First] = f
			} else if r.Mode == "inherit" {
				delete(book.Rules, r.Contract)
			} else {
				book.Rules[r.Contract] = approved
			}
		}
		book.Pending = nil
	default:
		return errSimulation
	}
	book.Revision++
	next.Schedules = &book
	return l.commit(next)
}

func (s *Server) scheduleAccess(user string) bool {
	return s.recurring != nil && (user == SampleAdmin || user == SampleAdmin2) && !s.held() && s.closingUsable() && !s.checkpoint.failed.Load() && len(s.stranded) == 0 && s.autoStanding(user)
}
func (s *Server) recurringView(active session, a identity.Answer, cmd ledgerCommand, rule *monthlyRule, post bool) (any, error) {
	if !active.directDemo || active.alternateSample || a.Workspace() != SampleWorkspace || a.Role() != identity.Administrator || !s.scheduleAccess(a.User()) || !s.sampleWriteAllowed(a) {
		return nil, errPortfolioDenied
	}
	l, e := s.simulation.ledger(active, s.clock())
	if e != nil {
		return nil, e
	}
	if l.export.Origin == "" || l.state.Tenant != SampleWorkspace+"/Mirae" {
		return nil, errPortfolioDenied
	}
	host := s.recurring
	if post {
		if rule == nil || cmd != (ledgerCommand{Action: cmd.Action, Version: cmd.Version}) {
			return nil, errSimulation
		}
		if err := l.updateSchedules(a.User(), cmd.Action, cmd.Version, host.binding, *rule); err != nil {
			return nil, err
		}
	}
	v := recurringPage{Version: l.scheduleVersion(host.binding), Periods: portfolioPeriods, Reviewer: a.User() == SampleAdmin2, Customers: map[string]string{}}
	if b := l.state.Schedules; b != nil {
		v.Rules = b.Rules
		v.Pending = b.Pending
	}
	if v.Reviewer {
		return v, nil
	}
	v.LedgerVersion = l.version()
	v.Manual = map[string]manualCohort{}
	for n := 1; n <= 1000; n++ {
		v.Customers[fmt.Sprintf("C%04d", n)] = portfolioCustomer(n)
	}
	for _, m := range portfolioPeriods {
		f := l.state.Months[m]
		if f.Handoff == nil {
			if c := f.cohort(m, false); c.Count > 0 {
				v.Manual[m] = c
			}
		}
		if f.Locked != nil && !f.Split {
			v.Locked = append(v.Locked, m)
		}
		for _, job := range f.recurringJobs(m) {
			result := host.results[job.Key]
			status := result.State
			if status == "" {
				status = "queued"
			}
			if job.Binding != host.binding || status == "posted" && (result.ID <= 0 || result.Key != job.Key || result.Number == "" || result.Number == "/") {
				result.Number = ""
				status = "reconcile"
			}
			v.Results = append(v.Results, scheduleResult{m, job.Contract, job.Account, job.Number, status, result.Number, job.Charge})
		}
	}
	return v, nil
}

func recurringKey(m, account string) string {
	return "msp-" + cycleDigest([]string{SampleWorkspace, "Mirae", m, account})
}
func (f frozenMonth) recurringJobs(m string) []recurringJob {
	var jobs []recurringJob
	if len(f.Automatic) == 0 && f.Handoff == nil {
		return nil
	}
	for _, b := range f.Bills {
		for _, line := range b.Lines {
			rule, auto := f.Automatic[line.Contract]
			d := f.Documents[line.Account]
			job := recurringJob{Month: m, Contract: line.Contract, Account: line.Account, Customer: b.Customer, Number: d.Number, Key: d.Issuer, Binding: rule.Binding, Charge: line.Charge, Issued: d.IssuedAt}
			if !auto {
				if _, changed := f.Changes[line.Account]; f.Handoff == nil || changed {
					continue
				}
				job.Key = recurringKey(m, line.Account)
				job.Binding = f.Handoff.Binding
				job.ManualDigest = d.Digest
			}
			jobs = append(jobs, job)
		}
	}
	return jobs
}
func (s *Server) recurringAllowed(customer, contract, period string) bool {
	for _, user := range []string{SampleAdmin, SampleAdmin2} {
		if !s.mayIssue(autoPolicy{Workspace: SampleWorkspace, Customer: customer, Contract: contract, Issuer: "Mirae", First: period, Last: period, Operator: user}, period) {
			return false
		}
	}
	return true
}

func (l *sampleLedger) issueDue(h int, now time.Time, binding string, allowed func(string, string, string) bool) error {
	m := portfolioPeriods[h]
	f := l.state.Months[m]
	if l.state.Schedules == nil || f.Locked == nil || now.Before(*f.Locked) || f.Split {
		return nil
	}
	rules := l.state.Schedules.Rules
	auto := maps.Clone(f.Automatic)
	if auto == nil {
		auto = map[string]approvedSchedule{}
	}
	docs := maps.Clone(f.Documents)
	if docs == nil {
		docs = map[string]issuance.Snapshot{}
	}
	count := 0
	for _, b := range f.Bills {
		for _, line := range b.Lines {
			count++
			if _, ok := docs[line.Account]; ok {
				continue
			}
			r, ok := rules[line.Contract]
			if !ok {
				r = rules["*"]
			}
			if r.Binding != binding || !r.eligible(line.Contract, m, now) {
				continue
			}
			if !allowed(b.Customer, line.Contract, m) {
				return errPortfolioDenied
			}
			if len(docs) == len(f.Documents) {
				check, err := l.freeze(h, now)
				if err != nil || check.Digest != f.Digest || cycleDigest(f.Bills) != f.Digest || !l.validInput() {
					return errSimulation
				}
			}
			d := lineDraft(b, line, m, l.name())
			doc, err := issueSampleAs(d, l.numberStart(h)+int64(count), now.UTC(), recurringKey(m, line.Account), r.Reviewer)
			if err != nil {
				return err
			}
			docs[line.Account] = doc
			auto[line.Contract] = r
		}
	}
	if len(docs) == len(f.Documents) {
		return nil
	}
	for contract := range auto {
		if _, prior := f.Automatic[contract]; !prior {
			customer, _, _ := strings.Cut(contract, "-")
			if !allowed(customer, contract, m) {
				return errPortfolioDenied
			}
		}
	}
	f.Automatic = auto
	f.Documents = docs
	if len(docs) == count {
		stamp := now.UTC()
		f.Final = &stamp
		f.Split = true
	}
	next := l.state
	next.Months = maps.Clone(next.Months)
	next.Months[m] = f
	return l.commit(next)
}
