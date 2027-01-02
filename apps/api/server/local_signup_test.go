package server

import (
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func localTrial(t *testing.T, path string) world {
	return setupConfiguredWorld(t, SeedNone, nil, func(c *Config) {
		c.LocalSignup = true
		c.Origins = []string{"http://127.0.0.1:5173"}
		if path != "" {
			c.Data = path
		}
	})
}

func (f world) enroll(body string, pre *http.Cookie) reply {
	return f.do("POST", "/api/v1/auth/signup", body, func(r *http.Request) {
		r.RemoteAddr = "127.0.0.1:42130"
		if pre != nil {
			r.AddCookie(pre)
			r.Header.Set(csrfHeader, pre.Value)
		}
	})
}

func TestLocalSignup(t *testing.T) {
	f := localTrial(t, "").ready()
	if _, err := os.Stat(filepath.Join(f.s.cfg.Data, ActivationFile)); !os.IsNotExist(err) {
		t.Fatal("activation file issued")
	}
	pre := f.pre()
	body := `{"email":"Owner@example.invalid","password":"` + pw + `"}`
	f.code(t, "csrf", f.enroll(body, nil), 403, CodeCSRF)
	for _, bad := range []string{`{"email":"a@","password":"` + pw + `"}`, `{"email":"a@example.invalid","password":"short"}`, `{"role":"administrator","email":"a@example.invalid","password":"` + pw + `"}`} {
		if got := f.enroll(bad, pre); got.status < 400 || got.status >= 500 {
			t.Fatal("invalid input", got.status)
		}
	}
	if got := f.auth("signup", body, pre); got.status != 403 {
		t.Fatal("remote caller", got.status)
	}
	var wait sync.WaitGroup
	statuses := make(chan int, 2)
	for i := 0; i < 2; i++ {
		wait.Add(1)
		go func() { defer wait.Done(); statuses <- f.enroll(body, pre).status }()
	}
	wait.Wait()
	a, b := <-statuses, <-statuses
	if !(a == 204 && b == 409 || a == 409 && b == 204) {
		t.Fatal("race", a, b)
	}
	if got := f.auth("login", `{"login":"owner@example.invalid","password":"`+pw+`"}`, pre); got.status != 200 || got.body["role"] != "administrator" || got.body["workspace"] != EmptyWorkspace {
		t.Fatal("login", got.status)
	}
	if got := f.enroll(body, pre); got.status != 409 {
		t.Fatal("replayed", got.status)
	}
}

func TestLocalSignupScope(t *testing.T) {
	for _, seed := range []string{SeedNone, SeedSample} {
		f := setup(t, seed).ready()
		if got := f.enroll(`{"email":"a@example.invalid","password":"`+pw+`"}`, f.pre()); got.status != 409 {
			t.Fatal("not opted in", got.status)
		}
	}
	f := localTrial(t, "").ready()
	f.advance(61 * time.Minute)
	if got := f.enroll(`{"email":"a@example.invalid","password":"`+pw+`"}`, f.pre()); got.status != 409 {
		t.Fatal("expired", got.status)
	}
	if err := f.s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := localTrial(t, f.s.cfg.Data).s.Start(); err == nil {
		t.Fatal("reopened")
	}
	normal := setupConfiguredWorld(t, SeedNone, nil, func(c *Config) { c.Data = f.s.cfg.Data })
	if err := normal.s.Start(); err == nil {
		t.Fatal("mode downgrade")
	}
	if err := localTrial(t, t.TempDir()).s.Start(); err == nil {
		t.Fatal("existing directory")
	}
}

func TestLocalSignupGuard(t *testing.T) {
	for _, cfg := range []Config{
		{Seed: SeedNone, Origins: []string{"https://example.invalid:443"}},
		{Seed: SeedSample, Origins: []string{"http://localhost:8879"}},
		{Seed: SeedNone, Origins: []string{"http://localhost:8879"}, AWSCostAccount: "123456789012"},
		{Seed: SeedNone, Origins: []string{"http://localhost:8879"}, Readers: map[string]string{"a": "b"}},
	} {
		cfg.LocalSignup = true
		cfg.Data = filepath.Join(t.TempDir(), "data")
		if _, err := New(cfg); err == nil {
			t.Fatal("invalid configuration")
		}
	}
	f := localTrial(t, "").ready()
	advertised := func() bool {
		got := f.do("GET", "/api/v1/session", "", func(r *http.Request) { r.RemoteAddr = "127.0.0.1:42000"; r.Header.Set(clientHeader, ConsoleClient) })
		return got.status == 401 && got.header.Get("X-HB-Local-Signup") == "open"
	}
	if !advertised() {
		t.Fatal("availability missing")
	}
	f.s.hold = &trustHold{}
	if advertised() || f.enroll(`{"email":"a@example.invalid","password":"`+pw+`"}`, f.pre()).status != 409 {
		t.Fatal("hold")
	}
	f.s.hold = nil
	if f.enroll(`{"email":"a@example.invalid","password":"`+pw+`"}`, f.pre()).status != 204 || advertised() {
		t.Fatal("availability after signup")
	}
}
