package server

import (
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/inputreview"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
)

const fxV10Need = "billing,USD,KRW,sample-le-north,sample-contract-01,2026-12-31"

var fxV10Key = fx.Key{Source: "bank", Series: "deal", Base: "USD", Quote: "KRW", Date: "2026-12-31"}

type fxV10 struct {
	billingWorld
	fw     fxWorld
	policy string
	digest string
	dec    billingInput
}

func fxV10Scope() pricingpolicy.Scope {
	scope := policyHTTPSpec().Scope
	scope.BillingProfile = fxKRWProfile
	return scope
}

func fxV10Profile(t *testing.T, f world) {
	t.Helper()
	if _, _, err := f.s.orgs.BillingProfile(SampleWorkspace, fxKRWProfile); err != nil {
		profile, _, err := f.s.orgs.BillingProfile(SampleWorkspace, "sample-profile-north")
		f.must(err)
		profile.ID, profile.Currency = fxKRWProfile, "KRW"
		if _, err := f.s.orgs.PutBillingProfile(profile, 0); err != nil {
			t.Fatal(err)
		}
	}
	f.s.domain.Lock()
	f.s.contracts.get(SampleWorkspace, "sample-contract-01").profile = fxKRWProfile
	f.s.domain.Unlock()
}

func fxV10Mapping(t *testing.T, w billingWorld) chargeBindingRequest {
	t.Helper()
	mapping := billingMapping(t, w.world, "sample-contract-01")
	mapping.BillingProfile = fxKRWProfile
	return mapping
}

func fxV10Spec() pricingpolicy.Spec {
	spec := billingSpec()
	spec.Scope.BillingProfile = fxKRWProfile
	return spec
}

func (w billingWorld) runIn(t *testing.T, id, account, currency string, costs ...string) billingInput {
	t.Helper()
	return w.runAt(t, id, account, currency, "2026-12", costs...)
}

func (w billingWorld) runAt(t *testing.T, id, account, currency, label string, costs ...string) billingInput {
	t.Helper()
	return w.runDoc(t, id, id, 1, account, currency, label, costs...)
}

func (w billingWorld) runDoc(t *testing.T, id, doc string, revision int, account, currency, label string, costs ...string) billingInput {
	t.Helper()
	p := w.s.chargeProducer
	contract, err := w.s.orgs.ContractRevision(SampleWorkspace, "sample-contract-01", 2)
	w.must(err)
	key := normalize.MappingKey{Provider: contract.ProviderRef, SourceVersion: syntheticSources, Target: p.target.ID}
	if len(costs) == 0 {
		costs = []string{"10", "5"}
	}
	start := pricingDay(label + "-01")
	end := start.AddDate(0, 1, 0)
	sum := 0
	var normal []normalize.Row
	for i, cost := range costs {
		value, err := strconv.Atoi(cost)
		w.must(err)
		sum += value
		normal = append(normal, normalize.Row{Key: normalize.RowKey{Kind: normalize.EventKeys, Key: doc + "-" + strconv.Itoa(i)}, Cells: map[string]normalize.Cell{
			"billed": {Text: cost}, "currency": {Text: currency}, "start": {Text: start.Format(time.RFC3339)}, "end": {Text: end.Format(time.RFC3339)}, "class": {Text: "compute"}, "service": {Text: "vm-" + strconv.Itoa(i)},
		}})
	}
	total := strconv.Itoa(sum)
	scope := inputreview.Scope{Workspace: SampleWorkspace, Provider: key.Provider, Account: account, Period: label}
	body, err := json.Marshal(candidateDocument{Mode: "synthetic", Scope: scope, ID: doc + "-provider-document", Revision: revision, Currency: currency, Field: "billed", Basis: normalize.Billed, Total: total})
	w.must(err)
	var review inputreview.Record
	func() {
		w.s.domain.Lock()
		defer w.s.domain.Unlock()
		_, err = p.assembleSourceLocked(sourcePacket{Mode: "synthetic", CostField: "billed", CurrencyField: "currency", Run: normalize.RunSpec{WorkspaceID: SampleWorkspace, ID: id, Mapping: key, Revision: 1,
			Input: normalize.Input{Scope: account, Period: label}, Window: &normalize.Window{From: start, To: end}, Expected: map[string]map[string]string{"billed": {currency: total}}},
			Artifacts: []sourceArtifact{{ID: id + "-source", Document: doc + "-document", Revision: uint64(revision), Kind: intake.EventKeys, Sums: map[string]string{currency: total}, Rows: normal}}})
		if err != nil {
			t.Fatalf("run %s: %v", id, err)
		}
		review, err = w.s.inputReviews.prepareLocked(SampleWorkspace, id, id+"-review", body, nil)
		w.must(err)
	}()
	publication, _ := w.s.inputReviews.registry.Current(scope)
	w.ok(t, id+" input", w.runWith(w.maker, w.s.Revision(), "input.confirm_publish", review.ID, map[string]string{"digest": review.Evidence.Digest, "scope_revision": strconv.FormatUint(publication.Revision, 10)}), inputreview.Eligible, "")
	publication, err = w.s.inputReviews.registry.Current(scope)
	w.must(err)
	return billingInput{review: review.ID, digest: review.Evidence.Digest, revision: strconv.FormatUint(publication.Revision, 10)}
}

func fxV10Regrant(t *testing.T, f world, issued time.Time) {
	t.Helper()
	now := f.s.clock()
	for _, view := range f.s.admin.Grants() {
		grant := view.Grant
		if view.Closed || grant.Validity.NotAfter.After(now) || grant.Validity.NotAfter.Sub(grant.Validity.NotBefore) != installationGrants || grant.Validity.NotBefore.Before(issued) {
			continue
		}
		grant.ID += "-later"
		grant.Validity = gate.Validity{NotBefore: now, NotAfter: now.Add(installationGrants)}
		if err := f.s.admin.AddGrant(grant); err != nil {
			t.Fatal(grant.ID, err)
		}
	}
	for _, user := range []string{SampleAdmin, SampleAdmin2, SampleAdmin3} {
		f.s.dir.grant(user, now.Add(installationGrants))
	}
}

func fxV10Pricing(t *testing.T, f world, capability, recipient string) {
	t.Helper()
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	fields := pricingTimes(f)
	fields["capability"] = capability
	id := "policy-console-later-" + capability
	p := f.run(root, "pricing_authority.propose_console", id, fields)
	f.ok(t, "console proposal", p, pricingauthority.Pending, "")
	c := pricingApproveHTTP(f, second, id, p)
	f.ok(t, "console approval", c, pricingauthority.Applied, "")
	fields["recipient"], fields["ceiling"] = recipient, field(c, "grant")
	id = "policy-human-later-" + capability
	p = f.run(root, "pricing_authority.propose_human", id, fields)
	f.ok(t, "human proposal", p, pricingauthority.Pending, "")
	f.ok(t, "human approval", pricingApproveHTTP(f, second, id, p), pricingauthority.Applied, "")
}

func fxV10World(t *testing.T, rate string, costs ...string) fxV10 {
	t.Helper()
	old := start
	start = time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	t.Cleanup(func() { start = old })
	w := newBillingWorld(t)
	issued := w.s.clock().Add(-time.Hour)
	fxV10Profile(t, w.world)
	approvedBinding(t, w.world, w.maker, w.checker, "bm", fxV10Mapping(t, w), nil)
	dec := w.runIn(t, "run-dec", "acct-a", "USD", costs...)
	w.ok(t, "linked", linkRecord(w.world, w.maker, "bm", "run-dec", "2026-12-01"), "linked", "")
	digest := w.policy(t, "bp", fxV10Spec(), nil)
	w.fxWrite(func(r *fx.Registry, ws string) error {
		version := fx.VersionInput{Version: 1, Effective: "2026-12-01", Author: "author", Method: fx.MethodDated, RateSource: "bank", Series: "deal",
			Construction: fx.ConstructionDirect, Rule: fx.RuleHold, Spread: "0", Fee: "0", QuoteScale: 2, QuoteMode: "half_even", Tolerance: "0.0001", Quantum: "1",
			AmountMode: "half_even", Order: fx.Order}
		_, err := r.RecordPolicyVersion(ws, "usd", fx.PolicyAttributes{Level: fx.LevelContract, Key: "sample-contract-01", Purpose: "billing", Source: "USD", Target: "KRW"}, version)
		if err == nil {
			_, err = r.RecordPolicyApproval(ws, "usd", 1, fx.Approvals{Approvers: []string{"boss"}, Reference: "ok"})
		}
		w.advance(31 * 24 * time.Hour)
		if err == nil && rate != "" {
			_, err = r.RecordObservation(ws, fx.ObservationInput{Key: fxV10Key, Revision: 1, Unit: 1, Value: rate, Origin: fx.OriginManual, Evidence: "doc", Recorder: "clerk"})
		}
		if err == nil && rate != "" {
			_, err = r.RecordObservationApproval(ws, fxV10Key, 1, "boss", "ok")
		}
		return err
	})
	fxV10Regrant(t, w.world, issued)
	if err := w.s.grantFX(SampleAdmin3, w.s.clock()); err != nil {
		t.Fatal(err)
	}
	fxV10Pricing(t, w.world, "use", SampleMember)
	fw := fxWorld{world: w.world, a: w.as(AdminLogin), b: w.as(Admin2Login), c: w.as(Admin3Login), m: w.as(MemberLogin)}
	w.maker, w.checker = fw.m, fw.c
	fw.stagePolicy(t, "fx_snapshot_approval_policy", "fxs-1", "1", "fx")
	fw.fxAuthority(t, "fx_snapshot_approval_authority", "snap-top", SampleAdmin3, "KRW", "5000")
	w.s.cfg.Access.FXOwnerDecisions = FXOwnerDecisionsNamed
	return fxV10{billingWorld: w, fw: fw, policy: "bp", digest: digest, dec: dec}
}

func (v fxV10) release(t *testing.T, id string) {
	t.Helper()
	digest := v.fw.prepared(t, id, fxV10Need)
	ok(t, "request", v.fw.onSnapshot(v.fw.b, fxSnapshotRequestApproval, id, "digest", digest))
	ok(t, "approve", v.fw.onSnapshot(v.fw.c, fxSnapshotApprove, id, "digest", digest))
	ok(t, "release", v.fw.onSnapshot(v.fw.c, fxSnapshotRelease, id, "digest", digest))
}

func (v fxV10) take(id string) reply {
	return v.capture(id, "bm", v.policy, v.digest, v.dec)
}

func (v fxV10) chargeSetup(t *testing.T) {
	t.Helper()
	subjectPolicy(t, v.world, "subject-policy", "2", "attribution,input,mapping,result,rule")
	approvalAdminister(t, v.s, approvals.Proposal{ID: "charge-governor", Kind: approvals.ProposeAddAdmin, Admin: SampleAdmin3})
	ceiling := provisionRequestCeiling(t, v.world)
	chargeRequestGrant(t, v.world, SampleAdmin3, "requester", field(ceiling, "grant"))
	chargeDecisionGrant(t, v.world, SampleAdmin, "decider")
	limit := financialAuthorityFields(v.world)
	limit["recipient"], limit["currency"], limit["limit"] = SampleAdmin, "KRW", "50000"
	p := v.world.run(v.as(Admin2Login), "financial_authority.propose", "krw-limit", limit)
	v.ok(t, "limit proposal", p, approvals.StatePending, "")
	v.ok(t, "limit confirm", v.world.run(v.as(Admin3Login), "financial_authority.confirm", "krw-limit", map[string]string{"digest": field(p, "digest")}), approvals.StateConfirmed, "")
}

func (v fxV10) request(id, candidate, digest string) reply {
	return v.runWith(v.as(Admin3Login), v.s.Revision(), "financial_charge.request", id, map[string]string{"candidate": candidate, "digest": digest})
}

func TestAConvertingV10CaptureRecordsTheReleasedSnapshot(t *testing.T) {
	v := fxV10World(t, "1350")
	if got := v.take("c-early"); got.status != 409 || got.body["code"] != "evidence_stale" {
		t.Fatalf("no released snapshot: %s", got.raw)
	}
	v.release(t, "snap-dec")
	got := v.take("c-dec")
	v.ok(t, "captured", got, "captured", "")
	snap, err := v.s.fx.registry.Snapshot(SampleWorkspace, "snap-dec")
	v.must(err)
	if field(got, "schema") != chargeBillingSchema || field(got, "fx_snapshot") != "snap-dec" || field(got, "fx_snapshot_digest") != snap.Digest || field(got, "converted_total") != "20250" || field(got, "converted_currency") != "KRW" {
		t.Fatalf("the receipt %s", got.raw)
	}
	candidate := v.candidate(t, "c-dec")
	env := candidate.Envelope
	if env.Schema != chargeBillingSchema || env.Input.FX == nil || *env.Input.FX != (fxBinding{Snapshot: "snap-dec", Digest: snap.Digest, ContentDigest: snap.ContentDigest}) || env.Input.Binding == nil ||
		env.Result.Currency != "USD" || env.Result.Total != "15" || env.FXResult == nil || env.FXResult.Currency != "KRW" || env.FXResult.Total != "20250" || env.FXResult.Charges.Use != fx.UseBilling {
		t.Fatalf("the converted v10 candidate %+v %+v %+v", env.Input.FX, env.Result.Total, env.FXResult)
	}
	sum := 0
	for _, line := range env.FXResult.Charges.Lines {
		value, err := strconv.Atoi(line.Total)
		v.must(err)
		sum += value
	}
	if strconv.Itoa(sum) != env.FXResult.Total {
		t.Fatalf("the converted total %s is not the sum of line totals %d", env.FXResult.Total, sum)
	}
	store := &v.s.chargeProducer.candidates
	store.mu.Lock()
	use := store.records[[2]string{SampleWorkspace, "c-dec"}].use
	store.mu.Unlock()
	if use.snapshot != "snap-dec" || use.corrects != "" {
		t.Fatalf("the live index %+v", use)
	}
}
