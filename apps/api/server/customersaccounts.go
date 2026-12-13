package server

import (
	"slices"
	"sort"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/relationships"
)

const (
	customerAccountScan = 2000
	customerAccountCap  = 100
	customerRunScan     = 5000

	chargedYes     = "yes"
	chargedNo      = "no"
	chargedUnknown = "unknown"

	dataReceived    = "received"
	dataNotReceived = "not_received"
	dataUnknown     = "unknown"

	reasonCurrentCandidate   = "current_candidate"
	reasonNotAttributed      = "not_attributed_in_period"
	reasonAccountNotRecorded = "candidate_account_not_recorded"
	reasonChangedAfterCalc   = "changed_after_calculation"
	reasonLinksUnavailable   = "charge_links_unavailable"
	reasonLinkedNotCalc      = "linked_not_calculated"
	reasonNoChargeLink       = "no_charge_link"
)

type customerScanRead struct {
	Scanned int  `json:"scanned"`
	Stopped bool `json:"stopped"`
	Budget  int  `json:"budget"`
}

type customerInterval struct {
	via      string
	interval relationships.Interval
}

type customerAccountScanResult struct {
	byCustomer map[string]map[string][]customerInterval
	scanned    int
	stopped    bool
}

type customerAttribution struct {
	Via   string  `json:"via"`
	From  string  `json:"from"`
	Until *string `json:"until"`
}

type customerAccountData struct {
	Period string `json:"period"`
	State  string `json:"state"`
}

type customerAccountRow struct {
	ID          string                `json:"id"`
	Name        string                `json:"name"`
	Provider    *string               `json:"provider"`
	Attribution []customerAttribution `json:"attribution"`
	InPeriod    bool                  `json:"attributed_in_period"`
	Data        []customerAccountData `json:"data,omitempty"`
	Charged     string                `json:"charged"`
	Reason      string                `json:"charged_reason"`
	Candidates  []string              `json:"candidates"`
}

type customerAccounts struct {
	Charged   int  `json:"charged"`
	Total     int  `json:"total"`
	Unknown   int  `json:"unknown"`
	Truncated bool `json:"truncated"`
}

type customerAccountList struct {
	rows      []customerAccountRow
	truncated bool
}

type customerChargeFacts struct {
	current      map[string][]string
	stale        map[string]bool
	provider     map[string]string
	links        map[string]bool
	linksKnown   bool
	unattributed bool
}

func customerMonth(period string) (relationships.Day, relationships.Day, bool) {
	at, err := time.Parse("2006-01", period)
	if err != nil {
		return relationships.Day{}, relationships.Day{}, false
	}
	next := at.AddDate(0, 1, 0)
	from, errFrom := relationships.NewDay(at.Year(), int(at.Month()), 1)
	until, errUntil := relationships.NewDay(next.Year(), int(next.Month()), 1)
	return from, until, errFrom == nil && errUntil == nil
}

func customerOverlaps(i relationships.Interval, from, until relationships.Day) bool {
	end, bounded := i.End()
	return i.Start().Before(until) && (!bounded || from.Before(end))
}

func (s *Server) customerAncestors(workspace string, number uint64, target string, day relationships.Day, isParty map[string]bool, cache map[[2]string][]string) ([]string, error) {
	key := [2]string{target, day.String()}
	if found, ok := cache[key]; ok {
		return found, nil
	}
	chain, err := s.rels.Chain(workspace, number, target, day)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, id := range append([]string{target}, chain...) {
		if isParty[id] && !slices.Contains(out, id) {
			out = append(out, id)
		}
		if parent, _ := s.orgs.LegalEntityOf(workspace, id); parent != "" && isParty[parent] && !slices.Contains(out, parent) {
			out = append(out, parent)
		}
	}
	cache[key] = out
	return out, nil
}

func (s *Server) customerAccountScan(workspace string, isParty map[string]bool) (customerAccountScanResult, error) {
	out := customerAccountScanResult{byCustomer: map[string]map[string][]customerInterval{}}
	number, err := s.rels.Active(workspace)
	if err != nil || number == 0 {
		return out, err
	}
	cache := map[[2]string][]string{}
	page := RelationshipLimits().PageSize
	for cursor := ""; ; {
		limit := min(page, customerAccountScan-out.scanned)
		if limit <= 0 {
			out.stopped = true
			return out, nil
		}
		lines, err := s.rels.Timelines(workspace, number, relationships.Hierarchy, cursor, limit)
		if err != nil {
			return out, err
		}
		for _, line := range lines {
			out.scanned++
			if isParty[line.Member] {
				continue
			}
			for _, entry := range line.Entries {
				ancestors, err := s.customerAncestors(workspace, number, entry.Target, entry.Interval.Start(), isParty, cache)
				if err != nil {
					return out, err
				}
				for _, customer := range ancestors {
					if out.byCustomer[customer] == nil {
						out.byCustomer[customer] = map[string][]customerInterval{}
					}
					out.byCustomer[customer][line.Member] = append(out.byCustomer[customer][line.Member], customerInterval{via: entry.Target, interval: entry.Interval})
				}
			}
		}
		if len(lines) < limit {
			return out, nil
		}
		cursor = lines[len(lines)-1].Member
	}
}

func customerCandidateAccount(v chargeCandidate) string {
	if b := v.Envelope.Input.Binding; b != nil && b.Account != "" {
		return b.Account
	}
	return v.Envelope.Input.Normalized.Binding.Scope
}

func (s *Server) customerChargeFactsOf(workspace, customer, period string, contracts []*contractMeta) (customerChargeFacts, error) {
	out := customerChargeFacts{current: map[string][]string{}, stale: map[string]bool{}, provider: map[string]string{}, links: map[string]bool{}}
	for _, m := range contracts {
		_, current, stale, err := s.billRunTargetCandidates(workspace, m.id, period)
		if err != nil {
			return out, err
		}
		for _, ref := range current {
			account := customerCandidateAccount(ref.view)
			if account == "" {
				out.unattributed = true
				continue
			}
			out.current[account] = append(out.current[account], ref.id)
			if provider := ref.view.Envelope.Input.Normalized.Binding.Provider; provider != "" {
				out.provider[account] = provider
			}
		}
		for _, ref := range stale {
			if account := customerCandidateAccount(ref.view); account != "" {
				out.stale[account] = true
				if provider := ref.view.Envelope.Input.Normalized.Binding.Provider; provider != "" && out.provider[account] == "" {
					out.provider[account] = provider
				}
			}
		}
	}
	monthFrom, err := time.Parse("2006-01", period)
	if err != nil || s.chargeProducer == nil || s.chargeProducer.pricingPolicies == nil || !s.pricingUsable() {
		return out, nil
	}
	monthUntil := monthFrom.AddDate(0, 1, 0)
	links, err := s.chargeProducer.pricingPolicies.Links(workspace)
	if err != nil {
		return out, err
	}
	for _, link := range links {
		if link.Scope.Customer == customer && link.From.Before(monthUntil) && monthFrom.Before(link.To) {
			out.links[link.Account] = true
		}
	}
	out.linksKnown = true
	return out, nil
}

func (f customerChargeFacts) charged(account string, inPeriod bool) (string, string) {
	switch {
	case len(f.current[account]) > 0:
		return chargedYes, reasonCurrentCandidate
	case !inPeriod:
		return chargedNo, reasonNotAttributed
	case f.unattributed:
		return chargedUnknown, reasonAccountNotRecorded
	case f.stale[account]:
		return chargedNo, reasonChangedAfterCalc
	case !f.linksKnown:
		return chargedUnknown, reasonLinksUnavailable
	case f.links[account]:
		return chargedNo, reasonLinkedNotCalc
	}
	return chargedNo, reasonNoChargeLink
}

func (b customerBook) accountsOf(customer, period string, facts customerChargeFacts) customerAccountList {
	from, until, _ := customerMonth(period)
	intervals := b.accounts.byCustomer[customer]
	ids := map[string]bool{}
	for id := range intervals {
		ids[id] = true
	}
	for id := range facts.current {
		ids[id] = true
	}
	for id := range facts.stale {
		ids[id] = true
	}
	for id := range facts.links {
		ids[id] = true
	}
	sorted := []string{}
	for id := range ids {
		sorted = append(sorted, id)
	}
	sort.Strings(sorted)
	out := customerAccountList{rows: []customerAccountRow{}, truncated: b.accounts.stopped}
	if len(sorted) > customerAccountCap {
		sorted, out.truncated = sorted[:customerAccountCap], true
	}
	for _, id := range sorted {
		row := customerAccountRow{ID: id, Attribution: []customerAttribution{}, Candidates: append([]string{}, facts.current[id]...)}
		for _, entry := range intervals[id] {
			attribution := customerAttribution{Via: entry.via, From: entry.interval.Start().ISO()}
			if end, bounded := entry.interval.End(); bounded {
				until := end.ISO()
				attribution.Until = &until
			}
			row.Attribution = append(row.Attribution, attribution)
			row.InPeriod = row.InPeriod || customerOverlaps(entry.interval, from, until)
		}
		if provider := facts.provider[id]; provider != "" {
			row.Provider = &provider
		}
		row.Charged, row.Reason = facts.charged(id, row.InPeriod)
		out.rows = append(out.rows, row)
	}
	return out
}

func (l customerAccountList) summary() customerAccounts {
	out := customerAccounts{Truncated: l.truncated}
	for _, row := range l.rows {
		if !row.InPeriod && row.Charged != chargedYes {
			continue
		}
		out.Total++
		switch row.Charged {
		case chargedYes:
			out.Charged++
		case chargedUnknown:
			out.Unknown++
		}
	}
	return out
}

type customerDataIndex struct {
	states map[[2]string]string
	known  bool
}

func (s *Server) customerDataOf(workspace string) customerDataIndex {
	out := customerDataIndex{states: map[[2]string]string{}}
	normal := s.chargeProducer.normal
	live, _, err := normal.RunIDs(workspace)
	if err != nil || len(live) > customerRunScan {
		return out
	}
	for _, id := range live {
		view, err := normal.Run(workspace, id)
		if err != nil {
			return customerDataIndex{states: map[[2]string]string{}}
		}
		key := [2]string{view.Spec.Input.Scope, view.Spec.Input.Period}
		standing, _ := normal.Standing(workspace, id)
		switch {
		case view.State == normalize.Closed && (standing == normalize.Counted || standing == normalize.Candidate):
			out.states[key] = dataReceived
		case view.State == normalize.Discarded || view.State == normalize.Abandoned || standing == normalize.InputSuperseded:
		case out.states[key] == "":
			out.states[key] = dataUnknown
		}
	}
	out.known = true
	return out
}

func (d customerDataIndex) state(account, period string) string {
	if !d.known {
		return dataUnknown
	}
	if found := d.states[[2]string{account, period}]; found != "" {
		return found
	}
	return dataNotReceived
}
