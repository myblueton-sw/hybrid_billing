package server

import (
	"slices"
	"strings"
	"unicode"
)

type orgShare struct {
	Unit, Product string
	Weight        int
}

type serviceSplit struct {
	ServiceID     string `json:",omitempty"`
	Metered       bool   `json:",omitempty"`
	Source, Owner string
	Consumers     []orgShare
}

type productBasis struct {
	ServiceID                                                  string      `json:",omitempty"`
	ProductID                                                  string      `json:",omitempty"`
	Meter                                                      *usageRatio `json:",omitempty"`
	Account, Parent, Source, Service, Owner, Product, Consumer string
	Weight                                                     int
	SourceCost, Amount                                         int64
}

type serviceInput struct {
	Account, Parent, Affiliate, Provider, Service string
	Cost                                          [4]int64
}

func (d unitDirectory) path(id string) []managedEntry {
	var path []managedEntry
	for range len(d.Entries) + 1 {
		x := d.get(id)
		if x.Kind == "org" {
			path = append(path, x)
			id = x.Division
			continue
		}
		if x.Kind == "unit" {
			return append(path, x)
		}
		for _, u := range portfolioUnits("group", "all") {
			if u.ID == id {
				return append(path, managedEntry{ID: id, Name: u.Name, Kind: "unit"})
			}
		}
		return nil
	}
	return nil
}

func (d unitDirectory) includes(id string, selected func(string) bool) bool {
	if d.Profile != "group" {
		return false
	}
	for _, x := range d.path(id) {
		if selected(x.ID) {
			return true
		}
	}
	return false
}

func (d unitDirectory) ownerPath(id string) string {
	var names []string
	for _, x := range d.path(id) {
		names = append(names, x.Name+" ("+x.ID+")")
	}
	slices.Reverse(names)
	return strings.Join(names, " / ")
}

func validTerm(x managedEntry) bool {
	return slices.Contains(portfolioPeriods, x.From) && slices.Contains(portfolioPeriods, x.Through) && x.From <= x.Through
}

func (d unitDirectory) validOrg(l *sampleLedger, x managedEntry, used map[string]bool) bool {
	if d.Profile != "group" || !validTerm(x) || x.Group != "" || len(x.Accounts) > 0 {
		return false
	}
	within := func(id, root string) bool {
		path := d.path(id)
		if len(path) == 0 || len(path) > 9 || root != "" && path[len(path)-1].ID != root {
			return false
		}
		for _, parent := range path {
			if parent.Kind == "org" && (parent.From > x.From || parent.Through < x.Through) {
				return false
			}
		}
		return true
	}
	if x.Kind == "org" {
		return x.Target == "" && x.Split == nil && x.Percent == 0 && within(x.ID, "")
	}
	s := x.Split
	if s == nil || l.original == nil || x.Division != "" || x.Percent < 1 || x.Percent > 100 || len(s.Consumers) < 1 || len(s.Consumers) > 16 {
		return false
	}
	i := slices.IndexFunc(l.export.Sources, func(r sampleReceipt) bool { return r.Profile == "group" && r.Account == s.Source })
	if i < 0 {
		return false
	}
	src := l.export.Sources[i]
	if len(d.path(x.Target)) != 1 || !within(s.Owner, x.Target) {
		return false
	}
	if s.ServiceID != "" {
		service := d.get(s.ServiceID)
		if service.Kind != "service" || x.Name != service.Name {
			return false
		}
	} else if s.Metered {
		return false
	}
	sum := 0
	targets := map[string]bool{}
	for _, item := range s.Consumers {
		if !within(item.Unit, x.Target) || targets[item.Unit] || s.Metered && item.Weight != 0 || !s.Metered && (item.Weight < 1 || item.Weight > 100) {
			return false
		}
		if s.ServiceID != "" {
			if d.get(item.Product).Kind != "product" {
				return false
			}
		} else if item.Product == "" || strings.TrimSpace(item.Product) != item.Product || len([]rune(item.Product))+len([]rune(x.Name)) > 45 || strings.ContainsAny(item.Product, "|·") || strings.IndexFunc(item.Product, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0 {
			return false
		}
		sum += item.Weight
		targets[item.Unit] = true
	}
	if !s.Metered && sum != 100 || strings.ContainsAny(x.Name, "|·") {
		return false
	}
	for j, m := range portfolioPeriods {
		if m < x.From || m > x.Through {
			continue
		}
		k := m + "/" + src.Account
		if used[k] {
			return false
		}
		used[k] = true
		if _, err := d.productLines(&src, j, x); err != nil {
			return false
		}
	}
	return true
}

func (d unitDirectory) productLines(src *sampleReceipt, h int, x managedEntry) ([]sampleReceipt, error) {
	if len(src.Facts[h]) != 1 || src.Cost[h] <= 0 || src.Facts[h][0].BilledCost != src.Cost[h] || src.References[h] == "" {
		return nil, errSimulation
	}
	items, weights, ratios, err := d.monthShares(x.Split, portfolioPeriods[h])
	if err != nil {
		return nil, err
	}
	costs, err := meterParts(src.Cost[h], weights)
	if err != nil {
		return nil, err
	}
	if x.Split.Metered && h > 0 && portfolioPeriods[h-1] >= x.From {
		prior, err := meterParts(src.Cost[h-1], weights)
		if err != nil {
			return nil, err
		}
		for i, n := range prior {
			ratios[i].priorBasis = n
		}
	}
	quantities, err := meterParts(src.Facts[h][0].ConsumedQuantity, weights)
	if err != nil {
		return nil, err
	}
	rate := appliedPolicy{ID: x.ID, Name: x.Name, From: x.From, Through: x.Through, Percent: x.Percent}
	amounts, err := meterParts(rate.share(src.Cost[h]), costs)
	if err != nil {
		return nil, err
	}
	lines := make([]sampleReceipt, len(items))
	for i, c := range items {
		r := *src
		r.Account = src.Account + "." + x.ID + "." + c.Unit
		product, productID := c.Product, ""
		if x.Split.ServiceID != "" {
			product, productID = d.get(c.Product).Name, c.Product
		}
		r.Service = product + " · " + x.Name
		r.Cost = [4]int64{}
		r.Facts = [4][]portfolioFact{}
		r.References = [4]string{}
		r.Cost[h] = costs[i]
		f := src.Facts[h][0]
		f.BilledCost = costs[i]
		f.ConsumedQuantity = quantities[i]
		r.Facts[h] = []portfolioFact{f}
		r.References[h] = src.References[h]
		rule := rate
		rule.Product = &productBasis{Account: src.Account, Parent: src.Parent, Source: d.ownerPath(src.Owner), Service: x.Name, Owner: d.ownerPath(x.Split.Owner), Product: product, ServiceID: x.Split.ServiceID, ProductID: productID, Meter: ratios[i], Consumer: d.ownerPath(c.Unit), Weight: c.Weight, SourceCost: src.Cost[h], Amount: amounts[i]}
		r.recipient = c.Unit
		r.sourceID = src.Account
		r.rules[h] = &rule
		lines[i] = r
	}
	return lines, nil
}

func (d unitDirectory) sources(l *sampleLedger) ([]sampleReceipt, error) {
	if d.Profile != "group" || !slices.ContainsFunc(d.Entries, func(x managedEntry) bool { return x.Kind == "split" }) {
		return l.export.Sources, nil
	}
	var result []sampleReceipt
	seen := map[string]bool{}
	for i := range l.export.Sources {
		src := &l.export.Sources[i]
		if src.Profile != "group" {
			continue
		}
		if seen[src.Account] {
			return nil, errSimulation
		}
		seen[src.Account] = true
		original := *src
		indexes := map[string]int{}
		for j, m := range portfolioPeriods {
			for _, x := range d.Entries {
				if x.Kind != "split" || x.Split.Source != src.Account || m < x.From || m > x.Through {
					continue
				}
				lines, err := d.productLines(src, j, x)
				if err != nil {
					return nil, err
				}
				original.hidden[j] = true
				for _, line := range lines {
					pos, ok := indexes[line.Account]
					if !ok {
						indexes[line.Account] = len(result)
						result = append(result, line)
					} else {
						target := &result[pos]
						target.Cost[j], target.Facts[j], target.References[j], target.rules[j] = line.Cost[j], line.Facts[j], line.References[j], line.rules[j]
					}
				}
			}
		}
		result = append(result, original)
	}
	return result, nil
}

func (s *sampleReceipt) active(h int) bool {
	return !s.hidden[h] && (s.recipient == "" || s.rules[h] != nil)
}
