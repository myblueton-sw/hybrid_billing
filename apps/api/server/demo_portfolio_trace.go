package server

import (
	"maps"
	"math/big"
)

type costBridge struct {
	Prior, Allocation, Usage, Other, Current        int64
	PriorShare, Share, RateEffect                   int64
	Arrivals, Departures, Moves, Matched, Unmatched int
}

type usageEvidence struct {
	portfolioFact
	PriorQuantity, PriorBilled, UsageEffect *int64
}

type costAccount struct {
	PriorSourceCost                                                               *int64
	Account, Provider, Service, Source, Beneficiary, Previous, Version, Reference string
	PriorCost, Cost, Share, RateEffect                                            int64
	Percent, PriorPercent                                                         int
	Arrived, Departed                                                             bool
	Facts                                                                         []usageEvidence
}

type costTrace struct {
	PreviousMonth string
	costBridge
	Accounts []costAccount `json:",omitempty"`
}

func measuredEffect(old, current portfolioFact) int64 {
	var numerator, denominator, remainder big.Int
	numerator.Sub(big.NewInt(current.ConsumedQuantity), big.NewInt(old.ConsumedQuantity))
	numerator.Mul(&numerator, big.NewInt(old.BilledCost))
	denominator.SetInt64(old.ConsumedQuantity)
	sign := numerator.Sign()
	numerator.QuoRem(&numerator, &denominator, &remainder)
	remainder.Abs(&remainder)
	if remainder.Lsh(&remainder, 1).Cmp(&denominator) >= 0 {
		numerator.Add(&numerator, big.NewInt(int64(sign)))
	}
	return numerator.Int64()
}

func meterKey(f portfolioFact) [4]string {
	return [4]string{f.ServiceName, f.SkuId, f.ConsumedUnit, f.ResourceId}
}

func (v *costTrace) measure(x *costAccount, now, prior []portfolioFact, restricted, detail, continuing bool) int64 {
	counts := map[[4]string]int{}
	previous := map[[4]string]portfolioFact{}
	if len(prior) > 0 {
		for _, f := range prior {
			k := meterKey(f)
			counts[k]++
			previous[k] = f
		}
		for _, f := range now {
			counts[meterKey(f)]++
		}
	}
	var usage int64
	for _, f := range now {
		line := usageEvidence{portfolioFact: f}
		if len(prior) > 0 {
			k := meterKey(f)
			old, ok := previous[k]
			if ok && counts[k] == 2 && f.ConsumedUnit != "" && f.SkuId != "" && f.ServiceName != "" && old.ConsumedQuantity > 0 && f.ConsumedQuantity >= 0 {
				effect := measuredEffect(old, f)
				line.PriorQuantity = &old.ConsumedQuantity
				line.PriorBilled = &old.BilledCost
				if continuing {
					line.UsageEffect = &effect
					usage += effect
					v.Matched++
				}
			} else if continuing {
				v.Unmatched++
			}
		}
		if detail {
			if restricted {
				line.Tags = maps.Clone(f.Tags)
				delete(line.Tags, "cost-center")
			}
			x.Facts = append(x.Facts, line)
		}
	}
	return usage
}

func (v *costTrace) record(s *sampleReceipt, h int, current, prior bool, owner, oldOwner string, rule, oldRule appliedPolicy, restricted, detail bool) {
	if !current && !prior {
		return
	}
	x := costAccount{Account: s.Account, Provider: s.Name, Service: s.Service, Source: s.Owner, Version: s.Version}
	if prior {
		x.PriorCost = s.Cost[h-1]
		v.Prior += x.PriorCost
		v.PriorShare += oldRule.share(x.PriorCost)
	}
	if h > 0 && s.active(h-1) && (prior || !restricted) {
		x.PriorPercent = oldRule.Percent
		x.PriorSourceCost = &s.Cost[h-1]
		x.Previous = oldOwner
	}
	if current || !restricted {
		x.Beneficiary = owner
	}
	if current {
		x.Cost = s.Cost[h]
		x.Share = rule.share(x.Cost)
		x.Percent = rule.Percent
		x.Reference = s.References[h]
		v.Current += x.Cost
		v.Share += x.Share
		var previous []portfolioFact
		if prior || detail && x.PriorSourceCost != nil {
			previous = s.Facts[h-1]
		}
		metered := rule.Product != nil && rule.Product.Meter != nil
		effect := v.measure(&x, s.Facts[h], previous, restricted, detail, prior && !metered)
		if prior && metered {
			shift := rule.Product.Meter.priorBasis - x.PriorCost
			v.Allocation += shift
			v.Other -= shift
		}
		if prior {
			v.Usage += effect
			v.Other += x.Cost - x.PriorCost - effect
			if rule.Percent != oldRule.Percent {
				x.RateEffect = x.Share - (appliedPolicy{Percent: oldRule.Percent}).share(x.Cost)
			}
			v.RateEffect += x.RateEffect
			if owner != oldOwner {
				v.Moves++
			}
		} else if h > 0 {
			x.Arrived = true
			v.Arrivals++
			if metered && rule.From < portfolioPeriods[h] {
				basis := rule.Product.Meter.priorBasis
				v.Allocation += basis
				v.Other += x.Cost - basis
			} else {
				v.Allocation += x.Cost
			}
		}
	} else {
		x.Departed = true
		v.Departures++
		v.Allocation -= x.PriorCost
	}
	if detail {
		v.Accounts = append(v.Accounts, x)
	}
}
