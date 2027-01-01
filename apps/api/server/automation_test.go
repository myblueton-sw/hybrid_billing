package server

import (
	"encoding/json"
	"encoding/pem"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/internal/erpconnect"
)

func TestAutomaticCountries(t *testing.T) {
	for _, c := range []string{"USD", "KRW", "AED", "SAR"} {
		t.Run(c, func(t *testing.T) { runRegionalIssue(t, true, false, "auto-"+c) })
	}
}
func TestAutomaticOdoo(t *testing.T) {
	if os.Getenv("HB_AUTO_OUT") == "" || os.Getenv("HB_AUTO_SCOPE") == "" {
		t.Skip("isolated Odoo fixture required")
	}
	var scope erpconnect.Scope
	if json.Unmarshal([]byte(os.Getenv("HB_AUTO_SCOPE")), &scope) != nil {
		t.Fatal("bad local scope")
	}
	r, ok := selfRegion(scope.Currency)
	if !ok || r.Zone == "" {
		t.Fatal("bad region")
	}
	db := os.Getenv("HB_ODOO_DATABASE")
	if db != "hyb566"+strings.ToLower(r.Code) && !(db == "hblab" && r.Currency == "USD") {
		t.Fatal("isolated test database required")
	}
	if port := os.Getenv("HB_AUTO_LOCAL_PORT"); port != "" {
		n, e := strconv.ParseUint(port, 10, 16)
		if e != nil || n < 1024 {
			t.Fatal("local port")
		}
		target := &url.URL{Scheme: "http", Host: "127.0.0.1:" + port}
		bridge := httptest.NewTLSServer(httputil.NewSingleHostReverseProxy(target))
		defer bridge.Close()
		path := filepath.Join(t.TempDir(), "test.pem")
		if os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: bridge.Certificate().Raw}), 0600) != nil {
			t.Fatal("TLS fixture")
		}
		t.Setenv("HB_ODOO_CA", path)
		t.Setenv("HB_ODOO_ORIGIN", bridge.URL)
	}
	origin, e := url.Parse(os.Getenv("HB_ODOO_ORIGIN"))
	if e != nil || origin.Hostname() != "127.0.0.1" || origin.Scheme != "https" || origin.Port() == "" || os.Getenv("HB_ODOO_CA") == "" {
		t.Fatal("local TLS fixture required")
	}
	runRegionalIssue(t, true, false, "auto-"+r.Currency)
}
func exerciseAutomatic(t *testing.T, w issuedWorld, a actor, h *taxFixture) {
	f := w.f
	s := f.s
	dir := s.cfg.InvoicePlanDir
	d := s.financialIssuance.drafts[w.draft]
	b := d.Application.Source.Basis
	p := autoPolicy{SampleWorkspace, w.contract, b.Customer, b.Document.IssuerLegalEntityID, s.sampleCurrency(), d.Application.Configuration.Digest, SampleAdmin, w.period, w.period, nil}
	if t.Name() == "TestAutomaticOdoo" {
		var scope erpconnect.Scope
		f.must(json.Unmarshal([]byte(os.Getenv("HB_AUTO_SCOPE")), &scope))
		perLine := scope.Currency == "USD" || scope.Currency == "KRW" || scope.Currency == "AED"
		p.Route = &autoRoute{Scope: scope, Origin: os.Getenv("HB_ODOO_ORIGIN"), Database: os.Getenv("HB_ODOO_DATABASE"), Aggregate: !perLine, PerLine: perLine}
	}
	r, ok := selfRegion(p.Currency)
	if !ok || r.Zone == "" {
		t.Fatal("unrecognized region")
	}
	managed := strings.HasPrefix(t.Name(), "TestInvoiceSettings") || t.Name() == "TestAutomaticOdoo" && os.Getenv("HB_SETTINGS_BROWSER") != ""
	if managed && p.Currency == "USD" {
		r.Zone = pacificZone
		if h.terms.Jurisdiction != "US-CA-SF" || h.terms.Profile.RatePPM != 82500 || p.Issuer != "sample-le-seller" {
			t.Fatal("US evidence mismatch")
		}
	}
	loc, e := time.LoadLocation(r.Zone)
	f.must(e)
	when := s.clock().Add(time.Minute).In(loc)
	write := func(prefix string, x any) {
		data, e := json.Marshal(x)
		f.must(e)
		f.must(os.WriteFile(filepath.Join(dir, prefix+w.contract+".json"), data, 0600))
	}
	plan := monthlyPlan{SampleWorkspace, w.contract, r.Currency, r.Zone, when.Day(), when.Hour(), when.Minute()}
	if managed {
		settingsExercise(t, w, p, plan)
	} else {
		write("plan-", plan)
		write("auto-", p)
		call := func(u actor, op, digest string) reply {
			body := map[string]string{"contract": w.contract, "action": op}
			if digest != "" {
				body["policy_digest"] = digest
			}
			return f.runWith(u, s.Revision(), autoCommand, w.cycle, body)
		}
		other := p
		other.Workspace = "other"
		write("auto-", other)
		if call(a, "inspect", "").status < 400 {
			t.Fatal("foreign scope")
		}
		write("auto-", p)
		inspect := call(a, "inspect", "")
		f.ok(t, "policy", inspect, "available", "")
		digest := field(inspect, "policy_digest")
		f.ok(t, "enroll", call(a, "accept", digest), "pending", "")
		if call(a, "confirm", digest).status < 400 {
			t.Fatal("self approval")
		}
		second := f.as(Admin2Login)
		f.ok(t, "confirm", call(second, "confirm", digest), "active", "")
		f.ok(t, "revoke", call(a, "revoke", digest), "revoked", "")
		if call(second, "confirm", digest).status < 400 {
			t.Fatal("revoked")
		}
		f.ok(t, "renew", call(a, "accept", digest), "pending", "")
		f.ok(t, "renew confirm", call(second, "confirm", digest), "active", "")
	}
	for _, login := range []string{AdminLogin, Admin2Login, Admin3Login, MemberLogin} {
		for _, v := range s.sessions.byLogin(login) {
			s.endProbe(v)
		}
	}
	func() {
		s.domain.Lock()
		defer s.domain.Unlock()
		m := s.automation.policies[w.contract]
		if s.attemptAutomatic(m, s.clock()) != "waiting" {
			t.Fatal("early")
		}
		if managed && p.Currency == "USD" {
			var stored mandate
			if !readPrivate(dir, settingsName(w.contract), &stored) || stored.Plan.Zone != pacificZone || stored.Digest != "" {
				t.Fatal("missing Pacific schedule")
			}
			if when.Format(time.DateOnly) == when.UTC().Format(time.DateOnly) {
				t.Fatal("Pacific date boundary not exercised")
			}
			v := scheduledInvoice{workspace: p.Workspace, contract: p.Contract, draft: w.draft, digest: d.Digest}
			write("plan-", plan)
			if _, _, e := s.monthlyTime(v, s.clock()); e != ErrConfig {
				t.Fatal("manual accepted Pacific override")
			}
			f.must(os.Remove(filepath.Join(dir, "plan-"+w.contract+".json")))
			stored.Plan.Zone = "UTC"
			write("settings-", stored)
			if s.attemptAutomatic(m, when) != "authority" {
				t.Fatal("unapproved time zone")
			}
			stored.Plan.Zone = pacificZone
			write("settings-", stored)
		}
		plan.Minute = (plan.Minute + 1) % 60
		write("plan-", plan)
		if s.attemptAutomatic(m, when) != "authority" {
			t.Fatal("changed plan")
		}
		plan.Minute = when.Minute()
		if managed {
			f.must(os.Remove(filepath.Join(dir, "plan-"+w.contract+".json")))
		} else {
			write("plan-", plan)
		}
		h.revision++
		h.storeEvidence(t)
		if state := s.attemptAutomatic(m, when); state != "tax" {
			t.Fatal("stale tax", state)
		}
		h.revision--
		h.storeEvidence(t)
	}()
	f.advance(time.Minute)
	var job, status, number string
	for i := 0; i < 100; i++ {
		s.domain.RLock()
		snap, e := s.financialIssuance.selfSnapshot(d)
		status = s.automation.last[w.contract]
		s.domain.RUnlock()
		if e == nil {
			job, number = snap.Issuer, snap.Number
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if job == "" {
		t.Fatal("no automatic invoice", status)
	}
	func() {
		s.domain.Lock()
		defer s.domain.Unlock()
		m := s.automation.policies[w.contract]
		if s.attemptAutomatic(m, s.clock()) != "claimed" {
			t.Fatal("duplicate")
		}
		if p.Route == nil {
			m.Reviewer = SampleAdmin3
			s.automation.policies[w.contract] = m
			if s.checkStanding(m) || len(s.automation.policies) != 0 {
				t.Fatal("inactive standing")
			}
		}
	}()
	if p.Route == nil {
		return
	}
	out := os.Getenv("HB_AUTO_OUT")
	wait := func(check func() bool) {
		for i := 0; i < 1200; i++ {
			if check() {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatal("missing ERP observation")
	}
	var draft, posted erpconnect.Result
	wait(func() bool { return readPrivate(dir, "draft-"+job+".json", &draft) })
	original := draft
	func() {
		s.domain.Lock()
		defer s.domain.Unlock()
		m := s.automation.policies[w.contract]
		delete(s.automation.pending, job)
		f.must(os.Remove(filepath.Join(dir, "draft-"+job+".json")))
		s.recoverDispatch(m)
		if !s.automation.pending[job].StatusOnly {
			t.Fatal("unsafe recovery")
		}
	}()
	wait(func() bool { return readPrivate(dir, "draft-"+job+".json", &draft) })
	if draft.ID <= 0 || original.ID != draft.ID || original.Key != job || draft.Key != job || original.State != "draft" || draft.State != "draft" {
		t.Fatal("ERP draft mismatch after recovery")
	}
	if os.Getenv("HB_ODOO_DRAFT_ONLY") == "1" {
		f.must(os.WriteFile(filepath.Join(out, "issuer"), []byte(job), 0600))
		t.Logf("period=%s scheduled=%s invoice=%s Odoo draft=%d", w.period, when.Format(time.RFC3339), number, draft.ID)
	}
	f.must(os.WriteFile(filepath.Join(out, "date"), []byte(when.Format(time.DateOnly)), 0600))
	f.must(os.WriteFile(filepath.Join(out, "draft"), []byte(strconv.Itoa(int(draft.ID))), 0600))
	if os.Getenv("HB_ODOO_DRAFT_ONLY") == "1" {
		return
	}
	wait(func() bool { _, e := os.Stat(filepath.Join(out, "done")); return e == nil })
	f.advance(time.Minute)
	wait(func() bool { return readPrivate(dir, "posted-"+job+".json", &posted) })
	if posted.ID != draft.ID || posted.Number == "" || posted.Key != job || draft.Key != job || posted.State != "posted" || draft.State != "draft" {
		t.Fatal("wrong ERP document")
	}
	data, e := json.Marshal(posted)
	f.must(e)
	f.must(os.WriteFile(filepath.Join(out, "posted"), data, 0600))
}

func TestInterruptedAutomaticClaim(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "plans")
	if checkData(dir) != nil {
		t.Fatal("plan directory")
	}
	s := &Server{cfg: Config{InvoicePlanDir: dir}}
	key, _ := normalizedDigest([]string{"w", "c", "2026-10"})
	if s.claimInvoicePeriod("w", "c", "2026-10", "d", key, "monthly-"+key) != nil || automaticClaimState(dir, key) != "reconcile" {
		t.Fatal("unconfirmed claim")
	}
}

func TestRegionalDeliveryModes(t *testing.T) {
	b := financialIssuanceSource{Rows: []financialERPResultRow{{Net: "10", Tax: "1"}, {Net: "4", Tax: "0"}}}
	r := autoRoute{Scope: erpconnect.Scope{Currency: "KRW"}}
	for _, pair := range [][2]bool{{false, false}, {true, true}, {true, false}} {
		r.Aggregate, r.PerLine = pair[0], pair[1]
		if _, ok := deliveryLines(r, b); ok {
			t.Fatal("invalid route", pair)
		}
	}
	r.Aggregate, r.PerLine = false, true
	if lines, ok := deliveryLines(r, b); !ok || len(lines) != 2 || lines[0].Gross != "11" {
		t.Fatal("valid KRW detail")
	}
	for _, bad := range []string{"0", "-1", "0.01"} {
		b.Rows[0].Net = bad
		if _, ok := deliveryLines(r, b); ok {
			t.Fatal("invalid net", bad)
		}
	}
	b.Rows = make([]financialERPResultRow, 100)
	for i := range b.Rows {
		b.Rows[i] = financialERPResultRow{Net: "10", Tax: "1"}
	}
	if lines, ok := deliveryLines(r, b); !ok || len(lines) != 100 {
		t.Fatal("boundary rejected")
	}
	b.Rows = append(b.Rows, b.Rows[0])
	if _, ok := deliveryLines(r, b); ok {
		t.Fatal("too many lines")
	}
}
