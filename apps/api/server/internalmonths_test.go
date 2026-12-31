package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestMonthlyFocusSettlement(t *testing.T) {
	w := intakeSetup(t)
	call := func(a actor, file, preview string) reply {
		body, _ := json.Marshal(monthInput{File: file, Preview: preview})
		return w.do("POST", "/api/v1/internal-months", string(body), func(r *http.Request) {
			r.Header.Set("Content-Type", "application/json")
			r.AddCookie(a.cookie)
			r.Header.Set(csrfHeader, a.csrf)
		})
	}
	file := monthExamples()["azure"]
	if call(w.m, file, "").status == 200 {
		t.Fatal("member")
	}
	if call(w.a, strings.Replace(file, "120.75", "999", 1), "").body["Status"] != "scope" {
		t.Fatal("modified demo")
	}
	p := call(w.a, file, "")
	if p.status != 200 || p.body["Status"] != "preview" {
		t.Fatalf("preview %d %v %v", p.status, p.body["code"], p.body["Status"])
	}
	var response monthAnswer
	if json.Unmarshal([]byte(p.raw), &response) != nil || response.Focus == nil || response.Focus.Matched != 3 || len(response.Focus.Partitions) != 1 || response.Focus.Partitions[0].Sum != "125.5" || response.Focus.Partitions[0].Unit != response.Line.Currency {
		t.Fatal("file query")
	}
	token := p.body["Preview"].(string)
	if call(w.a, file, "wrong").body["Status"] != "stale" {
		t.Fatal("stale")
	}
	if call(w.a, file, token).body["Status"] != "saved" {
		t.Fatal("save")
	}
	if call(w.a, file, token).body["Status"] != "existing" {
		t.Fatal("duplicate")
	}
	got := w.get(w.a, "/api/v1/internal-months")
	if got.status != 200 || !strings.Contains(got.raw, "sample-contract-01") || !strings.Contains(got.raw, "125.5") {
		t.Fatal("history")
	}
}
func TestMonthlySource(t *testing.T) {
	for name, body := range monthExamples() {
		file := strings.ReplaceAll(body, "sample-billing", "billing-test")
		src, issue := importMonth(file, false)
		if issue != "" || src.Provider != name || src.Amount != "125.5" || src.Rows != 3 {
			t.Fatal(name, issue, src.Amount)
		}
		for _, bad := range []string{strings.Replace(file, "USD", "EUR", 1), strings.Replace(file, "sample-acct-01", "other", 1), strings.Replace(file, "120.75", "", 1), strings.Replace(file, "-12-01", "-12-02", 1)} {
			if _, code := importMonth(bad, false); code == "" {
				t.Fatal("invalid accepted")
			}
		}
	}
}
