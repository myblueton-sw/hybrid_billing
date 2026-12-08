package focusread

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	testBucket  = "synthetic-export-bucket"
	testPrefix  = "focus"
	testExport  = "demo-export"
	testPeriod  = "2027-01"
	testAccount = "111122223333"
	testExec    = "20270102T000000Z-exec-0001"
)

type exportFile struct {
	key  string
	data []byte
}

type syntheticExport struct {
	manifestKey string
	manifest    []byte
	files       []exportFile
	rows        int
}

func fixtureRows(t *testing.T) (string, []string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "tests", "fixtures", "focus", "demo-1.2-2027-01.csv"))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(raw), "synthetic-account-a", testAccount)
	text = strings.ReplaceAll(text, "SyntheticProvider", "sample-provider-01")
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	return lines[0], lines[1:]
}

func gz(t *testing.T, text string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func buildExport(t *testing.T, execID string, rowCount int) syntheticExport {
	t.Helper()
	header, rows := fixtureRows(t)
	dataDir := dataPrefix(testPrefix, testExport, testPeriod) + execID + "/"
	parts := [][]string{rows[:2], rows[2:]}
	var ex syntheticExport
	var uris []string
	for i, part := range parts {
		key := dataDir + testExport + "-0000" + string(rune('1'+i)) + ".csv.gz"
		ex.files = append(ex.files, exportFile{key: key, data: gz(t, header+"\n"+strings.Join(part, "\n")+"\n")})
		uris = append(uris, "s3://"+testBucket+"/"+key)
		ex.rows += len(part)
	}
	if rowCount < 0 {
		rowCount = ex.rows
	}
	m := map[string]any{
		"executionId": execID,
		"exportArn":   "arn:aws:bcm-data-exports:us-east-1:" + testAccount + ":export/" + testExport + "-0000",
		"columns":     []map[string]string{{"name": "BilledCost", "type": "string"}},
		"dataFiles":   uris,
		"additionalInfo": map[string]any{
			"rowCount": rowCount,
		},
	}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	ex.manifestKey = manifestKey(testPrefix, testExport, testPeriod)
	ex.manifest = data
	return ex
}

func (ex syntheticExport) objects() map[string][]byte {
	out := map[string][]byte{ex.manifestKey: ex.manifest}
	for _, f := range ex.files {
		out[f.key] = f.data
	}
	return out
}

func writeExport(t *testing.T, root string, objects map[string][]byte) {
	t.Helper()
	for key, data := range objects {
		target := filepath.Join(root, filepath.FromSlash(key))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func testRequest(t *testing.T) Request {
	t.Helper()
	return Request{Workspace: "ws-demo", Connection: "conn-aws-01", Bucket: testBucket, Prefix: testPrefix, Export: testExport,
		Period: testPeriod, Downloads: t.TempDir(), LogKey: bytes.Repeat([]byte{7}, 32)}
}
