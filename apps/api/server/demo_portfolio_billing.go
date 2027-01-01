package server

import (
	"fmt"

	"github.com/myblueton-sw/hybrid_billing/modules/issuance"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

type sampleBill struct {
	Customer     string
	Cost, Charge int64
	Lines        []postedLine
}
type postedLine struct {
	Account, Reference, Contract, Service string
	Cost, Charge                          int64
}
type ledgerCommand struct {
	PolicyScope                                                                         string
	Policy                                                                              string
	Rate                                                                                *int
	Action, Version, Month, Account, Customer, Service, Contract, Topic, Number, Digest string
	Delta                                                                               int64
}

func customerNumber(id string) int {
	if len(id) != 5 || id[0] != 'C' {
		return 0
	}
	n, e := strconv.Atoi(id[1:])
	if e != nil || n < 1 || n > 1000 || fmt.Sprintf("C%04d", n) != id {
		return 0
	}
	return n
}
func (a customerAssignment) valid() bool {
	n := customerNumber(a.Customer)
	if n == 0 || !slices.Contains(businessServices, a.Service) {
		return false
	}
	for i := 1; i <= 1+n%3; i++ {
		if fmt.Sprintf("%s-%02d", a.Customer, i) == a.Contract {
			return true
		}
	}
	return false
}
func (s *sampleLedger) assignment(r *sampleReceipt, h int, m portfolioMapping) customerAssignment {
	if r.Profile == "msp" {
		if a, ok := s.state.Assignments[portfolioPeriods[h]+"/"+r.Account]; ok {
			return a
		}
	}
	owner := r.Owner
	if r.Profile == "single_enterprise" {
		n, _ := strconv.Atoi(r.Workload[1:])
		owner = portfolioOwner(n-1, portfolioPeriods[h], m)
	}
	return customerAssignment{owner, r.Service, r.Contract}
}
func rateLine(profile string, cost int64, owner string) portfolioMoney {
	v := portfolioMoney{Cost: cost, Charge: cost}
	if profile == "msp" {
		v.Margin = (cost*int64(6+customerNumber(owner)%10) + 50) / 100
		v.Charge += v.Margin
	}
	if profile == "group" {
		v.Transfer = (cost*15 + 50) / 100
	}
	return v
}
func (s *sampleLedger) freeze(h int, now time.Time) (frozenMonth, error) {
	f := frozenMonth{At: now.UTC()}
	plan, err := s.sharesThrough(h)
	if err != nil {
		return f, err
	}
	by := map[string]*sampleBill{}
	seen := map[string]bool{}
	var raw, posted int64
	count := 0
	for i := range s.export.Sources {
		r := &s.export.Sources[i]
		if r.Profile != "msp" {
			continue
		}
		a := s.assignment(r, h, portfolioMapping{})
		r, v, _ := s.evaluate(r, h, a, plan)
		if !a.valid() || seen[r.References[h]] || r.Cost[h] <= 0 {
			return f, errSimulation
		}
		seen[r.References[h]] = true
		raw += r.Cost[h]
		if by[a.Customer] == nil {
			by[a.Customer] = &sampleBill{Customer: a.Customer}
		}
		b := by[a.Customer]

		b.Cost += v.Cost
		b.Charge += v.Charge
		b.Lines = append(b.Lines, postedLine{r.Account, r.References[h], a.Contract, a.Service, v.Cost, v.Charge})
	}
	for _, id := range slices.Sorted(maps.Keys(by)) {
		b := by[id]
		var cost, charge int64
		if len(b.Lines) > 200 {
			return f, errSimulation
		}
		for _, x := range b.Lines {
			cost += x.Cost
			charge += x.Charge
			count++
		}
		if b.Cost != cost || b.Charge != charge {
			return f, errSimulation
		}
		posted += cost
		f.Bills = append(f.Bills, *b)
	}
	if raw <= 0 || posted != raw || len(seen) != count {
		return f, errSimulation
	}
	f.Digest = cycleDigest(f.Bills)
	return f, nil
}
func sampleAmount(n int64) string {
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%d.%02d", n/100, n%100), "0"), ".")
}
func (b sampleBill) draft(period, tenant string) issuance.Draft {
	d := issuance.Draft{ID: "bill-" + tenant + "-" + period + "-" + b.Customer, Kind: "demo-inv", Customer: b.Customer, Entity: tenant, Contract: "agreement-" + b.Customer, Currency: "USD", Scale: 2, Language: "en", Total: sampleAmount(b.Charge)}
	for _, v := range b.Lines {
		d.Lines = append(d.Lines, issuance.Line{Text: strings.Join([]string{period, v.Account, v.Service, v.Contract, v.Reference}, " "), Amount: sampleAmount(v.Charge)})
	}
	return d
}
func (s *sampleLedger) change(cmd ledgerCommand, now time.Time) error {
	if cmd.Version != s.version() {
		return errSimulationConflict
	}
	h := slices.Index(portfolioPeriods, cmd.Month)
	if h < 0 {
		return errSimulation
	}
	if cmd.PolicyScope != "" && cmd.Action != "pricing" {
		return errSimulation
	}
	scheduled := s.export.Origin != ""
	if scheduled && !s.validInput() {
		return errSimulationConflict
	}
	next := s.state
	f, closed := next.Months[cmd.Month]
	next.Months = maps.Clone(next.Months)
	switch cmd.Action {
	case "pricing":
		draft, err := s.pricingDraft(cmd)
		if err != nil {
			return err
		}
		next = draft
	case "policy", "rate":
		if closed {
			return errSimulationConflict
		}
		if err := s.configure(&next, cmd); err != nil {
			return err
		}
	case "map":
		a := customerAssignment{cmd.Customer, cmd.Service, cmd.Contract}
		if closed {
			return errSimulationConflict
		}
		if !a.valid() || !slices.ContainsFunc(s.export.Sources, func(r sampleReceipt) bool { return r.Profile == "msp" && r.Account == cmd.Account }) {
			return errSimulation
		}
		next.Assignments = maps.Clone(next.Assignments)
		next.Assignments[cmd.Month+"/"+cmd.Account] = a
		if scheduled {
			check := sampleLedger{state: next, export: s.export}
			if !check.validSettings() {
				return errSimulation
			}
		}
	case "settle":
		if closed {
			return errSimulationConflict
		}
		result, e := s.freeze(h, now)
		if e != nil {
			return e
		}
		next.Months[cmd.Month] = result
	case "issue", "split":
		if scheduled && (cmd.Action != "split" || f.Locked == nil || now.Before(*f.Locked)) {
			return errSimulationConflict
		}
		if !closed || len(f.Documents) > 0 && (f.Split || len(f.Automatic) == 0 || cmd.Action != "split") || now.Before(f.At) {
			return errSimulationConflict
		}
		check, e := s.freeze(h, now)
		if e != nil || check.Digest != f.Digest || cycleDigest(f.Bills) != f.Digest {
			return errSimulation
		}
		if cmd.Action == "split" {
			if scheduled {
				at := now.UTC()
				f.Final = &at
			}
			if e := s.splitMonth(&f, h, now, true); e != nil {
				return e
			}
			next.Months[cmd.Month] = f
			break
		}
		f.Documents = map[string]issuance.Snapshot{}
		offset := int64(10000 + h*1000)
		name := strings.TrimPrefix(next.Tenant, SampleWorkspace+"/")
		if name == ledgerNames[1] {
			offset += 10000
		}
		for _, b := range f.Bills {
			doc, e := issueSample(b.draft(cmd.Month, name), offset+int64(customerNumber(b.Customer)), now.UTC())
			if e != nil {
				return fmt.Errorf("sample issue: %w", e)
			}
			f.Documents[b.Customer] = doc
		}
		next.Months[cmd.Month] = f
	case "close", "publish":
		if scheduled && cmd.Action == "close" {
			if !closed || f.Locked != nil || f.Split || now.Before(f.At) {
				return errSimulationConflict
			}
			check, e := s.freeze(h, now)
			if e != nil || check.Digest != f.Digest || cycleDigest(f.Bills) != f.Digest {
				return errSimulation
			}
			at := now.UTC()
			f.Locked = &at
			next.Months[cmd.Month] = f
			break
		}
		if !f.Split || now.Before(f.At) {
			return errSimulationConflict
		}
		at := now.UTC()
		if cmd.Action == "close" {
			if f.Final != nil {
				return errSimulationConflict
			}
			f.Final = &at
		} else {
			if f.Final == nil || f.Published != nil || s.name() != ledgerNames[0] || now.Before(*f.Final) || !slices.ContainsFunc(f.Bills, func(b sampleBill) bool { return b.Customer == portalCustomer }) {
				return errSimulationConflict
			}
			f.Published = &at
		}
		if e := s.splitMonth(&f, h, now, false); e != nil {
			return e
		}
		next.Months[cmd.Month] = f
	case "correct":
		return s.correct(cmd, SampleAdmin, now)
	case "inquire":
		doc, ok := f.document(cmd.Customer, cmd.Number)
		if !ok || !slices.Contains([]string{"amount", "rate", "quantity"}, cmd.Topic) {
			return errSimulation
		}
		id := cycleDigest([]string{next.Tenant, doc.Digest, cmd.Topic})
		if slices.ContainsFunc(next.Cases, func(x portalCaseRow) bool { return x.ID == id }) {
			return errSimulationConflict
		}
		next.Cases = append(slices.Clone(next.Cases), portalCaseRow{portalCaseTarget: portalCaseTarget{Document: doc.Digest, Recipient: portfolioCustomer(customerNumber(cmd.Customer)), Period: cmd.Month, Number: doc.Number, Total: doc.Draft.Total, Currency: "USD"}, ID: id, Customer: cmd.Customer, Topic: cmd.Topic, Kind: "inquiry", Received: now.UTC().Format("2006-01-02 15:04")})
	default:
		return errSimulation
	}
	return s.commit(next)
}
