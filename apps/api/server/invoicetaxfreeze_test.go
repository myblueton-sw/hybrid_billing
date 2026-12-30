package server

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/invoicetax"
)

type taxFixture struct {
	w               world
	reader, decider identity.Verifier
	terms           taxBundle
	op              taxOperation
	dir             string
	revision        uint64
	book            *taxFreeze
}

func setupFreeze(t *testing.T) *taxFixture {
	t.Helper()
	w, a, digest := approvedCharge(t)
	c, err := w.s.chargeProducer.candidates.financialCandidate(SampleWorkspace, "subject-candidate")
	w.must(err)
	b := discountedTaxBundle(c)
	h := &taxFixture{w: w, reader: a.verifier(w), decider: w.as(AdminLogin).verifier(w), terms: b, revision: 1, op: taxOperation{Action: "prepare", Request: "current-charge", ChargeDigest: digest, Revision: 1}, dir: filepath.Join(t.TempDir(), "ledger")}
	h.open(t)
	t.Cleanup(func() { h.book.close() })
	return h
}

func (h *taxFixture) resolve(ws, request string) (uint64, taxBundle, error) {
	if ws != SampleWorkspace || request != h.op.Request {
		return 0, taxBundle{}, errTaxEvidence
	}
	return h.revision, h.terms, nil
}

func (h *taxFixture) open(t *testing.T) {
	t.Helper()
	book, err := h.w.s.openTaxFreeze(h.dir, h.resolve)
	if err != nil {
		t.Fatal(err)
	}
	h.book = book
}

func (h *taxFixture) call(t *testing.T, actor identity.Verifier, action, digest, status string) taxReceipt {
	t.Helper()
	op := h.op
	op.Action, op.Expected = action, digest
	r, err := h.book.execute(actor, op)
	if status == "" {
		if err != errTaxEvidence || !reflect.DeepEqual(r, taxReceipt{}) {
			t.Fatalf("%s expected empty refusal, got %s %v", action, r.Status, err)
		}
	} else if err != nil || r.Status != status || !validPlanHash(r.Digest) {
		t.Fatalf("%s expected %s, got %s %v", action, status, r.Status, err)
	}
	return r
}

func TestInvoiceTaxFreezeLifecycle(t *testing.T) {
	h := setupFreeze(t)
	h.call(t, h.decider, "prepare", "", "")
	h.call(t, identity.Verifier{}, "prepare", "", "")
	draft := h.call(t, h.reader, "prepare", "", "pending")
	d := draft.Digest
	if draft.Snapshot.Preview.Calculation.Total.Gross != 1350 || len(draft.Snapshot.Rounding) != 2 || len(draft.Snapshot.Preview.Allocations) != 2 {
		t.Fatal("missing frozen values")
	}
	h.call(t, h.reader, "read", d, "")
	h.call(t, h.reader, "confirm", d, "")
	h.call(t, h.decider, "confirm", "wrong", "")
	h.call(t, h.decider, "inspect", d, "pending")
	draft.Snapshot.Preview.Calculation.Total.Gross = 0
	draft.Snapshot.Preview.Evidence.Lines[0].Location = "altered"
	slices.Reverse(h.terms.Lines)
	slices.Reverse(h.terms.Terms)
	if retry := h.call(t, h.reader, "prepare", "", "pending"); retry.Digest != d || retry.Snapshot.Preview.Calculation.Total.Gross != 1350 {
		t.Fatal("aliased or noncanonical")
	}
	h.call(t, h.decider, "confirm", d, "approved")
	h.call(t, h.decider, "confirm", d, "approved")
	h.call(t, h.reader, "read", d, "approved")
	if h.book.count != 2 {
		t.Fatal("duplicate append")
	}
	if err := h.book.close(); err != nil {
		t.Fatal(err)
	}
	h.open(t)
	h.call(t, h.reader, "read", d, "approved")
	h.call(t, h.decider, "confirm", d, "approved")
	h.terms.Lines[0].Location = "new-evidence"
	h.call(t, h.reader, "read", d, "")
	h.call(t, h.reader, "prepare", "", "")
	h.revision++
	h.call(t, h.decider, "confirm", d, "")
	h.op.Revision = h.revision
	next := h.call(t, h.reader, "prepare", "", "pending")
	if next.Digest == d {
		t.Fatal("stale digest")
	}
	h.call(t, h.decider, "confirm", d, "")
	h.call(t, h.decider, "confirm", next.Digest, "approved")
	h.revision = 1
	h.op.Revision = 1
	h.call(t, h.reader, "read", d, "")
	h.call(t, h.reader, "prepare", "", "")
}

func TestInvoiceTaxFreezeHoldAndCeiling(t *testing.T) {
	h := setupFreeze(t)
	h.terms.Discounts = nil
	for i := range h.terms.Lines {
		h.terms.Lines[i].DiscountID = ""
		h.terms.Lines[i].TaxPoint = "2026-10-31"
	}
	draft := h.call(t, h.reader, "prepare", "", "pending")
	if draft.Snapshot.Preview.Calculation.Total.Gross != 1651 {
		t.Fatal("ceiling fixture")
	}
	h.call(t, h.decider, "confirm", draft.Digest, "")
	h.terms.Lines[0].Treatment = invoicetax.Pending
	h.terms.Lines[0].Reason = "waiting"
	h.op.Revision = 2
	h.revision = 2
	held := h.call(t, h.reader, "prepare", "", "blocked")
	h.call(t, h.decider, "confirm", held.Digest, "")
	h.call(t, h.reader, "read", held.Digest, "")
	h.book.close()
	h.open(t)
	retry := h.call(t, h.reader, "prepare", "", "blocked")
	if !reflect.DeepEqual(retry, held) || retry.Snapshot.Preview.Calculation.Total != nil || h.book.count != 2 {
		t.Fatal("blocked replay")
	}
}

func TestInvoiceTaxFreezeRace(t *testing.T) {
	h := setupFreeze(t)
	for _, action := range []string{"prepare", "confirm"} {
		op := h.op
		actor := h.reader
		if action == "confirm" {
			op.Action = action
			actor = h.decider
			op.Expected = h.book.latest[op.Request].Digest
		}
		done := make(chan error, 8)
		for range 8 {
			go func() { _, e := h.book.execute(actor, op); done <- e }()
		}
		for range 8 {
			if e := <-done; e != nil {
				t.Fatal(e)
			}
		}
	}
	if h.book.count != 2 {
		t.Fatal("concurrent duplicate")
	}
	d := h.book.latest[h.op.Request].Digest
	h.w.must(h.w.s.admin.RevokeGrant("candidate-"+SampleAdmin2, 1))
	h.call(t, h.reader, "read", d, "")
	h.w.must(h.w.s.identity.Boundary().EndSession(h.decider))
	h.call(t, h.decider, "confirm", d, "")
}

func TestInvoiceTaxFreezeWriteAndRecovery(t *testing.T) {
	h := setupFreeze(t)
	draft := h.call(t, h.reader, "prepare", "", "pending")
	if err := h.book.journal.Close(); err != nil {
		t.Fatal(err)
	}
	h.call(t, h.decider, "confirm", draft.Digest, "")
	if !h.book.stopped || h.book.count != 1 || h.book.latest[h.op.Request].ConfirmedBy != "" {
		t.Fatal("failed append published")
	}
	h.call(t, h.reader, "prepare", "", "")
	h.open(t)
	h.call(t, h.reader, "read", draft.Digest, "")
	h.call(t, h.decider, "confirm", draft.Digest, "approved")
	old := h.book.latest[h.op.Request]
	h.book.close()
	j, _, err := appendjournal.Open(appendjournal.Options{Dir: h.dir, Name: "invoice-tax", MaxBytes: 32 << 20})
	if err != nil {
		t.Fatal(err)
	}
	draft.Snapshot.Revision++
	draft.Snapshot.Preview.Calculation.Total.Gross++
	old.Data, err = json.Marshal(draft.Snapshot)
	if err != nil {
		t.Fatal(err)
	}
	old.Revision++
	old.ConfirmedBy, old.ConfirmedAt = "", ""
	if err := j.Append(taxEventKind, old); err != nil {
		t.Fatal(err)
	}
	j.Close()
	if bad, e := h.w.s.openTaxFreeze(h.dir, h.resolve); e == nil {
		bad.close()
		t.Fatal("accepted changed payload")
	}
}

func TestInvoiceTaxFreezeCurrentEvidence(t *testing.T) {
	h := setupFreeze(t)
	d := h.call(t, h.reader, "prepare", "", "pending").Digest
	h.call(t, h.decider, "confirm", d, "approved")
	s := h.w.s
	original := s.financialCharges[h.op.Request]
	for _, change := range []func(*financialChargeBinding){
		func(b *financialChargeBinding) { b.Subject.Amount = "14" },
		func(b *financialChargeBinding) { b.Subject.Currency = "EUR" },
		func(b *financialChargeBinding) { b.Subject.Stage = "other" },
		func(b *financialChargeBinding) { b.Workspace = "foreign" },
	} {
		b := original
		change(&b)
		s.financialCharges[h.op.Request] = b
		h.call(t, h.reader, "read", d, "")
	}
	s.financialCharges[h.op.Request] = original
	h.call(t, h.reader, "read", d, "approved")
	for _, grant := range s.admin.Grants() {
		if grant.SubjectID == SampleAdmin && grant.Terms.Kind == "charge_approval" && grant.Active {
			h.w.must(s.admin.RevokeGrant(grant.ID, grant.Version))
		}
	}
	h.call(t, h.reader, "read", d, "")
}

func TestInvoiceTaxFreezeRounding(t *testing.T) {
	scale := 2
	p := invoicetax.Profile{Currency: "USD", Scale: &scale, RatePPM: 100000, Rounding: invoicetax.HalfUp, Boundary: invoicetax.PerLine}
	scope := invoicetax.DiscountScope{DocumentID: "invoice", Jurisdiction: "test", Version: "v1"}
	for _, tc := range []struct {
		basis    invoicetax.Basis
		discount int64
		want     taxRound
	}{
		{invoicetax.Inclusive, 100, taxRound{"line", 818, 200000, 1100000, false}},
		{invoicetax.Exclusive, 95, taxRound{"line", 90, 500000, 1000000, true}},
	} {
		line := invoicetax.DiscountLine{Line: invoicetax.Line{ID: "line", QuoteMinor: 1000, Currency: p.Currency, Basis: tc.basis, Treatment: invoicetax.Taxable, Reason: "fixture"}, Jurisdiction: scope.Jurisdiction, DiscountID: "adjust"}
		offer := invoicetax.Discount{ID: "adjust", Scope: scope, AmountMinor: tc.discount, Basis: tc.basis, Treatment: line.Treatment, RatePPM: p.RatePPM, Currency: p.Currency, Scale: "2", Boundary: p.Boundary, Kind: "discount", Rule: invoicetax.Proportional}
		doc, shares, err := invoicetax.CalculateDiscounted(p, scope, []invoicetax.DiscountLine{line}, []invoicetax.Discount{offer})
		if err != nil || shares[0].AdjustedMinor != 1000-tc.discount || doc.Lines[0].QuoteMinor != shares[0].AdjustedMinor {
			t.Fatal("discount base", err)
		}
		trace := taxRounding(doc, p.RatePPM)
		if len(trace) != 1 || trace[0] != tc.want {
			t.Fatal(trace)
		}
	}
}

func TestInvoiceTaxFreezeTrustAndJournal(t *testing.T) {
	h := setupFreeze(t)
	if other, e := h.w.s.openTaxFreeze(h.dir, h.resolve); e == nil {
		other.close()
		t.Fatal("second writer")
	}
	h.w.s.hold = &trustHold{}
	h.call(t, h.reader, "prepare", "", "")
	h.w.s.hold = nil
	r := h.call(t, h.reader, "prepare", "", "pending")
	h.w.s.hold = &trustHold{}
	h.call(t, h.decider, "confirm", r.Digest, "")
	h.w.s.hold = nil
	h.call(t, h.decider, "confirm", r.Digest, "approved")
	h.w.s.hold = &trustHold{}
	h.call(t, h.reader, "read", r.Digest, "")
	h.w.s.hold = nil
	seed := h.book.latest[h.op.Request]
	seed.ConfirmedBy, seed.ConfirmedAt = "", ""
	for _, mode := range []string{"legacy", "foreign", "unknown-field", "nested-field", "orphan-confirmation", "valid", "valid-pair"} {
		t.Run(mode, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "store")
			j, _, err := appendjournal.Open(appendjournal.Options{Dir: dir, Name: "invoice-tax", MaxBytes: 32 << 20})
			if err != nil {
				t.Fatal(err)
			}
			event := seed
			kind := taxEventKind
			switch mode {
			case "nested-field":
				event.Data = append(slices.Clone(event.Data[:len(event.Data)-1]), []byte(`,"extra":true}`)...)
			case "legacy":
				kind = "charge_v0"
			case "foreign":
				event.Workspace = "foreign"
			case "orphan-confirmation":
				event = h.book.latest[h.op.Request]
			}
			data, err := json.Marshal(event)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "unknown-field" {
				data = append(data[:len(data)-1], []byte(`,"unexpected":true}`)...)
			}
			if err = j.AppendPlain(kind, data); err != nil {
				t.Fatal(err)
			}
			if mode == "valid-pair" {
				if err = j.Append(kind, h.book.latest[h.op.Request]); err != nil {
					t.Fatal(err)
				}
			}
			if err = j.Close(); err != nil {
				t.Fatal(err)
			}
			book, err := h.w.s.loadTaxFreeze(dir, h.resolve)
			if mode == "valid" || mode == "valid-pair" {
				if err != nil {
					t.Fatal(err)
				}
				defer book.close()
				if (book.latest[h.op.Request].ConfirmedBy != "") != (mode == "valid-pair") {
					t.Fatal("transition lost")
				}
				return
			}
			if err == nil {
				book.close()
				t.Fatal("invalid record loaded")
			}
		})
	}
}

func discountedTaxBundle(c chargeCandidate) taxBundle {
	b := fixtureTaxBundle(c)
	b.Jurisdiction = "fixture"
	for i := range b.Lines {
		b.Lines[i].Jurisdiction = b.Jurisdiction
		b.Lines[i].DiscountID = "offer"
	}
	b.Discounts = []invoicetax.Discount{{ID: "offer", Kind: "discount", Rule: invoicetax.Proportional, Scope: invoicetax.DiscountScope{DocumentID: c.Digest, Jurisdiction: b.Jurisdiction, Version: b.Version}, Currency: "USD", Scale: "2", RatePPM: b.Profile.RatePPM, Boundary: b.Profile.Boundary, Basis: invoicetax.Inclusive, Treatment: invoicetax.Taxable, AmountMinor: 150}}
	return b
}
