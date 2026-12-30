package server

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestScheduleQuery(t *testing.T) {
	data, err := os.ReadFile("../../../modules/focus_import/charge_profiles.json")
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != chargeProfileHash {
		t.Fatal("profile registry drift", err)
	}
	f := setup(t, SeedNone).ready()
	for _, tc := range []struct {
		body string
		want int
	}{
		{`{"view":"supplier"}`, 403},
		{`{"view":"supplier","view":"all"}`, 400},
		{`{"filters":{"ServiceName":["a"],"ServiceName":["b"]}}`, 400},
		{`{"a":1}{}`, 400},
		{strings.Repeat(" ", 16384) + "{}", 400},
	} {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/focus-schedule/query", strings.NewReader(tc.body))
		w := httptest.NewRecorder()
		f.s.focusSchedule(w, r)
		if w.Code != tc.want || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(tc.want, w.Code)
		}
	}
}

func TestScheduleScenarioBoundary(t *testing.T) {
	f := setup(t, SeedNone).ready()
	login := "first@example.invalid"
	if got := f.auth("redeem", activationBody(f.links()[""], login), f.pre()); got.status != 204 {
		t.Fatal(got.status)
	}
	cookie, csrf, v, err := f.s.openSession(LoginTriple(login), EmptyWorkspace, false)
	if err != nil {
		t.Fatal(err)
	}
	run := func(token, body string, want int) {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/focus-schedule/scenario", strings.NewReader(body))
		r.Header.Set(clientHeader, ConsoleClient)
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		r.Header.Set(csrfHeader, token)
		r.AddCookie(cookie)
		w := httptest.NewRecorder()
		f.s.focusSchedule(w, r)
		if w.Code != want || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(w.Code, want)
		}
	}
	run("stale", "{}", 403)
	run(csrf, `{"csv":"a","csv":"b"}`, 400)
	run(csrf, strings.Repeat(" ", maxBodyBytes)+"{}", 400)
	run(csrf, `{"csv":"`+strings.Repeat("a", 240000)+`"}`, 200)
	f.s.hold = &trustHold{}
	run(csrf, "{}", 403)
	f.s.hold = nil
	f.s.dropSession(v, "")
	run(csrf, "{}", 403)
}
