package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/server"
	"github.com/myblueton-sw/hybrid_billing/modules/passwords"
)

var demoDay = time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

func TestTheCommandRefusesBadArguments(t *testing.T) {
	var out bytes.Buffer
	for _, args := range [][]string{{"-api", "http://192.0.2.10:8820"}, {"-origin", "http://192.0.2.10:8831"}, {"extra"}, {"-fixture", "demo.csv"}, {"-api", "https://127.0.0.1:8820"}} {
		if err := run(args, &out, func(time.Duration) {}); err == nil {
			t.Errorf("%v was accepted", args)
		}
	}
}

func demoServer(t *testing.T) (string, func() time.Time) {
	t.Helper()
	shift := demoDay.Sub(time.Now())
	clock := func() time.Time { return time.Now().Add(shift) }
	p := passwords.DefaultParams()
	p.Iterations = 1000
	s, err := server.New(server.Config{Data: t.TempDir() + "/data", Seed: server.SeedSample, DemoGrants: true, ReconcileSample: true, Passwords: p, Clock: clock,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Bind(ln.Addr()); err != nil {
		t.Fatal(err)
	}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return "http://" + ln.Addr().String(), clock
}

func call(t *testing.T, c *http.Client, method, url, csrf string, body any) map[string]any {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	}
	req, _ := http.NewRequest(method, url, reader)
	req.Header.Set("X-HB-Client", "console")
	req.Header.Set("X-CSRF-Token", csrf)
	req.Header.Set("Origin", "http://127.0.0.1:5173")
	req.Header.Set("Content-Type", "application/json")
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out := map[string]any{}
	_ = json.NewDecoder(res.Body).Decode(&out)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("%s %s: %d %v", method, url, res.StatusCode, out["code"])
	}
	return out
}

func readAs(t *testing.T, base, login string, paths ...string) map[string]string {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	demo := call(t, c, "GET", base+"/api/v1/auth/demo", "", nil)
	password := ""
	for _, a := range demo["accounts"].([]any) {
		if row := a.(map[string]any); row["login"] == login {
			password = row["password"].(string)
		}
	}
	pre := call(t, c, "GET", base+"/api/v1/auth/csrf", "", nil)["csrf_token"].(string)
	csrf := call(t, c, "POST", base+"/api/v1/auth/login", pre, map[string]string{"workspace": demo["workspace"].(string), "login": login, "password": password})["csrf_token"].(string)
	out := map[string]string{}
	for _, path := range paths {
		raw, _ := json.Marshal(call(t, c, "GET", base+path, csrf, nil))
		out[path] = string(raw)
	}
	return out
}

func TestTheCommandRunsTheServerDemoLoadAndCanApproveOneCharge(t *testing.T) {
	base, _ := demoServer(t)
	var out bytes.Buffer
	started := time.Now()
	if err := run([]string{"-api", base}, &out, time.Sleep); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	t.Logf("the load took %s", time.Since(started).Round(time.Millisecond))
	log := out.String()
	for _, line := range []string{"ok   signed in: workspace sample-workspace as admin; the API runs the same demo load as the console button",
		"ok   cloud setup: setup-1 \"Demo billed export\" by admin3, outcome aws.billed", "ok   data: north-aws 111122223333 (AWS) 2027-01 via connection: 62 rows",
		"ok   data: media-vsphere vsphere-synthetic-media-dc2 (VMware vSphere (on-premises)) 2026-10 via upload", "ok   input review: focus-2027-01-review",
		"skip attribution activation", "ok   charge: focus-2027-01-candidate for sample-le-north captured by admin2, focus-2027-01-charge requested by admin3, pending",
		"ok   charge: demo-2027-01-media-vsphere-candidate for demo-media", "done demo data: hb-demo-multicloud-1 loaded for 2026-10 to 2027-01: 4 providers, 4 customers, 9 accounts, 3169 rows"} {
		if !strings.Contains(log, line) {
			t.Errorf("the output lacks %q:\n%s", line, log)
		}
	}
	if strings.Contains(log, "csrf") || strings.Contains(log, "password\"") || strings.Contains(log, "hb_") {
		t.Errorf("the output shows a credential:\n%s", log)
	}
	reads := readAs(t, base, "admin@example.invalid", "/api/v1/onboarding/setups", "/api/v1/intake/artifacts", "/api/v1/normalization/runs/focus-2027-01", "/api/v1/charge-candidates",
		"/api/approval-review?view=pending", "/api/focus-overview")
	for path, want := range map[string][]string{"/api/v1/onboarding/setups": {`"total":2`}, "/api/v1/intake/artifacts": {`"period":"2027-01"`}, "/api/v1/normalization/runs/focus-2027-01": {`"standing":"counted"`},
		"/api/v1/charge-candidates":         {`"focus-2027-01-candidate"`, `"demo-2027-01-retail-gcp-candidate"`},
		"/api/approval-review?view=pending": {`focus-2027-01-charge`, `demo-2027-01-retail-gcp-charge`, `demo-2027-01-fintech-azure-charge`, `demo-2027-01-media-vsphere-charge`},
		"/api/focus-overview":               {`"authorized_rows":3169`, `"delivery_count":36`, `"name":"Microsoft Azure"`, `"periods":["2026-10","2026-11","2026-12","2027-01"]`}} {
		for _, w := range want {
			if !strings.Contains(reads[path], w) {
				t.Errorf("%s lacks %s: %.600s", path, w, reads[path])
			}
		}
	}
	out.Reset()
	if err := run([]string{"-api", base, "-approve"}, &out, time.Sleep); err != nil || !strings.Contains(out.String(), "ok   approval: focus-2027-01-charge approved by admin; the preview reads as preview_not_issued") {
		t.Fatalf("the approval run: %v\n%s", err, out.String())
	}
	preview := readAs(t, base, "admin3@example.invalid", "/api/v1/financial-charges/focus-2027-01-charge/preview")
	if got := preview["/api/v1/financial-charges/focus-2027-01-charge/preview"]; !strings.Contains(got, `"state":"preview_not_issued"`) {
		t.Fatalf("%.600s", got)
	}
}
