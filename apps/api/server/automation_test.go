package server

import (
	"encoding/json"
	"github.com/myblueton-sw/hybrid_billing/apps/api/internal/erpconnect"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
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
	runRegionalIssue(t, true, false, "auto-USD")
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
		p.Route = &autoRoute{scope, os.Getenv("HB_ODOO_ORIGIN"), os.Getenv("HB_ODOO_DATABASE"), true}
	}
	r, _ := selfRegion(p.Currency)
	loc, e := time.LoadLocation(r.Zone)
	f.must(e)
	when := s.clock().Add(time.Minute).In(loc)
	write := func(prefix string, x any) {
		data, e := json.Marshal(x)
		f.must(e)
		f.must(os.WriteFile(filepath.Join(dir, prefix+w.contract+".json"), data, 0600))
	}
	plan := monthlyPlan{SampleWorkspace, w.contract, r.Currency, r.Zone, when.Day(), when.Hour(), when.Minute()}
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
		plan.Minute = (plan.Minute + 1) % 60
		write("plan-", plan)
		if s.attemptAutomatic(m, when) != "authority" {
			t.Fatal("changed plan")
		}
		plan.Minute = when.Minute()
		write("plan-", plan)
		h.revision++
		h.storeEvidence(t)
		if state := s.attemptAutomatic(m, when); state != "tax" {
			t.Fatal("stale tax", state)
		}
		h.revision--
		h.storeEvidence(t)
	}()
	f.advance(time.Minute)
	var job, status string
	for i := 0; i < 100; i++ {
		s.domain.RLock()
		snap, e := s.financialIssuance.selfSnapshot(d)
		status = s.automation.last[w.contract]
		s.domain.RUnlock()
		if e == nil {
			job = snap.Issuer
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
	f.must(os.WriteFile(filepath.Join(out, "draft"), []byte(strconv.Itoa(int(draft.ID))), 0600))
	wait(func() bool { _, e := os.Stat(filepath.Join(out, "done")); return e == nil })
	f.advance(time.Minute)
	wait(func() bool { return readPrivate(dir, "posted-"+job+".json", &posted) })
	if posted.ID != draft.ID || posted.Number == "" {
		t.Fatal("wrong ERP document")
	}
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
