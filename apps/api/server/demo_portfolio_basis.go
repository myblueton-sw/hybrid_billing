package server

import (
	"fmt"
	"path/filepath"
	"slices"
)

const commonVersion = "scheduled-attribution-v1"

type portfolioBasisTotals struct {
	Accounts int
	Source   *int64 `json:",omitempty"`
}

func (l *sampleLedger) prepareCommon(input []scheduledInput) error {
	by := map[string]scheduledInput{}
	basis, e := portfolioCatalog()
	if e != nil {
		return errSimulation
	}
	versions := map[string]string{}
	for _, r := range l.export.Sources {
		versions[r.Provider] = r.Version
	}
	for _, v := range input {
		if !eligibleCycle(v.Provider) {
			continue
		}
		by[v.Account+"/"+v.Month] = v
		l.sourceCosts[slices.Index(portfolioPeriods, v.Month)] += v.Cents
	}
	out := sampleExport{Tenant: l.export.Tenant, Origin: l.export.Origin, Supplemental: l.export.Supplemental}
	for _, profile := range []string{"single_enterprise", "group", "personal"} {
		groups := map[string][]int{}
		units := portfolioUnits(profile, "all")
		add := func(b portfolioBasis, u portfolioUnit, id, name string) {
			group := groups[b.ID]
			parent := fmt.Sprintf("%s-%02d", b.ID, len(group)%2+1)
			key := u.ID
			if profile == "single_enterprise" {
				key = id
			}
			groups[b.ID] = append(group, len(out.Sources))
			out.Sources = append(out.Sources, sampleReceipt{Profile: profile, Provider: b.ID, Name: b.Name, Account: key + "-" + b.ID, Parent: parent, Owner: u.ID, Workload: id, Service: name, Version: versions[b.ID]})
		}
		for _, u := range units {
			if profile == "personal" {
				continue
			}
			a := &portfolioAnalysis{collect: func(b portfolioBasis, _ int, id, name string, weight func(int) int) {
				if weight(3) > 0 {
					add(b, u, id, name)
				}
			}}
			portfolioRows(profile, 3, u, portfolioMapping{}, basis, a)
		}
		for i, b := range basis {
			if profile == "personal" {
				for j := 0; j < 2; j++ {
					add(b, units[(i+j)%len(units)], b.ID, b.Name)
				}
			}
			indexes := groups[b.ID]
			if len(indexes) < 2 {
				return errSimulation
			}
			for n := 0; n < 2; n++ {
				var targets []*sampleReceipt
				for j := n; j < len(indexes); j += 2 {
					targets = append(targets, &out.Sources[indexes[j]])
				}
				for h, month := range portfolioPeriods {
					v, ok := by["demo-"+targets[0].Parent+"/"+month]
					if !ok || v.Provider != b.ID || distributeSource(targets, v, h, out.Tenant) != nil {
						return errSimulation
					}
				}
			}
		}
	}
	c := &sampleLedger{export: out, state: l.state, orgFile: l.orgFile, file: l.file + "." + commonVersion, checked: l.checked, sourceCosts: l.sourceCosts, original: l}
	c.legacy = filepath.Join(filepath.Dir(l.file), "portfolio-v1-"+ledgerNames[0]+"-state.json")
	c.state.Source = cycleDigest([]string{commonVersion, l.state.Source, cycleDigest(out)})
	c.state.Months = nil
	c.state.Overrides = nil
	l.common = c
	return nil
}

func distributeSource(rows []*sampleReceipt, v scheduledInput, h int, tenant string) error {
	weights := make([]int64, len(rows))
	for i := range rows {
		weights[i] = int64(1 + (i*7+len(rows))%11)
	}
	amounts, e := meterParts(v.Cents, weights)
	if e != nil {
		return e
	}
	quantities, e := meterParts(v.Quantity, weights)
	if e != nil {
		return e
	}
	var cost, usage int64
	for i, r := range rows {
		if amounts[i] <= 0 {
			return errSimulation
		}
		cost += amounts[i]
		usage += quantities[i]
		r.Cost[h] = amounts[i]
		r.Facts[h] = []portfolioFact{{portfolioUsage: portfolioUsage{ServiceProviderName: r.Name, ServiceName: v.ServiceName, SkuId: v.SkuId, ConsumedUnit: v.ConsumedUnit, ConsumedQuantity: quantities[i], BilledCost: amounts[i]}, ServiceCategory: v.ServiceCategory, Tags: v.Tags}}
		r.References[h] = cycleDigest([]any{commonVersion, tenant, v, r.Profile, r.Account, r.Owner, r.Service, r.Facts[h]})
	}
	if cost != v.Cents || usage != v.Quantity {
		return errSimulation
	}
	return nil
}
