package server

import (
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/packages/contracts/focus"
)

const focusScope = "synthetic-account-a"

func focusFixture(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../../../tests/fixtures/focus/synthetic-1.2.csv")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func (w intakeWorld) focusAdopted(t *testing.T) {
	t.Helper()
	declared := w.run(w.a, nz(mappingDeclareKind), normalizeTarget, map[string]string{"provider": w.provider, "source_version": focusExport, "expected": "0"})
	if declared.status != http.StatusOK || fieldOf(declared, "revision") != "1" {
		t.Fatalf("declare: %s", declared.raw)
	}
	adoption := map[string]string{"provider": w.provider, "source_version": focusExport, "revision": "1"}
	w.expect(t, "propose", w.run(w.a, nz(mappingAdoptProposeKind), normalizeTarget, adoption), http.StatusOK, "")
	w.expect(t, "approve", w.run(w.b, nz(mappingAdoptApproveKind), normalizeTarget, adoption), http.StatusOK, "")
}

func (w intakeWorld) focusUpload(totals, body string) reply {
	values := w.params("2026-10", 1, totals)
	values.Set("scope", focusScope)
	values.Set("source_version", focusExport)
	values.Set("mapping_target", w.s.chargeProducer.focus.target.ID)
	values.Set("cost_field", "BilledCost")
	values.Set("currency_field", "BillingCurrency")
	return w.send(w.a, "/api/v1/intake/uploads", values, body)
}

func (w intakeWorld) focusRunFields(id string) map[string]string {
	return map[string]string{"run": id, "provider": w.provider, "source_version": focusExport, "scope": focusScope, "period": "2026-10", "manifest": "1",
		"cost_field": "BilledCost", "currency_field": "BillingCurrency", "expected": "USD=0.2"}
}

func TestTheFocusFixtureNormalizesAndCountsThroughTheCommands(t *testing.T) {
	w := intakeSetup(t)
	w.expect(t, "an upload before the mapping exists", w.focusUpload("USD=0.2", focusFixture(t)), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	w.focusAdopted(t)
	uploaded := w.focusUpload("USD=0.2", focusFixture(t))
	w.expect(t, "the fixture upload", uploaded, http.StatusOK, "")
	artifact, err := w.s.chargeProducer.intake.Artifact(SampleWorkspace, fieldOf(uploaded, "artifact"))
	if err != nil || artifact.Spec.Profile != "focus-exact" || artifact.Rows != 2 {
		t.Fatalf("%+v %v", artifact.Spec, err)
	}
	subject := map[string]string{"provider": w.provider, "scope": focusScope, "period": "2026-10", "expected": "0"}
	w.expect(t, "a publication", w.run(w.b, ik(intakePublishKind), intakeTarget, subject), http.StatusOK, "")
	ran := w.run(w.a, nz(normalizationRunKind), normalizeTarget, w.focusRunFields("focus-oct"))
	w.expect(t, "the run", ran, http.StatusOK, "")
	if fieldOf(ran, "state") != string(normalize.Closed) || fieldOf(ran, "format") != normalize.SubsetConformant || fieldOf(ran, "billing") != normalize.Ready ||
		fieldOf(ran, "standing") != string(normalize.Counted) {
		t.Fatalf("%s", ran.raw)
	}
	read := w.get(w.a, "/api/v1/normalization/runs/focus-oct")
	if read.status != http.StatusOK || !strings.Contains(read.raw, `"subset":"focus-1.2-cost_and_usage-unverified_subset"`) || !strings.Contains(read.raw, `"subset_digest":"`+focus.Digest12+`"`) ||
		!strings.Contains(read.raw, `"USD":"0.2"`) {
		t.Fatalf("%s", read.raw)
	}
	view, err := w.s.chargeProducer.normal.Run(SampleWorkspace, "focus-oct")
	if err != nil || view.Spec.Mapping.Target != "focus-1.2-subset" || view.ProfileID != "focus-exact" || view.Sums["billed_cost"]["USD"] != "0.2" {
		t.Fatalf("%+v %v", view, err)
	}
	rows := w.get(w.a, "/api/v1/normalization/runs/focus-oct/rows?limit=2")
	if !strings.Contains(rows.raw, `"0.300001"`) || !strings.Contains(rows.raw, `-0.100001"`) {
		t.Fatalf("the exact amounts: %s", rows.raw)
	}
}

func TestFocusRefusalsKeepTheSyntheticProfile(t *testing.T) {
	w := intakeSetup(t)
	w.expect(t, "a real provider", w.run(w.a, nz(mappingDeclareKind), normalizeTarget, map[string]string{"provider": "aws", "source_version": focusExport, "expected": "0"}),
		http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	w.focusAdopted(t)
	bad := strings.Replace(focusFixture(t), ",0.3,0.3,2,3,", ",0.31,0.3,2,3,", 1)
	w.expect(t, "the changed fixture upload", w.focusUpload("USD=0.2", bad), http.StatusOK, "")
	w.expect(t, "a publication", w.run(w.b, ik(intakePublishKind), intakeTarget, map[string]string{"provider": w.provider, "scope": focusScope, "period": "2026-10", "expected": "0"}), http.StatusOK, "")
	ran := w.run(w.a, nz(normalizationRunKind), normalizeTarget, w.focusRunFields("focus-bad"))
	if fieldOf(ran, "format") != normalize.Nonconformant || fieldOf(ran, "standing") == string(normalize.Counted) {
		t.Fatalf("a product that differs: %s", ran.raw)
	}
	values := w.params("2026-08", 1, "USD=15.00001")
	w.expect(t, "six fractional digits on the synthetic source", w.send(w.a, "/api/v1/intake/uploads", values,
		"billed,currency,start,end,class,service\n15.00001,USD,2026-08-01T00:00:00Z,2026-09-01T00:00:00Z,compute,vm\n"), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	if p := w.s.chargeProducer; p.targetFor(syntheticSources).ID != "synthetic-charge-target" || p.target.Profile != "" || p.target.Subset != nil {
		t.Fatalf("the synthetic target changed: %+v", p.target)
	}
}
