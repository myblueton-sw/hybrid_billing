package sourcefile

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

func intakeLimits() intake.Limits {
	return intake.Limits{MaxSize: 1 << 20, MaxRatio: 10, Chunks: 10, ChunkRecords: 100, Artifacts: 100, Records: 1000, Manifests: 10, Page: 100, Listed: 10, TotalArtifacts: 1000, TotalRecords: 10000}
}

func extractionWorld(t *testing.T, misreads map[string]Misread) (*intake.Registry, SyntheticScan, error) {
	t.Helper()
	profile, err := decimal.NewProfile(decimal.ProfileSpec{ID: "extract", Revision: "1", InputIntegerDigits: 12, InputScale: 4, ResultIntegerDigits: 14, ResultScale: 4, IntermediateDigits: 40})
	if err != nil {
		t.Fatal(err)
	}
	r, err := intake.NewRegistry(intakeLimits(), profile, func() time.Time { return start })
	if err != nil {
		t.Fatal(err)
	}
	truth := SyntheticScan{Lines: []SyntheticLine{{Key: "line-1", Locator: "page1:line3", Amount: "12.50", Currency: "USD"}, {Key: "line-2", Locator: "page1:line4", Amount: "7", Currency: "EUR"}}}
	original, err := json.Marshal(truth)
	if err != nil {
		t.Fatal(err)
	}
	at := intake.Subject{WorkspaceID: "ws1", Provider: "aws", Scope: "payer-1", Period: "2026-10"}
	scanSpec := intake.Spec{ID: "scan", Subject: at, Document: "invoice-7", Kind: intake.EventKeys, Revision: 1, Bytes: sum(original), Role: intake.Original, Holds: intake.AwaitingExtraction,
		Size: int64(len(original)), Expanded: int64(len(original)), Location: "store:scan", Scan: intake.Passed, Syntax: intake.Passed, Bodies: intake.Passed,
		Sender: "Provider A", Recipient: "Customer B", OriginalNumber: "INV-7", StatedTotals: map[string]string{"USD": "12.5", "EUR": "7"}, Uploader: intake.Actor{ID: "uploader-1", Kind: intake.Human}}
	if _, _, err := r.Register(scanSpec); err != nil {
		t.Fatal(err)
	}
	extractor := SyntheticExtractor{Misreads: misreads}
	read, err := extractor.Extract(original)
	if err != nil {
		t.Fatal(err)
	}
	records := make([]intake.Record, len(read))
	sums := map[string]string{}
	for index, line := range read {
		records[index] = intake.Record{Key: line.Key, Digest: sum([]byte(line.Key + line.Amount + line.Currency))[:32], Amount: line.Amount, Currency: line.Currency, Locator: line.Locator}
		sums[line.Currency] = line.Amount
	}
	derived := intake.Spec{ID: "ocr", Subject: at, Document: "invoice-7", Kind: intake.EventKeys, Revision: 1, Bytes: sum(original), Role: intake.Derived, Original: "scan", Method: extractor.Method(),
		Chunks: 1, Rows: len(records), Sums: sums, Totals: intake.CallerComputed, Size: int64(len(original)), Expanded: int64(len(original)), Location: "store:ocr",
		Scan: intake.Passed, Syntax: intake.Passed, Bodies: intake.Passed, Extractor: intake.Actor{ID: "extractor-synthetic", Kind: intake.System}}
	if _, _, err := r.Register(derived); err != nil {
		return nil, truth, err
	}
	if _, err := r.Stage("ws1", "ocr", 1, records); err != nil {
		t.Fatal(err)
	}
	staged, err := r.Staged("ws1", "ocr")
	if err != nil {
		t.Fatal(err)
	}
	claim := intake.Claim{Digest: staged.Digest, Verifier: intake.Actor{ID: "verifier-1", Kind: intake.Human}, Evidence: "comparison-1"}
	for _, line := range truth.Lines {
		claim.Confirmed = append(claim.Confirmed, intake.Confirmation{Key: line.Key, Locator: line.Locator, Amount: line.Amount, Currency: line.Currency, Digest: sum([]byte(line.Key + line.Amount + line.Currency))[:32]})
	}
	return r, truth, r.Verify("ws1", "ocr", claim)
}

func TestMisreadExtractionsFailVerificationAgainstTheOriginal(t *testing.T) {
	if _, _, err := extractionWorld(t, nil); err != nil {
		t.Fatalf("a faithful extraction: %v", err)
	}
	for name, misread := range map[string]Misread{"decimal": DecimalMisread, "currency": CurrencyMisread} {
		r, _, err := extractionWorld(t, map[string]Misread{"line-1": misread})
		if !errors.Is(err, intake.ErrRejected) {
			t.Errorf("%s misread verified: %v", name, err)
			continue
		}
		if _, gaps, err := r.Seal("ws1", "ocr"); err != intake.ErrRejected || len(gaps) == 0 {
			t.Errorf("%s misread sealed: %v %v", name, gaps, err)
		}
	}
}

func TestTheSyntheticExtractorReadsItsFixtureOnly(t *testing.T) {
	extractor := SyntheticExtractor{Misreads: map[string]Misread{"a": DecimalMisread, "b": CurrencyMisread, "c": CurrencyMisread, "d": CurrencyMisread}}
	if extractor.Method() != SyntheticMethod {
		t.Error(extractor.Method())
	}
	for _, bad := range []string{"", "{}", `{"lines":[]}`, `{"lines":[{"key":"a","x":1}]}`, "%PDF-1.7"} {
		if _, err := extractor.Extract([]byte(bad)); err != ErrExtraction {
			t.Errorf("%q: %v", bad, err)
		}
	}
	read, err := extractor.Extract([]byte(`{"lines":[{"key":"a","locator":"p1","amount":"1.25","currency":"USD"},{"key":"b","locator":"p2","amount":"2","currency":"USD"},` +
		`{"key":"c","locator":"p3","amount":"3","currency":"EUR"},{"key":"d","locator":"p4","amount":"4","currency":"KRW"},{"key":"e","locator":"p5","amount":"5.5","currency":"JPY"}]}`))
	want := []Extracted{{"a", "p1", "125", "USD"}, {"b", "p2", "2", "EUR"}, {"c", "p3", "3", "USD"}, {"d", "p4", "4", "XXX"}, {"e", "p5", "5.5", "JPY"}}
	if err != nil || len(read) != len(want) {
		t.Fatalf("%+v %v", read, err)
	}
	for index := range want {
		if read[index] != want[index] {
			t.Errorf("%+v", read[index])
		}
	}
}
