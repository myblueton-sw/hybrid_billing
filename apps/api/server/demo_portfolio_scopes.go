package server

import (
	"errors"
	"os"
	"slices"
	"strings"
	"unicode"
)

type portfolioScope struct {
	Name, Area, Provider, Business, Account string
}
type scopeBook struct {
	Tenant, Profile string
	Revision        int
	Views           []portfolioScope
}

func (l *sampleLedger) scopes(profile string) (scopeBook, error) {
	b := scopeBook{Tenant: l.state.Tenant, Profile: profile, Revision: 1}
	if !internalProfile(profile) {
		return b, errPortfolioDenied
	}
	var saved scopeBook
	e := readPortfolioLedger(l.file+"."+profile+".views", &saved)
	if errors.Is(e, os.ErrNotExist) && l.legacy != "" {
		e = readPortfolioLedger(l.legacy+"."+profile+".views", &saved)
	}
	if errors.Is(e, os.ErrNotExist) {
		return b, nil
	}
	if e != nil || saved.Profile != profile || saved.Tenant != b.Tenant || saved.Revision < 2 || len(saved.Views) > 32 {
		return b, errSimulation
	}
	return saved, nil
}
func validScopeItems(raw string, options map[string]bool) bool {
	if raw == "" {
		return true
	}
	keys := strings.Split(raw, "|")
	if len(keys) > 32 {
		return false
	}
	for _, k := range keys {
		if !options[k] {
			return false
		}
	}
	return true
}
func (l *sampleLedger) changeScope(profile string, revision int, view portfolioScope, remove bool) error {
	book, e := l.scopes(profile)
	if e != nil {
		return e
	}
	if revision != book.Revision {
		return errSimulationConflict
	}
	if view.Name == "" || strings.TrimSpace(view.Name) != view.Name || len([]rune(view.Name)) > 48 || strings.IndexFunc(view.Name, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0 {
		return errSimulation
	}
	index := slices.IndexFunc(book.Views, func(x portfolioScope) bool { return strings.EqualFold(x.Name, view.Name) })
	if remove {
		if index < 0 || book.Views[index] != view {
			return errSimulationConflict
		}
		book.Views = slices.Delete(book.Views, index, index+1)
	} else {
		if index >= 0 || len(book.Views) >= 32 || view.Area+view.Provider+view.Business+view.Account == "" {
			return errSimulation
		}
		areas, providers, services, accounts := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
		d, err := l.directory(profile)
		if err != nil {
			return err
		}
		for _, u := range d.units("all") {
			areas[u.ID] = true
			if profile == "single_enterprise" {
				areas[u.Division] = true
			}
		}
		sources, e := d.sources(l)
		if e != nil {
			return e
		}
		for _, s := range sources {
			if s.Profile == profile {
				providers[s.Provider] = true
				services[s.Service] = true
				accounts[s.Account] = true
				if s.Parent != "" {
					accounts[s.Parent] = true
				}
			}
		}
		if !validScopeItems(view.Area, areas) || !validScopeItems(view.Provider, providers) || !validScopeItems(view.Business, services) || !validScopeItems(view.Account, accounts) {
			return errSimulation
		}
		book.Views = append(book.Views, view)
	}
	book.Revision++
	return writePortfolioLedger(l.file+"."+profile+".views", book)
}
