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
