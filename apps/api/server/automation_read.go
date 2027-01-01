package server

import (
	"net/http"
	"sort"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

type invoiceOption struct {
	Contract, Customer, Issuer, Currency, Period, Zone, Cycle, Draft, Digest, State, Operator, Reviewer string
	Day, Hour, Minute                                                                                   int
	Last, Delivery                                                                                      string
	Paused                                                                                              bool
	DemoResult                                                                                          *demoOdooResult `json:",omitempty"`
	Scope                                                                                               *invoiceMapping
}
type invoiceMapping struct {
	Connection                      string
	Company, Customer, Product, Tax int64
}
type settingsPage struct {
	Enabled, Held, Connected                        bool
	Origin, Database, Revision, Check, Result, Next string
	Items                                           []invoiceOption
}

func invoiceSettingsPath() map[string]any {
	return map[string]any{"get": map[string]any{"operationId": "bill_runs.automation_settings", "x-session": true, "x-csrf": true, "x-kind": gate.InstallationKind, "x-admission": []string{string(gate.OperateClosing)}, "x-scope": "Direct closing operator and issue rights for the current workspace, customer, entity, contract and period. No secrets.", "parameters": []any{map[string]any{"name": "after", "in": "query", "schema": map[string]string{"type": "string"}}}, "responses": map[string]any{
		"200": map[string]string{"description": "Approved contract settings, status, current revision and the requesting operator's mapping check. Up to 50 rows, Next is the continuation key."},
		"401": readCodes(readError(commands.Unauthenticated), string(commands.Unauthenticated)),
		"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)),
		"422": readCodes(readError(commands.InvalidRequest), string(commands.InvalidRequest)),
		"503": readCodes(readError(commands.DependencyUnavailable), string(commands.AuthorityUnavailable), string(commands.DependencyUnavailable)),
	}}}
}
func (s *Server) invoiceSettings(w http.ResponseWriter, r *http.Request) {
	req := r.Header.Get("X-Request-Id")
	s.domain.Lock()
	defer s.domain.Unlock()
	found, ok := s.lookup(r)
	if !ok {
		failCode(w, commands.Unauthenticated, req)
		return
	}
	if !sameToken(r.Header.Get(csrfHeader), found.csrf) {
		fail(w, http.StatusForbidden, CodeCSRF, req)
		return
	}
	a, code := s.access(found)
	if code != "" {
		failCode(w, code, req)
		return
	}
	if a.Workspace() != s.bootWorkspace || !s.autoStanding(a.User()) || !s.gate.Decide(a, ConsoleClient, gate.Request{Action: gate.OperateClosing, Kind: gate.InstallationKind, Resource: gate.Resource{WorkspaceID: a.Workspace()}}).Allowed {
		failCode(w, commands.PermissionDenied, req)
		return
	}
	if !closingQueryAllowed(r) {
		failCode(w, commands.InvalidRequest, req)
		return
	}
	page := settingsPage{Items: []invoiceOption{}, Revision: s.Revision(), Enabled: s.automation != nil}
	if !page.Enabled {
		writeJSON(w, http.StatusOK, req, page)
		return
	}
	if !s.closingUsable() || s.financialIssuance == nil || s.demoOdoo == nil && !validAutomationHost(s.cfg) {
		failCode(w, commands.DependencyUnavailable, req)
		return
	}
	page.Held = s.held() || len(s.stranded) > 0
	page.Origin, page.Database, page.Connected = hostERP()
	if c := s.automation.checks[a.User()]; c != nil && s.clock().Before(c.Until) {
		page.Check, page.Result = c.ID, c.State
	}
	if s.demoOdoo != nil {
		if !s.demoOdooAllowed(a.User()) {
			failCode(w, commands.PermissionDenied, req)
			return
		}
		o := s.demoOdooOption()
		s.resumeDemoStatus(o)
		page.Items = append(page.Items, o)
		writeJSON(w, http.StatusOK, req, page)
		return
	}
	after := r.URL.Query().Get("after")
	type item struct{ contract, period string }
	entries := map[string]item{}
	for _, d := range s.financialIssuance.drafts {
		if d.Workspace != a.Workspace() || d.Application == nil {
			continue
		}
		b := d.Application.Source.Basis
		contract := b.Contract.ContractID
		if m, ok := s.automation.policies[contract]; ok && m.Policy.First != b.Period {
			continue
		}
		entries[b.Period+"_"+contract] = item{contract, b.Period}
	}
	keys := make([]string, 0, len(entries))
	for k := range entries {
		if k > after {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	last := ""
	for _, k := range keys {
		i := entries[k]
		m, obs, cycle, ok := s.settingsBase(i.contract, i.period, a.User())
		active, has := s.automation.policies[i.contract]
		if !ok && (!has || !active.Managed || !s.issueAs(active.Policy, i.period, a.User())) {
			continue
		}
		if len(page.Items) == 50 {
			page.Next = last
			break
		}
		state := "new"
		if legacyExists(s.cfg.InvoicePlanDir, i.contract) {
			state = "host"
		}
		if settingsExists(s.cfg.InvoicePlanDir, i.contract) {
			stored, valid := s.readMandate(i.contract)
			if !valid {
				state = "blocked"
			} else if stored.Policy.First == i.period && stored.Policy.Customer == m.Policy.Customer && stored.Policy.Issuer == m.Policy.Issuer && stored.Policy.Configuration == m.Policy.Configuration {
				m = stored
				state = "inactive"
			} else {
				m.Digest = stored.Digest
			}
		}
		if has && active.Managed {
			m = active
			state = "pending"
			if active.Reviewer != "" {
				state = "active"
			}
			if stored, valid := s.readMandate(i.contract); !valid || stored.Digest != m.Digest || !ok || active.SourceDigest != obs.Draft.Digest {
				state = "changed"
			}
			if cycle == "" {
				cycle = closingCyclePrefix + i.period
			}
		}
		p := m.Policy
		o := invoiceOption{Contract: i.contract, Customer: p.Customer, Issuer: p.Issuer, Currency: p.Currency, Period: i.period, Zone: m.Plan.Zone, Cycle: cycle, Draft: obs.Draft.Digest, Digest: m.Digest, State: state, Operator: p.Operator, Reviewer: m.Reviewer, Day: m.Plan.Day, Hour: m.Plan.Hour, Minute: m.Plan.Minute, Last: p.Last, Delivery: "off"}
		if route := p.Route; route != nil {
			v := route.Scope
			o.Paused = m.Paused
			o.Scope = &invoiceMapping{v.Connection, v.Company, v.Customer, v.Product, v.Tax}
			o.Delivery = "aggregate"
			if route.PerLine {
				o.Delivery = "lines"
			}
		}
		page.Items = append(page.Items, o)
		last = k
	}
	writeJSON(w, http.StatusOK, req, page)
}
