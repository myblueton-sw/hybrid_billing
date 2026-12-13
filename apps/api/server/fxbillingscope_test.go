package server

import (
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
)

func scopeCurrency(t *testing.T, f world, scope pricingpolicy.Scope, fallback string) (string, error) {
	t.Helper()
	f.s.domain.Lock()
	defer f.s.domain.Unlock()
	return f.s.chargeProducer.scopeSourceCurrency(scope, pricingDay("2026-12-01"), pricingDay("2027-03-01"), fallback)
}

func usdScope() pricingpolicy.Scope { return policyHTTPSpec().Scope }

func krwSpec() pricingpolicy.Spec {
	spec := fxV10Spec()
	spec.Policy.Currency, spec.Policy.Quantum = "KRW", "1"
	return spec
}

func TestAV10ScopePricesInItsLinkedRunCurrencyAcrossARestart(t *testing.T) {
	w := newBillingWorld(t)
	fxV10Profile(t, w.world)
	approvedBinding(t, w.world, w.maker, w.checker, "bm", fxV10Mapping(t, w), nil)
	early := krwSpec()
	early.Policy.ID = "bp-early"
	proposed := proposeVersion(w.world, w.maker, "bp-early", policySpecText(t, early), map[string]string{"from": early.From.Format("2006-01-02")})
	w.ok(t, "a billing-currency policy before the link", proposed, pricingpolicy.Pending, "")
	if got, err := scopeCurrency(t, w.world, fxV10Scope(), "KRW"); err != nil || got != "KRW" {
		t.Fatalf("no link falls back to the billing currency: %s %v", got, err)
	}
	w.runIn(t, "run-dec", "acct-a", "USD")
	w.ok(t, "linked", linkRecord(w.world, w.maker, "bm", "run-dec", "2026-12-01"), "linked", "")
	if got, err := scopeCurrency(t, w.world, fxV10Scope(), "KRW"); err != nil || got != "USD" {
		t.Fatalf("a linked USD run: %s %v", got, err)
	}
	w.code(t, "the approval after the link changed the target", policyMutate(w.world, w.checker, "approve", "bp-early", map[string]string{"digest": field(proposed, "digest")}), 409, "evidence_stale")
	digest := w.policy(t, "bp", fxV10Spec(), nil)

	g := w.restart(nil)
	fxV10Profile(t, g)
	p := g.s.chargeProducer
	for key := range p.sources {
		if key[1] == "run-dec" {
			t.Fatal("the source packet survived the restart, so the test proves nothing")
		}
	}
	view, err := p.normal.Run(SampleWorkspace, "run-dec")
	g.must(err)
	effective, err := p.normal.Effective(SampleWorkspace, normalize.CountKey{Provider: view.Spec.Mapping.Provider, Scope: view.Spec.Input.Scope, Period: view.Spec.Input.Period, Target: view.Spec.Mapping.Target})
	if err != nil || effective.Run != "run-dec" || effective.Standing != normalize.OriginalsUnavailable {
		t.Fatalf("the restart did not leave the run without its originals: %+v %v", effective, err)
	}
	if facts := p.linkIndex.of(fxV10Scope()); len(facts) != 1 || facts[0].Run != "run-dec" {
		t.Fatalf("the link index after the restart %+v", facts)
	}
	if got, err := scopeCurrency(t, g, fxV10Scope(), "KRW"); err != nil || got != "USD" {
		t.Fatalf("the currency after the restart: %s %v", got, err)
	}
	if _, err := p.pricingPolicies.CheckEvidence(fxV10Scope(), "bp", digest, pricingDay("2026-12-01"), pricingDay("2027-01-01")); err != nil {
		t.Fatalf("the approved source-currency policy no longer resolves after the restart: %v", err)
	}
}

func TestOnlyTheEffectiveCountedRunPricesTheScope(t *testing.T) {
	w := newBillingWorld(t)
	approvedBinding(t, w.world, w.maker, w.checker, "bm", billingMapping(t, w.world, "sample-contract-01"), nil)
	w.runIn(t, "run-dec", "acct-a", "USD")
	w.ok(t, "linked", linkRecord(w.world, w.maker, "bm", "run-dec", "2026-12-01"), "linked", "")
	openBindingRun(t, w.world, "run-dec", "run-open")
	w.s.chargeProducer.linkIndex.add(pricingpolicy.BindingLink{Scope: usdScope(), Run: "run-open", From: pricingDay("2026-12-01"), To: pricingDay("2027-01-01")})
	if got, err := scopeCurrency(t, w.world, usdScope(), "KRW"); err != nil || got != "USD" {
		t.Fatalf("an open run counted: %s %v", got, err)
	}
	w.runDoc(t, "run-dec-2", "run-dec", 2, "acct-a", "EUR", "2026-12")
	w.ok(t, "the recount linked", linkRecord(w.world, w.maker, "bm", "run-dec-2", "2026-12-01"), "linked", "")
	if got, err := scopeCurrency(t, w.world, usdScope(), "KRW"); err != nil || got != "EUR" {
		t.Fatalf("the recounted run: %s %v", got, err)
	}
}

func TestMixedSourceCurrenciesRefuseWithTheirOwnReason(t *testing.T) {
	w := newBillingWorld(t)
	approvedBinding(t, w.world, w.maker, w.checker, "bm", billingMapping(t, w.world, "sample-contract-01"), nil)
	dec := w.runIn(t, "run-dec", "acct-a", "USD")
	w.ok(t, "linked", linkRecord(w.world, w.maker, "bm", "run-dec", "2026-12-01"), "linked", "")
	digest := w.policy(t, "bp", billingSpec(), nil)
	pending := billingSpec()
	pending.Policy.ID = "bp-pending"
	pending.From = pricingDay("2027-01-01")
	pendingSpec := policySpecText(t, pending)
	proposed := proposeVersion(w.world, w.maker, "bp-pending", pendingSpec, map[string]string{"from": pending.From.Format("2006-01-02"), "supersedes": "bp", "supersedes_digest": digest})
	w.ok(t, "a successor proposed before the mixing link", proposed, pricingpolicy.Pending, "")
	w.runAt(t, "run-jan", "acct-a", "USD", "2027-01")
	w.ok(t, "a USD January run linked", linkRecord(w.world, w.maker, "bm", "run-jan", "2027-01-01"), "linked", "")
	if got, err := scopeCurrency(t, w.world, usdScope(), "KRW"); err != nil || got != "USD" {
		t.Fatalf("two USD runs: %s %v", got, err)
	}
	other := billingSpec()
	other.Policy.ID = "bp-other"
	otherSpec := policySpecText(t, other)
	prepared := policyRead(w.world, w.maker, "prepare", "bp-other", map[string]string{"spec": otherSpec})
	if prepared.status != 200 {
		t.Fatalf("prepare before the mixing link: %s", prepared.raw)
	}
	w.runAt(t, "run-jan-b", "acct-b", "EUR", "2027-01")
	w.ok(t, "a EUR run of another account linked", linkRecord(w.world, w.maker, "bm", "run-jan-b", "2027-01-01"), "linked", "")
	if _, err := scopeCurrency(t, w.world, usdScope(), "KRW"); err != errSourceCurrencyMixed {
		t.Fatalf("mixed currencies: %v", err)
	}
	mixed := func(name string, got reply) {
		t.Helper()
		if got.status != 422 || got.body["code"] != "prerequisite_failed" || len(bodyReasons(got)) != 1 || bodyReasons(got)[0] != sourceCurrencyMixed {
			t.Fatalf("%s: %s", name, got.raw)
		}
	}
	mixed("capture", w.capture("c-dec", "bm", "bp", digest, dec))
	mixed("approve", policyMutate(w.world, w.checker, "approve", "bp-pending", map[string]string{"digest": field(proposed, "digest")}))
	fields := policyProposalFields(prepared, otherSpec)
	fields["from"] = other.From.Format("2006-01-02")
	mixed("propose", policyMutate(w.world, w.maker, "propose", "bp-other", fields))
	if got := policyRead(w.world, w.maker, "prepare", "bp-other", map[string]string{"spec": otherSpec}); got.status != 422 || got.body["code"] != "prerequisite_failed" {
		t.Fatalf("prepare after the mixing link: %s", got.raw)
	}
}
