package server

import (
	"slices"
	"strings"
	"unicode"
)

type organizationMeter struct {
	Focus                      *focusSelector `json:",omitempty"`
	proofs                     map[string]*focusProof
	ServiceID, ProductID, Unit string
	Values                     map[string]*int64
}

type usageRatio struct {
	Focus                    *focusProof `json:",omitempty"`
	priorBasis               int64
	ReadingID, Metric, Basis string
	Quantity, Total          int64
}

type monthReading struct {
	Focus                              *focusProof `json:",omitempty"`
	ID, ProductID, Product, Unit, Path string
	Quantity                           int64
}

func (d unitDirectory) reading(service, product, unit string) managedEntry {
	for _, x := range d.Entries {
		r := x.Meter
		if x.Kind == "meter" && r != nil && r.ServiceID == service && r.ProductID == product && r.Unit == unit {
			return x
		}
	}
	return managedEntry{}
}

func (d unitDirectory) validCatalog(x managedEntry, seen map[string]bool) bool {
	if d.Profile != "group" || x.Split != nil || x.Division+x.Target+x.Group+x.From+x.Through != "" || x.Percent != 0 || len(x.Accounts) > 0 || strings.ContainsAny(x.Name, "|·") {
		return false
	}
	switch x.Kind {
	case "product":
		return x.Meter == nil && len([]rune(x.Name)) <= 23
	case "service":
		return x.Meter == nil && len([]rune(x.Name)) <= 22 && x.Metric != "" && len([]rune(x.Metric)) <= 24 && strings.TrimSpace(x.Metric) == x.Metric && strings.IndexFunc(x.Metric, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) < 0
	case "meter":
		r := x.Meter
		if r == nil || len(r.Values) == 0 || d.get(r.ServiceID).Kind != "service" || d.get(r.ProductID).Kind != "product" {
			return false
		}
		org := d.get(r.Unit)
		if org.Kind != "org" {
			return false
		}
		key := r.ServiceID + "/" + r.ProductID + "/" + r.Unit
		if seen[key] || x.Name != key {
			return false
		}
		seen[key] = true
		for month, n := range r.Values {
			if !slices.Contains(portfolioPeriods, month) || month < org.From || month > org.Through || n == nil || *n < 0 || *n > 1_000_000_000_000 {
				return false
			}
		}
		return true
	}
	return false
}

func (d unitDirectory) monthShares(s *serviceSplit, month string) ([]orgShare, []int64, []*usageRatio, error) {
	items := slices.Clone(s.Consumers)
	slices.SortFunc(items, func(a, b orgShare) int { return strings.Compare(a.Unit, b.Unit) })
	if !s.Metered {
		weights := make([]int64, len(items))
		for i, c := range items {
			weights[i] = int64(c.Weight)
		}
		return items, weights, make([]*usageRatio, len(items)), nil
	}
	var readings []monthReading
	var total int64
	for _, c := range items {
		row := d.reading(s.ServiceID, c.Product, c.Unit)
		if row.Meter == nil || row.Meter.Values[month] == nil {
			return nil, nil, nil, errSimulation
		}
		n := *row.Meter.Values[month]
		if n < 0 || n > 1_000_000_000_000 {
			return nil, nil, nil, errSimulation
		}
		total += n
		readings = append(readings, monthReading{row.Meter.proofs[month], row.ID, c.Product, d.get(c.Product).Name, c.Unit, d.ownerPath(c.Unit), n})
	}
	if total == 0 {
		return nil, nil, nil, errSimulation
	}
	basis := cycleDigest(readings)
	var active []orgShare
	var weights []int64
	var ratios []*usageRatio
	for i, r := range readings {
		if r.Quantity == 0 {
			continue
		}
		active = append(active, items[i])
		weights = append(weights, r.Quantity)
		ratios = append(ratios, &usageRatio{r.Focus, 0, r.ID, d.get(s.ServiceID).Metric, basis, r.Quantity, total})
	}
	return active, weights, ratios, nil
}
