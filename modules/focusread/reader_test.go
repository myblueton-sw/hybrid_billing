package focusread

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type mapStore struct {
	objects map[string][]byte
	denied  map[string]bool
	after   func(key string, calls int)
	calls   map[string]int
}

func (m *mapStore) Get(_ context.Context, key string) (io.ReadCloser, error) {
	if m.calls == nil {
		m.calls = map[string]int{}
	}
	m.calls[key]++
	if m.after != nil {
		m.after(key, m.calls[key])
	}
	if m.denied[key] {
		return nil, ErrDenied
	}
	data, ok := m.objects[key]
	if !ok {
		return nil, ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func TestReadLocalDirectoryComplete(t *testing.T) {
	ex := buildExport(t, testExec, -1)
	root := t.TempDir()
	writeExport(t, root, ex.objects())
	req := testRequest(t)
	var logs bytes.Buffer
	req.Log = slog.New(slog.NewJSONHandler(&logs, nil))
	res, err := Read(context.Background(), Dir{Root: root}, req)
	if err != nil {
		t.Fatal(err)
	}
	if res.State != Complete || res.Revision != 1 || res.Rows != 3 || res.ExpectedRows != 3 || len(res.Files) != 2 {
		t.Fatalf("result %+v", res)
	}
	if res.Document != "aws:demo-export:2027-01" || res.Directory != "ws-demo/conn-aws-01/aws_demo-export_2027-01/1" {
		t.Fatalf("document %q directory %q", res.Document, res.Directory)
	}
	for i, f := range res.Files {
		sum := sha256.Sum256(ex.files[i].data)
		local, err := os.ReadFile(filepath.Join(req.Downloads, filepath.FromSlash(res.Directory), f.Name))
		if err != nil {
			t.Fatal(err)
		}
		if f.SHA256 != hex.EncodeToString(sum[:]) || !bytes.Equal(local, ex.files[i].data) {
			t.Fatalf("file %s digest or bytes differ from the export", f.Name)
		}
	}
	var record delivery
	data, err := os.ReadFile(filepath.Join(req.Downloads, filepath.FromSlash(res.Directory), deliveryName))
	if err != nil || json.Unmarshal(data, &record) != nil || record.State != Complete || record.ExecutionID != testExec {
		t.Fatalf("delivery record %s %v", data, err)
	}
	if strings.Contains(logs.String(), testAccount) || !strings.Contains(logs.String(), `"account":"acct:`) {
		t.Fatalf("log does not mask the account: %s", logs.String())
	}
	if !strings.HasPrefix(res.Account, "acct:") || len(res.Account) != 17 {
		t.Fatalf("account %q", res.Account)
	}
	if _, err := os.Stat(filepath.Join(req.Downloads, "ws-demo", "conn-aws-01", lockName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("lock file remains")
	}
}

func TestReadSameExecutionIsUnchangedAndNewExecutionIsNextRevision(t *testing.T) {
	ex := buildExport(t, testExec, -1)
	store := &mapStore{objects: ex.objects()}
	req := testRequest(t)
	first, err := Read(context.Background(), store, req)
	if err != nil || first.State != Complete {
		t.Fatalf("%+v %v", first, err)
	}
	again, err := Read(context.Background(), store, req)
	if err != nil || !again.Unchanged || again.Revision != 1 || again.State != Complete || again.Rows != 3 {
		t.Fatalf("%+v %v", again, err)
	}
	next := buildExport(t, "20270103T000000Z-exec-0002", -1)
	second, err := Read(context.Background(), &mapStore{objects: next.objects()}, req)
	if err != nil || second.Revision != 2 || second.Unchanged || second.State != Complete {
		t.Fatalf("%+v %v", second, err)
	}
	tampered := filepath.Join(req.Downloads, filepath.FromSlash(first.Directory), first.Files[0].Name)
	if err := os.WriteFile(tampered, []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	reread, err := Read(context.Background(), store, req)
	if err != nil || reread.Unchanged || reread.Revision != 1 || reread.State != Complete {
		t.Fatalf("a changed local file must be read again: %+v %v", reread, err)
	}
}

func TestReadAwaitingWhenManifestMissing(t *testing.T) {
	res, err := Read(context.Background(), Dir{Root: t.TempDir()}, testRequest(t))
	if err != nil || res.State != Awaiting || res.Revision != 0 || len(res.Files) != 0 {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestReadDeniedManifest(t *testing.T) {
	ex := buildExport(t, testExec, -1)
	store := &mapStore{objects: ex.objects(), denied: map[string]bool{ex.manifestKey: true}}
	res, err := Read(context.Background(), store, testRequest(t))
	if err != nil || res.State != Denied {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestReadDeniedDataFileWinsOverPartial(t *testing.T) {
	ex := buildExport(t, testExec, -1)
	objects := ex.objects()
	delete(objects, ex.files[0].key)
	store := &mapStore{objects: objects, denied: map[string]bool{ex.files[1].key: true}}
	req := testRequest(t)
	res, err := Read(context.Background(), store, req)
	if err != nil || res.State != Denied || len(res.Problems) != 2 {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestReadPartialWhenFileMissing(t *testing.T) {
	ex := buildExport(t, testExec, -1)
	objects := ex.objects()
	delete(objects, ex.files[1].key)
	req := testRequest(t)
	res, err := Read(context.Background(), &mapStore{objects: objects}, req)
	if err != nil || res.State != Partial || len(res.Problems) != 1 || res.Problems[0].Reason != "missing" {
		t.Fatalf("%+v %v", res, err)
	}
	entries, err := os.ReadDir(filepath.Join(req.Downloads, filepath.FromSlash(res.Directory)))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".csv.gz") {
			t.Fatalf("a held delivery keeps data file %s", e.Name())
		}
	}
	full, err := Read(context.Background(), &mapStore{objects: ex.objects()}, req)
	if err != nil || full.State != Complete || full.Revision != res.Revision {
		t.Fatalf("the completed delivery must reuse the revision: %+v %v", full, err)
	}
}

func TestReadPartialWhenRowCountDiffers(t *testing.T) {
	for _, count := range []int{2, 4} {
		ex := buildExport(t, testExec, count)
		res, err := Read(context.Background(), &mapStore{objects: ex.objects()}, testRequest(t))
		if err != nil || res.State != Partial || res.Rows != 3 || res.ExpectedRows != int64(count) {
			t.Fatalf("count %d: %+v %v", count, res, err)
		}
	}
}

func TestReadPartialWhenFileUnreadableOrTooLarge(t *testing.T) {
	ex := buildExport(t, testExec, -1)
	objects := ex.objects()
	objects[ex.files[0].key] = []byte("not gzip")
	res, err := Read(context.Background(), &mapStore{objects: objects}, testRequest(t))
	if err != nil || res.State != Partial || res.Problems[0].Reason != "unreadable" {
		t.Fatalf("%+v %v", res, err)
	}
	req := testRequest(t)
	req.MaxFileBytes = 10
	res, err = Read(context.Background(), &mapStore{objects: ex.objects()}, req)
	if err != nil || res.State != Partial || res.Problems[0].Reason != "too_large" {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestReadRefusesManifestOutsideScope(t *testing.T) {
	cases := map[string]func(m map[string]any){
		"other bucket": func(m map[string]any) {
			m["dataFiles"] = []string{"s3://other-bucket/focus/demo-export/data/BILLING_PERIOD=2027-01/x.csv.gz"}
		},
		"other period": func(m map[string]any) {
			m["dataFiles"] = []string{"s3://" + testBucket + "/focus/demo-export/data/BILLING_PERIOD=2027-02/x.csv.gz"}
		},
		"traversal": func(m map[string]any) {
			m["dataFiles"] = []string{"s3://" + testBucket + "/focus/demo-export/data/BILLING_PERIOD=2027-01/../../x.csv.gz"}
		},
		"parquet": func(m map[string]any) {
			m["dataFiles"] = []string{"s3://" + testBucket + "/focus/demo-export/data/BILLING_PERIOD=2027-01/x.snappy.parquet"}
		},
		"windows name": func(m map[string]any) {
			m["dataFiles"] = []string{"s3://" + testBucket + "/focus/demo-export/data/BILLING_PERIOD=2027-01/CON.csv.gz"}
		},
		"duplicate": func(m map[string]any) {
			m["dataFiles"] = []string{"s3://" + testBucket + "/focus/demo-export/data/BILLING_PERIOD=2027-01/a/x.csv.gz", "s3://" + testBucket + "/focus/demo-export/data/BILLING_PERIOD=2027-01/b/X.csv.gz"}
		},
		"no files":      func(m map[string]any) { m["dataFiles"] = []string{} },
		"no execution":  func(m map[string]any) { m["executionId"] = "" },
		"bad row count": func(m map[string]any) { m["additionalInfo"] = map[string]any{"rowCount": "three"} },
	}
	for name, mutate := range cases {
		ex := buildExport(t, testExec, -1)
		var m map[string]any
		if err := json.Unmarshal(ex.manifest, &m); err != nil {
			t.Fatal(err)
		}
		mutate(m)
		data, _ := json.Marshal(m)
		objects := ex.objects()
		objects[ex.manifestKey] = data
		req := testRequest(t)
		if _, err := Read(context.Background(), &mapStore{objects: objects}, req); err == nil {
			t.Fatalf("%s: accepted", name)
		}
		if _, err := os.Stat(filepath.Join(req.Downloads, "ws-demo", "conn-aws-01", "aws_demo-export_2027-01", "1")); err == nil {
			t.Fatalf("%s: created a revision", name)
		}
	}
}

func TestReadAbortsWhenManifestChanges(t *testing.T) {
	ex := buildExport(t, testExec, -1)
	objects := ex.objects()
	store := &mapStore{objects: objects}
	store.after = func(key string, calls int) {
		if key == ex.files[1].key {
			objects[ex.manifestKey] = append([]byte(nil), buildExport(t, "20270104T000000Z-exec-0003", -1).manifest...)
		}
	}
	req := testRequest(t)
	res, err := Read(context.Background(), store, req)
	if !errors.Is(err, ErrManifestChanged) {
		t.Fatalf("%+v %v", res, err)
	}
	if _, err := os.Stat(filepath.Join(req.Downloads, filepath.FromSlash(res.Directory))); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the aborted revision directory remains")
	}
}

func TestReadRefusesConcurrentRead(t *testing.T) {
	req := testRequest(t)
	dir := filepath.Join(req.Downloads, req.Workspace, req.Connection)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(req.Downloads, req.Workspace), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(req.Downloads, req.Workspace), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, lockName), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(context.Background(), Dir{Root: t.TempDir()}, req); err == nil || !strings.Contains(err.Error(), "another read") {
		t.Fatalf("%v", err)
	}
}

func TestReadRefusesInvalidRequest(t *testing.T) {
	mutations := []func(*Request){
		func(r *Request) { r.Workspace = "ws-admin" },
		func(r *Request) { r.Connection = "A" },
		func(r *Request) { r.Period = "2027-13" },
		func(r *Request) { r.Export = "bad/name" },
		func(r *Request) { r.Prefix = "../up" },
		func(r *Request) { r.Bucket = "Bad.Bucket" },
		func(r *Request) { r.LogKey = nil },
	}
	for i, mutate := range mutations {
		req := testRequest(t)
		mutate(&req)
		if _, err := Read(context.Background(), Dir{Root: t.TempDir()}, req); err == nil {
			t.Fatalf("mutation %d accepted", i)
		}
	}
}

func TestDirStoreRefusesEscapes(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.csv.gz"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if _, err := (Dir{Root: root}).Get(context.Background(), "link/secret.csv.gz"); !errors.Is(err, ErrDenied) {
		t.Fatalf("symlink escape: %v", err)
	}
	for _, key := range []string{"../x", "/abs", "a//b", `a\b`, ""} {
		if _, err := (Dir{Root: root}).Get(context.Background(), key); err == nil {
			t.Fatalf("key %q accepted", key)
		}
	}
	if _, err := (Dir{Root: root}).Get(context.Background(), "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
}

func TestReadRejectsChangedManifestForCompleteExecution(t *testing.T) {
	ex := buildExport(t, testExec, -1)
	store := &mapStore{objects: ex.objects()}
	req := testRequest(t)
	first, err := Read(context.Background(), store, req)
	if err != nil || first.State != Complete {
		t.Fatal(err)
	}
	store.objects[ex.manifestKey] = append(ex.manifest, ' ')
	if _, err = Read(context.Background(), store, req); !errors.Is(err, ErrManifestChanged) {
		t.Fatal(err)
	}
	store.objects[ex.manifestKey] = ex.manifest
	got, err := Read(context.Background(), store, req)
	if err != nil || !got.Unchanged || got.Revision != first.Revision {
		t.Fatalf("%+v %v", got, err)
	}
}
