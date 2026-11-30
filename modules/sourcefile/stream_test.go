package sourcefile

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/intake"
)

const clean = "billed,currency\n1.50,USD\n2,EUR\n"

func TestAPassingFileIsCommittedOnlyWithItsDigest(t *testing.T) {
	c, _ := newChecker(t, Synthetic{}, nil)
	held, err := c.Check(strings.NewReader(clean), expect())
	if err != nil {
		t.Fatal(err)
	}
	got := held.Result()
	want := Result{Digest: sum([]byte(clean)), Size: int64(len(clean)), Expanded: int64(len(clean)), Format: CSV, Scan: intake.Passed, Syntax: intake.Passed, Bodies: intake.Passed}
	if !reflect.DeepEqual(got, want) || !got.Passed() {
		t.Fatalf("result %+v", got)
	}
	var kept []byte
	if err := held.Commit(func(body []byte) (string, error) { kept = append([]byte(nil), body...); return sum(body), nil }); err != nil || string(kept) != clean {
		t.Fatalf("commit %v %q", err, kept)
	}
	held, _ = c.Check(strings.NewReader(clean), expect())
	if err := held.Commit(func(body []byte) (string, error) { return sum([]byte("other")), nil }); err != ErrDigest {
		t.Errorf("a different kept digest: %v", err)
	}
	held, _ = c.Check(strings.NewReader(clean), expect())
	failure := errors.New("store down")
	if err := held.Commit(func([]byte) (string, error) { return "", failure }); err != failure {
		t.Errorf("a failing keep: %v", err)
	}
	held, _ = c.Check(strings.NewReader(clean), expect())
	if err := held.Commit(nil); err != ErrInvalid {
		t.Errorf("no keep: %v", err)
	}
	if len(c.slots) != 0 {
		t.Errorf("slots still held: %d", len(c.slots))
	}
}

func TestMalformedChecksAreRefused(t *testing.T) {
	if _, err := New(Limits{}, nil, time.Now); err != ErrInvalid {
		t.Error(err)
	}
	for index, change := range []func(*Limits){
		func(l *Limits) { l.MaxSize = 0 }, func(l *Limits) { l.MaxRatio = 0 }, func(l *Limits) { l.MaxExpanded = l.MaxSize - 1 }, func(l *Limits) { l.Entries = 0 },
		func(l *Limits) { l.Concurrent = 0 }, func(l *Limits) { l.Refusals = 0 }, func(l *Limits) { l.RefusalKeep = 0 },
	} {
		limits := testLimits()
		change(&limits)
		if _, err := New(limits, nil, time.Now); err != ErrInvalid {
			t.Errorf("limit %d: %v", index, err)
		}
	}
	if _, err := New(testLimits(), nil, nil); err != ErrInvalid {
		t.Error(err)
	}
	c, _ := newChecker(t, Synthetic{}, nil)
	for name, e := range map[string]Expect{
		"workspace": {Layout: Records, Allow: allowed}, "layout": {WorkspaceID: "ws1", Allow: allowed}, "allow": {WorkspaceID: "ws1", Layout: Records},
	} {
		if _, err := c.Check(strings.NewReader(clean), e); err != ErrInvalid {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := c.Check(nil, expect()); err != ErrInvalid {
		t.Error(err)
	}
	var missing *Checker
	if _, err := missing.Check(strings.NewReader(clean), expect()); err != ErrInvalid || missing.Scanning() || missing.Refusals("ws1") != nil {
		t.Error(err)
	}
}

func TestSizeLimitIsExact(t *testing.T) {
	c, _ := newChecker(t, Synthetic{}, func(l *Limits) { l.MaxSize = int64(len(clean)) })
	passed(t, c, []byte(clean), expect())
	got := refused(t, c, []byte(clean+"3,USD\n"), expect())
	if !reflect.DeepEqual(got.Reasons, []string{FieldsNotChecked, TooLarge}) || got.Bodies != intake.NotRun || got.Scan != intake.NotRun || got.Syntax != intake.NotRun || got.Digest != "" || got.Size != int64(len(clean))+1 {
		t.Errorf("too large %+v", got)
	}
}

func TestRatioAndExpandedLimits(t *testing.T) {
	big := "billed,currency\n" + strings.Repeat("1,USD\n", 600)
	c, _ := newChecker(t, Synthetic{}, nil)
	packed := gzipped(t, []byte(big))
	if int64(len(big)) <= int64(len(packed))*10 {
		got := passed(t, c, packed, expect())
		t.Fatalf("fixture compresses too little: %+v", got)
	}
	if got := refused(t, c, packed, expect()); !hasReason(got, RatioExceeded) || got.Format != Gzip {
		t.Errorf("ratio %+v", got)
	}
	c, _ = newChecker(t, Synthetic{}, func(l *Limits) { l.MaxRatio = 1000 })
	got := passed(t, c, packed, expect())
	if got.Expanded != int64(len(big)) || got.Size != int64(len(packed)) || got.Format != Gzip {
		t.Errorf("expanded %+v", got)
	}
	c, _ = newChecker(t, Synthetic{}, func(l *Limits) { l.MaxSize, l.MaxRatio, l.MaxExpanded = 1024, 1000, int64(len(big))-1 })
	if got := refused(t, c, packed, expect()); !hasReason(got, RatioExceeded) {
		t.Errorf("expanded cap %+v", got)
	}
	c, _ = newChecker(t, Synthetic{}, func(l *Limits) { l.MaxRatio = 1000 })
	inZip := zipped(t, entry{name: "a.csv", data: []byte(big)})
	if got := passed(t, c, inZip, expect()); got.Format != Zip || got.Expanded != int64(len(big)) {
		t.Errorf("zip %+v", got)
	}
	c, _ = newChecker(t, Synthetic{}, nil)
	if got := refused(t, c, inZip, expect()); !hasReason(got, RatioExceeded) {
		t.Errorf("zip ratio %+v", got)
	}
}

func TestArchivesAreRefusedWhenNestedEncryptedOrTraversing(t *testing.T) {
	c, _ := newChecker(t, Synthetic{}, func(l *Limits) { l.MaxRatio = 1000 })
	cases := map[string]struct {
		data   []byte
		reason string
	}{
		"gzip in gzip":   {gzipped(t, gzipped(t, []byte(clean))), NestedArchive},
		"zip in gzip":    {gzipped(t, zipped(t, entry{name: "a.csv", data: []byte(clean)})), NestedArchive},
		"zip in zip":     {zipped(t, entry{name: "inner.zip", data: zipped(t, entry{name: "a.csv", data: []byte(clean)})}), NestedArchive},
		"named archive":  {zipped(t, entry{name: "inner.gz", data: []byte(clean)}), NestedArchive},
		"hidden archive": {zipped(t, entry{name: "a.csv", data: gzipped(t, []byte(clean))}), NestedArchive},
		"encrypted":      {zipped(t, entry{name: "a.csv", data: []byte(clean), flags: 1}), EncryptedArchive},
		"parent path":    {zipped(t, entry{name: "../a.csv", data: []byte(clean)}), PathTraversal},
		"absolute path":  {zipped(t, entry{name: "/etc/a.csv", data: []byte(clean)}), PathTraversal},
		"backslash path": {zipped(t, entry{name: "..\\a.csv", data: []byte(clean)}), PathTraversal},
		"broken gzip":    {[]byte{0x1f, 0x8b, 0x08, 0, 0, 0}, UnreadableArchive},
		"broken zip":     {[]byte("PK\x03\x04broken"), UnreadableArchive},
		"unknown":        {[]byte{0, 1, 2, 3}, UnknownFormat},
	}
	for name, test := range cases {
		got := refused(t, c, test.data, expect())
		if !hasReason(got, test.reason) || got.Syntax != intake.Failed {
			t.Errorf("%s: %+v", name, got)
		}
	}
	many := []entry{}
	for index := 0; index < 17; index++ {
		many = append(many, entry{name: fmt.Sprintf("a%d.csv", index), data: []byte(clean)})
	}
	if got := refused(t, c, zipped(t, many...), expect()); !hasReason(got, ArchiveEntries) {
		t.Errorf("entries %+v", got)
	}
	if got := passed(t, c, zipped(t, entry{name: "dir/", data: nil}, entry{name: "dir/a.csv", data: []byte(clean)}), expect()); got.Format != Zip {
		t.Errorf("a directory entry %+v", got)
	}
}

func TestTheMappingIsTheAllowlist(t *testing.T) {
	c, _ := newChecker(t, Synthetic{}, nil)
	got := refused(t, c, []byte("billed,currency,note\n1,USD,SENTINEL-VALUE\n"), expect())
	if got.Bodies != intake.Failed || !reflect.DeepEqual(got.Fields, []string{"note"}) || !hasReason(got, UnexpectedField) {
		t.Errorf("csv %+v", got)
	}
	records := `[{"billed":"1","currency":"USD","zeta":"w"},{"billed":"2","currency":"USD","zeta":"x","alpha":"y"}]`
	if got := refused(t, c, []byte(records), expect()); !reflect.DeepEqual(got.Fields, []string{"alpha", "zeta"}) {
		t.Errorf("records %+v", got)
	}
	passed(t, c, []byte(`[{"billed":"1","currency":"USD"}]`), expect())
	cells := Expect{WorkspaceID: "ws1", Layout: Cells, Allow: allowed}
	passed(t, c, []byte(`[{"Key":"k1","Cells":[{"Name":"billed","Text":"1","Null":false},{"Name":"currency","Text":"USD","Null":false}]}]`), cells)
	if got := refused(t, c, []byte(`[{"Key":"k1","Cells":[{"Name":"note","Text":"x","Null":false}]}]`), cells); !reflect.DeepEqual(got.Fields, []string{"note"}) {
		t.Errorf("cells %+v", got)
	}
	for name, test := range map[string]struct {
		data   string
		layout Layout
	}{
		"cells key": {`[{"Key":"k1","Extra":1,"Cells":[]}]`, Cells}, "cells twice": {`[{"Key":"k1","Cells":[{"Name":"billed","Text":"1","Null":false},{"Name":"billed","Text":"2","Null":false}]}]`, Cells}, "trailing": {`[{"billed":"1"}] []`, Records}, "empty": {`[]`, Records},
		"broken": {`[{"billed":`, Records}, "object line": {"{\"billed\":\"1\"}\n[1]", Records}, "nested": {`{"billed":{"x":1}}`, Records}, "cells object": {`{"Key":"k"}`, Cells}, "csv quote": {"billed,currency\n\"1,USD\n", Records},
		"csv header": {"billed,billed\n1,2\n", Records}, "csv blank": {"billed,\n1,2\n", Records}, "csv width": {"billed,currency\n1\n", Records},
	} {
		e := expect()
		e.Layout = test.layout
		if got := refused(t, c, []byte(test.data), e); got.Syntax != intake.Failed || !hasReason(got, SyntaxInvalid) {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestAntivirusDecidesScan(t *testing.T) {
	c, _ := newChecker(t, nil, nil)
	if c.Scanning() {
		t.Error("no scanner reports scanning")
	}
	if got := refused(t, c, []byte(clean), expect()); got.Scan != intake.NotRun || !reflect.DeepEqual(got.Reasons, []string{ScanNotRun}) {
		t.Errorf("no scanner %+v", got)
	}
	c, _ = newChecker(t, Synthetic{}, func(l *Limits) { l.MaxRatio = 1000 })
	infected := "billed,currency\n1," + SyntheticSignature + "\n"
	for name, data := range map[string][]byte{"plain": []byte(infected), "gzip": gzipped(t, []byte(infected)), "zip": zipped(t, entry{name: "a.csv", data: []byte(infected)})} {
		if got := refused(t, c, data, expect()); got.Scan != intake.Failed || !hasReason(got, ScanInfected) {
			t.Errorf("%s: %+v", name, got)
		}
	}
	var packed bytes.Buffer
	w := gzip.NewWriter(&packed)
	w.Comment = SyntheticSignature
	w.Write([]byte(clean))
	w.Close()
	if got := refused(t, c, packed.Bytes(), expect()); !hasReason(got, ScanInfected) {
		t.Errorf("a signature in the gzip header %+v", got)
	}
	second := append(gzipped(t, []byte(clean)), gzipped(t, []byte("billed,currency\n1,"+SyntheticSignature+"\n"))...)
	if got := refused(t, c, second, expect()); !hasReason(got, ScanInfected) {
		t.Errorf("a second gzip member %+v", got)
	}
	c, _ = newChecker(t, brokenScanner{}, nil)
	if got := refused(t, c, []byte(clean), expect()); got.Scan != intake.NotRun || !hasReason(got, ScanUnavailable) {
		t.Errorf("a failing scanner %+v", got)
	}
	c, _ = newChecker(t, oddScanner{}, nil)
	if got := refused(t, c, []byte(clean), expect()); !hasReason(got, ScanUnavailable) {
		t.Errorf("an unknown verdict %+v", got)
	}
}

type panicScanner struct{}

func (panicScanner) Name() string                 { return "panic" }
func (panicScanner) Scan([]byte) (Verdict, error) { panic("engine fault") }

func TestAPanickingCheckReleasesItsSlot(t *testing.T) {
	c, _ := newChecker(t, panicScanner{}, func(l *Limits) { l.Concurrent = 1 })
	func() {
		defer func() {
			if recover() == nil {
				t.Error("no panic")
			}
		}()
		c.Check(strings.NewReader(clean), expect())
	}()
	if len(c.slots) != 0 {
		t.Fatalf("a panic leaked a slot: %d", len(c.slots))
	}
}

type brokenScanner struct{}

func (brokenScanner) Name() string                 { return "broken" }
func (brokenScanner) Scan([]byte) (Verdict, error) { return "", errors.New("engine down") }

type oddScanner struct{}

func (oddScanner) Name() string                 { return "odd" }
func (oddScanner) Scan([]byte) (Verdict, error) { return "maybe", nil }

func TestRefusalsKeepMetadataOnly(t *testing.T) {
	if fields := reflect.TypeOf(Refusal{}).NumField(); fields != 5 {
		t.Fatalf("refusal fields %d", fields)
	}
	c, clock := newChecker(t, Synthetic{}, nil)
	body := []byte("billed,currency,note\n1,USD,SENTINEL-VALUE\n")
	refused(t, c, body, expect())
	held := c.Refusals("ws1")
	want := []Refusal{{Digest: sum(body), Size: int64(len(body)), Format: CSV, Reasons: []string{UnexpectedField}, At: start}}
	if !reflect.DeepEqual(held, want) || strings.Contains(fmt.Sprintf("%+v", held), "SENTINEL") {
		t.Errorf("refusals %+v", held)
	}
	if other := c.Refusals("ws2"); len(other) != 0 {
		t.Errorf("another workspace sees %+v", other)
	}
	held[0].Reasons[0] = "changed"
	if c.Refusals("ws1")[0].Reasons[0] != UnexpectedField {
		t.Error("a caller changed a refusal")
	}
	for index := 0; index < 4; index++ {
		clock.at = clock.at.Add(time.Hour)
		refused(t, c, []byte(fmt.Sprintf("billed,currency,n%d\n1,USD,x\n", index)), expect())
	}
	if held := c.Refusals("ws1"); len(held) != 3 || !held[0].At.Equal(start.Add(2*time.Hour)) {
		t.Errorf("bounded refusals %+v", held)
	}
	clock.at = start.Add(30*24*time.Hour + 2*time.Hour)
	if held := c.Refusals("ws1"); len(held) != 2 {
		t.Errorf("expired refusals %d", len(held))
	}
	clock.at = start.Add(90 * 24 * time.Hour)
	refused(t, c, body, expect())
	if held := c.Refusals("ws1"); len(held) != 1 || len(c.refusals["ws1"]) != 1 {
		t.Errorf("after pruning %d %d", len(held), len(c.refusals["ws1"]))
	}
}

func TestConcurrentChecksAreCapped(t *testing.T) {
	c, _ := newChecker(t, Synthetic{}, nil)
	first, _ := c.Check(strings.NewReader(clean), expect())
	second, _ := c.Check(strings.NewReader(clean), expect())
	if _, err := c.Check(strings.NewReader(clean), expect()); err != ErrBusy {
		t.Fatalf("a third check: %v", err)
	}
	first.Wipe()
	first.Wipe()
	third, err := c.Check(strings.NewReader(clean), expect())
	if err != nil {
		t.Fatal(err)
	}
	second.Wipe()
	third.Wipe()
	c, _ = newChecker(t, Synthetic{}, func(l *Limits) { l.Concurrent = 3 })
	var group sync.WaitGroup
	var mu sync.Mutex
	held, busy, peak := 0, 0, 0
	release := make(chan struct{})
	for worker := 0; worker < 16; worker++ {
		group.Add(1)
		go func() {
			defer group.Done()
			got, err := c.Check(strings.NewReader(clean), expect())
			mu.Lock()
			if err == ErrBusy {
				busy++
				mu.Unlock()
				return
			}
			held++
			peak = max(peak, held)
			mu.Unlock()
			<-release
			got.Wipe()
		}()
	}
	for {
		mu.Lock()
		done := held+busy == 16 || held == 3 && busy == 13
		mu.Unlock()
		if done {
			break
		}
		time.Sleep(time.Millisecond)
	}
	close(release)
	group.Wait()
	if peak > 3 || held+busy != 16 || len(c.slots) != 0 {
		t.Errorf("peak %d held %d busy %d slots %d", peak, held, busy, len(c.slots))
	}
}

func TestScratchIsEncryptedAndWiped(t *testing.T) {
	held, err := newScratch(1 << 20)
	if err != nil {
		t.Fatal(err)
	}
	plain := bytes.Repeat([]byte("SENTINEL-BYTES-"), 10000)
	if _, err := held.Write(plain[:70000]); err != nil {
		t.Fatal(err)
	}
	if _, err := held.Write(plain[70000:]); err != nil {
		t.Fatal(err)
	}
	held.finish()
	for _, sealed := range held.sealed {
		if bytes.Contains(sealed, []byte("SENTINEL")) {
			t.Fatal("plaintext in the scratch buffer")
		}
	}
	back, err := held.bytes()
	if err != nil || !bytes.Equal(back, plain) {
		t.Fatalf("round trip %v", err)
	}
	part := make([]byte, 10)
	if n, err := held.ReadAt(part, int64(len(plain))-5); n != 5 || err == nil {
		t.Errorf("read past the end %d %v", n, err)
	}
	if _, err := held.ReadAt(part, -1); err != ErrInvalid {
		t.Error(err)
	}
	sealed, key := held.sealed[0], held.key
	held.wipe()
	if bytes.Count(sealed, []byte{0}) != len(sealed) || bytes.Count(key, []byte{0}) != len(key) || held.size != 0 {
		t.Error("the scratch buffer was not wiped")
	}
	if _, err := held.Write([]byte("x")); err != ErrInvalid {
		t.Error(err)
	}
	if _, err := held.chunk(0); err != ErrInvalid {
		t.Error(err)
	}
	small, _ := newScratch(4)
	if _, err := small.Write([]byte("12345")); err != errTooLarge {
		t.Error(err)
	}
}

func TestThePackageImportsNoNetworkRendererOrDisk(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range parsed.Imports {
			path, _ := strconv.Unquote(spec.Path.Value)
			if path == "net" || strings.HasPrefix(path, "net/") || path == "os" || strings.HasPrefix(path, "os/") || strings.HasSuffix(path, "/template") || strings.HasPrefix(path, "image") || path == "plugin" {
				t.Errorf("%s imports %s", name, path)
			}
		}
	}
	if _, err := os.Stat("stream.go"); err != nil {
		t.Fatal(err)
	}
}

func TestShortTextEndingInAWideCharacterIsDelimited(t *testing.T) {
	c, _ := newChecker(t, Synthetic{}, nil)
	if got := passed(t, c, []byte("billed,currency\n1,USD‮\n"), expect()); got.Format != CSV {
		t.Errorf("%+v", got)
	}
	if sniff([]byte("abc\xff\xfe\xfd\xfc")) != Unknown {
		t.Error("invalid text was taken as delimited")
	}
}
