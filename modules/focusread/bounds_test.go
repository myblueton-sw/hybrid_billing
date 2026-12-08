package focusread

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func gzipRepeat(t *testing.T, prefix string, b byte, n int) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		t.Fatal(err)
	}
	w.Write([]byte(prefix))
	chunk := bytes.Repeat([]byte{b}, 1<<20)
	for written := 0; written < n; written += len(chunk) {
		w.Write(chunk)
	}
	w.Close()
	return buf.Bytes()
}

func withFile(ex syntheticExport, data []byte) map[string][]byte {
	objects := ex.objects()
	objects[ex.files[0].key] = data
	return objects
}

func allocated(run func()) uint64 {
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	run()
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

func TestReadBoundsGzipBombWithoutNewline(t *testing.T) {
	ex := buildExport(t, testExec, -1)
	bomb := gzipRepeat(t, "", 'a', 64<<20)
	if len(bomb) > 1<<20 {
		t.Fatalf("bomb is %d bytes", len(bomb))
	}
	var res Result
	var err error
	alloc := allocated(func() { res, err = Read(context.Background(), &mapStore{objects: withFile(ex, bomb)}, testRequest(t)) })
	if err != nil || res.State != Partial || res.Problems[0].Reason != "too_large" {
		t.Fatalf("%+v %v", res, err)
	}
	if alloc > 32<<20 {
		t.Fatalf("allocated %d bytes for a bomb", alloc)
	}
}

func TestReadBoundsOverlongQuotedField(t *testing.T) {
	ex := buildExport(t, testExec, -1)
	field := gzipRepeat(t, "BilledCost\n\"", '\n', 4<<20)
	var res Result
	var err error
	alloc := allocated(func() { res, err = Read(context.Background(), &mapStore{objects: withFile(ex, field)}, testRequest(t)) })
	if err != nil || res.State != Partial || res.Problems[0].Reason != "too_large" {
		t.Fatalf("%+v %v", res, err)
	}
	if alloc > 32<<20 {
		t.Fatalf("allocated %d bytes for an over-long field", alloc)
	}
}

func TestReadBoundsUnpackedTotal(t *testing.T) {
	ex := buildExport(t, testExec, -1)
	lines := gzipRepeat(t, "", '\n', 2<<20)
	req := testRequest(t)
	req.MaxUnpacked = 1 << 20
	res, err := Read(context.Background(), &mapStore{objects: withFile(ex, lines)}, req)
	if err != nil || res.State != Partial || res.Problems[0].Reason != "too_large" {
		t.Fatalf("%+v %v", res, err)
	}
	req = testRequest(t)
	req.MaxUnpacked = 1 << 20
	res, err = Read(context.Background(), &mapStore{objects: ex.objects()}, req)
	if err != nil || res.State != Complete {
		t.Fatalf("files under the cap: %+v %v", res, err)
	}
}

func TestReadBoundsDeliveryTotal(t *testing.T) {
	ex := buildExport(t, testExec, -1)
	req := testRequest(t)
	req.MaxDelivery = int64(len(ex.files[0].data)) + 1
	res, err := Read(context.Background(), &mapStore{objects: ex.objects()}, req)
	if err != nil || res.State != Partial || len(res.Problems) != 1 || res.Problems[0].Reason != "too_large" || res.Problems[0].Name != "demo-export-00002.csv.gz" {
		t.Fatalf("%+v %v", res, err)
	}
	if len(res.Files) != 1 || res.Files[0].Kept {
		t.Fatalf("a held delivery reports a kept file: %+v", res.Files)
	}
	if _, err := os.Stat(filepath.Join(req.Downloads, filepath.FromSlash(res.Directory), res.Files[0].Name)); err == nil {
		t.Fatal("held file remains")
	}
}

type slowStore struct{ mapStore }

func (s *slowStore) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	if strings.Contains(key, "/data/") {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return s.mapStore.Get(ctx, key)
}

func TestReadFileTimeout(t *testing.T) {
	ex := buildExport(t, testExec, -1)
	req := testRequest(t)
	req.FileTimeout = 50 * time.Millisecond
	start := time.Now()
	if _, err := Read(context.Background(), &slowStore{mapStore{objects: ex.objects()}}, req); err == nil {
		t.Fatal("a stalled download was accepted")
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("timeout not applied")
	}
}

func TestReadKeptOnComplete(t *testing.T) {
	ex := buildExport(t, testExec, -1)
	res, err := Read(context.Background(), &mapStore{objects: ex.objects()}, testRequest(t))
	if err != nil || res.State != Complete || !res.Files[0].Kept || !res.Files[1].Kept {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestReservedIDs(t *testing.T) {
	if err := CheckID("workspace", "installation"); err == nil {
		t.Fatal("installation accepted")
	}
	if _, err := Init(InitRequest{Secrets: t.TempDir(), Workspace: "installation", Connection: "conn-aws-01"}); err == nil {
		t.Fatal("installation workspace accepted by init")
	}
}

func TestClientDoesNotDecompressStoredObjects(t *testing.T) {
	ex := buildExport(t, testExec, -1)
	stored := ex.files[0].data
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept-Encoding") != "" {
			t.Errorf("client asked for encoding %q", r.Header.Get("Accept-Encoding"))
		}
		if r.Method == http.MethodPost {
			io.WriteString(w, `<AssumeRoleResponse><AssumeRoleResult><Credentials><AccessKeyId>ASIASYNTHETIC0001</AccessKeyId><SecretAccessKey>s</SecretAccessKey><SessionToken>t</SessionToken><Expiration>`+time.Now().Add(time.Hour).UTC().Format(time.RFC3339)+`</Expiration></Credentials></AssumeRoleResult></AssumeRoleResponse>`)
			return
		}
		w.Header().Set("Content-Encoding", "gzip")
		w.Write(stored)
	}))
	defer srv.Close()
	client, err := NewClient("")
	if err != nil {
		t.Fatal(err)
	}
	client.Transport.(*http.Transport).DialContext = (&net.Dialer{}).DialContext
	store := &S3{Client: client, Bucket: testBucket, Region: "us-east-1", Endpoint: srv.URL, STSEndpoint: srv.URL,
		Key: Credentials{AccessKeyID: "AKIDSYNTHETIC00001", SecretAccessKey: "x"}, RoleARN: "arn:aws:iam::111122223333:role/r", ExternalID: "e"}
	body, err := store.Get(context.Background(), ex.files[0].key)
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	got, err := io.ReadAll(body)
	if err != nil || !bytes.Equal(got, stored) {
		t.Fatalf("stored bytes changed in transit: %v", err)
	}
}
