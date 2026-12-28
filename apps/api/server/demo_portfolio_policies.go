package server

import (
	"maps"
	"slices"
)

type policyShare struct {
	meterShare
	Scope, Method, Revision string
}

type sharePlan [4]map[string]policyShare

func policyTargets(a customerAssignment) [4]string {
	return [4]string{"line/" + a.Contract + "/" + a.Service, "contract/" + a.Contract, "customer/" + a.Customer, "service/" + a.Service}
}

func resolvePolicy(a customerAssignment, base string, rules map[string]string) (string, string) {
	for i, k := range policyTargets(a) {
		if value := rules[k]; value != "" {
			return [4]string{"line", "contract", "customer", "service"}[i], value
		}
	}
	return "month", base
}

func (l *sampleLedger) validOverrides() bool {
	for month, rules := range l.state.Overrides {
		h := slices.Index(portfolioPeriods, month)
		if h < 0 || len(rules) == 0 {
			return false
		}
		remaining := maps.Clone(rules)
		for _, v := range rules {
			if v != "equal" && v != "usage" {
				return false
			}
		}
		for i := range l.export.Sources {
			a := l.assignment(&l.export.Sources[i], h, portfolioMapping{})
			for _, k := range policyTargets(a) {
				delete(remaining, k)
			}
		}
		if len(remaining) != 0 {
			return false
		}
	}
	return true
}

func (l *sampleLedger) draftPolicy(next *ledgerState, cmd ledgerCommand) (bool, error) {
	month := cmd.Month
	if cmd.PolicyScope == "" || cmd.PolicyScope == "month" {
		if cmd.Policy == l.policy(month) {
			return false, nil
		}
		return true, l.configure(next, ledgerCommand{Action: "policy", Month: month, Policy: cmd.Policy})
	}
	keys := policyTargets(customerAssignment{cmd.Customer, cmd.Service, cmd.Contract})
	idx := slices.Index([]string{"line", "contract", "customer", "service"}, cmd.PolicyScope)
	if idx < 0 || cmd.Service == "" || !slices.Contains([]string{"equal", "usage", "inherit"}, cmd.Policy) {
		return false, errSimulation
	}
	k := keys[idx]
	rules := maps.Clone(next.Overrides[month])
	if rules == nil {
		rules = map[string]string{}
	}
	if rules[k] == cmd.Policy || cmd.Policy == "inherit" && rules[k] == "" {
		return false, nil
	}
	if cmd.Policy == "inherit" {
		delete(rules, k)
	} else {
		rules[k] = cmd.Policy
	}
	next.Overrides = maps.Clone(next.Overrides)
	if next.Overrides == nil {
		next.Overrides = map[string]map[string]string{}
	}
	if len(rules) == 0 {
		delete(next.Overrides, month)
	} else {
		next.Overrides[month] = rules
	}
	return true, nil
}

func sharedParts(cost, milli, quantity int64, direct, weights []int64) ([]meterShare, error) {
	cents, err := meterParts(cost, weights)
	if err != nil {
		return nil, err
	}
	units, err := meterParts(milli, weights)
	if err != nil {
		return nil, err
	}
	all := slices.Clone(direct)
	for i := range all {
		all[i] += units[i]
	}
	qty, err := meterParts(quantity, all)
	if err != nil {
		return nil, err
	}
	result := make([]meterShare, len(weights))
	for i := range result {
		result[i] = meterShare{cents[i], units[i], qty[i]}
	}
	return result, nil
}

func (l *sampleLedger) sharesThrough(h int) (sharePlan, error) {
	var result sharePlan
	if len(l.state.Overrides) == 0 {
		return result, nil
	}
	groups := map[string][]*sampleReceipt{}
	for i := range l.export.Sources {
		r := &l.export.Sources[i]
		groups[r.Parent] = append(groups[r.Parent], r)
	}
	for j := 0; j <= h; j++ {
		month := portfolioPeriods[j]
		rules := l.state.Overrides[month]
		if len(rules) == 0 {
			continue
		}
		revision := cycleDigest([]any{l.policy(month), rules})
		result[j] = map[string]policyShare{}
		for _, rows := range groups {
			var total, cost, units, quantity int64
			direct := make([]int64, len(rows))
			weights := make([]int64, len(rows))
			choices := make([]policyShare, len(rows))
			for i, r := range rows {
				x := r.Meters[j]
				total += x.Reading.Used
				direct[i] = x.Reading.Used
				cost += x.Usage.Cost
				units += x.Usage.Milli
				quantity += x.Usage.Quantity
			}
			if total <= 0 || total > 1e15 || len(rows) > 1000 {
				return result, errSimulation
			}
			for i, r := range rows {
				a := l.assignment(r, j, portfolioMapping{})
				scope, method := resolvePolicy(a, l.policy(month), rules)
				choices[i] = policyShare{Scope: scope, Method: method, Revision: revision}
				weights[i] = direct[i] * int64(len(rows))
				if method == "equal" {
					weights[i] = total
				}
			}
			amounts, err := sharedParts(cost, units, quantity, direct, weights)
			if err != nil {
				return result, err
			}
			for i, r := range rows {
				choices[i].meterShare = amounts[i]
				result[j][r.Account] = choices[i]
			}
		}
	}
	return result, nil
}
