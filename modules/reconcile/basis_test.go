package reconcile

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

type switchEvidence struct {
	mu       sync.Mutex
	price    error
	quantity error
	asked    PriceRef
}

func (s *switchEvidence) Price(workspaceID string, ref PriceRef) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked = ref
	return s.price
}

func (s *switchEvidence) Quantity(workspaceID string, ref PriceRef) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.quantity
}

func (s *switchEvidence) set(price, quantity error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.price, s.quantity = price, quantity
}

func readinessText(t *testing.T, r *Registry, id string) string {
	t.Helper()
	out, err := r.Readiness("ws1", id)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%s%v %s %v", out.Verdict, out.Reasons, out.Cost, out.Notes)
}

func TestAnIndependentPriceIsReadyToBillWithItsCostUndetermined(t *testing.T) {
	clock := &testClock{at: start}
	r, err := NewRegistry(testLimits(), testRounding, testProfile(t), clock.read)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.InstallProfile(DefaultProfile()); err != nil {
		t.Fatal(err)
	}
	costed := priced("price-1")
	costed.Cost, costed.Currency, costed.CostEvidence = "40", "USD", "invoice:9"
	if _, err := r.Open(costed); err != nil {
		t.Fatal(err)
	}
	if got := readinessText(t, r, "price-1"); got != "not_ready[evidence_unchecked] undetermined []" {
		t.Fatal("ready on references alone:", got)
	}
	evidence := &switchEvidence{}
	if err := r.UseEvidence(evidence); err != nil {
		t.Fatal(err)
	}
	wantErr(t, r.UseEvidence(evidence), ErrConflict, "a second source")
	if got := readinessText(t, r, "price-1"); got != "ready[] undetermined []" {
		t.Fatal("an approved price and a counted quantity:", got)
	}
	if evidence.asked != (PriceRef{Customer: "cust-1", Period: "2026-10", Charge: "support-plan", Evidence: "pricebook:3", Quantity: "usage:1"}) {
		t.Fatalf("%+v", evidence.asked)
	}
	for _, c := range []struct {
		price, quantity error
		want            string
	}{
		{ErrPriceNotApproved, nil, "not_ready[price_not_approved] undetermined []"},
		{nil, ErrQuantityNotCount, "not_ready[quantity_not_counted] undetermined []"},
		{ErrConflict, ErrRunNotCounted, "not_ready[price_not_approved quantity_not_counted] undetermined []"},
		{ErrInputsUnavailable, nil, "not_ready[inputs_unavailable] undetermined []"},
		{ErrInputsUnavailable, ErrInputsUnavailable, "not_ready[inputs_unavailable] undetermined []"},
		{ErrPriceUnmatched, nil, "not_ready[price_unmatched] undetermined []"},
		{nil, ErrQuantityUnmatch, "not_ready[quantity_unmatched] undetermined []"},
		{nil, nil, "ready[] undetermined []"},
	} {
		evidence.set(c.price, c.quantity)
		if got := readinessText(t, r, "price-1"); got != c.want {
			t.Errorf("%v %v: %s", c.price, c.quantity, got)
		}
	}
	incomplete := priced("price-2")
	incomplete.Charge, incomplete.QuantityComplete = "other", false
	if _, err := r.Open(incomplete); err != nil {
		t.Fatal(err)
	}
	if got := readinessText(t, r, "price-2"); got != "not_ready[quantity_incomplete] undetermined []" {
		t.Fatal(got)
	}
	if _, err := r.Open(pooled("pool-1")); err != nil {
		t.Fatal(err)
	}
	if got := readinessText(t, r, "pool-1"); got != "not_ready[cost_pool_unavailable] undetermined []" {
		t.Fatal("an internal cost before W-12:", got)
	}
}

func TestReadinessUsesTheRunsOwnProfileVersion(t *testing.T) {
	h, _, documents := checkedRun(t)
	documents.mu.Lock()
	documents.lines = map[string]DocumentLineRecord{"tax-1": lineRecord("1.5", "digest-tax"), "sup-1": lineRecord("0.5", "digest-sup")}
	documents.mu.Unlock()
	for _, line := range []string{"l1", "l2"} {
		if _, err := h.r.CheckLine("ws1", "d1", line); err != nil {
			t.Fatal(err)
		}
	}
	h.open(priced("price-1"))
	approved(t, h, only(InternalCost))
	if number, _ := h.r.RunProfile("ws1", "d1"); number != 1 {
		t.Fatal(number)
	}
	if got := readinessText(t, h.r, "d1"); got != "ready[] determined []" {
		t.Fatal("a provider document opened under version 1:", got)
	}
	if got := readinessText(t, h.r, "price-1"); got != "ready[] undetermined []" {
		t.Fatal("an independent price opened under version 1:", got)
	}
	wantErr(t, second(h.r.Open(priced("price-2"))), ErrScopeUndetermined, "a new run under version 2")
	documents.mu.Lock()
	documents.lines["sup-1"] = lineRecord("0.5", "digest-sup-2")
	documents.mu.Unlock()
	if view := h.view("d1"); !view.Reconciled {
		t.Fatal("the recorded flag")
	}
	if got := readinessText(t, h.r, "d1"); got != "not_ready[line_evidence_superseded] undetermined []" {
		t.Fatal("readiness must use the live line standing, not the recorded flag:", got)
	}
}

func TestAnInternalSideOfZeroIsMarked(t *testing.T) {
	h, _, documents, counted := countedHarness(t, 10)
	documents.set(DocumentTotal{Total: "0", Manifest: 3, Content: "content-1", Artifact: "artifact-1"}, nil)
	counted.set(func(f *fakeCounted) {
		f.rows.Rows = []CountedRow{{Run: "norm-1", Key: "a", Amount: "5"}, {Run: "norm-1", Key: "b", Amount: "-5"}}
	})
	if _, err := h.r.OpenDocument(derivedSpec("d1"), "2026-10"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ComputeInternal("ws1", "d1"); err != nil {
		t.Fatal(err)
	}
	h.clock.advance(time.Minute)
	h.close("d1")
	if got := readinessText(t, h.r, "d1"); got != "ready[] determined [internal_zero]" {
		t.Fatal(got)
	}
	h.open(rev("posted", 1, "EUR"))
	h.post("posted", Part{ID: "z", Amount: "0", Currency: "EUR", Kind: Billed, Source: "z"})
	h.explain("posted", Line{ID: "l", Category: Tax, Amount: "10", Currency: "EUR", ItemType: DocumentLine, Item: "t", Evidence: "e"})
	h.close("posted")
	if out, _ := h.r.Readiness("ws1", "posted"); len(out.Notes) != 0 {
		t.Fatal("a caller-posted synthetic run carries no internal note", out)
	}
}
