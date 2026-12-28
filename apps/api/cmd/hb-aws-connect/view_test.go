package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
)

type sampleStore map[string][]byte

func (s sampleStore) Get(ctx context.Context, k string) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(s[k])), nil
}

func sampleOperator(t *testing.T) *operator {
	account := "111122223333"
	arn := "arn:aws:bcm-data-exports:us-east-1:" + account + ":export/demo-export-0000"
	req := focusread.Request{Workspace: "ws-demo", Connection: "conn-aws-01", Bucket: "synthetic-export-bucket", Prefix: "focus", Export: "demo-export", Period: "2027-01", Downloads: t.TempDir(), LogKey: bytes.Repeat([]byte{7}, 32), ExpectedExportARN: arn, SubAccountID: account}
	id := "20270102T000000Z-exec-0001"
	file := "focus/demo-export/data/billing_period=2027-01/" + id + "/demo-export-00001.csv.gz"
	m, _ := json.Marshal(object{"executionId": id, "exportArn": arn, "dataFiles": []string{"s3://" + req.Bucket + "/" + file}, "additionalInfo": object{"rowCount": 2}, "columns": []object{{"name": "BilledCost", "type": "string"}}})
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	row := account + ",2027-01-01T00:00:00Z,2027-02-01T00:00:00Z,"
	io.WriteString(w, "SubAccountId,BillingPeriodStart,BillingPeriodEnd,ServiceName,BillingCurrency,BilledCost\n"+row+"Compute,USD,12.34\n"+row+"Storage,USD,0.01\n")
	w.Close()
	r, err := focusread.Read(context.Background(), sampleStore{"focus/demo-export/metadata/billing_period=2027-01/demo-export-Manifest.json": m, file: buf.Bytes()}, req)
	if err != nil || r.State != focusread.Complete {
		t.Fatal(err, r.State)
	}
	return &operator{a: &agent{root: t.TempDir(), account: account, name: req.Export}, viewing: true, last: status{State: "received", Rows: r.Rows, Files: 1, Revision: r.Revision, delivery: &delivery{req: req, result: r, at: time.Now()}}}
}

func TestPrivateView(t *testing.T) {
	o := sampleOperator(t)
	request := func(method, path, code, site string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader("code="+code))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Sec-Fetch-Site", site)
		r.Header.Set("Sec-Fetch-User", "?1")
		r.Header.Set("Origin", "http://"+host)
		w := httptest.NewRecorder()
		o.ServeHTTP(w, r)
		return w
	}
	for _, p := range []string{"/", "/costs", "/review"} {
		w := request("GET", p, "", "same-origin")
		if strings.Contains(w.Body.String(), "12.35") || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("private data")
		}
	}
	g := o.grant
	if g == nil || request("POST", "/costs", g.code, "cross-site").Code != 403 || request("POST", "/costs", "wrong", "same-origin").Code != 403 {
		t.Fatal("access")
	}
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- request("POST", "/costs", g.code, "same-origin") }()
	for i := 0; i < 100; i++ {
		o.mu.Lock()
		ready := g.reply != nil
		o.mu.Unlock()
		if ready {
			break
		}
		time.Sleep(time.Millisecond)
	}
	o.readApprovals(strings.NewReader(g.code + "\n"))
	w := <-done
	if w.Code != 200 || !strings.Contains(w.Body.String(), "12.35 USD") || request("POST", "/costs", g.code, "same-origin").Code != 403 {
		t.Fatal("one time view", w.Code)
	}
	request("GET", "/review", "", "same-origin")
	o.grant.until = time.Now().Add(-time.Second)
	if request("POST", "/costs", o.grant.code, "same-origin").Code != 403 {
		t.Fatal("expired")
	}
}
