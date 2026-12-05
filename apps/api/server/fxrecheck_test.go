package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
)

func fxRateRevision(w fxWorld, revision int, value string) {
	w.fxWrite(func(r *fx.Registry, ws string) error {
		_, err := r.RecordObservation(ws, fx.ObservationInput{Key: fxCaptureKey, Revision: revision, Unit: 1, Value: value, Origin: fx.OriginManual, Evidence: "doc", Recorder: "clerk"})
		if err == nil {
			_, err = r.RecordObservationApproval(ws, fxCaptureKey, revision, "boss", "ok")
		}
		return err
	})
}

func fxSnapshotState(t *testing.T, f world, id string) fx.Snapshot {
	t.Helper()
	snap, err := f.s.fx.registry.Snapshot(SampleWorkspace, id)
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func fxChargeEvidence(f world, request string) error {
	f.s.domain.Lock()
	defer f.s.domain.Unlock()
	_, b, err := f.s.financialChargeRecord(SampleWorkspace, request)
	if err != nil {
		return err
	}
	_, err = f.s.checkFinancialChargeEvidence(SampleWorkspace, request, b)
	return err
}

func fxBound(t *testing.T, w fxWorld, id string) []fxBoundCandidate {
	t.Helper()
	got := w.fxGet(w.a, "snapshots/"+id)
	if got.status != http.StatusOK {
		t.Fatal(got.raw)
	}
	var view fxSnapshotView
	if err := json.Unmarshal([]byte(got.raw), &view); err != nil {
		t.Fatal(err)
	}
	return view.Candidates
}

func fxStaleCode(err error) bool {
	var failure *commands.Failure
	return errors.As(err, &failure) && failure.Code == commands.EvidenceStale
}

func fxChargeWorld(t *testing.T) (fxWorld, map[string]string, string) {
	t.Helper()
	return fxChargeWorldAt(t, 13, 0)
}

func fxChargeWorldAt(t *testing.T, days, offset int) (fxWorld, map[string]string, string) {
	t.Helper()
	w, fields := fxCommandWorldAt(t, days, offset)
	w.releasedSnapshot(t, "krw-snap")
	got := policyMutate(w.world, w.m, "capture", "krw-candidate", fields)
	w.ok(t, "capture", got, "captured", "")
	subjectPolicy(t, w.world, "subject-policy", "2", "attribution,input,mapping,result,rule")
	approvalAdminister(t, w.s, approvals.Proposal{ID: "charge-governor", Kind: approvals.ProposeAddAdmin, Admin: SampleAdmin3})
	ceiling := provisionRequestCeiling(t, w.world)
	chargeRequestGrant(t, w.world, SampleAdmin3, "requester", field(ceiling, "grant"))
	chargeDecisionGrant(t, w.world, SampleAdmin, "decider")
	limit := financialAuthorityFields(w.world)
	limit["recipient"], limit["currency"], limit["limit"] = SampleAdmin, "KRW", "50000"
	p := w.run(w.as(Admin2Login), "financial_authority.propose", "krw-limit", limit)
	w.ok(t, "limit proposal", p, approvals.StatePending, "")
	w.ok(t, "limit confirm", w.run(w.as(Admin3Login), "financial_authority.confirm", "krw-limit", map[string]string{"digest": field(p, "digest")}), approvals.StateConfirmed, "")
	return w, fields, field(got, "digest")
}

func fxChargeRequest(w fxWorld, id, candidate, digest string) reply {
	return w.runWith(w.as(Admin3Login), w.s.Revision(), "financial_charge.request", id, map[string]string{"candidate": candidate, "digest": digest})
}

func TestARateChangeRefusesExecutionUntilRecaptureAndASeparateReapproval(t *testing.T) {
	w, fields, digest := fxChargeWorld(t)
	approved := fxChargeRequest(w, "charge-krw-approved", "krw-candidate", digest)
	w.ok(t, "second request", approved, approvals.StatePending, "")
	old, err := readSubject(w.world, "charge-krw-approved", "krw-candidate", digest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.s.approvals.Decide(SampleWorkspace, "charge-krw-approved", approvals.Decision{Verdict: approvals.VerdictApprove}, approvals.Actor{ID: SampleAdmin, Kind: approvals.KindHuman}); err != nil {
		t.Fatal(err)
	}
	if err := fxChargeEvidence(w.world, "charge-krw-approved"); err != nil {
		t.Fatal("current evidence refused", err)
	}
	if got := fxBound(t, w, "krw-snap"); len(got) != 1 || got[0].ID != "krw-candidate" || got[0].State != fxCandidateCurrent {
		t.Fatalf("bound %+v", got)
	}
	fxRateRevision(w, 2, "1400")
	if snap := fxSnapshotState(t, w.world, "krw-snap"); snap.State != fx.SnapshotRecheckPending {
		t.Fatalf("a corrected rate left the snapshot %s", snap.State)
	}
	if err := fxChargeEvidence(w.world, "charge-krw-approved"); !fxStaleCode(err) {
		t.Fatal("execution between the trigger and the recheck", err)
	}
	if v, err := w.s.approvals.RequestOf(SampleWorkspace, "charge-krw-approved"); err != nil || v.State != approvals.StateApproved {
		t.Fatal("the refused execution consumed the approval", v.State, err)
	}
	if _, err := readSubject(w.world, "charge-krw-new", "krw-candidate", digest); !fxStaleCode(err) {
		t.Fatal("a stale candidate gave a subject", err)
	}
	if got := fxBound(t, w, "krw-snap"); len(got) != 1 || got[0].State != fxWouldDiffer {
		t.Fatalf("an approved charge on a changed snapshot reads %+v", got)
	}

	w.s.domain.Lock()
	w.s.scheduleFXRecheck()
	job := w.s.fx.rechecks.open[SampleWorkspace]
	w.s.domain.Unlock()
	if v, err := w.s.jobs.Job(SampleWorkspace, job); err != nil || v.Type != fxRecheckKind || len(w.s.fx.rechecks.tasks) != 1 {
		t.Fatalf("no recheck job: %q %+v %v", job, v, err)
	}
	if got := w.s.drainFXRecheck(); got["krw-snap"] != fxRecheckStale {
		t.Fatalf("recheck %v", got)
	}
	if snap := fxSnapshotState(t, w.world, "krw-snap"); snap.State != fx.SnapshotStale || len(snap.Changed) != 1 {
		t.Fatalf("recheck left %+v", snap)
	}
	if v, err := w.s.jobs.Job(SampleWorkspace, job); err != nil || !v.State.Terminal() {
		t.Fatalf("recheck job %+v %v", v, err)
	}
	if got := w.s.drainFXRecheck(); len(got) != 0 {
		t.Fatalf("a second round rechecked %v", got)
	}
	if err := fxChargeEvidence(w.world, "charge-krw-approved"); !fxStaleCode(err) {
		t.Fatal("execution on a stale snapshot", err)
	}
	w.releasedSnapshot(t, "krw-snap-2")
	got := policyMutate(w.world, w.as(MemberLogin), "capture", "krw-candidate-2", fields)
	w.ok(t, "recapture", got, "captured", "")
	fresh := field(got, "digest")
	if fresh == digest {
		t.Fatal("recapture kept the old digest")
	}
	subject, err := readSubject(w.world, "charge-krw-2", "krw-candidate-2", fresh)
	if err != nil || subject.Amount != "21000" || subject.Currency != "KRW" {
		t.Fatalf("recaptured subject %+v %v", subject, err)
	}
	execution := approvals.Execution{ID: "charge-krw-approved", Request: "charge-krw-approved", Stage: subject.Stage, Target: old.Target, Digests: subject.Digests, Amount: subject.Amount, Currency: subject.Currency}
	var refusal approvals.Refusal
	if err := w.s.approvals.CheckCurrent(SampleWorkspace, execution, approvals.Actor{ID: SampleAdmin3, Kind: approvals.KindHuman}); !errors.As(err, &refusal) || refusal.Reason != approvals.ReasonSubjectChanged {
		t.Fatal("the old approval covers the recaptured candidate", err)
	}
	w.code(t, "old request rebound", fxChargeRequest(w, "charge-krw-approved", "krw-candidate-2", fresh), http.StatusConflict, string(commands.EvidenceStale))
	renewed := fxChargeRequest(w, "charge-krw-2", "krw-candidate-2", fresh)
	w.ok(t, "re-approval request", renewed, approvals.StatePending, "")
	w.code(t, "requester cannot decide", w.run(w.as(Admin3Login), "financial_charge.approve", "charge-krw-2", map[string]string{"digest": field(renewed, "digest")}), http.StatusForbidden, string(commands.PermissionDenied))
	if bound := fxBound(t, w, "krw-snap-2"); len(bound) != 1 || bound[0].ID != "krw-candidate-2" || bound[0].State != fxCandidateCurrent {
		t.Fatalf("bound %+v", bound)
	}
	if v, err := w.s.approvals.RequestOf(SampleWorkspace, "charge-krw-approved"); err != nil || v.State != approvals.StateSuperseded {
		t.Fatal("the re-approval request left the old approval", v.State, err)
	}
	if got := fxBound(t, w, "krw-snap"); len(got) != 1 || got[0].State != fxAwaitReapproval {
		t.Fatalf("the old candidate reads %+v", got)
	}
	recaptured, err := w.s.chargeProducer.candidates.read(SampleWorkspace, "krw-candidate-2")
	if err != nil {
		t.Fatal(err)
	}
	in := recaptured.Envelope.Input
	fxRateRevision(w, 3, "1450")
	if snap := fxSnapshotState(t, w.world, "krw-snap-2"); snap.State != fx.SnapshotRecheckPending {
		t.Fatalf("a corrected rate left the new snapshot %s", snap.State)
	}

	again, err := w.restartWith(nil)
	if err != nil {
		t.Fatal(err)
	}
	if snap := fxSnapshotState(t, again, "krw-snap-2"); snap.State != fx.SnapshotRecheckPending {
		t.Fatalf("restart lost the recheck mark: %s", snap.State)
	}
	if snap := fxSnapshotState(t, again, "krw-snap"); snap.State != fx.SnapshotStale {
		t.Fatalf("the stale mark was not journaled: %s", snap.State)
	}
	again.s.domain.Lock()
	refused := again.s.fxCandidateUsable(in)
	again.s.domain.Unlock()
	if !fxStaleCode(refused) {
		t.Fatal("execution after a restart before the recheck", refused)
	}
	if got := again.s.drainFXRecheck(); got["krw-snap-2"] != fxRecheckStale || len(got) != 1 {
		t.Fatalf("the recheck job was not recreated after the restart: %v", got)
	}
	again.s.domain.Lock()
	refused = again.s.fxCandidateUsable(in)
	again.s.domain.Unlock()
	if !fxStaleCode(refused) {
		t.Fatal("execution on a snapshot staled after the restart", refused)
	}
}

func TestAPendingDecisionIsRefusedBeforeTheRecheckAndAnOutdatedMarkIsSkipped(t *testing.T) {
	w, _, digest := fxChargeWorld(t)
	p := fxChargeRequest(w, "charge-krw", "krw-candidate", digest)
	w.ok(t, "request", p, approvals.StatePending, "")
	fxRateRevision(w, 2, "1400")
	w.code(t, "pending decision", w.run(w.as(AdminLogin), "financial_charge.approve", "charge-krw", map[string]string{"digest": field(p, "digest")}), http.StatusConflict, string(commands.EvidenceStale))
	if v, err := w.s.approvals.RequestOf(SampleWorkspace, "charge-krw"); err != nil || v.State != approvals.StatePending || len(v.Decisions) != 0 {
		t.Fatal("the refused decision changed the request", v.State, err)
	}
	snap := fxSnapshotState(t, w.world, "krw-snap")
	w.s.domain.Lock()
	outcome, err := w.s.recheckFXSnapshot(SampleWorkspace, fx.Pending{Snapshot: "krw-snap", Mark: snap.Mark + 1})
	w.s.domain.Unlock()
	if err != nil || outcome != fxRecheckSkipped || fxSnapshotState(t, w.world, "krw-snap").State != fx.SnapshotRecheckPending {
		t.Fatalf("an outdated task %q %v", outcome, err)
	}
	w.s.runFXFetch()
	deadline := time.Now().Add(10 * time.Second)
	for fxSnapshotState(t, w.world, "krw-snap").State != fx.SnapshotStale {
		if time.Now().After(deadline) {
			t.Fatal("the recheck worker did not run")
		}
		time.Sleep(10 * time.Millisecond)
	}
	w.s.domain.Lock()
	left := len(w.s.fx.rechecks.tasks)
	w.s.domain.Unlock()
	if left != 0 {
		t.Fatalf("%d recheck tasks kept", left)
	}
	w.s.domain.Lock()
	outcome, err = w.s.recheckFXSnapshot(SampleWorkspace, fx.Pending{Snapshot: "krw-snap", Mark: snap.Mark})
	w.s.domain.Unlock()
	if err != nil || outcome != fxRecheckSkipped {
		t.Fatalf("a repeated task %q %v", outcome, err)
	}
	w.code(t, "stale decision", w.run(w.as(AdminLogin), "financial_charge.approve", "charge-krw", map[string]string{"digest": field(p, "digest")}), http.StatusConflict, string(commands.EvidenceStale))
}

func fxRewrite(t *testing.T, f world, change func(body string) string) (world, error) {
	t.Helper()
	path := fxPath(f)
	dir := filepath.Dir(path)
	j, entries, err := appendjournal.Open(appendjournal.Options{Dir: dir, Name: fxJournalName, MaxBytes: 1 << 30})
	if err != nil {
		t.Fatal(err)
	}
	j.Close()
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	j, _, err = appendjournal.Open(appendjournal.Options{Dir: dir, Name: fxJournalName, MaxBytes: 1 << 30})
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		body := string(entry.Body)
		if entry.Kind == recordFXCommand {
			body = change(body)
		}
		if err := j.AppendPlain(entry.Kind, json.RawMessage(body)); err != nil {
			t.Fatal(err)
		}
	}
	j.Close()
	return f.restartWith(nil)
}

func TestAReleaseRecordWithoutItsBasisFailsClosedOnRestart(t *testing.T) {
	w, _, _ := fxChargeWorld(t)
	w.s.Close()
	basis := regexp.MustCompile(`,"basis":\{[^}]*\}`)
	same, err := fxRewrite(t, w.world, func(body string) string { return body })
	if err != nil {
		t.Fatal("an unchanged rewrite", err)
	}
	same.s.Close()
	removed := 0
	if _, err := fxRewrite(t, same, func(body string) string {
		if strings.Contains(body, `"kind":"`+string(fx.OpSnapshotRelease)+`"`) && basis.MatchString(body) {
			removed++
			return basis.ReplaceAllString(body, "")
		}
		return body
	}); removed != 1 || !errors.Is(err, ErrConfig) {
		t.Fatalf("a release without a basis was replayed: %d %v", removed, err)
	}
}

func TestTheRecheckJobKindRunsOneSystemTaskAtATime(t *testing.T) {
	kind := AccessSettings{}.jobLimits().Kinds[fxRecheckKind]
	if kind.PerType != 1 || kind.PerWorkspace != 1 || kind.Batch != 1 || !kind.Repeatable || kind.Cancellable || len(kind.Workers) != 1 || kind.Workers[0] != fxRecheckWorker {
		t.Fatalf("recheck kind %+v", kind)
	}
}

func TestAnUnchangedRecheckClearsTheMarkAndTheDecisionReachesTheSeal(t *testing.T) {
	w, _, digest := fxChargeWorldAt(t, 12, -720)
	p := fxChargeRequest(w, "charge-krw", "krw-candidate", digest)
	w.ok(t, "request", p, approvals.StatePending, "")
	before := fxSnapshotState(t, w.world, "krw-snap")
	w.fxWrite(func(r *fx.Registry, ws string) error {
		_, err := r.RecordPolicyVersion(ws, "customer-ended", fx.PolicyAttributes{Level: fx.LevelCustomer, Key: "sample-le-north", Purpose: "billing", Source: "USD", Target: "KRW"}, fx.VersionInput{Version: 1, Effective: "2026-10-31", Author: "author", Method: fx.MethodEnded})
		if err == nil {
			_, err = r.RecordPolicyApproval(ws, "customer-ended", 1, fx.Approvals{Approvers: []string{"boss"}, Reference: "ok"})
		}
		return err
	})
	if snap := fxSnapshotState(t, w.world, "krw-snap"); snap.State != fx.SnapshotRecheckPending || snap.Mark <= before.Mark {
		t.Fatalf("an ended customer version left the snapshot %s, mark %d", snap.State, snap.Mark)
	}
	if err := fxChargeEvidence(w.world, "charge-krw"); !fxStaleCode(err) {
		t.Fatal("execution while the mark is pending", err)
	}
	w.code(t, "decision while the mark is pending", w.run(w.as(AdminLogin), "financial_charge.approve", "charge-krw", map[string]string{"digest": field(p, "digest")}), http.StatusConflict, string(commands.EvidenceStale))
	if got := fxBound(t, w, "krw-snap"); len(got) != 1 || got[0].State != fxAwaitReapproval {
		t.Fatalf("bound while pending %+v", got)
	}
	if got := w.s.drainFXRecheck(); len(got) != 1 || got["krw-snap"] != fxRecheckCleared {
		t.Fatalf("recheck %v", got)
	}
	after := fxSnapshotState(t, w.world, "krw-snap")
	if after.State != fx.SnapshotReleased || after.Digest != before.Digest || after.ContentDigest != before.ContentDigest || len(after.Changed) != 0 {
		t.Fatalf("cleared snapshot %+v, before %+v", after, before)
	}
	if err := fxChargeEvidence(w.world, "charge-krw"); err != nil {
		t.Fatal("a cleared snapshot still refuses", err)
	}
	if got := fxBound(t, w, "krw-snap"); len(got) != 1 || got[0].ID != "krw-candidate" || got[0].State != fxCandidateCurrent {
		t.Fatalf("bound after the clear %+v", got)
	}
	w.code(t, "the v9 seal", w.run(w.as(AdminLogin), "financial_charge.approve", "charge-krw", map[string]string{"digest": field(p, "digest")}), http.StatusConflict, string(commands.EvidenceStale))
	if v, err := w.s.approvals.RequestOf(SampleWorkspace, "charge-krw"); err != nil || v.State != approvals.StatePending || len(v.Decisions) != 0 {
		t.Fatal("a refused seal recorded a decision", v.State, err)
	}
	if _, err := w.s.preserve.registry.Bundle(SampleWorkspace, bundleID(SampleWorkspace, "charge-krw")); err != evidence.ErrNotFound {
		t.Fatalf("a refused seal wrote a bundle: %v", err)
	}
	if got := fxBound(t, w, "krw-snap"); len(got) != 1 || got[0].State != fxCandidateCurrent {
		t.Fatalf("bound after the decision %+v", got)
	}
}

func TestAV7EnvelopeStillSealsItsExactBytes(t *testing.T) {
	f, requester, decider, digest := chargeWorld(t)
	f.ok(t, "approve", approveCharge(t, f, requester, decider, "charge-v7", digest, nil), approvals.StateApproved, "")
	want := f.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "subject-candidate"}].envelope
	p := f.s.preserve
	found := 0
	for _, item := range bundleItems(t, p, bundleID(SampleWorkspace, "charge-v7")) {
		if item.Role != evidence.Result {
			continue
		}
		view, data := storedBytes(t, p, item.Artifact)
		if view.Spec.Version != chargeEnvelopeSchema || !bytes.Equal(data, want) {
			t.Fatalf("the v7 result item %s differs from the candidate envelope", view.Spec.Version)
		}
		found++
	}
	if found != 1 {
		t.Fatalf("%d result items", found)
	}
}
