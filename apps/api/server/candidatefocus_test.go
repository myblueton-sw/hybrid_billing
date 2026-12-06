package server

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/inputreview"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

const focusFineRow = "synthetic-account-a,synthetic-sub-a,USD,2026-12-01T00:00:00Z,2027-01-01T00:00:00Z,2026-12-01T00:00:00Z,2026-12-02T00:00:00Z,Usage,,SyntheticCompute,Compute,,synthetic-sku-fine,,{},SyntheticProvider,SyntheticPublisher,SyntheticIssuer," +
	"0.000000000000000001,0.000000000000000001,0.000000000000000001,0.000000000000000001,1,1,0.000000000000000001,0.000000000000000001,Hours,Hours\n"

const focusFineTotal = "0.200000000000000001"

type focusBilling struct {
	billingWorld
	intake intakeWorld
	input  billingInput
}

func focusBillingWorld(t *testing.T) focusBilling {
	t.Helper()
	w := newBillingWorld(t)
	contract, err := w.s.orgs.ContractRevision(SampleWorkspace, "sample-contract-01", 2)
	w.must(err)
	in := intakeWorld{world: w.world, a: w.as(AdminLogin), b: w.as(Admin2Login), m: w.maker, provider: contract.ProviderRef, target: w.s.chargeProducer.target.ID}
	in.focusAdopted(t)
	december := strings.NewReplacer("2026-10-", "2026-12-", "2026-11-01", "2027-01-01").Replace(focusFixture(t)) + focusFineRow
	values := in.params("2026-12", 1, "USD="+focusFineTotal)
	values.Set("scope", focusScope)
	values.Set("source_version", focusExport)
	values.Set("mapping_target", w.s.chargeProducer.focus.target.ID)
	values.Set("cost_field", "BilledCost")
	values.Set("currency_field", "BillingCurrency")
	in.expect(t, "the December fixture upload", in.send(in.a, "/api/v1/intake/uploads", values, december), http.StatusOK, "")
	in.expect(t, "a publication", in.run(in.b, ik(intakePublishKind), intakeTarget, map[string]string{"provider": in.provider, "scope": focusScope, "period": "2026-12", "expected": "0"}), http.StatusOK, "")
	run := in.focusRunFields("focus-dec")
	run["period"], run["expected"] = "2026-12", "USD="+focusFineTotal
	if ran := in.run(in.a, nz(normalizationRunKind), normalizeTarget, run); fieldOf(ran, "standing") != string(normalize.Counted) {
		t.Fatalf("the FOCUS run is not counted: %s", ran.raw)
	}
	prepared := in.run(in.a, "input.prepare", "focus-review", prepareFields("focus-dec", "billed_cost", focusFineTotal))
	in.ok(t, "prepared", prepared, inputreview.Awaiting, "")
	in.ok(t, "confirmed by a second person", w.runWith(w.maker, w.s.Revision(), "input.confirm_publish", "focus-review", map[string]string{"digest": fieldOf(prepared, "digest"), "scope_revision": "0"}), inputreview.Eligible, "")
	return focusBilling{billingWorld: w, intake: in, input: billingInput{review: "focus-review", digest: fieldOf(prepared, "digest"), revision: "1"}}
}

func focusMapping(t *testing.T, w world) chargeBindingRequest {
	t.Helper()
	in := bindingRequest(t, w, "sample-contract-01", "2026-12-01", "2027-01-01", focusScope)
	in.SourceVersion = focusExport
	in.Fields = map[string]string{"class": "charge_category", "sku": "sku_price_id", "service": "service_name", "quantity": "pricing_quantity"}
	in.Classes = map[string]string{"Usage": "csp_usage"}
	in.Usage = "sku_price_id"
	return in
}

func focusRatingProfile() decimal.ProfileSpec {
	return decimal.ProfileSpec{ID: "focus-rating", Revision: "1", InputIntegerDigits: 20, InputScale: 18, ResultIntegerDigits: 26, ResultScale: 18, IntermediateDigits: 80}
}

func focusPolicy() pricingpolicy.Spec {
	spec := billingSpec()
	spec.Profile = focusRatingProfile()
	spec.Limits.Intermediate = 80
	return spec
}

func TestAnEligibleFocusRunCapturesAnExactCandidateThatCanBeRequested(t *testing.T) {
	w := focusBillingWorld(t)
	mappingDigest := approvedBinding(t, w.world, w.maker, w.checker, "focus-bm", focusMapping(t, w.world), nil)
	digest := w.policy(t, "focus-bp", focusPolicy(), nil)
	w.ok(t, "linked", linkRecord(w.world, w.maker, "focus-bm", "focus-dec", "2026-12-01"), "linked", "")
	got := w.capture("focus-c", "focus-bm", "focus-bp", digest, w.input)
	w.ok(t, "captured", got, "captured", "")
	if field(got, "schema") != chargeBillingSchema || field(got, "binding") != "focus-bm" || field(got, "binding_digest") != mappingDigest || field(got, "run") != "focus-dec" {
		t.Fatalf("the receipt %s", got.raw)
	}
	candidate := w.candidate(t, "focus-c")
	in, result, origin := candidate.Envelope.Input, candidate.Envelope.Result, candidate.Envelope.Input.Normalized
	p := w.s.chargeProducer
	target, err := normalizedDigest(p.focus.target)
	w.must(err)
	if result.Total != "0.2" || result.Currency != "USD" || len(in.Lines) != 3 || len(result.Netted) != 1 || in.Normalized.Binding.Usage != "sku_price_id" || origin.Mapping.Target != p.focus.target.ID || origin.TargetDigest != target || origin.Profile != "focus-exact" {
		t.Fatalf("the FOCUS candidate %+v %+v", in.Lines, result)
	}
	costs := map[string]bool{}
	for _, line := range in.Lines {
		costs[line.Cost+"/"+line.Quantity+"/"+line.SKU+"/"+line.Service+"/"+string(line.Class)] = true
	}
	if !costs["0.300001/3/synthetic-sku/SyntheticCompute/csp_usage"] || !costs["-0.100001/-1/synthetic-sku/SyntheticCompute/csp_usage"] || !costs["0.000000000000000001/1/synthetic-sku-fine/SyntheticCompute/csp_usage"] {
		t.Fatalf("the FOCUS lines %+v", in.Lines)
	}
	source := origin.Source
	if source.Version != focusExport || source.CostField != "billed_cost" || source.Currency != "billing_currency" || source.Manifest != 1 || len(source.Rows) != 3 {
		t.Fatalf("the FOCUS source %+v", source)
	}
	for _, row := range source.Rows {
		artifact, err := p.intake.Artifact(SampleWorkspace, row.Artifact)
		if err != nil || artifact.Spec.Profile != "focus-exact" || row.Amount != "0.300001" && row.Amount != "-0.100001" && row.Amount != "0.000000000000000001" {
			t.Fatalf("a FOCUS source row %+v %v", row, err)
		}
	}
	if again := w.capture("focus-c", "focus-bm", "focus-bp", digest, w.input); field(again, "digest") != field(got, "digest") {
		t.Fatalf("a repeat %s", again.raw)
	}
	w.s.domain.Lock()
	_, err = w.s.financialEvidenceLocked(SampleWorkspace, "request", "focus-c", candidate.Digest)
	w.s.domain.Unlock()
	if !isCode(err, commands.PrerequisiteFailed) {
		t.Fatalf("a charge subject without a confirmed charge policy: %v", err)
	}
	subjectPolicy(t, w.world, "subject-policy", "2", "attribution,input,mapping,result,rule")
	approvalAdminister(t, w.s, approvals.Proposal{ID: "charge-governor", Kind: approvals.ProposeAddAdmin, Admin: SampleAdmin3})
	ceiling := provisionRequestCeiling(t, w.world)
	chargeRequestGrant(t, w.world, SampleAdmin3, "requester", field(ceiling, "grant"))
	w.s.domain.Lock()
	subject, err := w.s.financialEvidenceLocked(SampleWorkspace, "request", "focus-c", candidate.Digest)
	w.s.domain.Unlock()
	if err != nil || subject.Subject.Amount != "0.2" || subject.Subject.Currency != "USD" {
		t.Fatalf("the charge subject of a current FOCUS candidate %+v %v", subject.Subject, err)
	}
	w.ok(t, "requested for approval", w.runWith(w.as(Admin3Login), w.s.Revision(), "financial_charge.request", "focus-charge", map[string]string{"candidate": "focus-c", "digest": candidate.Digest}), approvals.StatePending, "")
	priced := in
	priced.Policy.Rules = []rating.Rule{{ID: "units", Level: rating.Default, Type: rating.UnitPrice, Price: rating.Price{Amount: "0.1", Per: 1}}}
	if units, err := rateCandidateInput(priced, nil); err != nil || units.Total != "0.3" {
		t.Fatalf("the refund unit nets out of the priced quantity %+v %v", units, err)
	}
	narrow := in
	narrow.Profile = candidateProfile()
	if _, err := rateCandidateInput(narrow, nil); !errors.Is(err, rating.ErrInvalid) {
		t.Fatalf("a profile narrower than the FOCUS amounts rated %v", err)
	}
}

func TestFocusCaptureChecksTheBindingAgainstTheFocusTarget(t *testing.T) {
	w := focusBillingWorld(t)
	bad := focusMapping(t, w.world)
	bad.Fields["class"] = "billed_cost"
	approvedBinding(t, w.world, w.maker, w.checker, "focus-bad", bad, nil)
	digest := w.policy(t, "focus-bp", focusPolicy(), nil)
	w.ok(t, "linked", linkRecord(w.world, w.maker, "focus-bad", "focus-dec", "2026-12-01"), "linked", "")
	if got := w.refusal("focus-c", func() reply { return w.capture("focus-c", "focus-bad", "focus-bp", digest, w.input) }); got != "422 invalid_request" {
		t.Fatalf("a class on a cost column: %s", got)
	}
	if _, err := w.s.chargeProducer.candidates.read(SampleWorkspace, "focus-c"); err == nil {
		t.Fatal("a refused capture left a candidate")
	}
	p := w.s.chargeProducer
	good := normalizedBinding{SourceMode: "synthetic", SourceVersion: focusExport, ID: "focus-bm", Version: "1", Provider: w.intake.provider, Scope: focusScope, Period: "2026-12", MappingRevision: 1,
		Class: "charge_category", Classes: []normalizedClass{{Source: "Usage", Class: rating.CSPUsage}}, SKU: "sku_price_id", Service: "service_name", Quantity: "consumed_quantity"}
	good.Policy = focusPolicy().Policy
	if cost, classes, err := p.fields(good); err != nil || cost != "billed_cost" || classes["Usage"] != rating.CSPUsage {
		t.Fatalf("a FOCUS binding %q %v %v", cost, classes, err)
	}
	cases := map[string]func(*normalizedBinding){
		"a class on a cost column":     func(b *normalizedBinding) { b.Class = "billed_cost" },
		"a class on a time column":     func(b *normalizedBinding) { b.Class = "charge_period_start" },
		"a quantity on a text column":  func(b *normalizedBinding) { b.Quantity = "pricing_unit" },
		"a quantity on a cost column":  func(b *normalizedBinding) { b.Quantity = "list_cost" },
		"a SKU on a quantity column":   func(b *normalizedBinding) { b.SKU = "pricing_quantity" },
		"a service that is unknown":    func(b *normalizedBinding) { b.Service = "ServiceName" },
		"a synthetic column":           func(b *normalizedBinding) { b.Class = "class" },
		"a basis with no cost column":  func(b *normalizedBinding) { b.Policy.CostBasis = "amortized" },
		"the synthetic source version": func(b *normalizedBinding) { b.SourceVersion = syntheticSources },
	}
	for name, change := range cases {
		b := good
		b.Classes = append([]normalizedClass(nil), good.Classes...)
		change(&b)
		if _, _, err := p.fields(b); err != errCandidateInvalid {
			t.Fatalf("%s: %v", name, err)
		}
	}
	synthetic := good
	synthetic.SourceVersion, synthetic.Class, synthetic.SKU, synthetic.Service, synthetic.Quantity = syntheticSources, "class", "", "", ""
	if _, _, err := p.fields(synthetic); err != nil {
		t.Fatalf("a synthetic binding on the synthetic target %v", err)
	}
}

func TestFocusCaptureRefusesAnotherWorkspaceOrAChangedSource(t *testing.T) {
	w := focusBillingWorld(t)
	p := w.s.chargeProducer
	run, err := p.normal.Run(SampleWorkspace, "focus-dec")
	w.must(err)
	if run.Spec.Mapping.Target != p.focus.target.ID {
		t.Fatalf("the run target %s", run.Spec.Mapping.Target)
	}
	if _, err := p.focusSource("other-workspace", run, "billed_cost"); err != errCandidateInvalid {
		t.Fatalf("another workspace's run %v", err)
	}
	source, err := p.focusSource(SampleWorkspace, run, "billed_cost")
	if err != nil || len(source.Rows) != 3 {
		t.Fatalf("the FOCUS source %+v %v", source, err)
	}
	other := run
	other.ProfileID = p.sourceProfile.ID()
	if _, err := p.focusSource(SampleWorkspace, other, "billed_cost"); err != errCandidateInvalid {
		t.Fatalf("a run under another profile %v", err)
	}
	other = run
	other.Spec.Rows = 4
	if _, err := p.focusSource(SampleWorkspace, other, "billed_cost"); err != errCandidateInvalid {
		t.Fatalf("a run with another row count %v", err)
	}
	other = run
	other.Spec.Input.Manifest = 2
	var condition sourceCondition
	if _, err := p.focusSource(SampleWorkspace, other, "billed_cost"); !errors.As(err, &condition) || condition.Reason != "manifest_changed" {
		t.Fatalf("a run on another manifest %v", err)
	}
	b := normalizedBinding{SourceMode: "synthetic", SourceVersion: focusExport, ID: "focus-bm", Version: "1", Provider: w.intake.provider, Scope: focusScope, Period: "2026-12", MappingRevision: 1,
		Contract: "sample-contract-01", ContractRevision: 2, BillingProfile: "sample-profile-north", BillingRevision: 1, From: "2026-12-01", To: "2026-12-31",
		Class: "charge_category", Classes: []normalizedClass{{Source: "Usage", Class: rating.CSPUsage}}, Quantity: "pricing_quantity", Usage: "sku_price_id", Policy: focusPolicy().Policy}
	w.intake.published(t)
	synthetic := intake.Subject{WorkspaceID: SampleWorkspace, Provider: w.intake.provider, Scope: "sample-acct-01", Period: "2026-08"}
	held, err := p.intake.Manifest(synthetic, 1)
	w.must(err)
	other = run
	other.Spec.Input.Scope, other.Spec.Input.Period, other.Spec.Input.Manifest, other.Spec.Rows = synthetic.Scope, synthetic.Period, 1, held.Records
	if _, err := p.focusSource(SampleWorkspace, other, "billed_cost"); err != errCandidateInvalid {
		t.Fatalf("a FOCUS run over source-profile artifacts %v", err)
	}
	m := pricingpolicy.BindingMapping{Provider: w.intake.provider, SourceVersion: focusExport, Accounts: []string{focusScope}}
	link := pricingpolicy.BindingLink{Run: "focus-next", From: pricingDay("2026-12-01"), To: pricingDay("2027-01-01")}
	if err := p.singleRun(SampleWorkspace, m, link); billingReasons(err) != "prerequisite_failed[several_runs]" {
		t.Fatalf("a second counted FOCUS run in the window %v", err)
	}
	m.SourceVersion = syntheticSources
	if err := p.singleRun(SampleWorkspace, m, link); err != nil {
		t.Fatalf("a synthetic binding saw the FOCUS run %v", err)
	}
	w.s.domain.Lock()
	defer w.s.domain.Unlock()
	if input, err := p.prepareEvidenceInputLocked(SampleWorkspace, "focus-dec", "focus-x", b, nil, nil, ""); err != nil || len(input.Lines) != 3 || input.Normalized.Source.Version != focusExport {
		t.Fatalf("a FOCUS capture input %v", err)
	}
	consumed := b
	consumed.Quantity = "consumed_quantity"
	if _, err := p.prepareEvidenceInputLocked(SampleWorkspace, "focus-dec", "focus-x", consumed, nil, nil, ""); !errors.Is(err, errCandidateInvalid) {
		t.Fatalf("a refund row with consumed units %v", err)
	}
	if _, err := p.prepareEvidenceInputLocked("other-workspace", "focus-dec", "focus-x", b, nil, nil, ""); err == nil {
		t.Fatal("another workspace captured the run")
	}
	b.SourceVersion = syntheticSources
	if _, err := p.prepareEvidenceInputLocked(SampleWorkspace, "focus-dec", "focus-x", b, nil, nil, ""); !errors.Is(err, errCandidateInvalid) {
		t.Fatalf("a FOCUS run under a synthetic binding %v", err)
	}
	if _, _, err := p.fields(normalizedBinding{}); !errors.Is(err, errCandidateInvalid) {
		t.Fatal("an empty binding")
	}
}

func TestARefundRowWithConsumedUnitsIsNotCaptured(t *testing.T) {
	w := focusBillingWorld(t)
	consumed := focusMapping(t, w.world)
	consumed.Fields["quantity"] = "consumed_quantity"
	approvedBinding(t, w.world, w.maker, w.checker, "focus-consumed", consumed, nil)
	digest := w.policy(t, "focus-bp", focusPolicy(), nil)
	w.ok(t, "linked", linkRecord(w.world, w.maker, "focus-consumed", "focus-dec", "2026-12-01"), "linked", "")
	if got := w.refusal("focus-c", func() reply { return w.capture("focus-c", "focus-consumed", "focus-bp", digest, w.input) }); got != "422 invalid_request" {
		t.Fatalf("a refund row carrying consumed units: %s", got)
	}
	if _, err := w.s.chargeProducer.candidates.read(SampleWorkspace, "focus-c"); err == nil {
		t.Fatal("a refused capture left a candidate")
	}
}

func TestFocusUnitsMustFollowTheCostSign(t *testing.T) {
	cases := []struct {
		version, cost, quantity string
		want                    bool
	}{
		{focusExport, "0.3", "3", true},
		{focusExport, "-0.1", "-1", true},
		{focusExport, "-0.1", "3", false},
		{focusExport, "0.1", "-1", false},
		{focusExport, "0", "-1", false},
		{focusExport, "-0.1", "0", true},
		{focusExport, "-0.1", "0.000", true},
		{focusExport, "-0.1", "", true},
		{focusExport, "0", "2", true},
		{syntheticSources, "-0.1", "3", true},
	}
	for _, c := range cases {
		if got := focusUnitsFollowCost(c.version, c.cost, c.quantity); got != c.want {
			t.Fatalf("%s cost %s quantity %s: %v", c.version, c.cost, c.quantity, got)
		}
	}
}
