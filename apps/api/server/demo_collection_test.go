package server

import (
	"errors"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/demoload"
)

func TestDemoFocusBoundary(t *testing.T) {
	f := setupDemo(t, SeedSample, true).demoReady()
	password := f.demoAccounts().body["accounts"].([]any)[0].(map[string]any)["password"].(string)
	sign := func(browser bool) actor {
		pre := f.pre()
		res := f.do("POST", "/api/v1/auth/login", loginBodyFor(AdminLogin, password), func(r *http.Request) {
			r.AddCookie(pre)
			r.Header.Set(clientHeader, ConsoleClient)
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set(csrfHeader, pre.Value)
			if browser {
				r.Header.Set("Sec-Fetch-Site", "same-origin")
			}
		})
		if res.status != 200 {
			t.Fatal(res.status)
		}
		for _, c := range readCookies(res.header) {
			if c.Name == CookieName {
				return actor{c, res.body["csrf_token"].(string)}
			}
		}
		t.Fatal("no cookie")
		return actor{}
	}
	call := func(a actor, method, body string) int {
		return f.do(method, "/api/v1/demo/focus", body, func(r *http.Request) {
			r.AddCookie(a.cookie)
			r.Header.Set(clientHeader, ConsoleClient)
			r.Header.Set(csrfHeader, a.csrf)
		}).status
	}
	paired := sign(false)
	direct := sign(true)
	monthly := func(a actor, path string) int {
		return f.do("GET", "/api/v1/demo/focus-month/"+path, "", func(r *http.Request) {
			r.AddCookie(a.cookie)
			r.Header.Set(clientHeader, ConsoleClient)
			r.Header.Set(csrfHeader, a.csrf)
		}).status
	}
	for _, path := range []string{"2026-01", "2026-02/aws"} {
		if monthly(paired, path) != 403 || monthly(actor{direct.cookie, "wrong"}, path) != 403 || monthly(direct, path) != 200 {
			t.Fatal("sample month access", path)
		}
	}
	if monthly(direct, "2026-03") != 404 || monthly(direct, "2026-01/unknown") != 404 {
		t.Fatal("sample month scope")
	}
	schedule := func(a actor, site string) int {
		return f.do("GET", "/api/v1/demo/focus-schedule", "", func(r *http.Request) {
			r.AddCookie(a.cookie)
			r.Header.Set(clientHeader, ConsoleClient)
			r.Header.Set("Sec-Fetch-Site", site)
			r.Header.Set(csrfHeader, a.csrf)
		}).status
	}
	if schedule(paired, "same-origin") != 403 || schedule(direct, "same-origin") != 200 || schedule(actor{direct.cookie, "invalid"}, "same-origin") != 403 || schedule(direct, "cross-site") != 403 {
		t.Fatal("schedule boundary")
	}
	for _, field := range []string{`"revision":0`, `"pin":"` + strings.Repeat("a", 64) + `"`} {
		code := f.do("POST", "/api/v1/demo/focus-schedule", `{"action":"start","provider":"aws",`+field+`}`, func(r *http.Request) {
			r.AddCookie(direct.cookie)
			r.Header.Set(clientHeader, ConsoleClient)
			r.Header.Set("Sec-Fetch-Site", "same-origin")
			r.Header.Set(csrfHeader, direct.csrf)
		}).status
		if code != 400 {
			t.Fatal("missing revision or pin", code)
		}
	}
	data := `{"Action":"connect","Provider":"aws","Revision":1}`
	if call(paired, "GET", "") != 403 || call(paired, "POST", data) != 403 || call(actor{direct.cookie, "invalid"}, "GET", "") != 403 || call(direct, "GET", "") != 200 {
		t.Fatal("scope")
	}
	for _, bad := range []string{data + "{}", `{"Action":"connect","Provider":"aws","Provider":"gcp","Revision":1}`, `{"Action":"connect","Provider":"aws","Revision":1,"Workspace":"other"}`, `{"Action":"connect","Provider":"bad","Revision":1}`} {
		if call(direct, "POST", bad) != 400 {
			t.Fatal("invalid input")
		}
	}
	f.s.hold = &trustHold{}
	if call(direct, "POST", data) != 403 || call(paired, "POST", data) != 403 {
		t.Fatal("collection accepted while trust is held")
	}
	f.s.hold = nil
	if call(direct, "POST", data) != 200 || call(direct, "POST", data) != 409 {
		t.Fatal("revision")
	}
}

func TestDemoFocusMonthAndRecovery(t *testing.T) {
	dir := t.TempDir()
	m := openSimulation(dir)
	if m.state.Auto {
		t.Fatal("no consent")
	}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	set := func(a, p string, limit int, auto *bool) {
		t.Helper()
		if err := m.change(simulationCommand{a, p, m.state.Revision, limit, auto}, now); err != nil {
			t.Fatal(err)
		}
	}
	yes, no := true, false
	set("capacity", "", 8192, &no)
	set("connect", "aws", 0, nil)
	set("connect", "all", 0, nil)
	held := 0
	for _, src := range m.state.Sources {
		if src.Status == "blocked" && src.Needed > 8192-m.state.used() && len(src.Receipts) == 0 {
			held++
		}
	}
	if m.state.used() > 8192 || held == 0 {
		t.Fatal("admission")
	}
	used := m.state.used()
	m.tick(now)
	if m.state.used() != used {
		t.Fatal("replay")
	}
	set("capacity", "", 8192, &yes)
	set("pause", "aws", 0, nil)
	now = now.Add(time.Minute)
	m.tick(now)
	if len(m.state.Sources["aws"].Receipts) != 1 || m.state.Limit <= 8192 {
		t.Fatal("pause or expansion")
	}
	set("resume", "aws", 0, nil)
	for i := 0; i < 64; i++ {
		now = now.Add(time.Minute)
		m.tick(now)
		if m.failure != nil || m.state.used() > m.state.Limit {
			t.Fatal(i, m.failure)
		}
	}
	reopened := openSimulation(dir)
	if reopened.failure != nil {
		t.Fatal(reopened.failure)
	}
	for _, x := range reopened.summary().Items {
		detail, err := reopened.detail(x.FocusProfile)
		if err != nil || x.Status != "complete" || x.Received != 31 || len(detail.Rows) != 62 {
			t.Fatal(x.ID, err, x.Received)
		}
		expected := 31 * (200 + 37 + 2*int(x.ID[0]) + 32)
		if x.ID == "aws" {
			expected -= 100 + 7 + 37 + int('a') + 25
		}
		if x.ID == "coreweave" && x.Amount != "" || x.ID != "coreweave" && x.Amount != demoload.Cents(expected) {
			t.Fatal(x.ID, x.Amount)
		}
	}
	if reopened.state.used() != m.state.used() {
		t.Fatal("storage")
	}
	if err := os.WriteFile(m.file, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if openSimulation(dir).failure == nil {
		t.Fatal("bad store")
	}
}

func TestDemoFocusConcurrentPauseAndFailedCommit(t *testing.T) {
	dir := t.TempDir()
	m := openSimulation(dir)
	now := time.Now()
	if err := m.change(simulationCommand{Action: "connect", Provider: "azure", Revision: 1}, now); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); m.tick(now.Add(time.Minute)) }()
	}
	wg.Wait()
	if len(m.state.Sources["azure"].Receipts) != 2 {
		t.Fatal("concurrent duplicate")
	}
	m.file = dir
	cmd := simulationCommand{Action: "pause", Provider: "azure", Revision: 2}
	if err := m.change(cmd, now); err == nil || errors.Is(err, errSimulation) || m.state.Sources["azure"].Status != "running" {
		t.Fatal("failed save visible")
	}
}

func TestDemoFocusAuthorization(t *testing.T) {
	now := time.Unix(1000, 0)
	for _, p := range demoload.FocusProfiles() {
		for action, hold := range map[string]string{"missingIdentity": "identity", "missingGrant": "permission", "missingDelivery": "delivery"} {
			dir := t.TempDir()
			m := openSimulation(dir)
			change := func(a string) error {
				return m.change(simulationCommand{Action: a, Provider: p.ID, Revision: m.state.Revision}, now)
			}
			if err := change(action); err != nil {
				t.Fatal(err)
			}
			m = openSimulation(dir)
			if m.failure != nil || change("pause") == nil || change("resume") == nil || change("connect") == nil {
				t.Fatal(p.ID, hold)
			}
			auto := true
			if m.change(simulationCommand{Action: "capacity", Limit: 8192, Auto: &auto, Revision: m.state.Revision}, now) != nil {
				t.Fatal("capacity")
			}
			if p.ID == "aws" && m.change(simulationCommand{Action: "connect", Provider: "all", Revision: m.state.Revision}, now) != nil {
				t.Fatal("bulk")
			}
			m.tick(now.Add(time.Minute))
			src := m.state.Sources[p.ID]
			if src.Status != hold || len(src.Receipts) != 0 || change("retry") != nil || change("retry") == nil {
				t.Fatal(p.ID, src.Status)
			}
			m.tick(now.Add(3 * time.Second))
			if len(m.state.Sources[p.ID].Receipts) != 1 {
				t.Fatal(p.ID, hold)
			}
		}
	}
}
