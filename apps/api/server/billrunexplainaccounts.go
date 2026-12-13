package server

import (
	"sort"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
	"github.com/myblueton-sw/hybrid_billing/modules/relationships"
)

const (
	explainNoLink        = "no_link"
	explainLinkPending   = "link_pending"
	explainNoData        = "no_data"
	explainDataUnusable  = "data_not_usable"
	explainNotLinked     = "not_linked"
	explainNoPricing     = "no_pricing_policy"
	explainNotCalculated = "not_calculated"
	explainChangedCalc   = "changed_after_calculation"
	explainUnknown       = "unknown"
	explainOtherCustomer = "bound_to_other_customer"

	explainDataReceived = "received"
	explainDataNone     = "not_received"
	explainDataUnknown  = "unknown"

	explainFromBinding     = "charge_binding"
	explainFromPending     = "charge_binding_proposal"
	explainFromAttribution = "payer_attribution"
	explainFromStale       = "stale_candidate"
)

type explainViewer struct {
	workspace string
	answer    gate.Answer
}

type explainAction struct {
	Command string `json:"command"`
	Target  string `json:"target,omitzero"`
}

type explainAccount struct {
	Provider string         `json:"provider"`
	Account  string         `json:"account"`
	Source   string         `json:"source"`
	Binding  string         `json:"binding,omitzero"`
	Reason   string         `json:"reason"`
	Data     string         `json:"data"`
	Action   *explainAction `json:"action"`
}

type explainActionRule struct {
	command string
	right   gate.Action
	kind    string
}

var explainActions = map[string]explainActionRule{
	explainNoLink:        {"charge_binding.propose", gate.ProposePricingPolicy, pricingauthority.ResourceKind},
	explainLinkPending:   {"charge_binding.approve", gate.ApprovePricingPolicy, pricingauthority.ResourceKind},
	explainNoData:        {normalizeCommand + normalizationRunKind, gate.RunNormalization, gate.InstallationKind},
	explainDataUnusable:  {normalizeCommand + replaceProposeKind, gate.ReplaceNormalizedRuns, gate.InstallationKind},
	explainNotLinked:     {"charge_link.record", gate.UsePricingPolicy, pricingauthority.ResourceKind},
	explainNoPricing:     {"pricing_policy.propose", gate.ProposePricingPolicy, pricingauthority.ResourceKind},
	explainNotCalculated: {"pricing_policy.capture", gate.UsePricingPolicy, pricingauthority.ResourceKind},
	explainChangedCalc:   {"pricing_policy.capture", gate.UsePricingPolicy, pricingauthority.ResourceKind},
}

type explainPeriod struct{ from, to time.Time }

func (p explainPeriod) overlaps(from, to time.Time) bool {
	return from.Before(p.to) && p.from.Before(to)
}

func explainBindingEnd(record pricingpolicy.Record) time.Time {
	if !record.Until.IsZero() {
		return record.Until
	}
	return record.Proposal.Spec.To
}

func explainInForce(record pricingpolicy.Record) bool {
	return record.State == pricingpolicy.Approved || record.State == pricingpolicy.Superseded
}

func explainAccountKey(provider, account string) [2]string { return [2]string{provider, account} }

type explainAccountScan struct {
	s        *Server
	viewer   explainViewer
	period   explainPeriod
	label    string
	contract string
	profile  string
	records  []pricingpolicy.Record
	links    []pricingpolicy.BindingLink
	runs     map[normalize.CountKey]normalize.Standing
	runsRead bool
	runsOK   bool
}

func (a *explainAccountScan) standings() (map[normalize.CountKey]normalize.Standing, bool) {
	if a.runsRead {
		return a.runs, a.runsOK
	}
	a.runsRead = true
	normal := a.s.chargeProducer.normal
	if normal == nil {
		return nil, false
	}
	live, _, err := normal.RunIDs(a.viewer.workspace)
	if err != nil || len(live) > explainRunMax {
		return nil, false
	}
	a.runs = map[normalize.CountKey]normalize.Standing{}
	for _, id := range live {
		view, err := normal.Run(a.viewer.workspace, id)
		if err != nil {
			return nil, false
		}
		standing, err := normal.Standing(a.viewer.workspace, id)
		if err != nil {
			return nil, false
		}
		spec := view.Spec
		key := normalize.CountKey{Provider: spec.Mapping.Provider, Scope: spec.Input.Scope, Period: spec.Input.Period, Target: spec.Mapping.Target}
		if a.runs[key] != normalize.Counted {
			a.runs[key] = standing
		}
	}
	a.runsOK = true
	return a.runs, true
}

func (a *explainAccountScan) action(reason, target, author string) (*explainAction, error) {
	rule, ok := explainActions[reason]
	if !ok || reason == explainLinkPending && author == a.viewer.answer.User() {
		return nil, nil
	}
	decision := a.s.gate.Decide(a.viewer.answer, ConsoleClient, gate.Request{Action: rule.right, Kind: rule.kind, Resource: gate.Resource{WorkspaceID: a.viewer.workspace}})
	if decision.Code == gate.AuthorityUnavailable {
		return nil, errExplainAuthority
	}
	if !decision.Allowed {
		return nil, nil
	}
	return &explainAction{Command: rule.command, Target: target}, nil
}

func (a *explainAccountScan) owned(record pricingpolicy.Record) bool {
	scope := record.Proposal.Spec.Scope
	return scope.Workspace == a.viewer.workspace && scope.Contract == a.contract && scope.BillingProfile == a.profile
}

func (a *explainAccountScan) priced() bool {
	for _, record := range a.records {
		p := record.Proposal
		if (p.Kind == "" || p.Kind == pricingpolicy.KindPolicy) && explainInForce(record) && a.owned(record) && !p.Spec.From.After(a.period.from) && !explainBindingEnd(record).Before(a.period.to) {
			return true
		}
	}
	return false
}

func (a *explainAccountScan) linked(account string) bool {
	for _, link := range a.links {
		if link.Scope.Workspace == a.viewer.workspace && link.Scope.Contract == a.contract && link.Scope.BillingProfile == a.profile && link.Account == account && a.period.overlaps(link.From, link.To) {
			return true
		}
	}
	return false
}

func (a *explainAccountScan) bound(record pricingpolicy.Record, account string, stale bool) (string, string) {
	m := record.Proposal.Binding
	if stale {
		return explainChangedCalc, explainDataReceived
	}
	if a.linked(account) {
		if !a.priced() {
			return explainNoPricing, explainDataReceived
		}
		return explainNotCalculated, explainDataReceived
	}
	p := a.s.chargeProducer
	target := p.targetFor(m.SourceVersion).ID
	if target == "" {
		return explainUnknown, explainDataUnknown
	}
	runs, ok := a.standings()
	if !ok {
		return explainUnknown, explainDataUnknown
	}
	standing, found := runs[normalize.CountKey{Provider: m.Provider, Scope: account, Period: a.label, Target: target}]
	switch {
	case !found:
		return explainNoData, explainDataNone
	case standing != normalize.Counted:
		return explainDataUnusable, explainDataReceived
	}
	return explainNotLinked, explainDataReceived
}

type explainEntry struct {
	account explainAccount
	author  string
}

func (a *explainAccountScan) bindingEntries(staled map[[2]string]bool, named map[string]bool) []explainEntry {
	records := append([]pricingpolicy.Record(nil), a.records...)
	sort.Slice(records, func(x, y int) bool {
		if (records[x].State == pricingpolicy.Approved) != (records[y].State == pricingpolicy.Approved) {
			return records[x].State == pricingpolicy.Approved
		}
		return records[x].Proposal.ID < records[y].Proposal.ID
	})
	out := []explainEntry{}
	for _, pass := range []bool{true, false} {
		for _, record := range records {
			pr := record.Proposal
			if pr.Kind != pricingpolicy.KindBinding || pr.Binding == nil || !a.owned(record) || explainInForce(record) != pass {
				continue
			}
			if pass && !a.period.overlaps(pr.Spec.From, explainBindingEnd(record)) || !pass && (record.State != pricingpolicy.Pending || !a.period.overlaps(pr.Spec.From, pr.Spec.To)) {
				continue
			}
			for _, account := range pr.Binding.Accounts {
				named[account] = true
				entry := explainAccount{Provider: pr.Binding.Provider, Account: account, Source: explainFromPending, Binding: pr.ID, Reason: explainLinkPending, Data: explainDataUnknown}
				if pass {
					entry.Source = explainFromBinding
					entry.Reason, entry.Data = a.bound(record, account, staled[explainAccountKey(pr.Binding.Provider, account)])
				}
				out = append(out, explainEntry{account: entry, author: pr.Proposer})
			}
		}
	}
	return out
}

func (a *explainAccountScan) attributionEntries(attributed []string, customer string, named map[string]bool) []explainAccount {
	same, other := map[string]bool{}, map[string]bool{}
	for _, record := range a.records {
		pr := record.Proposal
		if pr.Kind != pricingpolicy.KindBinding || pr.Binding == nil || !explainInForce(record) || pr.Spec.Scope.Workspace != a.viewer.workspace || !a.period.overlaps(pr.Spec.From, explainBindingEnd(record)) {
			continue
		}
		for _, account := range pr.Binding.Accounts {
			if pr.Spec.Scope.Customer == customer {
				same[account] = true
			} else {
				other[account] = true
			}
		}
	}
	out := []explainAccount{}
	for _, member := range attributed {
		if named[member] || same[member] {
			continue
		}
		reason := explainNoLink
		if other[member] {
			reason = explainOtherCustomer
		}
		out = append(out, explainAccount{Account: member, Source: explainFromAttribution, Reason: reason, Data: explainDataUnknown})
	}
	return out
}

func (s *Server) explainAttributed(workspace, customer string, period explainPeriod) ([]string, error) {
	if s.rels == nil || customer == "" {
		return nil, nil
	}
	active, err := s.rels.Active(workspace)
	if err != nil || active == 0 {
		return nil, err
	}
	seen := map[string]bool{}
	for day := period.from; day.Before(period.to); day = day.AddDate(0, 0, 1) {
		d, err := relationships.NewDay(day.Year(), int(day.Month()), day.Day())
		if err != nil {
			return nil, err
		}
		members, err := s.rels.MembersOn(workspace, active, relationships.Payer, customer, d)
		if err != nil {
			return nil, err
		}
		for _, member := range members {
			seen[member] = true
		}
	}
	out := []string{}
	for member := range seen {
		out = append(out, member)
	}
	sort.Strings(out)
	return out, nil
}

func (s *Server) explainNotCharged(viewer explainViewer, row billRunRowRead, label string, current, stale []closingCandidateRef) ([]explainAccount, bool, error) {
	out := []explainAccount{}
	p := s.chargeProducer
	if p == nil || row.Profile == "" {
		return out, false, nil
	}
	if !s.pricingUsable() {
		return nil, false, errExplainUnavailable
	}
	from, err := time.Parse("2006-01", label)
	if err != nil {
		return nil, false, errExplainInvalid
	}
	scan := &explainAccountScan{s: s, viewer: viewer, period: explainPeriod{from: from.UTC(), to: from.UTC().AddDate(0, 1, 0)}, label: label, contract: row.Contract, profile: row.Profile}
	if scan.records, err = p.pricingPolicies.Records(viewer.workspace); err != nil {
		return nil, false, err
	}
	if scan.links, err = p.pricingPolicies.Links(viewer.workspace); err != nil {
		return nil, false, err
	}
	charged, staled := map[[2]string]bool{}, map[[2]string]bool{}
	for _, ref := range current {
		b := ref.view.Envelope.Input.Normalized.Binding
		charged[explainAccountKey(b.Provider, b.Scope)] = true
	}
	for _, ref := range stale {
		b := ref.view.Envelope.Input.Normalized.Binding
		staled[explainAccountKey(b.Provider, b.Scope)] = true
	}
	listed, named := map[[2]string]bool{}, map[string]bool{}
	add := func(entry explainAccount, author string) error {
		key := explainAccountKey(entry.Provider, entry.Account)
		if listed[key] || charged[key] {
			return nil
		}
		listed[key] = true
		target := ""
		if entry.Reason == explainLinkPending || entry.Reason == explainNotLinked {
			target = entry.Binding
		}
		action, err := scan.action(entry.Reason, target, author)
		if err != nil {
			return err
		}
		entry.Action = action
		out = append(out, entry)
		return nil
	}
	for _, entry := range scan.bindingEntries(staled, named) {
		if err := add(entry.account, entry.author); err != nil {
			return nil, false, err
		}
	}
	for _, ref := range stale {
		b := ref.view.Envelope.Input.Normalized.Binding
		named[b.Scope] = true
		if err := add(explainAccount{Provider: b.Provider, Account: b.Scope, Source: explainFromStale, Reason: explainChangedCalc, Data: explainDataReceived}, ""); err != nil {
			return nil, false, err
		}
	}
	for _, ref := range current {
		named[ref.view.Envelope.Input.Normalized.Binding.Scope] = true
	}
	attributed, err := s.explainAttributed(viewer.workspace, row.Customer, scan.period)
	if err != nil {
		return nil, false, errExplainUnavailable
	}
	for _, entry := range scan.attributionEntries(attributed, row.Customer, named) {
		if err := add(entry, ""); err != nil {
			return nil, false, err
		}
	}
	trimmed := len(out) > explainAccountMax
	return out[:min(len(out), explainAccountMax)], trimmed, nil
}
