package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

const consoleOrigin = "http://127.0.0.1:5200"
const ownerPath = "/api/owner"
const ownerCookie = "hb_owner"

var sampleClient = &http.Client{Transport: &http.Transport{}, Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func sampleRequest(ctx context.Context, path string, body []byte, cookie *http.Cookie, token string, dst any) ([]*http.Cookie, error) {
	method := "GET"
	if len(body) > 0 {
		method = "POST"
	}
	req, e := http.NewRequestWithContext(ctx, method, "http://127.0.0.1:8850/api/v1/"+path, bytes.NewReader(body))
	if e != nil {
		return nil, e
	}
	req.Header.Set("Origin", consoleOrigin)
	req.Header.Set(clientHeader, ConsoleClient)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if token != "" {
		req.Header.Set(csrfHeader, token)
		req.Header.Set("Content-Type", "application/json")
	}
	resp, e := sampleClient.Do(req)
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(dst) != nil {
		return nil, ErrConfig
	}
	return resp.Cookies(), nil
}
func sampleLogin(ctx context.Context) (loginBody, *http.Cookie, error) {
	var demo struct {
		Workspace string
		Accounts  []demoLogin
	}
	var out loginBody
	if _, e := sampleRequest(ctx, "auth/demo", nil, nil, "", &demo); e != nil || demo.Workspace != SampleWorkspace {
		return out, nil, ErrConfig
	}
	var account demoLogin
	for _, a := range demo.Accounts {
		if a.Login == AdminLogin {
			account = a
		}
	}
	if account.Password == "" {
		return out, nil, ErrConfig
	}
	var pre struct {
		Token string `json:"csrf_token"`
	}
	cookies, e := sampleRequest(ctx, "auth/csrf", nil, nil, "", &pre)
	if e != nil || len(cookies) != 1 || cookies[0].Name != PresessionCookie || pre.Token == "" {
		return out, nil, ErrConfig
	}
	body, _ := json.Marshal(account)
	cookies, e = sampleRequest(ctx, "auth/login", body, cookies[0], pre.Token, &out)
	if e != nil || out.User != SampleAdmin || out.Workspace != SampleWorkspace || out.CSRF == "" || out.Role != string(identity.Administrator) {
		return out, nil, ErrConfig
	}
	for _, c := range cookies {
		if c.Name == CookieName && c.Value != "" && c.Path == CookiePath && c.HttpOnly && c.Domain == "" {
			return out, c, nil
		}
	}
	return out, nil, ErrConfig
}
func (s *Server) pairLogin(w http.ResponseWriter, r *http.Request, got signInResult) bool {
	if got.answer.User() != s.bootUser || got.answer.Role() != identity.Administrator {
		return false
	}
	demo, cookie, e := sampleLogin(r.Context())
	if e != nil {
		return false
	}
	s.sessions.mu.Lock()
	live := s.sessions.byID[got.verifier]
	if live != nil {
		live.sampleBinding = verifierOf([]byte(cookie.Value))
	}
	s.sessions.mu.Unlock()
	if live == nil {
		return false
	}
	got.cookie.Name = ownerCookie
	got.cookie.Path = ownerPath
	http.SetCookie(w, got.cookie)
	http.SetCookie(w, cookie)
	writeJSON(w, 200, r.Header.Get("X-Request-Id"), demo)
	return true
}

func (s *Server) ownerHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/owner/v1/auth/csrf", s.presession)
	mux.HandleFunc("POST /api/owner/v1/auth/link", s.peek)
	mux.HandleFunc("POST /api/owner/v1/auth/redeem", s.redeem)
	mux.HandleFunc("POST /api/owner/v1/auth/login", s.login)
	mux.HandleFunc("GET /api/owner/focus-schedule", s.focusSchedule)
	mux.HandleFunc("GET /api/owner/focus-schedule/costs", s.focusSchedule)
	mux.HandleFunc("POST /api/owner/focus-schedule/query", s.focusSchedule)
	mux.HandleFunc("POST /api/owner/focus-schedule/scenario", s.focusSchedule)
	mux.HandleFunc("POST /api/owner/focus-schedule", s.focusSchedule)
	mux.HandleFunc("GET /api/owner/costs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		deny := func() { failCode(w, commands.PermissionDenied, r.Header.Get("X-Request-Id")) }
		owner, e := r.Cookie(ownerCookie)
		demo, err := r.Cookie(CookieName)
		if e != nil || err != nil || r.Header.Get("X-HB-Local-Client") != "1" || r.Header.Get("Sec-Fetch-Site") != "same-origin" || r.URL.RawQuery != "" {
			deny()
			return
		}
		r.Header.Del("Cookie")
		r.AddCookie(&http.Cookie{Name: CookieName, Value: owner.Value})
		found, ok := s.lookup(r)
		if !ok || found.sampleBinding != verifierOf([]byte(demo.Value)) {
			deny()
			return
		}
		var current sessionBody
		if _, e = sampleRequest(r.Context(), "session", nil, demo, "", &current); e != nil || current.User != SampleAdmin || current.Workspace != SampleWorkspace || current.Role != string(identity.Administrator) || !sameToken(current.CSRF, r.Header.Get(csrfHeader)) {
			deny()
			return
		}
		s.nativeRead(s.nativeReaders()[focusOverviewPath])(w, r)
	})
	return s.guard(mux)
}
