package server

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/formula"
	"github.com/myblueton-sw/hybrid_billing/modules/inputauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/inputreview"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

func earlyStart(t *testing.T) {
	t.Helper()
	old := start
	start = time.Date(2026, 9, 30, 9, 0, 0, 0, time.UTC)
	t.Cleanup(func() { start = old })
}

func (w formulaWorld) bindPolicy(t *testing.T, id string, number int) string {
	t.Helper()
	proposed := ok(t, "bind "+id, w.proposeBinding(w.m, id, w.bindingSpec(t, number, w.state(t, "pricing", number).Digest)))
	ok(t, "approve "+id, policyMutate(w.world, w.c, "approve", id, map[string]string{"digest": proposed["digest"].(string)}))
	return proposed["digest"].(string)
}

func formulaCaptureWorld(t *testing.T, effective string) (formulaWorld, map[string]string) {
	t.Helper()
	earlyStart(t)
	w := pricingWorld(t)
	provisionPricingCapability(t, w.world, "use", SampleMember)
	provisionInputCapability(t, w.world, inputauthority.Confirm)
	retireCandidate(w.world, "sample-charge-01")
	subject := w.approvedAt(t, 1, 0)
	ok(t, "activate", w.activate(w.b, 1, subject, 0, effective))
	policy := w.bindPolicy(t, "capture-policy", 1)
	review := inputRecord(t, w.world)
	w.ok(t, "confirm input", decideInput(w.world, w.m, "confirm_publish", review.Evidence.Digest, "0"), inputreview.Eligible, "")
	return w, map[string]string{"binding": "sample-charge-binding", "input_review": sampleInputReview, "input_digest": review.Evidence.Digest, "scope_revision": "1",
		"policy": "capture-policy", "policy_digest": policy}
}

func (w formulaWorld) captured(t *testing.T, id string, fields map[string]string) (chargeCandidate, string) {
	t.Helper()
	got := policyMutate(w.world, w.m, "capture", id, fields)
	w.ok(t, "capture "+id, got, "captured", "")
	candidate, err := w.s.chargeProducer.candidates.read(SampleWorkspace, id)
	if err != nil {
		t.Fatal(err)
	}
	return candidate, field(got, "digest")
}

func (w formulaWorld) captureRefusal(id string, fields map[string]string) string {
	var buf bytes.Buffer
	prior := w.s.log
	w.s.log = slog.New(slog.NewTextHandler(&buf, nil))
	defer func() { w.s.log = prior }()
	got := policyMutate(w.world, w.m, "capture", id, fields)
	if got.status != http.StatusUnprocessableEntity || got.body["code"] != string(commands.PrerequisiteFailed) {
		return fmt.Sprint(got.status, got.raw)
	}
	for _, reason := range []string{"formula_unavailable", "formula_not_effective"} {
		if strings.Contains(buf.String(), "msg=formula_capture_refused reason="+reason+" candidate="+id) {
			if sent := bodyReasons(got); len(sent) != 1 || sent[0] != reason {
				return fmt.Sprint("prerequisite_failed[", reason, "] with body reasons ", sent)
			}
			return "prerequisite_failed[" + reason + "]"
		}
	}
	return "prerequisite_failed without a formula reason"
}

func TestAFormulaCaptureRecordsTheActiveRevisionUnderV8(t *testing.T) {
	w, fields := formulaCaptureWorld(t, "2026-10-01")
	candidate, _ := w.captured(t, "formula-candidate", fields)
	digest := w.state(t, "pricing", 1).Digest
	in, result := candidate.Envelope.Input, candidate.Envelope.Result
	if candidate.Envelope.Schema != chargeFormulaSchema || !reflect.DeepEqual(in.Formulas, []chargeFormula{{Set: "pricing", Revision: 1, Digest: digest, Epoch: 1}}) ||
		len(result.Formulas) != 1 || result.Formulas[0].Revision != 1 || result.Formulas[0].Epoch != 1 || result.Total != "30" || in.Normalized.CaptureAuthor != SampleMember {
		t.Fatalf("v8 capture %s %+v %+v", candidate.Envelope.Schema, in.Formulas, result)
	}
	again, err := rateCandidateInput(in, w.s.chargeProducer.candidates.formulas)
	if err != nil || !reflect.DeepEqual(again, result) {
		t.Fatalf("the recorded revision does not reproduce the result %v", err)
	}
	if _, err := rateCandidateInput(in, nil); !errors.Is(err, errFormulaUnavailable) {
		t.Fatal("a v8 input rated without the registry", err)
	}
	stripped := in
	stripped.Formulas = nil
	if _, err := rateCandidateInput(stripped, w.s.chargeProducer.candidates.formulas); err == nil || candidateSchema(stripped) != "hb_charge_candidate_v7" {
		t.Fatal("a formula rule rated without its recorded revision")
	}
	if read := w.candidateRead(w.a, "/formula-candidate"); read.status != http.StatusOK {
		t.Fatalf("read %d %s", read.status, read.raw)
	}
	for _, schema := range []string{"hb_charge_candidate_v5", "hb_charge_candidate_v6", "hb_charge_candidate_v7", chargeFormulaSchema} {
		relabelled := candidate
		relabelled.Envelope.Schema = schema
		if _, err := summarizeCandidate(relabelled, SampleWorkspace, "formula-candidate"); (err == nil) != (schema == chargeFormulaSchema) {
			t.Fatalf("a v8 candidate read as %s: %v", schema, err)
		}
	}
	mixed := in
	mixed.ID = "formula-mixed"
	mixed.Lines = append([]rating.Line(nil), in.Lines...)
	mixed.Lines[0].Outcome = "sold"
	if !candidateForm(mixed) || !validCandidateInput(mixed) || !ratingMembers(mixed) || candidateSchema(mixed) != chargeFormulaSchema {
		t.Fatal("the mixed input is not a well-formed v8 input with contract-level members")
	}
	if _, err := w.s.chargeProducer.candidates.capture(mixed); !errors.Is(err, errCandidateInvalid) {
		t.Fatal("a formula rule with contract-level members was captured before v10", err)
	}
	record := w.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "formula-candidate"}]
	if !strings.Contains(string(record.input), `"Formulas":[{"Set":"pricing","Revision":1,`) {
		t.Fatalf("input bytes %s", record.input)
	}
}

func TestAFormulaCaptureBeforeTheEffectiveDateOrWithoutAnActiveRevisionIsRefused(t *testing.T) {
	w, fields := formulaCaptureWorld(t, "2026-10-02")
	if got := w.captureRefusal("early", fields); got != "prerequisite_failed[formula_not_effective]" {
		t.Fatalf("usage before effective-from: %s", got)
	}
	if _, err := w.s.chargeProducer.candidates.read(SampleWorkspace, "early"); err == nil {
		t.Fatal("a candidate was stored")
	}
	ok(t, "withdraw the active revision", w.run(w.b, fc(formulaWithdraw), formulaTarget, revisionFields("pricing", 1, "reason", "stopped")))
	if got := w.captureRefusal("unavailable", fields); got != "prerequisite_failed[formula_unavailable]" {
		t.Fatalf("no active revision: %s", got)
	}
	if _, err := w.s.chargeProducer.candidates.read(SampleWorkspace, "unavailable"); err == nil {
		t.Fatal("a candidate was stored")
	}
}

func TestARevisionTwoActivationEndsTheOldCandidateAndARecaptureIsANewSubject(t *testing.T) {
	w, fields := formulaCaptureWorld(t, "2026-10-01")
	ws := w.s.Workspace()
	old, oldDigest := w.captured(t, "formula-candidate", fields)
	subjectPolicy(t, w.world, "subject-policy", "2", "attribution,input,mapping,result,rule")
	first, err := readSubject(w.world, "financial-one", "formula-candidate", oldDigest)
	if err != nil || first.Amount != "30" {
		t.Fatalf("subject under revision 1 %+v %v", first, err)
	}
	limit := financialAuthorityFields(w.world)
	limit["limit"] = "100"
	proposed := ok(t, "charge limit", w.run(w.a, "financial_authority.propose", "charge-limit", limit))
	ok(t, "charge limit confirm", w.run(w.b, "financial_authority.confirm", "charge-limit", map[string]string{"digest": proposed["digest"].(string)}))
	human := func(id string) approvals.Actor { return approvals.Actor{ID: id, Kind: approvals.KindHuman} }
	_, err = w.s.approvals.Request(ws, first, human(SampleAdmin2))
	w.must(err)
	_, err = w.s.approvals.Decide(ws, first.ID, approvals.Decision{Verdict: approvals.VerdictApprove}, human(SampleAdmin3))
	w.must(err)
	w.checked(t, "pricing", 2, "3")
	second := w.approvedAt(t, 2, 1)
	impact := w.state(t, "pricing", 2).Impact.Impact
	if len(impact.Differences) != 1 || impact.Differences[0].Subject != "formula-candidate" || impact.Differences[0].State != formula.DifferenceChanged ||
		impact.Differences[0].Baseline != old.Envelope.Result.Total || impact.Differences[0].New != "45" || impact.Differences[0].Delta != "15" {
		t.Fatalf("the impact does not rate the v8 input as capture did %+v", impact.Differences)
	}
	ok(t, "revoke the revision 1 policy", policyMutate(w.world, w.c, "revoke", "capture-policy", map[string]string{"digest": fields["policy_digest"]}))
	next := w.bindPolicy(t, "capture-policy-2", 2)
	ok(t, "activate revision 2", w.activate(w.b, 2, second, 1, "2026-10-01"))
	if _, err := readSubject(w.world, "financial-two", "formula-candidate", oldDigest); err == nil {
		t.Fatal("the old candidate is still approvable")
	}
	again, err := rateCandidateInput(old.Envelope.Input, w.s.chargeProducer.candidates.formulas)
	if err != nil || !reflect.DeepEqual(again, old.Envelope.Result) {
		t.Fatalf("the superseded revision no longer reproduces the stored result %v", err)
	}
	fields["policy"], fields["policy_digest"] = "capture-policy-2", next
	recaptured, newDigest := w.captured(t, "formula-candidate-2", fields)
	if recaptured.Envelope.Input.Formulas[0].Revision != 2 || recaptured.Envelope.Input.Formulas[0].Epoch != 2 || recaptured.Envelope.Result.Total != "45" {
		t.Fatalf("recapture %+v", recaptured.Envelope.Input.Formulas)
	}
	renewed, err := readSubject(w.world, "financial-two", "formula-candidate-2", newDigest)
	if err != nil || renewed.Target != first.Target || renewed.Digests["result"] == first.Digests["result"] || renewed.Digests["rule"] == first.Digests["rule"] || renewed.Amount != "45" {
		t.Fatalf("the recapture is not a new subject %+v %v", renewed, err)
	}
	_, err = w.s.approvals.Execute(ws, approvals.Execution{ID: "charge-run-1", Request: first.ID, Stage: first.Stage, Target: renewed.Target, Digests: renewed.Digests,
		Amount: renewed.Amount, Currency: renewed.Currency}, human(SampleAdmin3))
	var refusal approvals.Refusal
	if !errors.As(err, &refusal) || refusal.Reason != approvals.ReasonSubjectChanged {
		t.Fatalf("the approval of the old candidate covers the recapture: %v", err)
	}
	ok(t, "withdraw the active revision", w.run(w.b, fc(formulaWithdraw), formulaTarget, revisionFields("pricing", 2, "reason", "stopped")))
	if _, err := readSubject(w.world, "financial-three", "formula-candidate-2", newDigest); !errors.Is(err, errCandidateConflict) {
		t.Fatalf("a candidate of a withdrawn revision is approvable: %v", err)
	}
	if active, _ := w.s.formula.registry.Active(ws, "pricing"); active.Revision != 0 {
		t.Fatalf("active %+v", active)
	}
	profile, _ := decimal.NewProfile(old.Envelope.Input.Profile)
	if _, err := (formulaCandidates{s: w.s}).revisions(ws, profile, []chargeFormula{{Set: "pricing", Revision: 1, Digest: formulaDigestA, Epoch: 1}}); !errors.Is(err, errFormulaUnavailable) {
		t.Fatal("a recorded digest that differs was resolved", err)
	}
}

func TestAPolicyWithoutAFormulaRuleKeepsV7Bytes(t *testing.T) {
	f, maker, _, fields := captureHTTPWorld(t, true)
	f.ok(t, "capture", policyMutate(f, maker, "capture", "plain", fields), "captured", "")
	record := f.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "plain"}]
	candidate, err := f.s.chargeProducer.candidates.read(SampleWorkspace, "plain")
	if err != nil || candidate.Envelope.Schema != "hb_charge_candidate_v7" || candidate.Envelope.Input.Formulas != nil || strings.Contains(string(record.input), "Formulas") || strings.Contains(string(record.envelope), "Formulas") {
		t.Fatalf("a v7 capture changed shape %v", err)
	}
}

func TestABindingRefusesAnotherWorkspaceAndTwoRevisionsOfOneSet(t *testing.T) {
	w, _ := formulaCaptureWorld(t, "2026-10-01")
	from := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	digest := w.state(t, "pricing", 1).Digest
	one := rating.Rule{ID: "one", Level: rating.Default, Type: rating.Formula, Formula: &rating.FormulaRef{Set: "pricing", Target: "price", Revision: 1, Digest: digest}}
	two := rating.Rule{ID: "two", Level: rating.Default, Type: rating.Formula, Formula: &rating.FormulaRef{Set: "pricing", Target: "price", Revision: 2, Digest: formulaDigestA}}
	bound := formulaCandidates{s: w.s}
	w.s.domain.Lock()
	defer w.s.domain.Unlock()
	if got, err := bound.bind(SampleWorkspace, rating.Policy{Rules: []rating.Rule{one, one}}, from); err != nil || len(got) != 1 || got[0].Revision != 1 {
		t.Fatalf("a repeated reference %+v %v", got, err)
	}
	if _, err := bound.bind(SampleWorkspace, rating.Policy{Rules: []rating.Rule{one, two}}, from); !errors.Is(err, errFormulaUnavailable) {
		t.Fatal("two revisions of one set were bound", err)
	}
	if _, err := bound.bind("other-workspace", rating.Policy{Rules: []rating.Rule{one}}, from); !errors.Is(err, errFormulaUnavailable) {
		t.Fatal("another workspace was bound", err)
	}
	if _, err := bound.bind(SampleWorkspace, rating.Policy{Rules: []rating.Rule{one}}, from.AddDate(0, 0, -1)); !errors.Is(err, errFormulaNotEffective) {
		t.Fatal("a period before effective-from was bound", err)
	}
}
