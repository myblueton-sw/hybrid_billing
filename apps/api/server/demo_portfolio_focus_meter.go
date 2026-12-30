package server

import "slices"

type focusDimension struct {
	SubAccount, Resource string
	Tags                 map[string]string
	Quantity             int64
	Rows                 int
}

type focusReading struct {
	Provider, Account, Month, Metric, Receipt string
	focusDimension
}

type focusSelector struct {
	Account, SubAccount, Tag, Value, Resource string
}

type focusProof struct {
	Selector focusSelector
	Receipt  string
	Rows     int
}

func (f focusSelector) matches(r focusReading) bool {
	return f.Account == r.Account && (f.SubAccount == "" || f.SubAccount == r.SubAccount) &&
		(f.Resource == "" || f.Resource == r.Resource) && (f.Tag == "" || r.Tags[f.Tag] == f.Value)
}

func (v scheduledInput) validDimensions() bool {
	var total int64
	rows := 0
	seen := map[string]bool{}
	for _, g := range v.dimensions {
		key := cycleDigest([]any{g.SubAccount, g.Resource, g.Tags})
		if seen[key] || g.Quantity < 0 || g.Quantity > 1e12-total || g.Rows < 1 || g.Rows > 62-rows {
			return false
		}
		seen[key] = true
		total += g.Quantity
		rows += g.Rows
	}
	return rows > 0 && total == v.Quantity
}

func dimensionVersion(inputs []scheduledInput) string {
	versions := map[string]string{}
	for _, v := range inputs {
		if len(v.dimensions) > 0 {
			versions[v.Account+"/"+v.Month] = cycleDigest(v.dimensions)
		}
	}
	return cycleDigest(versions)
}

func (l *sampleLedger) focusReadings() []focusReading {
	if l.original == nil || l.state.Tenant != SampleWorkspace+"/"+ledgerNames[0] || l.original.state.Tenant != l.state.Tenant {
		return nil
	}
	var result []focusReading
	for _, v := range l.original.export.scheduled {
		for _, g := range v.dimensions {
			result = append(result, focusReading{v.Provider, v.Account, v.Month, v.ConsumedUnit, v.Digest, g})
		}
	}
	return result
}

func (d unitDirectory) collectFocus(l *sampleLedger) bool {
	if d.Profile != "group" {
		return !slices.ContainsFunc(d.Entries, func(x managedEntry) bool { return x.Meter != nil && x.Meter.Focus != nil })
	}
	sources := l.focusReadings()
	used := make([]bool, len(sources))
	for _, x := range d.Entries {
		r := x.Meter
		if r == nil || r.Focus == nil {
			continue
		}
		f := *r.Focus
		org, svc := d.get(r.Unit), d.get(r.ServiceID)
		if x.Kind != "meter" || org.Kind != "org" || svc.Kind != "service" || f.Account == "" || (f.Tag == "") != (f.Value == "") {
			return false
		}
		r.Values = map[string]*int64{}
		r.proofs = map[string]*focusProof{}
		for i, g := range sources {
			if g.Month < org.From || g.Month > org.Through || !f.matches(g) {
				continue
			}
			if g.Metric != svc.Metric || used[i] {
				return false
			}
			used[i] = true
			if r.Values[g.Month] == nil {
				r.Values[g.Month] = new(int64)
				r.proofs[g.Month] = &focusProof{Selector: f, Receipt: g.Receipt}
			}
			*r.Values[g.Month] += g.Quantity
			r.proofs[g.Month].Rows += g.Rows
		}
		if len(r.Values) == 0 {
			return false
		}
	}
	return true
}
