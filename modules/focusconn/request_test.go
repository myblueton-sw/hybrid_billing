package focusconn

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestACheckNowArrivingDuringACheckSurvivesItAndRepeatsCoalesce(t *testing.T) {
	st := New()
	registered(t, st, request("111122223333", ScopeAccount))
	start := registeredAt.Add(time.Hour)
	first, err := st.Resume("ws-one", "conn-1", "user-a", start)
	if err != nil || st.Apply(first) != nil {
		t.Fatal(err)
	}
	seq := first.Seq
	for i := 0; i < 5; i++ {
		if _, err := st.Resume("ws-one", "conn-1", "user-a", start.Add(time.Duration(i)*time.Second)); !errors.Is(err, ErrPending) {
			t.Fatalf("a pending request was journaled again: %v", err)
		}
	}
	due := st.Due(start.Add(time.Second))
	if len(due) != 1 || due[0].Trigger != TriggerCheckNow {
		t.Fatalf("%+v", due)
	}
	op, write := st.Record("ws-one", "conn-1", Check{At: start.Add(3 * time.Second), Started: due[0].At, Trigger: TriggerCheckNow, Period: "2026-11", State: Awaiting})
	if !write || op.Seq != seq+1 || st.Apply(op) != nil {
		t.Fatal("not recorded")
	}
	if due := st.Due(start.Add(4 * time.Second)); len(due) != 0 {
		t.Errorf("an answered request is still due %+v", due)
	}
	late, err := st.Resume("ws-one", "conn-1", "user-b", start.Add(8*time.Second))
	if err != nil || st.Apply(late) != nil {
		t.Fatal(err)
	}
	st.Record("ws-one", "conn-1", Check{At: start.Add(9 * time.Second), Started: start.Add(7 * time.Second), Trigger: TriggerPoll, Period: "2026-11", State: Awaiting})
	if due := st.Due(start.Add(10 * time.Second)); len(due) != 1 || due[0].Trigger != TriggerCheckNow {
		t.Errorf("a request newer than the running check was cleared %+v", due)
	}
	bad := Check{At: start.Add(11 * time.Second), Started: start.Add(12 * time.Second), Trigger: TriggerPoll, Period: "2026-12", State: Awaiting}
	if op, write := st.Record("ws-one", "conn-1", bad); write && st.Apply(op) == nil {
		t.Error("a check that started after it ended replayed")
	}
}

func TestAHeldNewerRevisionIsShownBesideTheActiveOne(t *testing.T) {
	st := New()
	registered(t, st, request("111122223333", ScopeAccount))
	at := registeredAt.Add(time.Minute)
	registerDelivery(t, st, complete(at, 1, "exec-1", strings.Repeat("1", 64), 3))
	two := complete(at.Add(time.Minute), 2, "exec-2", strings.Repeat("2", 64), 3)
	two.FileCount = 2
	planned, register := st.Plan("ws-one", "conn-1", two)
	if register || planned.Reason != ReasonMultipleFiles {
		t.Fatalf("%+v", planned)
	}
	planned.Files = nil
	op, write := st.Record("ws-one", "conn-1", planned)
	if !write || st.Apply(op) != nil {
		t.Fatal("not recorded")
	}
	view, _ := st.Get("ws-one", "conn-1", at.Add(2*time.Minute))
	if len(view.Held) != 1 || view.Held[0].Active != 1 || view.Held[0].Revision != 2 || view.Held[0].Reason != ReasonMultipleFiles || len(view.Revisions) != 1 {
		t.Fatalf("%+v", view.Held)
	}
	registerDelivery(t, st, complete(at.Add(3*time.Minute), 3, "exec-3", strings.Repeat("3", 64), 3))
	if view, _ := st.Get("ws-one", "conn-1", at.Add(4*time.Minute)); len(view.Held) != 0 {
		t.Errorf("a registered later revision still shows held %+v", view.Held)
	}
}
