package server

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
)

func TestAnIndependentPriceIsTiedToItsOwnChargeCustomerAndPeriod(t *testing.T) {
	p, _, prices, _, pending := pricingFixture(t)
	charge := pending.Proposal.Spec.Policy.ID
	run, err := p.normal.Run("workspace", "normalized")
	if err != nil {
		t.Fatal(err)
	}
	evidence := reconcileEvidence{p: p}
	ref := func(customer, period, charge string) reconcile.PriceRef {
		return reconcile.PriceRef{Customer: customer, Period: period, Charge: charge, Evidence: "price-proposal", Quantity: "normalized"}
	}
	if err := evidence.Price("workspace", ref("customer", "2026-10", charge)); !errors.Is(err, reconcile.ErrPriceNotApproved) {
		t.Fatal("a proposed price:", err)
	}
	pricingApprove(t, p, prices, pending)
	if err := evidence.Price("workspace", ref("customer", "2026-10", charge)); err != nil {
		t.Fatal("the approved price of this charge, customer and period:", err)
	}
	for name, c := range map[string]struct {
		ref    reconcile.PriceRef
		want   error
		detail string
	}{
		"price for another charge":     {ref("customer", "2026-10", "other-charge"), reconcile.ErrPriceUnmatched, "charge"},
		"price for another customer":   {ref("other-customer", "2026-10", charge), reconcile.ErrPriceUnmatched, "customer"},
		"price outside its period":     {ref("customer", "2026-11", charge), reconcile.ErrPriceNotApproved, ""},
		"price with an undated period": {ref("customer", "october", charge), reconcile.ErrPriceUnmatched, "period"},
	} {
		if err := evidence.Price("workspace", c.ref); !errors.Is(err, c.want) || !strings.Contains(fmt.Sprint(err), c.detail) {
			t.Errorf("%s: %v", name, err)
		}
	}
	period := run.Spec.Input.Period
	for name, c := range map[string]struct {
		ref    reconcile.PriceRef
		detail string
	}{
		"quantity of another period":   {ref("customer", "2026-10", charge), "period"},
		"quantity of another customer": {ref("other-customer", period, charge), "price"},
		"quantity of another charge":   {ref("customer", period, "other-charge"), "price"},
		"quantity without a meter":     {ref("customer", period, charge), "charge"},
	} {
		if err := evidence.Quantity("workspace", c.ref); !errors.Is(err, reconcile.ErrQuantityUnmatch) || !strings.Contains(fmt.Sprint(err), c.detail) {
			t.Errorf("%s: %v", name, err)
		}
	}
	missing := ref("customer", period, charge)
	missing.Quantity = "no-such-run"
	if err := evidence.Quantity("workspace", missing); !errors.Is(err, reconcile.ErrQuantityNotCount) {
		t.Errorf("an unknown run: %v", err)
	}
	r, err := reconcile.NewRegistry(reconcile.Limits{Runs: 10, Parts: 10, Lines: 10, Page: 10, Listed: 10, Workspaces: 4, TotalRuns: 10}, nil, p.sourceProfile, func() time.Time { return start })
	if err == nil {
		_, err = r.InstallProfile(reconcile.DefaultProfile())
	}
	if err == nil {
		err = r.UseEvidence(evidence)
	}
	if err != nil {
		t.Fatal(err)
	}
	spec := reconcile.RunSpec{WorkspaceID: "workspace", ID: "priced", Basis: reconcile.IndependentPrice, Customer: "customer", Period: "2026-10", Charge: charge, QuantityComplete: true,
		QuantityEvidence: "normalized", PriceEvidence: "price-proposal"}
	if _, err := r.Open(spec); err != nil {
		t.Fatal(err)
	}
	out, err := r.Readiness("workspace", "priced")
	if err != nil || out.Verdict != reconcile.NotReady || fmt.Sprint(out.Reasons) != "[quantity_unmatched]" || out.Cost != reconcile.Undetermined {
		t.Fatalf("a quantity that cannot be tied to the charge: %+v %v", out, err)
	}
}
