package sourcefile

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
	"time"
)

var start = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

type testClock struct{ at time.Time }

func (c *testClock) read() time.Time { return c.at }

func testLimits() Limits {
	return Limits{MaxSize: 4096, MaxRatio: 10, MaxExpanded: 16384, Entries: 16, Concurrent: 2, Refusals: 3, RefusalKeep: 30 * 24 * time.Hour,
		Rows: 1000, Cells: 5000, CellBytes: 64, SharedStrings: 100, SheetBytes: 16384}
}

func allowed(field string) bool { return field == "billed" || field == "currency" }

func expect() Expect { return Expect{WorkspaceID: "ws1", Layout: Records, Allow: allowed} }

func newChecker(t testing.TB, scanner Scanner, change func(*Limits)) (*Checker, *testClock) {
	t.Helper()
	limits := testLimits()
	if change != nil {
		change(&limits)
	}
	clock := &testClock{at: start}
	c, err := New(limits, scanner, clock.read)
	if err != nil {
		t.Fatal(err)
	}
	return c, clock
}

func sum(data []byte) string {
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

func refused(t testing.TB, c *Checker, data []byte, e Expect) Result {
	t.Helper()
	held, err := c.Check(bytes.NewReader(data), e)
	var refusal *RefusedError
	if !errors.As(err, &refusal) || !errors.Is(err, ErrRefused) || held != nil {
		t.Fatalf("expected a refusal: %v", err)
	}
	return refusal.Result
}

func passed(t testing.TB, c *Checker, data []byte, e Expect) Result {
	t.Helper()
	held, err := c.Check(bytes.NewReader(data), e)
	if err != nil {
		t.Fatalf("expected a pass: %v", err)
	}
	defer held.Wipe()
	return held.Result()
}

func hasReason(r Result, reason string) bool {
	for _, held := range r.Reasons {
		if held == reason {
			return true
		}
	}
	return false
}

func gzipped(t testing.TB, data []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	w := gzip.NewWriter(&out)
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func deflated(t testing.TB, data []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	w := zlib.NewWriter(&out)
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

type entry struct {
	name  string
	data  []byte
	flags uint16
}

func zipped(t testing.TB, entries ...entry) []byte {
	t.Helper()
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, e := range entries {
		header := &zip.FileHeader{Name: e.name, Method: zip.Deflate, Flags: e.flags}
		f, err := w.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(e.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func pdfWith(body string) []byte {
	return []byte("%PDF-1.7\n1 0 obj\n<< /Type /Catalog >>\nendobj\n" + body + "\ntrailer\n<< /Root 1 0 R >>\n%%EOF\n")
}

func pdfStream(dictionary string, content []byte) string {
	return "2 0 obj\n<< " + dictionary + " >>\nstream\n" + string(content) + "\nendstream\nendobj\n"
}
