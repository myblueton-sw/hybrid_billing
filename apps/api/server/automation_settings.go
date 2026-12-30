package server

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/internal/erpconnect"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/invoicetax"
)

type mappingCheck struct {
	ID, Digest, Draft, State string
	Route                    autoRoute
	Rate                     int64
	Until                    time.Time
}

func settingsName(contract string) string { return "settings-" + contract + ".json" }
func filePresent(dir, name string) bool {
	_, e := os.Lstat(filepath.Join(dir, name))
	return !os.IsNotExist(e)
}
func settingsExists(dir, contract string) bool { return filePresent(dir, settingsName(contract)) }
func legacyExists(dir, contract string) bool {
	return filePresent(dir, "auto-"+contract+".json") || filePresent(dir, "plan-"+contract+".json")
}
func saveSettings(dir string, m mandate) bool {
	contract := m.Policy.Contract
	if !monthlyDir(dir) || !validRequestID(contract) || legacyExists(dir, contract) {
		return false
	}
	m.Digest = ""
	raw, e := json.Marshal(m)
	if e != nil {
		return false
	}
	f, e := os.CreateTemp(dir, ".invoice-*")
	if e != nil {
		return false
	}
	defer os.Remove(f.Name())
	_, err := f.Write(raw)
	if err == nil {
		err = f.Sync()
	}
	if f.Close() != nil || err != nil || os.Rename(f.Name(), filepath.Join(dir, settingsName(contract))) != nil {
		return false
	}
	folder, e := os.Open(dir)
	if e != nil {
		return false
	}
	defer folder.Close()
	return folder.Sync() == nil
}
func hostERP() (string, string, bool) {
	origin, db := os.Getenv("HB_ODOO_ORIGIN"), os.Getenv("HB_ODOO_DATABASE")
	u, e := url.Parse(origin)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || origin != "https://"+u.Host || !validRequestID(db) || os.Getenv("HB_ODOO_TOKEN") == "" {
		return "", "", false
	}
	return origin, db, true
}
func installedERP(r autoRoute) erpconnect.Registry {
	origin, db, ok := hostERP()
	if !ok || origin != r.Origin || db != r.Database {
		return nil
	}
	token := os.Getenv("HB_ODOO_TOKEN")
	if path := os.Getenv("HB_ODOO_CA"); path != "" {
		pem, e := os.ReadFile(path)
		if e != nil {
			return nil
		}
		reg, e := erpconnect.WithPrivateCA(origin, db, token, pem)
		if e != nil {
			return nil
		}
		return reg
	}
	return erpconnect.Installed(origin, db, token)
}
func (s *Server) runMappingCheck() {
	s.domain.Lock()
	var task *mappingCheck
	for user, c := range s.automation.checks {
		if !s.clock().Before(c.Until) {
			delete(s.automation.checks, user)
			continue
		}
		if c.State == "queued" && !s.held() && s.autoStanding(user) {
			task = c
			c.State = "checking"
			break
		}
	}
	s.domain.Unlock()
	if task == nil {
		return
	}
	ctx, cancel := scheduleDeadline(context.Background(), scheduleERPMappingCheck)
	defer cancel()
	state := "failed"
	if reg := s.automationERP(task.Route); reg != nil && reg.CheckMode(ctx, task.Route.Scope, task.Route.PerLine, task.Rate) == nil {
		state = "verified"
	}
	s.domain.Lock()
	task.State = state
	s.domain.Unlock()
}
func (s *Server) issueAs(p autoPolicy, month, user string) bool {
	p.Operator = user
	return s.mayIssue(p, month)
}
func (s *Server) checked(user string, m mandate, draft string) bool {
	if m.Policy.Route == nil {
		return true
	}
	c := s.automation.checks[user]
	return c != nil && c.State == "verified" && c.Digest == m.Digest && c.Draft == draft && s.clock().Before(c.Until)
}
func (s *Server) settingsBase(contract, period, user string) (mandate, financialDraftObservation, string, bool) {
	var m mandate
	m.Managed = true
	m.Policy = autoPolicy{Contract: contract, Workspace: s.bootWorkspace, Operator: user, First: period, Last: period}
	obs, cycle, ok := s.autoDraft(m, period)
	if !ok {
		return m, obs, "", false
	}
	d := obs.Draft
	m.SourceDigest = d.Digest
	b := d.Application.Source.Basis
	region, ok := selfRegion(b.Subject.Currency)
	if !ok || region.Zone == "" || !selfSetup(d.Application.Configuration.Spec) || b.Adjustment != nil || d.Draft.Original != "" || b.Schema != selfSchema || !validPlanHash(b.TaxApproval) {
		return m, obs, "", false
	}
	p := &m.Policy
	p.Issuer, p.Customer, p.Currency, p.Configuration = b.Document.IssuerLegalEntityID, b.Customer, region.Currency, d.Application.Configuration.Digest
	m.Plan = monthlyPlan{p.Workspace, p.Contract, p.Currency, region.Zone, 1, 9, 0}
	return m, obs, cycle, s.mayIssue(*p, period)
}
func (s *Server) settingsCurrent(m mandate, obs financialDraftObservation, cycle string) bool {
	p := m.Policy
	if s.taxBook == nil || s.taxBook.stopped || s.held() || len(s.stranded) > 0 {
		return false
	}
	key, _ := normalizedDigest([]string{p.Workspace, p.Contract, p.First})
	v := scheduledInvoice{workspace: p.Workspace, operator: p.Operator, contract: p.Contract, draft: obs.Draft.Spec.ID, digest: obs.Draft.Digest, cycle: cycle, job: "monthly-" + key}
	if p.Route != nil && m.Paused {
		if _, ok := s.settingsRate(p, obs); !ok {
			return false
		}
	}
	return automaticClaimState(s.cfg.InvoicePlanDir, key) == "" && s.autoReady(m, v, obs, p.First) == ""
}
func (s *Server) canConfirmSettings(ctx commands.Context, m mandate) bool {
	p := m.Policy
	base, obs, cycle, ok := s.settingsBase(p.Contract, p.First, p.Operator)
	if !ok || ctx.Target != cycle || !s.issueAs(p, p.First, ctx.User) || ctx.Fields["draft_digest"] != obs.Draft.Digest {
		return false
	}
	base.Policy.Last, base.Policy.Route = p.Last, p.Route
	return m.SourceDigest == obs.Draft.Digest && base.Policy == p && s.settingsCurrent(m, obs, cycle) && s.checked(ctx.User, m, obs.Draft.Digest)
}
func (s *Server) configureAutomation(ctx commands.Context) (commands.Outcome, error) {
	fail := func() (commands.Outcome, error) { return commands.Outcome{}, refuse(commands.PrerequisiteFailed) }
	f := ctx.Fields
	contract := f["contract"]
	dir := s.cfg.InvoicePlanDir
	if !validAutomationHost(s.cfg) || !validRequestID(contract) || legacyExists(dir, contract) || s.financialIssuance == nil {
		return fail()
	}
	cycle, e := s.closing.registry.CycleOf(ctx.Workspace, ctx.Target)
	if e != nil {
		return fail()
	}
	old, has := s.automation.policies[contract]
	user := ctx.User
	if has {
		if f["action"] != "probe" || !old.Managed || old.Reviewer != "" || ctx.User == old.Policy.Operator || !s.issueAs(old.Policy, old.Policy.First, ctx.User) {
			return fail()
		}
		user = old.Policy.Operator
	}
	m, obs, id, ok := s.settingsBase(contract, cycle.Cycle.Period, user)
	if !ok || id != ctx.Target || obs.Draft.Digest != f["draft_digest"] {
		return fail()
	}
	if settingsExists(dir, contract) {
		stored, ok := s.readMandate(contract)
		if !ok || stored.Digest != f["policy_digest"] {
			return fail()
		}
	} else if f["policy_digest"] != "" || has {
		return fail()
	}
	number := func(key string) int64 {
		v, e := strconv.ParseInt(f[key], 10, 53)
		if e != nil || v < 0 {
			return -1
		}
		return v
	}
	if number("day") > 31 || number("hour") > 23 || number("minute") > 59 {
		return fail()
	}
	m.Plan.Day, m.Plan.Hour, m.Plan.Minute = int(number("day")), int(number("hour")), int(number("minute"))
	m.Policy.Last = f["last"]
	if _, e := m.Plan.due(m.Policy.First); e != nil {
		return fail()
	}
	if _, e := m.Plan.due(m.Policy.Last); e != nil || m.Policy.Last < m.Policy.First {
		return fail()
	}
	mode := f["delivery"]
	if mode != "off" {
		if f["send"] == "" {
			return fail()
		}
		m.Paused = f["send"] == "no"
		origin, db, ok := hostERP()
		scope := erpconnect.Scope{Workspace: ctx.Workspace, Entity: m.Policy.Issuer, Connection: f["connection"], Provider: "odoo19", Currency: m.Policy.Currency, Company: number("company"), Customer: number("partner"), Product: number("product"), Tax: number("tax")}
		if !ok || !validRequestID(scope.Connection) || strings.Contains(scope.Connection, ":") || scope.Company <= 0 || scope.Customer <= 0 || scope.Product <= 0 || scope.Tax <= 0 || mode != "lines" && mode != "aggregate" {
			return fail()
		}
		m.Policy.Route = &autoRoute{Scope: scope, Origin: origin, Database: db, Aggregate: mode == "aggregate", PerLine: mode == "lines"}
	}
	hash, e := normalizedDigest(m)
	if e != nil || has && old.Digest != hash || !s.settingsCurrent(m, obs, id) {
		return fail()
	}
	m.Digest = hash
	if f["action"] == "probe" {
		if m.Policy.Route == nil || len(s.automation.checks) >= 256 {
			return fail()
		}
		if c := s.automation.checks[ctx.User]; c != nil && (c.State == "queued" || c.State == "checking") {
			return fail()
		}
		rate, _ := s.settingsRate(m.Policy, obs)
		s.automation.checks[ctx.User] = &mappingCheck{ctx.Request, hash, obs.Draft.Digest, "queued", *m.Policy.Route, rate, s.clock().Add(5 * time.Minute)}
		return commands.Outcome{BusinessState: "checking", ResultRevision: s.Next(), Fields: map[string]string{"check": ctx.Request}}, nil
	}
	if has || len(s.automation.policies) >= 256 || !s.checked(ctx.User, m, obs.Draft.Digest) {
		return fail()
	}
	for _, task := range s.automation.pending {
		if task.Record.Contract == contract && task.Record.Policy != hash {
			return fail()
		}
	}
	if !compatibleOutbox(dir, contract, hash) || !saveSettings(dir, m) {
		return fail()
	}
	stored, ok := s.readMandate(contract)
	if !ok || stored.Digest != hash {
		return fail()
	}
	s.automation.policies[contract] = stored
	delete(s.automation.checks, ctx.User)
	s.automation.last[contract] = "pending"
	return commands.Outcome{BusinessState: "pending", ResultRevision: s.Next(), Fields: map[string]string{"policy_digest": hash}}, nil
}

func (s *Server) settingsRate(p autoPolicy, obs financialDraftObservation) (int64, bool) {
	if s.taxBook == nil || s.taxBook.stopped {
		return 0, false
	}
	if r := p.Route; r != nil {
		origin, db, ok := hostERP()
		if !ok || r.Origin != origin || r.Database != db {
			return 0, false
		}
		entry := s.taxBook.latest[obs.Draft.Application.Source.Basis.FinalRequest]
		receipt, e := entry.receipt(true)
		if e != nil || receipt.Status != "approved" {
			return 0, false
		}
		evidence := receipt.Snapshot.Preview.Evidence
		if evidence.Profile.RatePPM <= 0 || len(evidence.Lines) == 0 {
			return 0, false
		}
		for _, line := range evidence.Lines {
			if line.Treatment != invoicetax.Taxable {
				return 0, false
			}
		}
		return evidence.Profile.RatePPM, true
	}
	return 0, false
}

func compatibleOutbox(dir, contract, digest string) bool {
	files, e := os.ReadDir(dir)
	if e != nil {
		return false
	}
	for _, file := range files {
		name := file.Name()
		if !strings.HasPrefix(name, "outbox-monthly-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		var record dispatchRecord
		if !readPrivate(dir, name, &record) || record.Contract == "" || name != "outbox-"+record.Job+".json" || record.Submission.Invoice.Key != record.Job {
			return false
		}
		if record.Contract != contract || record.Policy == digest {
			continue
		}
		var posted erpconnect.Result
		if !readPrivate(dir, "posted-"+record.Job+".json", &posted) || posted.Key != record.Job || posted.State != "posted" || posted.ID <= 0 || posted.Number == "" || posted.Number == "/" {
			return false
		}
	}
	return true
}
