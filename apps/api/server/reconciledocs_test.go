package server

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type documentFixture struct {
	t       *testing.T
	f       world
	subject intake.Subject
	number  uint64
}

func hexOf(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func documentRecord(key, amount, entry string) intake.Record {
	return intake.Record{Key: key, Digest: hexOf(key + amount)[:32], Amount: amount, Currency: "USD", Locator: "pdf:" + key, Entry: entry}
}

func (d *documentFixture) add(id, document string, revision uint64, sender, stated string, records ...intake.Record) {
	d.t.Helper()
	profile := d.f.s.chargeProducer.sourceProfile
	total, err := decimal.Parse(profile, "0")
	if err != nil {
		d.t.Fatal(err)
	}
	for _, record := range records {
		amount, err := decimal.Parse(profile, record.Amount)
		if err == nil {
			total, err = decimal.Add(profile, total, amount)
		}
		if err != nil {
			d.t.Fatal(err)
		}
	}
	sum := total.String()
	spec := intake.Spec{ID: id, Subject: d.subject, Document: document, Kind: intake.LocatorKeys, Revision: revision, Bytes: hexOf(id), Role: intake.Original, Holds: intake.Rows,
		Chunks: 1, Rows: len(records), Sums: map[string]string{"USD": sum}, Totals: intake.CallerComputed, Size: 100, Expanded: 200, Location: "store:" + id,
		Scan: intake.Passed, Syntax: intake.Passed, Bodies: intake.Passed, Sender: sender, Recipient: d.subject.Scope, OriginalNumber: document,
		StatedTotals: map[string]string{"USD": stated}, Uploader: intake.Actor{ID: "uploader:1", Kind: intake.Human}}
	r := d.f.s.chargeProducer.intake
	if _, _, err := r.Register(spec); err != nil {
		d.t.Fatal(id, err)
	}
	if _, err := r.Stage(d.subject.WorkspaceID, id, 1, records); err != nil {
		d.t.Fatal(id, err)
	}
	if state, gaps, err := r.Seal(d.subject.WorkspaceID, id); err != nil || state != intake.Sealed {
		d.t.Fatal(id, state, gaps, err)
	}
	out, err := r.Publish(d.subject, d.number)
	if err != nil {
		d.t.Fatal(id, out, err)
	}
	d.number = out.Number
}

func (d *documentFixture) extract(id, document string, records ...intake.Record) {
	d.t.Helper()
	r := d.f.s.chargeProducer.intake
	scan := intake.Spec{ID: id + "-scan", Subject: d.subject, Document: document, Kind: intake.LocatorKeys, Revision: 1, Bytes: hexOf(id + "-scan"), Role: intake.Original,
		Holds: intake.AwaitingExtraction, Size: 100, Expanded: 200, Location: "store:" + id + "-scan", Scan: intake.Passed, Syntax: intake.Passed, Bodies: intake.Passed,
		Sender: d.subject.Provider, Recipient: d.subject.Scope, OriginalNumber: document, StatedTotals: map[string]string{"USD": "10"}, Uploader: intake.Actor{ID: "uploader:1", Kind: intake.Human}}
	if _, _, err := r.Register(scan); err != nil {
		d.t.Fatal(err)
	}
	if state, gaps, err := r.Seal(d.subject.WorkspaceID, scan.ID); err != nil || state != intake.Sealed {
		d.t.Fatal(state, gaps, err)
	}
	texts := make([]string, 0, len(records))
	for _, record := range records {
		texts = append(texts, record.Amount)
	}
	sum, ok := reconcile.SumAmounts(d.f.s.chargeProducer.sourceProfile, texts)
	if !ok {
		d.t.Fatal("sum")
	}
	spec := intake.Spec{ID: id, Subject: d.subject, Document: document, Kind: intake.LocatorKeys, Revision: 1, Bytes: hexOf(id), Role: intake.Derived, Original: scan.ID, Method: "ocr:v1",
		Chunks: 1, Rows: len(records), Sums: map[string]string{"USD": sum}, Totals: intake.CallerComputed, Size: 100, Expanded: 200, Location: "store:" + id,
		Scan: intake.Passed, Syntax: intake.Passed, Bodies: intake.Passed, Extractor: intake.Actor{ID: "extractor:1", Kind: intake.System}}
	if _, _, err := r.Register(spec); err != nil {
		d.t.Fatal(err)
	}
	if _, err := r.Stage(d.subject.WorkspaceID, id, 1, records); err != nil {
		d.t.Fatal(err)
	}
	staged, err := r.Staged(d.subject.WorkspaceID, id)
	if err != nil {
		d.t.Fatal(err)
	}
	claim := intake.Claim{Digest: staged.Digest, Verifier: intake.Actor{ID: "verifier:1", Kind: intake.Human}, Evidence: "evidence:1"}
	for _, record := range records {
		claim.Confirmed = append(claim.Confirmed, intake.Confirmation{Key: record.Key, Locator: record.Locator, Amount: record.Amount, Currency: record.Currency, Digest: record.Digest, Entry: record.Entry})
	}
	if err := r.Verify(d.subject.WorkspaceID, id, claim); err != nil {
		d.t.Fatal(err)
	}
	if state, gaps, err := r.Seal(d.subject.WorkspaceID, id); err != nil || state != intake.Sealed {
		d.t.Fatal(state, gaps, err)
	}
	out, err := r.Publish(d.subject, d.number)
	if err != nil {
		d.t.Fatal(out, err)
	}
	d.number = out.Number
}

func documentRun(id, issuer, document string, revision int) reconcile.RunSpec {
	return reconcile.RunSpec{WorkspaceID: SampleWorkspace, ID: id, Basis: reconcile.ProviderDocument, Issuer: issuer, Account: "acct-1", Document: document, Revision: revision,
		Currency: "USD", Input: "manifest:1", Parts: 1, Rounding: "0"}
}

func TestDocumentTotalsComeFromEligibleIntakeRecords(t *testing.T) {
	f := setup(t, SeedSample).ready()
	p := f.s.chargeProducer
	r := f.s.reconciliation
	key := sampleCountKey(t, p)
	run, err := p.normal.Run(SampleWorkspace, "sample-normalized-charge")
	f.must(err)
	cost := intake.Subject{WorkspaceID: SampleWorkspace, Provider: run.Spec.Mapping.Provider, Scope: run.Spec.Input.Scope, Period: run.Spec.Input.Period}
	before, err := p.intake.Status(cost)
	f.must(err)
	counted, err := p.normal.Effective(SampleWorkspace, key)
	f.must(err)
	shadow := &documentFixture{t: t, f: f, subject: cost}
	shadow.subject.Purpose = intake.PurposeDocument
	shadow.add("shadow-1", "inv-shadow", 1, cost.Provider, "5", documentRecord("t", "5", intake.EntryTotal), documentRecord("l", "5", intake.EntryLine))
	after, err := p.intake.Status(cost)
	f.must(err)
	if after.Latest != before.Latest || after.Differs != before.Differs {
		t.Fatalf("document records reached the cost subject: %+v %+v", before, after)
	}
	if again, err := p.normal.Effective(SampleWorkspace, key); err != nil || again.Run != counted.Run || again.Standing != counted.Standing || again.Manifest != counted.Manifest {
		t.Fatalf("the counted cost run changed: %+v %+v %v", counted, again, err)
	}
	spec, err := p.normal.Run(SampleWorkspace, "sample-normalized-charge")
	f.must(err)
	shifted := spec.Spec
	shifted.ID, shifted.Input.Purpose = "document-normalize", intake.PurposeDocument
	if _, err := p.normal.Open(shifted); !errors.Is(err, normalize.ErrNotCost) {
		t.Fatalf("normalize opened a document subject: %v", err)
	}

	d := &documentFixture{t: t, f: f, subject: intake.Subject{WorkspaceID: SampleWorkspace, Provider: "aws", Scope: "acct-1", Period: "2026-10", Purpose: intake.PurposeDocument}}
	d.add("doc-1", "inv-1", 1, "aws", "10", documentRecord("total", "10", intake.EntryTotal), documentRecord("l1", "6", intake.EntryLine), documentRecord("l2", "4", intake.EntryLine))
	d.add("doc-2", "inv-2", 1, "aws", "12", documentRecord("total", "12", intake.EntryTotal), documentRecord("l1", "6", intake.EntryLine), documentRecord("l2", "4", intake.EntryLine))
	d.add("doc-3", "inv-3", 1, "gcp", "10", documentRecord("total", "10", intake.EntryTotal), documentRecord("l1", "10", intake.EntryLine))
	d.add("doc-4", "inv-4", 1, "aws", "10", documentRecord("total", "10", intake.EntryTotal), documentRecord("total-2", "10", intake.EntryTotal), documentRecord("l1", "10", intake.EntryLine))
	d.extract("ext-5", "inv-5", documentRecord("total", "10", intake.EntryTotal), documentRecord("l1", "6", intake.EntryLine), documentRecord("l2", "4", intake.EntryLine))
	d.extract("ext-6", "inv-6", documentRecord("total", "10", intake.EntryTotal), documentRecord("l1", "6", intake.EntryLine), documentRecord("l2", "3", intake.EntryLine))
	if _, err := r.OpenDocument(documentRun("run-5x", "aws", "inv-5", 1), "2026-10"); err != nil {
		t.Fatal("a verified extraction whose lines match its total", err)
	}
	if link, err := r.RunDocument(SampleWorkspace, "run-5x"); err != nil || link == nil || !link.Extracted || link.Lines != 2 {
		t.Fatal(link, err)
	}
	if _, err := r.OpenDocument(documentRun("run-6x", "aws", "inv-6", 1), "2026-10"); !errors.Is(err, reconcile.ErrTotalNotEligible) {
		t.Fatalf("a verified extraction whose lines differ from its total: %v", err)
	}
	if state, err := r.OpenDocument(documentRun("run-1", "aws", "inv-1", 1), "2026-10"); err != nil || state != reconcile.Open {
		t.Fatal(state, err)
	}
	view, err := r.Run(SampleWorkspace, "run-1")
	f.must(err)
	link, err := r.RunDocument(SampleWorkspace, "run-1")
	if err != nil || view.Spec.Total != "10" || link == nil || link.Artifact != "doc-1" || link.Lines != 2 || link.Extracted {
		t.Fatalf("%+v %+v %v", view.Spec, link, err)
	}
	for name, c := range map[string]struct {
		spec reconcile.RunSpec
		want error
	}{
		"a stated total that differs from the lines": {documentRun("run-2", "aws", "inv-2", 1), reconcile.ErrTotalNotEligible},
		"another sender":           {documentRun("run-3", "gcp", "inv-3", 1), reconcile.ErrTotalNotEligible},
		"metadata that differs":    {documentRun("run-3", "aws", "inv-3", 1), reconcile.ErrMetadataDiffers},
		"two totals":               {documentRun("run-4", "aws", "inv-4", 1), reconcile.ErrTotalNotEligible},
		"no document":              {documentRun("run-5", "aws", "inv-9", 1), reconcile.ErrTotalNotEligible},
		"an older revision asked":  {documentRun("run-6", "aws", "inv-1", 2), reconcile.ErrTotalNotEligible},
		"an on-premises document":  {documentRun("run-7", "vmware", "inv-1", 1), reconcile.ErrOnPremises},
		"another currency's total": {func() reconcile.RunSpec { s := documentRun("run-8", "aws", "inv-1", 1); s.Currency = "EUR"; return s }(), reconcile.ErrTotalNotEligible},
	} {
		if _, err := r.OpenDocument(c.spec, "2026-10"); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := r.Post(SampleWorkspace, "run-1", reconcile.Part{ID: "p1", Amount: "10", Currency: "USD", Kind: reconcile.Billed, Source: "run:1"}); !errors.Is(err, reconcile.ErrRejected) {
		t.Fatalf("a caller-posted part on a document run: %v", err)
	}
	if ready, err := r.Readiness(SampleWorkspace, "run-1"); err != nil || len(ready.Reasons) != 1 || ready.Reasons[0] != reconcile.NotClosed {
		t.Fatalf("%+v %v", ready, err)
	}
	d.add("doc-1b", "inv-1", 2, "aws", "11", documentRecord("total", "11", intake.EntryTotal), documentRecord("l1", "11", intake.EntryLine))
	if ready, err := r.Readiness(SampleWorkspace, "run-1"); err != nil || ready.Verdict != reconcile.NotReady || len(ready.Reasons) != 2 || ready.Reasons[1] != reconcile.InputSuperseded {
		t.Fatalf("a newer document revision: %+v %v", ready, err)
	}
	if _, err := r.OpenDocument(documentRun("run-9", "aws", "inv-1", 1), "2026-10"); !errors.Is(err, reconcile.ErrRevisionNewer) {
		t.Fatalf("the superseded revision: %v", err)
	}
}
