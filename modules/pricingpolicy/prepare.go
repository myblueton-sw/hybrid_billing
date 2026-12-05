package pricingpolicy

import (
	"sort"

	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

type Report struct {
	Unreachable []string
	Contested   [][2]string
}

func Prepare(policy rating.Policy) Report {
	out := Report{Unreachable: []string{}, Contested: [][2]string{}}
	contract := false
	for _, rule := range policy.Rules {
		contract = contract || rule.Level == rating.Contract
	}
	for _, rule := range policy.Rules {
		if contract && (rule.Level == rating.Group || rule.Level == rating.Default) {
			out.Unreachable = append(out.Unreachable, rule.ID)
		}
	}
	for _, a := range policy.Rules {
		for _, b := range policy.Rules {
			if a.ID == b.ID || a.Type != rating.Flat || b.Type != rating.Flat || !includes(a, rating.SKU) || !includes(b, rating.Service) {
				continue
			}
			out.Contested = append(out.Contested, [2]string{a.ID, b.ID})
		}
	}
	sort.Strings(out.Unreachable)
	sort.Slice(out.Contested, func(i, j int) bool {
		if out.Contested[i][0] != out.Contested[j][0] {
			return out.Contested[i][0] < out.Contested[j][0]
		}
		return out.Contested[i][1] < out.Contested[j][1]
	})
	return out
}

func includes(rule rating.Rule, level rating.Level) bool {
	for _, inclusion := range rule.Includes {
		if inclusion.Level == level {
			return true
		}
	}
	return false
}
