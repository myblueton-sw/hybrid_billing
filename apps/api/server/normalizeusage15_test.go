package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/inputreview"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/packages/contracts/focus"
)

const usageCSV15 = "BillingAccountId,BillingAccountName,BillingCurrency,BillingPeriodStart,BillingPeriodEnd,ChargePeriodStart,ChargePeriodEnd,ChargeCategory,ChargeClass,ChargeDescription,ServiceName,ServiceCategory,HostProviderName,ServiceProviderName,InvoiceIssuerName,BilledCost,EffectiveCost,ListCost,ContractedCost,ConsumedQuantity,PricingQuantity,ConsumedUnit,PricingUnit\n" +
	"synthetic-account-a,Example,USD,2026-12-01T00:00:00Z,2027-01-01T00:00:00Z,2026-12-01T00:00:00Z,2026-12-02T00:00:00Z,Usage,,Example usage,SyntheticCompute,Compute,Host,Cloud,Issuer,0.200000000000000001,0.19,0.3,0.25,2,3,Hours,Hours\n"

func TestUsage15FromAdoptionToReviewedCharge(t *testing.T) {
	b := newBillingWorld(t)
	contract, err := b.s.orgs.ContractRevision(SampleWorkspace, "sample-contract-01", 2)
	b.must(err)
	w := intakeWorld{world: b.world, a: b.as(AdminLogin), b: b.as(Admin2Login), m: b.maker, provider: contract.ProviderRef, target: b.s.chargeProducer.target.ID}
	declared := w.run(w.a, nz(mappingDeclareKind), normalizeTarget, map[string]string{"provider": w.provider, "source_version": focusUsage15, "expected": "0"})
	w.expect(t, "declare 1.5", declared, http.StatusOK, "")
	adoption := map[string]string{"provider": w.provider, "source_version": focusUsage15, "revision": "1"}
	w.expect(t, "propose", w.run(w.a, nz(mappingAdoptProposeKind), normalizeTarget, adoption), http.StatusOK, "")
	w.expect(t, "approve", w.run(w.b, nz(mappingAdoptApproveKind), normalizeTarget, adoption), http.StatusOK, "")
	values := w.params("2026-12", 1, "USD="+focusFineTotal)
	values.Set("scope", focusScope)
	values.Set("source_version", focusUsage15)
	values.Set("mapping_target", focusTarget15)
	values.Set("cost_field", "BilledCost")
	values.Set("currency_field", "BillingCurrency")
	upload := func(body string) reply { return w.send(w.a, "/api/v1/intake/uploads", values, body) }
	for _, bad := range []string{strings.Replace(usageCSV15, focusScope, "synthetic-foreign", 1), strings.Replace(usageCSV15, ",Usage,,", ",Usage,Correction,", 1), strings.Replace(usageCSV15, ",Usage,,", ",Credit,,", 1)} {
		if got := upload(bad); got.status != 422 {
			t.Fatal(got.raw)
		}
	}
	values.Set("cost_field", "EffectiveCost")
	if got := upload(usageCSV15); got.status != 422 {
		t.Fatal(got.raw)
	}
	values.Set("cost_field", "BilledCost")
	w.expect(t, "upload", upload(usageCSV15), http.StatusOK, "")
	w.expect(t, "publish", w.run(w.b, ik(intakePublishKind), intakeTarget, map[string]string{"provider": w.provider, "scope": focusScope, "period": "2026-12", "expected": "0"}), http.StatusOK, "")
	run := w.focusRunFields("usage-dec")
	run["period"], run["expected"], run["source_version"] = "2026-12", "USD="+focusFineTotal, focusUsage15
	ran := w.run(w.a, nz(normalizationRunKind), normalizeTarget, run)
	if fieldOf(ran, "standing") != string(normalize.Counted) {
		t.Fatal(ran.raw)
	}
	p := w.s.chargeProducer
	v, err := p.normal.Run(SampleWorkspace, "usage-dec")
	w.must(err)
	if v.ProfileID != usageProfile15 || v.Format.SubsetDigest != focus.UsageDigest15 || v.Sums["billed_cost"]["USD"] != focusFineTotal || v.Sums["effective_cost"]["USD"] != "0.19" {
		t.Fatal(v.Sums)
	}
	deliveries, err := w.s.focusDeliveries(SampleWorkspace)
	w.must(err)
	if len(deliveries) != 1 || deliveries[0]["focus_version"] != "1.5" || deliveries[0]["mapping_digest"] != usage15Mapping() {
		t.Fatal(deliveries)
	}
	overview, err := p.focusRows(SampleWorkspace)
	w.must(err)
	if len(overview.versions) != 1 || overview.versions[0] != "1.5" || len(overview.facts) != 1 || *overview.facts[0].providerName != "Cloud" {
		t.Fatal(overview)
	}
	prepared := w.run(w.a, "input.prepare", "usage-review", prepareFields("usage-dec", "billed_cost", focusFineTotal))
	w.ok(t, "prepare", prepared, inputreview.Awaiting, "")
	w.ok(t, "confirm", b.runWith(b.maker, b.s.Revision(), "input.confirm_publish", "usage-review", map[string]string{"digest": fieldOf(prepared, "digest"), "scope_revision": "0"}), inputreview.Eligible, "")
	mapping := focusMapping(t, b.world)
	mapping.SourceVersion = focusUsage15
	delete(mapping.Fields, "sku")
	mapping.Usage = "service_name"
	approvedBinding(t, b.world, b.maker, b.checker, "usage-map", mapping, nil)
	digest := b.policy(t, "usage-policy", focusPolicy(), nil)
	b.ok(t, "link", linkRecord(b.world, b.maker, "usage-map", "usage-dec", "2026-12-01"), "linked", "")
	captured := b.capture("usage-candidate", "usage-map", "usage-policy", digest, billingInput{review: "usage-review", digest: fieldOf(prepared, "digest"), revision: "1"})
	b.ok(t, "capture", captured, "captured", "")
	in := b.candidate(t, "usage-candidate").Envelope.Input
	if in.Normalized.Source.Version != focusUsage15 || in.Normalized.Profile != usageProfile15 || len(in.Lines) != 1 || in.Lines[0].Cost != focusFineTotal {
		t.Fatal("lost source")
	}
	w.focusAdopted(t)
	values.Set("source_version", focusExport)
	values.Set("mapping_target", focusTarget)
	values.Set("revision", "2")
	if got := upload(focusFixture(t)); got.status != 422 {
		t.Fatal(got.raw)
	}
}
