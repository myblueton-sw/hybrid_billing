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
