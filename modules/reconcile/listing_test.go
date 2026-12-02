package reconcile

import (
	"testing"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

func linkedOnly(t *testing.T, clock *testClock, ops []Op) (*Registry, *fakeDocuments, error) {
	t.Helper()
	settings := testSettings()
	profile, err := decimal.NewProfile(settings.Profile)
	if err != nil {
		t.Fatal(err)
	}
	r, err := NewRegistry(settings.Limits, settings.Rounding, profile, clock.read, LinkedDocumentRunsOnly())
	if err != nil {
		t.Fatal(err)
	}
	documents := &fakeDocuments{answer: documentTotal()}
	if err := r.UseDocuments(documents); err != nil {
		t.Fatal(err)
	}
	return r, documents, r.Restore(ops, &memoryJournal{}, settings, DefaultProfile())
}

func TestTheProductionRegistryRefusesUnlinkedAndNonDocumentRuns(t *testing.T) {
	clock := &testClock{at: start}
	r, _, err := linkedOnly(t, clock, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantErr(t, second(r.Open(rev("posted", 1, "USD"))), ErrLinkRequired, "a caller-posted provider document")
	wantErr(t, second(r.Open(priced("p1"))), ErrLinkRequired, "an independent price")
	wantErr(t, second(r.Open(pooled("c1"))), ErrLinkRequired, "an internal cost")
	if _, err := r.OpenDocument(derivedSpec("d1"), "2026-10"); err != nil {
		t.Fatal("a linked document run is refused", err)
	}
	if ids, err := r.RunIDs("ws1"); err != nil || len(ids) != 1 || ids[0].ID != "d1" {
		t.Fatalf("a refused open was kept: %+v %v", ids, err)
	}
	if withOption(t, nil) == nil {
		t.Fatal("a nil option was accepted")
	}

	h, journal := journaled(t)
	h.open(rev("posted", 1, "USD"))
	h.open(priced("p1"))
	if _, _, err := linkedOnly(t, &testClock{at: start}, journal.ops(t)); err == nil {
		t.Fatal("replay accepted an unlinked run under the production option")
	}
	plain := newHarness(t, nil)
	plain.open(rev("posted", 1, "USD"))
	plain.open(priced("p1"))
}

func withOption(t *testing.T, option Option) error {
	t.Helper()
	_, err := NewRegistry(testLimits(), testRounding, testProfile(t), (&testClock{at: start}).read, option)
	return err
}

func TestRunIDsUseOneOrderWithEvictedFlags(t *testing.T) {
	h := newHarness(t, nil)
	if ids, err := h.r.RunIDs("ws1"); err != nil || len(ids) != 0 {
		t.Fatal("an unknown workspace lists runs", ids, err)
	}
	for _, id := range []string{"r3", "r1", "r2"} {
		h.open(inv(id, "inv-"+id, 1))
		h.post(id, bill("p", "9"))
		h.close(id)
	}
	if err := h.r.Void("ws1", "r2", VoidedBy); err != nil {
		t.Fatal(err)
	}
	h.evict(evictAll)
	other := inv("r0", "inv-x", 1)
	other.WorkspaceID = "ws2"
	h.open(other)
	ids, err := h.r.RunIDs("ws1")
	if err != nil || len(ids) != 3 || ids[0] != (RunID{ID: "r1"}) || ids[1] != (RunID{ID: "r2", Evicted: true}) || ids[2] != (RunID{ID: "r3"}) {
		t.Fatalf("%+v %v", ids, err)
	}
	wantErr(t, second(h.r.RunIDs("bad id")), ErrInvalid, "a malformed workspace")
}

func TestLineStandingMatchesReadiness(t *testing.T) {
	h, _, documents := checkedRun(t)
	standing := func() string {
		t.Helper()
		got, err := h.r.LineStanding("ws1", "d1")
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if standing() != LinesUnchecked {
		t.Fatal(standing())
	}
	documents.mu.Lock()
	documents.lines = map[string]DocumentLineRecord{"tax-1": lineRecord("1.5", "digest-tax"), "sup-1": lineRecord("0.5", "digest-sup")}
	documents.mu.Unlock()
	for _, line := range []string{"l1", "l2"} {
		if _, err := h.r.CheckLine("ws1", "d1", line); err != nil {
			t.Fatal(err)
		}
	}
	if standing() != LinesCurrent || h.ready("d1") != "ready[] determined" {
		t.Fatal(standing(), h.ready("d1"))
	}
	documents.mu.Lock()
	documents.lineErr = ErrInputsUnavailable
	documents.mu.Unlock()
	if standing() != InputsUnavailable {
		t.Fatal(standing())
	}
	documents.mu.Lock()
	documents.lineErr = nil
	documents.lines["tax-1"] = lineRecord("1.5", "digest-moved")
	documents.mu.Unlock()
	if standing() != LineSuperseded || h.ready("d1") != "not_ready[line_evidence_superseded] undetermined" || !h.view("d1").Reconciled {
		t.Fatal(standing(), h.ready("d1"))
	}
	h.open(inv("open-run", "inv-9", 1))
	if got, err := h.r.LineStanding("ws1", "open-run"); err != nil || got != LinesNotApplicable {
		t.Fatal(got, err)
	}
	wantErr(t, second(h.r.LineStanding("ws1", "none")), ErrNotFound, "an unknown run")
	wantErr(t, second(h.r.LineStanding("ws2", "d1")), ErrNotFound, "another workspace")
}

func TestAnOversizedDocumentManifestIsTemporaryAtReadiness(t *testing.T) {
	h, _, documents := checkedRun(t)
	documents.set(DocumentTotal{}, ErrSyncRows)
	if got := h.ready("d1"); got != "not_ready[inputs_unavailable lines_unchecked] undetermined" {
		t.Fatal(got)
	}
	other := derivedSpec("d2")
	other.Document = "inv-200"
	wantErr(t, second(h.r.OpenDocument(other, "2026-10")), ErrSyncRows, "an oversized manifest at open")
	documents.set(DocumentTotal{Total: "12", Manifest: 3, Content: "content-1", Artifact: "artifact-1", Lines: 2}, nil)
	if got := h.ready("d1"); got != "not_ready[lines_unchecked] undetermined" {
		t.Fatal(got)
	}
}
