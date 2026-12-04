package server

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
)

const fxBillingNeed = "billing,USD,KRW,cust-1,con-1,2026-11-17"

func fxSnapshotWorld(t *testing.T, change func(*Config), feed bool) fxWorld {
	t.Helper()
	w := fxApprovalSetup(t)
	if change != nil {
		w = fxWorld{world: w.restart(change)}
		w.a, w.b, w.c, w.m = w.as(AdminLogin), w.as(Admin2Login), w.as(Admin3Login), w.as(MemberLogin)
		if err := w.s.grantFX(SampleAdmin3, w.s.clock()); err != nil {
			t.Fatal(err)
		}
	}
	w.fxWrite(func(r *fx.Registry, ws string) error {
		version := fx.VersionInput{Version: 1, Effective: "2026-11-16", Author: "author", Method: fx.MethodDated, RateSource: "bank", Series: "deal",
			Construction: fx.ConstructionDirect, Rule: fx.RuleHold, Spread: "0", Fee: "0", QuoteScale: 2, QuoteMode: "half_even", Tolerance: "0.0001", Quantum: "1",
			AmountMode: "half_even", Order: fx.Order}
		_, err := r.RecordPolicyVersion(ws, "usd", fx.PolicyAttributes{Level: fx.LevelContract, Key: "con-1", Purpose: "billing", Source: "USD", Target: "KRW"}, version)
		if err == nil {
			_, err = r.RecordPolicyApproval(ws, "usd", 1, fx.Approvals{Approvers: []string{"boss"}, Reference: "ok"})
		}
		w.advance(48 * time.Hour)
		if err != nil || feed {
			if err == nil {
				_, err = r.RecordFetchOutcome(ws, fx.FetchOutcome{Key: fxKey, Attempt: 1, Outcome: fx.OutcomeFetched, Unit: 1, Value: "1350", Provider: "fxsim", Actor: "fx-fetch"})
			}
			return err
		}
		_, err = r.RecordObservation(ws, fx.ObservationInput{Key: fxKey, Revision: 1, Unit: 1, Value: "1350", Origin: fx.OriginManual, Evidence: "doc", Recorder: "clerk"})
		if err == nil {
			_, err = r.RecordObservationApproval(ws, fxKey, 1, "boss", "ok")
		}
		return err
	})
	w.a, w.b, w.c, w.m = w.as(AdminLogin), w.as(Admin2Login), w.as(Admin3Login), w.as(MemberLogin)
	w.stagePolicy(t, "fx_snapshot_approval_policy", "fxs-1", "1", "fx")
	w.fxAuthority(t, "fx_snapshot_approval_authority", "snap-top", SampleAdmin3, "KRW", "5000")
	return w
}

func (w fxWorld) onSnapshot(a actor, kind, snapshot string, more ...string) reply {
	w.t.Helper()
	fields := map[string]string{"snapshot": snapshot}
	for index := 0; index+1 < len(more); index += 2 {
		fields[more[index]] = more[index+1]
	}
	return w.runWith(a, w.revision(w.a), fxc(kind), fxTarget, fields)
}

func (w fxWorld) prepared(t *testing.T, id, needs string) string {
	t.Helper()
	fields := ok(t, "prepare", w.onSnapshot(w.a, fxSnapshotPrepare, id, "needs", needs))
	if fields["state"] != fx.SnapshotPrepared {
		t.Fatalf("prepare %v", fields)
	}
	return fields["digest"].(string)
}

func synthetic(c *Config) { c.Access.FXProvider = FXProviderSynthetic }

func TestFXSnapshotPrepareRequestApproveReleaseAndWithdraw(t *testing.T) {
	w := fxSnapshotWorld(t, synthetic, true)
	w.code(t, "malformed needs", w.onSnapshot(w.a, fxSnapshotPrepare, "s", "needs", "billing,USD,KRW"), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	saved := w.s.fx.recorder.reserve
	w.s.fx.recorder.reserve = w.s.fx.recorder.bound - w.s.fx.recorder.journal.Size() - fxPrepareHeader - fxPrepareChunk + 1
	w.code(t, "no room before the reserve", w.onSnapshot(w.a, fxSnapshotPrepare, "s", "needs", fxBillingNeed), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	w.s.fx.recorder.reserve = saved
	digest := w.prepared(t, "s", fxBillingNeed)
	snap, err := w.s.fx.registry.Snapshot(w.s.Workspace(), "s")
	if err != nil || snap.Held != 0 || snap.Preparer != SampleAdmin || len(snap.Entries) != 1 || snap.Entries[0].Need.ID != fxNeedID(strings.Split(fxBillingNeed, ",")) ||
		snap.Entries[0].Need.Offset != w.s.fx.registry.Offset() || !strings.HasPrefix(snap.Entries[0].Need.ID, "n-") || len(snap.Entries[0].Need.ID) != 26 {
		t.Fatalf("snapshot %+v %v", snap, err)
	}
	checked := ok(t, "check", w.onSnapshot(w.a, fxSnapshotCheck, "s"))
	if checked["checked_content_digest"] != snap.ContentDigest || checked["changed"] != "" {
		t.Fatalf("check %v", checked)
	}
	w.code(t, "a tampered digest", w.onSnapshot(w.b, fxSnapshotRequestApproval, "s", "digest", strings.Repeat("a", 64)), http.StatusConflict, string(commands.EvidenceStale))
	requested := ok(t, "request", w.onSnapshot(w.b, fxSnapshotRequestApproval, "s", "digest", digest))
	id := requested["request"].(string)
	recorded, err := w.s.approvals.RequestOf(w.s.Workspace(), id)
	if err != nil || requested["state"] != fxRequested || recorded.Subject.Stage != approvals.StageFXSnapshot || recorded.Subject.Target != fxSnapshotApprovalTarget(w.s.Workspace(), "s") ||
		!strings.HasPrefix(recorded.Subject.Target, "fxsn-") || recorded.Subject.Author != SampleAdmin || recorded.Subject.Digests["fx"] != snap.ContentDigest ||
		len(recorded.Subject.Digests) != 1 || recorded.Subject.Amount != "5000" || recorded.Subject.Currency != "KRW" {
		t.Fatalf("request %v %+v %v", requested, recorded, err)
	}
	release := func(a actor) reply { return w.onSnapshot(a, fxSnapshotRelease, "s", "digest", digest) }
	w.code(t, "a release before the approval", release(w.c), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	w.code(t, "the preparer approves", w.onSnapshot(w.a, fxSnapshotApprove, "s", "digest", digest), http.StatusForbidden, string(commands.SelfApprovalDenied))
	w.code(t, "the requester approves", w.onSnapshot(w.b, fxSnapshotApprove, "s", "digest", digest), http.StatusForbidden, string(commands.SelfApprovalDenied))
	if approved := ok(t, "approve", w.onSnapshot(w.c, fxSnapshotApprove, "s", "digest", digest)); approved["state"] != approvals.StateApproved {
		t.Fatalf("approve %v", approved)
	}
	w.code(t, "the preparer releases", release(w.a), http.StatusForbidden, string(commands.SelfApprovalDenied))
	w.code(t, "the requester releases", release(w.b), http.StatusForbidden, string(commands.SelfApprovalDenied))
	released := ok(t, "release", release(w.c))
	entry := w.last(t)
	if released["state"] != fx.SnapshotReleased || entry.Op.Kind != fx.OpSnapshotRelease || entry.Op.Reference != id || entry.Actor != SampleAdmin3 {
		t.Fatalf("release %v %+v", released, entry)
	}
	w.code(t, "a second release", release(w.c), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	withdrawn := ok(t, "withdraw", w.onSnapshot(w.c, fxSnapshotWithdraw, "s", "reason", "stopped"))
	if withdrawn["state"] != fx.SnapshotWithdrawn || w.last(t).Op.Kind != fx.OpSnapshotWithdrawal {
		t.Fatalf("withdraw %v", withdrawn)
	}
}

func TestAMixedFXSnapshotIsRefusedAtRequest(t *testing.T) {
	w := fxSnapshotWorld(t, synthetic, true)
	for id, needs := range map[string]string{
		"targets":  fxBillingNeed + ";billing,USD,JPY,cust-1,con-1,2026-11-17",
		"purposes": fxBillingNeed + ";display,USD,KRW,cust-1,con-1,2026-11-17",
	} {
		digest := w.prepared(t, id, needs)
		w.code(t, id, w.onSnapshot(w.b, fxSnapshotRequestApproval, id, "digest", digest), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
		if snap, _ := w.s.fx.registry.Snapshot(w.s.Workspace(), id); snap.Request != nil {
			t.Fatalf("%s recorded a request", id)
		}
	}
}

func (w fxWorld) approvedSnapshot(t *testing.T, id, needs string) string {
	t.Helper()
	digest := w.prepared(t, id, needs)
	ok(t, "request", w.onSnapshot(w.b, fxSnapshotRequestApproval, id, "digest", digest))
	ok(t, "approve", w.onSnapshot(w.c, fxSnapshotApprove, id, "digest", digest))
	return digest
}

func TestFXReleaseIsGatedUntilTheOwnerNamesTheDecisions(t *testing.T) {
	pending := fxSnapshotWorld(t, nil, false)
	if pending.s.cfg.Access.FXProvider != FXProviderOff || pending.s.cfg.Access.FXOwnerDecisions != FXOwnerDecisionsPending {
		t.Fatalf("defaults %q %q", pending.s.cfg.Access.FXProvider, pending.s.cfg.Access.FXOwnerDecisions)
	}
	digest := pending.approvedSnapshot(t, "s", fxBillingNeed)
	pending.code(t, "billing under off and pending", pending.onSnapshot(pending.c, fxSnapshotRelease, "s", "digest", digest), http.StatusNotImplemented,
		string(commands.UnsupportedCapability))
	accounting := pending.approvedSnapshot(t, "a", "accounting,USD,KRW,cust-1,con-1,2026-11-17")
	pending.code(t, "accounting under off and pending", pending.onSnapshot(pending.c, fxSnapshotRelease, "a", "digest", accounting), http.StatusNotImplemented,
		string(commands.UnsupportedCapability))
	display := pending.approvedSnapshot(t, "d", "display,USD,KRW,cust-1,con-1,2026-11-17")
	ok(t, "a display snapshot", pending.onSnapshot(pending.c, fxSnapshotRelease, "d", "digest", display))

	named := fxSnapshotWorld(t, func(c *Config) { c.Access.FXOwnerDecisions = FXOwnerDecisionsNamed }, false)
	digest = named.approvedSnapshot(t, "s", fxBillingNeed)
	if released := ok(t, "billing under off and named", named.onSnapshot(named.c, fxSnapshotRelease, "s", "digest", digest)); released["state"] != fx.SnapshotReleased {
		t.Fatalf("named %v", released)
	}

	trusted := fxSnapshotWorld(t, synthetic, true)
	digest = trusted.approvedSnapshot(t, "s", fxBillingNeed)
	ok(t, "billing under synthetic and pending", trusted.onSnapshot(trusted.c, fxSnapshotRelease, "s", "digest", digest))

	for _, change := range []func(*Config){
		func(c *Config) { c.Access.FXOwnerDecisions = "maybe" },
		func(c *Config) { c.Access.FXProvider, c.Seed = FXProviderSynthetic, SeedNone },
	} {
		if _, err := trusted.restartWith(change); !errors.Is(err, ErrConfig) {
			t.Errorf("a start outside the coupling: %v", err)
		}
	}
}

func TestARecordedFetchedRateIsUsableUnderSyntheticOnly(t *testing.T) {
	w := fxSnapshotWorld(t, func(c *Config) { c.Access.FXOwnerDecisions = FXOwnerDecisionsNamed }, true)
	digest := w.prepared(t, "s", fxBillingNeed)
	if snap, _ := w.s.fx.registry.Snapshot(w.s.Workspace(), "s"); !fxUsesUnapprovedFeed(snap) {
		t.Fatalf("the snapshot does not use the fetched revision 1 %+v", snap.Entries)
	}
	w.code(t, "a request under off", w.onSnapshot(w.b, fxSnapshotRequestApproval, "s", "digest", digest), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	g := fxWorld{world: w.restart(synthetic)}
	g.a, g.b, g.c = g.as(AdminLogin), g.as(Admin2Login), g.as(Admin3Login)
	if err := g.s.grantFX(SampleAdmin3, g.s.clock()); err != nil {
		t.Fatal(err)
	}
	g.stagePolicy(t, "fx_snapshot_approval_policy", "fxs-1", "1", "fx")
	g.fxAuthority(t, "fx_snapshot_approval_authority", "snap-top", SampleAdmin3, "KRW", "5000")
	ok(t, "a request under synthetic", g.onSnapshot(g.b, fxSnapshotRequestApproval, "s", "digest", digest))
	ok(t, "approve", g.onSnapshot(g.c, fxSnapshotApprove, "s", "digest", digest))
	g.s.cfg.Access.FXProvider = FXProviderOff
	g.code(t, "a release under off", g.onSnapshot(g.c, fxSnapshotRelease, "s", "digest", digest), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	g.s.cfg.Access.FXProvider = FXProviderSynthetic
	ok(t, "a release under synthetic", g.onSnapshot(g.c, fxSnapshotRelease, "s", "digest", digest))
}

func TestAPendingFXSnapshotRequestIsResetAfterARestart(t *testing.T) {
	w := fxSnapshotWorld(t, synthetic, true)
	digest := w.prepared(t, "s", fxBillingNeed)
	first := ok(t, "request", w.onSnapshot(w.b, fxSnapshotRequestApproval, "s", "digest", digest))
	g := fxWorld{world: w.restart(nil)}
	g.a, g.b, g.c = g.as(AdminLogin), g.as(Admin2Login), g.as(Admin3Login)
	if err := g.s.grantFX(SampleAdmin3, g.s.clock()); err != nil {
		t.Fatal(err)
	}
	g.stagePolicy(t, "fx_snapshot_approval_policy", "fxs-1", "1", "fx")
	g.fxAuthority(t, "fx_snapshot_approval_authority", "snap-top", SampleAdmin3, "KRW", "5000")
	again := ok(t, "request after the restart", g.onSnapshot(g.b, fxSnapshotRequestApproval, "s", "digest", digest))
	entries := g.entries(t)
	reset := entries[len(entries)-2]
	if again["request"] == first["request"] || reset.Op.Kind != fx.OpApprovalReset || reset.Op.Number != 0 || reset.Op.ID != "s" || reset.Op.Reference != first["request"] {
		t.Fatalf("reset %v %+v", again, reset)
	}
	ok(t, "approve", g.onSnapshot(g.c, fxSnapshotApprove, "s", "digest", digest))
	g.s.fault = func(at string) bool { return at == "fx-append" }
	g.code(t, "a failing release", g.onSnapshot(g.c, fxSnapshotRelease, "s", "digest", digest), http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
	g.s.fault = nil
	execution, err := g.s.approvals.ExecutionOf(g.s.Workspace(), fxExecutionPrefix+again["request"].(string)[len(fxRequestPrefix):])
	if err != nil || execution.Outcome.Result != approvals.ResultFailed || !g.s.fx.registry.Failed() {
		t.Fatalf("execution %+v %v", execution, err)
	}
}

func TestWithdrawingAnFXSnapshotWithdrawsItsRequest(t *testing.T) {
	w := fxSnapshotWorld(t, synthetic, true)
	for id, approve := range map[string]bool{"pending": false, "approved": true} {
		digest := w.prepared(t, id, fxBillingNeed)
		requested := ok(t, "request", w.onSnapshot(w.b, fxSnapshotRequestApproval, id, "digest", digest))
		if approve {
			ok(t, "approve", w.onSnapshot(w.c, fxSnapshotApprove, id, "digest", digest))
		}
		ok(t, "withdraw", w.onSnapshot(w.c, fxSnapshotWithdraw, id, "reason", "mistake"))
		read, err := w.s.approvals.RequestOf(w.s.Workspace(), requested["request"].(string))
		if err != nil || read.State != approvals.StateWithdrawn || read.EndedBy != SampleAdmin2 {
			t.Fatalf("%s request after the withdrawal %+v %v", id, read, err)
		}
		w.code(t, id+" release", w.onSnapshot(w.c, fxSnapshotRelease, id, "digest", digest), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	}
}

func TestALiveFXSnapshotRequestIsWithdrawnOnlyByItsRequesterBeforeANewOne(t *testing.T) {
	w := fxSnapshotWorld(t, synthetic, true)
	digest := w.prepared(t, "s", fxBillingNeed)
	first := ok(t, "request", w.onSnapshot(w.b, fxSnapshotRequestApproval, "s", "digest", digest))
	before := len(w.entries(t))
	w.code(t, "another holder displaces a pending request", w.onSnapshot(w.a, fxSnapshotRequestApproval, "s", "digest", digest), http.StatusUnprocessableEntity,
		string(commands.InvalidStage))
	ok(t, "approve", w.onSnapshot(w.c, fxSnapshotApprove, "s", "digest", digest))
	w.code(t, "another holder displaces an approved request", w.onSnapshot(w.a, fxSnapshotRequestApproval, "s", "digest", digest), http.StatusUnprocessableEntity,
		string(commands.InvalidStage))
	if len(w.entries(t)) != before {
		t.Fatal("a refused displacement journaled")
	}
	w.fxAuthority(t, "fx_snapshot_approval_authority", "snap-higher", SampleAdmin3, "KRW", "9000")
	second := ok(t, "a re-request by the requester", w.onSnapshot(w.b, fxSnapshotRequestApproval, "s", "digest", digest))
	old, err := w.s.approvals.RequestOf(w.s.Workspace(), first["request"].(string))
	entries := w.entries(t)
	if err != nil || old.State != approvals.StateWithdrawn || old.EndedBy != SampleAdmin2 || second["request"] == first["request"] || second["amount"] != "9000" ||
		entries[len(entries)-2].Op.Kind != fx.OpApprovalReset {
		t.Fatalf("the old request %+v %v %v", old, err, second)
	}
	ok(t, "reject", w.onSnapshot(w.c, fxSnapshotReject, "s", "digest", digest, "reason", "other"))
	if third := ok(t, "a request by another holder after the end", w.onSnapshot(w.a, fxSnapshotRequestApproval, "s", "digest", digest)); third["request_state"] != approvals.StatePending {
		t.Fatalf("third %v", third)
	}
}

func TestRepeatedFXNeedsAreRefused(t *testing.T) {
	w := fxSnapshotWorld(t, synthetic, true)
	w.code(t, "a repeated need", w.onSnapshot(w.a, fxSnapshotPrepare, "s", "needs", fxBillingNeed+";"+fxBillingNeed), http.StatusUnprocessableEntity,
		string(commands.InvalidRequest))
	if _, err := w.s.fx.registry.Snapshot(w.s.Workspace(), "s"); err == nil {
		t.Fatal("a snapshot with repeated needs was prepared")
	}
}
