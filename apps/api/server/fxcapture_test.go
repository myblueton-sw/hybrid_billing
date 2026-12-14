package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencelink"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
	"github.com/myblueton-sw/hybrid_billing/modules/inputauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/inputreview"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

const fxCaptureNeedText = "billing,USD,KRW,sample-le-north,sample-contract-01,2026-10-31"

var fxCaptureKey = fx.Key{Source: "bank", Series: "deal", Base: "USD", Quote: "KRW", Date: "2026-10-31"}

func fxCaptureWorld(t *testing.T, value string) (fxWorld, chargeInput) {
	t.Helper()
	old := start
	start = time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC)
	t.Cleanup(func() { start = old })
	f, maker, _, fields := captureHTTPWorld(t, true)
	f.ok(t, "capture", policyMutate(f, maker, "capture", "source-candidate", fields), "captured", "")
	source, err := f.s.chargeProducer.candidates.read(SampleWorkspace, "source-candidate")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.grantFX(SampleAdmin3, f.s.clock()); err != nil {
		t.Fatal(err)
	}
	w := fxWorld{world: f, a: f.as(AdminLogin), b: f.as(Admin2Login), c: f.as(Admin3Login), m: maker}
	w.fxWrite(func(r *fx.Registry, ws string) error {
		version := fx.VersionInput{Version: 1, Effective: "2026-10-21", Author: "author", Method: fx.MethodDated, RateSource: "bank", Series: "deal",
			Construction: fx.ConstructionDirect, Rule: fx.RuleHold, Spread: "0", Fee: "0", QuoteScale: 2, QuoteMode: "half_even", Tolerance: "0.0001", Quantum: "1",
			AmountMode: "half_even", Order: fx.Order}
		_, err := r.RecordPolicyVersion(ws, "usd", fx.PolicyAttributes{Level: fx.LevelContract, Key: "sample-contract-01", Purpose: "billing", Source: "USD", Target: "KRW"}, version)
		if err == nil {
			_, err = r.RecordPolicyApproval(ws, "usd", 1, fx.Approvals{Approvers: []string{"boss"}, Reference: "ok"})
		}
		w.advance(13 * 24 * time.Hour)
		if err == nil && value != "" {
			_, err = r.RecordObservation(ws, fx.ObservationInput{Key: fxCaptureKey, Revision: 1, Unit: 1, Value: value, Origin: fx.OriginManual, Evidence: "doc", Recorder: "clerk"})
		}
		if err == nil && value != "" {
			_, err = r.RecordObservationApproval(ws, fxCaptureKey, 1, "boss", "ok")
		}
		return err
	})
	w.a, w.b, w.c, w.m = w.as(AdminLogin), w.as(Admin2Login), w.as(Admin3Login), w.as(MemberLogin)
	w.stagePolicy(t, "fx_snapshot_approval_policy", "fxs-1", "1", "fx")
	w.fxAuthority(t, "fx_snapshot_approval_authority", "snap-top", SampleAdmin3, "KRW", "5000")
	in := source.Envelope.Input
	in.ID = "converted-candidate"
	in.Normalized.BillingProfile.Currency = "KRW"
	return w, in
}

func (w fxWorld) releasedSnapshot(t *testing.T, id string) {
	t.Helper()
	digest := w.prepared(t, id, fxCaptureNeedText)
	ok(t, "request", w.onSnapshot(w.b, fxSnapshotRequestApproval, id, "digest", digest))
	ok(t, "approve", w.onSnapshot(w.c, fxSnapshotApprove, id, "digest", digest))
	ok(t, "release", w.onSnapshot(w.c, fxSnapshotRelease, id, "digest", digest))
}

func (w fxWorld) fxCapture(in chargeInput) (chargeCandidate, error) {
	w.s.domain.Lock()
	defer w.s.domain.Unlock()
	p := w.s.chargeProducer
	bound, err := p.candidates.bindFX(in)
	if err != nil {
		return chargeCandidate{}, err
	}
	in.FX = bound
	return p.candidates.capture(in)
}

func fxReason(err error) string {
	var refused *fxCaptureError
	if !errors.As(err, &refused) {
		return "not an fx refusal: " + errorText(err)
	}
	return string(refused.code) + "[" + refused.reason + "]"
}

func errorText(err error) string {
	if err == nil {
		return "nil"
	}
	return err.Error()
}

func TestACrossCurrencyCaptureIsRatedInTheSourceAndConvertedUnderV9(t *testing.T) {
	w, in := fxCaptureWorld(t, "1350")
	w.s.cfg.Access.FXOwnerDecisions = FXOwnerDecisionsNamed
	if _, err := w.fxCapture(in); fxReason(err) != "evidence_stale[fx_snapshot_not_released]" {
		t.Fatalf("no released snapshot: %v", err)
	}
	w.releasedSnapshot(t, "snap-1")
	candidate, err := w.fxCapture(in)
	if err != nil {
		t.Fatal(err)
	}
	snap, _ := w.s.fx.registry.Snapshot(w.s.Workspace(), "snap-1")
	env := candidate.Envelope
	if env.Schema != chargeFXSchema || !reflect.DeepEqual(env.Input.FX, &fxBinding{Snapshot: "snap-1", Digest: snap.Digest, ContentDigest: snap.ContentDigest}) ||
		env.Result.Currency != "USD" || env.Result.Total != "15" || env.FXResult == nil || env.FXResult.Currency != "KRW" || env.FXResult.Total != "20250" {
		t.Fatalf("v9 %s %+v %+v %+v", env.Schema, env.Input.FX, env.Result.Total, env.FXResult)
	}
	group := env.FXResult.Charges.Groups[0]
	if len(env.FXResult.Charges.Groups) != 1 || group.Need != fxNeedID(strings.Split(fxCaptureNeedText, ",")) || group.AmountDifference != "0" || group.Lines != len(env.Result.Charges) {
		t.Fatalf("group %+v", env.FXResult.Charges.Groups)
	}
	for _, line := range env.FXResult.Charges.Lines {
		if line.Kind != fx.ResultConverted || line.Rate == nil || line.Rate.Policy != "usd" || line.Rate.Date != "2026-10-31" {
			t.Fatalf("line %+v", line)
		}
	}
	again, err := w.s.chargeProducer.candidates.fx.convert(env.Input, env.Result)
	if err != nil || !reflect.DeepEqual(again, env.FXResult) {
		t.Fatalf("re-conversion with the recorded snapshot %v", err)
	}
	for _, schema := range []string{"hb_charge_candidate_v5", "hb_charge_candidate_v6", "hb_charge_candidate_v7", chargeFormulaSchema, chargeFXSchema} {
		relabelled := candidate
		relabelled.Envelope.Schema = schema
		if _, err := summarizeCandidate(relabelled, SampleWorkspace, "converted-candidate"); (err == nil) != (schema == chargeFXSchema) {
			t.Fatalf("a v9 candidate read as %s: %v", schema, err)
		}
	}
	summary, err := summarizeCandidate(candidate, SampleWorkspace, "converted-candidate")
	if err != nil || summary.Converted != "20250" || summary.Target != "KRW" || summary.Snapshot != "snap-1" || summary.Currency != "USD" {
		t.Fatalf("summary %+v %v", summary, err)
	}
	unbound := in
	unbound.ID = "unbound"
	if _, err := w.s.chargeProducer.candidates.capture(unbound); !errors.Is(err, errCandidateInvalid) {
		t.Fatal("a cross-currency input was captured without a snapshot", err)
	}
	same := in
	same.ID, same.Normalized.BillingProfile.Currency, same.FX = "same", "USD", candidate.Envelope.Input.FX
	if _, err := w.s.chargeProducer.candidates.capture(same); !errors.Is(err, errCandidateInvalid) {
		t.Fatal("a same-currency input was converted", err)
	}
	if _, err := w.s.chargeProducer.candidates.capture(env.Input); err != nil {
		t.Fatal("an identical repeat", err)
	}
	stored := w.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "converted-candidate"}].envelope
	relabelled := bytes.Replace(stored, []byte(`"Schema":"`+chargeFXSchema+`"`), []byte(`"Schema":"hb_charge_candidate_v7"`), 1)
	if _, err := (chargeRater{}).Rate(relabelled, nil, evidencelink.Bound{}); bytes.Equal(relabelled, stored) || !errors.Is(err, errCandidateInvalid) {
		t.Fatal("evidence re-render accepted v9 under the v7 label", err)
	}
	tampered := env.Input
	tampered.FX = &fxBinding{Snapshot: "snap-1", Digest: strings.Repeat("a", 64), ContentDigest: snap.ContentDigest}
	if _, err := w.s.chargeProducer.candidates.fx.convert(tampered, env.Result); fxReason(err) != "evidence_stale[fx_snapshot_not_released]" {
		t.Fatalf("a recorded digest that differs: %v", err)
	}
	unpaired := candidate
	unpaired.Envelope.FXResult = nil
	if _, err := summarizeCandidate(unpaired, SampleWorkspace, "converted-candidate"); err == nil {
		t.Fatal("a v9 candidate without its conversion was read")
	}
	ok(t, "withdraw", w.onSnapshot(w.c, fxSnapshotWithdraw, "snap-1", "reason", "stopped"))
	if _, err := w.s.chargeProducer.candidates.fx.convert(env.Input, env.Result); fxReason(err) != "evidence_stale[fx_snapshot_not_released]" {
		t.Fatalf("a withdrawn snapshot converted: %v", err)
	}
	other := in
	other.ID = "after-withdrawal"
	if _, err := w.fxCapture(other); fxReason(err) != "evidence_stale[fx_snapshot_not_released]" {
		t.Fatalf("captured after withdrawal: %v", err)
	}
}

func TestACrossCurrencyCaptureRefusesHeldAmbiguousFormulaAndUnapprovedFeed(t *testing.T) {
	w, in := fxCaptureWorld(t, "")
	w.s.cfg.Access.FXOwnerDecisions = FXOwnerDecisionsNamed
	w.releasedSnapshot(t, "held")
	if _, err := w.fxCapture(in); fxReason(err) != "prerequisite_failed[fx_line_held]" {
		t.Fatalf("a held line: %v", err)
	}
	if _, err := w.s.chargeProducer.candidates.read(SampleWorkspace, in.ID); err == nil {
		t.Fatal("a held capture was stored")
	}
	ok(t, "withdraw", w.onSnapshot(w.c, fxSnapshotWithdraw, "held", "reason", "stopped"))
	w.fxWrite(func(r *fx.Registry, ws string) error {
		_, err := r.RecordFetchOutcome(ws, fx.FetchOutcome{Key: fxCaptureKey, Attempt: 1, Outcome: fx.OutcomeFetched, Unit: 1, Value: "1350", Provider: "fxsim", Actor: "fx-fetch"})
		return err
	})
	w.s.cfg.Access.FXProvider = FXProviderSynthetic
	w.releasedSnapshot(t, "fed")
	entry := w.last(t)
	if entry.Op.Kind != fx.OpSnapshotRelease || entry.Basis == nil || *entry.Basis != (fxReleaseBasis{Provider: FXProviderSynthetic, OwnerDecisions: FXOwnerDecisionsNamed, UnapprovedFeed: true}) {
		t.Fatalf("release basis %+v", entry.Basis)
	}
	fed, err := w.fxCapture(in)
	if err != nil {
		t.Fatal("a synthetic feed rate was refused", err)
	}
	w.s.cfg.Access.FXProvider = FXProviderOff
	if _, err := w.s.chargeProducer.candidates.fx.convert(fed.Envelope.Input, fed.Envelope.Result); fxReason(err) != "prerequisite_failed[unapproved_feed_rate]" {
		t.Fatalf("an unapproved feed rate converted outside synthetic: %v", err)
	}
	later := in
	later.ID = "unapproved-feed"
	if _, err := w.fxCapture(later); fxReason(err) != "prerequisite_failed[unapproved_feed_rate]" {
		t.Fatalf("an unapproved feed rate outside synthetic: %v", err)
	}
	w.s.cfg.Access.FXProvider = FXProviderSynthetic
	digest := w.prepared(t, "elsewhere", "billing,USD,KRW,sample-le-north,sample-contract-01,2026-10-30")
	ok(t, "request", w.onSnapshot(w.b, fxSnapshotRequestApproval, "elsewhere", "digest", digest))
	ok(t, "approve", w.onSnapshot(w.c, fxSnapshotApprove, "elsewhere", "digest", digest))
	ok(t, "release", w.onSnapshot(w.c, fxSnapshotRelease, "elsewhere", "digest", digest))
	w.s.cfg.Access.FXProvider = FXProviderOff
	if _, err := w.fxCapture(later); fxReason(err) != "prerequisite_failed[unapproved_feed_rate]" {
		t.Fatalf("a snapshot for another need was bound: %v", err)
	}
	if _, err := w.s.chargeProducer.candidates.bindFX(later); fxReason(err) != "prerequisite_failed[unapproved_feed_rate]" {
		t.Fatalf("an unapproved feed rate was bound outside synthetic: %v", err)
	}
	w.s.cfg.Access.FXProvider = FXProviderSynthetic
	w.releasedSnapshot(t, "second")
	if _, err := w.fxCapture(later); fxReason(err) != "prerequisite_failed[fx_snapshot_ambiguous]" {
		t.Fatalf("two released snapshots: %v", err)
	}
	formula := later
	formula.Formulas = []chargeFormula{{Set: "pricing", Revision: 1, Digest: strings.Repeat("a", 64), Epoch: 1}}
	if _, err := w.fxCapture(formula); fxReason(err) != "prerequisite_failed[fx_with_formula]" {
		t.Fatalf("formula and fx together: %v", err)
	}
	formula.FX = &fxBinding{Snapshot: "fed", Digest: strings.Repeat("a", 64), ContentDigest: strings.Repeat("a", 64)}
	if _, err := w.s.chargeProducer.candidates.capture(formula); !errors.Is(err, errCandidateInvalid) {
		t.Fatal("the capture backstop admitted formula and fx together", err)
	}
	mixed := later
	mixed.Lines = append([]rating.Line(nil), later.Lines...)
	mixed.Lines[0].Outcome = "sold"
	if !ratingMembers(mixed) || candidateSchema(mixed) == "hb_charge_candidate_v10" {
		t.Fatal("the mixed input is not a v9 input with contract-level members")
	}
	ok(t, "withdraw", w.onSnapshot(w.c, fxSnapshotWithdraw, "second", "reason", "stopped"))
	mixed.ID = "mixed"
	if _, err := w.fxCapture(mixed); !errors.Is(err, errCandidateInvalid) {
		t.Fatal("fx with contract-level members was captured before v10", err)
	}
	other := &w.s.chargeProducer.candidates
	saved := other.fx
	other.fx = nil
	if _, err := other.bindFX(later); fxReason(err) != "prerequisite_failed[fx_unavailable]" {
		t.Fatalf("no fx resolver: %v", err)
	}
	other.fx = saved
	foreign := later
	foreign.Workspace = "other-workspace"
	if _, err := other.bindFX(foreign); fxReason(err) != "prerequisite_failed[fx_unavailable]" {
		t.Fatalf("another workspace: %v", err)
	}
}

func TestTheFXStatusAndSettingsRecordShowOwnerDecisionsAndReleasesJournalTheirBasis(t *testing.T) {
	w := fxSnapshotWorld(t, synthetic, false)
	if status := w.fxGet(w.a, "status"); status.body["owner_decisions"] != FXOwnerDecisionsPending {
		t.Fatalf("status %v", status.body)
	}
	digest := w.prepared(t, "s", fxBillingNeed)
	ok(t, "request", w.onSnapshot(w.b, fxSnapshotRequestApproval, "s", "digest", digest))
	ok(t, "approve", w.onSnapshot(w.c, fxSnapshotApprove, "s", "digest", digest))
	ok(t, "release", w.onSnapshot(w.c, fxSnapshotRelease, "s", "digest", digest))
	entry := w.last(t)
	if entry.Basis == nil || *entry.Basis != (fxReleaseBasis{Provider: FXProviderSynthetic, OwnerDecisions: FXOwnerDecisionsPending}) {
		t.Fatalf("basis %+v", entry.Basis)
	}
	for _, other := range w.entries(t) {
		if (other.Basis != nil) != (other.Op.Kind == fx.OpSnapshotRelease) {
			t.Fatalf("a basis on %s", other.Op.Kind)
		}
	}
	again := w.restart(nil)
	if snap, err := again.s.fx.registry.Snapshot(again.s.Workspace(), "s"); err != nil || snap.State != fx.SnapshotReleased {
		t.Fatalf("replay %+v %v", snap, err)
	}
	err := again.s.fx.recorder.as("tester", "test", func() error {
		_, err := again.s.fx.registry.WithdrawSnapshot(again.s.Workspace(), "s", "w", "stopped")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	refused := again.s.fx.recorder.as("tester", "test", func() error { return again.s.fx.recorder.Record(fx.Op{Kind: fx.OpSnapshotRelease, At: start}) })
	if !errors.Is(refused, fx.ErrNotRecorded) {
		t.Fatal("a release without a basis was recorded", refused)
	}
}

func TestAScopeIsPricedInItsSourceCurrencyAndOldEnvelopesKeepTheirBytes(t *testing.T) {
	f, maker, _, fields := captureHTTPWorld(t, true)
	p := f.s.chargeProducer
	scope := policyHTTPSpec().Scope
	f.s.domain.Lock()
	spec := policyHTTPSpec()
	source, err := p.scopeSourceCurrency(scope, spec.From, spec.To, "KRW")
	other := scope
	other.Contract = "another-contract"
	fallback, ferr := p.scopeSourceCurrency(other, spec.From, spec.To, "KRW")
	f.s.domain.Unlock()
	if err != nil || source != "USD" || ferr != nil || fallback != "KRW" {
		t.Fatalf("source %q %v, fallback %q %v", source, err, fallback, ferr)
	}
	f.ok(t, "capture", policyMutate(f, maker, "capture", "plain", fields), "captured", "")
	profile, _, err := f.s.orgs.BillingProfile(SampleWorkspace, scope.BillingProfile)
	if err != nil {
		t.Fatal(err)
	}
	profile.ID, profile.Currency = "sample-profile-krw", "KRW"
	version, err := f.s.orgs.PutBillingProfile(profile, 0)
	if err != nil {
		t.Fatal(err)
	}
	owned, err := p.captureBinding(SampleWorkspace, "sample-charge-binding")
	if err != nil {
		t.Fatal(err)
	}
	b := owned.Binding
	b.ID, b.BillingProfile, b.BillingRevision, b.Policy = "krw-binding", profile.ID, version, rating.Policy{Currency: "KRW", Path: rating.Resale}
	spec = policyHTTPSpec()
	krw := scope
	krw.BillingProfile = profile.ID
	f.s.domain.Lock()
	err = p.retainCaptureBindingLocked(SampleWorkspace, owned.SourceRun, b)
	target, terr := candidatePricingTargets{p}.Current(krw, spec.From, spec.To)
	f.s.domain.Unlock()
	if err != nil || terr != nil || target.Currency != "USD" {
		t.Fatalf("a KRW profile with a USD source is priced in %q: %v %v", target.Currency, err, terr)
	}
	for _, id := range []string{"plain", "sample-charge-01"} {
		record := p.candidates.records[[2]string{SampleWorkspace, id}]
		if strings.Contains(string(record.input), `"FX"`) || strings.Contains(string(record.envelope), `"FX`) {
			t.Fatalf("%s gained an fx member", id)
		}
	}
}

const fxKRWProfile = "sample-profile-krw"

func fxKRWScope(t *testing.T) func(world) {
	return func(f world) {
		t.Helper()
		p := f.s.chargeProducer
		profile, _, err := f.s.orgs.BillingProfile(SampleWorkspace, "sample-profile-north")
		if err != nil {
			t.Fatal(err)
		}
		profile.ID, profile.Currency = fxKRWProfile, "KRW"
		version, err := f.s.orgs.PutBillingProfile(profile, 0)
		if err != nil {
			t.Fatal(err)
		}
		owned, err := p.captureBinding(SampleWorkspace, "sample-charge-binding")
		if err != nil {
			t.Fatal(err)
		}
		b := owned.Binding
		b.ID, b.BillingProfile, b.BillingRevision, b.Policy = "krw-binding", fxKRWProfile, version, rating.Policy{Currency: "KRW", Path: rating.Resale}
		f.s.domain.Lock()
		err = p.retainCaptureBindingLocked(SampleWorkspace, owned.SourceRun, b)
		f.s.domain.Unlock()
		if err != nil {
			t.Fatal(err)
		}
	}
}

func fxCommandWorld(t *testing.T) (fxWorld, map[string]string) {
	t.Helper()
	return fxCommandWorldAt(t, 13, 0)
}

func fxCommandWorldAt(t *testing.T, days, offset int) (fxWorld, map[string]string) {
	t.Helper()
	old := start
	start = time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC)
	t.Cleanup(func() { start = old })
	f, maker, checker, _, _ := policyHTTPWorld(t, fxKRWScope(t))
	provisionInputCapability(t, f, inputauthority.Confirm)
	retireCandidate(f, "sample-charge-01")
	spec := policyHTTPSpec()
	spec.Scope.BillingProfile = fxKRWProfile
	text := policySpecText(t, spec)
	prepared := policyRead(f, maker, "prepare", "krw-policy", map[string]string{"spec": text})
	proposal := policyMutate(f, maker, "propose", "krw-policy", policyProposalFields(prepared, text))
	f.ok(t, "proposal", proposal, pricingpolicy.Pending, "")
	f.ok(t, "approval", policyMutate(f, checker, "approve", "krw-policy", map[string]string{"digest": field(proposal, "digest")}), pricingpolicy.Approved, "")
	review := inputRecord(t, f)
	f.ok(t, "confirm input", decideInput(f, maker, "confirm_publish", review.Evidence.Digest, "0"), inputreview.Eligible, "")
	if err := f.s.grantFX(SampleAdmin3, f.s.clock()); err != nil {
		t.Fatal(err)
	}
	w := fxWorld{world: f}
	w.fxWrite(func(r *fx.Registry, ws string) error {
		version := fx.VersionInput{Version: 1, Effective: "2026-10-21", Author: "author", Method: fx.MethodDated, RateSource: "bank", Series: "deal",
			Construction: fx.ConstructionDirect, Rule: fx.RuleHold, Spread: "0", Fee: "0", QuoteScale: 2, QuoteMode: "half_even", Tolerance: "0.0001", Quantum: "1",
			AmountMode: "half_even", Order: fx.Order}
		var err error
		if offset != 0 {
			err = r.SetOffset(offset)
		}
		if err == nil {
			_, err = r.RecordPolicyVersion(ws, "usd", fx.PolicyAttributes{Level: fx.LevelContract, Key: "sample-contract-01", Purpose: "billing", Source: "USD", Target: "KRW"}, version)
		}
		if err == nil {
			_, err = r.RecordPolicyApproval(ws, "usd", 1, fx.Approvals{Approvers: []string{"boss"}, Reference: "ok"})
		}
		w.advance(time.Duration(days) * 24 * time.Hour)
		if err == nil {
			_, err = r.RecordObservation(ws, fx.ObservationInput{Key: fxCaptureKey, Revision: 1, Unit: 1, Value: "1350", Origin: fx.OriginManual, Evidence: "doc", Recorder: "clerk"})
		}
		if err == nil {
			_, err = r.RecordObservationApproval(ws, fxCaptureKey, 1, "boss", "ok")
		}
		return err
	})
	w.a, w.b, w.c, w.m = w.as(AdminLogin), w.as(Admin2Login), w.as(Admin3Login), w.as(MemberLogin)
	provisionPricingCapability(t, w.world, "use", SampleMember)
	w.m = w.as(MemberLogin)
	w.stagePolicy(t, "fx_snapshot_approval_policy", "fxs-1", "1", "fx")
	w.fxAuthority(t, "fx_snapshot_approval_authority", "snap-top", SampleAdmin3, "KRW", "5000")
	w.s.cfg.Access.FXOwnerDecisions = FXOwnerDecisionsNamed
	return w, map[string]string{"binding": "krw-binding", "input_review": sampleInputReview, "input_digest": review.Evidence.Digest, "scope_revision": "1",
		"policy": "krw-policy", "policy_digest": field(proposal, "digest")}
}

func TestACrossCurrencyCaptureThroughTheCommandGivesAKRWChargeSubject(t *testing.T) {
	w, fields := fxCommandWorld(t)
	w.code(t, "no fx binding", policyMutate(w.world, w.m, "capture", "krw-early", fields), http.StatusConflict, string(commands.EvidenceStale))
	if _, err := w.s.chargeProducer.candidates.read(SampleWorkspace, "krw-early"); err == nil {
		t.Fatal("a cross-currency candidate was stored without a snapshot")
	}
	w.releasedSnapshot(t, "krw-snap")
	got := policyMutate(w.world, w.m, "capture", "krw-candidate", fields)
	w.ok(t, "capture", got, "captured", "")
	candidate, err := w.s.chargeProducer.candidates.read(SampleWorkspace, "krw-candidate")
	if err != nil || candidate.Envelope.Schema != chargeFXSchema || candidate.Envelope.Input.FX == nil || candidate.Envelope.Input.FX.Snapshot != "krw-snap" ||
		candidate.Envelope.Result.Currency != "USD" || candidate.Envelope.Result.Total != "15" || candidate.Envelope.FXResult.Currency != "KRW" || candidate.Envelope.FXResult.Total != "20250" {
		t.Fatalf("command capture %+v %v", candidate.Envelope, err)
	}
	subjectPolicy(t, w.world, "subject-policy", "2", "attribution,input,mapping,result,rule")
	subject, err := readSubject(w.world, "financial-krw", "krw-candidate", field(got, "digest"))
	if err != nil || subject.Amount != "20250" || subject.Currency != "KRW" || subject.Digests["result"] != field(got, "digest") {
		t.Fatalf("charge subject %+v %v", subject, err)
	}
	ok(t, "withdraw", w.onSnapshot(w.c, fxSnapshotWithdraw, "krw-snap", "reason", "stopped"))
	if _, err := readSubject(w.world, "financial-krw-2", "krw-candidate", field(got, "digest")); !fxStaleCode(err) {
		t.Fatalf("a candidate of a withdrawn snapshot is approvable: %v", err)
	}
	w.code(t, "withdrawn snapshot", policyMutate(w.world, w.m, "capture", "krw-late", fields), http.StatusConflict, string(commands.EvidenceStale))
}

func TestAHistoricRunInAnotherCurrencyDoesNotPoisonANewPeriod(t *testing.T) {
	f, _, _, _ := captureHTTPWorld(t, true)
	p := f.s.chargeProducer
	spec := policyHTTPSpec()
	f.s.domain.Lock()
	defer f.s.domain.Unlock()
	owned, err := p.captureBinding(SampleWorkspace, "sample-charge-binding")
	if err != nil {
		t.Fatal(err)
	}
	held := p.sources[[2]string{SampleWorkspace, owned.SourceRun}]
	var packet sourcePacket
	if err := json.Unmarshal(held.Packet, &packet); err != nil {
		t.Fatal(err)
	}
	packet.Run.ID, packet.Run.Expected = "historic-run", map[string]map[string]string{packet.CostField: {"EUR": "15"}}
	body, err := json.Marshal(packet)
	if err != nil {
		t.Fatal(err)
	}
	historic := *held
	historic.Packet = body
	p.sources[[2]string{SampleWorkspace, "historic-run"}] = &historic
	var bound candidateCaptureBinding
	if err := json.Unmarshal(p.captureBindings[[2]string{SampleWorkspace, "sample-charge-binding"}], &bound); err != nil {
		t.Fatal(err)
	}
	bound.SourceRun = "historic-run"
	bound.Binding.ID, bound.Binding.Period, bound.Binding.From, bound.Binding.To = "historic-binding", "2026-09", "2026-09-01", "2026-09-30"
	if body, err = json.Marshal(bound); err != nil {
		t.Fatal(err)
	}
	p.captureBindings[[2]string{SampleWorkspace, "historic-binding"}] = body
	september := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name     string
		from, to time.Time
		want     string
	}{
		{"the new period", spec.From, spec.To, "USD"},
		{"the historic period", september, spec.From, "EUR"},
		{"a later period", spec.To, spec.To.AddDate(0, 1, 0), "KRW"},
		{"a day before the historic period", september.AddDate(0, 0, -1), september, "KRW"},
		{"the last historic day", spec.From.AddDate(0, 0, -1), spec.From, "EUR"},
	} {
		if got, err := p.scopeSourceCurrency(spec.Scope, c.from, c.to, "KRW"); err != nil || got != c.want {
			t.Errorf("%s: %q %v", c.name, got, err)
		}
	}
	if got, err := p.scopeSourceCurrency(spec.Scope, september, spec.To, "KRW"); !errors.Is(err, errSourceCurrencyMixed) {
		t.Fatalf("a span over both currencies: %q %v", got, err)
	}
	for _, c := range []struct {
		from, to string
		counted  bool
	}{
		{"2026-10-31", "2026-10-31", true},
		{"2026-10-31", "2026-11-30", true},
		{"2026-11-01", "2026-11-30", false},
	} {
		bound.Binding.From, bound.Binding.To = c.from, c.to
		if body, err = json.Marshal(bound); err != nil {
			t.Fatal(err)
		}
		p.captureBindings[[2]string{SampleWorkspace, "historic-binding"}] = body
		got, err := p.scopeSourceCurrency(spec.Scope, spec.From, spec.To, "KRW")
		if c.counted && !errors.Is(err, errSourceCurrencyMixed) || !c.counted && (err != nil || got != "USD") {
			t.Errorf("a binding from %s to %s against [%s, %s): %q %v", c.from, c.to, spec.From.Format(time.DateOnly), spec.To.Format(time.DateOnly), got, err)
		}
	}
}
