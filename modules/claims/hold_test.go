package claims

import (
	"testing"
	"time"
)

func unknownRevision() Revision {
	return Revision{From: "2026-01-01", To: "2027-01-01", Path: PathResale, Components: []Component{
		comp("fee", KindMSPService, true, RouteUnknown, "fee-1", "fee-2"),
		comp("usage", KindCSPUsage, true, RoutePlatform, "main"),
	}}
}

func TestRouteUnknownHolds(t *testing.T) {
	r, clock := openWith(t)
	eligible(t, r, "c1", 1, unknownRevision())
	march := monthly("m", "c1", "fee-1", "2026-03-01", "2026-04-01", "100")
	if refusal, err := r.Check("ws", []Application{march}, "runner-1", false); err != nil || refusal.Reason != ReasonRouteUnknown {
		t.Fatalf("check: %v %+v", err, refusal)
	}
	if list, _ := r.Holds("ws", "c1"); len(list) != 0 {
		t.Fatal("no hold without hold")
	}
	if _, _, err := r.ReserveBatch("ws", []Application{march}, "runner-1"); err != nil {
		t.Fatal(err)
	}
	if list, _ := r.Holds("ws", "c1"); len(list) != 0 {
		t.Fatal("ReserveBatch stores no hold")
	}
	usageLine := usage("u", "c1", "line-1", "1", "1")
	if refusal, err := r.Check("ws", []Application{usageLine, march}, "runner-1", true); err != nil || refusal.Reason != ReasonRouteUnknown || refusal.Index != 1 {
		t.Fatalf("hold: %v %+v", err, refusal)
	}
	list, _ := r.Holds("ws", "c1")
	if len(list) != 1 || list[0].Kind != HoldRouteUnknown || list[0].State != HoldHeld || list[0].Count != 1 || list[0].Scope != march.Scope || list[0].Start != march.Start ||
		list[0].ID != routeHoldID(march) || !list[0].FirstSeen.Equal(start) {
		t.Fatalf("held: %+v", list)
	}
	if _, err := r.Application("ws", "u"); kind(err) != "not_found" {
		t.Fatal("the batch is still rolled back")
	}
	clock.advance(time.Hour)
	again := march
	again.ID, again.Calculation = "m2", "calc-2"
	r.Check("ws", []Application{again}, "runner-2", true)
	h, err := r.Hold("ws", routeHoldID(march))
	if err != nil || h.Count != 2 || !h.LastSeen.Equal(start.Add(time.Hour)) || !h.FirstSeen.Equal(start) || h.Calculation != "calc-2" {
		t.Fatalf("repeat: %v %+v", err, h)
	}
	other := monthly("o", "c1", "fee-2", "2026-03-01", "2026-04-01", "100")
	r.Check("ws", []Application{other}, "runner-1", true)
	if list, _ := r.Holds("ws", "c1"); len(list) != 2 || list[0].ID > list[1].ID {
		t.Fatalf("two holds in order: %+v", list)
	}
	known := unknownRevision()
	known.From = "2026-03-01"
	known.Components[0].Route = RoutePlatform
	eligible(t, r, "c1", 2, known)
	if h, _ := r.Hold("ws", routeHoldID(march)); h.State != HoldResolved {
		t.Fatalf("a known route resolves the hold: %+v", h)
	}
	reserved(t, r, march)
	if list, _ := r.Holds("ws", "c2"); len(list) != 0 {
		t.Fatal("another contract")
	}
	for _, c := range []struct{ ws, id, want string }{{"ws", "h-missing", "not_found"}, {"other", routeHoldID(march), "not_found"}, {"bad ws", "x", "invalid"}, {"ws", "", "invalid"}} {
		if _, err := r.Hold(c.ws, c.id); kind(err) != c.want {
			t.Fatalf("%+v: %v", c, err)
		}
	}
	if list, err := r.Holds("other", "c1"); err != nil || len(list) != 0 {
		t.Fatal("another workspace lists nothing")
	}
	if _, err := r.Holds("ws", ""); kind(err) != "invalid" {
		t.Fatal("contract")
	}
}

func TestHoldLimit(t *testing.T) {
	limits := testLimits()
	limits.Holds = 1
	clock := &testClock{now: start}
	r, _ := NewRegistry(testProfile(t), limits, clock.read)
	eligible(t, r, "c1", 1, unknownRevision())
	march := monthly("m", "c1", "fee-1", "2026-03-01", "2026-04-01", "100")
	r.Check("ws", []Application{march}, "runner-1", true)
	if refusal, err := r.Check("ws", []Application{monthly("o", "c1", "fee-2", "2026-03-01", "2026-04-01", "1")}, "runner-1", true); kind(err) != "limit" || refusal.Reason != ReasonRouteUnknown {
		t.Fatalf("limit: %v %+v", err, refusal)
	}
	if _, err := r.Check("ws", []Application{march}, "runner-1", true); err != nil {
		t.Fatalf("an existing hold is updated at the limit: %v", err)
	}
	if _, err := r.RecordConflict("ws", "cand-1", []string{"x"}, "confirm_rejected", "runner-1"); kind(err) != "not_found" {
		t.Fatal(err)
	}
	reserved(t, r, usage("u", "c1", "line-1", "1", "1"))
	if _, err := r.RecordConflict("ws", "cand-1", []string{"u"}, "confirm_rejected", "runner-1"); kind(err) != "limit" {
		t.Fatalf("conflict limit: %v", err)
	}
}

func TestConflictHolds(t *testing.T) {
	r, _ := openWith(t)
	eligible(t, r, "c1", 1, resale())
	batchOf(t, r, pinned(monthly("a", "c1", "fee-1", "2026-03-01", "2026-04-01", "100")), pinned(usage("b", "c1", "line-1", "1", "1")))
	v, err := r.RecordConflict("ws", "cand-1", []string{"b", "a"}, "confirm_rejected", "runner-1")
	if err != nil || v.State != HoldHeld || v.Kind != HoldClaimConflict || v.ID != ConflictHoldID("cand-1") || len(v.Applications) != 2 || v.Applications[0] != "a" ||
		v.RecordedBy != "runner-1" || v.Candidate != "cand-1" {
		t.Fatalf("record: %v %+v", err, v)
	}
	if v, err := r.RecordConflict("ws", "cand-1", []string{"a", "b"}, "confirm_rejected", "runner-2"); err != nil || v.RecordedBy != "runner-1" {
		t.Fatalf("repeat: %v", err)
	}
	if _, err := r.RecordConflict("ws", "cand-1", []string{"a"}, "confirm_rejected", "runner-1"); kind(err) != "conflict" {
		t.Fatal("other applications")
	}
	if _, err := r.RecordConflict("ws", "cand-1", []string{"a", "b"}, "other_reason", "runner-1"); kind(err) != "conflict" {
		t.Fatal("other reason")
	}
	if _, err := r.ApproveResolution("ws", "cand-1", "lead-1"); kind(err) != "rejected" {
		t.Fatalf("approval before a resolution: %v", err)
	}
	if v, err := r.ResolveConflict("ws", "cand-1", "clerk-1"); err != nil || v.ResolvedBy != "clerk-1" || v.State != HoldHeld {
		t.Fatalf("one person proposes: %v %+v", err, v)
	}
	if _, err := r.ResolveConflict("ws", "cand-1", "clerk-1"); err != nil {
		t.Fatal("repeat")
	}
	if _, err := r.ResolveConflict("ws", "cand-1", "clerk-2"); kind(err) != "conflict" {
		t.Fatal("another resolver")
	}
	if _, err := r.ApproveResolution("ws", "cand-1", "clerk-1"); kind(err) != "rejected" {
		t.Fatalf("one person cannot resolve: %v", err)
	}
	v, err = r.ApproveResolution("ws", "cand-1", "lead-1")
	if err != nil || v.State != HoldResolved || v.ApprovedBy != "lead-1" || !v.ApprovedAt.Equal(start) {
		t.Fatalf("two people resolve: %v %+v", err, v)
	}
	if _, err := r.ApproveResolution("ws", "cand-1", "lead-1"); err != nil {
		t.Fatal("repeat approval")
	}
	if _, err := r.ApproveResolution("ws", "cand-1", "lead-2"); kind(err) != "conflict" {
		t.Fatal("another approver")
	}
	if got, err := r.ConflictHold("ws", "cand-1"); err != nil || got.State != HoldResolved {
		t.Fatalf("read: %v", err)
	}
	if list, _ := r.Holds("ws", "c1"); len(list) != 1 || list[0].Kind != HoldClaimConflict {
		t.Fatalf("listed with its contract: %+v", list)
	}
	if list, _ := r.Holds("ws", "c9"); len(list) != 0 {
		t.Fatal("not for another contract")
	}
	if v, _ := r.Application("ws", "a"); v.State != StateReserved {
		t.Fatal("a conflict hold changes no application")
	}
	for _, c := range []struct {
		ws, cand string
		ids      []string
		reason   string
		actor    string
		want     string
	}{{"ws", "c", []string{"a", "a"}, "r", "x", "invalid"}, {"ws", "c", nil, "r", "x", "invalid"}, {"ws", "c", []string{"bad id"}, "r", "x", "invalid"},
		{"bad ws", "c", []string{"a"}, "r", "x", "invalid"}, {"ws", "", []string{"a"}, "r", "x", "invalid"}, {"ws", "c", []string{"a"}, "", "x", "invalid"},
		{"ws", "c", []string{"a"}, "r", "", "invalid"}, {"ws", "c", []string{"a", "b", "c", "d", "e"}, "r", "x", "limit"}, {"other", "c", []string{"a"}, "r", "x", "not_found"}} {
		if _, err := r.RecordConflict(c.ws, c.cand, c.ids, c.reason, c.actor); kind(err) != c.want {
			t.Fatalf("%+v: %v", c, err)
		}
	}
	for _, f := range []func(ws, cand, actor string) (HoldView, error){r.ResolveConflict, r.ApproveResolution} {
		for _, c := range []struct{ ws, cand, actor, want string }{{"bad ws", "cand-1", "x", "invalid"}, {"ws", "", "x", "invalid"}, {"ws", "cand-1", "", "invalid"},
			{"ws", "cand-9", "x", "not_found"}, {"other", "cand-1", "x", "not_found"}} {
			if _, err := f(c.ws, c.cand, c.actor); kind(err) != c.want {
				t.Fatalf("%+v: %v", c, err)
			}
		}
	}
	if _, err := r.ConflictHold("ws", "cand-9"); kind(err) != "not_found" {
		t.Fatal("read missing")
	}
	if _, err := r.ConflictHold("ws", ""); kind(err) != "invalid" {
		t.Fatal("read invalid")
	}
}
