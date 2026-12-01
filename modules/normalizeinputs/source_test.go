package normalizeinputs

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

var october = intake.Subject{WorkspaceID: "ws1", Provider: "aws", Scope: "payer-1", Period: "2026-10"}

var subject = normalize.Subject{WorkspaceID: "ws1", Provider: "aws", Scope: "payer-1", Period: "2026-10"}

type linker struct {
	mu        sync.Mutex
	countable bool
	stale     bool
	calls     int
}

func (l *linker) Link(at intake.Subject, collection string) (intake.Link, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls++
	return intake.Link{Found: true, Matches: true, Effective: true, Countable: l.countable, Stale: l.stale}, nil
}

func (l *linker) set(countable, stale bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.countable, l.stale = countable, stale
}

func digest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func seal(t *testing.T, r *intake.Registry, id, document, collection string, keys ...string) {
	t.Helper()
	body := id + document
	spec := intake.Spec{ID: id, Subject: october, Document: document, Kind: intake.EventKeys, Revision: 1, Bytes: digest(body), Role: intake.Original, Holds: intake.Rows,
		Size: int64(len(body)), Expanded: int64(len(body)), Location: "store:" + id, Scan: intake.Passed, Syntax: intake.Passed, Bodies: intake.Passed, Collection: collection,
		Sender: "Provider A", Recipient: "Customer B", OriginalNumber: document, Uploader: intake.Actor{ID: "uploader-1", Kind: intake.Human},
		Chunks: 1, Rows: len(keys), Totals: intake.SourceStated}
	var records []intake.Record
	for _, key := range keys {
		records = append(records, intake.Record{Key: key, Digest: digest(key)[:32], Amount: "1", Currency: "USD", Locator: "csv:" + key})
	}
	total := strconv.Itoa(len(keys))
	spec.Sums, spec.StatedTotals = map[string]string{"USD": total}, map[string]string{"USD": total}
	if _, reasons, err := r.Register(spec); err != nil {
		t.Fatal(id, reasons, err)
	}
	if _, err := r.Stage("ws1", id, 1, records); err != nil {
		t.Fatal(err)
	}
	if _, gaps, err := r.Seal("ws1", id); err != nil {
		t.Fatal(gaps, err)
	}
}

func registry(t *testing.T) (*intake.Registry, *linker) {
	t.Helper()
	profile, err := decimal.NewProfile(decimal.ProfileSpec{ID: "synthetic", Revision: "1", InputIntegerDigits: 12, InputScale: 4, ResultIntegerDigits: 14, ResultScale: 4, IntermediateDigits: 40})
	if err != nil {
		t.Fatal(err)
	}
	limits := intake.Limits{MaxSize: 1000, MaxRatio: 10, Chunks: 10, ChunkRecords: 100, Artifacts: 100, Records: 1000, Manifests: 10, Page: 2, Listed: 3, TotalArtifacts: 1000, TotalRecords: 100000, AllowBehind: true, AllowSameBytes: true}
	at := time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
	r, err := intake.NewRegistry(limits, profile, func() time.Time { return at })
	if err != nil {
		t.Fatal(err)
	}
	links := &linker{countable: true}
	if err := r.UseLinker(links); err != nil {
		t.Fatal(err)
	}
	return r, links
}

func TestTheSourceReadsTheManifestAndEveryLinkedCollection(t *testing.T) {
	r, links := registry(t)
	seal(t, r, "a1", "d1", "col-1", "k1", "k2")
	seal(t, r, "a2", "d2", "", "k3")
	seal(t, r, "a3", "d3", "col-1", "k4")
	if _, err := r.Publish(october, 0); err != nil {
		t.Fatal(err)
	}
	live := Source{Intake: r, Page: 2, Link: links.Link}
	state, err := live.Manifest(subject, 1)
	if err != nil || state.Number != 1 || state.Latest != 1 || state.Records != 4 || state.OriginalsUnavailable || len(state.Links) != 1 ||
		state.Links[0] != (normalize.LinkState{Collection: "col-1", Effective: true, Countable: true}) {
		t.Fatalf("%+v %v", state, err)
	}
	links.set(false, true)
	if state, err := live.Manifest(subject, 1); err != nil || state.Links[0] != (normalize.LinkState{Collection: "col-1", Effective: true, Stale: true}) {
		t.Fatalf("a live answer: %+v %v", state, err)
	}
	recorded := Source{Intake: r, Page: 2}
	if state, err := recorded.Manifest(subject, 1); err != nil || state.Links[0] != (normalize.LinkState{Collection: "col-1", Effective: true, Countable: true}) {
		t.Fatalf("the recorded answer: %+v %v", state, err)
	}
	for name, at := range map[string]normalize.Subject{
		"another workspace": {WorkspaceID: "ws2", Provider: "aws", Scope: "payer-1", Period: "2026-10"},
		"another scope":     {WorkspaceID: "ws1", Provider: "aws", Scope: "payer-2", Period: "2026-10"},
	} {
		if _, err := live.Manifest(at, 1); !errors.Is(err, normalize.ErrManifestMissing) {
			t.Fatal(name, err)
		}
	}
	if _, err := live.Manifest(subject, 2); !errors.Is(err, normalize.ErrManifestMissing) {
		t.Fatal("a manifest not yet published", err)
	}
	if _, err := (Source{Intake: r}).Manifest(subject, 1); !errors.Is(err, ErrUnavailable) {
		t.Fatal("no page", err)
	}
	links.set(true, false)
	seal(t, r, "a4", "d4", "", "k5")
	if _, err := r.Publish(october, 1); err != nil {
		t.Fatal(err)
	}
	if state, err := live.Manifest(subject, 1); err != nil || state.Latest != 2 {
		t.Fatalf("a superseded manifest: %+v %v", state, err)
	}
	if err := r.MarkUnavailable("ws1", "a2"); err != nil {
		t.Fatal(err)
	}
	if state, err := live.Manifest(subject, 1); err != nil || !state.OriginalsUnavailable {
		t.Fatalf("an unavailable original: %+v %v", state, err)
	}
}
