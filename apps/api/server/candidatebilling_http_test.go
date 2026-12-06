package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
	"github.com/myblueton-sw/hybrid_billing/modules/inputauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/inputreview"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

type billingWorld struct {
	world
	maker, checker actor
}

type billingRow struct{ cost, class, service string }

type billingInput struct{ review, digest, revision string }

func newBillingWorld(t *testing.T) billingWorld {
	t.Helper()
	f, maker, checker := bindingWorld(t)
	provisionInputCapability(t, f, inputauthority.Confirm)
	return billingWorld{world: f, maker: maker, checker: checker}
}

func billingMapping(t *testing.T, f world, contract string) chargeBindingRequest {
	t.Helper()
	in := bindingRequest(t, f, contract, "2026-12-01", "2027-03-01", "acct-a", "acct-b")
	in.Fields = map[string]string{"class": "class", "service": "service"}
	return in
}

func billingSpec(rules ...rating.Rule) pricingpolicy.Spec {
	spec := policyHTTPSpec()
	spec.From, spec.To = pricingDay("2026-12-01"), pricingDay("2027-03-01")
	if len(rules) > 0 {
		spec.Policy.Rules = rules
	}
	return spec
}

func (w billingWorld) policy(t *testing.T, id string, spec pricingpolicy.Spec, extra map[string]string) string {
	t.Helper()
	spec.Policy.ID = id
	fields := map[string]string{"from": spec.From.Format(time.DateOnly)}
	for name, value := range extra {
		fields[name] = value
	}
	proposed := proposeVersion(w.world, w.maker, id, policySpecText(t, spec), fields)
	w.ok(t, id+" proposed", proposed, pricingpolicy.Pending, "")
	w.ok(t, id+" approved", policyMutate(w.world, w.checker, "approve", id, map[string]string{"digest": field(proposed, "digest")}), pricingpolicy.Approved, "")
	return field(proposed, "digest")
}

func (w billingWorld) run(t *testing.T, id, account, label, from, to string, rows ...billingRow) billingInput {
	t.Helper()
	p := w.s.chargeProducer
	revision, err := w.s.orgs.ContractRevision(SampleWorkspace, "sample-contract-01", 2)
	w.must(err)
	key := normalize.MappingKey{Provider: revision.ProviderRef, SourceVersion: syntheticSources, Target: p.target.ID}
	if len(rows) == 0 {
		rows = []billingRow{{"10", "compute", "vm-1"}, {"5", "compute", "vm-2"}}
	}
	start, end := pricingDay(from), pricingDay(to)
	sum := 0
	var normal []normalize.Row
	for i, row := range rows {
		cost, err := strconv.Atoi(row.cost)
		w.must(err)
		sum += cost
		normal = append(normal, normalize.Row{Key: normalize.RowKey{Kind: normalize.EventKeys, Key: id + "-" + strconv.Itoa(i)}, Cells: map[string]normalize.Cell{
			"billed": {Text: row.cost}, "currency": {Text: "USD"}, "start": {Text: start.Format(time.RFC3339)}, "end": {Text: end.Format(time.RFC3339)}, "class": {Text: row.class}, "service": {Text: row.service},
		}})
	}
	total := strconv.Itoa(sum)
	scope := inputreview.Scope{Workspace: SampleWorkspace, Provider: key.Provider, Account: account, Period: label}
	body, err := json.Marshal(candidateDocument{Mode: "synthetic", Scope: scope, ID: id + "-provider-document", Revision: 1, Currency: "USD", Field: "billed", Basis: normalize.Billed, Total: total})
	w.must(err)
	var review inputreview.Record
	func() {
		w.s.domain.Lock()
		defer w.s.domain.Unlock()
		_, err = p.assembleSourceLocked(sourcePacket{Mode: "synthetic", CostField: "billed", CurrencyField: "currency", Run: normalize.RunSpec{WorkspaceID: SampleWorkspace, ID: id, Mapping: key, Revision: 1,
			Input: normalize.Input{Scope: account, Period: label}, Window: &normalize.Window{From: start, To: end}, Expected: map[string]map[string]string{"billed": {"USD": total}}},
			Artifacts: []sourceArtifact{{ID: id + "-source", Document: id + "-document", Revision: 1, Kind: intake.EventKeys, Sums: map[string]string{"USD": total}, Rows: normal}}})
		if err != nil {
			t.Fatalf("run %s: %v", id, err)
		}
		review, err = w.s.inputReviews.prepareLocked(SampleWorkspace, id, id+"-review", body, nil)
		w.must(err)
	}()
	w.ok(t, id+" input", w.runWith(w.maker, w.s.Revision(), "input.confirm_publish", review.ID, map[string]string{"digest": review.Evidence.Digest, "scope_revision": "0"}), inputreview.Eligible, "")
	publication, err := w.s.inputReviews.registry.Current(scope)
	w.must(err)
	return billingInput{review: review.ID, digest: review.Evidence.Digest, revision: strconv.FormatUint(publication.Revision, 10)}
}

func (w billingWorld) capture(id, mapping, policy, digest string, in billingInput) reply {
	return policyMutate(w.world, w.maker, "capture", id, map[string]string{"binding": mapping, "input_review": in.review, "input_digest": in.digest, "scope_revision": in.revision, "policy": policy, "policy_digest": digest})
}

func (w billingWorld) refusal(id string, call func() reply) string {
	var buf bytes.Buffer
	prior := w.s.log
	w.s.log = slog.New(slog.NewTextHandler(&buf, nil))
	defer func() { w.s.log = prior }()
	got := call()
	reasons, logged := "", ""
	if found := regexp.MustCompile(`msg=billing_capture_refused code=\S+ reasons=(\S*) candidate=` + id + ` `).FindStringSubmatch(buf.String()); found != nil && strings.Trim(found[1], `"`) != "" {
		reasons = " " + found[1]
		listed := strings.Split(strings.Trim(found[1], `"`), ",")
		slices.Sort(listed)
		logged = strings.Join(slices.Compact(listed), ",")
	}
	if sent := strings.Join(bodyReasons(got), ","); (got.body["code"] == string(commands.PrerequisiteFailed) || sent != "") && sent != logged {
		return fmt.Sprint(got.status, " ", got.body["code"], " body reasons [", sent, "] differ from the log [", logged, "]")
	}
	return fmt.Sprint(got.status, " ", got.body["code"], reasons)
}

func (w billingWorld) candidate(t *testing.T, id string) chargeCandidate {
	t.Helper()
	value, err := w.s.chargeProducer.candidates.read(SampleWorkspace, id)
	w.must(err)
	return value
}

func TestABillingCaptureDerivesItsBindingFromTheLink(t *testing.T) {
	w := newBillingWorld(t)
	mapping := billingMapping(t, w.world, "sample-contract-01")
	mapping.Usage = "service"
	mappingDigest := approvedBinding(t, w.world, w.maker, w.checker, "bm", mapping, nil)
	digest := w.policy(t, "bp", billingSpec(), nil)
	dec := w.run(t, "run-dec", "acct-a", "2026-12", "2026-12-01", "2027-01-01", billingRow{"100", "compute", "vm-1"}, billingRow{"-100", "compute", "vm-1"}, billingRow{"50", "compute", "vm-2"})
	w.ok(t, "linked", linkRecord(w.world, w.maker, "bm", "run-dec", "2026-12-01"), "linked", "")
	got := w.capture("c-dec", "bm", "bp", digest, dec)
	w.ok(t, "captured", got, "captured", "")
	if field(got, "schema") != chargeBillingSchema || field(got, "binding") != "bm" || field(got, "binding_version") != "1" || field(got, "binding_digest") != mappingDigest || field(got, "run") != "run-dec" ||
		field(got, "not_sold_lines") != "0" {
		t.Fatalf("the receipt %s", got.raw)
	}
	candidate := w.candidate(t, "c-dec")
	in, result := candidate.Envelope.Input, candidate.Envelope.Result
	if candidate.Envelope.Schema != chargeBillingSchema || *in.Period != (rating.Period{From: "2026-12-01", To: "2027-01-01"}) || in.Binding.Binding != (pricingpolicy.Ref{ID: "bm", Number: 1, Digest: mappingDigest}) ||
		in.Binding.Run != "run-dec" || in.Binding.Account != "acct-a" || in.Normalized.Binding.Usage != "service" || in.Normalized.Pricing.Digest != digest || in.Template != nil ||
		result.Total != "50" || len(result.Netted) != 1 || in.From != "2026-12-01" || in.To != "2026-12-31" {
		t.Fatalf("the v10 candidate %+v %+v", in, result)
	}
	if again := w.capture("c-dec", "bm", "bp", digest, dec); field(again, "digest") != field(got, "digest") {
		t.Fatalf("a repeat %s", again.raw)
	}
	if reason := w.refusal("c-dec-2", func() reply { return w.capture("c-dec-2", "bm", "bp", digest, dec) }); reason != "409 revision_conflict" {
		t.Fatalf("a second capture of the period: %s", reason)
	}
	w.s.domain.Lock()
	_, err := w.s.financialEvidenceLocked(SampleWorkspace, "request", "c-dec", candidate.Digest)
	w.s.domain.Unlock()
	if errors.Is(err, errCandidateInvalid) || errors.Is(err, errCandidateConflict) {
		t.Fatalf("the charge subject refuses a current v10 candidate: %v", err)
	}

	jan := w.run(t, "run-jan", "acct-a", "2027-01", "2027-01-01", "2027-02-01")
	w.ok(t, "January linked", linkRecord(w.world, w.maker, "bm", "run-jan", "2027-01-01"), "linked", "")
	w.ok(t, "January captured", w.capture("c-jan", "bm", "bp", digest, jan), "captured", "")
	later := billingSpec()
	later.From = pricingDay("2027-01-01")
	successor := w.policy(t, "bp-v2", later, map[string]string{"supersedes": "bp", "supersedes_digest": digest})
	if w.capture("c-jan-old", "bm", "bp", digest, jan).status == 200 {
		t.Fatal("a superseded version captured a period outside its window")
	}
	w.ok(t, "January captured again after the supersession", w.capture("c-jan-2", "bm", "bp-v2", successor, jan), "captured", "")

	w.ok(t, "the first version revoked", policyMutate(w.world, w.checker, "revoke", "bp", map[string]string{"digest": digest}), pricingpolicy.Revoked, "")
	december := billingSpec()
	december.To = pricingDay("2027-01-01")
	other := w.policy(t, "bq", december, nil)
	w.ok(t, "December captured again after the revocation", w.capture("c-dec-3", "bm", "bq", other, dec), "captured", "")
}

func TestABillingCaptureRefusesUnbillablePeriods(t *testing.T) {
	template := templateHTTPSpec()
	composed := billingSpec(rating.Rule{ID: "contract-pass", Level: rating.Contract, Type: rating.PassThrough})
	for name, c := range map[string]struct {
		mapping func(*chargeBindingRequest)
		rules   []rating.Rule
		spec    *pricingpolicy.Spec
		january bool
		rows    []billingRow
		before  func(t *testing.T, w billingWorld) map[string]string
		after   func(t *testing.T, w billingWorld)
		link    bool
		want    string
	}{
		"a credit without a usage field": {rows: []billingRow{{"100", "compute", "vm-1"}, {"-30", "compute", "vm-2"}}, want: "422 prerequisite_failed credit_without_usage"},
		"a flat rule with no line": {rules: []rating.Rule{{ID: "pass", Level: rating.Default, Type: rating.PassThrough}, {ID: "rack", Level: rating.Service, Key: "rack", Type: rating.Flat, Amount: "5"}},
			want: "422 prerequisite_failed flat_without_lines"},
		"an outcome field without sellable outcomes": {mapping: func(m *chargeBindingRequest) {
			m.Outcome, m.Classes = "class", map[string]string{"succeeded": "csp_usage"}
		},
			rows: []billingRow{{"10", "succeeded", "vm-1"}}, want: "422 prerequisite_failed sellable_missing"},
		"a price window that misses the period": {rules: []rating.Rule{{ID: "pass", Level: rating.Default, Type: rating.PassThrough, From: "2027-01-01"}},
			want: "422 prerequisite_failed price_not_effective"},
		"an expired alias": {mapping: func(m *chargeBindingRequest) { m.Fields["sku"] = "service" }, rows: []billingRow{{"10", "compute", "vm-old"}},
			spec: func() *pricingpolicy.Spec {
				spec := billingSpec()
				spec.Policy.Aliases = []rating.Alias{{Alias: "vm-old", Key: "vm-new", To: "2026-12-01"}}
				return &spec
			}(), want: "422 prerequisite_failed alias_not_effective"},
		"a changed currency quantum": {after: func(t *testing.T, w billingWorld) {
			w.fxWrite(func(r *fx.Registry, _ string) error {
				return r.SetQuanta(map[string]string{"EUR": "0.01", "JPY": "1", "KRW": "1", "USD": "0.001"})
			})
		}, want: "422 prerequisite_failed fx_currency_quanta"},
		"a revoked template": {spec: &composed, before: func(t *testing.T, w billingWorld) map[string]string {
			proposed := proposeTemplate(w.world, w.maker, "bt", policySpecText(t, template), nil)
			w.ok(t, "template approved", templateMutate(w.world, w.checker, "approve", "bt", map[string]string{"digest": field(proposed, "digest")}), pricingpolicy.Approved, "")
			return map[string]string{"template": "bt", "template_digest": field(proposed, "digest")}
		}, after: func(t *testing.T, w billingWorld) {
			record, err := w.s.chargeProducer.pricingPolicies.Record(SampleWorkspace, "bt")
			w.must(err)
			w.ok(t, "template revoked", templateMutate(w.world, w.checker, "revoke", "bt", map[string]string{"digest": record.Digest}), pricingpolicy.Revoked, "")
		}, want: "422 prerequisite_failed template_revoked"},
		"a second effective run that was never linked": {after: func(t *testing.T, w billingWorld) {
			w.run(t, "run-dec-b", "acct-b", "2026-12", "2026-12-01", "2027-01-01")
		}, want: "422 prerequisite_failed several_runs"},
		"a revoked mapping": {after: func(t *testing.T, w billingWorld) {
			record, err := w.s.chargeProducer.pricingPolicies.Record(SampleWorkspace, "bm")
			w.must(err)
			w.ok(t, "mapping revoked", bindingMutate(w.world, w.checker, "revoke", "bm", map[string]string{"digest": record.Digest}), pricingpolicy.Revoked, "")
		}, want: "422 prerequisite_failed binding_not_in_force"},
		"a link to a mapping version no longer in force": {january: true, after: func(t *testing.T, w billingWorld) {
			record, err := w.s.chargeProducer.pricingPolicies.Record(SampleWorkspace, "bm")
			w.must(err)
			successor := billingMapping(t, w.world, "sample-contract-01")
			successor.From = "2027-01-01"
			approvedBinding(t, w.world, w.maker, w.checker, "bm-v2", successor, map[string]string{"supersedes": "bm", "supersedes_digest": record.Digest})
		}, want: "422 prerequisite_failed binding_not_in_force"},
		"a contract that became quarterly": {january: true, after: func(t *testing.T, w billingWorld) {
			root, second := w.as(AdminLogin), w.as(Admin2Login)
			proposed := ok(t, "quarterly propose", w.proposeContractPolicy(root, "sample-contract-01", nil))
			ok(t, "quarterly approve", w.decideAmend(second, policyApprove, "sample-contract-01", proposed["digest"].(string)))
		}, want: "422 prerequisite_failed quarterly_cycle"},
		"a run that is not linked": {link: true, want: "422 prerequisite_failed link_missing"},
		"an effective run of an account outside the mapping": {after: func(t *testing.T, w billingWorld) {
			w.run(t, "run-dec-z", "acct-z", "2026-12", "2026-12-01", "2027-01-01")
		}, want: "200 <nil>"},
		"a failed pricing journal": {after: func(t *testing.T, w billingWorld) {
			w.s.fault = func(step string) bool { return step == "pricing-append" }
			w.code(t, "a failed append", proposeTemplate(w.world, w.maker, "bt-failed", policySpecText(t, template), nil), 503, string(commands.DependencyUnavailable))
			w.s.fault = nil
		}, want: "503 dependency_unavailable"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newBillingWorld(t)
			mapping := billingMapping(t, w.world, "sample-contract-01")
			if c.mapping != nil {
				c.mapping(&mapping)
			}
			approvedBinding(t, w.world, w.maker, w.checker, "bm", mapping, nil)
			spec := billingSpec(c.rules...)
			if c.spec != nil {
				spec = *c.spec
			}
			var extra map[string]string
			if c.before != nil {
				extra = c.before(t, w)
			}
			digest := w.policy(t, "bp", spec, extra)
			month, from, to := "2026-12", "2026-12-01", "2027-01-01"
			if c.january {
				month, from, to = "2027-01", "2027-01-01", "2027-02-01"
			}
			in := w.run(t, "run-"+month, "acct-a", month, from, to, c.rows...)
			if !c.link {
				w.ok(t, "linked", linkRecord(w.world, w.maker, "bm", "run-"+month, from), "linked", "")
			}
			if c.after != nil {
				c.after(t, w)
			}
			if got := w.refusal("bc", func() reply { return w.capture("bc", "bm", "bp", digest, in) }); got != c.want {
				t.Fatalf("got %s, want %s", got, c.want)
			}
			if _, err := w.s.chargeProducer.candidates.read(SampleWorkspace, "bc"); c.want[:3] != "200" && !errors.Is(err, errCandidateMissing) {
				t.Fatalf("a refused capture stored a candidate: %v", err)
			}
		})
	}
}

func TestTheChargeBindingProposalRefusesFieldsNoCaptureCanUse(t *testing.T) {
	w := newBillingWorld(t)
	for name, fields := range map[string]map[string]string{
		"an unknown field": {"class": "class", "note": "service"},
		"no class field":   {"service": "service"},
		"an empty class":   {"class": ""},
		"no field at all":  {},
	} {
		mapping := billingMapping(t, w.world, "sample-contract-01")
		mapping.Fields = fields
		w.code(t, name, proposeBinding(w.world, w.maker, "bm-"+strings.ReplaceAll(name, " ", "-"), bindingText(t, mapping), nil), 422, string(commands.InvalidRequest))
	}
	mapping := billingMapping(t, w.world, "sample-contract-01")
	mapping.Fields = map[string]string{"class": "class", "quantity": "billed", "sku": "service", "service": "service", "group": "class"}
	w.ok(t, "every capture field", proposeBinding(w.world, w.maker, "bm-all", bindingText(t, mapping), nil), pricingpolicy.Pending, "")
}

func TestACaptureRefusesARecordedMappingWithAFieldItDoesNotKnow(t *testing.T) {
	w := newBillingWorld(t)
	approvedBinding(t, w.world, w.maker, w.checker, "bm", billingMapping(t, w.world, "sample-contract-01"), nil)
	digest := w.policy(t, "bp", billingSpec(), nil)
	dec := w.run(t, "run-dec", "acct-a", "2026-12", "2026-12-01", "2027-01-01")
	w.ok(t, "linked", linkRecord(w.world, w.maker, "bm", "run-dec", "2026-12-01"), "linked", "")
	delete(billingFieldNames, "service")
	t.Cleanup(func() { billingFieldNames["service"] = true })
	if got := w.refusal("c-dec", func() reply { return w.capture("c-dec", "bm", "bp", digest, dec) }); got != "422 prerequisite_failed binding_fields" {
		t.Fatalf("a recorded mapping with a field the capture no longer knows: %s", got)
	}
}

func TestR23HoldsAcrossTheLegacyAndBillingPaths(t *testing.T) {
	t.Run("two legacy candidates", func(t *testing.T) {
		f, maker, checker, fields := captureHTTPWorld(t, true)
		f.ok(t, "first", policyMutate(f, maker, "capture", "legacy-1", fields), "captured", "")
		f.code(t, "second", policyMutate(f, maker, "capture", "legacy-2", fields), 409, string(commands.RevisionConflict))
		if _, err := f.s.chargeProducer.candidates.read(SampleWorkspace, "legacy-2"); !errors.Is(err, errCandidateMissing) {
			t.Fatal("a refused legacy capture stored a candidate", err)
		}
		f.ok(t, "repeat", policyMutate(f, maker, "capture", "legacy-1", fields), "captured", "")
		f.ok(t, "policy revoked", policyMutate(f, checker, "revoke", fields["policy"], map[string]string{"digest": fields["policy_digest"]}), pricingpolicy.Revoked, "")
		if live, err := f.s.chargeProducer.candidates.live(SampleWorkspace, "sample-contract-01", "", "2026-10-01", "2026-10-31", nil, nil, f.s.chargeProducer.pricingPolicies); err != nil || live {
			t.Fatal("a candidate of a revoked policy stays live", live, err)
		}
	})
	t.Run("the seeded candidate", func(t *testing.T) {
		f, maker, _, fields := captureHTTPWorld(t, true)
		f.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "sample-charge-01"}] = chargeRecord{use: candidateUse{contract: "sample-contract-01", profile: "sample-profile-north", from: "2026-10-01", to: "2026-10-31", run: "sample-normalized-charge"}}
		f.code(t, "a capture beside the seed", policyMutate(f, maker, "capture", "beside-seed", fields), 409, string(commands.RevisionConflict))
	})
	t.Run("billing then legacy", func(t *testing.T) {
		f, maker, _, fields := captureHTTPWorld(t, true)
		f.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "billing-oct"}] = chargeRecord{use: candidateUse{contract: "sample-contract-01", profile: "sample-profile-other", from: "2026-10-15", to: "2026-10-31", run: "billing-run", policy: fields["policy"], priced: true}}
		f.code(t, "legacy after billing", policyMutate(f, maker, "capture", "legacy-oct", fields), 409, string(commands.RevisionConflict))
	})
	t.Run("legacy then billing", func(t *testing.T) {
		w := newBillingWorld(t)
		approvedBinding(t, w.world, w.maker, w.checker, "bm", billingMapping(t, w.world, "sample-contract-01"), nil)
		digest := w.policy(t, "bp", billingSpec(), nil)
		dec := w.run(t, "run-dec", "acct-a", "2026-12", "2026-12-01", "2027-01-01")
		w.ok(t, "linked", linkRecord(w.world, w.maker, "bm", "run-dec", "2026-12-01"), "linked", "")
		w.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "legacy-dec"}] = chargeRecord{use: candidateUse{contract: "sample-contract-01", profile: "sample-profile-north", from: "2026-12-15", to: "2026-12-31", run: "legacy-run"}}
		if got := w.refusal("c-dec", func() reply { return w.capture("c-dec", "bm", "bp", digest, dec) }); got != "409 revision_conflict" {
			t.Fatalf("a billing capture beside a legacy candidate: %s", got)
		}
	})
}

func TestABillingCaptureAnswersMissingAndForeignRecordsAlike(t *testing.T) {
	w := newBillingWorld(t)
	mappingDigest := approvedBinding(t, w.world, w.maker, w.checker, "bm", billingMapping(t, w.world, "sample-contract-01"), nil)
	template := templateHTTPSpec()
	proposed := proposeTemplate(w.world, w.maker, "bt", policySpecText(t, template), nil)
	w.ok(t, "template approved", templateMutate(w.world, w.checker, "approve", "bt", map[string]string{"digest": field(proposed, "digest")}), pricingpolicy.Approved, "")
	composed := billingSpec(rating.Rule{ID: "contract-pass", Level: rating.Contract, Type: rating.PassThrough})
	digest := w.policy(t, "bp", composed, map[string]string{"template": "bt", "template_digest": field(proposed, "digest")})
	in := w.run(t, "run-dec", "acct-a", "2026-12", "2026-12-01", "2027-01-01")
	w.ok(t, "linked", linkRecord(w.world, w.maker, "bm", "run-dec", "2026-12-01"), "linked", "")
	missing := w.capture("bc", "ghost", "bp", digest, in)
	for name, got := range map[string]reply{
		"a policy named as the binding":  w.capture("bc", "bp", "bp", digest, in),
		"a template named as the policy": w.capture("bc", "bm", "bt", field(proposed, "digest"), in),
		"a binding named as the policy":  w.capture("bc", "bm", "bm", mappingDigest, in),
		"a missing policy":               w.capture("bc", "bm", "ghost", digest, in),
	} {
		if got.status != 403 || refusalBody(got) != refusalBody(missing) {
			t.Fatalf("%s: %s against %s", name, got.raw, missing.raw)
		}
	}
	later := billingMapping(t, w.world, "sample-contract-01")
	later.From = "2027-01-01"
	approvedBinding(t, w.world, w.maker, w.checker, "bm-v2", later, map[string]string{"supersedes": "bm", "supersedes_digest": mappingDigest})
	w.code(t, "a binding the link does not name", w.capture("bc", "bm-v2", "bp", digest, in), 409, string(commands.EvidenceStale))
	w.ok(t, "a composed policy captured", w.capture("bc", "bm", "bp", digest, in), "captured", "")
	candidate := w.candidate(t, "bc")
	if ref := candidate.Envelope.Input.Template; ref == nil || ref.ID != "bt" || ref.Digest != field(proposed, "digest") || candidate.Envelope.Input.Normalized.Pricing.Proposal.Template.Digest != ref.Digest {
		t.Fatalf("the template reference %+v", ref)
	}
}

func TestBillingPolicyBoundariesAreAlignedAtProposeAndApprove(t *testing.T) {
	w := newBillingWorld(t)
	window := billingSpec(rating.Rule{ID: "pass", Level: rating.Default, Type: rating.PassThrough, From: "2026-12-15"})
	window.Policy.ID = "bw"
	w.code(t, "a window off a period start", proposeVersion(w.world, w.maker, "bw", policySpecText(t, window), map[string]string{"from": "2026-12-01"}), 422, string(commands.InvalidRequest))
	alias := billingSpec()
	alias.Policy.ID = "ba"
	alias.Policy.Aliases = []rating.Alias{{Alias: "vm-old", Key: "vm-new", To: "2027-01-15"}}
	w.code(t, "an alias off a period start", proposeVersion(w.world, w.maker, "ba", policySpecText(t, alias), map[string]string{"from": "2026-12-01"}), 422, string(commands.InvalidRequest))
	pending := billingSpec(rating.Rule{ID: "pass", Level: rating.Default, Type: rating.PassThrough, To: "2027-02-01"}, rating.Rule{ID: "later", Level: rating.Default, Type: rating.PassThrough, From: "2027-02-01"})
	pending.Policy.ID = "bx"
	proposed := proposeVersion(w.world, w.maker, "bx", policySpecText(t, pending), map[string]string{"from": "2026-12-01"})
	w.ok(t, "aligned at propose", proposed, pricingpolicy.Pending, "")
	root, second := w.as(AdminLogin), w.as(Admin2Login)
	contract := ok(t, "quarterly propose", w.proposeContractPolicy(root, "sample-contract-01", nil))
	ok(t, "quarterly approve", w.decideAmend(second, policyApprove, "sample-contract-01", contract["digest"].(string)))
	w.code(t, "a cycle change between propose and approve", policyMutate(w.world, w.checker, "approve", "bx", map[string]string{"digest": field(proposed, "digest")}), 409, string(commands.EvidenceStale))
	if record, err := w.s.chargeProducer.pricingPolicies.Record(SampleWorkspace, "bx"); err != nil || record.State != pricingpolicy.Pending {
		t.Fatalf("the refused approval changed the record: %+v %v", record, err)
	}
}

func directBillingContract(t *testing.T, w billingWorld, id string) {
	t.Helper()
	ws := SampleWorkspace
	events := []contracts.Event{{ID: "ev-direct-start", Kind: contracts.Start, From: contractDay(2026, 1, 1), Revision: 1}}
	revision := organizations.ContractRevision{ContractID: id, Revision: 1, WorkspaceID: ws, ProviderRef: "sample-provider-01", CustomerID: "sample-le-north", SellerID: "sample-le-seller", Path: organizations.Direct,
		Components: []organizations.Component{{ID: "cloud-usage", Kind: organizations.ProviderCharge, ProviderPaymentResponsibleID: "sample-le-north"}, {ID: "managed-service", Kind: organizations.SellerService, SellerBillable: true}}}
	entry := contractEntry{Actor: contractSeedActor, Reason: contractSeedReason, Contract: &contractRecord{Name: "Direct contract (synthetic)", Profile: "sample-profile-north"}, Revisions: []revisionRecord{revisionRecordOf(revision)}}
	w.s.domain.Lock()
	defer w.s.domain.Unlock()
	w.must(w.s.seedBinding(ws, sampleContract{id: id, profile: "sample-profile-north", events: events}, entry))
	w.must(w.s.contractWrite(ws, id, "cw-direct-seed", entry, func() error {
		_, err := w.s.lifecycles.Amend(ws, id, 0, "cw-direct-seed", nil, events, "", defaultContractPolicy())
		return err
	}))
}

func TestADirectContractCapturesCSPUsageUnderAFee(t *testing.T) {
	w := newBillingWorld(t)
	directBillingContract(t, w, "direct-contract")
	mapping := billingMapping(t, w.world, "direct-contract")
	mapping.Accounts = []string{"acct-d"}
	approvedBinding(t, w.world, w.maker, w.checker, "bm", mapping, nil)
	spec := billingSpec(rating.Rule{ID: "fee", Level: rating.Default, Type: rating.BasisFee, Rate: "0.1", BasisClasses: []rating.Class{rating.CSPUsage}})
	spec.Scope.Contract, spec.Policy.Path, spec.Policy.Eligible = "direct-contract", rating.Direct, nil
	digest := w.policy(t, "bp", spec, nil)
	in := w.run(t, "run-direct", "acct-d", "2026-12", "2026-12-01", "2027-01-01", billingRow{"600000", "compute", "vm-1"}, billingRow{"400000", "compute", "vm-2"})
	w.ok(t, "linked", linkRecord(w.world, w.maker, "bm", "run-direct", "2026-12-01"), "linked", "")
	w.ok(t, "captured", w.capture("bc", "bm", "bp", digest, in), "captured", "")
	candidate := w.candidate(t, "bc")
	result := candidate.Envelope.Result
	if candidate.Envelope.Schema != chargeBillingSchema || result.Total != "100000" || len(result.Basis) != 2 || len(result.Excluded) != 0 || len(result.Charges) != 1 || result.Charges[0].Kind != rating.BasisFeeCharge {
		t.Fatalf("a fee on CSP usage of a direct contract: %+v", result)
	}
}

func TestABillingCaptureShowsWhatIsNotSold(t *testing.T) {
	w := newBillingWorld(t)
	mapping := billingMapping(t, w.world, "sample-contract-01")
	mapping.Outcome, mapping.Classes = "class", map[string]string{"succeeded": "csp_usage", "failed": "csp_usage"}
	approvedBinding(t, w.world, w.maker, w.checker, "bm", mapping, nil)
	spec := billingSpec()
	spec.Policy.Sellable = []string{"succeeded"}
	digest := w.policy(t, "bp", spec, nil)
	in := w.run(t, "run-dec", "acct-a", "2026-12", "2026-12-01", "2027-01-01", billingRow{"10", "succeeded", "vm-1"}, billingRow{"5", "failed", "vm-2"}, billingRow{"3", "failed", "vm-3"})
	w.ok(t, "linked", linkRecord(w.world, w.maker, "bm", "run-dec", "2026-12-01"), "linked", "")
	got := w.capture("bc", "bm", "bp", digest, in)
	w.ok(t, "captured", got, "captured", "")
	if field(got, "not_sold_lines") != "2" || field(got, "not_sold_cost") != "USD:8" || w.candidate(t, "bc").Envelope.Result.Total != "10" {
		t.Fatalf("not sold %s", got.raw)
	}
}

func TestR23LetsARecaptureOutOfAnUnapprovableSnapshotAndOneRequestStaysCurrent(t *testing.T) {
	w, fields, digest := fxChargeWorldAt(t, 12, -720)
	w.ok(t, "request", fxChargeRequest(w, "charge-krw", "krw-candidate", digest), approvals.StatePending, "")
	w.code(t, "a second capture beside a released snapshot", policyMutate(w.world, w.m, "capture", "krw-candidate-2", fields), 409, string(commands.RevisionConflict))
	w.fxWrite(func(r *fx.Registry, ws string) error {
		_, err := r.RecordPolicyVersion(ws, "customer-ended", fx.PolicyAttributes{Level: fx.LevelCustomer, Key: "sample-le-north", Purpose: "billing", Source: "USD", Target: "KRW"}, fx.VersionInput{Version: 1, Effective: "2026-10-31", Author: "author", Method: fx.MethodEnded})
		if err == nil {
			_, err = r.RecordPolicyApproval(ws, "customer-ended", 1, fx.Approvals{Approvers: []string{"boss"}, Reference: "ok"})
		}
		return err
	})
	if snap := fxSnapshotState(t, w.world, "krw-snap"); snap.State != fx.SnapshotRecheckPending {
		t.Fatalf("the snapshot is %s", snap.State)
	}
	w.releasedSnapshot(t, "krw-snap-2")
	got := policyMutate(w.world, w.m, "capture", "krw-candidate-2", fields)
	w.ok(t, "a recapture beside a snapshot awaiting its recheck", got, "captured", "")
	if result := w.s.drainFXRecheck(); result["krw-snap"] != fxRecheckCleared {
		t.Fatalf("recheck %v", result)
	}
	recaptured := field(got, "digest")
	if snap := fxSnapshotState(t, w.world, "krw-snap"); snap.State != fx.SnapshotReleased {
		t.Fatalf("the cleared snapshot is %s", snap.State)
	}
	for id, digest := range map[string]string{"krw-candidate": digest, "krw-candidate-2": recaptured} {
		if _, err := readSubject(w.world, "probe-"+id, id, digest); !errors.Is(err, errCandidateConflict) {
			t.Fatalf("%s became a charge subject beside another released snapshot: %v", id, err)
		}
	}
	w.code(t, "the recapture requested beside two released snapshots", fxChargeRequest(w, "charge-krw-2", "krw-candidate-2", recaptured), 409, string(commands.EvidenceStale))
	w.code(t, "a third capture beside two released snapshots", policyMutate(w.world, w.m, "capture", "krw-candidate-3", fields), 422, string(commands.PrerequisiteFailed))

	ok(t, "withdraw", w.onSnapshot(w.c, fxSnapshotWithdraw, "krw-snap", "reason", "stopped"))
	w.code(t, "a third capture beside the recapture", policyMutate(w.world, w.m, "capture", "krw-candidate-3", fields), 409, string(commands.RevisionConflict))
	w.ok(t, "the recapture requested", fxChargeRequest(w, "charge-krw-2", "krw-candidate-2", recaptured), approvals.StatePending, "")
	if v, err := w.s.approvals.RequestOf(SampleWorkspace, "charge-krw"); err != nil || v.State != approvals.StateSuperseded {
		t.Fatal("two charge requests are current for one target", v.State, err)
	}
	w.code(t, "the withdrawn candidate requested again", fxChargeRequest(w, "charge-krw-3", "krw-candidate", digest), 409, string(commands.EvidenceStale))
	store := &w.s.chargeProducer.candidates
	if live, err := store.live(SampleWorkspace, "sample-contract-01", "", "2026-10-01", "2026-10-31", []string{"krw-candidate-2"}, nil, w.s.chargeProducer.pricingPolicies); err != nil || live {
		t.Fatal("a candidate of a withdrawn snapshot stays live", live, err)
	}
	held := w.s.fx
	w.s.fx = nil
	live, err := store.live(SampleWorkspace, "sample-contract-01", "", "2026-10-01", "2026-10-31", []string{"krw-candidate-2"}, nil, w.s.chargeProducer.pricingPolicies)
	w.s.fx = held
	if err != nil || !live {
		t.Fatal("an unusable FX registry lets a candidate out of R23", live, err)
	}

	w.s.chargeProducer.candidates.retired = nil
	if live, err := w.s.chargeProducer.candidates.live(SampleWorkspace, "sample-contract-01", "", "2026-10-01", "2026-10-31", nil, nil, w.s.chargeProducer.pricingPolicies); err != nil || !live {
		t.Fatal("a store without the FX check counts nothing live", live, err)
	}
}

func TestR23LetsACorrectionOfTheCurrentRequestThroughAndRefusesAPlainSecondCapture(t *testing.T) {
	w, fields, _ := fxApprovedCharge(t)
	w.code(t, "a plain second capture", fxCorrectionCapture(w, fields, "krw-plain", ""), 409, string(commands.RevisionConflict))
	w.ok(t, "a correction of the current request", fxCorrectionCapture(w, fields, "krw-fix", "charge-krw"), "captured", "")
	w.ok(t, "another correction of the same request", fxCorrectionCapture(w, fields, "krw-fix-2", "charge-krw"), "captured", "")
	w.code(t, "a plain capture beside the corrections", fxCorrectionCapture(w, fields, "krw-plain", ""), 409, string(commands.RevisionConflict))
	if _, err := w.s.chargeProducer.candidates.read(SampleWorkspace, "krw-plain"); !errors.Is(err, errCandidateMissing) {
		t.Fatal("a refused plain capture stored a candidate", err)
	}
	if ids := w.s.chargeProducer.candidates.correcting(SampleWorkspace, "charge-krw"); len(ids) != 2 {
		t.Fatalf("the corrections of the request %v", ids)
	}
	if got := (fxCandidates{s: w.s}).corrected("other-workspace", "charge-krw"); got != "" {
		t.Fatalf("a request of another workspace named %q", got)
	}
}
