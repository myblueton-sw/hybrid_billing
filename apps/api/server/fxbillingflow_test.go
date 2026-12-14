package server

import (
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
)

func (v fxV10) refused(t *testing.T, name string, got reply, id string, status int, code commands.Code, reason string) {
	t.Helper()
	if got.status != status || got.body["code"] != string(code) || !slices.Equal(bodyReasons(got), []string{reason}) {
		t.Fatalf("%s: %s", name, got.raw)
	}
	if _, err := v.s.chargeProducer.candidates.read(SampleWorkspace, id); err == nil {
		t.Fatalf("%s: the refused candidate %s was stored", name, id)
	}
}

func (v fxV10) captured(t *testing.T, id string) chargeCandidate {
	t.Helper()
	v.ok(t, id+" captured", v.take(id), "captured", "")
	return v.candidate(t, id)
}

func TestAV10ConversionRefusesHeldUnapprovedAmbiguousAndUnavailable(t *testing.T) {
	v := fxV10World(t, "")
	v.release(t, "held")
	v.refused(t, "a held line", v.take("c-held"), "c-held", http.StatusUnprocessableEntity, commands.PrerequisiteFailed, fxCaptureHeld)
	ok(t, "withdraw", v.fw.onSnapshot(v.fw.c, fxSnapshotWithdraw, "held", "reason", "stopped"))
	v.fxWrite(func(r *fx.Registry, ws string) error {
		_, err := r.RecordFetchOutcome(ws, fx.FetchOutcome{Key: fxV10Key, Attempt: 1, Outcome: fx.OutcomeFetched, Unit: 1, Value: "1350", Provider: "fxsim", Actor: "fx-fetch"})
		return err
	})
	v.s.cfg.Access.FXProvider = FXProviderSynthetic
	v.release(t, "fed")
	v.s.cfg.Access.FXProvider = FXProviderOff
	v.refused(t, "an unapproved feed rate", v.take("c-off"), "c-off", http.StatusUnprocessableEntity, commands.PrerequisiteFailed, fxUnapproved)
	v.s.cfg.Access.FXProvider = FXProviderSynthetic
	v.release(t, "second")
	v.refused(t, "two released snapshots", v.take("c-two"), "c-two", http.StatusUnprocessableEntity, commands.PrerequisiteFailed, fxCaptureAmbiguous)
	ok(t, "withdraw", v.fw.onSnapshot(v.fw.c, fxSnapshotWithdraw, "second", "reason", "stopped"))
	store := &v.s.chargeProducer.candidates
	saved := store.fx
	store.fx = nil
	v.refused(t, "no FX resolver", v.take("c-none"), "c-none", http.StatusUnprocessableEntity, commands.PrerequisiteFailed, fxCaptureUnavailable)
	store.fx = saved
	if got := v.captured(t, "c-fed"); got.Envelope.Input.FX.Snapshot != "fed" {
		t.Fatalf("a synthetic feed rate capture %+v", got.Envelope.Input.FX)
	}
}

func TestCorrectsOnAV10CaptureRefusesWithoutStoringACandidate(t *testing.T) {
	v := fxV10World(t, "1350")
	v.release(t, "snap-dec")
	corrected := func(w billingWorld, id, policy, digest string, in billingInput) reply {
		return policyMutate(w.world, w.maker, "capture", id, map[string]string{"binding": "bm", "input_review": in.review, "input_digest": in.digest, "scope_revision": in.revision, "policy": policy, "policy_digest": digest, "corrects": "earlier"})
	}
	v.refused(t, "a converting v10 correction", corrected(v.billingWorld, "c-corrects", v.policy, v.digest, v.dec), "c-corrects", http.StatusUnprocessableEntity, commands.PrerequisiteFailed, fxCorrectionUnknown)
	u := newBillingWorld(t)
	approvedBinding(t, u.world, u.maker, u.checker, "bm", billingMapping(t, u.world, "sample-contract-01"), nil)
	digest := u.policy(t, "bp", billingSpec(), nil)
	dec := u.runIn(t, "run-dec", "acct-a", "USD")
	u.ok(t, "linked", linkRecord(u.world, u.maker, "bm", "run-dec", "2026-12-01"), "linked", "")
	got := corrected(u, "c-usd", "bp", digest, dec)
	if got.status != http.StatusUnprocessableEntity || got.body["code"] != string(commands.PrerequisiteFailed) || !slices.Equal(bodyReasons(got), []string{fxCorrectionUnconverted}) {
		t.Fatalf("a non-converting v10 correction: %s", got.raw)
	}
	if _, err := u.s.chargeProducer.candidates.read(SampleWorkspace, "c-usd"); err == nil {
		t.Fatal("a refused non-converting correction was stored")
	}
	u.ok(t, "the same capture without corrects", u.capture("c-usd", "bm", "bp", digest, dec), "captured", "")
	plain := u.candidate(t, "c-usd")
	if plain.Envelope.Input.FX != nil || plain.Envelope.FXResult != nil || plain.Envelope.Schema != chargeBillingSchema {
		t.Fatalf("a non-converting v10 capture carries FX: %+v", plain.Envelope.Input.FX)
	}
}

func TestAConvertedV10ChargeKeepsCostChargeAndBilledApart(t *testing.T) {
	v := fxV10World(t, "1350")
	v.release(t, "snap-dec")
	got := v.take("c-dec")
	v.ok(t, "captured", got, "captured", "")
	candidate := v.candidate(t, "c-dec")
	if candidate.Envelope.Result.Total != "15" || candidate.Envelope.Result.Currency != "USD" || candidate.Envelope.FXResult.Total != "20250" {
		t.Fatalf("rated %s %s billed %s", candidate.Envelope.Result.Total, candidate.Envelope.Result.Currency, candidate.Envelope.FXResult.Total)
	}
	for _, line := range candidate.Envelope.Input.Lines {
		if line.Currency != "USD" {
			t.Fatalf("a cost line was converted: %+v", line)
		}
	}
	v.chargeSetup(t)
	subject, err := readSubject(v.world, "probe-dec", "c-dec", field(got, "digest"))
	if err != nil || subject.Amount != "20250" || subject.Currency != "KRW" {
		t.Fatalf("the charge approval subject %+v %v", subject, err)
	}
	currency, billed, okBilled := documentBilled(candidate, subject)
	if !okBilled || currency != "USD" || len(billed) != len(candidate.Envelope.Result.Charges) {
		t.Fatalf("documentBilled %s %+v %v", currency, billed, okBilled)
	}
	for index, charge := range billed {
		if charge.Amount != candidate.Envelope.FXResult.Charges.Lines[index].Total {
			t.Fatalf("billed line %d %s", index, charge.Amount)
		}
	}
}

func TestTheConvertedV10ChargeSealsPreviewsAndRefusesEveryChangedPart(t *testing.T) {
	v := fxV10World(t, "1350")
	v.release(t, "snap-dec")
	got := v.take("c-dec")
	v.ok(t, "captured", got, "captured", "")
	v.chargeSetup(t)
	c := billingCharge{billingWorld: v.billingWorld}
	if !c.sealable("c-dec") {
		t.Fatal("the converted v10 candidate is not sealable")
	}
	store := &v.s.chargeProducer.candidates
	record := store.records[[2]string{SampleWorkspace, "c-dec"}]
	value, err := decodeCandidate(record)
	v.must(err)
	in := value.Envelope.Input
	for name, change := range map[string]func(env *chargeEnvelope){
		"a converted total":   func(env *chargeEnvelope) { env.FXResult.Total = "20251" },
		"the snapshot digest": func(env *chargeEnvelope) { env.Input.FX.Digest = strings.Repeat("0", 64) },
		"a missing FXResult":  func(env *chargeEnvelope) { env.FXResult = nil },
	} {
		env := value.Envelope
		converted := *env.FXResult
		bound := *env.Input.FX
		env.FXResult, env.Input.FX = &converted, &bound
		change(&env)
		body := []byte(mustJSONText(t, env))
		if store.sealable(chargeBillingSchema, env.Input, body) {
			t.Fatalf("the seal accepted %s", name)
		}
	}
	if store.sealable(chargeBillingSchema, in, record.envelope) == false {
		t.Fatal("the unchanged envelope stopped sealing")
	}
	v.ok(t, "approved", c.approve(t, "charge-dec", "c-dec", field(got, "digest")), approvals.StateApproved, "")
	reader := v.as(AdminLogin)
	preview := previewBody(t, v.previewGet(reader, "charge-dec"))
	if preview.SealLabel != chargeBillingSchema || preview.Currency != "KRW" || preview.SourceCurrency != "USD" || preview.Net != "20250" || preview.FX["snapshot"] != "snap-dec" || preview.Billing == nil || preview.Billing.Run != "run-dec" {
		t.Fatalf("the converted v10 preview %+v", preview)
	}
	for _, line := range preview.Lines {
		if line.Source == "" || line.Converted == "" || line.Fee == "" || line.Amount == line.Source {
			t.Fatalf("a converted v10 preview line %+v", line)
		}
	}
	raw := v.previewGet(reader, "charge-dec").raw
	billing := raw[strings.Index(raw, `"billing"`):]
	for _, hidden := range []string{`"amount"`, `"total"`, `"net"`} {
		if strings.Contains(billing, hidden) {
			t.Fatalf("the v10 billing block carries %s: %s", hidden, billing)
		}
	}
	description := mustJSONText(t, chargePreviewReadPath())
	for _, want := range []string{"currency is the billing currency", "source_currency the rating currency", "carries no amounts"} {
		if !strings.Contains(description, want) {
			t.Fatalf("the preview description lacks %q", want)
		}
	}
	ok(t, "withdraw", v.fw.onSnapshot(v.fw.c, fxSnapshotWithdraw, "snap-dec", "reason", "stopped"))
	if c.sealable("c-dec") {
		t.Fatal("the seal accepted a withdrawn snapshot")
	}
}

func TestTheExplanationShowsTheRecordedConversionAfterTheTraces(t *testing.T) {
	v := fxV10World(t, "1350")
	v.release(t, "snap-dec")
	v.captured(t, "c-dec")
	record, candidate := explainCandidate(t, v.world, "c-dec")
	layer, _ := explainSections(closingCandidateRef{id: "c-dec", digest: record.digest, view: candidate}, explainCandidateRef{Candidate: "c-dec"}, "")
	header, _ := documentFXFacts(candidate)
	if layer.Currency != "USD" || layer.FX == nil || layer.FX["currency"] != "KRW" || layer.FX["snapshot"] != "snap-dec" || layer.FX["total"] != "20250" || layer.FX["source_currency"] != "USD" || layer.FX["rate"] == nil {
		t.Fatalf("the v10 layer fx %v", layer.FX)
	}
	for key, value := range header {
		if !reflect.DeepEqual(layer.FX[key], value) {
			t.Fatalf("the layer fx %s differs from the preview header", key)
		}
	}
	if !reflect.DeepEqual(layer.Traces, detailCandidate(candidate, candidateSummary{}).Traces) {
		t.Fatal("the layer traces differ from the candidate read")
	}
	plain := candidate
	plain.Envelope.Input.FX, plain.Envelope.FXResult = nil, nil
	if layer, _ := explainSections(closingCandidateRef{id: "plain", view: plain}, explainCandidateRef{Candidate: "plain"}, ""); layer.FX != nil {
		t.Fatalf("an unconverted candidate shows fx %v", layer.FX)
	}
	v9 := candidate
	v9.Envelope.Schema = chargeFXSchema
	if layer, _ := explainSections(closingCandidateRef{id: "v9", view: v9}, explainCandidateRef{Candidate: "v9"}, ""); layer.FX == nil || layer.FX["currency"] != "KRW" {
		t.Fatalf("a converted v9 candidate lacks fx %v", layer.FX)
	}
	rule := explainLayerRule
	for _, want := range []string{"traces, fx)", "currency is the rating currency", "fx", "billing currency", "no current rate is read"} {
		if !strings.Contains(strings.ToLower(rule), strings.ToLower(want)) {
			t.Fatalf("the x-layers text lacks %q: %s", want, rule)
		}
	}
}

func mustJSONText(t *testing.T, value any) string {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}
