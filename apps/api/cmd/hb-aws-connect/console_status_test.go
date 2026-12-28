package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
)

type statusTransport func(*http.Request) (*http.Response, error)

func (f statusTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestConsoleConnectionStatus(t *testing.T) {
	o := sampleOperator(t)
	o.a.console = true
	now := time.Now().UTC()
	d := o.last.delivery
	d.req.Period = now.Format("2006-01")
	d.req.Connection = "aws-focus"
	d.req.Workspace = "aws-" + o.a.account
	d.req.Downloads = filepath.Join(o.a.root, "downloads")
	dir := filepath.Join(o.a.root, "console")
	ledger := filepath.Join(d.req.Downloads, d.req.Workspace, d.req.Connection, focusread.ProviderAWS+"_"+d.req.Export+"_"+d.req.Period)
	for _, path := range []string{dir, ledger} {
		if e := os.MkdirAll(path, 0700); e != nil {
			t.Fatal(e)
		}
	}
	raw, _ := json.Marshal(object{"revisions": []object{{"revision": 1, "execution_id": d.result.ExecutionID}}})
	if e := os.WriteFile(filepath.Join(ledger, "ledger.json"), raw, 0600); e != nil {
		t.Fatal(e)
	}
	lines := []focusread.ServiceCost{{Service: "Demo", Currency: "USD", Amount: "12.35"}, {Currency: "USD", Amount: "12.35", Total: true}}
	if e := focusread.PublishConsole(dir, "workspace", d.req, d.result, lines, now); e != nil {
		t.Fatal(e)
	}
	summary, e := focusread.ReadConsole(dir, "workspace", o.a.account, now)
	if e != nil {
		t.Fatal(e)
	}
	prior := ownerReader
	defer func() { ownerReader = prior }()
	code := 200
	ownerReader = &http.Client{Transport: statusTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "http://127.0.0.1:8863/api/owner/costs" || len(r.Cookies()) != 2 || r.Header.Get("Authorization") != "" {
			t.Fatal("unexpected forwarding")
		}
		b, _ := json.Marshal(object{"classification": "verified-aws-month", "aws_costs": summary})
		return &http.Response{StatusCode: code, Body: io.NopCloser(bytes.NewReader(b))}, nil
	})}
	path := "/api/owner/connection"
	check := func(site string, want int) {
		r := httptest.NewRequest("GET", "http://"+host+path, nil)
		r.Header.Set("Sec-Fetch-Site", site)
		r.Header.Set("X-HB-Local-Client", "1")
		r.Header.Set("X-CSRF-Token", "fixture")
		r.Header.Set("Authorization", "excluded")
		r.Header.Set("Cookie", "hb_owner=owner; hb_session=sample; other=exclude")
		w := httptest.NewRecorder()
		o.ServeHTTP(w, r)
		if w.Code != want || w.Header().Get("Cache-Control") != "no-store" || bytes.Contains(w.Body.Bytes(), []byte(o.a.account)) || path == "/api/owner/connection" && bytes.Contains(w.Body.Bytes(), []byte("12.35")) {
			t.Fatal("response", w.Code, want)
		}
		if want != 200 && w.Body.String() != "{}" {
			t.Fatal("metadata disclosed")
		}
		if want == 200 && path == "/api/owner/months" {
			var data struct{ Months []monthEntry }
			if json.Unmarshal(w.Body.Bytes(), &data) != nil || len(data.Months) != 2 || data.Months[0].Costs.Services[0].Amount != "12.35" || data.Months[1].Costs != nil || data.Months[1].State != "waiting" {
				t.Fatal("incorrect months")
			}
			return
		}
		if want == 200 {
			var s connectionState
			if json.Unmarshal(w.Body.Bytes(), &s) != nil || s.AccountSuffix != "3333" || s.Files != 1 || s.Rows != 2 {
				t.Fatal("missing metadata")
			}
		}
	}
	check("same-origin", 200)
	check("cross-site", 403)
	path = "/api/owner/months"
	o.last.history = []monthEntry{{priorMonths(now, "")[0], "waiting", nil}}
	d.at = now.Add(-time.Minute)
	check("same-origin", 503)
	d.at = now
	check("same-origin", 200)
	check("cross-site", 403)
	code = 403
	check("same-origin", 403)
	code = 200
	summary.Rows++
	check("same-origin", 503)
	summary.Rows--
	o.a.account = "111122224444"
	check("same-origin", 503)
}

func TestConsolePriorMonths(t *testing.T) {
	now := time.Date(2027, 1, 31, 0, 0, 0, 0, time.UTC)
	m := priorMonths(now, "2026-10,2026-11,2026-12")
	if len(m) != 3 || m[0] != "2026-12" || m[1] != "2026-10" || m[2] != "2026-11" {
		t.Fatal(m)
	}
	for _, bad := range []string{"2027-01", "2026-13", "2026-10,2026-10"} {
		if priorMonths(now, bad) != nil {
			t.Fatal(bad)
		}
	}
}
