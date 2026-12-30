package server

import (
	"encoding/json"
	"github.com/myblueton-sw/hybrid_billing/apps/api/internal/erpconnect"
	"net/http"
	"os"
	"strconv"
	"testing"
	"time"
)

func TestInvoiceSettingsPacific(t *testing.T) {
	runRegionalIssue(t, true, false, "auto-USD")
}

func TestInvoiceSettings(t *testing.T) {
	runRegionalIssue(t, true, false, "auto-AED")
}
func settingsExercise(t *testing.T, w issuedWorld, p autoPolicy, plan monthlyPlan) {
	t.Helper()
	f, s := w.f, w.f.s
	get := func(a actor) reply {
		return f.do("GET", "/api/v1/bill-runs/automation/settings", "", func(r *http.Request) { r.AddCookie(a.cookie); r.Header.Set(csrfHeader, a.csrf) })
	}
	if get(f.as(MemberLogin)).status != 403 {
		t.Fatal("member settings")
	}
	owner, reviewer := f.as(AdminLogin), f.as(Admin2Login)
	if get(owner).status != 200 {
		t.Fatal("settings not readable")
	}
	if out := os.Getenv("HB_SETTINGS_BROWSER"); out != "" {
		raw, e := json.Marshal(struct {
			Policy autoPolicy
			Plan   monthlyPlan
		}{p, plan})
		f.must(e)
		t.Setenv("HB_SETTINGS_INPUT", string(raw))
		for _, login := range []string{AdminLogin, Admin2Login} {
			f.setPassword(login, pw)
		}
		t.Setenv("HB_SETTINGS_REVIEWER", Admin2Login)
		runConsoleJourney(t, f, AdminLogin, pw, countryInvoices{}, "invoice-settings-qa.mjs")
	} else {
		digest := s.financialIssuance.drafts[w.draft].Digest
		call := func(u actor, action, hash string) reply {
			data := map[string]string{"contract": w.contract, "action": action, "draft_digest": digest}
			if hash != "" {
				data["policy_digest"] = hash
			}
			if action == "configure" {
				if p.Currency == "USD" {
					data["zone"] = plan.Zone
				}
				data["day"] = strconv.Itoa(plan.Day)
				data["hour"] = strconv.Itoa(plan.Hour)
				data["minute"] = strconv.Itoa(plan.Minute)
				data["last"] = w.period
				data["delivery"] = "off"
			}
			return f.runWith(u, s.Revision(), autoCommand, w.cycle, data)
		}
		r := call(owner, "configure", "")
		f.ok(t, "configure", r, "pending", "")
		hash := field(r, "policy_digest")
		if call(owner, "confirm", hash).status < 400 || call(owner, "configure", hash).status < 400 {
			t.Fatal("unsafe edit")
		}
		f.ok(t, "confirm", call(reviewer, "confirm", hash), "active", "")
		f.ok(t, "revoke", call(owner, "revoke", hash), "revoked", "")
		if call(owner, "configure", "").status < 400 {
			t.Fatal("stale overwrite")
		}
		f.ok(t, "restart", call(owner, "configure", hash), "pending", "")
		f.ok(t, "reconfirm", call(reviewer, "confirm", hash), "active", "")
	}
	s.domain.Lock()
	defer s.domain.Unlock()
	m := s.automation.policies[w.contract]
	if !m.Managed || m.Reviewer != SampleAdmin2 || m.Plan != plan {
		t.Fatal("wrong reviewed plan")
	}
}

func TestInvoiceSettingsRestart(t *testing.T) {
	dir := t.TempDir()
	if e := os.Chmod(dir, 0700); e != nil {
		t.Fatal(e)
	}
	write := func(name string, v any) {
		raw, e := json.Marshal(v)
		if e != nil || exclusiveInvoiceFile(dir, name, raw) != nil {
			t.Fatal("fixture", name)
		}
	}
	r := dispatchRecord{Contract: "contract", Job: "monthly-issue", Policy: "prior"}
	r.Submission.Invoice.Key = r.Job
	write("outbox-"+r.Job+".json", r)
	if compatibleOutbox(dir, r.Contract, "replacement") || !compatibleOutbox(dir, r.Contract, r.Policy) || !compatibleOutbox(dir, "other", "replacement") {
		t.Fatal("unresolved dispatch lost after restart")
	}
	write("posted-"+r.Job+".json", erpconnect.Result{Key: r.Job, ID: 1, State: "posted", Number: "A1"})
	if !compatibleOutbox(dir, r.Contract, "replacement") {
		t.Fatal("posted dispatch blocked replacement")
	}
}

func TestInvoiceSettingsCheckBinding(t *testing.T) {
	now := time.Now()
	s := &Server{clock: func() time.Time { return now }, automation: &automationState{checks: map[string]*mappingCheck{"owner": {Digest: "plan", Draft: "draft", State: "verified", Until: now.Add(time.Minute)}}}}
	m := mandate{Digest: "plan", Policy: autoPolicy{Route: &autoRoute{}}}
	if !s.checked("owner", m, "draft") || s.checked("other", m, "draft") || s.checked("owner", m, "changed") {
		t.Fatal("check scope")
	}
	now = now.Add(time.Minute)
	if s.checked("owner", m, "draft") {
		t.Fatal("expired check")
	}
}
