package server

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/internal/erpconnect"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/draftauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/issuance"
)

const demoOdooContract = "demo-odoo-kr"

type demoOdooSchedule struct {
	recovery                     mandate
	period, cycle, digest, claim string
	draft                        issuance.Draft
	route                        autoRoute
	registry                     erpconnect.Registry
}

type demoOdooResult struct {
	Amount, Invoice, Status, Number string
}

func (s *Server) startDemoOdoo() error {
	origin, db, ok := hostERP()
	u, err := url.Parse(origin)
	if !ok || err != nil || u.Hostname() != "127.0.0.1" || u.Port() == "" || db != "hyb566kr" || os.Getenv("HB_ODOO_CA") == "" || !s.issuanceDemo() || s.checkpoint == nil {
		return ErrConfig
	}
	now := s.clock()
	loc, err := time.LoadLocation("Asia/Seoul")
	if err != nil {
		return err
	}
	local := now.In(loc)
	month := time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, loc).AddDate(0, -1, 0)
	period := month.Format("2006-01")
	if s.cfg.DemoOdooMonth != period {
		return ErrConfig
	}
	var ids invoiceMapping
	if strictDecode([]byte(os.Getenv("HB_DEMO_ODOO_MAPPING")), &ids) != nil || ids.Connection != "regional-kr" || ids.Company <= 0 || ids.Customer <= 0 || ids.Product <= 0 || ids.Tax <= 0 {
		return ErrConfig
	}
	scope := erpconnect.Scope{Workspace: SampleWorkspace, Entity: "sample-le-seller", Currency: "KRW", Provider: "odoo19", Connection: ids.Connection, Company: ids.Company, Customer: ids.Customer, Product: ids.Product, Tax: ids.Tax}
	route := autoRoute{Scope: scope, Origin: origin, Database: db, PerLine: true}
	d := &demoOdooSchedule{period: period, cycle: demoOdooContract + "-" + period, route: route, registry: installedERP(route)}
	if d.registry == nil {
		return ErrConfig
	}
	d.draft = issuance.Draft{ID: d.cycle, Kind: "demo-kr", Customer: "demo-odoo-customer", Entity: scope.Entity, Contract: demoOdooContract, Currency: "KRW", Language: "en", Total: "15", Lines: []issuance.Line{{Text: "Cloud usage 1", Amount: "9"}, {Text: "Cloud usage 2", Amount: "5"}, {Text: "VAT", Amount: "1", Tax: true}}}
	d.digest = cycleDigest(d.draft)
	d.claim, _ = normalizedDigest([]string{SampleWorkspace, demoOdooContract, period})
	s.cfg.InvoicePlanDir = filepath.Join(s.cfg.Data, "demo-odoo-"+period)
	if checkData(s.cfg.InvoicePlanDir) != nil || !monthlyDir(s.cfg.InvoicePlanDir) {
		return ErrConfig
	}
	key, err := gate.NewMonth(month.Year(), int(month.Month()))
	if err != nil {
		return err
	}
	terms := gate.Terms{Action: gate.Issue, Kind: draftauthority.ResourceKind, Period: gate.Months(key, key+1), Scope: gate.Scope{WorkspaceID: SampleWorkspace, Customer: gate.One(d.draft.Customer), LegalEntity: gate.One(d.draft.Entity), Contract: gate.One(d.draft.Contract)}}
	for _, user := range []string{"", SampleAdmin, SampleAdmin2} {
		grant := gate.Grant{ID: "demo-odoo-issue-" + user, SubjectID: user, Terms: terms, Validity: gate.Validity{NotBefore: now, NotAfter: now.Add(demoGrantValidity)}}
		if user == "" {
			grant.ID += "console"
			grant.ClientID = ConsoleClient
		}
		if err := s.admin.AddGrant(grant); err != nil {
			return err
		}
	}
	s.demoOdoo = d
	s.startAutomation()
	return nil
}

func (s *Server) automationERP(route autoRoute) erpconnect.Registry {
	if d := s.demoOdoo; d != nil {
		if route != d.route {
			return nil
		}
		return d.registry
	}
	return installedERP(route)
}

func (d *demoOdooSchedule) policy(user string) autoPolicy {
	return autoPolicy{SampleWorkspace, demoOdooContract, d.draft.Customer, d.draft.Entity, d.draft.Currency, d.digest, user, d.period, d.period, &d.route}
}

func (s *Server) demoOdooAllowed(user string) bool {
	d := s.demoOdoo
	return (user == SampleAdmin || user == SampleAdmin2) && s.mayIssue(d.policy(user), d.period)
}

func (s *Server) demoOdooActive(m mandate) bool {
	d := s.demoOdoo
	stored, ok := s.readMandate(demoOdooContract)
	return ok && stored.Digest == m.Digest && m.Managed && !m.Paused && m.SourceDigest == d.digest && m.Policy.Route != nil && *m.Policy.Route == d.route && m.Policy.Contract == demoOdooContract && m.Policy.First == d.period && m.Policy.Last == d.period && m.Policy.Customer == d.draft.Customer && m.Policy.Issuer == d.draft.Entity && m.Reviewer != m.Policy.Operator && s.demoOdooAllowed(m.Policy.Operator) && s.demoOdooAllowed(m.Reviewer) && !s.held() && len(s.stranded) == 0 && s.closingUsable() && !s.checkpoint.failed.Load()
}

func (s *Server) applyDemoOdoo(ctx commands.Context) (commands.Outcome, error) {
	d := s.demoOdoo
	f := ctx.Fields
	fail := func() (commands.Outcome, error) { return commands.Outcome{}, refuse(commands.PrerequisiteFailed) }
	if ctx.Workspace != SampleWorkspace || ctx.Target != d.cycle || f["contract"] != demoOdooContract || !s.demoOdooAllowed(ctx.User) || len(s.stranded) > 0 {
		return fail()
	}
	dir := s.cfg.InvoicePlanDir
	active, has := s.automation.policies[demoOdooContract]
	stored, found := s.readMandate(demoOdooContract)
	if found != settingsExists(dir, demoOdooContract) || stored.Digest != f["policy_digest"] || has && active.Digest != stored.Digest {
		return fail()
	}
	action := f["action"]
	result := func(state, hash string) (commands.Outcome, error) {
		return commands.Outcome{BusinessState: state, ResultRevision: s.Next(), Fields: map[string]string{"policy_digest": hash}}, nil
	}
	claimed := automaticClaimState(dir, d.claim)
	if action == "revoke" && has && claimed == "" {
		delete(s.automation.policies, demoOdooContract)
		return result("revoked", active.Digest)
	}
	if f["draft_digest"] != d.digest || has && (active.Reviewer != "" || ctx.User == active.Policy.Operator) || claimed != "" {
		return fail()
	}
	if action == "confirm" {
		if !has || !s.checked(ctx.User, active, d.digest) {
			return fail()
		}
		active.Reviewer = ctx.User
		if !s.demoOdooActive(active) {
			return fail()
		}
		s.automation.policies[demoOdooContract] = active
		delete(s.automation.checks, ctx.User)
		return result("active", active.Digest)
	}
	if f["zone"] != "" || action != "probe" && action != "configure" || f["last"] != d.period || f["delivery"] != "lines" || f["send"] != "yes" {
		return fail()
	}
	a := d.route.Scope
	for k, v := range map[string]int64{"company": a.Company, "partner": a.Customer, "product": a.Product, "tax": a.Tax} {
		if f[k] != strconv.FormatInt(v, 10) {
			return fail()
		}
	}
	if f["connection"] != a.Connection {
		return fail()
	}
	user := ctx.User
	if has {
		user = active.Policy.Operator
	}
	day, e1 := strconv.Atoi(f["day"])
	hour, e2 := strconv.Atoi(f["hour"])
	minute, e3 := strconv.Atoi(f["minute"])
	plan := monthlyPlan{SampleWorkspace, demoOdooContract, "KRW", "Asia/Seoul", day, hour, minute}
	due, err := plan.due(d.period)
	if err != nil || e1 != nil || e2 != nil || e3 != nil || !due.After(s.clock()) {
		return fail()
	}
	m := mandate{Policy: d.policy(user), Managed: true, SourceDigest: d.digest, Plan: plan}
	hash, err := normalizedDigest(m)
	if err != nil || has && hash != active.Digest {
		return fail()
	}
	m.Digest = hash
	if action == "probe" {
		if c := s.automation.checks[ctx.User]; c != nil && (c.State == "checking" || c.State == "queued") {
			return fail()
		}
		s.automation.checks[ctx.User] = &mappingCheck{ctx.Request, hash, d.digest, "queued", d.route, 100000, s.clock().Add(5 * time.Minute)}
		return commands.Outcome{BusinessState: "checking", ResultRevision: s.Next(), Fields: map[string]string{"check": ctx.Request}}, nil
	}
	if has || !s.checked(ctx.User, m, d.digest) || !compatibleOutbox(dir, demoOdooContract, hash) || !saveSettings(dir, m) {
		return fail()
	}
	stored, found = s.readMandate(demoOdooContract)
	if !found || stored.Digest != hash {
		return fail()
	}
	s.automation.policies[demoOdooContract] = stored
	delete(s.automation.checks, ctx.User)
	return result("pending", hash)
}

func (s *Server) issueDemoOdoo(m mandate, claim string, now time.Time) string {
	d := s.demoOdoo
	dir := s.cfg.InvoicePlanDir
	job := "monthly-" + claim
	n, e := strconv.ParseInt(strings.ReplaceAll(d.period, "-", ""), 10, 64)
	if e != nil || claim != d.claim || s.claimInvoicePeriod(SampleWorkspace, demoOdooContract, d.period, d.draft.ID, d.digest, job) != nil {
		return "reconcile"
	}
	v, e := issueSampleAs(d.draft, n, now, job, m.Reviewer)
	if e != nil || v.Issuer != job || v.IssuerKind != issuance.KindSystem || v.Workspace != SampleWorkspace || cycleDigest(v.Draft) != d.digest || v.Approver != m.Reviewer || v.External || v.Statutory {
		return "reconcile"
	}
	raw, e := json.Marshal(v)
	if e != nil || exclusiveInvoiceFile(dir, "invoice-"+job+".json", raw) != nil {
		return "reconcile"
	}
	loc, e := time.LoadLocation(m.Plan.Zone)
	if e != nil {
		return "reconcile"
	}
	invoice := erpconnect.Invoice{Key: job, Date: now.In(loc).Format(time.DateOnly), Net: "14", Tax: "1", Gross: v.Draft.Total, Lines: []erpconnect.InvoiceLine{{Net: "9", Tax: "1", Gross: "10"}, {Net: "5", Tax: "0", Gross: "5"}}}
	if !s.storeDispatch(dispatchRecord{job, m.Digest, demoOdooContract, d.period, v.Digest, erpconnect.Submission{Scope: d.route.Scope, Invoice: invoice}}) {
		return "reconcile"
	}
	receipt, e := json.Marshal(scheduledReceipt{v.Number, d.draft.ID, d.digest, v.Digest})
	if e != nil || exclusiveInvoiceFile(dir, "complete-"+job+".json", receipt) != nil {
		delete(s.automation.pending, job)
		return "reconcile"
	}
	s.counter++
	return "issued"
}

func (s *Server) demoOdooOption() invoiceOption {
	d := s.demoOdoo
	dir := s.cfg.InvoicePlanDir
	a := d.route.Scope
	result := &demoOdooResult{Amount: d.draft.Total}
	o := invoiceOption{Contract: demoOdooContract, Cycle: d.cycle, Period: d.period, Last: d.period, Customer: d.draft.Customer, Issuer: a.Entity, Currency: a.Currency, Zone: "Asia/Seoul", State: "new", Draft: d.digest, Delivery: "lines", Scope: &invoiceMapping{a.Connection, a.Company, a.Customer, a.Product, a.Tax}, DemoResult: result}
	loc, _ := time.LoadLocation(o.Zone)
	next := s.clock().In(loc).Add(3 * time.Minute)
	o.Day, o.Hour, o.Minute = next.Day(), next.Hour(), next.Minute()
	m, ok := s.readMandate(demoOdooContract)
	if ok {
		o.State, o.Digest, o.Operator = "inactive", m.Digest, m.Policy.Operator
		o.Day, o.Hour, o.Minute = m.Plan.Day, m.Plan.Hour, m.Plan.Minute
		if active, has := s.automation.policies[demoOdooContract]; has {
			o.State, o.Reviewer = "pending", active.Reviewer
			if active.Reviewer != "" {
				o.State = "active"
			}
			if active.Digest != m.Digest {
				o.State = "blocked"
			}
		}
	} else if settingsExists(dir, demoOdooContract) {
		o.State = "blocked"
	}
	if automaticClaimState(dir, d.claim) == "" {
		return o
	}
	o.State = "completed"
	result.Status = "reconcile"
	job := "monthly-" + d.claim
	var c scheduledReceipt
	var v issuance.Snapshot
	var out dispatchRecord
	if !ok || automaticClaimState(dir, d.claim) != "claimed" ||
		!readPrivate(dir, "complete-"+job+".json", &c) ||
		!readPrivate(dir, "invoice-"+job+".json", &v) ||
		!readPrivate(dir, "outbox-"+job+".json", &out) ||
		out.Snapshot != v.Digest || out.Job != job || out.Policy != m.Digest ||
		out.Contract != demoOdooContract || out.Period != d.period || out.Submission.Scope != a ||
		out.Submission.Invoice.Key != job || v.Workspace != SampleWorkspace || v.Issuer != job ||
		v.IssuerKind != issuance.KindSystem || v.Digest != c.SnapshotDigest || v.Number != c.Number ||
		cycleDigest(v.Draft) != d.digest || c.Draft != d.draft.ID || c.DraftDigest != d.digest {
		return o
	}
	o.Reviewer = v.Approver
	result.Invoice, result.Status = c.Number, "checking"
	var draft, posted erpconnect.Result
	if filePresent(dir, "draft-"+job+".json") {
		if !readPrivate(dir, "draft-"+job+".json", &draft) || draft.Key != job || draft.ID <= 0 || draft.State != "draft" {
			result.Status = "reconcile"
			return o
		}
		result.Status = "draft"
	}
	if filePresent(dir, "posted-"+job+".json") {
		result.Status = "reconcile"
		if readPrivate(dir, "posted-"+job+".json", &posted) && posted.Key == job && posted.ID > 0 && posted.State == "posted" && posted.Number != "" && posted.Number != "/" && (draft.ID == 0 || draft.ID == posted.ID) {
			result.Status, result.Number = "posted", posted.Number
		}
	}
	return o
}

func (s *Server) resumeDemoStatus(o invoiceOption) {
	d := s.demoOdoo
	if o.State != "completed" || o.DemoResult.Status != "draft" && o.DemoResult.Status != "checking" {
		return
	}
	job := "monthly-" + d.claim
	dir := s.cfg.InvoicePlanDir
	item, exists := s.automation.pending[job]
	if exists && item.Reads < 1440 {
		return
	}
	m, ok := s.readMandate(demoOdooContract)
	m.Reviewer = o.Reviewer
	if !ok || !s.demoOdooActive(m) || !filePresent(dir, "attempt-"+job+".json") {
		return
	}
	var r dispatchRecord
	if !readPrivate(dir, "outbox-"+job+".json", &r) || r.Job != job || r.Policy != m.Digest || r.Submission.Scope != d.route.Scope {
		return
	}
	s.automation.pending[job] = dispatch{Record: r, StatusOnly: true, Next: item.Next}
	s.demoOdoo.recovery = m
}
