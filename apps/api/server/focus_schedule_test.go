package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

type scheduleSessionStub struct{ body sessionBody }

func (stub scheduleSessionStub) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Path != "/api/v1/session" || r.Method != "GET" {
		return nil, ErrConfig
	}
	body, err := json.Marshal(stub.body)
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(body)))}, err
}

func TestScheduleOwnerBinding(t *testing.T) {
	f := setup(t, SeedNone).ready()
	login := "first@example.invalid"
	if got := f.auth("redeem", activationBody(f.links()[""], login), f.pre()); got.status != 204 {
		t.Fatal(got.status)
	}
	owner, _, v, err := f.s.openSession(LoginTriple(login), EmptyWorkspace, false)
	if err != nil {
		t.Fatal(err)
	}
	owner.Name = ownerCookie
	f.s.cfg.AWSCostAccount = "000000000000"
	previous := sampleClient
	defer func() { sampleClient = previous }()
	sampleClient = &http.Client{Transport: scheduleSessionStub{sessionBody{User: SampleAdmin, Workspace: SampleWorkspace, Role: string(identity.Administrator), CSRF: "fixture"}}}
	request := func(pair, token string) bool {
		r := httptest.NewRequest(http.MethodGet, "/api/owner/focus-schedule", nil)
		r.Header.Set(clientHeader, ConsoleClient)
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		r.Header.Set("X-HB-Local-Client", "1")
		r.Header.Set(csrfHeader, token)
		r.AddCookie(owner)
		r.AddCookie(&http.Cookie{Name: CookieName, Value: pair})
		return f.s.scheduleAuthorized(r)
	}
	if request("paired", "fixture") {
		t.Fatal("unpaired")
	}
	f.s.sessions.mu.Lock()
	f.s.sessions.byID[v].sampleBinding = verifierOf([]byte("paired"))
	f.s.sessions.mu.Unlock()
	if !request("paired", "fixture") || request("other", "fixture") || request("paired", "stale") {
		t.Fatal("session binding")
	}
	for _, tc := range []struct {
		pair string
		want int
	}{{"unpaired", 403}, {"paired", 200}} {
		r := httptest.NewRequest(http.MethodPost, "/api/owner/focus-schedule/scenario", strings.NewReader("{}"))
		r.Host = "127.0.0.1:8820"
		r.Header.Set("Origin", "http://127.0.0.1:5173")
		r.Header.Set(clientHeader, ConsoleClient)
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		r.Header.Set("X-HB-Local-Client", "1")
		r.Header.Set(csrfHeader, "fixture")
		r.AddCookie(owner)
		r.AddCookie(&http.Cookie{Name: CookieName, Value: tc.pair})
		w := httptest.NewRecorder()
		f.s.ownerHandler().ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatal("owner scenario", w.Code, tc.want)
		}
	}
	f.s.dropSession(v, "")
	if request("paired", "fixture") {
		t.Fatal("revoked")
	}
}

func TestScheduleWithoutAWS(t *testing.T) {
	f := setup(t, SeedNone).ready()
	login := "first@example.invalid"
	if got := f.auth("redeem", activationBody(f.links()[""], login), f.pre()); got.status != 204 {
		t.Fatal(got.status)
	}
	cookie, csrf, v, err := f.s.openSession(LoginTriple(login), EmptyWorkspace, false)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodGet, "/api/v1/focus-schedule/costs", nil)
	r.Header.Set(clientHeader, ConsoleClient)
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set(csrfHeader, csrf)
	r.AddCookie(cookie)
	if !f.s.scheduleAuthorized(r) {
		t.Fatal("boot admin")
	}
	r.Method = http.MethodPost
	r.URL.Path = "/api/v1/focus-schedule"
	f.s.hold = &trustHold{}
	if f.s.scheduleAuthorized(r) {
		t.Fatal("held schedule write")
	}
	r.URL.Path += "/query"
	if f.s.scheduleAuthorized(r) {
		t.Fatal("held schedule query")
	}
	f.s.hold = nil
	if !f.s.scheduleAuthorized(r) {
		t.Fatal("released schedule query")
	}
	r.Method = http.MethodGet
	r.URL.Path = "/api/v1/focus-schedule/costs"
	r.Header.Set(csrfHeader, "other")
	if f.s.scheduleAuthorized(r) {
		t.Fatal("csrf")
	}
	f.s.dropSession(v, "")
	r.Header.Set(csrfHeader, csrf)
	if f.s.scheduleAuthorized(r) {
		t.Fatal("expired")
	}
}
