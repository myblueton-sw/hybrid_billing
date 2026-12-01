package evidencelink

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencestore"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/normalizeinputs"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

var start = time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)

var profileSpec = decimal.ProfileSpec{ID: "synthetic", Revision: "1", InputIntegerDigits: 12, InputScale: 4, ResultIntegerDigits: 14, ResultScale: 4, IntermediateDigits: 40}

var october = intake.Subject{WorkspaceID: "ws1", Provider: "aws", Scope: "payer-1", Period: "2026-10"}

var mappingKey = normalize.MappingKey{Provider: "aws", SourceVersion: "focus-1.0", Target: "t1"}

type fixtureInputs struct {
	mu     sync.Mutex
	source normalizeinputs.Source
	forged normalize.ManifestState
}

func (i *fixtureInputs) forge(state normalize.ManifestState) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.forged = state
}

func (i *fixtureInputs) Manifest(at normalize.Subject, number uint64) (normalize.ManifestState, error) {
	i.mu.Lock()
	forged := i.forged
	i.mu.Unlock()
	if forged.Number != 0 {
		forged.Holds = func(normalize.RowKey, string) bool { return true }
		return forged, nil
	}
	return i.source.Manifest(at, number)
}

type fixture struct {
	inputs   *fixtureInputs
	t        testing.TB
	at       time.Time
	intake   *intake.Registry
	norm     *normalize.Registry
	registry *evidence.Registry
	store    *evidencestore.Store
	linker   *Linker
	bytes    map[string][]byte
	tamper   map[string][]byte
	items    []evidence.Item
}

func (f *fixture) clock() time.Time { return f.at }

func (f *fixture) must(err error, what string) {
	f.t.Helper()
	if err != nil {
		f.t.Fatalf("%s: %v", what, err)
	}
}

func intakeRecord(key, amount, currency string) intake.Record {
	return intake.Record{Key: key, Digest: Digest([]byte(key + amount + currency))[:32], Amount: amount, Currency: currency, Locator: "csv:" + key}
}

func intakeSpec(id, document string, body []byte) intake.Spec {
	return intake.Spec{ID: id, Subject: october, Document: document, Kind: intake.EventKeys, Revision: 1, Bytes: Digest(body), Role: intake.Original, Holds: intake.Empty,
		Size: int64(len(body)), Expanded: int64(len(body)), Location: "store:" + id, Scan: intake.Passed, Syntax: intake.Passed, Bodies: intake.Passed,
		Sender: "Provider A", Recipient: "Customer B", OriginalNumber: document, StatedTotals: map[string]string{"USD": "0"}, Uploader: intake.Actor{ID: "uploader-1", Kind: intake.Human}}
}

func withRows(spec intake.Spec, records []intake.Record, sums map[string]string) intake.Spec {
	spec.Chunks, spec.Rows, spec.Sums = 1, len(records), sums
	if spec.Role == intake.Original {
		spec.StatedTotals = sums
	}
	return spec
}

func (f *fixture) sealIntake(spec intake.Spec, records []intake.Record, evidenceID string) {
	f.t.Helper()
	_, reasons, err := f.intake.Register(spec)
	f.must(err, fmt.Sprintf("intake register %s %v", spec.ID, reasons))
	ws := spec.Subject.WorkspaceID
	if len(records) > 0 {
		_, err := f.intake.Stage(ws, spec.ID, 1, records)
		f.must(err, "stage "+spec.ID)
	}
	if spec.Role == intake.Derived {
		staged, err := f.intake.Staged(ws, spec.ID)
		f.must(err, "staged")
		records, err := f.intake.StagedRecords(ws, spec.ID)
		f.must(err, "staged records")
		claim := intake.Claim{Digest: staged.Digest, Verifier: intake.Actor{ID: "verifier-1", Kind: intake.Human}, Evidence: evidenceID}
		for _, record := range records {
			claim.Confirmed = append(claim.Confirmed, intake.Confirmation{Key: record.Key, Locator: record.Locator, Amount: record.Amount, Currency: record.Currency, Digest: record.Digest})
		}
		f.must(f.intake.Verify(ws, spec.ID, claim), "verify")
	}
	_, gaps, err := f.intake.Seal(ws, spec.ID)
	f.must(err, fmt.Sprintf("seal %s %v", spec.ID, gaps))
}

func subjectWrapper(kind string, value any) []byte {
	data, err := json.Marshal(struct {
		Schema, Kind string
		Value        any
	}{SubjectSchema, kind, value})
	if err != nil {
		panic(err)
	}
	return data
}

func (f *fixture) put(id string, kind evidence.Kind, marker evidence.Marker, links []string, body []byte) {
	f.t.Helper()
	digest := Digest(body)
	receipt, err := f.store.Put("ws1", id, digest, int64(len(body)), bytes.NewReader(body))
	f.must(err, "put "+id)
	spec := evidence.ArtifactSpec{WorkspaceID: "ws1", ID: id, Kind: kind, Version: "v1", Digest: digest, Size: int64(len(body)), Marker: marker, Links: links,
		Custody: evidence.Custody{Kind: evidence.Product, Location: receipt.Location, Receipt: receipt.Receipt}}
	_, err = f.registry.Register(spec)
	f.must(err, "register "+id)
	f.bytes[id] = body
}

func (f *fixture) preserved(view evidence.ArtifactView) ([]byte, error) {
	if data, known := f.tamper[view.Spec.ID]; known {
		return data, nil
	}
	for _, held := range view.Instances {
		if held.Custody.Kind == evidence.Product && !held.Lost {
			return f.store.Get(view.Spec.WorkspaceID, view.Spec.ID, view.Spec.Digest, held.Custody.Location)
		}
	}
	return nil, errors.New("no product copy")
}

func (f *fixture) records(number uint64) []intake.ManifestRecord {
	f.t.Helper()
	var out []intake.ManifestRecord
	for {
		page, err := f.intake.Records(october, number, len(out), 2)
		f.must(err, "records")
		if len(page) == 0 {
			return out
		}
		out = append(out, page...)
	}
}

func (f *fixture) manifestBytes(number uint64) []byte {
	f.t.Helper()
	view, err := f.intake.Manifest(october, number)
	f.must(err, "manifest")
	data, err := EncodeManifest(view, f.records(number))
	f.must(err, "encode manifest")
	return data
}

func (f *fixture) mappingBytes(number uint64) []byte {
	f.t.Helper()
	view, err := f.norm.Revision(mappingKey, number)
	f.must(err, "revision")
	data, err := EncodeMapping(view)
	f.must(err, "encode mapping")
	return data
}

func profileBytes(spec decimal.ProfileSpec) []byte {
	data, err := EncodeProfile(spec)
	if err != nil {
		panic(err)
	}
	return data
}

func target() normalize.Target {
	return normalize.Target{ID: "t1", CostCurrency: "cur", Fields: []normalize.Field{
		{Name: "billed", Kind: normalize.Cost, Cost: normalize.Billed, Format: true, Billing: true},
		{Name: "cur", Kind: normalize.Currency, Format: true, Billing: true},
	}}
}

func entries() []normalize.Entry {
	return []normalize.Entry{
		{Field: "billed", Source: "BilledCost", SourceKind: normalize.Cost, SourceCost: normalize.Billed, Transform: normalize.Copy},
		{Field: "cur", Source: "BillingCurrency", SourceKind: normalize.Currency, Transform: normalize.Copy},
	}
}

func (f *fixture) adopt(number uint64) {
	f.t.Helper()
	_, err := f.norm.ProposeAdoption("ws1", mappingKey, number, "proposer-1")
	f.must(err, "propose adoption")
	_, err = f.norm.ApproveAdoption("ws1", mappingKey, number, "approver-1", func(string) bool { return true })
	f.must(err, "approve adoption")
}

func (f *fixture) openRun(id string, input normalize.Input) {
	f.t.Helper()
	latest, err := f.norm.Latest(mappingKey)
	f.must(err, "latest")
	f.adopt(latest.Number)
	manifest, missing := f.intake.Manifest(intake.Subject{WorkspaceID: "ws1", Provider: october.Provider, Scope: input.Scope, Period: input.Period}, input.Manifest)
	if missing != nil {
		manifest.Records = 1
		f.inputs.forge(normalize.ManifestState{Number: input.Manifest, Latest: input.Manifest, Records: 1})
		defer f.inputs.forge(normalize.ManifestState{})
	}
	spec := normalize.RunSpec{WorkspaceID: "ws1", ID: id, Mapping: mappingKey, Revision: latest.Number, Input: input, Chunks: 1, Rows: manifest.Records}
	_, err = f.norm.Open(spec)
	f.must(err, "open run")
	var rows []normalize.Row
	if missing == nil {
		var records []intake.ManifestRecord
		for len(records) < manifest.Records {
			page, err := f.intake.Records(october, input.Manifest, len(records), intakeLimits.Page)
			f.must(err, "records")
			records = append(records, page...)
		}
		for _, record := range records {
			rows = append(rows, normalize.Row{Key: normalize.RowKey{Kind: normalize.KeyKind(record.Kind), Document: record.Document, Key: record.Key}, Digest: record.Digest,
				Cells: map[string]normalize.Cell{"BilledCost": {Text: "1.25"}, "BillingCurrency": {Text: "USD"}}})
		}
	} else {
		rows = append(rows, normalize.Row{Key: normalize.RowKey{Kind: normalize.EventKeys, Key: "k1"}, Cells: map[string]normalize.Cell{"BilledCost": {Text: "1.25"}, "BillingCurrency": {Text: "USD"}}})
	}
	_, err = f.norm.Check("ws1", id, 1, rows)
	f.must(err, "check run")
	state, reasons, err := f.norm.Close("ws1", id)
	if err != nil || state != normalize.Closed {
		f.t.Fatalf("close run: %v %v %v", state, reasons, err)
	}
}

var intakeLimits = intake.Limits{MaxSize: 1000, MaxRatio: 10, Chunks: 10, ChunkRecords: 100, Artifacts: 100, Records: 1000, Manifests: 10, Page: 2, Listed: 3, TotalArtifacts: 1000, TotalRecords: 100000, AllowBehind: true, AllowSameBytes: true}

var normalizeLimits = normalize.Limits{Targets: 4, Fields: 8, Mappings: 4, Revisions: 4, Runs: 10, Chunks: 4, ChunkRows: 100, Rows: 1000, WorkspaceRows: 1000, Workspaces: 4, TotalRows: 1000, Cells: 8, Text: 64, Findings: 100, Unused: 3, Page: 10}

func newFixture(t testing.TB) *fixture {
	t.Helper()
	f := bare(t)
	f.populate()
	return f
}

func bare(t testing.TB) *fixture {
	t.Helper()
	f := &fixture{t: t, at: start, bytes: map[string][]byte{}, tamper: map[string][]byte{}}
	profile, err := decimal.NewProfile(profileSpec)
	f.must(err, "profile")
	f.intake, err = intake.NewRegistry(intakeLimits, profile, f.clock)
	f.must(err, "intake")
	f.norm, err = normalize.NewRegistry(normalizeLimits, profile, f.clock)
	f.must(err, "normalize")
	f.inputs = &fixtureInputs{source: normalizeinputs.Source{Intake: f.intake, Page: intakeLimits.Page}}
	f.must(f.norm.UseInputs(f.inputs), "inputs")
	f.store, err = evidencestore.New(evidencestore.Config{BudgetMiB: 16})
	f.must(err, "store")
	f.registry, err = evidence.NewRegistry(evidence.Limits{Workspaces: 4, Tombstones: 100, RecordDays: 30, Artifacts: 100, Bundles: 20, Holds: 10, Gaps: 10, Instances: 4, Items: 40, HoldBundles: 10, Restricted: 10, Page: 10, Listed: 10}, f.clock, f.store)
	f.must(err, "evidence")
	f.must(f.store.Bind(f.registry), "bind")
	f.linker, err = New(Config{Evidence: f.registry, Intake: f.intake, Normalize: f.norm, Bytes: f.preserved, Page: 2})
	f.must(err, "linker")
	return f
}

func (f *fixture) populate() {
	f.t.Helper()
	srcA := []byte(`{"source":"a","rows":[{"key":"k1","amount":"1.25"}]}`)
	scanB := []byte(`{"scan":"b","pages":1}`)
	extB := []byte(`{"extraction":"b","rows":[{"key":"k3","amount":"7.0001"}]}`)
	rowsA := []intake.Record{intakeRecord("k1", "1.25", "USD"), intakeRecord("k2", "-0.5", "EUR")}
	original := withRows(intakeSpec("src-a", "d1", srcA), rowsA, map[string]string{"USD": "1.25", "EUR": "-0.5"})
	original.Holds, original.Totals = intake.Rows, intake.SourceStated
	f.sealIntake(original, rowsA, "")
	scan := intakeSpec("scan-b", "d2", scanB)
	scan.Holds = intake.AwaitingExtraction
	f.sealIntake(scan, nil, "")
	rowsB := []intake.Record{intakeRecord("k3", "7.0001", "USD")}
	extraction := withRows(intakeSpec("ext-b", "d2", extB), rowsB, map[string]string{"USD": "7.0001"})
	extraction.Role, extraction.Holds, extraction.Original, extraction.Method, extraction.Totals = intake.Derived, "", "scan-b", "ocr:v1", intake.CallerComputed
	extraction.Sender, extraction.Recipient, extraction.OriginalNumber, extraction.StatedTotals = "", "", "", nil
	extraction.Uploader, extraction.Extractor = intake.Actor{}, intake.Actor{ID: "extractor-1", Kind: intake.System}
	f.sealIntake(extraction, rowsB, "ver-b")
	_, err := f.intake.Publish(october, 0)
	f.must(err, "publish")

	f.must(f.norm.DeclareTarget(target()), "target")
	_, err = f.norm.DeclareRecordedMapping(mappingKey, 0, entries())
	f.must(err, "mapping")
	f.openRun("run-1", normalize.Input{Scope: "payer-1", Period: "2026-10", Manifest: 1})

	f.put("src-a", evidence.SourceOriginal, "", nil, srcA)
	f.put("scan-b", evidence.SourceOriginal, "", nil, scanB)
	f.put("ext-b", evidence.SourceExtraction, "", []string{"scan-b"}, extB)
	f.put("ver-b", evidence.ExtractionVerification, "", []string{"scan-b", "ext-b"}, []byte(`{"verifier":"verifier-1","checked":"ext-b"}`))
	f.put("man-p", evidence.InputManifest, evidence.ProducerEncoding, nil, f.manifestBytes(1))
	f.put("man-s", evidence.InputManifest, evidence.SubjectWrapper, nil, subjectWrapper("input", map[string]string{"provenance": "capture-1"}))
	f.put("map-p", evidence.Mapping, evidence.ProducerEncoding, nil, f.mappingBytes(1))
	f.put("map-s", evidence.Mapping, evidence.SubjectWrapper, nil, subjectWrapper("mapping", map[string]string{"key": "aws/focus-1.0/t1", "revision": "1"}))
	f.put("pol-p", evidence.Policy, evidence.ProducerEncoding, nil, profileBytes(profileSpec))
	f.put("pol-s", evidence.Policy, evidence.SubjectWrapper, nil, subjectWrapper("rule", map[string]string{"policy": "list-price"}))
	f.put("att", evidence.Attribution, "", nil, subjectWrapper("attribution", map[string]string{"contract": "c1"}))
	f.put("eng", evidence.Engine, "", nil, []byte(`{"engine":"hb","build":"test"}`))
	f.put("res", evidence.Result, "", nil, []byte(`{"envelope":"candidate-1"}`))
	for _, id := range []string{"src-a", "scan-b", "ext-b", "ver-b", "man-p", "man-s", "map-p", "map-s", "pol-p", "pol-s", "att", "eng", "res"} {
		view, err := f.registry.Artifact("ws1", id)
		f.must(err, "artifact")
		f.items = append(f.items, evidence.Item{Role: view.Spec.Kind, Artifact: id})
	}
}

func (f *fixture) bundle(id string, items []evidence.Item) evidence.BundleSpec {
	return evidence.BundleSpec{WorkspaceID: "ws1", ID: id, Target: "target-" + id, Customer: "cust-1", Period: "2026-10", RetainUntil: start.Add(365 * 24 * time.Hour), Items: items}
}

func (f *fixture) without(ids ...string) []evidence.Item {
	var out []evidence.Item
	for _, item := range f.items {
		keep := true
		for _, id := range ids {
			keep = keep && item.Artifact != id
		}
		if keep {
			out = append(out, item)
		}
	}
	return out
}

func (f *fixture) verify(id string, items []evidence.Item, run string) Outcome {
	f.t.Helper()
	out, err := f.linker.Verify(Request{Bundle: f.bundle(id, items), Run: run})
	f.must(err, "verify")
	return out
}

func codes(reasons []evidence.Reason) string {
	parts := make([]string, len(reasons))
	for index, reason := range reasons {
		parts[index] = strings.Trim(fmt.Sprintf("%s:%s:%s", reason.Code, reason.Role, reason.Artifact), ":")
	}
	return strings.Join(parts, " ")
}

func (f *fixture) refused(out Outcome, want string, what string) {
	f.t.Helper()
	if out.Reproducible || out.Proof != "" || codes(out.Reasons) != want {
		f.t.Fatalf("%s: reproducible=%v proof=%q reasons %q, want %q", what, out.Reproducible, out.Proof, codes(out.Reasons), want)
	}
}
