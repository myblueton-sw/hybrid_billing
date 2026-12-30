package server

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/internal/erpconnect"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/draftauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

const autoCommand = "bill_run.automation"

type autoRoute struct {
	Scope            erpconnect.Scope
	Origin, Database string
	Aggregate        bool
	PerLine          bool `json:",omitempty"`
}
type autoPolicy struct {
	Workspace, Contract, Customer, Issuer, Currency, Configuration, Operator, First, Last string
	Route                                                                                 *autoRoute
}
type mandate struct {
	Policy           autoPolicy
	Plan             monthlyPlan
	Digest, Reviewer string
	SourceDigest     string `json:",omitempty"`
	Paused           bool   `json:",omitempty"`
	Managed          bool   `json:",omitempty"`
}
type automationState struct {
	policies map[string]mandate
	last     map[string]string
	pending  map[string]dispatch
	checks   map[string]*mappingCheck
}

func validAutomationHost(c Config) bool {
	return runtime.GOOS != "windows" && c.InvoicePlanDir != "" && c.InvoiceScheduler && c.InvoiceEvidenceDir != "" && monthlyDir(c.InvoicePlanDir)
}
func readPrivate(dir, name string, dst any) bool {
	if !monthlyDir(dir) || !filepath.IsLocal(name) || filepath.Base(name) != name {
		return false
	}
	path := filepath.Join(dir, name)
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() || !owned(st) || st.Mode().Perm()&0077 != 0 {
		return false
	}
	f, e := os.Open(path)
	if e != nil {
		return false
	}
	defer f.Close()
	opened, e := f.Stat()
	if e != nil || !os.SameFile(st, opened) {
		return false
	}
	raw, e := io.ReadAll(io.LimitReader(f, 16385))
	if e != nil || len(raw) > 16384 || json.Unmarshal(raw, dst) != nil {
		return false
	}
	data, e := json.Marshal(dst)
	var buf bytes.Buffer
	return e == nil && json.Compact(&buf, raw) == nil && bytes.Equal(buf.Bytes(), data)
}
func (s *Server) readMandate(contract string) (mandate, bool) {
	var m mandate
	dir := s.cfg.InvoicePlanDir
	if !validRequestID(contract) {
		return m, false
	}
	if settingsExists(dir, contract) {
		if legacyExists(dir, contract) || !readPrivate(dir, settingsName(contract), &m) || !m.Managed || m.Digest != "" || m.Reviewer != "" {
			return m, false
		}
	} else if !readPrivate(dir, "auto-"+contract+".json", &m.Policy) || !readPrivate(dir, "plan-"+contract+".json", &m.Plan) {
		return m, false
	}
	p := m.Policy
	if p.Workspace != s.bootWorkspace || p.Contract != contract || p.Workspace != m.Plan.Workspace || contract != m.Plan.Contract || p.Currency != m.Plan.Currency || !validRequestID(p.Operator) || !validRequestID(p.Customer) || !validRequestID(p.Issuer) || !validPlanHash(p.Configuration) || p.First > p.Last {
		return m, false
	}
	for _, period := range []string{p.First, p.Last} {
		if _, err := m.Plan.due(period); err != nil {
			return m, false
		}
	}
	if p.Route != nil {
		r := p.Route
		if r.Aggregate == r.PerLine || r.Scope.Workspace != p.Workspace || r.Scope.Currency != p.Currency || r.Scope.Entity != p.Issuer || !validRequestID(r.Scope.Connection) || r.Scope.Provider != "odoo19" || r.Scope.Company <= 0 || r.Scope.Customer <= 0 || r.Scope.Product <= 0 || r.Scope.Tax <= 0 || r.Origin == "" || r.Database == "" {
			return m, false
		}
	}
	hash, e := normalizedDigest(m)
	m.Digest = hash
	return m, e == nil
}
func (s *Server) autoStanding(person string) bool {
	u, ok, e := s.findUser(person)
	if e != nil || !ok || u.Kind != identity.Human || u.State != identity.Active {
		return false
	}
	d := s.explainRight(person, gate.OperateClosing, s.clock())
	return d.Allowed && len(d.Delegations) == 0
}
func (s *Server) mayIssue(p autoPolicy, period string) bool {
	t, e := time.Parse("2006-01", period)
	if e != nil || period < p.First || period > p.Last || !s.autoStanding(p.Operator) {
		return false
	}
	month, e := gate.NewMonth(t.Year(), int(t.Month()))
	if e != nil {
		return false
	}
	d := s.admin.Explain(p.Operator, gate.Request{Action: gate.Issue, Kind: draftauthority.ResourceKind, Resource: gate.Resource{WorkspaceID: p.Workspace, CustomerID: p.Customer, LegalEntityID: p.Issuer, ContractID: p.Contract, Month: month, HasMonth: true}})
	return d.Allowed && len(d.Delegations) == 0
}

type automationHandler struct{ s *Server }

func (h automationHandler) Resolve(ws, target string) (commands.Target, commands.Resolution) {
	if d := h.s.demoOdoo; d != nil {
		if ws != SampleWorkspace || target != d.cycle {
			return commands.Target{}, commands.NotFound
		}
		return commands.Target{Revision: h.s.Revision(), Key: target}, commands.Found
	}
	return (billRunIssueHandler{s: h.s}).Resolve(ws, target)
}
func (h automationHandler) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	fail := func() (commands.Outcome, error) { return commands.Outcome{}, refuse(commands.PrerequisiteFailed) }
	if s.automation == nil || !s.closingUsable() || s.held() || ctx.Workspace != s.bootWorkspace || !s.autoStanding(ctx.User) {
		return fail()
	}
	if s.demoOdoo != nil {
		return s.applyDemoOdoo(ctx)
	}
	contract := ctx.Fields["contract"]
	action := ctx.Fields["action"]
	old, has := s.automation.policies[contract]
	digest := ctx.Fields["policy_digest"]
	result := func(state, hash string) (commands.Outcome, error) {
		return commands.Outcome{BusinessState: state, ResultRevision: s.Next(), Fields: map[string]string{"policy_digest": hash}}, nil
	}
	if action == "probe" || action == "configure" {
		return s.configureAutomation(ctx)
	}
	if action == "revoke" {
		if !has || digest != old.Digest || old.Managed && ctx.User != old.Policy.Operator && ctx.User != old.Reviewer && !s.issueAs(old.Policy, old.Policy.First, ctx.User) {
			return fail()
		}
		delete(s.automation.policies, contract)
		s.automation.last[contract] = "revoked"
		return result("revoked", digest)
	}
	cycle, e := s.closing.registry.CycleOf(ctx.Workspace, ctx.Target)
	m, ok := s.readMandate(contract)
	if !ok || e != nil || !slices.Contains(cycle.Targets, contract) || s.closing.closed(ctx.Workspace, ctx.Target) || !s.mayIssue(m.Policy, cycle.Cycle.Period) {
		return fail()
	}
	if action == "inspect" {
		return result("available", m.Digest)
	}
	if digest != m.Digest {
		return fail()
	}
	switch action {
	case "accept":
		if m.Managed || ctx.User != m.Policy.Operator || has || len(s.automation.policies) >= 256 {
			return fail()
		}
		s.automation.policies[contract] = m
		return result("pending", digest)
	case "confirm":
		if ctx.User == m.Policy.Operator || !has || old.Reviewer != "" || old.Digest != digest {
			return fail()
		}
		if m.Managed && !s.canConfirmSettings(ctx, m) {
			return fail()
		}
		m.Reviewer = ctx.User
		s.automation.policies[contract] = m
		s.recoverDispatch(m)
		return result("active", digest)
	}
	return fail()
}
func (s *Server) checkStanding(m mandate) bool {
	if s.autoStanding(m.Reviewer) && s.autoStanding(m.Policy.Operator) && m.Reviewer != m.Policy.Operator {
		return true
	}
	delete(s.automation.policies, m.Policy.Contract)
	s.automation.last[m.Policy.Contract] = "revoked"
	s.counter++
	s.log.Info("automatic_invoice", "policy", m.Digest, "state", "revoked")
	return false
}
func (s *Server) activeMandate(m mandate, period string) bool {
	if s.automation == nil || s.automation.policies[m.Policy.Contract] != m || m.Reviewer == "" || !s.checkStanding(m) {
		return false
	}
	if s.demoOdoo != nil {
		return period == s.demoOdoo.period && s.demoOdooActive(m)
	}
	if s.held() || len(s.stranded) > 0 || !s.closingUsable() || s.taxBook == nil || s.taxBook.stopped || s.financialIssuance == nil || !validAutomationHost(s.cfg) {
		return false
	}
	if !s.mayIssue(m.Policy, period) || m.Managed && !s.issueAs(m.Policy, period, m.Reviewer) {
		s.log.Info("automatic_invoice", "policy", m.Digest, "state", "revoked")
		s.automation.last[m.Policy.Contract] = "revoked"
		delete(s.automation.policies, m.Policy.Contract)
		s.counter++
		return false
	}
	current, ok := s.readMandate(m.Policy.Contract)
	return ok && current.Digest == m.Digest && m.Reviewer != m.Policy.Operator
}
