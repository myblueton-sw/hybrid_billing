package demoload

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
)

func TestTheSyntheticExportReadsCompleteWithTheManifestRowCount(t *testing.T) {
	d, err := BuildDataset(time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	f, _ := d.File("north-aws", d.Chargeable())
	raw := f.Raw
	fx, _ := parseFixture(raw)
	objects, err := AWSExport(raw, fx.label(), fx.rows, executionID(fx.period))
	if err != nil {
		t.Fatal(err)
	}
	if len(objects) != 2 {
		t.Fatalf("%d objects", len(objects))
	}
	var manifest struct {
		ExecutionID    string   `json:"executionId"`
		DataFiles      []string `json:"dataFiles"`
		AdditionalInfo struct {
			RowCount int `json:"rowCount"`
		} `json:"additionalInfo"`
	}
	if err := json.Unmarshal(objects["hb-demo/demo-export/metadata/BILLING_PERIOD=2027-01/demo-export-Manifest.json"], &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.AdditionalInfo.RowCount != f.Rows || fx.account != syntheticAccount || manifest.ExecutionID != "20270101T000000Z-hb-demo-0001" || len(manifest.DataFiles) != 1 {
		t.Fatalf("%+v", manifest)
	}
	key := strings.TrimPrefix(manifest.DataFiles[0], "s3://"+exportBucket+"/")
	zr, err := gzip.NewReader(bytes.NewReader(objects[key]))
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := io.ReadAll(zr)
	if !bytes.Equal(plain, raw) {
		t.Fatal("the data file is not the fixture")
	}
	source, downloads := t.TempDir(), t.TempDir()
	for name, data := range objects {
		target := filepath.Join(source, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	res, err := focusread.Read(context.Background(), focusread.Dir{Root: source}, focusread.Request{Workspace: "sample-workspace", Connection: "conn-1", Bucket: exportBucket,
		Prefix: exportPrefix, Export: exportName, Period: fx.label(), Downloads: downloads, LogKey: bytes.Repeat([]byte{7}, 32), Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now: func() time.Time { return time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC) }})
	if err != nil {
		t.Fatal(err)
	}
	if res.State != focusread.Complete || res.Rows != int64(f.Rows) || res.ExpectedRows != int64(f.Rows) || len(res.Files) != 1 || res.Document != "aws:demo-export:2027-01" {
		t.Fatalf("%+v", res)
	}
}

func TestTheReaderOutcomeStopsTheWaitOnlyForTheDemoPeriod(t *testing.T) {
	check := func(period, state, outcome, reason string) map[string]any {
		return map[string]any{"period": period, "state": state, "outcome": outcome, "reason": reason}
	}
	for _, c := range []struct {
		checks []any
		want   string
	}{
		{nil, ""},
		{[]any{check("2026-12", "failed", "", "read_failed")}, ""},
		{[]any{check("2027-01", "awaiting", "", "")}, ""},
		{[]any{check("2027-01", "complete", "held", "mapping_not_adopted")}, "held mapping_not_adopted"},
		{[]any{check("2027-01", "partial", "", "row_count"), check("2026-12", "awaiting", "", "")}, "partial row_count"},
		{[]any{check("2027-01", "failed", "", "not_configured"), check("2027-01", "awaiting", "", "")}, ""},
		{[]any{check("2027-01", "complete", "registered", "")}, ""},
	} {
		if got := stuck(map[string]any{"checks": c.checks}, "2027-01"); got != c.want {
			t.Errorf("%v: %q, want %q", c.checks, got, c.want)
		}
	}
}
