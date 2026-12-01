package server

import (
	"errors"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
)

type fixedDocument struct {
	total string
}

func (d fixedDocument) Total(string, reconcile.DocumentRef) (reconcile.DocumentTotal, error) {
	return reconcile.DocumentTotal{Total: d.total, Manifest: 1, Content: "content-1", Artifact: "doc-1", Lines: 1}, nil
}

func (fixedDocument) OnPremises(string) bool { return false }

func (fixedDocument) Line(string, reconcile.DocumentRef, string) (reconcile.DocumentLineRecord, error) {
	return reconcile.DocumentLineRecord{}, reconcile.ErrLineMissing
}

type countedFixture struct {
	t    *testing.T
	p    *normalizedCharges
	run  normalize.RunView
	rows []normalize.Row
	key  normalize.CountKey
}

func newCountedFixture(t *testing.T) countedFixture {
	t.Helper()
	p, b := normalizedFixture(t, false, nil)
	if _, err := p.capture("workspace", "normalized", "first", b); err != nil {
		t.Fatal(err)
	}
	run, err := p.normal.Run("workspace", "normalized")
	if err != nil {
		t.Fatal(err)
	}
	subject := intake.Subject{WorkspaceID: "workspace", Provider: run.Spec.Mapping.Provider, Scope: run.Spec.Input.Scope, Period: run.Spec.Input.Period}
	c := countedFixture{t: t, p: p, run: run, key: normalize.CountKey{Provider: run.Spec.Mapping.Provider, Scope: run.Spec.Input.Scope, Period: run.Spec.Input.Period, Target: run.Spec.Mapping.Target}}
	for after := 0; after < run.Spec.Rows; after++ {
		records, err := p.intake.Records(subject, run.Spec.Input.Manifest, after, 1)
		if err != nil {
			t.Fatal(err)
		}
		page, err := p.normal.Rows("workspace", "normalized", after, 1)
		if err != nil {
			t.Fatal(err)
		}
		for _, out := range page.Rows {
			row := normalize.Row{Key: out.Key, Digest: records[0].Digest, Cells: map[string]normalize.Cell{}}
			for field, cell := range out.Cells {
				if cell.State == normalize.Value {
					row.Cells[field] = normalize.Cell{Text: cell.Text}
				}
			}
			c.rows = append(c.rows, row)
		}
	}
	return c
}

func (c countedFixture) open(id, version string, entries []normalize.Entry, expected string) {
	c.t.Helper()
	spec := c.run.Spec
	spec.ID, spec.Mapping.SourceVersion = id, version
	spec.Expected = map[string]map[string]string{"billed": {"USD": expected}, "effective": c.run.Spec.Expected["effective"]}
	var err error
	if spec.Revision, err = c.p.declareAdopted("workspace", spec.Mapping, 0, entries); err != nil {
		c.t.Fatal(err)
	}
	if _, err := c.p.normal.Open(spec); err != nil {
		c.t.Fatal(err)
	}
	if _, err := c.p.normal.Check("workspace", id, 1, c.rows); err != nil {
		c.t.Fatal(err)
	}
	if _, reasons, err := c.p.normal.Close("workspace", id); err != nil {
		c.t.Fatal(reasons, err)
	}
}

func (c countedFixture) registry(total string, syncRows int) *reconcile.Registry {
	c.t.Helper()
	r, err := reconcile.NewRegistry(reconcile.Limits{Runs: 10, Parts: 10, Lines: 10, Page: 10, Listed: 10, Workspaces: 4, TotalRuns: 10}, nil, c.p.sourceProfile, func() time.Time { return start })
	if err == nil {
		_, err = r.InstallProfile(reconcile.DefaultProfile())
	}
	if err == nil {
		err = r.UseDocuments(fixedDocument{total: total})
	}
	if err == nil {
		err = r.UseCounted(reconcileCounted{p: c.p}, syncRows)
	}
	if err != nil {
		c.t.Fatal(err)
	}
	return r
}

func (c countedFixture) document(id string) reconcile.RunSpec {
	return reconcile.RunSpec{WorkspaceID: "workspace", ID: id, Basis: reconcile.ProviderDocument, Issuer: c.key.Provider, Account: c.key.Scope, Document: "inv-" + id, Revision: 1,
		Currency: "USD", Input: "manifest:1", Parts: 1, Rounding: "0"}
}

func readinessOf(t *testing.T, r *reconcile.Registry, id string) reconcile.Readiness {
	t.Helper()
	out, err := r.Readiness("workspace", id)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestTheInternalSideIsTheSumOfTheCountedRun(t *testing.T) {
	c := newCountedFixture(t)
	billed := c.run.Spec.Expected["billed"]["USD"]
	r := c.registry(billed, 1000)
	if _, err := r.OpenDocument(c.document("d1"), c.key.Period); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ComputeInternal("workspace", "d1"); err != nil {
		t.Fatal(err)
	}
	link, err := r.RunCounted("workspace", "d1")
	if err != nil || link == nil || len(link.Runs) != 1 || link.Runs[0] != "normalized" || link.Rows != c.run.Spec.Rows {
		t.Fatalf("%+v %v", link, err)
	}
	if state, verdict, err := r.Close("workspace", "d1"); err != nil || state != reconcile.Closed || verdict != reconcile.Explained {
		view, _ := r.Run("workspace", "d1")
		t.Fatalf("%v %v %v: internal %s against %s", state, verdict, err, view.Internal, billed)
	}
	if out := readinessOf(t, r, "d1"); out.Verdict != reconcile.Ready {
		t.Fatalf("%+v", out)
	}
	for name, spec := range map[string]reconcile.RunSpec{
		"another account": func() reconcile.RunSpec { s := c.document("d2"); s.Account = "other-account"; return s }(),
		"another issuer":  func() reconcile.RunSpec { s := c.document("d3"); s.Issuer = "other-provider"; return s }(),
	} {
		if _, err := r.OpenDocument(spec, c.key.Period); err != nil {
			t.Fatal(err)
		}
		if _, err := r.ComputeInternal("workspace", spec.ID); !errors.Is(err, reconcile.ErrRunNotCounted) {
			t.Errorf("%s: %v", name, err)
		}
	}
	other := c.document("d4")
	if _, err := r.OpenDocument(other, "2099-01"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ComputeInternal("workspace", "d4"); !errors.Is(err, reconcile.ErrRunNotCounted) {
		t.Errorf("another period: %v", err)
	}
	euro := c.document("d5")
	euro.Currency = "EUR"
	if _, err := r.OpenDocument(euro, c.key.Period); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ComputeInternal("workspace", "d5"); !errors.Is(err, reconcile.ErrCurrencyAbsent) {
		t.Fatalf("a currency the counted run lacks: %v", err)
	}
	if view, _ := r.Run("workspace", "d5"); view.Posted != 0 {
		t.Fatal("a refused currency posted a part")
	}
	if _, err := r.ComputeInternal("workspace", "d1"); err != nil {
		t.Fatal("an identical repeat", err)
	}
	if view, _ := r.Run("workspace", "d1"); view.Posted != 1 {
		t.Fatal("a repeat posted a second part")
	}
	if parts, err := r.Parts("workspace", "d1", 0, 5); err != nil || len(parts) != 1 || parts[0].Amount != billed {
		t.Fatalf("%+v %v", parts, err)
	}
	capped := c.registry(billed, c.run.Spec.Rows-1)
	if _, err := capped.OpenDocument(c.document("d1"), c.key.Period); err != nil {
		t.Fatal(err)
	}
	if _, err := capped.ComputeInternal("workspace", "d1"); !errors.Is(err, reconcile.ErrSyncRows) {
		t.Fatalf("above the synchronous row cap: %v", err)
	}

	revision, err := c.p.normal.Revision(c.run.Spec.Mapping, c.run.Spec.Revision)
	if err != nil {
		t.Fatal(err)
	}
	c.open("same-content", "source-same", revision.Entries, billed)
	if out := readinessOf(t, r, "d1"); out.Verdict != reconcile.Ready {
		t.Fatalf("an identical candidate changes nothing: %+v", out)
	}
	if err := c.p.normal.ProposeReplacement("workspace", c.key, "same-content", SampleAdmin); err != nil {
		t.Fatal(err)
	}
	if err := c.p.normal.ApproveReplacement("workspace", c.key, "same-content", SampleAdmin, func(string) bool { return true }); !errors.Is(err, normalize.ErrRejected) {
		t.Fatalf("self-approval of the replacement: %v", err)
	}
	if out := readinessOf(t, r, "d1"); out.Verdict != reconcile.Ready {
		t.Fatalf("a proposed replacement changes nothing: %+v", out)
	}
	if err := c.p.normal.ApproveReplacement("workspace", c.key, "same-content", SampleAdmin2, func(string) bool { return true }); err != nil {
		t.Fatal(err)
	}
	if out := readinessOf(t, r, "d1"); out.Verdict != reconcile.NotReady || len(out.Reasons) != 1 || out.Reasons[0] != reconcile.InputSuperseded || out.Cost != reconcile.Undetermined {
		t.Fatalf("the recorded run was replaced: %+v", out)
	}
	if _, err := r.OpenDocument(c.document("d6"), c.key.Period); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ComputeInternal("workspace", "d6"); err != nil {
		t.Fatal(err)
	}
	if link, _ := r.RunCounted("workspace", "d6"); link == nil || link.Runs[0] != "same-content" {
		t.Fatalf("a new run uses the replacement: %+v", link)
	}
	scaled := append([]normalize.Entry(nil), revision.Entries...)
	for i := range scaled {
		if scaled[i].Field == "billed" {
			scaled[i].Transform, scaled[i].Power = normalize.Scale, 1
		}
	}
	c.open("other-content", "source-other", scaled, "50")
	if _, _, err := r.Close("workspace", "d6"); err != nil {
		t.Fatal(err)
	}
	if out := readinessOf(t, r, "d6"); len(out.Reasons) != 1 || out.Reasons[0] != reconcile.CountedConflictReason {
		t.Fatalf("a counted conflict: %+v", out)
	}
	if _, err := r.OpenDocument(c.document("d7"), c.key.Period); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ComputeInternal("workspace", "d7"); !errors.Is(err, reconcile.ErrCountedConflict) {
		t.Fatalf("a counted conflict refuses: %v", err)
	}
}

func TestOnlyRowsInTheDocumentCurrencyCount(t *testing.T) {
	row := func(key, currency, amount string, state normalize.CellState) normalize.OutRow {
		return normalize.OutRow{Key: normalize.RowKey{Kind: normalize.LocatorKeys, Document: "doc", Key: key},
			Cells: map[string]normalize.OutCell{"currency": {State: normalize.Value, Text: currency}, "billed": {State: state, Text: amount}}}
	}
	rows := []normalize.OutRow{row("a", "USD", "2", normalize.Value), row("b", "EUR", "7", normalize.Value), row("c", "USD", "3", normalize.Value)}
	got, err := matchedRows("run", rows, "billed", "currency", "USD")
	if err != nil || len(got) != 2 || got[0].Amount != "2" || got[1].Amount != "3" || got[1].Key != "locator/doc/c" {
		t.Fatalf("%+v %v", got, err)
	}
	if got, err := matchedRows("run", rows, "billed", "currency", "KRW"); err != nil || len(got) != 0 {
		t.Fatalf("%+v %v", got, err)
	}
	rows = append(rows, row("d", "USD", "", normalize.CellState("null")))
	if _, err := matchedRows("run", rows, "billed", "currency", "USD"); !errors.Is(err, reconcile.ErrRunNotCounted) {
		t.Fatalf("a billed cell without a value: %v", err)
	}
}
