package focusread

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	stubKeyID    = "AKIDSYNTHETIC00001"
	stubSecret   = "synthetic-installation-secret-value"
	stubExternal = "synthetic-external-id-0123456789"
	stubToken    = "synthetic-session-token-value"
	stubRole     = "arn:aws:iam::111122223333:role/hb-focus-reader"
)

type s3Stub struct {
	t          *testing.T
	objects    map[string][]byte
	denyAll    bool
	denySTS    bool
	mu         sync.Mutex
	violations []string
	requests   []string
}

func (s *s3Stub) violation(format string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.violations = append(s.violations, format)
}

func (s *s3Stub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.requests = append(s.requests, r.Method+" "+r.URL.EscapedPath())
	s.mu.Unlock()
	auth := r.Header.Get("Authorization")
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/":
		body, _ := io.ReadAll(r.Body)
		form, err := url.ParseQuery(string(body))
		if err != nil || form.Get("Action") != "AssumeRole" || form.Get("RoleArn") != stubRole || form.Get("ExternalId") != stubExternal {
			s.violation("sts form " + string(body))
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if !strings.Contains(auth, "Credential="+stubKeyID+"/") || !strings.Contains(auth, "/us-east-1/sts/aws4_request") || r.Header.Get("X-Amz-Security-Token") != "" {
			s.violation("sts signing")
		}
		if s.denySTS {
			w.WriteHeader(http.StatusForbidden)
			io.WriteString(w, "<ErrorResponse><Error><Code>AccessDenied</Code></Error></ErrorResponse>")
			return
		}
		exp := time.Now().Add(15 * time.Minute).UTC().Format(time.RFC3339)
		io.WriteString(w, `<AssumeRoleResponse><AssumeRoleResult><Credentials><AccessKeyId>ASIASYNTHETIC0001</AccessKeyId><SecretAccessKey>synthetic-session-secret</SecretAccessKey><SessionToken>`+stubToken+`</SessionToken><Expiration>`+exp+`</Expiration></Credentials></AssumeRoleResult></AssumeRoleResponse>`)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/"+testPrefix+"/"+testExport+"/"):
		if r.URL.RawQuery != "" || r.Header.Get("X-Amz-Security-Token") != stubToken || !strings.Contains(auth, "Credential=ASIASYNTHETIC0001/") || !strings.Contains(auth, "/us-east-1/s3/aws4_request") {
			s.violation("s3 signing for " + r.URL.Path)
		}
		if !strings.Contains(r.URL.EscapedPath(), "BILLING_PERIOD%3D") {
			s.violation("unescaped key " + r.URL.EscapedPath())
		}
		if s.denyAll {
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
		s.violation("method or path outside the allow-list: " + r.Method + " " + r.URL.Path)
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func stubStore(t *testing.T, stub *s3Stub) *S3 {
	t.Helper()
	srv := httptest.NewServer(stub)
	t.Cleanup(srv.Close)
	client := srv.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &S3{Client: client, Bucket: testBucket, Region: "us-east-1", Endpoint: srv.URL, STSEndpoint: srv.URL,
		Key: Credentials{AccessKeyID: stubKeyID, SecretAccessKey: stubSecret}, RoleARN: stubRole, ExternalID: stubExternal}
}

func TestS3StubCompleteUsesOnlyAllowedRequests(t *testing.T) {
	ex := buildExport(t, testExec, -1)
	stub := &s3Stub{t: t, objects: ex.objects()}
	store := stubStore(t, stub)
	req := testRequest(t)
	var logs bytes.Buffer
	req.Log = slog.New(slog.NewJSONHandler(&logs, nil))
	res, err := Read(context.Background(), store, req)
	if err != nil || res.State != Complete || res.Rows != 3 {
		t.Fatalf("%+v %v", res, err)
	}
	if len(stub.violations) > 0 {
		t.Fatalf("violations %v", stub.violations)
	}
	if len(stub.requests) != 5 || stub.requests[0] != "POST /" {
		t.Fatalf("requests %v", stub.requests)
	}
	for _, secret := range []string{stubSecret, stubToken, stubExternal, "synthetic-session-secret", stubKeyID, testAccount, stubRole, testBucket} {
		if strings.Contains(logs.String(), secret) {
			t.Fatalf("log contains %q: %s", secret, logs.String())
		}
	}
}

func TestS3StubAwaitingAndDenied(t *testing.T) {
	res, err := Read(context.Background(), stubStore(t, &s3Stub{t: t, objects: map[string][]byte{}}), testRequest(t))
	if err != nil || res.State != Awaiting {
		t.Fatalf("%+v %v", res, err)
	}
	ex := buildExport(t, testExec, -1)
	res, err = Read(context.Background(), stubStore(t, &s3Stub{t: t, objects: ex.objects(), denyAll: true}), testRequest(t))
	if err != nil || res.State != Denied {
		t.Fatalf("%+v %v", res, err)
	}
	stub := &s3Stub{t: t, objects: ex.objects(), denySTS: true}
	res, err = Read(context.Background(), stubStore(t, stub), testRequest(t))
	if err != nil || res.State != Denied || len(stub.requests) != 1 {
		t.Fatalf("%+v %v %v", res, err, stub.requests)
	}
}

func TestS3StubPartial(t *testing.T) {
	ex := buildExport(t, testExec, -1)
	objects := ex.objects()
	delete(objects, ex.files[0].key)
	res, err := Read(context.Background(), stubStore(t, &s3Stub{t: t, objects: objects}), testRequest(t))
	if err != nil || res.State != Partial || res.Problems[0].Reason != "missing" {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestS3ServerErrorIsNotADeliveryState(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusInternalServerError) }))
	defer srv.Close()
	store := &S3{Client: srv.Client(), Bucket: testBucket, Region: "us-east-1", Endpoint: srv.URL, STSEndpoint: srv.URL,
		Key: Credentials{AccessKeyID: stubKeyID, SecretAccessKey: stubSecret}, RoleARN: stubRole, ExternalID: stubExternal}
	_, err := Read(context.Background(), store, testRequest(t))
	if err == nil || strings.Contains(err.Error(), stubSecret) {
		t.Fatalf("%v", err)
	}
}

func TestNewClientRefusesPrivateAddressesAndRedirects(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	client, err := NewClient("")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Get(srv.URL); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Fatalf("loopback dial allowed: %v", err)
	}
	for _, bad := range []string{"ftp://proxy:21", "http://user:pass@proxy:8080", "::"} {
		if _, err := NewClient(bad); err == nil {
			t.Fatalf("proxy %q accepted", bad)
		}
	}
	redirect := httptest.NewServer(http.RedirectHandler("http://example.invalid/", http.StatusFound))
	defer redirect.Close()
	proxied, err := NewClient("http://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	proxied.Transport.(*http.Transport).Proxy = nil
	if _, err := proxied.Get(redirect.URL); err == nil || !strings.Contains(err.Error(), "redirect refused") {
		t.Fatalf("redirect followed: %v", err)
	}
}
