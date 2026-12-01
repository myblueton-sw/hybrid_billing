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

func normalizer(t *testing.T, r *intake.Registry, links *linker) *normalize.Registry {
	t.Helper()
	profile, err := decimal.NewProfile(decimal.ProfileSpec{ID: "synthetic", Revision: "1", InputIntegerDigits: 12, InputScale: 4, ResultIntegerDigits: 14, ResultScale: 4, IntermediateDigits: 40})
	if err != nil {
		t.Fatal(err)
	}
	limits := normalize.Limits{Targets: 4, Fields: 8, Mappings: 4, Revisions: 4, Runs: 10, Chunks: 4, ChunkRows: 100, Rows: 1000, WorkspaceRows: 1000, Workspaces: 4, TotalRows: 1000, Cells: 8, Text: 64, Findings: 100, Unused: 3, Page: 10}
	n, err := normalize.NewRegistry(limits, profile, func() time.Time { return time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC) })
	if err != nil {
		t.Fatal(err)
	}
	if err := n.UseInputs(Source{Intake: r, Page: 2, Link: links.Link}); err != nil {
		t.Fatal(err)
	}
	target := normalize.Target{ID: "t1", CostCurrency: "cur", Fields: []normalize.Field{{Name: "billed", Kind: normalize.Cost, Cost: normalize.Billed, Format: true, Billing: true}, {Name: "cur", Kind: normalize.Currency, Format: true, Billing: true}}}
	if err := n.DeclareTarget(target); err != nil {
		t.Fatal(err)
	}
	key := normalize.MappingKey{Provider: "aws", SourceVersion: "v1", Target: "t1"}
	entries := []normalize.Entry{
		{Field: "billed", Source: "BilledCost", SourceKind: normalize.Cost, SourceCost: normalize.Billed, Transform: normalize.Copy, Meaning: "billed", Unit: "amount", Sign: normalize.PositiveCharge, SourceRef: "BilledCost"},
		{Field: "cur", Source: "BillingCurrency", SourceKind: normalize.Currency, Transform: normalize.Copy},
	}
	if _, err := n.DeclareMapping(key, 0, entries); err != nil {
		t.Fatal(err)
	}
	if _, err := n.ProposeAdoption("ws1", key, 1, "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := n.ApproveAdoption("ws1", key, 1, "bob", func(string) bool { return true }); err != nil {
		t.Fatal(err)
	}
	return n
}

func countRun(t *testing.T, r *intake.Registry, n *normalize.Registry, id string, number uint64) error {
	t.Helper()
	var rows []normalize.Row
	for after := 0; ; {
		page, err := r.Records(october, number, after, 2)
		if err != nil {
			t.Fatal(err)
		}
		if len(page) == 0 {
			break
		}
		for _, record := range page {
			rows = append(rows, normalize.Row{Key: normalize.RowKey{Kind: normalize.KeyKind(record.Kind), Document: record.Document, Key: record.Key}, Digest: record.Digest,
				Cells: map[string]normalize.Cell{"BilledCost": {Text: record.Amount}, "BillingCurrency": {Text: record.Currency}}})
		}
		after += len(page)
	}
	spec := normalize.RunSpec{WorkspaceID: "ws1", ID: id, Mapping: normalize.MappingKey{Provider: "aws", SourceVersion: "v1", Target: "t1"}, Revision: 1,
		Input: normalize.Input{Scope: "payer-1", Period: "2026-10", Manifest: number}, Chunks: 1, Rows: len(rows), Expected: map[string]map[string]string{"billed": {"USD": strconv.Itoa(len(rows))}}}
	if _, err := n.Open(spec); err != nil {
		return err
	}
	if _, err := n.Check("ws1", id, 1, rows); err != nil {
		t.Fatal(err)
	}
	_, reasons, err := n.Close("ws1", id)
	if err != nil {
		t.Fatal(reasons, err)
	}
	return nil
}

func TestTheCountedRunSurvivesARestartAndTheReattachOfItsOriginal(t *testing.T) {
	r, links := registry(t)
	seal(t, r, "a1", "d1", "col-1", "k1", "k2")
	seal(t, r, "a2", "d2", "", "k3")
	if _, err := r.Publish(october, 0); err != nil {
		t.Fatal(err)
	}
	n := normalizer(t, r, links)
	if err := countRun(t, r, n, "r1", 1); err != nil {
		t.Fatal(err)
	}
	key := normalize.CountKey{Provider: "aws", Scope: "payer-1", Period: "2026-10", Target: "t1"}
	effective := func() normalize.EffectiveView {
		t.Helper()
		view, err := n.Effective("ws1", key)
		if err != nil {
			t.Fatal(err)
		}
		return view
	}
	if view := effective(); view != (normalize.EffectiveView{Run: "r1", Manifest: 1, Standing: normalize.Counted, Usable: true}) {
		t.Fatalf("%+v", view)
	}
	if err := r.MarkUnavailable("ws1", "a2"); err != nil {
		t.Fatal(err)
	}
	if view := effective(); view != (normalize.EffectiveView{Run: "r1", Manifest: 1, Standing: normalize.StandingUnavailable}) {
		t.Fatalf("after a restart: %+v", view)
	}
	if err := r.Reattach("ws1", "a2", digest("a2d2")); err != nil {
		t.Fatal(err)
	}
	if view := effective(); view != (normalize.EffectiveView{Run: "r1", Manifest: 1, Standing: normalize.Counted, Usable: true}) {
		t.Fatalf("after re-attach: %+v", view)
	}
	links.set(false, false)
	if view := effective(); view.Run != "r1" || view.Usable || view.Standing != normalize.StandingNotCountable {
		t.Fatalf("a collection that stops counting: %+v", view)
	}
	links.set(true, false)
	if _, err := n.Recheck("ws1", "r1"); err != nil {
		t.Fatal("use after the link counts again", err)
	}
	seal(t, r, "a3", "d3", "", "k4")
	if _, err := r.Publish(october, 1); err != nil {
		t.Fatal(err)
	}
	if view := effective(); view != (normalize.EffectiveView{Standing: normalize.InputSuperseded, Superseded: "r1"}) {
		t.Fatalf("a newer manifest: %+v", view)
	}
	if err := countRun(t, r, n, "r2", 1); !errors.Is(err, normalize.ErrManifestNotLatest) {
		t.Fatal("a run on the superseded manifest", err)
	}
	if view := effective(); view.Run != "" {
		t.Fatal("no fallback", view)
	}
	if err := countRun(t, r, n, "r3", 2); err != nil {
		t.Fatal(err)
	}
	if view := effective(); view.Run != "r3" || view.Manifest != 2 || !view.Usable {
		t.Fatalf("%+v", view)
	}
}
