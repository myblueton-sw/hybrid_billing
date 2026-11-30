package intake

import (
	"errors"
	"testing"
)

func TestAWithdrawnRevisionStopsBlockingItsDocument(t *testing.T) {
	journal := &memoryJournal{}
	h := journaled(t, func(l *Limits) { l.AllowBehind = false }, journal)
	h.sealRows("a1", "d1", 1, []Record{rec("k1", "1", "USD")})
	typo := original(t, "typo", "d1", 999, []Record{rec("k1", "2", "USD")})
	h.register(typo)
	if view := h.status(october); view.WouldRefuse != RefuseBlocked || view.Blockers[0].What != DocumentBehind {
		t.Fatalf("%+v", view)
	}
	if _, err := h.r.WithdrawRevision("ws1", "d1", 999); err != ErrRejected {
		t.Errorf("a revision still staging: %v", err)
	}
	if err := h.r.Abandon("ws1", "typo", Superseded); err != nil {
		t.Fatal(err)
	}
	for name, call := range map[string]func() error{
		"above the highest": func() error { _, err := h.r.WithdrawRevision("ws1", "d1", 1000); return err },
		"a sealed revision": func() error { _, err := h.r.WithdrawRevision("ws1", "d1", 1); return err },
	} {
		if err := call(); err != ErrRejected {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, call := range map[string]func() error{
		"zero":      func() error { _, err := h.r.WithdrawRevision("ws1", "d1", 0); return err },
		"document":  func() error { _, err := h.r.WithdrawRevision("ws1", "", 1); return err },
		"workspace": func() error { _, err := h.r.WithdrawRevision("ws9", "d1", 999); return err },
		"missing":   func() error { _, err := h.r.WithdrawRevision("ws1", "d9", 999); return err },
	} {
		if err := call(); err != ErrInvalid && err != ErrNotFound {
			t.Errorf("%s: %v", name, err)
		}
	}
	got, err := h.r.WithdrawRevision("ws1", "d1", 999)
	if err != nil || got != (Withdrawal{Document: "d1", Revision: 999, Highest: 1}) {
		t.Fatalf("%+v %v", got, err)
	}
	if again, err := h.r.WithdrawRevision("ws1", "d1", 999); err != nil || again != got {
		t.Errorf("a repeated withdrawal: %+v %v", again, err)
	}
	if view := h.status(october); view.WouldRefuse != RefuseNone || view.Behind.Total != 0 {
		t.Errorf("the document is still behind: %+v", view)
	}
	if _, _, err := h.r.Register(original(t, "again", "d1", 999, []Record{rec("k1", "3", "USD")})); !errors.Is(err, ErrWithdrawn) || !errors.Is(err, ErrRejected) {
		t.Errorf("a registration at a withdrawn revision: %v", err)
	}
	subject, highest, err := h.r.DocumentOf("ws1", "d1")
	if err != nil || subject != october || highest != 1 {
		t.Errorf("%v %d %v", subject, highest, err)
	}
	h.publish(october, 0)
	restored := restarted(t, func(l *Limits) { l.AllowBehind = false }, journal, h.clock.at)
	if got, want := restored.r.dump(), h.r.dump(); got != want {
		t.Fatalf("\n%s\n---\n%s", want, got)
	}
}
