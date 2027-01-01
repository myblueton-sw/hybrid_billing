package server

import (
	"encoding/pem"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLocalDemoOdooSchedule(t *testing.T) {
	f := setupDemoMode(t, SeedSample, true, "", true)
	api := httptest.NewTLSServer(nil)
	defer api.Close()
	ca := filepath.Join(t.TempDir(), "test.pem")
	f.must(os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: api.Certificate().Raw}), 0600))
	t.Setenv("HB_ODOO_ORIGIN", api.URL)
	t.Setenv("HB_ODOO_TOKEN", encode(random(32)))
	t.Setenv("HB_ODOO_CA", ca)
	t.Setenv("HB_ODOO_DATABASE", "hyb566kr")
	t.Setenv("HB_DEMO_ODOO_MAPPING", `{"Connection":"regional-kr","Company":1,"Customer":2,"Product":3,"Tax":4}`)
	s := f.s
	s.cfg.PersistDemo = true
	s.cfg.DemoOdooMonth = "2026-10"
	f = f.demoReady()
	s.domain.Lock()
	defer s.domain.Unlock()
	d := s.demoOdoo
	if !s.demoOdooAllowed(SampleAdmin) || !s.demoOdooAllowed(SampleAdmin2) || s.demoOdooAllowed(SampleAdmin3) || s.demoOdooAllowed(SampleMember) {
		t.Fatal("issue scope")
	}
	if _, ok := (automationHandler{s}).Resolve("foreign", d.cycle); ok != commands.NotFound {
		t.Fatal("tenant")
	}
	o := s.demoOdooOption()
	if o.Period != "2026-10" || o.Cycle != d.cycle || o.State != "new" {
		t.Fatal("contract")
	}
	ctx := commands.Context{User: SampleAdmin, Workspace: SampleWorkspace, Target: d.cycle, Fields: map[string]string{"contract": demoOdooContract, "action": "probe", "draft_digest": d.digest, "last": d.period, "delivery": "lines", "send": "yes", "connection": "regional-kr", "company": "1", "partner": "2", "product": "3", "tax": "4", "day": "16", "hour": "18", "minute": "1"}}
	check := func(expect bool) {
		t.Helper()
		_, e := s.applyDemoOdoo(ctx)
		if (e == nil) != expect {
			t.Fatalf("unexpected %s outcome %v", ctx.Fields["action"], e)
		}
	}
	ctx.Fields["zone"] = "America/Los_Angeles"
	check(false)
	delete(ctx.Fields, "zone")
	ctx.Fields["last"] = "2026-02"
	check(false)
	ctx.Fields["last"] = d.period
	check(true)
	s.automation.checks[ctx.User].State = "verified"
	ctx.Fields["action"] = "configure"
	check(true)
	ctx.Fields["policy_digest"] = s.demoOdooOption().Digest
	ctx.Fields["action"] = "confirm"
	check(false)
	ctx.User = SampleAdmin2
	check(false)
	ctx.Fields["action"] = "probe"
	check(true)
	s.automation.checks[ctx.User].State = "verified"
	ctx.Fields["action"] = "confirm"
	check(true)
	m := s.automation.policies[demoOdooContract]
	if s.attemptAutomatic(m, s.clock()) != "waiting" {
		t.Fatal("early")
	}
	f.advance(time.Minute)
	if state := s.attemptAutomatic(m, s.clock()); state != "issued" {
		t.Fatal("issuance", state)
	}
	if s.attemptAutomatic(m, s.clock()) != "claimed" || s.demoOdooOption().DemoResult.Invoice == "" || len(s.automation.pending) != 1 {
		t.Fatal("missing or repeated delivery")
	}

	job := "monthly-" + d.claim
	delete(s.automation.policies, demoOdooContract)
	delete(s.automation.pending, job)
	option := s.demoOdooOption()
	s.resumeDemoStatus(option)
	if len(s.automation.pending) != 0 {
		t.Fatal("unattempted submission recovered")
	}
	f.must(exclusiveInvoiceFile(s.cfg.InvoicePlanDir, "attempt-"+job+".json", []byte("{}")))
	s.resumeDemoStatus(option)
	if !s.automation.pending[job].StatusOnly || len(s.automation.policies) != 0 {
		t.Fatal("restart rearmed issue or lost status")
	}
	entry := s.automation.pending[job]
	entry.Reads = 1440
	s.automation.pending[job] = entry
	s.resumeDemoStatus(option)
	if e := s.automation.pending[job]; e.Reads != 0 || !e.StatusOnly {
		t.Fatal("status not resumed")
	}
}
