package appendjournal

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

type note struct {
	N    int    `json:"n"`
	Text string `json:"text"`
}

func opened(t *testing.T, dir string, max int64) (*Journal, []Entry) {
	t.Helper()
	j, entries, err := Open(Options{Dir: dir, Name: "connectors", MaxBytes: max})
	if err != nil {
		t.Fatal(err)
	}
	return j, entries
}

func written(t *testing.T, count int) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "j")
	j, entries := opened(t, dir, 1<<20)
	if len(entries) != 0 {
		t.Fatalf("a new journal has %d entries", len(entries))
	}
	for n := 1; n <= count; n++ {
		if err := j.Append("note", note{N: n, Text: "x"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := j.Close(); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestEntriesSurviveAReopen(t *testing.T) {
	dir := written(t, 5)
	j, entries := opened(t, dir, 1<<20)
	defer j.Close()
	if len(entries) != 5 {
		t.Fatalf("entries %d", len(entries))
	}
	for index, entry := range entries {
		var got note
		if err := json.Unmarshal(entry.Body, &got); err != nil || got.N != index+1 || entry.Kind != "note" || entry.Seq != uint64(index+1) {
			t.Errorf("entry %d: %+v %v", index, entry, err)
		}
	}
	if err := j.Append("note", note{N: 6}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Open(Options{Dir: dir, Name: "connectors", MaxBytes: 1 << 20}); !errors.Is(err, ErrLocked) {
		t.Errorf("a second open: %v", err)
	}
}

func TestAJournalThatDoesNotVerifyFailsClosed(t *testing.T) {
	file := func(dir string) string { return filepath.Join(dir, "connectors.jsonl") }
	for name, damage := range map[string]func(dir string){
		"a changed byte": func(dir string) {
			data, _ := os.ReadFile(file(dir))
			os.WriteFile(file(dir), bytes.Replace(data, []byte(`"n":2`), []byte(`"n":9`), 1), 0o600)
		},
		"a partial last line": func(dir string) {
			data, _ := os.ReadFile(file(dir))
			os.WriteFile(file(dir), data[:len(data)-5], 0o600)
		},
		"a missing last line": func(dir string) {
			data, _ := os.ReadFile(file(dir))
			lines := bytes.SplitAfter(data, []byte("\n"))
			os.WriteFile(file(dir), bytes.Join(lines[:len(lines)-2], nil), 0o600)
		},
		"a missing head": func(dir string) { os.Remove(filepath.Join(dir, "connectors.head")) },
		"a removed middle line": func(dir string) {
			data, _ := os.ReadFile(file(dir))
			lines := bytes.SplitAfter(data, []byte("\n"))
			os.WriteFile(file(dir), append(bytes.Join(lines[:1], nil), bytes.Join(lines[2:], nil)...), 0o600)
		},
		"a line that is not a record": func(dir string) {
			f, _ := os.OpenFile(file(dir), os.O_APPEND|os.O_WRONLY, 0o600)
			f.WriteString("{}\n")
			f.Close()
		},
		"an emptied journal": func(dir string) { os.WriteFile(file(dir), nil, 0o600) },
	} {
		dir := written(t, 4)
		damage(dir)
		if _, _, err := Open(Options{Dir: dir, Name: "connectors", MaxBytes: 1 << 20}); !errors.Is(err, ErrCorrupt) && !errors.Is(err, ErrTruncated) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestBoundsAndOptions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "j")
	j, _ := opened(t, dir, minBound)
	big := note{Text: string(bytes.Repeat([]byte("a"), 30000))}
	if err := j.Append("note", big); err != nil {
		t.Fatal(err)
	}
	if err := j.Append("note", big); err != nil {
		t.Fatal(err)
	}
	if err := j.Append("note", big); !errors.Is(err, ErrFull) {
		t.Errorf("an append beyond the bound: %v", err)
	}
	if err := j.Append("Bad Kind", note{}); !errors.Is(err, ErrInvalid) {
		t.Errorf("a kind that is text: %v", err)
	}
	if err := j.Append("note", func() {}); !errors.Is(err, ErrInvalid) {
		t.Errorf("a body that does not encode: %v", err)
	}
	if j.Size() <= 60000 {
		t.Errorf("size %d", j.Size())
	}
	j.Close()
	if err := j.Append("note", note{}); !errors.Is(err, ErrClosed) {
		t.Errorf("an append after close: %v", err)
	}
	wide := filepath.Join(t.TempDir(), "wide")
	k, _ := opened(t, wide, 1<<20)
	for n := 0; n < 3; n++ {
		k.Append("note", big)
	}
	k.Close()
	if _, _, err := Open(Options{Dir: wide, Name: "connectors", MaxBytes: minBound}); !errors.Is(err, ErrFull) {
		t.Errorf("a bound below the size: %v", err)
	}
	for name, o := range map[string]Options{"no dir": {Name: "x", MaxBytes: minBound}, "a name that is a path": {Dir: dir, Name: "../x", MaxBytes: minBound},
		"a bound too small": {Dir: dir, Name: "x", MaxBytes: minBound - 1}} {
		if _, _, err := Open(o); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if runtime.GOOS != "windows" {
		open := filepath.Join(t.TempDir(), "open")
		os.MkdirAll(open, 0o755)
		os.Chmod(open, 0o755)
		if _, _, err := Open(Options{Dir: open, Name: "x", MaxBytes: minBound}); !errors.Is(err, ErrUnsafe) {
			t.Errorf("a directory others can read: %v", err)
		}
	}
	var none *Journal
	if none.Close() != nil {
		t.Errorf("closing nothing")
	}
}

func TestPlainEntriesKeepTheirBytesAndMixWithEscapedOnes(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "j")
	j, _ := opened(t, dir, 1<<20)
	if err := j.Append("note", note{N: 1, Text: "<&>"}); err != nil {
		t.Fatal(err)
	}
	if err := j.AppendPlain("note", json.RawMessage(`{ "n": 2, "text": "<&>\"" }`)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []json.RawMessage{json.RawMessage(`{"n":`), nil} {
		if err := j.AppendPlain("note", bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if err := j.AppendPlain("Bad Kind", json.RawMessage(`{}`)); !errors.Is(err, ErrInvalid) {
		t.Errorf("kind: %v", err)
	}
	if err := j.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "connectors.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.Split(bytes.TrimSuffix(raw, []byte("\n")), []byte("\n"))
	if len(lines) != 2 || !bytes.Contains(lines[0], []byte(`\u003c\u0026\u003e`)) || !bytes.Contains(lines[1], []byte(`"body":{"n":2,"text":"<&>\""}`)) {
		t.Fatalf("lines %s", raw)
	}
	again, entries := opened(t, dir, 1<<20)
	defer again.Close()
	if len(entries) != 2 || string(entries[1].Body) != `{"n":2,"text":"<&>\""}` {
		t.Fatalf("entries %+v", entries)
	}
	var first note
	if err := json.Unmarshal(entries[0].Body, &first); err != nil || first.Text != "<&>" {
		t.Errorf("escaped entry %+v %v", first, err)
	}
}
