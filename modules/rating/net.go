package rating

import (
	"sort"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

func sameUsage(a, b Line) bool {
	return a.Class == b.Class && a.SKU == b.SKU && a.Service == b.Service && a.Group == b.Group && a.Unit == b.Unit && a.Currency == b.Currency && a.Outcome == b.Outcome
}

func (c *Compiled) net(entries []*entry) ([]*entry, []Netted, error) {
	kept := make([]*entry, 0, len(entries))
	into := map[string]*entry{}
	var netted []Netted
	for _, made := range entries {
		usage := made.line.Usage
		if usage == "" {
			kept = append(kept, made)
			continue
		}
		first, found := into[usage]
		if !found {
			into[usage] = made
			kept = append(kept, made)
			continue
		}
		if !sameUsage(first.line, made.line) {
			return nil, nil, ErrInvalid
		}
		var err error
		if first.costed && made.costed {
			if first.cost, err = decimal.Add(c.profile, first.cost, made.cost); err != nil {
				return nil, nil, bound(err)
			}
		} else {
			first.costed = false
		}
		if first.counted && made.counted {
			if first.quantity, err = decimal.Add(c.profile, first.quantity, made.quantity); err != nil {
				return nil, nil, bound(err)
			}
		} else {
			first.counted = false
		}
		netted = append(netted, Netted{Line: made.line.ID, Into: first.line.ID})
		restate(first)
	}
	sort.Slice(netted, func(a, b int) bool { return netted[a].Line < netted[b].Line })
	return kept, netted, nil
}

func restate(made *entry) {
	made.line.Cost, made.line.Quantity = "", ""
	if made.costed {
		made.line.Cost = made.cost.String()
	}
	if made.counted {
		made.line.Quantity = made.quantity.String()
	}
}

func short(group []*entry) int {
	count := 0
	for _, made := range group {
		if made.counted && made.quantity.Sign() < 0 {
			count++
		}
	}
	return count
}
