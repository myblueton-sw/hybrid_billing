package intake

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

var documents = Subject{WorkspaceID: "ws1", Provider: "aws", Scope: "payer-1", Period: "2026-10", Purpose: PurposeDocument}

func entry(record Record, kind string) Record {
	record.Entry = kind
	return record
}

func documentSpec(t testing.TB, id string, chunk []Record) Spec {
	s := original(t, id, "inv-7", 1, chunk)
	s.Subject, s.Kind, s.Totals = documents, LocatorKeys, CallerComputed
	return s
}

func pinScenario(t *testing.T, h *harness) {
	t.Helper()
	h.sealRows("a1", "d1", 1, []Record{rec("k1", "1.5", "USD"), rec("k2", "2", "USD")})
	h.seal(scan("s1", "d2", 1))
	h.seal(derived(t, "x1", "d2", 1, "s1", []Record{rec("k3", "4", "USD")}), []Record{rec("k3", "4", "USD")})
	h.publish(october, 0)
}

const (
	pinContent     = "68e7d4faf870a29562df49fb85fd1c239bd8bf22afa700ffe23210d100f8430e"
	pinAttribution = "22d93b30557cfd7a1fde6a38c96a2ea4275ab86d1b2290a301e23b21f791426d"
)

var pinDigests = map[string]string{"a1": "540b92f5bdec96a82a025f03c0d210a7627399af66467135fad149205322f756", "s1": "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
	"x1": "41a0df4ee89d0265e464f2e5efccde9519e9472cf6d86db35d27001f0640fbd2"}

func checkPins(t *testing.T, h *harness) {
	t.Helper()
	view, err := h.r.Manifest(october, 1)
	if err != nil || view.Content != pinContent || view.Attribution != pinAttribution {
		t.Fatalf("the cost manifest digests changed: %s %s %v", view.Content, view.Attribution, err)
	}
	for id, want := range pinDigests {
		if got := h.view(id).Digest; got != want {
			t.Fatalf("the artifact digest of %s changed: %s", id, got)
		}
	}
}

func TestAJournalWrittenBeforePurposesReplaysUnchanged(t *testing.T) {
	data, err := os.ReadFile("testdata/journal-before-purpose.json")
	if err != nil {
		t.Fatal(err)
	}
	var ops []Op
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&ops); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, nil)
	if err := h.r.Restore(ops, &memoryJournal{}); err != nil {
		t.Fatal(err)
	}
	checkPins(t, h)
	journal := &memoryJournal{}
	live := journaled(t, nil, journal)
	pinScenario(t, live)
	checkPins(t, live)
	encoded, err := json.Marshal(journal.ops)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.TrimSpace(data), encoded) {
		t.Fatal("a cost history no longer encodes byte for byte as before")
	}
	if strings.Contains(string(encoded), "Purpose") || strings.Contains(string(encoded), "Entry") {
		t.Fatal("cost records encode the new fields")
	}
}

func TestDocumentSubjectsAreASeparateKeySpace(t *testing.T) {
	h := newHarness(t, nil)
	pinScenario(t, h)
	chunk := []Record{entry(rec("total-usd", "10", "USD"), EntryTotal), entry(rec("line-1", "6", "USD"), EntryLine), entry(rec("line-2", "4", "USD"), EntryLine)}
	s := documentSpec(t, "doc-1", chunk)
	s.StatedTotals = map[string]string{"USD": "10"}
	stated := s
	stated.Totals = SourceStated
	wantErr(t, registerErr(h.r.Register(stated)), ErrInvalid, "source-stated sums in a document subject")
	h.seal(s, chunk)
	if out := h.publish(documents, 0); out.Number != 1 {
		t.Fatal(out)
	}
	records := h.all(documents, 1)
	if len(records) != 3 || records[0].Entry == "" {
		t.Fatalf("%+v", records)
	}
	checkPins(t, h)
	if cost := h.all(october, 1); len(cost) != 3 {
		t.Fatalf("document records entered the cost manifest: %+v", cost)
	}
	if status := h.status(october); status.Differs != Same {
		t.Fatalf("the cost subject sees the document artifact: %+v", status)
	}
	wantErr(t, registerErr(h.r.Register(func() Spec { b := documentSpec(t, "doc-2", chunk); b.Kind = EventKeys; return b }())), ErrInvalid, "event keys in a document subject")
	bare := documentSpec(t, "doc-3", []Record{rec("plain", "1", "USD")})
	h.register(bare)
	wantErr(t, onlyErr(h.r.Stage("ws1", "doc-3", 1, []Record{rec("plain", "1", "USD")})), ErrInvalid, "a record without an entry in a document subject")
	cost := original(t, "cost-9", "d9", 1, []Record{rec("c", "1", "USD")})
	h.register(cost)
	wantErr(t, onlyErr(h.r.Stage("ws1", "cost-9", 1, []Record{entry(rec("c", "1", "USD"), EntryTotal)})), ErrInvalid, "an entry in a cost subject")
	wantErr(t, onlyErr(h.r.Stage("ws1", "cost-9", 1, []Record{entry(rec("c", "1", "USD"), "subtotal")})), ErrInvalid, "an unknown entry")
	odd := october
	odd.Purpose = "invoice"
	wantErr(t, onlyErr(h.r.Publish(odd, 0)), ErrInvalid, "an unknown purpose")
	if ContentDigest(h.all(october, 1)) != pinContent {
		t.Fatal("the exported content digest of a cost manifest changed")
	}
	if ContentDigest(records) == ContentDigest(stripEntries(records)) {
		t.Fatal("the entry is not part of the document content digest")
	}
}

func onlyErr[T any](_ T, err error) error { return err }

func registerErr[A, B any](_ A, _ B, err error) error { return err }

func stripEntries(records []ManifestRecord) []ManifestRecord {
	out := append([]ManifestRecord(nil), records...)
	for index := range out {
		out[index].Entry = ""
	}
	return out
}
