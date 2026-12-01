package evidencelink

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
)

type sourceRow struct {
	Key, Cost, Currency string
}

type sourceBody struct {
	Document string
	Kind     intake.KeyKind
	Revision uint64
	Holds    intake.Holds
	Totals   intake.TotalsOrigin
	Method   string
	Sums     map[string]string
	Rows     []sourceRow
}

func decodeBody(view evidence.ArtifactView, data []byte, records []intake.ManifestRecord) (Source, error) {
	var body sourceBody
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		return Source{}, err
	}
	out := Source{Spec: intake.Spec{Document: body.Document, Kind: body.Kind, Revision: body.Revision, Holds: body.Holds, Totals: body.Totals, Method: body.Method, Sums: body.Sums,
		Scan: intake.Passed, Syntax: intake.Passed, Bodies: intake.Passed}}
	for _, row := range body.Rows {
		out.Records = append(out.Records, intakeRecord(row.Key, row.Cost, row.Currency))
		out.Rows = append(out.Rows, normalize.Row{Key: normalize.RowKey{Kind: normalize.EventKeys, Key: row.Key},
			Cells: map[string]normalize.Cell{"BilledCost": {Text: row.Cost}, "BillingCurrency": {Text: row.Currency}}})
	}
	return out, nil
}

func misreading(view evidence.ArtifactView, data []byte, records []intake.ManifestRecord) (Source, error) {
	out, err := decodeBody(view, data, records)
	if err != nil || view.Spec.ID != "ext-b" {
		return out, err
	}
	out.Records[0] = intakeRecord("k3", "7.001", "USD")
	out.Rows[0].Cells["BilledCost"] = normalize.Cell{Text: "7.001"}
	out.Spec.Sums = map[string]string{"USD": "7.001"}
	return out, nil
}

type rated struct {
	Rows    []string
	Total   string
	Profile string
	Rule    string
}

func rate(rows []normalize.OutRow) rated {
	out := rated{Rows: []string{}}
	var parts []string
	for _, row := range rows {
		data, err := json.Marshal(row)
		if err != nil {
			panic(err)
		}
		out.Rows = append(out.Rows, Digest(data))
		parts = append(parts, row.Cells["billed"].Text)
	}
	out.Total = strings.Join(parts, "+")
	return out
}

type testRater struct {
	version string
	digest  string
	chunk   int
	alter   bool
}

func (t testRater) Engine() (string, string) { return t.version, t.digest }

func (t testRater) Plan([]byte) (Plan, error) { return Plan{ChunkRows: t.chunk}, nil }

func (t testRater) Rate(result []byte, rows []normalize.OutRow, bound Bound) ([]byte, error) {
	var held rated
	if err := json.Unmarshal(result, &held); err != nil {
		return nil, err
	}
	if held.Profile != Digest(bound.Profile) {
		return nil, ErrProfileDiffer
	}
	if held.Rule != Digest(bound.Rule) {
		return nil, ErrPolicyDiffer
	}
	fresh := rate(rows)
	fresh.Profile, fresh.Rule = held.Profile, held.Rule
	if strings.Join(held.Rows, ",") != strings.Join(fresh.Rows, ",") {
		return nil, ErrRowsDiffer
	}
	if t.alter {
		fresh.Total += "+0.0001"
	}
	return json.Marshal(fresh)
}

const engineBody = `{"engine":"hb","build":"test"}`

var replayBodies = []struct {
	id   string
	kind evidence.Kind
	body sourceBody
}{
	{"src-a", evidence.SourceOriginal, sourceBody{Document: "d1", Kind: intake.EventKeys, Revision: 1, Holds: intake.Rows, Totals: intake.SourceStated, Sums: map[string]string{"USD": "1.25", "EUR": "-0.5"},
		Rows: []sourceRow{{"k1", "1.25", "USD"}, {"k2", "-0.5", "EUR"}}}},
	{"scan-b", evidence.SourceOriginal, sourceBody{Document: "d2", Kind: intake.EventKeys, Revision: 1, Holds: intake.AwaitingExtraction}},
	{"ext-b", evidence.SourceExtraction, sourceBody{Document: "d2", Kind: intake.EventKeys, Revision: 1, Totals: intake.CallerComputed, Method: "ocr:v1", Sums: map[string]string{"USD": "7.0001"},
		Rows: []sourceRow{{"k3", "7.0001", "USD"}}}},
}

type replayFixture struct {
	*fixture
	rater      testRater
	reproducer *Reproducer
}

func newReplayFixture(t testing.TB) *replayFixture {
	t.Helper()
	f := &replayFixture{fixture: bare(t)}
	var rows []normalize.Row
	for _, source := range replayBodies {
		data, err := json.Marshal(source.body)
		f.must(err, "body")
		view := evidence.ArtifactView{Spec: evidence.ArtifactSpec{ID: source.id}}
		decoded, err := decodeBody(view, data, nil)
		f.must(err, "decode")
		spec := decoded.Spec
		spec.ID, spec.Subject, spec.Bytes, spec.Role, spec.Size, spec.Expanded, spec.Location = source.id, october, Digest(data), intake.Original, int64(len(data)), int64(len(data)), "store:"+source.id
		spec.Sender, spec.Recipient, spec.OriginalNumber, spec.StatedTotals = "Provider A", "Customer B", spec.Document, replayTotals(spec.Sums)
		spec.Uploader = intake.Actor{ID: "uploader-1", Kind: intake.Human}
		var links []string
		if source.kind == evidence.SourceExtraction {
			spec.Sender, spec.Recipient, spec.OriginalNumber, spec.StatedTotals = "", "", "", nil
			spec.Uploader, spec.Extractor = intake.Actor{}, intake.Actor{ID: "extractor-1", Kind: intake.System}
			spec.Role, spec.Original = intake.Derived, "scan-b"
			links = []string{"scan-b"}
		}
		if len(decoded.Records) > 0 {
			spec = withRows(spec, decoded.Records, spec.Sums)
		}
		f.sealIntake(spec, decoded.Records, "ver-b")
		rows = append(rows, withDigests(decoded.Rows, decoded.Records)...)
		f.put(source.id, source.kind, "", links, data)
	}
	_, err := f.intake.Publish(october, 0)
	f.must(err, "publish")
	f.must(f.norm.DeclareTarget(target()), "target")
	_, err = f.norm.DeclareRecordedMapping(mappingKey, 0, entries())
	f.must(err, "mapping")
	f.adopt(1)
	run := normalize.RunSpec{WorkspaceID: "ws1", ID: "run-1", Mapping: mappingKey, Revision: 1, Input: normalize.Input{Scope: "payer-1", Period: "2026-10", Manifest: 1}, Chunks: 1, Rows: len(rows)}
	_, err = f.norm.Open(run)
	f.must(err, "open run")
	_, err = f.norm.Check("ws1", "run-1", 1, rows)
	f.must(err, "check run")
	state, reasons, err := f.norm.Close("ws1", "run-1")
	if err != nil || state != normalize.Closed {
		t.Fatalf("close run: %v %v %v", state, reasons, err)
	}
	var out []normalize.OutRow
	for {
		page, err := f.norm.Rows("ws1", "run-1", len(out), 10)
		f.must(err, "rows")
		if len(page.Rows) == 0 {
			break
		}
		out = append(out, page.Rows...)
	}
	made := rate(out)
	made.Profile, made.Rule = Digest(profileBytes(profileSpec)), Digest(ruleWrapper("list-price"))
	result, err := json.Marshal(made)
	f.must(err, "result")
	f.put("ver-b", evidence.ExtractionVerification, "", []string{"scan-b", "ext-b"}, []byte(`{"verifier":"verifier-1","checked":"ext-b"}`))
	f.put("man-p", evidence.InputManifest, evidence.ProducerEncoding, nil, f.manifestBytes(1))
	f.put("man-s", evidence.InputManifest, evidence.SubjectWrapper, nil, subjectWrapper("input", map[string]string{"provenance": "capture-1"}))
	f.put("map-p", evidence.Mapping, evidence.ProducerEncoding, nil, f.mappingBytes(1))
	f.put("map-s", evidence.Mapping, evidence.SubjectWrapper, nil, subjectWrapper("mapping", map[string]string{"key": "aws/focus-1.0/t1", "revision": "1"}))
	f.put("pol-p", evidence.Policy, evidence.ProducerEncoding, nil, profileBytes(profileSpec))
	f.put("pol-s", evidence.Policy, evidence.SubjectWrapper, nil, ruleWrapper("list-price"))
	f.put("att", evidence.Attribution, "", nil, subjectWrapper("attribution", map[string]string{"contract": "c1"}))
	f.put("eng", evidence.Engine, "", nil, []byte(engineBody))
	f.put("res", evidence.Result, "", nil, result)
	for _, id := range []string{"src-a", "scan-b", "ext-b", "ver-b", "man-p", "man-s", "map-p", "map-s", "pol-p", "pol-s", "att", "eng", "res"} {
		view, err := f.registry.Artifact("ws1", id)
		f.must(err, "artifact")
		f.items = append(f.items, evidence.Item{Role: view.Spec.Kind, Artifact: id})
	}
	f.rater = testRater{version: "v1", digest: Digest([]byte(engineBody)), chunk: 100}
	f.reproducer = f.replayer(f.rater, decodeBody)
	return f
}

func ruleWrapper(policy string) []byte {
	return subjectWrapper("rule", map[string]string{"policy": policy})
}

func (f *replayFixture) replayer(rater Rater, decode Decode) *Reproducer {
	f.t.Helper()
	out, err := NewReproducer(ReproduceConfig{Evidence: f.registry, Bytes: f.preserved, Decode: decode, Rater: rater, Isolated: func(ws string) bool { return ws == "verify-ws" },
		Target: target(), Intake: intakeLimits, Normalize: normalizeLimits, Clock: f.clock, Page: 2})
	f.must(err, "reproducer")
	return out
}

func (f *replayFixture) confirm(id string, items []evidence.Item, modules bool) {
	f.t.Helper()
	out := f.verify(id, items, "run-1")
	if !out.Reproducible {
		f.t.Fatalf("verify %s: %s", id, codes(out.Reasons))
	}
	spec := f.bundle(id, items)
	spec.Linked, spec.Modules = out.Proof, modules
	confirmation, err := f.registry.Confirm(spec)
	if err != nil || confirmation.State != evidence.Confirmed {
		f.t.Fatalf("confirm %s: %+v %v", id, confirmation, err)
	}
}

func (f *replayFixture) replay(p *Reproducer, id, within string) Reproduction {
	f.t.Helper()
	out, err := p.Reproduce(Replay{WorkspaceID: "ws1", Bundle: id, Within: within})
	f.must(err, "reproduce "+id)
	return out
}
