package server

import "slices"

type pricingTotals struct {
	Contract, Customer, Month, Service int64
}

type pricingComparison struct {
	Before, After  pricingTotals
	OtherCustomers int
	Scope, Method  string
}

func (s *sampleLedger) pricingDraft(cmd ledgerCommand) (ledgerState, error) {
	next := s.state
	h := slices.Index(portfolioPeriods, cmd.Month)
	if s.export.Origin == "" || next.Tenant != SampleWorkspace+"/"+ledgerNames[0] || h < 0 || cmd.Rate == nil || cmd.Account != "" || cmd.Number != "" || cmd.PolicyScope == "" && cmd.Service != "" || cmd.PolicyScope != "" && cmd.Service == "" || cmd.Digest != "" || cmd.Delta != 0 || cmd.Topic != "" {
		return next, errSimulation
	}
	if _, ok := next.Months[cmd.Month]; ok || cmd.Version != s.version() {
		return next, errSimulationConflict
	}
	if _, ok := s.export.Rates[cmd.Contract]; !ok || !slices.ContainsFunc(s.export.Sources, func(r sampleReceipt) bool {
		a := s.assignment(&r, h, portfolioMapping{})
		return a.Customer == cmd.Customer && a.Contract == cmd.Contract && (cmd.Service == "" || a.Service == cmd.Service)
	}) {
		return next, errSimulation
	}
	policyChanged, err := s.draftPolicy(&next, cmd)
	if err != nil {
		return next, err
	}
	rateChanged := *cmd.Rate != s.percent(cmd.Month, cmd.Contract)
	if rateChanged {
		if err := s.configure(&next, ledgerCommand{Action: "rate", Month: cmd.Month, Customer: cmd.Customer, Contract: cmd.Contract, Rate: cmd.Rate}); err != nil {
			return next, err
		}
	}
	if !policyChanged && !rateChanged && cmd.Action == "pricing" {
		return next, errSimulation
	}
	return next, nil
}

func (s *sampleLedger) pricingTotals(cmd ledgerCommand, customers map[string]int64) (pricingTotals, error) {
	var totals pricingTotals
	h := slices.Index(portfolioPeriods, cmd.Month)
	plan, err := s.sharesThrough(h)
	if err != nil {
		return totals, err
	}
	for i := range s.export.Sources {
		src := &s.export.Sources[i]
		a := s.assignment(src, h, portfolioMapping{})
		_, money, _ := s.evaluate(src, h, a, plan)
		customers[a.Customer] += money.Charge
		totals.Month += money.Charge
		if a.Customer == cmd.Customer {
			totals.Customer += money.Charge
			if a.Contract == cmd.Contract {
				totals.Contract += money.Charge
				if a.Service == cmd.Service {
					totals.Service += money.Charge
				}
			}
		}
	}
	return totals, nil
}

func (s *sampleLedger) previewPricing(cmd ledgerCommand) (pricingComparison, error) {
	var result pricingComparison
	next, err := s.pricingDraft(cmd)
	if err != nil {
		return result, err
	}
	draft := sampleLedger{state: next, export: s.export}
	before, after := map[string]int64{}, map[string]int64{}
	result.Before, err = s.pricingTotals(cmd, before)
	if err != nil {
		return result, err
	}
	result.After, err = draft.pricingTotals(cmd, after)
	if err != nil {
		return result, err
	}
	for id, charge := range before {
		if id != cmd.Customer && after[id] != charge {
			result.OtherCustomers++
		}
	}
	result.Scope, result.Method = resolvePolicy(customerAssignment{cmd.Customer, cmd.Service, cmd.Contract}, draft.policy(cmd.Month), next.Overrides[cmd.Month])
	return result, nil
}
