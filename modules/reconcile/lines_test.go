package reconcile

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func lineRecord(amount, digest string) DocumentLineRecord {
	return DocumentLineRecord{Amount: amount, Currency: "USD", Digest: digest, Artifact: "artifact-1"}
}

func checkedRun(t *testing.T) (*harness, *memoryJournal, *fakeDocuments) {
	t.Helper()
	h, journal, documents, _ := countedHarness(t, 10)
	documents.set(DocumentTotal{Total: "12", Manifest: 3, Content: "content-1", Artifact: "artifact-1", Lines: 2}, nil)
	if _, err := h.r.OpenDocument(derivedSpec("d1"), "2026-10"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ComputeInternal("ws1", "d1"); err != nil {
		t.Fatal(err)
	}
	tax := explain("l1", Tax, "1.5", "tax-1")
	support := explain("l2", Support, "0.5", "sup-1")
	h.explain("d1", tax, support)
	if h.close("d1") != Explained {
		t.Fatal("not explained")
	}
	return h, journal, documents
}

func TestLinesAreCheckedByTheServerBeforeARunIsReconciled(t *testing.T) {
	h, journal, documents := checkedRun(t)
	if view := h.view("d1"); view.Reconciled || view.Unchecked != 2 || view.Verdict != Explained {
		t.Fatalf("explained is not reconciled: %+v", view)
	}
	if h.ready("d1") != "not_ready[lines_unchecked] undetermined" {
		t.Fatal(h.ready("d1"))
	}
	wantErr(t, second(h.r.CheckLine("ws1", "d1", "l1")), ErrLineMissing, "no line record")
	documents.mu.Lock()
	documents.lines = map[string]DocumentLineRecord{"tax-1": lineRecord("1.50", "digest-tax"), "sup-1": lineRecord("0.4", "digest-sup")}
	documents.mu.Unlock()
	wantErr(t, second(h.r.CheckLine("ws1", "d1", "l2")), ErrLineMismatch, "an amount that differs")
	other := lineRecord("0.5", "digest-sup")
	other.Currency = "EUR"
	documents.mu.Lock()
	documents.lines["sup-1"] = other
	documents.mu.Unlock()
	wantErr(t, second(h.r.CheckLine("ws1", "d1", "l2")), ErrLineMismatch, "a currency that differs")
	moved := lineRecord("0.5", "digest-sup")
	moved.Artifact = "artifact-2"
	documents.mu.Lock()
	documents.lines["sup-1"] = moved
	documents.mu.Unlock()
	wantErr(t, second(h.r.CheckLine("ws1", "d1", "l2")), ErrInputSuperseded, "a line record of another artifact")
	wantErr(t, second(h.r.CheckLine("ws1", "d1", "l9")), ErrNotFound, "an unknown line")
	if _, unchecked, err := h.r.LineChecks("ws1", "d1"); err != nil || len(unchecked) != 2 {
		t.Fatal("a refused check was recorded", unchecked, err)
	}
	check, err := h.r.CheckLine("ws1", "d1", "l1")
	if err != nil || check.Amount != "1.5" || check.Digest != "digest-tax" || check.Item != "tax-1" {
		t.Fatal(check, err)
	}
	if again, err := h.r.CheckLine("ws1", "d1", "l1"); err != nil || again != check {
		t.Fatal("a repeated check", again, err)
	}
	if view := h.view("d1"); view.Reconciled || view.Unchecked != 1 {
		t.Fatal("one unchecked line keeps the run explained", view)
	}
	documents.mu.Lock()
	documents.lines["sup-1"] = lineRecord("0.50", "digest-sup")
	documents.mu.Unlock()
	if _, err := h.r.CheckLine("ws1", "d1", "l2"); err != nil {
		t.Fatal(err)
	}
	if view := h.view("d1"); !view.Reconciled || view.Unchecked != 0 {
		t.Fatal("every line passed", view)
	}
	if h.ready("d1") != "ready[] determined" {
		t.Fatal(h.ready("d1"))
	}
	documents.mu.Lock()
	documents.lineErr = ErrInputsUnavailable
	documents.mu.Unlock()
	if h.ready("d1") != "not_ready[inputs_unavailable] undetermined" {
		t.Fatal(h.ready("d1"))
	}
	documents.mu.Lock()
	documents.lineErr = nil
	documents.mu.Unlock()
	if h.ready("d1") != "ready[] determined" {
		t.Fatal("unavailable evidence did not recover", h.ready("d1"))
	}
	documents.mu.Lock()
	documents.lines["tax-1"] = lineRecord("1.5", "digest-tax-2")
	documents.mu.Unlock()
	if h.ready("d1") != "not_ready[line_evidence_superseded] undetermined" {
		t.Fatal(h.ready("d1"))
	}
	documents.mu.Lock()
	documents.lineErr = ErrRevisionNewer
	documents.mu.Unlock()
	if h.ready("d1") != "not_ready[line_evidence_superseded] undetermined" {
		t.Fatal(h.ready("d1"))
	}
	if view := h.view("d1"); !view.Reconciled {
		t.Fatal("the stored checks are unchanged; readiness rechecks them at use")
	}
	calls := documents.calls
	restarted, _, err := restart(t, h.clock, journal.ops(t), testSettings())
	if err != nil || restarted.dump() != h.r.dump() || documents.calls != calls {
		t.Fatal("line checks do not replay from the record", err)
	}
	if view, _ := restarted.Run("ws1", "d1"); !view.Reconciled {
		t.Fatal("the replayed run lost its checks")
	}
}

func TestNoOneCanAssertALineCheck(t *testing.T) {
	encoded, err := json.Marshal(Line{})
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{"Check", "Verified", "Passed"} {
		if strings.Contains(string(encoded), word) {
			t.Fatalf("a line carries a check field: %s", encoded)
		}
	}
	h, journal, documents := checkedRun(t)
	documents.mu.Lock()
	documents.lines = map[string]DocumentLineRecord{"tax-1": lineRecord("1.5", "digest-tax"), "sup-1": lineRecord("0.5", "digest-sup")}
	documents.mu.Unlock()
	if view := h.view("d1"); view.Reconciled {
		t.Fatal("explaining a line checked it")
	}
	ops := journal.ops(t)
	last := ops[len(ops)-1]
	forged := Op{Kind: OpCheckLine, At: last.At, Workspace: "ws1", ID: "d1", Checked: &LineCheck{Line: "l1", Item: "tax-1", Amount: "9", Currency: "USD", Digest: "digest-tax", Artifact: "artifact-1", At: last.At}}
	if _, _, err := restart(t, h.clock, append(ops, forged), testSettings()); !errors.Is(err, ErrJournal) {
		t.Fatalf("a forged check record replays: %v", err)
	}
	if _, err := h.r.CheckLine("ws1", "d1", "l1"); err != nil {
		t.Fatal(err)
	}
	ops = journal.ops(t)
	if _, _, err := restart(t, h.clock, append(ops, ops[len(ops)-1]), testSettings()); !errors.Is(err, ErrJournal) {
		t.Fatalf("a repeated check record replays: %v", err)
	}
	h.open(rev("posted", 1, "EUR"))
	h.explain("posted", Line{ID: "e1", Category: Tax, Amount: "1", Currency: "EUR", ItemType: DocumentLine, Item: "tax-e", Evidence: "doc:e"})
	wantErr(t, second(h.r.CheckLine("ws1", "posted", "e1")), ErrRejected, "a caller-posted run")
	spec := derivedSpec("d2")
	spec.Document = "inv-2"
	if _, err := h.r.OpenDocument(spec, "2026-10"); err != nil {
		t.Fatal(err)
	}
	h.explain("d2", Line{ID: "l3", Category: Credit, Amount: "1", Currency: "USD", ItemType: InternalItem, Item: "credit-1", Evidence: "e"})
	wantErr(t, second(h.r.CheckLine("ws1", "d2", "l3")), ErrLineUnsupported, "an internal item")
}
