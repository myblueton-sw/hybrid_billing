package normalize

import (
	"reflect"
	"testing"
	"time"
)

func TestRunIDsListLiveAndEvictedRunsOfOneWorkspace(t *testing.T) {
	h := newHarness(t, nil)
	h.declare(fullEntries())
	if live, gone, err := h.r.RunIDs("ws1"); err != nil || len(live) != 0 || len(gone) != 0 {
		t.Fatal(live, gone, err)
	}
	h.eligible("b-closed")
	h.eligible("a-closed")
	if err := h.r.Discard("ws1", "a-closed", WrongInput); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.Evict(start.Add(time.Hour), time.Hour, time.Minute, func(held Held) bool { return held.Run != "a-closed" }); err != nil {
		t.Fatal(err)
	}
	live, gone, err := h.r.RunIDs("ws1")
	if err != nil || !reflect.DeepEqual(live, []string{"b-closed"}) || !reflect.DeepEqual(gone, []string{"a-closed"}) {
		t.Fatal(live, gone, err)
	}
	if live, gone, err := h.r.RunIDs("ws2"); err != nil || len(live) != 0 || len(gone) != 0 {
		t.Fatal("another workspace sees nothing", live, gone, err)
	}
	if _, _, err := h.r.RunIDs(""); err != ErrInvalid {
		t.Fatal(err)
	}
}
