package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
)

type cloudTransport struct{}

func (cloudTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "bigquery.googleapis.com" {
		return nil, unsafeScope
	}
	data := `{"datasets":[{"datasetReference":{"projectId":"test-project","datasetId":"gcp_billing_immutable_AAAAAA_BBBBBB_CCCCCC_us"},"location":"US"}]}`
	if r.Method == "POST" {
		var req struct{ MaximumBytesBilled string }
		if json.NewDecoder(r.Body).Decode(&req) != nil || req.MaximumBytesBilled != "1073741824" {
			return nil, invalidDelivery
		}
		data = `{"jobComplete":true,"totalRows":"1","rows":[{"f":[{"v":"demo@example.com"},{"v":"AAAAAA-BBBBBB-CCCCCC"},{"v":"demo"},{"v":"USD"},{"v":"Compute"},{"v":"1.23"},{"v":"2"},{"v":"0"}]}]}`
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
}
func testCLI(ctx context.Context, name string, args ...string) ([]byte, error) {
	val := func(flag string) string {
		for i, k := range args {
			if k == flag && i+1 < len(args) {
				return args[i+1]
			}
		}
		return ""
	}
	row := "BillingAccountId,SubAccountId,ServiceName,BillingCurrency,BilledCost,BillingPeriodStart,BillingPeriodEnd,ChargePeriodStart,ChargePeriodEnd\n"
	for _, v := range []string{"1.24", "-1E-2"} {
		row += "ocid1.tenancy.test,sub,Compute,USD," + v + ",2027-01-01,2027-02-01,2027-01-01T00:00:00Z,2027-01-02T00:00:00Z\n"
	}
	folder := "export/20270101-20270131/run/"
	manifest := fmt.Sprintf(`{"exportConfig":{"resourceId":"/subscriptions/sub/providers/Microsoft.CostManagement/exports/export"},"blobCount":1,"blobs":[{"blobName":"%sreport.csv","byteCount":%d}]}`, folder, len(row))
	switch name + " " + args[0] {
	case "az account":
		return []byte(`{"id":"sub","tenantId":"tenant"}`), nil
	case "az ad":
		return []byte(`{"id":"demo"}`), nil
	case "az rest":
		return []byte(`{"value":[{"name":"export","properties":{"format":"Csv","definition":{"type":"FocusCost"},"deliveryInfo":{"destination":{"resourceId":"/subscriptions/sub/resourceGroups/rg/providers/Microsoft.Storage/storageAccounts/example","container":"cost"}}}}]}`), nil
	case "az storage":
		if args[2] == "list" {
			return []byte(fmt.Sprintf(`[{"name":"%smanifest.json","properties":{"etag":"m","lastModified":"2027-01-03T00:00:00Z","contentLength":%d}},{"name":"%sreport.csv","properties":{"etag":"r","contentLength":%d}}]`, folder, len(manifest), folder, len(row))), nil
		}
		if val("--if-match") == "m" {
			row = manifest
		}
		return nil, os.WriteFile(val("--file"), []byte(row), 0600)
	case "gcloud config":
		return []byte(`{"core":{"project":"test-project","account":"demo@example.com"}}`), nil
	case "gcloud auth":
		return []byte("fixture.eyJzdWIiOiIxMjMifQ.fixture"), nil
	case "gcloud projects":
		return []byte(`{"projectNumber":"123"}`), nil
	case "oci iam":
		return []byte(`{"data":[{"is-home-region":true,"region-name":"us-test-1"}]}`), nil
	case "oci os":
		if args[2] == "list" {
			return []byte(fmt.Sprintf(`{"data":[{"name":"FOCUS Reports/2027/01/report.csv","size":%d,"etag":"o"}]}`, len(row))), nil
		}
		return []byte(row), nil
	}
	return nil, invalidDelivery
}
func TestCloudSync(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	os.Mkdir(filepath.Join(dir, ".oci"), 0700)
	os.WriteFile(filepath.Join(dir, ".oci", "config"), []byte("[DEFAULT]\nuser=ocid1.user.demo\ntenancy=ocid1.tenancy.test\n"), 0600)
	old := http.DefaultTransport
	http.DefaultTransport = cloudTransport{}
	defer func() { http.DefaultTransport = old }()
	c := callCLI(testCLI)
	start := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, p := range []string{"azure", "gcp", "oci"} {
		choices, e := c.discover(context.Background(), p)
		if e != nil || len(choices) != 1 {
			t.Fatal(p, e)
		}
		pin := choices[0].fingerprint()
		if _, e = c.poll(dir, p, "different", start); e != unsafeScope {
			t.Fatal(p, e)
		}
		var original os.FileInfo
		for i := 0; i < 2; i++ {
			m, e := c.poll(dir, p, pin, start)
			if e != nil || m.Rows != 2 || len(m.Groups) != 1 {
				t.Fatal(p, e, m.Rows)
			}
			for _, v := range m.Groups {
				if v != "1.23" {
					t.Fatal(p, v)
				}
			}
			st, e := os.Stat(filepath.Join(dir, pin+"-2027-01.json"))
			if e != nil || st.Mode().Perm() != 0600 || i > 0 && !os.SameFile(original, st) {
				t.Fatal(p, e)
			}
			original = st
		}
	}
}

func TestUnassignedReplay(t *testing.T) {
	o := sampleOperator(t)
	d := o.last.delivery
	rows, e := focusread.Costs(context.Background(), d.req, d.result)
	if e != nil {
		t.Fatal(e)
	}
	x, e := checkpointOf(d, rows)
	if e != nil {
		t.Fatal(e)
	}
	for i, expect := range []string{"preview", "saved", "existing"} {
		if got, e := recordMonth(o.a.root, x, i != 0); e != nil || got != expect {
			t.Fatal(e, got)
		}
	}
	x.Amount = "13"
	if _, e = recordMonth(o.a.root, x, true); e == nil {
		t.Fatal("conflicting revision")
	}
}
