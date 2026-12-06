package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/erpledger"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencelink"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
)

func fxApprovedCharge(t *testing.T) (fxWorld, map[string]string, chargeRecord) {
	t.Helper()
	w, fields, digest := fxChargeWorld(t)
	p := fxChargeRequest(w, "charge-krw", "krw-candidate", digest)
	w.ok(t, "request", p, approvals.StatePending, "")
	w.ok(t, "the v9 seal", w.run(w.as(AdminLogin), "financial_charge.approve", "charge-krw", map[string]string{"digest": field(p, "digest")}), approvals.StateApproved, "")
	return w, fields, w.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "krw-candidate"}]
}

func fxWithdrawn(w fxWorld, id string) {
	w.fxWrite(func(r *fx.Registry, ws string) error {
		_, err := r.WithdrawSnapshot(ws, id, "boss", "stopped")
		return err
	})
}

func TestAV9ChargeSealsUnderItsLabelAndReproducesByTheRecordedSnapshot(t *testing.T) {
	w, _, record := fxApprovedCharge(t)
	p := w.s.preserve
	id := bundleID(SampleWorkspace, "charge-krw")
	found := 0
	for _, item := range bundleItems(t, p, id) {
		if item.Role != evidence.Result {
			continue
		}
		view, data := storedBytes(t, p, item.Artifact)
		if view.Spec.Version != chargeFXSchema || !bytes.Equal(data, record.envelope) {
			t.Fatalf("the v9 result item %s differs from the candidate envelope", view.Spec.Version)
		}
		found++
	}
	w.s.domain.Lock()
	label, err := p.sealedResult(SampleWorkspace, "charge-krw", record.envelope)
	w.s.domain.Unlock()
	if found != 1 || err != nil || label != chargeFXSchema {
		t.Fatalf("%d result items, sealed label %q %v", found, label, err)
	}
	again, err := p.reproducer.Reproduce(evidencelink.Replay{WorkspaceID: SampleWorkspace, Bundle: id})
	if err != nil || again.Outcome != evidencelink.Reproduced {
		t.Fatalf("reproduction %+v %v", again, err)
	}
	fxWithdrawn(w, "krw-snap")
	after, err := p.reproducer.Reproduce(evidencelink.Replay{WorkspaceID: SampleWorkspace, Bundle: id})
	if err != nil || after.Outcome != evidencelink.Reproduced {
		t.Fatalf("a sealed v9 bundle no longer reproduces after its snapshot is withdrawn %+v %v", after, err)
	}
	held := w.s.chargeProducer.candidates.fx
	w.s.chargeProducer.candidates.fx = nil
	without, err := p.reproducer.Reproduce(evidencelink.Replay{WorkspaceID: SampleWorkspace, Bundle: id})
	w.s.chargeProducer.candidates.fx = held
	if err == nil && without.Outcome == evidencelink.Reproduced {
		t.Fatal("a v9 bundle was re-rendered without the fx registry")
	}
	var envelope chargeEnvelope
	w.must(json.Unmarshal(record.envelope, &envelope))
	relabel := func(change func(*chargeEnvelope)) []byte {
		copied := envelope
		change(&copied)
		data, err := json.Marshal(copied)
		w.must(err)
		return data
	}
	for name, data := range map[string][]byte{
		"the v7 label":            relabel(func(e *chargeEnvelope) { e.Schema = chargeEnvelopeSchema }),
		"the v8 label":            relabel(func(e *chargeEnvelope) { e.Schema = chargeFormulaSchema }),
		"a result without a bind": relabel(func(e *chargeEnvelope) { e.Input.FX = nil; e.Schema = chargeEnvelopeSchema }),
		"a bind without a result": relabel(func(e *chargeEnvelope) { e.FXResult = nil }),
	} {
		if _, err := (chargeRater{}).Rate(data, nil, evidencelink.Bound{}); !errors.Is(err, errCandidateInvalid) {
			t.Fatalf("%s was re-rendered: %v", name, err)
		}
	}
}

func TestTheSealAcceptsAV9EnvelopeOnlyWhenTheCurrentSnapshotReproducesItsBytes(t *testing.T) {
	w, _, digest := fxChargeWorld(t)
	store := &w.s.chargeProducer.candidates
	record := store.records[[2]string{SampleWorkspace, "krw-candidate"}]
	candidate, err := store.read(SampleWorkspace, "krw-candidate")
	w.must(err)
	in := candidate.Envelope.Input
	w.s.domain.Lock()
	sealable := func(schema string, in chargeInput, envelope []byte) bool { return store.sealable(schema, in, envelope) }
	accepted := sealable(chargeFXSchema, in, record.envelope)
	refused := map[string]bool{}
	for _, schema := range []string{chargeEnvelopeSchema, chargeFormulaSchema, "hb_charge_candidate_v10", ""} {
		refused["label "+schema] = sealable(schema, in, record.envelope)
	}
	total := bytes.Replace(record.envelope, []byte(`"Total":"20250"`), []byte(`"Total":"20251"`), 1)
	refused["a changed converted total"] = sealable(chargeFXSchema, in, total)
	refused["trailing bytes"] = sealable(chargeFXSchema, in, append(bytes.Clone(record.envelope), ' '))
	other := in
	other.FX = &fxBinding{Snapshot: in.FX.Snapshot, Digest: in.FX.ContentDigest, ContentDigest: in.FX.ContentDigest}
	refused["another recorded digest"] = sealable(chargeFXSchema, other, record.envelope)
	bare := in
	bare.FX = nil
	refused["no recorded snapshot"] = sealable(chargeFXSchema, bare, record.envelope)
	held := store.fx
	store.fx = nil
	refused["no fx registry"] = sealable(chargeFXSchema, in, record.envelope)
	store.fx = held
	w.s.domain.Unlock()
	if !accepted || bytes.Equal(total, record.envelope) {
		t.Fatal("the recorded v9 envelope was refused or the total was not replaced")
	}
	for name, ok := range refused {
		if ok {
			t.Fatalf("%s was sealable", name)
		}
	}
	p := fxChargeRequest(w, "charge-krw", "krw-candidate", digest)
	w.ok(t, "request", p, approvals.StatePending, "")
	fxWithdrawn(w, "krw-snap")
	w.s.domain.Lock()
	withdrawn := store.sealable(chargeFXSchema, in, record.envelope)
	w.s.domain.Unlock()
	if withdrawn {
		t.Fatal("a v9 envelope of a withdrawn snapshot is sealable or issuable")
	}
	w.code(t, "withdrawn snapshot", w.run(w.as(AdminLogin), "financial_charge.approve", "charge-krw", map[string]string{"digest": field(p, "digest")}), http.StatusConflict, string(commands.EvidenceStale))
	if _, err := w.s.preserve.registry.Bundle(SampleWorkspace, bundleID(SampleWorkspace, "charge-krw")); !errors.Is(err, evidence.ErrNotFound) {
		t.Fatal("a bundle was sealed", err)
	}
}

func TestAV9ChargeStopsAtTheDocumentBeforeIssuance(t *testing.T) {
	w, _, _ := fxApprovedCharge(t)
	candidate, err := w.s.chargeProducer.candidates.financialCandidate(SampleWorkspace, "krw-candidate")
	w.must(err)
	v, err := w.s.approvals.RequestOf(SampleWorkspace, "charge-krw")
	w.must(err)
	conn := erpledger.ConnectionView{Connection: erpledger.Connection{ID: "synthetic-document-erp", Entity: candidate.Envelope.Input.Normalized.Document.IssuerLegalEntityID, Currency: v.Subject.Currency, Scale: 0}, At: w.s.clock()}
	if v.Subject.Currency != "KRW" || candidate.Envelope.Result.Currency != "USD" {
		t.Fatalf("the fixture is not a USD to KRW charge: %s %s", v.Subject.Currency, candidate.Envelope.Result.Currency)
	}
	if _, _, err := documentCandidateShape(candidate, v.Subject, conn); !errors.Is(err, errCandidateInvalid) {
		t.Fatal("a converted candidate was itemized from its source-currency result", err)
	}
}

func TestARecheckShowsItsSnapshotAndOutcomeAndAHoldWhileNoTaskRuns(t *testing.T) {
	w, _, _ := fxChargeWorldAt(t, 12, -720)
	w.fxWrite(func(r *fx.Registry, ws string) error {
		_, err := r.RecordPolicyVersion(ws, "customer-ended", fx.PolicyAttributes{Level: fx.LevelCustomer, Key: "sample-le-north", Purpose: "billing", Source: "USD", Target: "KRW"}, fx.VersionInput{Version: 1, Effective: "2026-10-31", Author: "author", Method: fx.MethodEnded})
		if err == nil {
			_, err = r.RecordPolicyApproval(ws, "customer-ended", 1, fx.Approvals{Approvers: []string{"boss"}, Reference: "ok"})
		}
		return err
	})
	recheck := func() *fxRecheckView {
		got := w.fxGet(w.as(AdminLogin), "snapshots/krw-snap")
		if got.status != http.StatusOK {
			t.Fatal(got.raw)
		}
		var view fxSnapshotView
		w.must(json.Unmarshal([]byte(got.raw), &view))
		return view.Recheck
	}
	if got := recheck(); got == nil || got.Hold != fxRecheckHold || got.Job != "" {
		t.Fatalf("a pending mark without a job %+v", got)
	}
	w.s.domain.Lock()
	scheduled := w.s.scheduleFXRecheck()
	job := w.s.fx.rechecks.open[SampleWorkspace]
	w.s.domain.Unlock()
	if got := recheck(); !scheduled || got == nil || got.Hold != "" || got.Job != job || got.Task != "pending" {
		t.Fatalf("a scheduled recheck %+v", got)
	}
	if got := w.s.drainFXRecheck(); got["krw-snap"] != fxRecheckCleared {
		t.Fatalf("drain %v", got)
	}
	if got := recheck(); got != nil {
		t.Fatalf("a cleared snapshot still shows a recheck %+v", got)
	}
	read := jobWorld{world: w.world}.readJob(w.as(AdminLogin), job)
	if read.status != http.StatusOK {
		t.Fatal(read.raw)
	}
	var body jobReadBody
	w.must(json.Unmarshal([]byte(read.raw), &body))
	if len(body.Tasks) != 1 || body.Tasks[0].ID != "krw-snap" || body.Tasks[0].Outcome != fxRecheckCleared || body.Tasks[0].State != "succeeded" {
		t.Fatalf("job read %+v", body.Tasks)
	}
	w.s.domain.Lock()
	_, err := w.s.fx.registry.Snapshot(SampleWorkspace, "krw-snap")
	w.s.domain.Unlock()
	w.must(err)
}

func TestBoundCandidatesAndACaptureAtTheTwoHundredFiftySubjectSet(t *testing.T) {
	w, fields, _ := fxChargeWorld(t)
	store := &w.s.chargeProducer.candidates
	real, err := store.read(SampleWorkspace, "krw-candidate")
	w.must(err)
	store.mu.Lock()
	for n := 1; n < 250; n++ {
		in := real.Envelope.Input
		in.ID = fmt.Sprintf("krw-copy-%03d", n)
		input, err := json.Marshal(in)
		w.must(err)
		envelope, err := json.Marshal(chargeEnvelope{Schema: chargeFXSchema, Input: in, Result: real.Envelope.Result, FXResult: real.Envelope.FXResult})
		w.must(err)
		store.records[[2]string{SampleWorkspace, in.ID}] = chargeRecord{input: input, envelope: envelope, digest: fmt.Sprintf("%064d", n)}
	}
	store.mu.Unlock()
	snap := fxSnapshotState(t, w.world, "krw-snap")
	w.s.domain.RLock()
	begin := time.Now()
	bound := w.s.fxBoundCandidates(SampleWorkspace, snap)
	listed := time.Since(begin)
	w.s.domain.RUnlock()
	if len(bound) != 250 {
		t.Fatalf("%d bound candidates", len(bound))
	}
	retireCandidate(w.world, "krw-candidate")
	begin = time.Now()
	got := policyMutate(w.world, w.m, "capture", "krw-251", fields)
	captured := time.Since(begin)
	w.ok(t, "capture", got, "captured", "")
	t.Logf("fxBoundCandidates over 250 v9 candidates: %s; one capture with 250 present: %s", listed, captured)
}

func TestAnFXJournalFailureRefusesTheV9SealAndTheIssuanceGate(t *testing.T) {
	w, _, digest := fxChargeWorld(t)
	p := fxChargeRequest(w, "charge-krw", "krw-candidate", digest)
	w.ok(t, "request", p, approvals.StatePending, "")
	store := &w.s.chargeProducer.candidates
	record := store.records[[2]string{SampleWorkspace, "krw-candidate"}]
	candidate, err := store.read(SampleWorkspace, "krw-candidate")
	w.must(err)
	w.s.fault = func(at string) bool { return at == "fx-append" }
	err = w.s.fx.recorder.as("tester", "test", func() error {
		_, err := w.s.fx.registry.RecordObservation(SampleWorkspace, fx.ObservationInput{Key: fxCaptureKey, Revision: 2, Unit: 1, Value: "1400", Origin: fx.OriginManual, Evidence: "doc", Recorder: "clerk"})
		return err
	})
	w.s.fault = nil
	if err == nil || !w.s.fx.registry.Failed() {
		t.Fatalf("the fx journal did not fail: %v", err)
	}
	w.s.domain.Lock()
	sealable := store.sealable(chargeFXSchema, candidate.Envelope.Input, record.envelope)
	w.s.domain.Unlock()
	if sealable {
		t.Fatal("a v9 envelope is sealable or issuable after an fx journal failure")
	}
	got := w.run(w.as(AdminLogin), "financial_charge.approve", "charge-krw", map[string]string{"digest": field(p, "digest")})
	if got.status != http.StatusConflict && got.status != http.StatusServiceUnavailable || got.body["code"] != string(commands.EvidenceStale) && got.body["code"] != string(commands.DependencyUnavailable) {
		t.Fatalf("a decision after the fx journal failure: %d %s", got.status, got.raw)
	}
	if _, err := w.s.preserve.registry.Bundle(SampleWorkspace, bundleID(SampleWorkspace, "charge-krw")); !errors.Is(err, evidence.ErrNotFound) {
		t.Fatal("a bundle was sealed", err)
	}
}
