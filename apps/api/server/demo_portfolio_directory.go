package server

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"unicode"
)

type managedEntry struct {
	Metric                                                 string             `json:",omitempty"`
	Meter                                                  *organizationMeter `json:",omitempty"`
	Split                                                  *serviceSplit      `json:",omitempty"`
	ID, Kind, Name, Division, Target, Group, From, Through string
	Accounts                                               []string
	Percent                                                int
}

type unitDirectory struct {
	Tenant, Profile string
	Revision        int
	Entries         []managedEntry
}

type directoryOptions struct {
	Focus    []focusReading `json:",omitempty"`
	Inputs   []serviceInput `json:",omitempty"`
	Revision int
	Entries  []managedEntry
	Accounts []sampleChoice
	Locked   []string
}

type appliedPolicy struct {
	Product                        *productBasis `json:",omitempty"`
	ID, Name, Group, From, Through string
	Percent                        int
}

func (d unitDirectory) units(role string) []portfolioUnit {
	units := portfolioUnits(d.Profile, role)
	if role == "all" {
		for _, x := range d.Entries {
			if x.Kind == "org" || x.Kind == "unit" {
				units = append(units, portfolioUnit{x.ID, x.Name, x.Division})
			}
		}
	}
	return units
}

func (d unitDirectory) get(id string) managedEntry {
	for _, x := range d.Entries {
		if x.ID == id {
			return x
		}
	}
	return managedEntry{}
}

func (l *sampleLedger) directory(profile string) (unitDirectory, error) {
	d := unitDirectory{Tenant: l.state.Tenant, Profile: profile, Revision: 1}
	if !internalProfile(profile) {
		return d, nil
	}
	var saved unitDirectory
	err := readPortfolioLedger(l.file+"."+profile+".directory", &saved)
	if errors.Is(err, os.ErrNotExist) && l.legacy != "" {
		err = readPortfolioLedger(l.legacy+"."+profile+".directory", &saved)
	}
	if errors.Is(err, os.ErrNotExist) {
		return d, nil
	}
	if err != nil || saved.Profile != profile || saved.Tenant != d.Tenant || saved.Revision < 2 || !saved.valid(l) {
		return d, errSimulation
	}
	return saved, nil
}

func (d unitDirectory) options(l *sampleLedger, m portfolioMapping) (*directoryOptions, error) {
	o := &directoryOptions{Revision: d.Revision, Entries: d.Entries}
	if d.Profile == "group" {
		o.Focus = l.focusReadings()
	}
	for _, s := range l.export.Sources {
		if s.Profile == d.Profile {
			if d.Profile == "group" && l.original != nil && len(s.Facts[0]) > 0 {
				o.Inputs = append(o.Inputs, serviceInput{s.Account, s.Parent, s.Owner, s.Name, s.Facts[0][0].ServiceName, s.Cost})
			}
			o.Accounts = append(o.Accounts, sampleChoice{Provider: s.Provider, Name: s.Name, Account: s.Account, Service: s.Service, Owner: s.Owner})
		}
	}
	for _, month := range portfolioPeriods[:len(portfolioPeriods)-1] {
		rec, _, e := l.basisFor(d, month, m)
		if e != nil {
			return nil, e
		}
		if rec.Submitter != "" {
			o.Locked = append(o.Locked, month)
		}
	}
	return o, nil
}

func (d unitDirectory) valid(l *sampleLedger) bool {
	if len(d.Entries) > 128 || d.Tenant != l.export.Tenant || !d.collectFocus(l) {
		return false
	}
	meters := map[string]bool{}
	ids, names, units, accounts := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, x := range portfolioUnits(d.Profile, "all") {
		names["unit/"+strings.ToLower(x.Name)] = true
		units[x.ID] = true
	}
	for _, s := range l.export.Sources {
		if s.Profile == d.Profile {
			accounts[s.Account] = true
		}
	}
	for _, x := range d.Entries {
		key := x.Kind + "/" + strings.ToLower(x.Name)
		if x.Kind == "org" {
			key = x.Division + "/" + key
		}
		if x.Kind == "split" {
			key = "split/" + x.ID
		}
		if x.ID == "" || ids[x.ID] || names[key] || x.Name == "" || strings.TrimSpace(x.Name) != x.Name || len([]rune(x.Name)) > 64 || strings.IndexFunc(x.Name, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0 {
			return false
		}
		names[key] = true
		ids[x.ID] = true
		if x.Kind != "service" && x.Metric != "" || x.Kind != "meter" && x.Meter != nil {
			return false
		}
		if x.Kind == "product" || x.Kind == "service" || x.Kind == "meter" {
			if !d.validCatalog(x, meters) {
				return false
			}
			continue
		}
		if x.Kind == "org" || x.Kind == "split" {
			continue
		}
		if x.Split != nil {
			return false
		}
		if x.Kind != "unit" && x.Division != "" || x.Kind != "group" && len(x.Accounts) > 0 || x.Kind != "policy" && (x.Percent != 0 || x.Target+x.Group+x.From+x.Through != "") {
			return false
		}
		switch x.Kind {
		case "unit":
			if d.Profile == "group" && x.Division != "Mirae Group" || d.Profile == "single_enterprise" && !slices.Contains(portfolioDivisions, x.Division) {
				return false
			}
			units[x.ID] = true
		case "group":
			if len(x.Accounts) == 0 || len(x.Accounts) > 288 {
				return false
			}
			seen := map[string]bool{}
			for _, id := range x.Accounts {
				if !accounts[id] || seen[id] {
					return false
				}
				seen[id] = true
			}
		case "policy":
			if x.Percent < 1 || x.Percent > 100 || !slices.Contains(portfolioPeriods, x.From) || !slices.Contains(portfolioPeriods, x.Through) || x.From > x.Through {
				return false
			}
		default:
			return false
		}
	}
	used := map[string]bool{}
	for _, x := range d.Entries {
		if x.Kind == "org" || x.Kind == "split" {
			if !d.validOrg(l, x, used) {
				return false
			}
			continue
		}
		if x.Kind != "policy" {
			continue
		}
		if !units[x.Target] {
			return false
		}
		keys := []string{"unit/" + x.Target}
		if x.Group != "" {
			g := d.get(x.Group)
			if g.Kind != "group" {
				return false
			}
			keys = g.Accounts
		}
		for _, month := range portfolioPeriods {
			if month < x.From || month > x.Through {
				continue
			}
			for _, id := range keys {
				k := month + "/" + id
				if used[k] {
					return false
				}
				used[k] = true
			}
		}
	}
	return true
}

func (l *sampleLedger) changeDirectory(profile string, revision int, action string, x managedEntry, m portfolioMapping) error {
	if !internalProfile(profile) || l.state.Tenant != SampleWorkspace+"/"+ledgerNames[0] {
		return errPortfolioDenied
	}
	d, e := l.directory(profile)
	if e != nil {
		return e
	}
	if d.Revision != revision {
		return errSimulationConflict
	}
	if x.Kind == "meter" && x.Meter != nil {
		if x.Meter.Focus != nil && len(x.Meter.Values) > 0 {
			return errSimulation
		}
		x.Name = x.Meter.ServiceID + "/" + x.Meter.ProductID + "/" + x.Meter.Unit
	}
	if action == "save-entry" && x.ID == "" {
		x.ID = fmt.Sprintf("D%04d", d.Revision)
		d.Entries = append(d.Entries, x)
	} else {
		i := slices.IndexFunc(d.Entries, func(item managedEntry) bool { return item.ID == x.ID && item.Kind == x.Kind })
		if i < 0 {
			return errSimulation
		}
		switch action {
		case "retire-entry":
			if x.Kind == "org" || x.Kind == "unit" {
				b, err := l.scopes(profile)
				if err != nil {
					return err
				}
				for _, v := range b.Views {
					if slices.Contains(strings.Split(v.Area, "|"), x.ID) {
						return errSimulationConflict
					}
				}
			}
			d.Entries = slices.Delete(d.Entries, i, i+1)
		case "save-entry":
			if x.Kind == "org" && d.Entries[i].Division != x.Division {
				return errSimulationConflict
			}
			old := d.Entries[i]
			if x.Kind == "service" && old.Metric != x.Metric && slices.ContainsFunc(d.Entries, func(r managedEntry) bool {
				return r.Meter != nil && r.Meter.ServiceID == x.ID || r.Split != nil && r.Split.ServiceID == x.ID
			}) {
				return errSimulationConflict
			}
			if x.Kind == "meter" && old.Name != x.Name {
				return errSimulationConflict
			}
			d.Entries[i] = x
		default:
			return errSimulation
		}
	}
	for i, r := range d.Entries {
		if r.Kind == "split" && r.Split != nil && r.Split.ServiceID != "" {
			d.Entries[i].Name = d.get(r.Split.ServiceID).Name
		}
	}
	d.Revision++
	if !d.valid(l) {
		return errSimulation
	}
	if d.Profile == "group" && l.original != nil {
		if !l.original.validInput() {
			return errSimulationConflict
		}
		if _, err := d.sources(l); err != nil {
			return err
		}
	}
	if _, err := d.options(l, m); err != nil {
		return err
	}
	for _, entry := range d.Entries {
		if entry.Meter != nil && entry.Meter.Focus != nil {
			entry.Meter.Values = nil
		}
	}
	return writePortfolioLedger(l.file+"."+profile+".directory", d)
}

func (d unitDirectory) resolve(s *sampleReceipt, month string, a customerAssignment) (customerAssignment, appliedPolicy) {
	if h := slices.Index(portfolioPeriods, month); h >= 0 {
		if !s.active(h) {
			return customerAssignment{}, appliedPolicy{}
		}
		if rule := s.rules[h]; rule != nil {
			a.Customer = s.recipient
			return a, *rule
		}
	}
	rate := 100
	if d.Profile == "group" {
		rate = 15
	}
	decision := appliedPolicy{Percent: rate}
	for _, r := range d.Entries {
		if r.Kind != "policy" || month < r.From || month > r.Through {
			continue
		}
		group := ""
		if r.Group != "" {
			g := d.get(r.Group)
			if !slices.Contains(g.Accounts, s.Account) {
				continue
			}
			group = g.Name
			a.Customer = r.Target
		} else if r.Target != a.Customer {
			continue
		}
		decision = appliedPolicy{nil, r.ID, r.Name, group, r.From, r.Through, r.Percent}
		if r.Group != "" {
			break
		}
	}
	return a, decision
}

func (r appliedPolicy) share(cents int64) int64 {
	if r.Product != nil {
		return r.Product.Amount
	}
	return cents/100*int64(r.Percent) + (cents%100*int64(r.Percent)+50)/100
}
