package normalizeinputs

import (
	"reflect"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

func TestTheSourcePassesTheManifestEvaluationToNormalize(t *testing.T) {
	profile, err := decimal.NewProfile(decimal.ProfileSpec{ID: "synthetic", Revision: "1", InputIntegerDigits: 12, InputScale: 4, ResultIntegerDigits: 14, ResultScale: 4, IntermediateDigits: 40})
	if err != nil {
		t.Fatal(err)
	}
	limits := intake.Limits{MaxSize: 1000, MaxRatio: 10, Chunks: 10, ChunkRecords: 100, Artifacts: 100, Records: 1000, Manifests: 10, Page: 2, Listed: 3, TotalArtifacts: 1000,
		TotalRecords: 100000, AllowBehind: true, AllowSameBytes: true, AdmitUnscanned: true}
	at := time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
	r, err := intake.NewRegistry(limits, profile, func() time.Time { return at })
	if err != nil {
		t.Fatal(err)
	}
	if err := r.UseLinker(&linker{countable: true}); err != nil {
		t.Fatal(err)
	}
	seal(t, r, "a1", "d1", "", "k1")
	if _, err := r.Publish(october, 0); err != nil {
		t.Fatal(err)
	}
	source := Source{Intake: r, Page: 2}
	if state, err := source.Manifest(subject, 1); err != nil || state.Evaluation != nil {
		t.Fatalf("a scanned manifest %+v %v", state.Evaluation, err)
	}
	spec := intake.Spec{ID: "a2", Subject: october, Document: "d2", Kind: intake.EventKeys, Revision: 1, Bytes: digest("a2"), Role: intake.Original, Holds: intake.Rows,
		Size: 2, Expanded: 2, Location: "store:a2", Scan: intake.NotRun, Syntax: intake.Passed, Bodies: intake.Passed, Sender: "Provider A", Recipient: "Customer B",
		OriginalNumber: "d2", Uploader: intake.Actor{ID: "uploader-1", Kind: intake.Human}, Chunks: 1, Rows: 1, Totals: intake.SourceStated,
		Sums: map[string]string{"USD": "1"}, StatedTotals: map[string]string{"USD": "1"}, Evaluation: []string{intake.EvaluationUnscanned}}
	if state, reasons, err := r.Register(spec); err != nil || state != intake.Staging {
		t.Fatal(state, reasons, err)
	}
	if _, err := r.Stage("ws1", "a2", 1, []intake.Record{{Key: "k2", Digest: digest("k2")[:32], Amount: "1", Currency: "USD", Locator: "csv:k2"}}); err != nil {
		t.Fatal(err)
	}
	if _, gaps, err := r.Seal("ws1", "a2"); err != nil {
		t.Fatal(gaps, err)
	}
	if _, err := r.Publish(october, 1); err != nil {
		t.Fatal(err)
	}
	if state, err := source.Manifest(subject, 2); err != nil || !reflect.DeepEqual(state.Evaluation, []string{intake.EvaluationUnscanned}) {
		t.Fatalf("a marked manifest %+v %v", state.Evaluation, err)
	}
}
