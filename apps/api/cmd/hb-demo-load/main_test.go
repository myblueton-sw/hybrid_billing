package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/server"
	"github.com/myblueton-sw/hybrid_billing/modules/passwords"
)

const demoFixture = "../../../../tests/fixtures/focus/demo-1.2-2027-01.csv"

var demoDay = time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

func TestTheLoaderAcceptsOnlyLoopbackAddresses(t *testing.T) {
	for _, raw := range []string{"http://127.0.0.1:8820", "http://localhost:8820", "http://[::1]:8820/"} {
		if _, err := loopbackURL(raw); err != nil {
			t.Errorf("%s: %v", raw, err)
		}
	}
	for _, raw := range []string{"https://127.0.0.1:8820", "http://192.0.2.10:8820", "http://example.invalid:8820", "http://127.0.0.1:8820/api", "http://user@127.0.0.1:8820", "127.0.0.1:8820"} {
		if _, err := loopbackURL(raw); err == nil {
			t.Errorf("%s was accepted", raw)
		}
	}
}

func TestTheDemoFixtureGivesItsScopeAndExactTotal(t *testing.T) {
	raw, err := os.ReadFile(demoFixture)
	if err != nil {
		t.Fatal(err)
	}
	fx, err := parseFixture(raw)
	if err != nil {
		t.Fatal(err)
	}
	if fx.account != "synthetic-account-a" || fx.currency != "USD" || fx.label() != "2027-01" || fx.nextMonth() != "2027-02-01" || fx.total != "0.200000000000000001" || fx.rows != 3 {
		t.Fatalf("%+v", fx)
	}
	for in, want := range map[string]string{"0.300001,-0.100001": "0.2", "-1,0.5": "-0.5", "1.10,2": "3.1", "0.5,-0.5": "0", "-0.000000000000000001": "-0.000000000000000001"} {
		if got, err := exactSum(strings.Split(in, ",")); err != nil || got != want {
			t.Errorf("%s: %s %v, want %s", in, got, err, want)
		}
	}
	for _, bad := range []string{"1e3", "0x10", "", "1.", ".5"} {
		if _, err := exactSum([]string{bad}); err == nil {
			t.Errorf("%q was summed", bad)
		}
	}
	two := strings.Replace(string(raw), "synthetic-account-a,synthetic-sub-a,USD,2027-01-01T00:00:00Z,2027-02-01T00:00:00Z,2027-01-01T00:00:00Z,2027-01-02T00:00:00Z,Usage,,SyntheticCompute,Compute,,synthetic-sku-fine",
		"synthetic-account-b,synthetic-sub-a,USD,2027-01-01T00:00:00Z,2027-02-01T00:00:00Z,2027-01-01T00:00:00Z,2027-01-02T00:00:00Z,Usage,,SyntheticCompute,Compute,,synthetic-sku-fine", 1)
	if _, err := parseFixture([]byte(two)); err == nil || !strings.Contains(err.Error(), "BillingAccountId") {
		t.Fatalf("two accounts: %v", err)
	}
	mid := strings.ReplaceAll(string(raw), ",2027-01-01T00:00:00Z,2027-02-01T00:00:00Z,", ",2027-01-02T00:00:00Z,2027-02-01T00:00:00Z,")
	if _, err := parseFixture([]byte(mid)); err == nil {
		t.Fatal("a period that does not start on the first day was accepted")
	}
}

func TestTheLoaderRefusesAPeriodThatHasStarted(t *testing.T) {
	var out bytes.Buffer
	for _, day := range []time.Time{time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 3, 4, 5, 0, 0, 0, time.UTC)} {
		err := run([]string{"-api", "http://127.0.0.1:1", "-fixture", demoFixture}, &out, func() time.Time { return day })
		if err == nil || !strings.Contains(err.Error(), "must start after today") {
			t.Errorf("%s: %v", day, err)
		}
	}
	for _, args := range [][]string{{"-api", "http://192.0.2.10:8820", "-fixture", demoFixture}, {"-origin", "http://192.0.2.10:8831", "-fixture", demoFixture}, {"-fixture", demoFixture, "extra"}, {"-fixture", "missing.csv"}} {
		if err := run(args, &out, func() time.Time { return demoDay }); err == nil {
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

func readAs(t *testing.T, base, login string, paths ...string) map[string]string {
	t.Helper()
	u, _ := url.Parse(base)
	a := newAPI(u)
	workspace, accounts, err := a.demoAccounts()
	if err != nil {
		t.Fatal(err)
	}
	for _, account := range accounts {
		if account.login != login {
			continue
		}
		who, err := a.signIn(workspace, account, []string{"http://127.0.0.1:5173"})
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, path := range paths {
			got, err := who.get(path)
			if err != nil || got.Status != http.StatusOK {
				t.Fatalf("%s as %s: %d %v", path, login, got.Status, err)
			}
			raw, _ := json.Marshal(got.body)
			out[path] = string(raw)
		}
		return out
	}
	t.Fatalf("no demo account %s", login)
	return nil
}

func TestTheLoaderFillsADemoStartThroughThePublicAPI(t *testing.T) {
	base, clock := demoServer(t)
	var out bytes.Buffer
	if err := run([]string{"-api", base, "-fixture", demoFixture}, &out, clock); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	log := out.String()
	for _, line := range []string{"ok   cloud setup: setup-1 \"Demo billed export\", outcome aws.billed", "ok   cloud setup: setup-2 \"Demo reseller, in progress\", waiting at aws.kind",
		"ok   normalization run: focus-2027-01 closed", "ok   input review: focus-2027-01-review", "skip attribution activation", "ok   charge: focus-2027-01-candidate captured by admin2, focus-2027-01-charge requested by admin3, pending",
		"done demo data: loaded for 2027-01"} {
		if !strings.Contains(log, line) {
			t.Errorf("the output lacks %q:\n%s", line, log)
		}
	}
	if strings.Contains(log, "csrf") || strings.Contains(log, "password\"") || strings.Contains(log, "hb_") {
		t.Errorf("the output shows a credential:\n%s", log)
	}
	reads := readAs(t, base, adminLogin, "/api/v1/onboarding/setups", "/api/v1/intake/artifacts", "/api/v1/normalization/runs/focus-2027-01", "/api/v1/charge-candidates", "/api/approval-review?view=pending")
	for path, want := range map[string]string{"/api/v1/onboarding/setups": `"total":2`, "/api/v1/intake/artifacts": `"period":"2027-01"`, "/api/v1/normalization/runs/focus-2027-01": `"standing":"counted"`,
		"/api/v1/charge-candidates": `"focus-2027-01-candidate"`, "/api/approval-review?view=pending": `focus-2027-01-charge`} {
		if !strings.Contains(reads[path], want) {
			t.Errorf("%s lacks %s: %.600s", path, want, reads[path])
		}
	}
	out.Reset()
	if err := run([]string{"-api", base, "-fixture", demoFixture, "-approve"}, &out, clock); err != nil || !strings.Contains(out.String(), "stop already loaded: run focus-2027-01, setup Demo billed export, setup Demo reseller, in progress exist") {
		t.Fatalf("a second run: %v\n%s", err, out.String())
	}
}

func TestTheLoaderCanApproveTheChargeSoThePreviewOpens(t *testing.T) {
	base, clock := demoServer(t)
	var out bytes.Buffer
	if err := run([]string{"-api", base, "-fixture", demoFixture, "-approve"}, &out, clock); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "ok   approval: focus-2027-01-charge approved by admin; the preview reads as preview_not_issued") {
		t.Fatalf("%s", out.String())
	}
	preview := readAs(t, base, admin3Login, "/api/v1/financial-charges/focus-2027-01-charge/preview")
	if got := preview["/api/v1/financial-charges/focus-2027-01-charge/preview"]; !strings.Contains(got, `"state":"preview_not_issued"`) {
		t.Fatalf("%.600s", got)
	}
}
