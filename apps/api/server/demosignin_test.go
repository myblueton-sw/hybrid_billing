package server

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
)

func (f world) demoAccounts() reply {
	f.t.Helper()
	return f.do("GET", "/api/v1/auth/demo", "", func(r *http.Request) { r.Header.Set(clientHeader, ConsoleClient) })
}

func TestDemoSignInFillsWorkingPasswordsOnlyOnADemoStart(t *testing.T) {
	f := setupDemo(t, SeedSample, true).demoReady()
	got := f.demoAccounts()
	if got.status != 200 || got.body["workspace"] != SampleWorkspace || got.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("demo read %+v", got)
	}
	accounts := got.body["accounts"].([]any)
	if len(accounts) != 3 {
		t.Fatalf("accounts %v", accounts)
	}
	seen := map[string]string{}
	for i, a := range accounts {
		row := a.(map[string]any)
		login, password := row["login"].(string), row["password"].(string)
		if login != demoLogins()[i] || len(password) < 20 || len(row) != 2 {
			t.Fatalf("account %v", row)
		}
		seen[login] = password
		if signed := f.signinAgent(login, password, "demo"); signed.status != 200 {
			t.Fatalf("%s sign-in %+v", login, signed)
		}
		if wrong := f.signinAgent(login, password+"x", "demo"); wrong.status == 200 {
			t.Fatalf("%s wrong password accepted", login)
		}
	}
	links := f.links()
	if len(links) != 1 || links[MemberLogin] == "" {
		t.Fatalf("links %v", links)
	}
	data, err := os.ReadFile(filepath.Join(f.s.cfg.Data, ActivationFile))
	if err != nil {
		t.Fatal(err)
	}
	for login, password := range seen {
		if strings.Contains(string(data), password) {
			t.Fatalf("%s password written to the activation file", login)
		}
	}
	f.code(t, "no console header", f.do("GET", "/api/v1/auth/demo", "", nil), 403, CodeOrigin)
}

func TestDemoSignInIsAbsentWithoutDemoGrants(t *testing.T) {
	for _, c := range []struct {
		name string
		seed string
		demo bool
	}{{"sample", SeedSample, false}, {"none", SeedNone, false}} {
		t.Run(c.name, func(t *testing.T) {
			f := setupDemo(t, c.seed, c.demo)
			if err := f.s.Start(); err != nil {
				t.Fatal(err)
			}
			f.h = f.s.Handler()
			f.code(t, "demo read", f.demoAccounts(), 404, string(commands.UnsupportedCommand))
			if f.s.demo != nil {
				t.Fatalf("demo logins %v", f.s.demo)
			}
		})
	}
}

func TestDemoPasswordsChangeOnEveryStart(t *testing.T) {
	f := setupDemo(t, SeedSample, true).demoReady()
	first := f.demoAccounts().body["accounts"].([]any)[0].(map[string]any)["password"]
	g := setupDemo(t, SeedSample, true).demoReady()
	second := g.demoAccounts().body["accounts"].([]any)[0].(map[string]any)["password"]
	if first == second {
		t.Fatal("demo password repeated across starts")
	}
}
