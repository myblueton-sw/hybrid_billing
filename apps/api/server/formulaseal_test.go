package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencelink"
	"github.com/myblueton-sw/hybrid_billing/modules/formula"
)

func formulaChargeWorld(t *testing.T) (formulaWorld, actor, actor, string, map[string]string) {
	t.Helper()
	w, fields := formulaCaptureWorld(t, "2026-10-01")
	_, digest := w.captured(t, "formula-candidate", fields)
	subjectPolicy(t, w.world, "subject-policy", "2", "attribution,input,mapping,result,rule")
	approvalAdminister(t, w.s, approvals.Proposal{ID: "charge-governor", Kind: approvals.ProposeAddAdmin, Admin: SampleAdmin3})
	ceiling := provisionRequestCeiling(t, w.world)
	chargeRequestGrant(t, w.world, SampleAdmin3, "requester", field(ceiling, "grant"))
	chargeDecisionGrant(t, w.world, SampleAdmin, "decider")
	limit := financialAuthorityFields(w.world)
	limit["recipient"], limit["limit"] = SampleAdmin, "100"
	p := w.run(w.as(Admin2Login), "financial_authority.propose", "charge-limit", limit)
	w.ok(t, "limit proposal", p, approvals.StatePending, "")
	w.ok(t, "limit confirm", w.run(w.as(Admin3Login), "financial_authority.confirm", "charge-limit", map[string]string{"digest": field(p, "digest")}), approvals.StateConfirmed, "")
	w.a, w.b, w.c = w.as(AdminLogin), w.as(Admin2Login), w.as(Admin3Login)
	return w, w.c, w.a, digest, fields
}

func recordSums(record chargeRecord) string {
	input, envelope := sha256.Sum256(record.input), sha256.Sum256(record.envelope)
	return hex.EncodeToString(input[:]) + " " + hex.EncodeToString(envelope[:])
}

func TestAFormulaChargeSealsUnderTheV8LabelAndReproducesByTheRecordedRevision(t *testing.T) {
	w, requester, decider, digest, _ := formulaChargeWorld(t)
	w.ok(t, "approve", approveCharge(t, w.world, requester, decider, "charge-formula", digest, map[string]string{"candidate": "formula-candidate"}), approvals.StateApproved, "")
	want := w.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "formula-candidate"}].envelope
	p := w.s.preserve
	id := bundleID(SampleWorkspace, "charge-formula")
	found := 0
	for _, item := range bundleItems(t, p, id) {
		if item.Role != evidence.Result {
			continue
		}
		view, data := storedBytes(t, p, item.Artifact)
		if view.Spec.Version != chargeFormulaSchema || !bytes.Equal(data, want) {
			t.Fatalf("the v8 result item %s differs from the candidate envelope", view.Spec.Version)
		}
		found++
	}
	if found != 1 {
		t.Fatalf("%d result items", found)
	}
	again, err := p.reproducer.Reproduce(evidencelink.Replay{WorkspaceID: SampleWorkspace, Bundle: id})
	if err != nil || again.Outcome != evidencelink.Reproduced {
		t.Fatalf("reproduction %+v %v", again, err)
	}
	held := w.s.chargeProducer.candidates.formulas
	w.s.chargeProducer.candidates.formulas = nil
	without, err := p.reproducer.Reproduce(evidencelink.Replay{WorkspaceID: SampleWorkspace, Bundle: id})
	w.s.chargeProducer.candidates.formulas = held
	if err == nil && without.Outcome == evidencelink.Reproduced {
		t.Fatal("a v8 bundle was re-rendered without a resolver")
	}
	relabelled := bytes.Replace(want, []byte(`"Schema":"`+chargeFormulaSchema+`"`), []byte(`"Schema":"hb_charge_candidate_v7"`), 1)
	if bytes.Equal(relabelled, want) {
		t.Fatal("the label was not replaced")
	}
	if _, err := (chargeRater{}).Rate(relabelled, nil, evidencelink.Bound{}); !errors.Is(err, errCandidateInvalid) {
		t.Fatal("a formula input under the v7 label was re-rendered", err)
	}
	ok(t, "withdraw the active revision", w.run(w.b, fc(formulaWithdraw), formulaTarget, revisionFields("pricing", 1, "reason", "stopped")))
	after, err := p.reproducer.Reproduce(evidencelink.Replay{WorkspaceID: SampleWorkspace, Bundle: id})
	if err != nil || after.Outcome != evidencelink.Reproduced {
		t.Fatalf("a sealed v8 bundle no longer reproduces after its revision is withdrawn %+v %v", after, err)
	}
}

func TestTheSealAcceptsAV8EnvelopeOnlyWhenTheResolverReproducesItsBytes(t *testing.T) {
	w, requester, _, digest, _ := formulaChargeWorld(t)
	store := &w.s.chargeProducer.candidates
	record := store.records[[2]string{SampleWorkspace, "formula-candidate"}]
	candidate, err := store.read(SampleWorkspace, "formula-candidate")
	w.must(err)
	in := candidate.Envelope.Input
	w.s.domain.Lock()
	sealable := func(schema string, in chargeInput, envelope []byte) bool {
		return store.sealable(schema, in, envelope)
	}
	if !sealable(chargeFormulaSchema, in, record.envelope) {
		w.s.domain.Unlock()
		t.Fatal("the recorded v8 envelope was refused")
	}
	for _, schema := range []string{chargeEnvelopeSchema, chargeFXSchema, "hb_charge_candidate_v6", "hb_charge_candidate_v5", "hb_charge_candidate_v10", ""} {
		if sealable(schema, in, record.envelope) {
			w.s.domain.Unlock()
			t.Fatalf("%q was sealable", schema)
		}
	}
	total := bytes.Replace(record.envelope, []byte(`"Total":"30"`), []byte(`"Total":"31"`), 1)
	epoch := in
	epoch.Formulas = append([]chargeFormula(nil), in.Formulas...)
	epoch.Formulas[0].Epoch = 2
	bare := in
	bare.Formulas = nil
	cases := map[string]bool{
		"a changed total":         sealable(chargeFormulaSchema, in, total),
		"a recorded epoch":        sealable(chargeFormulaSchema, epoch, record.envelope),
		"no recorded formulas":    sealable(chargeFormulaSchema, bare, record.envelope),
		"trailing bytes":          sealable(chargeFormulaSchema, in, append(bytes.Clone(record.envelope), ' ')),
		"an unparsable from date": sealable(chargeFormulaSchema, func() chargeInput { c := in; c.From = "2026-13-01"; return c }(), record.envelope),
	}
	epochResult, err := rateCandidateInput(epoch, store.formulas)
	epochEnvelope, merr := json.Marshal(chargeEnvelope{Schema: chargeFormulaSchema, Input: epoch, Result: epochResult})
	if err != nil || merr != nil {
		w.s.domain.Unlock()
		t.Fatal(err, merr)
	}
	cases["another epoch with its own envelope"] = sealable(chargeFormulaSchema, epoch, epochEnvelope)
	held := store.formulas
	store.formulas = nil
	cases["no resolver"] = sealable(chargeFormulaSchema, in, record.envelope)
	store.formulas = held
	w.s.domain.Unlock()
	if bytes.Equal(total, record.envelope) {
		t.Fatal("the total was not replaced")
	}
	for name, accepted := range cases {
		if accepted {
			t.Fatalf("%s was sealable", name)
		}
	}
	p := w.runWith(requester, w.s.Revision(), "financial_charge.request", "charge-formula", map[string]string{"candidate": "formula-candidate", "digest": digest})
	w.ok(t, "request", p, approvals.StatePending, "")
	v, b, err := w.s.financialChargeRecord(SampleWorkspace, "charge-formula")
	if err != nil || v.Digest != field(p, "digest") {
		t.Fatal(err)
	}
	w.s.domain.Lock()
	defer w.s.domain.Unlock()
	e, err := w.s.checkFinancialChargeEvidence(SampleWorkspace, "charge-formula", b)
	w.must(err)
	plan, err := w.s.preserve.prepareSeal(sealRequest{workspace: SampleWorkspace, request: "charge-formula", evidence: e})
	if err != nil || plan.spec.ID != bundleID(SampleWorkspace, "charge-formula") {
		t.Fatalf("the verified v8 envelope was not prepared %v", err)
	}
	changed := e
	changed.Envelope = total
	if _, err := w.s.preserve.prepareSeal(sealRequest{workspace: SampleWorkspace, request: "charge-formula", evidence: changed}); !isCode(err, commands.EvidenceStale) {
		t.Fatal("an envelope the resolver does not reproduce was prepared", err)
	}
	if _, err := w.s.preserve.registry.Artifact(SampleWorkspace, contentID("rs-", total)); !errors.Is(err, evidence.ErrNotFound) {
		t.Fatal("the refused envelope was kept", err)
	}
}

func isCode(err error, code commands.Code) bool {
	var failure *commands.Failure
	return errors.As(err, &failure) && failure.Code == code
}

func TestAV8ChargeIsRefusedAtTheSealAfterAnotherRevisionActivates(t *testing.T) {
	w, requester, decider, digest, fields := formulaChargeWorld(t)
	p := w.runWith(requester, w.s.Revision(), "financial_charge.request", "charge-formula", map[string]string{"candidate": "formula-candidate", "digest": digest})
	w.ok(t, "request", p, approvals.StatePending, "")
	w.checked(t, "pricing", 2, "3")
	second := w.approvedAt(t, 2, 1)
	ok(t, "revoke the revision 1 policy", policyMutate(w.world, w.c, "revoke", "capture-policy", map[string]string{"digest": fields["policy_digest"]}))
	w.bindPolicy(t, "capture-policy-2", 2)
	ok(t, "activate revision 2", w.activate(w.b, 2, second, 1, "2026-10-01"))
	w.code(t, "stale formula", w.run(decider, "financial_charge.approve", "charge-formula", map[string]string{"digest": field(p, "digest")}), 409, string(commands.EvidenceStale))
	if v, err := w.s.approvals.RequestOf(SampleWorkspace, "charge-formula"); err != nil || v.State != approvals.StatePending {
		t.Fatalf("the refused decision changed the request %+v %v", v, err)
	}
	if _, err := w.s.preserve.registry.Bundle(SampleWorkspace, bundleID(SampleWorkspace, "charge-formula")); err == nil {
		t.Fatal("a bundle was sealed")
	}
	w.s.domain.Lock()
	defer w.s.domain.Unlock()
	record := w.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "formula-candidate"}]
	candidate, _ := decodeCandidate(record)
	if w.s.chargeProducer.candidates.sealable(chargeFormulaSchema, candidate.Envelope.Input, record.envelope) {
		t.Fatal("a v8 envelope of a superseded revision is sealable or issuable")
	}
}

func TestTheV7V8AndV9RecordsKeepTheirPinnedBytes(t *testing.T) {
	t.Run("v7", func(t *testing.T) {
		f, maker, _, fields := captureHTTPWorld(t, true)
		f.ok(t, "capture", policyMutate(f, maker, "capture", "plain", fields), "captured", "")
		record := f.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "plain"}]
		if got := recordSums(record); got != pinV7 {
			t.Fatalf("v7 record bytes changed: %s", got)
		}
	})
	t.Run("v8", func(t *testing.T) {
		w, fields := formulaCaptureWorld(t, "2026-10-01")
		w.captured(t, "formula-candidate", fields)
		record := w.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "formula-candidate"}]
		digest := w.state(t, "pricing", 1).Digest
		member := `"Formulas":[{"Set":"pricing","Revision":1,"Digest":"` + digest + `","Epoch":1}]`
		if !strings.Contains(string(record.input), member) || !strings.Contains(string(record.envelope), member) {
			t.Fatalf("the chargeFormula member names changed: %s", record.input)
		}
		if got := recordSums(record); got != pinV8 {
			t.Fatalf("v8 record bytes changed: %s", got)
		}
	})
	t.Run("v9", func(t *testing.T) {
		w, in := fxCaptureWorld(t, "1350")
		w.s.cfg.Access.FXOwnerDecisions = FXOwnerDecisionsNamed
		w.releasedSnapshot(t, "snap-1")
		if _, err := w.fxCapture(in); err != nil {
			t.Fatal(err)
		}
		record := w.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "converted-candidate"}]
		if got := recordSums(record); got != pinV9 {
			t.Fatalf("v9 record bytes changed: %s", got)
		}
	})
}

const (
	pinV7 = "ba6ef6633fe3f3e2b216c088a374ef600a233c7b98e422b915aa6a5cc953bd36 4bdf9e97d0fe0ff104efd7ffd177835b1a627b611d513bc5e152cee5e07cfdbe"
	pinV8 = "9051a5cac16985cc412592bf7bd38eb2daa2a44639bdf472175e0edb61c97d08 bdb8f82554152821d6d1684c530700e4aa6a64cb445383a7a58ac9e95e790823"
	pinV9 = "df2e2aa4f8301fbc4255eddfdc68d4ff086464ae7caa0569d67c002e30358ac0 9ebda15ebd6e6c418815a109419264cb728fe5023e6fe7ce53ac78582013b8fe"
)

func TestOneImpactPartOfRealV8CandidatesUnderTheDomainLock(t *testing.T) {
	w, fields := formulaCaptureWorld(t, "2026-10-01")
	real, _ := w.captured(t, "formula-candidate", fields)
	store := &w.s.chargeProducer.candidates
	store.mu.Lock()
	for n := 1; n < formula.PartSize; n++ {
		in := real.Envelope.Input
		in.ID = fmt.Sprintf("formula-copy-%03d", n)
		input, err := json.Marshal(in)
		w.must(err)
		envelope, err := json.Marshal(chargeEnvelope{Schema: chargeFormulaSchema, Input: in, Result: real.Envelope.Result})
		w.must(err)
		sum := sha256.Sum256(envelope)
		store.records[[2]string{SampleWorkspace, in.ID}] = chargeRecord{input: input, envelope: envelope, digest: hex.EncodeToString(sum[:])}
	}
	store.mu.Unlock()
	w.checked(t, "pricing", 2, "3")
	ok(t, "impact start", w.startImpact(w.b, "pricing", 2, 1))
	begin := time.Now()
	parts := w.s.drainFormulaImpact()
	elapsed := time.Since(begin)
	impact := w.state(t, "pricing", 2).Impact
	if parts != 1 || impact == nil || len(impact.Impact.Differences) != formula.PartSize {
		t.Fatalf("%d parts, impact %+v", parts, impact)
	}
	for _, difference := range impact.Impact.Differences {
		if difference.State != formula.DifferenceChanged || difference.Baseline != "30" || difference.New != "45" {
			t.Fatalf("a real v8 candidate was not rated as captured %+v", difference)
		}
	}
	t.Logf("one part of %d real-path v8 candidates under the domain lock: %s", formula.PartSize, elapsed)
}
