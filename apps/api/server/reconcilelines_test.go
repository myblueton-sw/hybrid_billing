package server

import (
	"errors"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
)

func TestLineChecksCompareWithTheDocumentLineRecords(t *testing.T) {
	f := setup(t, SeedSample).ready()
	r := f.s.reconciliation
	d := &documentFixture{t: t, f: f, subject: intake.Subject{WorkspaceID: SampleWorkspace, Provider: "aws", Scope: "acct-1", Period: "2026-10", Purpose: intake.PurposeDocument}}
	d.add("doc-1", "inv-1", 1, "aws", "10", documentRecord("total", "10", intake.EntryTotal), documentRecord("tax", "1.5", intake.EntryLine), documentRecord("usage", "8.5", intake.EntryLine))
	if _, err := r.OpenDocument(documentRun("run-1", "aws", "inv-1", 1), "2026-10"); err != nil {
		t.Fatal(err)
	}
	line := func(id, item, amount string) reconcile.Line {
		return reconcile.Line{ID: id, Category: reconcile.Tax, Amount: amount, Currency: "USD", ItemType: reconcile.DocumentLine, Item: item, Evidence: "doc:" + item}
	}
	for _, made := range []reconcile.Line{line("l1", "tax", "1.50"), line("l2", "usage", "8"), line("l3", "total", "10"), line("l4", "missing", "1")} {
		f.must(errOf(r.Explain(SampleWorkspace, "run-1", made)))
	}
	check, err := r.CheckLine(SampleWorkspace, "run-1", "l1")
	if err != nil || check.Amount != "1.5" || check.Artifact != "doc-1" || check.Extracted {
		t.Fatalf("%+v %v", check, err)
	}
	for id, want := range map[string]error{"l2": reconcile.ErrLineMismatch, "l3": reconcile.ErrLineMissing, "l4": reconcile.ErrLineMissing} {
		if _, err := r.CheckLine(SampleWorkspace, "run-1", id); !errors.Is(err, want) {
			t.Errorf("%s: %v", id, err)
		}
	}
	if view, err := r.Run(SampleWorkspace, "run-1"); err != nil || view.Reconciled || view.Unchecked != 3 {
		t.Fatalf("%+v %v", view, err)
	}
	d.add("doc-1b", "inv-1", 2, "aws", "10", documentRecord("total", "10", intake.EntryTotal), documentRecord("tax", "1.5", intake.EntryLine), documentRecord("usage", "8.5", intake.EntryLine))
	if _, err := r.CheckLine(SampleWorkspace, "run-1", "l2"); !errors.Is(err, reconcile.ErrRevisionNewer) {
		t.Fatalf("a newer document revision: %v", err)
	}
	if again, err := r.CheckLine(SampleWorkspace, "run-1", "l1"); err != nil || again != check {
		t.Fatal("a recorded check is returned as recorded", again, err)
	}
}
