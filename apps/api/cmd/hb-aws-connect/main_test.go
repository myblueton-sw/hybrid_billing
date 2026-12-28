package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestScopedExportAndReader(t *testing.T) {
	a := agent{account: "111122223333", name: "hb-focus-test", principal: "arn:aws:iam::111122223333:user/test", id: "private-value"}
	var stack struct {
		Resources map[string]struct{ Properties struct{ Export exportView } }
	}
	body := a.template()
	body = strings.ReplaceAll(body, `{"Ref":"Store"}`, `"expected"`)
	if err := json.Unmarshal([]byte(body), &stack); err != nil {
		t.Fatal(err)
	}
	e := stack.Resources["Costs"].Properties.Export
	if strings.Contains(body, a.id) || strings.Contains(body, "s3:*") || !strings.Contains(body, "sts:ExternalId") || !strings.HasSuffix(e.DataQuery.QueryStatement, "WHERE SubAccountId = '111122223333'") {
		t.Fatal("unsafe template")
	}
	e.ExportArn = "expected"
	e.DestinationConfigurations.S3Destination.S3Bucket = "expected"
	if !a.matches(e, "expected", "expected") || a.matches(e, "other", "expected") || a.matches(e, "expected", "other") {
		t.Fatal("scope")
	}
	e.DataQuery.QueryStatement = "SELECT * FROM FOCUS_1_2_AWS"
	if a.matches(e, "expected", "expected") {
		t.Fatal("unfiltered query")
	}
}

func TestOperatorBoundary(t *testing.T) {
	o := operator{a: &agent{account: "111122223333"}, last: status{State: "ready"}, allowed: true, wake: make(chan bool, 1)}
	for _, tc := range []struct {
		origin string
		want   int
	}{{"https://example.com", 403}, {"http://" + host, 303}, {"http://" + host, 409}} {
		r := httptest.NewRequest("POST", "http://"+host+"/deploy", nil)
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		r.Header.Set("Sec-Fetch-User", "?1")
		w := httptest.NewRecorder()
		o.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatal(w.Code)
		}
	}
	for _, l := range []string{"ko", "ar", "en"} {
		w := httptest.NewRecorder()
		o.ServeHTTP(w, httptest.NewRequest("GET", "http://"+host+"/?lang="+l, nil))
		if strings.Contains(w.Body.String(), o.a.account) || !strings.Contains(w.Body.String(), messages[l].Title) {
			t.Fatal(l)
		}
	}
}
