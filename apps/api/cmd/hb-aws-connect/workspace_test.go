package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWorkspaceDurability(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "store")
	open := func() *workspace {
		w, e := openWorkspace(dir, "111122223333", "fixture")
		if e != nil {
			t.Fatal(e)
		}
		return w
	}
	w := open()
	now := time.Now().UTC()
	apply := func(a action, want string) string {
		a.Revision = w.db.Book.Revision
		link, code := w.apply(a, now)
		if code != want {
			t.Fatalf("%s got %q", a.Op, code)
		}
		return link
	}
	apply(action{Op: "customer", Name: "Fixture"}, "")
	if _, code := w.apply(action{Op: "customer", Name: "Stale"}, now); code != "conflict" {
		t.Fatal(code)
	}
	c := action{Op: "contract", Customer: w.db.Book.Customers[0].ID, Name: "Monthly", Start: "2026-10", Price: "12.37", Currency: "KRW"}
	apply(c, "invalid")
	c.Currency = "USD"
	apply(c, "")
	a := action{Op: "draft", Contract: w.db.Book.Contracts[0].ID, Period: "2026-09"}
	apply(a, "invalid")
	a.Period = "2026-12"
	apply(a, "")
	apply(a, "duplicate")
	link := apply(action{Op: "invite", Draft: w.db.Book.Drafts[0].ID, Email: "viewer@example.invalid"}, "")
	w = open()
	if _, e := openWorkspace(dir, "111122223333", "other"); e == nil {
		t.Fatal("binding")
	}
	call := func(body string, cookie *http.Cookie, status int) *http.Response {
		r := httptest.NewRequest("POST", "http://"+workAddress+workPath+"/view", strings.NewReader(body))
		for k, v := range map[string]string{"Origin": workOrigin, "Sec-Fetch-Site": "same-origin", "X-HB-Local-Client": "1", "Content-Type": "application/json"} {
			r.Header.Set(k, v)
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		out := httptest.NewRecorder()
		w.ServeHTTP(out, r)
		if out.Code != status || strings.Contains(out.Body.String(), "viewer@") || status == 200 && cookie != nil && !strings.Contains(out.Body.String(), "12.37") {
			t.Fatal(out.Code)
		}
		return out.Result()
	}
	accept := `{"op":"accept","id":"` + link + `"}`
	cookie := call(accept, nil, 200).Cookies()[0]
	call(accept, nil, 403)
	view := "\x7b\"op\":\"view\"}"
	call(view, cookie, 200)
	apply(action{Op: "revoke", ID: w.db.Book.Invites[0].ID}, "")
	call(view, cookie, 403)
}
func TestWorkspaceScheduling(t *testing.T) {
	w, e := openWorkspace(filepath.Join(t.TempDir(), "store"), "111122223333", "fixture")
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now().UTC()
	for i, p := range []string{"aws", "aws", "azure", "gcp", "oci"} {
		id := string(rune('a' + i))
		w.choices[id] = candidate{Provider: p, Pin: id, Account: id, Expires: now.Add(time.Hour)}
		for _, want := range []string{"", "duplicate"} {
			if _, code := w.apply(action{Op: "connect", ID: id, Revision: w.db.Book.Revision}, now); code != want {
				t.Fatal(code)
			}
		}
	}
	jobs := w.due(now)
	if len(jobs) != 5 || len(w.due(now)) != 0 {
		t.Fatal("schedule")
	}
	for _, s := range jobs {
		m := cloudMonth{Source: s.Config.Pin, Period: now.Format("2006-01"), Groups: map[string]string{}}
		if m.add("payer", "unit", "compute", "USD", "1.25", 1) != nil || w.finish(s, m, nil, now, now) != nil {
			t.Fatal("store")
		}
		if lines, e := w.results(s.ID); e != nil || len(lines) != 1 {
			t.Fatal(e)
		}
	}
	later := now.Add(15 * time.Minute)
	aws := w.due(later)
	if len(aws) != 2 {
		t.Fatal("cadence")
	}
	if _, code := w.apply(action{Op: "pause", ID: aws[0].ID, Revision: w.db.Book.Revision}, later); code != "" {
		t.Fatal(code)
	}
	for _, s := range aws {
		if w.finish(s, cloudMonth{}, invalidDelivery, later, later) != nil {
			t.Fatal("finish")
		}
	}
	if w.db.Sources[0].State != "paused" || len(w.db.Sources[1].History) != 1 || len(w.due(now.Add(time.Hour))) != 4 {
		t.Fatal("retention")
	}
}
