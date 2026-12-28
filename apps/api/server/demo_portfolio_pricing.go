package server

import "slices"

type pricingTotals struct {
	Contract, Customer, Month int64
}

type pricingComparison struct {
	Before, After pricingTotals
}

func (s *sampleLedger) pricingDraft(cmd ledgerCommand) (ledgerState, error) {
	next := s.state
	h := slices.Index(portfolioPeriods, cmd.Month)
	if s.export.Origin == "" || next.Tenant != SampleWorkspace+"/"+ledgerNames[0] || h < 0 || cmd.Rate == nil || cmd.Account != "" || cmd.Number != "" || cmd.Service != "" || cmd.Digest != "" || cmd.Delta != 0 || cmd.Topic != "" {
		return next, errSimulation
	}
	if _, ok := next.Months[cmd.Month]; ok || cmd.Version != s.version() {
		return next, errSimulationConflict
	}
	if _, ok := s.export.Rates[cmd.Contract]; !ok || !slices.ContainsFunc(s.export.Sources, func(r sampleReceipt) bool {
		a := s.assignment(&r, h, portfolioMapping{})
		return a.Customer == cmd.Customer && a.Contract == cmd.Contract
	}) {
		return next, errSimulation
	}
	policyChanged := cmd.Policy != s.policy(cmd.Month)
	rateChanged := *cmd.Rate != s.percent(cmd.Month, cmd.Contract)
	if policyChanged {
		if err := s.configure(&next, ledgerCommand{Action: "policy", Month: cmd.Month, Policy: cmd.Policy}); err != nil {
			return next, err
		}
	}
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

func (s *sampleLedger) pricingTotals(cmd ledgerCommand) pricingTotals {
	var totals pricingTotals
	h := slices.Index(portfolioPeriods, cmd.Month)
	for i := range s.export.Sources {
		src := &s.export.Sources[i]
		a := s.assignment(src, h, portfolioMapping{})
		_, money, _ := s.evaluate(src, h, a)
		totals.Month += money.Charge
		if a.Customer == cmd.Customer {
			totals.Customer += money.Charge
			if a.Contract == cmd.Contract {
				totals.Contract += money.Charge
			}
		}
	}
	return totals
}

func (s *sampleLedger) previewPricing(cmd ledgerCommand) (pricingComparison, error) {
	next, err := s.pricingDraft(cmd)
	if err != nil {
		return pricingComparison{}, err
	}
	draft := sampleLedger{state: next, export: s.export}
	return pricingComparison{s.pricingTotals(cmd), draft.pricingTotals(cmd)}, nil
}
