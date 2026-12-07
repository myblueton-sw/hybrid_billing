package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
)

func fxApprovalRequestOf(t *testing.T, got reply, path ...any) map[string]any {
	t.Helper()
	if got.status != http.StatusOK {
		t.Fatalf("read %d %s", got.status, got.raw)
	}
	var at any = got.body
	for _, step := range path {
		switch key := step.(type) {
		case string:
			at = at.(map[string]any)[key]
		case int:
			at = at.([]any)[key]
		}
	}
	if at == nil {
		return nil
	}
	return at.(map[string]any)
}

func fxBody(got reply) string { return fxRequestID.ReplaceAllString(got.raw, "") }

func TestFXPolicyReadStatesTheApprovalRequestBeforeActivation(t *testing.T) {
	w := fxApprovalSetup(t)
	w.fxReady(t)
	digest := w.fxVersion(t, w.a, 1, "2026-11-20")
	version := func() map[string]any { return fxApprovalRequestOf(t, w.fxGet(w.a, "policies/usd"), "versions", 0) }
	if v := version(); v["approval_request"] != nil || !strings.Contains(w.fxGet(w.a, "policies/usd").raw, `"approval_request":null`) {
		t.Fatalf("no request yet %v", v)
	}
	id := ok(t, "request", w.onVersion(w.b, fxPolicyRequestApproval, 1, digest))["request"]
	pending := fxApprovalRequestOf(t, w.fxGet(w.a, "policies/usd"), "versions", 0, "approval_request")
	if pending["request"] != id || pending["state"] != approvals.StatePending || pending["current"] != true || pending["requester"] != SampleAdmin2 ||
		pending["requested_at"] == "" || fmt.Sprint(pending["decisions"]) != "[]" {
		t.Fatalf("pending %v", pending)
	}
	first, second := w.fxGet(w.a, "policies/usd"), w.fxGet(w.b, "policies/usd")
	if fxBody(first) != fxBody(second) {
		t.Fatalf("two reads differ:\n%s\n%s", first.raw, second.raw)
	}
	ok(t, "approve", w.onVersion(w.c, fxPolicyApprove, 1, digest))
	approved := fxApprovalRequestOf(t, w.fxGet(w.a, "policies/usd"), "versions", 0, "approval_request")
	decisions := approved["decisions"].([]any)
	if approved["state"] != approvals.StateApproved || approved["current"] != true || len(decisions) != 1 {
		t.Fatalf("approved %v", approved)
	}
	if d := decisions[0].(map[string]any); d["actor"] != SampleAdmin3 || d["verdict"] != approvals.VerdictApprove || d["reason"] != "" || d["at"] == "" {
		t.Fatalf("decision %v", d)
	}
	if v := version(); v["approval"] != nil || v["state"] != fx.VersionAwaiting {
		t.Fatalf("the version changed before activation %v", v)
	}
	ok(t, "activate", w.onVersion(w.c, fxPolicyActivate, 1, digest))
	if v := version(); v["approval"] == nil || v["approval_request"].(map[string]any)["request"] != id {
		t.Fatalf("after activation %v", v)
	}
}

func TestFXPolicyReadShowsARejectionAndARequestLostAtRestart(t *testing.T) {
	w := fxApprovalSetup(t)
	w.fxReady(t)
	digest := w.fxVersion(t, w.a, 1, "2026-11-20")
	ok(t, "request", w.onVersion(w.b, fxPolicyRequestApproval, 1, digest))
	ok(t, "reject", w.onVersion(w.c, fxPolicyReject, 1, digest, "reason", "missing_evidence"))
	rejected := fxApprovalRequestOf(t, w.fxGet(w.a, "policies/usd"), "versions", 0, "approval_request")
	d := rejected["decisions"].([]any)[0].(map[string]any)
	if rejected["state"] != approvals.StateRejected || d["verdict"] != approvals.VerdictReject || d["reason"] != "missing_evidence" {
		t.Fatalf("rejected %v", rejected)
	}
	second := w.fxVersion(t, w.a, 2, "2026-12-01")
	id := ok(t, "request", w.onVersion(w.b, fxPolicyRequestApproval, 2, second))["request"]
	g := fxWorld{world: w.restart(nil)}
	g.a = g.as(AdminLogin)
	lost := fxApprovalRequestOf(t, g.fxGet(g.a, "policies/usd"), "versions", 1, "approval_request")
	if lost["request"] != id || lost["state"] != fxRequestNotFound || lost["current"] != false || lost["requester"] != SampleAdmin2 || fmt.Sprint(lost["decisions"]) != "[]" {
		t.Fatalf("lost %v", lost)
	}
}

func TestAnFXApprovalOfAnotherSubjectIsNotCurrent(t *testing.T) {
	w := fxApprovalSetup(t)
	w.fxReady(t)
	digest := w.fxVersion(t, w.a, 1, "2026-11-20")
	ok(t, "request", w.onVersion(w.b, fxPolicyRequestApproval, 1, digest))
	ok(t, "approve", w.onVersion(w.c, fxPolicyApprove, 1, digest))
	view := w.versionView(t, 1)
	ws := w.s.Workspace()
	base := fxSubject{name: approvals.StageFXPolicy, kind: "rule", target: fxPolicyApprovalTarget(ws, "usd", 1), author: view.Author, digest: view.Digest, currency: "KRW", recorded: view.Request}
	if got := w.s.fxApprovalOf(ws, &base); got.State != approvals.StateApproved || !got.Current {
		t.Fatalf("the bound subject %+v", got)
	}
	for name, change := range map[string]func(*fxSubject){
		"digest": func(s *fxSubject) { s.digest = strings.Repeat("f", 64) }, "author": func(s *fxSubject) { s.author = "someone" },
		"currency": func(s *fxSubject) { s.currency = "EUR" }, "target": func(s *fxSubject) { s.target = fxPolicyApprovalTarget(ws, "usd", 2) },
		"stage": func(s *fxSubject) { s.name = approvals.StageFXSnapshot }, "kind": func(s *fxSubject) { s.kind = "fx" },
	} {
		subject := base
		change(&subject)
		if got := w.s.fxApprovalOf(ws, &subject); got.State != approvals.StateApproved || got.Current {
			t.Errorf("%s: %+v", name, got)
		}
	}
	none := base
	none.recorded = nil
	if got := w.s.fxApprovalOf(ws, &none); got != nil {
		t.Fatalf("no request %+v", got)
	}
	held := w.s.approvals
	w.s.approvals = nil
	without := base
	got := w.s.fxApprovalOf(ws, &without)
	w.s.approvals = held
	if got.State != fxRequestUnavailable || got.Current || got.Request != view.Request.Request || len(got.Decisions) != 0 {
		t.Fatalf("without an approvals store %+v", got)
	}
}

func TestFXSnapshotReadStatesTheApprovalRequestBeforeRelease(t *testing.T) {
	w := fxSnapshotWorld(t, synthetic, true)
	digest := w.prepared(t, "s", fxBillingNeed)
	if got := fxApprovalRequestOf(t, w.fxGet(w.a, "snapshots/s"), "approval_request"); got != nil {
		t.Fatalf("no request yet %v", got)
	}
	id := ok(t, "request", w.onSnapshot(w.b, fxSnapshotRequestApproval, "s", "digest", digest))["request"]
	pending := fxApprovalRequestOf(t, w.fxGet(w.a, "snapshots/s"), "approval_request")
	if pending["request"] != id || pending["state"] != approvals.StatePending || pending["current"] != true || pending["requester"] != SampleAdmin2 {
		t.Fatalf("pending %v", pending)
	}
	ok(t, "approve", w.onSnapshot(w.c, fxSnapshotApprove, "s", "digest", digest))
	approved := fxApprovalRequestOf(t, w.fxGet(w.a, "snapshots/s"), "approval_request")
	if approved["state"] != approvals.StateApproved || approved["current"] != true || approved["decisions"].([]any)[0].(map[string]any)["actor"] != SampleAdmin3 {
		t.Fatalf("approved %v", approved)
	}
	if snap := fxApprovalRequestOf(t, w.fxGet(w.a, "snapshots/s")); snap["state"] != fx.SnapshotPrepared {
		t.Fatalf("released before release %v", snap)
	}
	if a, b := w.fxGet(w.a, "snapshots/s"), w.fxGet(w.c, "snapshots/s"); fxBody(a) != fxBody(b) {
		t.Fatalf("two reads differ")
	}
}

func TestFXStatusReadsTheWorkspaceFeedOnly(t *testing.T) {
	f := setup(t, SeedSample).ready().restart(func(c *Config) { c.Access.FXWorkspaces = 2 })
	w := fxWorld{world: f, a: f.as(AdminLogin), b: f.as(Admin2Login)}
	if got := w.fxGet(w.a, "status"); got.body["feed"] != nil || !strings.Contains(got.raw, `"feed":null`) {
		t.Fatalf("no feed %s", got.raw)
	}
	f.fxWrite(func(r *fx.Registry, _ string) error {
		in := fx.CalendarInput{Revision: 1, From: "2026-01-01", To: "2026-12-31", Weekend: []int{0, 6}, Evidence: "gazette", Author: "author"}
		if _, err := r.RecordCalendarRevision("other-workspace", "kr", in); err != nil {
			return err
		}
		_, err := r.SetFeedPlan("other-workspace", fx.FeedPlan{Source: "fxsim", Series: "close", Calendar: "kr", Pairs: []string{"EUR/USD"}})
		return err
	})
	if got := w.fxGet(w.a, "status"); got.body["feed"] != nil {
		t.Fatalf("another workspace's feed %s", got.raw)
	}
	ok(t, "a calendar", w.run(w.a, fxc(fxCalendarRecord), fxTarget, fxCalendarFields(1)))
	ok(t, "a plan", w.run(w.a, fxc(fxFeedConfigure), fxTarget, map[string]string{"source": "fxsim", "series": "close", "calendar": "kr", "pairs": "USD/KRW,JPY/KRW"}))
	got := w.fxGet(w.a, "status")
	feed, _ := json.Marshal(got.body["feed"])
	if string(feed) != `{"calendar":"kr","pairs":["USD/KRW","JPY/KRW"],"series":"close","source":"fxsim"}` {
		t.Fatalf("feed %s", got.raw)
	}
	if again := w.fxGet(w.b, "status"); fxBody(again) != fxBody(got) {
		t.Fatalf("two reads differ")
	}
	f.setPassword(MemberLogin, pw)
	if got := w.fxGet(f.as(MemberLogin), "status"); got.status != http.StatusForbidden || got.body["code"] != "permission_denied" {
		t.Fatalf("a member %d %s", got.status, got.raw)
	}
}

func TestFXReadDocumentsPinTheApprovalRequestAndFeed(t *testing.T) {
	f := setup(t, SeedSample).ready()
	doc, err := f.s.Document()
	f.must(err)
	var listed map[string]any
	f.must(json.Unmarshal(doc, &listed))
	reads := listed["x-reads"].(map[string]any)
	for path, want := range map[string][]string{
		"/fx/status":         {"feed is the workspace's rate feed setting", "null when none is set"},
		"/fx/policies/{id}":  {"approval_request is null", "not_found when the approvals store no longer holds it", "unavailable when this server runs without an approvals store", "current (whether it still binds", "decisions in order with actor, verdict, reason and at"},
		"/fx/snapshots/{id}": {"approval_request as for fx.policy versions"},
	} {
		get := reads[path].(map[string]any)["get"].(map[string]any)
		text := get["responses"].(map[string]any)["200"].(map[string]any)["description"].(string)
		for _, w := range want {
			if !strings.Contains(text, w) {
				t.Errorf("%s does not say %q", path, w)
			}
		}
		codes := fmt.Sprint(get["responses"].(map[string]any)["404"], get["responses"].(map[string]any)["403"])
		if fmt.Sprint(get["x-admission"]) != "[administer_installation]" || (path != "/fx/status" && !strings.Contains(codes, "unsupported_command")) || !strings.Contains(codes, "permission_denied") {
			t.Errorf("%s gate or codes %v %s", path, get["x-admission"], codes)
		}
	}
}
