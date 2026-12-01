package server

import (
	"errors"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
)

func TestADifferentRunOnTheCountedManifestBlocksCapture(t *testing.T) {
	p, b := normalizedFixture(t, false, nil)
	if _, err := p.capture("workspace", "normalized", "first", b); err != nil {
		t.Fatal(err)
	}
	p.domain.Lock()
	run, err := p.normal.Run("workspace", "normalized")
	if err != nil {
		t.Fatal(err)
	}
	revision, err := p.normal.Revision(run.Spec.Mapping, run.Spec.Revision)
	if err != nil {
		t.Fatal(err)
	}
	subject := intake.Subject{WorkspaceID: "workspace", Provider: run.Spec.Mapping.Provider, Scope: run.Spec.Input.Scope, Period: run.Spec.Input.Period}
	digests := map[normalize.RowKey]string{}
	var outs []normalize.OutRow
	for after := 0; after < run.Spec.Rows; after++ {
		records, err := p.intake.Records(subject, run.Spec.Input.Manifest, after, 1)
		if err != nil {
			t.Fatal(err)
		}
		digests[normalize.RowKey{Kind: normalize.KeyKind(records[0].Kind), Document: records[0].Document, Key: records[0].Key}] = records[0].Digest
		page, err := p.normal.Rows("workspace", "normalized", after, 1)
		if err != nil {
			t.Fatal(err)
		}
		outs = append(outs, page.Rows...)
	}
	var rows []normalize.Row
	for _, out := range outs {
		row := normalize.Row{Key: out.Key, Digest: digests[out.Key], Cells: map[string]normalize.Cell{}}
		for field, cell := range out.Cells {
			if cell.State == normalize.Value {
				row.Cells[field] = normalize.Cell{Text: cell.Text}
			}
		}
		rows = append(rows, row)
	}
	open := func(id, version string, entries []normalize.Entry, expected string) {
		t.Helper()
		spec := run.Spec
		spec.ID, spec.Mapping.SourceVersion = id, version
		spec.Expected = map[string]map[string]string{"billed": {"USD": expected}, "effective": run.Spec.Expected["effective"]}
		if spec.Revision, err = p.declareAdopted("workspace", spec.Mapping, 0, entries); err != nil {
			t.Fatal(err)
		}
		if _, err := p.normal.Open(spec); err != nil {
			t.Fatal(err)
		}
		if _, err := p.normal.Check("workspace", id, 1, rows); err != nil {
			t.Fatal(err)
		}
		if _, reasons, err := p.normal.Close("workspace", id); err != nil {
			t.Fatal(reasons, err)
		}
	}
	key := normalize.CountKey{Provider: run.Spec.Mapping.Provider, Scope: run.Spec.Input.Scope, Period: run.Spec.Input.Period, Target: run.Spec.Mapping.Target}
	open("same-content", "source-same", revision.Entries, run.Spec.Expected["billed"]["USD"])
	if view, err := p.normal.Effective("workspace", key); err != nil || view.Run != "normalized" || !view.Usable {
		t.Fatalf("identical content changes nothing: %+v %v", view, err)
	}
	scaled := append([]normalize.Entry(nil), revision.Entries...)
	for i := range scaled {
		if scaled[i].Field == "billed" {
			scaled[i].Transform, scaled[i].Power = normalize.Scale, 1
		}
	}
	open("other-content", "source-other", scaled, "50")
	view, err := p.normal.Effective("workspace", key)
	if err != nil || view.Run != "normalized" || view.Usable || view.Standing != normalize.CountedConflict {
		t.Fatalf("%+v %v", view, err)
	}
	p.domain.Unlock()
	if _, err := p.capture("workspace", "normalized", "second", b); !errors.Is(err, errCandidateConflict) {
		t.Fatal("capture under a counted conflict", err)
	}
	if err := p.normal.ProposeReplacement("workspace", key, "normalized", SampleAdmin); !errors.Is(err, normalize.ErrRejected) {
		t.Fatal(err)
	}
	if err := p.normal.ProposeReplacement("workspace", key, "same-content", SampleAdmin); err != nil {
		t.Fatal(err)
	}
	if err := p.normal.ApproveReplacement("workspace", key, "same-content", SampleAdmin2, func(string) bool { return true }); err != nil {
		t.Fatal(err)
	}
	if view, err := p.normal.Effective("workspace", key); err != nil || view.Run != "same-content" || !view.Usable {
		t.Fatalf("a replacement resolves the conflict: %+v %v", view, err)
	}
}
