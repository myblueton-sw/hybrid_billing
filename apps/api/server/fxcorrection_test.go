package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencelink"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
)

func fxRefused(t *testing.T, name string, got reply, code commands.Code) {
	t.Helper()
	status := http.StatusUnprocessableEntity
	if code == commands.EvidenceStale {
		status = http.StatusConflict
	}
	if got.status != status || got.body["code"] != string(code) {
		t.Fatalf("%s: %d %s", name, got.status, got.raw)
	}
}

func fxCorrectionReason(w fxWorld, candidate, correction string) string {
	envelope, _ := fxEnvelopeOf(w, candidate)
	w.s.domain.Lock()
	err := w.s.fxCorrection(SampleWorkspace, envelope.Input, correction)
	w.s.domain.Unlock()
	var failure *commands.Failure
	if !errors.As(err, &failure) {
		return errorText(err)
	}
	return fmt.Sprint(failure.Code, failure.Fields)
}

func fxOriginalReason(w fxWorld, candidate, corrects string) string {
	envelope, _ := fxEnvelopeOf(w, candidate)
	in := envelope.Input
	in.FX = &fxBinding{Corrects: corrects}
	w.s.domain.Lock()
	_, err := w.s.chargeProducer.candidates.bindFX(in)
	w.s.domain.Unlock()
	return fxReason(err)
}

func fxCorrectionCapture(w fxWorld, fields map[string]string, id, corrects string) reply {
	copied := maps.Clone(fields)
	if corrects != "" {
		copied["corrects"] = corrects
	}
	return policyMutate(w.world, w.m, "capture", id, copied)
}

func fxCorrectionRequest(w fxWorld, id, candidate, digest, correction string) reply {
	fields := map[string]string{"candidate": candidate, "digest": digest}
	if correction != "" {
		fields["correction"] = correction
	}
	return w.runWith(w.as(Admin3Login), w.s.Revision(), "financial_charge.request", id, fields)
}

func fxEnvelopeOf(w fxWorld, id string) (chargeEnvelope, []byte) {
	record := w.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, id}]
	var envelope chargeEnvelope
	w.must(json.Unmarshal(record.envelope, &envelope))
	return envelope, record.envelope
}

func fxStaled(t *testing.T, w fxWorld, id string) {
	t.Helper()
	fxRateRevision(w, 2, "1400")
	w.s.domain.Lock()
	w.s.scheduleFXRecheck()
	w.s.domain.Unlock()
	if got := w.s.drainFXRecheck(); got[id] != fxRecheckStale {
		t.Fatalf("recheck %v", got)
	}
}

func TestACorrectionConvertsWithTheOriginalSnapshotAfterItWentStale(t *testing.T) {
	w, fields, _ := fxApprovedCharge(t)
	original, _ := fxEnvelopeOf(w, "krw-candidate")
	fxStaled(t, w, "krw-snap")
	fxRefused(t, "a plain capture on a stale snapshot", fxCorrectionCapture(w, fields, "krw-plain", ""), commands.EvidenceStale)
	got := fxCorrectionCapture(w, fields, "krw-fix", "charge-krw")
	w.ok(t, "correction capture", got, "captured", "")
	envelope, stored := fxEnvelopeOf(w, "krw-fix")
	want := fxBinding{Snapshot: "krw-snap", Digest: original.Input.FX.Digest, ContentDigest: original.Input.FX.ContentDigest, Corrects: "charge-krw"}
	if envelope.Schema != chargeFXSchema || envelope.Input.FX == nil || *envelope.Input.FX != want || envelope.FXResult == nil || envelope.FXResult.Charges.Use != fx.UseCorrection || envelope.FXResult.Total != original.FXResult.Total || envelope.FXResult.Currency != "KRW" {
		t.Fatalf("the correction was not converted with the original snapshot: %s", stored)
	}
	digest := field(got, "digest")
	malformed := envelope.Input
	malformed.ID = "krw-malformed"
	bound := *malformed.FX
	bound.Corrects = "bad id"
	malformed.FX = &bound
	w.s.domain.Lock()
	_, err := w.s.chargeProducer.candidates.capture(malformed)
	w.s.domain.Unlock()
	if !errors.Is(err, errCandidateInvalid) {
		t.Fatalf("a malformed corrected request was captured: %v", err)
	}
	store := &w.s.chargeProducer.candidates
	w.s.domain.Lock()
	accepted := store.sealable(chargeFXSchema, envelope.Input, stored)
	refused := map[string]bool{}
	for name, change := range map[string]func(*fxBinding){
		"another corrected request": func(b *fxBinding) { b.Corrects = "charge-none" },
		"no corrected request":      func(b *fxBinding) { b.Corrects = "" },
		"another content digest":    func(b *fxBinding) { b.ContentDigest = b.Digest },
	} {
		in := envelope.Input
		bound := *in.FX
		change(&bound)
		in.FX = &bound
		refused[name] = store.sealable(chargeFXSchema, in, stored)
	}
	w.s.domain.Unlock()
	if !accepted {
		t.Fatal("the recorded correction envelope was refused")
	}
	for name, ok := range refused {
		if ok {
			t.Fatalf("%s was sealable", name)
		}
	}
	unrequested := fxCorrectionRequest(w, "charge-krw-unrequested", "krw-fix", digest, "")
	fxRefused(t, "a correction capture requested without a reason", unrequested, commands.PrerequisiteFailed)
	wantReasons(t, "a request command keeps its reasons out of the body", unrequested)
	fxRefused(t, "a reversal", fxCorrectionRequest(w, "charge-krw-reversal", "krw-fix", digest, string(evidence.ConfirmedInError)), commands.PrerequisiteFailed)
	fxRefused(t, "a subject move", fxCorrectionRequest(w, "charge-krw-moved", "krw-fix", digest, string(evidence.WrongSubject)), commands.PrerequisiteFailed)
	for correction, want := range map[string]string{
		"":                                fmt.Sprint(commands.PrerequisiteFailed, []string{fxCorrectionUnrequested}),
		string(evidence.ConfirmedInError): fmt.Sprint(commands.PrerequisiteFailed, []string{fxReversalUnwired}),
		string(evidence.WrongSubject):     fmt.Sprint(commands.PrerequisiteFailed, []string{fxReversalUnwired}),
		string(evidence.WrongItems):       "nil",
		string(evidence.Recalculated):     "nil",
	} {
		if got := fxCorrectionReason(w, "krw-fix", correction); got != want {
			t.Fatalf("correction %q: %s, want %s", correction, got, want)
		}
	}
	p := fxCorrectionRequest(w, "charge-krw-fix", "krw-fix", digest, string(evidence.Recalculated))
	w.ok(t, "correction request", p, approvals.StatePending, "")
	w.ok(t, "the correction seal", w.run(w.as(AdminLogin), "financial_charge.approve", "charge-krw-fix", map[string]string{"digest": field(p, "digest")}), approvals.StateApproved, "")
	preserve := w.s.preserve
	fresh, err := preserve.registry.Bundle(SampleWorkspace, bundleID(SampleWorkspace, "charge-krw-fix"))
	if err != nil || fresh.Spec.Supersedes != bundleID(SampleWorkspace, "charge-krw") || fresh.Spec.Correction != evidence.Recalculated {
		t.Fatalf("the correction does not supersede the original: %+v %v", fresh.Spec, err)
	}
	w.s.domain.Lock()
	label, err := preserve.sealedResult(SampleWorkspace, "charge-krw-fix", stored)
	w.s.domain.Unlock()
	if err != nil || label != chargeFXSchema {
		t.Fatalf("sealed label %q %v", label, err)
	}
	fxWithdrawn(w, "krw-snap")
	again, err := preserve.reproducer.Reproduce(evidencelink.Replay{WorkspaceID: SampleWorkspace, Bundle: bundleID(SampleWorkspace, "charge-krw-fix")})
	if err != nil || again.Outcome != evidencelink.Reproduced {
		t.Fatalf("the sealed correction does not reproduce after a withdrawal %+v %v", again, err)
	}
	late := fxCorrectionCapture(w, fields, "krw-late", "charge-krw")
	w.ok(t, "a capture correcting the superseded request", late, "captured", "")
	fxRefused(t, "a correction of a superseded request", fxCorrectionRequest(w, "charge-krw-late", "krw-late", field(late, "digest"), string(evidence.Recalculated)), commands.EvidenceStale)
	if got := fxCorrectionReason(w, "krw-late", string(evidence.Recalculated)); got != fmt.Sprint(commands.EvidenceStale, []string{fxCorrectionNotCurrent}) {
		t.Fatalf("a superseded original: %s", got)
	}
	chained := fxCorrectionCapture(w, fields, "krw-chain", "charge-krw-fix")
	w.ok(t, "a correction of the correction", chained, "captured", "")
	if next, _ := fxEnvelopeOf(w, "krw-chain"); next.Input.FX == nil || next.Input.FX.Snapshot != "krw-snap" || next.Input.FX.Corrects != "charge-krw-fix" {
		t.Fatalf("a chained correction lost the original snapshot: %+v", next.Input.FX)
	}
}

func TestACorrectionWithoutAKnownSnapshotIsRefused(t *testing.T) {
	w, fields, _ := fxApprovedCharge(t)
	w.code(t, "a plain capture beside the approved charge", fxCorrectionCapture(w, fields, "krw-plain", ""), http.StatusConflict, string(commands.RevisionConflict))
	original := w.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "krw-candidate"}]
	retireCandidate(w.world, "krw-candidate")
	plain := fxCorrectionCapture(w, fields, "krw-plain", "")
	w.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "krw-candidate"}] = original
	w.ok(t, "a plain capture", plain, "captured", "")
	fxRefused(t, "a correction that names no snapshot", fxCorrectionRequest(w, "charge-krw-plain", "krw-plain", field(plain, "digest"), string(evidence.Recalculated)), commands.PrerequisiteFailed)
	if got := fxCorrectionReason(w, "krw-plain", string(evidence.Recalculated)); got != fmt.Sprint(commands.PrerequisiteFailed, []string{fxCorrectionUnknown}) {
		t.Fatalf("a converted correction without a snapshot: %s", got)
	}
	if got := fxCorrectionReason(w, "krw-plain", ""); got != "nil" {
		t.Fatalf("a plain charge: %s", got)
	}
	w.ok(t, "the plain capture as a new charge of the same target", fxCorrectionRequest(w, "charge-krw-new", "krw-plain", field(plain, "digest"), ""), approvals.StatePending, "")
	for name, corrects := range map[string]string{"an unknown request": "charge-none", "a candidate id": "krw-candidate"} {
		unknown := fxCorrectionCapture(w, fields, "krw-unknown", corrects)
		fxRefused(t, name, unknown, commands.PrerequisiteFailed)
		wantReasons(t, name, unknown, fxCorrectionUnknown)
		if got := fxOriginalReason(w, "krw-plain", corrects); got != "prerequisite_failed[fx_correction_unknown]" {
			t.Fatalf("%s: %s", name, got)
		}
	}
	envelope, _ := fxEnvelopeOf(w, "krw-plain")
	same := envelope.Input
	same.Normalized.BillingProfile.Currency = same.Policy.Currency
	same.FX = &fxBinding{Corrects: "charge-krw"}
	if _, err := w.s.chargeProducer.candidates.bindFX(same); fxReason(err) != "prerequisite_failed[fx_correction_unconverted]" {
		t.Fatalf("an unconverted correction capture: %s", fxReason(err))
	}
	moved := envelope.Input
	moved.Customer = "another-customer"
	moved.FX = &fxBinding{Corrects: "charge-krw"}
	w.s.domain.Lock()
	_, err := w.s.chargeProducer.candidates.bindFX(moved)
	w.s.domain.Unlock()
	if fxReason(err) != "prerequisite_failed[fx_correction_unknown]" {
		t.Fatalf("a correction of another target: %s", fxReason(err))
	}
	w.s.domain.Lock()
	store := &w.s.chargeProducer.candidates
	kept := store.records[[2]string{SampleWorkspace, "krw-candidate"}]
	broken := kept
	broken.digest = "unreadable"
	store.records[[2]string{SampleWorkspace, "krw-candidate"}] = broken
	w.s.domain.Unlock()
	if got := fxCorrectionReason(w, "krw-plain", string(evidence.Recalculated)); got != fmt.Sprint(commands.PrerequisiteFailed, []string{fxCorrectionUnknown}) {
		t.Fatalf("an unreadable current document: %s", got)
	}
	w.s.domain.Lock()
	store.records[[2]string{SampleWorkspace, "krw-candidate"}] = kept
	b := w.s.financialCharges["charge-krw"]
	b.Workspace = "other-workspace"
	w.s.financialCharges["charge-krw"] = b
	w.s.domain.Unlock()
	foreign := fxCorrectionCapture(w, fields, "krw-unknown", "charge-krw")
	fxRefused(t, "a request of another workspace", foreign, commands.PrerequisiteFailed)
	wantReasons(t, "a request of another workspace", foreign, fxCorrectionUnknown)
	if got := fxOriginalReason(w, "krw-plain", "charge-krw"); got != "prerequisite_failed[fx_correction_unknown]" {
		t.Fatalf("another workspace: %s", got)
	}
}

func TestASecondCorrectionRequestSupersedesTheFirstAndOnlyOneSeals(t *testing.T) {
	w, fields, _ := fxApprovedCharge(t)
	first := fxCorrectionCapture(w, fields, "krw-c1", "charge-krw")
	second := fxCorrectionCapture(w, fields, "krw-c2", "charge-krw")
	w.ok(t, "first correction capture", first, "captured", "")
	w.ok(t, "second correction capture", second, "captured", "")
	p1 := fxCorrectionRequest(w, "charge-krw-c1", "krw-c1", field(first, "digest"), string(evidence.Recalculated))
	w.ok(t, "first correction request", p1, approvals.StatePending, "")
	p2 := fxCorrectionRequest(w, "charge-krw-c2", "krw-c2", field(second, "digest"), string(evidence.Recalculated))
	w.ok(t, "second correction request", p2, approvals.StatePending, "")
	if v, err := w.s.approvals.RequestOf(SampleWorkspace, "charge-krw-c1"); err != nil || v.State != approvals.StateSuperseded {
		t.Fatalf("the second request left the first %s %v", v.State, err)
	}
	fxRefused(t, "the superseded first correction approved", w.run(w.as(AdminLogin), "financial_charge.approve", "charge-krw-c1", map[string]string{"digest": field(p1, "digest")}), commands.EvidenceStale)
	if _, err := w.s.preserve.registry.Bundle(SampleWorkspace, bundleID(SampleWorkspace, "charge-krw-c1")); err == nil {
		t.Fatal("the superseded correction was sealed")
	}
	w.ok(t, "second correction approved", w.run(w.as(AdminLogin), "financial_charge.approve", "charge-krw-c2", map[string]string{"digest": field(p2, "digest")}), approvals.StateApproved, "")
	fresh, err := w.s.preserve.registry.Bundle(SampleWorkspace, bundleID(SampleWorkspace, "charge-krw-c2"))
	if err != nil || fresh.Spec.Supersedes != bundleID(SampleWorkspace, "charge-krw") {
		t.Fatalf("the second correction does not supersede the original: %+v %v", fresh.Spec, err)
	}
	if got := fxCorrectionReason(w, "krw-c1", string(evidence.Recalculated)); got != fmt.Sprint(commands.EvidenceStale, []string{fxCorrectionNotCurrent}) {
		t.Fatalf("the first correction after the second was sealed: %s", got)
	}
}

func TestACorrectionOfASnapshotWithAVoidedObservationIsRefused(t *testing.T) {
	w, fields, _ := fxApprovedCharge(t)
	used := 0
	w.s.domain.Lock()
	snap, err := w.s.fx.registry.Snapshot(SampleWorkspace, "krw-snap")
	w.s.domain.Unlock()
	w.must(err)
	for _, entry := range snap.Entries {
		for _, observation := range entry.Observations {
			if observation.Key == fxCaptureKey && observation.Revision == 1 {
				used++
			}
		}
	}
	if used == 0 {
		t.Fatalf("the snapshot does not use the first revision: %+v", snap.Entries)
	}
	w.ok(t, "a correction with intact observations", fxCorrectionCapture(w, fields, "krw-intact", "charge-krw"), "captured", "")
	fxRateRevision(w, 2, "1400")
	w.fxWrite(func(r *fx.Registry, ws string) error {
		_, err := r.VoidObservation(ws, fxCaptureKey, 2, "clerk", "doc", "mistake")
		if err == nil {
			_, err = r.RecordVoidApproval(ws, fxCaptureKey, 2, "boss", "ok")
		}
		return err
	})
	if got := fxOriginalReason(w, "krw-intact", "charge-krw"); got != "not an fx refusal: nil" {
		t.Fatalf("a void of a revision the snapshot did not use: %s", got)
	}
	w.fxWrite(func(r *fx.Registry, ws string) error {
		_, err := r.VoidObservation(ws, fxCaptureKey, 1, "clerk", "doc", "mistake")
		return err
	})
	if got := fxOriginalReason(w, "krw-intact", "charge-krw"); got != "not an fx refusal: nil" {
		t.Fatalf("a void awaiting approval: %s", got)
	}
	w.fxWrite(func(r *fx.Registry, ws string) error {
		_, err := r.RecordVoidApproval(ws, fxCaptureKey, 1, "boss", "ok")
		return err
	})
	voided := fxCorrectionCapture(w, fields, "krw-voided", "charge-krw")
	fxRefused(t, "a correction of a voided rate", voided, commands.PrerequisiteFailed)
	wantReasons(t, "a correction of a voided rate", voided, fxCorrectionVoided)
	if got := fxOriginalReason(w, "krw-intact", "charge-krw"); got != "prerequisite_failed[fx_correction_voided]" {
		t.Fatalf("a voided observation: %s", got)
	}
}
