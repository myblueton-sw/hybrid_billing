package fx

import (
	"testing"
	"time"
)

func TestAPolicyRequestIsRecordedResetAndNamedByTheApproval(t *testing.T) {
	r, recorded := recording(t, testLimits(), func() time.Time { return setup })
	recordVersion(t, r, "p", attrs(LevelContract, "con-1", "USD", "KRW"), dated(1, "2026-01-01", ConstructionDirect))
	for name, call := range map[string]func() error{
		"no workspace": func() error { _, err := r.RecordPolicyRequest("", "p", 1, "q1", "asker"); return err },
		"no request":   func() error { _, err := r.RecordPolicyRequest("ws", "p", 1, "", "asker"); return err },
		"no requester": func() error { _, err := r.RecordPolicyRequest("ws", "p", 1, "q1", ""); return err },
		"version 0":    func() error { _, err := r.RecordPolicyRequest("ws", "p", 0, "q1", "asker"); return err },
		"reset actor":  func() error { _, err := r.ResetPolicyRequest("ws", "p", 1, "q1", ""); return err },
	} {
		if kind(call()) != "invalid" {
			t.Errorf("%s accepted", name)
		}
	}
	if _, err := r.RecordPolicyRequest("ws", "p", 2, "q1", "asker"); kind(err) != "not_found" {
		t.Fatalf("an unknown version: %v", err)
	}
	if _, err := r.ResetPolicyRequest("ws", "p", 1, "q1", "asker"); kind(err) != "rejected" {
		t.Fatalf("a reset without a request: %v", err)
	}
	v, err := r.RecordPolicyRequest("ws", "p", 1, "q1", "asker")
	if err != nil || v.Request == nil || v.Request.Request != "q1" || v.Request.Requester != "asker" || v.Requests != 1 || v.State != VersionAwaiting {
		t.Fatalf("request: %+v %v", v, err)
	}
	if again, err := r.RecordPolicyRequest("ws", "p", 1, "q1", "asker"); err != nil || again.Requests != 1 {
		t.Fatalf("a repeat: %+v %v", again, err)
	}
	for name, call := range map[string]func() error{
		"a second request":  func() error { _, err := r.RecordPolicyRequest("ws", "p", 1, "q2", "asker"); return err },
		"another requester": func() error { _, err := r.RecordPolicyRequest("ws", "p", 1, "q1", "other"); return err },
		"another reset":     func() error { _, err := r.ResetPolicyRequest("ws", "p", 1, "q2", "asker"); return err },
		"an unnamed approval": func() error {
			_, err := r.RecordPolicyApproval("ws", "p", 1, Approvals{Approvers: []string{"boss"}, Reference: "q2"})
			return err
		},
	} {
		if kind(call()) != "rejected" {
			t.Errorf("%s accepted", name)
		}
	}
	if v, err := r.ResetPolicyRequest("ws", "p", 1, "q1", "asker"); err != nil || v.Request != nil || v.Requests != 1 {
		t.Fatalf("reset: %+v %v", v, err)
	}
	if v, err := r.RecordPolicyRequest("ws", "p", 1, "q2", "other"); err != nil || v.Requests != 2 {
		t.Fatalf("a request after the reset: %+v %v", v, err)
	}
	if v, err := r.RecordPolicyApproval("ws", "p", 1, Approvals{Approvers: []string{"boss"}, Reference: "q2"}); err != nil || v.State != VersionApproved || v.Request.Request != "q2" {
		t.Fatalf("approval: %+v %v", v, err)
	}
	if _, err := r.ResetPolicyRequest("ws", "p", 1, "q2", "asker"); kind(err) != "rejected" {
		t.Fatalf("a reset after the approval: %v", err)
	}
	if _, err := r.RecordPolicyRequest("ws", "p", 1, "q3", "asker"); kind(err) != "rejected" {
		t.Fatalf("a request after the approval: %v", err)
	}
	recordVersion(t, r, "w", attrs(LevelContract, "con-2", "USD", "KRW"), dated(1, "2026-01-01", ConstructionDirect))
	if _, err := r.WithdrawPolicyVersion("ws", "w", 1, "boss", "mistake"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RecordPolicyRequest("ws", "w", 1, "q4", "asker"); kind(err) != "rejected" {
		t.Fatalf("a request of a withdrawn version: %v", err)
	}
	lines := recorded.lines(t)
	again, err := restored(t, testLimits(), lines)
	if err != nil || !sameState(r, again) {
		t.Fatalf("replay: %v", err)
	}
	kinds := ""
	for _, op := range recorded.ops {
		kinds += op.Kind + " "
	}
	if kinds != "policy_version approval_request approval_reset approval_request policy_approval policy_version policy_withdrawal " {
		t.Fatalf("records %s", kinds)
	}
}

func TestPolicyRequestsAreBounded(t *testing.T) {
	r, _ := open(t)
	recordVersion(t, r, "p", attrs(LevelContract, "con-1", "USD", "KRW"), dated(1, "2026-01-01", ConstructionDirect))
	for n := range maxRequests {
		id := "q" + string(rune('a'+n%26)) + string(rune('a'+n/26))
		if _, err := r.RecordPolicyRequest("ws", "p", 1, id, "asker"); err != nil {
			t.Fatal(n, err)
		}
		if _, err := r.ResetPolicyRequest("ws", "p", 1, id, "asker"); err != nil {
			t.Fatal(n, err)
		}
	}
	if _, err := r.RecordPolicyRequest("ws", "p", 1, "last", "asker"); kind(err) != "limit" {
		t.Fatalf("past the bound: %v", err)
	}
}

func TestASnapshotRequestIsRecordedResetAndNamedByTheRelease(t *testing.T) {
	r, recorded := recording(t, testLimits(), func() time.Time { return setup })
	asOfSetup(r, func() {
		if _, err := r.Prepare("ws", "s", "preparer", []Need{need("n", "USD", "KRW", "2026-11-10")}); err != nil {
			t.Fatal(err)
		}
	})
	if _, err := r.RecordSnapshotRequest("ws", "x", "q1", "asker"); kind(err) != "not_found" {
		t.Fatalf("an unknown snapshot: %v", err)
	}
	if _, err := r.RecordSnapshotRequest("ws", "s", "", "asker"); kind(err) != "invalid" {
		t.Fatalf("no request: %v", err)
	}
	if _, err := r.ResetSnapshotRequest("ws", "s", "q1", "asker"); kind(err) != "rejected" {
		t.Fatalf("a reset without a request: %v", err)
	}
	snap, err := r.RecordSnapshotRequest("ws", "s", "q1", "asker")
	if err != nil || snap.Request == nil || snap.Request.Request != "q1" || snap.Requests != 1 {
		t.Fatalf("request %+v %v", snap, err)
	}
	if _, err := r.RecordSnapshotRequest("ws", "s", "q2", "asker"); kind(err) != "rejected" {
		t.Fatalf("a second request: %v", err)
	}
	if _, err := r.ReleaseSnapshot("ws", "s", "releaser", "q2"); kind(err) != "rejected" {
		t.Fatalf("a release naming another request: %v", err)
	}
	if _, err := r.ResetSnapshotRequest("ws", "s", "q1", "asker"); err != nil {
		t.Fatal(err)
	}
	if snap, err := r.RecordSnapshotRequest("ws", "s", "q2", "other"); err != nil || snap.Requests != 2 {
		t.Fatalf("after the reset %+v %v", snap, err)
	}
	if snap, err := r.ReleaseSnapshot("ws", "s", "releaser", "q2"); err != nil || snap.State != SnapshotReleased || snap.Request.Request != "q2" {
		t.Fatalf("release %+v %v", snap, err)
	}
	if _, err := r.ResetSnapshotRequest("ws", "s", "q2", "asker"); kind(err) != "rejected" {
		t.Fatalf("a reset after the release: %v", err)
	}
	if _, err := r.RecordSnapshotRequest("ws", "s", "q3", "asker"); kind(err) != "rejected" {
		t.Fatalf("a request after the release: %v", err)
	}
	again, err := restored(t, testLimits(), recorded.lines(t))
	if err != nil || !sameState(r, again) {
		t.Fatalf("replay: %v", err)
	}
	kinds := ""
	for _, op := range recorded.ops {
		kinds += op.Kind + " "
	}
	if kinds != "snapshot_prepare approval_request approval_reset approval_request snapshot_release " {
		t.Fatalf("records %s", kinds)
	}
}

func TestAFetchedRevisionAwaitingApprovalHoldsAndRevisionOneIsUsable(t *testing.T) {
	r, _ := open(t)
	k := key("USD", "KRW", "2026-11-10")
	policyVersion(t, r, "p", attrs(LevelContract, "con-1", "USD", "KRW"), dated(1, "2026-01-01", ConstructionDirect))
	asOfSetup(r, func() {
		if _, err := r.RecordFetchOutcome("ws", FetchOutcome{Key: k, Attempt: 1, Outcome: OutcomeFetched, Unit: 1, Value: "1350", Provider: "fxsim", Actor: "fx-fetch"}); err != nil {
			t.Fatal(err)
		}
	})
	if got := reason(t, r, "a", need("n", "USD", "KRW", "2026-11-10")); got != "contract/p/1350" {
		t.Fatalf("a recorded fetched revision 1: %s", got)
	}
	asOfSetup(r, func() {
		if _, err := r.RecordFetchOutcome("ws", FetchOutcome{Key: k, Attempt: 2, Outcome: OutcomeFetched, Unit: 1, Value: "1351", Provider: "fxsim", Actor: "fx-fetch"}); err != nil {
			t.Fatal(err)
		}
	})
	revisions, err := r.Observation("ws", k)
	if err != nil || len(revisions) != 2 || revisions[1].State != ObservationAwaiting || revisions[1].Origin != OriginFeed {
		t.Fatalf("revisions %+v %v", revisions, err)
	}
	if got := reason(t, r, "b", need("n", "USD", "KRW", "2026-11-10")); got != "held:"+ReasonAwaitingApproval {
		t.Fatalf("a fetched revision 2 awaiting approval: %s", got)
	}
}

func TestACheckReResolvesWithoutStoring(t *testing.T) {
	clock := &testClock{now: setup}
	r, recorded := recording(t, testLimits(), clock.read)
	k := key("USD", "KRW", "2026-11-10")
	policyVersion(t, r, "p", attrs(LevelContract, "con-1", "USD", "KRW"), dated(1, "2026-01-01", ConstructionDirect))
	clock.set(start)
	snap, err := r.Prepare("ws", "s", "preparer", []Need{need("n", "USD", "KRW", "2026-11-10")})
	if err != nil || snap.Held != 1 {
		t.Fatalf("prepare %+v %v", snap, err)
	}
	before := len(recorded.ops)
	if got, err := r.Check("ws", "s"); err != nil || got.ContentDigest != snap.ContentDigest || len(got.Changed) != 0 {
		t.Fatalf("an unchanged check %+v %v", got, err)
	}
	feed(t, r, k, 1, 1, "1350")
	if got, err := r.Check("ws", "s"); err != nil || got.ContentDigest == snap.ContentDigest || len(got.Changed) != 1 || got.Changed[0] != "n" {
		t.Fatalf("a changed check %+v %v", got, err)
	}
	if after, _ := r.Snapshot("ws", "s"); after.ContentDigest != snap.ContentDigest || len(recorded.ops) != before+1 {
		t.Fatalf("the check stored something %+v", after)
	}
	if _, err := r.WithdrawSnapshot("ws", "s", "boss", "stopped"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Check("ws", "s"); kind(err) != "rejected" {
		t.Fatalf("a withdrawn snapshot: %v", err)
	}
	if _, err := r.Check("ws", "x"); kind(err) != "not_found" {
		t.Fatalf("an unknown snapshot: %v", err)
	}
}

func TestRepeatedNeedsAreRefused(t *testing.T) {
	r, _ := open(t)
	if _, err := r.Prepare("ws", "s", "preparer", []Need{need("n", "USD", "KRW", "2026-11-10"), need("n", "USD", "JPY", "2026-11-10")}); kind(err) != "invalid" {
		t.Fatalf("a repeated need identifier: %v", err)
	}
	if _, err := r.Snapshot("ws", "s"); kind(err) != "not_found" {
		t.Fatalf("the refused snapshot exists: %v", err)
	}
}
