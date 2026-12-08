package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
)

const (
	frAccount = "111122223333"
	frBucket  = "synthetic-export-bucket"
	frSecret  = "synthetic-installation-secret-value"
	frToken   = "synthetic-session-token-value"
)

type focusEnv struct {
	secrets, downloads, data, source string
}

func newFocusEnv(t *testing.T) focusEnv {
	t.Helper()
	base := t.TempDir()
	e := focusEnv{secrets: filepath.Join(base, "secrets"), downloads: filepath.Join(base, "downloads"), data: filepath.Join(base, "data"), source: filepath.Join(base, "source")}
	for _, d := range []string{e.secrets, e.downloads, e.source} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

func (e focusEnv) args(sub string, extra ...string) []string {
	return append([]string{sub, "--provider", "aws", "--workspace", "ws-demo", "--connection", "conn-aws-01", "--secrets-dir", e.secrets,
		"--downloads-dir", e.downloads, "--data", e.data}, extra...)
}

func syntheticObjects(t *testing.T) (map[string][]byte, []string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "tests", "fixtures", "focus", "demo-1.2-2027-01.csv"))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(raw), "synthetic-account-a", frAccount)
	text = strings.ReplaceAll(text, "SyntheticProvider", "sample-provider-01")
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	w.Write([]byte(text))
	w.Close()
	dataKey := "focus/demo-export/data/BILLING_PERIOD=2027-01/20270102T000000Z-exec-0001/demo-export-00001.csv.gz"
	manifest, err := json.Marshal(map[string]any{
		"executionId":    "20270102T000000Z-exec-0001",
		"exportArn":      "arn:aws:bcm-data-exports:us-east-1:" + frAccount + ":export/demo-export-0000",
		"dataFiles":      []string{"s3://" + frBucket + "/" + dataKey},
		"additionalInfo": map[string]any{"rowCount": 3},
	})
	if err != nil {
		t.Fatal(err)
	}
	return map[string][]byte{"focus/demo-export/metadata/BILLING_PERIOD=2027-01/demo-export-Manifest.json": manifest, dataKey: buf.Bytes()}, []string{dataKey}
}

func writeObjects(t *testing.T, root string, objects map[string][]byte) {
	t.Helper()
	for key, data := range objects {
		p := filepath.Join(root, filepath.FromSlash(key))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func runFocus(t *testing.T, args []string) (int, string, string) {
	t.Helper()
	var out, errs bytes.Buffer
	code := focusReadMain(args, &out, &errs)
	return code, out.String(), errs.String()
}

func initFocus(t *testing.T, e focusEnv) string {
	t.Helper()
	code, out, errs := runFocus(t, e.args("init", "--role-arn", "arn:aws:iam::"+frAccount+":role/hb-focus-reader", "--bucket", frBucket,
		"--region", "us-east-1", "--prefix", "focus", "--export", "demo-export"))
	if code != 0 {
		t.Fatalf("init %d %s", code, errs)
	}
	var res struct {
		ExternalID string `json:"external_id"`
		Credential string `json:"credential"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil || len(res.ExternalID) != 64 || !strings.HasPrefix(res.Credential, "cred-") {
		t.Fatalf("init output %q", out)
	}
	if strings.Contains(errs, res.ExternalID) {
		t.Fatal("init logged the external ID")
	}
	return res.ExternalID
}

func TestFocusReadLocalDirectoryComplete(t *testing.T) {
	e := newFocusEnv(t)
	externalID := initFocus(t, e)
	objects, keys := syntheticObjects(t)
	writeObjects(t, e.source, objects)
	code, out, errs := runFocus(t, e.args("read", "--period", "2027-01", "--source-dir", e.source))
	if code != 0 {
		t.Fatalf("read %d %s %s", code, out, errs)
	}
	var res focusread.Result
	if err := json.Unmarshal([]byte(out), &res); err != nil || res.State != focusread.Complete || res.Rows != 3 || len(res.Files) != 1 {
		t.Fatalf("%q %v", out, err)
	}
	local, err := os.ReadFile(filepath.Join(e.downloads, "ws-demo", "conn-aws-01", "aws_demo-export_2027-01", "1", "demo-export-00001.csv.gz"))
	sum := sha256.Sum256(objects[keys[0]])
	if err != nil || !bytes.Equal(local, objects[keys[0]]) || res.Files[0].SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("downloaded file differs: %v", err)
	}
	for _, secret := range []string{externalID, frAccount, frBucket} {
		if strings.Contains(out+errs, secret) {
			t.Fatalf("output contains %q", secret)
		}
	}
	if code, _, _ := runFocus(t, e.args("read", "--period", "2027-01", "--source-dir", e.source)); code != 0 {
		t.Fatalf("repeat %d", code)
	}
}

func TestFocusReadExitCodes(t *testing.T) {
	e := newFocusEnv(t)
	initFocus(t, e)
	if code, _, _ := runFocus(t, e.args("read", "--period", "2027-01", "--source-dir", e.source)); code != 3 {
		t.Fatalf("awaiting %d", code)
	}
	objects, keys := syntheticObjects(t)
	delete(objects, keys[0])
	writeObjects(t, e.source, objects)
	if code, _, _ := runFocus(t, e.args("read", "--period", "2027-01", "--source-dir", e.source)); code != 2 {
		t.Fatalf("partial %d", code)
	}
}

type cmdStub struct {
	mu       sync.Mutex
	objects  map[string][]byte
	deny     bool
	requests []string
}

func (s *cmdStub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.requests = append(s.requests, r.Method+" "+r.URL.Path)
	s.mu.Unlock()
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/":
		exp := time.Now().Add(15 * time.Minute).UTC().Format(time.RFC3339)
		io.WriteString(w, `<AssumeRoleResponse><AssumeRoleResult><Credentials><AccessKeyId>ASIASYNTHETIC0001</AccessKeyId><SecretAccessKey>synthetic-session-secret</SecretAccessKey><SessionToken>`+frToken+`</SessionToken><Expiration>`+exp+`</Expiration></Credentials></AssumeRoleResult></AssumeRoleResponse>`)
	case r.Method == http.MethodGet && r.URL.RawQuery == "" && strings.HasPrefix(r.URL.Path, "/focus/demo-export/"):
		if s.deny {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		data, ok := s.objects[strings.TrimPrefix(r.URL.Path, "/")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Write(data)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func withStub(t *testing.T, e focusEnv, stub *cmdStub) {
	t.Helper()
	srv := httptest.NewServer(stub)
	t.Cleanup(srv.Close)
	previous := focusStore
	t.Cleanup(func() { focusStore = previous })
	focusStore = func(conn focusread.Connection, key focusread.Credentials, proxy string) (focusread.Store, error) {
		return &focusread.S3{Client: srv.Client(), Bucket: conn.Bucket, Region: conn.Region, Endpoint: srv.URL, STSEndpoint: srv.URL,
			Key: key, RoleARN: conn.RoleARN, ExternalID: conn.ExternalID}, nil
	}
	dir := filepath.Join(e.secrets, "installation")
	body := `{"access_key_id":"AKIDSYNTHETIC00001","secret_access_key":"` + frSecret + `","created":"` + time.Now().UTC().Format("2006-01-02") + `"}`
	if err := os.WriteFile(filepath.Join(dir, "aws.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestFocusReadS3StubCompleteAndDenied(t *testing.T) {
	e := newFocusEnv(t)
	externalID := initFocus(t, e)
	objects, _ := syntheticObjects(t)
	stub := &cmdStub{objects: objects}
	withStub(t, e, stub)
	code, out, errs := runFocus(t, e.args("read", "--period", "2027-01"))
	if code != 0 {
		t.Fatalf("read %d %s %s", code, out, errs)
	}
	for _, r := range stub.requests {
		if r != "POST /" && !strings.HasPrefix(r, "GET /focus/demo-export/") {
			t.Fatalf("request outside the allow-list: %s", r)
		}
	}
	for _, secret := range []string{externalID, frSecret, frToken, "AKIDSYNTHETIC00001", frAccount, frBucket, "hb-focus-reader"} {
		if strings.Contains(out+errs, secret) {
			t.Fatalf("output contains %q", secret)
		}
	}
	stub.deny = true
	if code, _, _ := runFocus(t, e.args("read", "--period", "2027-02")); code != 4 {
		t.Fatalf("denied %d", code)
	}
}

func TestFocusReadRefusals(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	e := newFocusEnv(t)
	cases := map[string][]string{
		"no subcommand":       {},
		"unknown subcommand":  {"write"},
		"provider":            append(e.args("read", "--period", "2027-01"), "--provider", "azure"),
		"period":              e.args("read", "--period", "2027-1"),
		"not initialized":     e.args("read", "--period", "2027-01", "--source-dir", e.source),
		"secrets in repo":     append(e.args("init"), "--secrets-dir", wd),
		"downloads in repo":   append(e.args("init"), "--downloads-dir", wd),
		"downloads in data":   append(e.args("init"), "--data", filepath.Dir(e.downloads)),
		"broad workspace":     append(e.args("init"), "--workspace", "ws-admin"),
		"external id by flag": append(e.args("init"), "--external-id", "chosen"),
	}
	for name, args := range cases {
		if code, _, _ := runFocus(t, args); code != 1 {
			t.Fatalf("%s: exit %d", name, code)
		}
	}
	if _, err := os.Stat(filepath.Join(e.secrets, "ws-demo")); err == nil {
		t.Fatal("a refused start wrote to the secrets directory")
	}
}
