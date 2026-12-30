package server

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/apps/api/demoload"
)

type scheduledInput struct {
	dimensions                                                                          []focusDimension
	Provider, Account, Month, Digest, ServiceName, ServiceCategory, SkuId, ConsumedUnit string
	Tags                                                                                map[string]string
	Quantity, Cents                                                                     int64
}

func (s *Server) sampleInputs() ([]scheduledInput, error) {
	return s.readSampleInputs(scheduleRead)
}

func (s *Server) readSampleInputs(operation scheduleOperation) ([]scheduledInput, error) {
	ctx, cancel := scheduleDeadline(context.Background(), operation)
	defer cancel()
	data, err := s.scheduleCommand(ctx, scheduleAction{Action: "portfolio"})
	var result struct {
		Entries []struct {
			scheduledInput
			Dimensions []focusDimension
		}
	}
	if err != nil || strictDecode(data, &result) != nil {
		return nil, errSimulation
	}
	entries := make([]scheduledInput, 0, len(result.Entries))
	for _, r := range result.Entries {
		v := r.scheduledInput
		v.dimensions = r.Dimensions
		if !v.validDimensions() {
			return nil, errSimulation
		}
		entries = append(entries, v)
	}
	return entries, nil
}

func scheduledExport(input []scheduledInput) (sampleExport, error) {
	out := sampleExport{Tenant: SampleWorkspace + "/" + ledgerNames[0]}
	profiles := demoload.FocusProfiles()
	if len(input) != len(profiles)*2*len(portfolioPeriods) {
		return out, errSimulation
	}
	by := map[string]scheduledInput{}
	for _, v := range input {
		key := v.Account + "/" + v.Month
		if _, ok := by[key]; ok || len(v.dimensions) > 0 && !v.validDimensions() || !slices.Contains(portfolioPeriods, v.Month) || len(v.Digest) != 64 || strings.Trim(v.Digest, "0123456789abcdef") != "" || v.Quantity < 0 || v.Quantity > 1e12 || v.Cents < 0 || v.Cents > 1e12 {
			return out, errSimulation
		}
		by[key] = v
	}
	out.Origin = cycleDigest(by)
	var basis []portfolioBasis
	versions := map[string]string{}
	for _, p := range profiles {
		versions[p.ID] = p.Version
		if eligibleCycle(p.ID) {
			basis = append(basis, portfolioBasis{ID: p.ID, Name: p.Name})
		}
		for n := 1; n <= 2; n++ {
			account := fmt.Sprintf("%s-%02d", p.ID, n)
			extra := supplementalReceipt{Provider: p.ID, Name: p.Name, Version: p.Version, Account: account}
			for h, month := range portfolioPeriods {
				v, ok := by["demo-"+account+"/"+month]
				if !ok || v.Provider != p.ID || v.ConsumedUnit == "" || v.ServiceName == "" {
					return out, errSimulation
				}
				switch p.ID {
				case "coreweave":
					if v.Cents != 0 || v.Quantity <= 0 || h > 0 && extra.Unit != v.ConsumedUnit {
						return out, errSimulation
					}
					extra.Unit = v.ConsumedUnit
					extra.Periods[h].Usage = int(v.Quantity)
				case "databricks":
					if v.Cents <= 0 {
						return out, errSimulation
					}
					extra.Periods[h].Estimate = int(v.Cents)
				}
			}
			if !eligibleCycle(p.ID) {
				out.Supplemental = append(out.Supplemental, extra)
			}
		}
	}
	counts := map[string]int{}
	for _, u := range portfolioUnits("msp", "all") {
		position := 0
		capture := &portfolioAnalysis{collect: func(b portfolioBasis, j int, _ string, _ string, _ func(int) int) {
			n := customerNumber(u.ID)
			src := fmt.Sprintf("%s-%02d", b.ID, 1+counts[b.ID]%2)
			counts[b.ID]++

			out.Sources = append(out.Sources, sampleReceipt{Profile: "msp", Provider: b.ID, Name: b.Name, Version: versions[b.ID], Owner: u.ID, Workload: b.ID, Account: u.ID + "-" + b.ID, Parent: src, Service: businessServices[(n*23+j*7)%len(businessServices)], Contract: fmt.Sprintf("%s-%02d", u.ID, 1+position%(1+n%3))})
			position++
		}}
		portfolioRows("msp", 3, u, portfolioMapping{}, basis, capture)
	}
	if e := meteredExport(&out, by); e != nil {
		return out, e
	}
	out.scheduled = input
	return out, nil
}

func (m *focusSimulation) collectLedger(i int) (sampleExport, error) {
	if i != 0 || m.inputs == nil {
		return collectPortfolio(i)
	}
	load := m.inputs
	if m.background && m.pollInputs != nil {
		load = m.pollInputs
	}
	rows, err := load()
	if err != nil {
		return sampleExport{}, err
	}
	if m.background && len(rows) < len(demoload.FocusProfiles())*2*len(portfolioPeriods) {
		return sampleExport{}, errLedgerPending
	}
	return scheduledExport(rows)
}

func (l *sampleLedger) validInput() bool {
	if l.inputs == nil {
		return l.export.Origin == ""
	}
	rows, err := l.inputs()
	if err != nil {
		return false
	}
	fresh, err := scheduledExport(rows)
	return err == nil && cycleDigest(fresh) == l.state.Source && dimensionVersion(rows) == dimensionVersion(l.export.scheduled)
}
