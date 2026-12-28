package focusconn

import (
	"slices"
	"testing"
	"time"
)

func poll(t *testing.T, st *Store, now time.Time) bool {
	t.Helper()
	due := st.Due(now)
	if len(due) == 0 {
		return false
	}
	op, write := st.Record(due[0].Workspace, due[0].Connection.ID, Check{At: now, Trigger: due[0].Trigger, Period: due[0].Periods[len(due[0].Periods)-1], State: Awaiting})
	if write {
		if err := st.Apply(op); err != nil {
			t.Fatal(err)
		}
	}
	return true
}

func TestPollingIsQuickFirstThenHourlyAndStopsAfterSevenDays(t *testing.T) {
	st := New()
	registered(t, st, request("111122223333", ScopeAccount))
	if poll(t, st, registeredAt.Add(14*time.Second)) {
		t.Error("checked before 15 seconds")
	}
	if !poll(t, st, registeredAt.Add(15*time.Second)) {
		t.Fatal("no first check at 15 seconds")
	}
	if poll(t, st, registeredAt.Add(29*time.Second)) || !poll(t, st, registeredAt.Add(30*time.Second)) {
		t.Error("the quick phase is not every 15 seconds")
	}
	last := registeredAt.Add(30 * time.Second)
	for last.Sub(registeredAt) < QuickFor {
		last = last.Add(QuickEvery)
		if !poll(t, st, last) {
			t.Fatalf("quick check at %s", last.Sub(registeredAt))
		}
	}
	if poll(t, st, last.Add(59*time.Minute)) || !poll(t, st, last.Add(time.Hour)) {
		t.Error("the slow phase is not hourly")
	}
	last = last.Add(time.Hour)
	checks := 0
	for now := last.Add(time.Hour); now.Before(registeredAt.Add(8 * 24 * time.Hour)); now = now.Add(time.Hour) {
		if poll(t, st, now) {
			checks++
			last = now
		}
	}
	if last.Sub(registeredAt) >= GiveUp || registeredAt.Add(GiveUp).Sub(last) > time.Hour {
		t.Errorf("last check %s after registration", last.Sub(registeredAt))
	}
	view, _ := st.Get("ws-one", "conn-1", registeredAt.Add(8*24*time.Hour))
	if !view.Stopped || view.Status != StatusAttention || checks < 160 {
		t.Errorf("stopped %v status %s checks %d", view.Stopped, view.Status, checks)
	}
	resume, _ := st.Resume("ws-one", "conn-1", "user-b", registeredAt.Add(8*24*time.Hour))
	if err := st.Apply(resume); err != nil {
		t.Fatal(err)
	}
	due := st.Due(registeredAt.Add(8 * 24 * time.Hour))
	if len(due) != 1 || due[0].Trigger != TriggerCheckNow {
		t.Fatalf("check now %+v", due)
	}
	poll(t, st, registeredAt.Add(8*24*time.Hour))
	if poll(t, st, registeredAt.Add(8*24*time.Hour+10*time.Second)) || !poll(t, st, registeredAt.Add(8*24*time.Hour+15*time.Second)) {
		t.Error("check now does not restart the quick phase")
	}
}

func TestADeliveryKeepsPollingAlive(t *testing.T) {
	st := New()
	registered(t, st, request("111122223333", ScopeAccount))
	registerDelivery(t, st, complete(registeredAt.Add(6*24*time.Hour), 1, "exec-1", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", 3))
	view, _ := st.Get("ws-one", "conn-1", registeredAt.Add(10*24*time.Hour))
	if view.Stopped || view.Status != StatusReceiving {
		t.Errorf("%+v", view)
	}
	view, _ = st.Get("ws-one", "conn-1", registeredAt.Add(13*24*time.Hour+time.Minute))
	if !view.Stopped {
		t.Error("seven days after the last delivery")
	}
}

func TestPeriodsStayInsideTheWindow(t *testing.T) {
	for _, c := range []struct {
		start string
		now   time.Time
		want  []string
	}{
		{"2026-11", time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC), []string{"2026-11"}},
		{"2026-11", time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), []string{"2026-11", "2026-12"}},
		{"2026-11", time.Date(2027, 1, 31, 0, 0, 0, 0, time.UTC), []string{"2026-12", "2027-01"}},
		{"2026-11", time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC), nil},
	} {
		if got := Periods(c.start, c.now); !slices.Equal(got, c.want) {
			t.Errorf("%s %s %v", c.start, c.now, got)
		}
	}
}

func TestManualCheckRevisitsMissingMonths(t *testing.T) {
	st := New()
	registered(t, st, request("111122223333", ScopeAccount))
	now := registeredAt.AddDate(0, 3, 0)
	resume, err := st.Resume("ws-one", "conn-1", "user-b", now)
	if err != nil || st.Apply(resume) != nil {
		t.Fatal(err)
	}
	due := st.Due(now)
	if len(due) != 1 || !slices.Equal(due[0].Periods, []string{"2026-11", "2026-12", "2027-01", "2027-02"}) {
		t.Fatalf("%+v", due)
	}
}
