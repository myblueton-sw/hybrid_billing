package energyuse

import (
	"strings"
	"testing"
	"time"
)

func TestATakeNeedsBothCoveragePortsToAnswerNone(t *testing.T) {
	f := newFixture(t, testSettings())
	use := dayUse("vc-1", "host", 0, 1, "1000", "att-1")
	for _, c := range []struct {
		hawkeye, pool Coverage
		want          error
	}{
		{Unavailable, None, ErrCoverage},
		{None, Unavailable, ErrCoverage},
		{"", None, ErrCoverage},
		{Covered, None, ErrClaimed},
		{None, Covered, ErrClaimed},
		{Covered, Unavailable, ErrClaimed},
	} {
		f.ports.hawkeye, f.ports.pool = c.hawkeye, c.pool
		_, err := f.l.Take("ws1", use, "system")
		wantErr(t, err, c.want, string(c.hawkeye)+"/"+string(c.pool))
	}
	if uses, _ := f.l.Uses("ws1"); len(uses) != 0 || len(f.journal.lines) != 1 {
		t.Fatalf("a refused take writes nothing: %+v %d", uses, len(f.journal.lines))
	}
	unwired, _, err := restart(t, f.clock, nil, testSettings(), nil)
	if err != nil {
		t.Fatal(err)
	}
	unwired.Wire(Ports{})
	_, err = unwired.Take("ws1", use, "system")
	wantErr(t, err, ErrCoverage, "unwired ports")
	f.ports.hawkeye, f.ports.pool = None, None
	f.ports.during = func() {
		if _, err := f.l.Uses("ws1"); err != nil {
			t.Error(err)
		}
	}
	view := f.take("ws1", use)
	if view.ID != "use-1" || view.Actor != "system" || !view.Taken.Equal(f.clock.at) {
		t.Fatalf("%+v", view)
	}
	if got := f.ports.asked[len(f.ports.asked)-2]; got != "hawkeye ws1/vc-1/host 1790812800-1790899200" {
		t.Fatalf("the port is asked for the workspace, source, host and period: %q", got)
	}
}

func TestARecordIsUsedOnceAndAHostSecondOnce(t *testing.T) {
	f := newFixture(t, testSettings())
	first := f.take("ws1", dayUse("vc-1", "host", 0, 1, "1000", "att-1"))
	lines := len(f.journal.lines)
	again, err := f.l.Take("ws1", dayUse("vc-1", "host", 0, 1, "1000", "att-1"), "someone")
	if err != nil || again != first || len(f.journal.lines) != lines {
		t.Fatalf("an identical repeat returns the use and writes nothing: %+v %v", again, err)
	}
	for name, use := range map[string]Use{
		"the record with another amount":       dayUse("vc-1", "host", 0, 1, "1001", "att-1"),
		"the record over another day":          dayUse("vc-1", "host", 1, 1, "1000", "att-1"),
		"another record over the same day":     dayUse("vc-1", "host", 0, 1, "1000", "att-2"),
		"another record overlapping by a hour": {Source: "vc-1", Host: "host", From: base.Add(23 * time.Hour), To: base.Add(25 * time.Hour), Microjoules: "1", Consumer: Consumer{Kind: KindVMAttribution, ID: "att-3"}},
	} {
		_, err := f.l.Take("ws1", use, "system")
		wantErr(t, err, ErrClaimed, name)
	}
	f.take("ws1", dayUse("vc-1", "host", 1, 1, "0", "att-2"))
	f.take("ws1", dayUse("vc-1", "host-b", 0, 1, "5", "att-3"))
	f.take("ws1", dayUse("vc-2", "host", 0, 1, "5", "att-1"))
	f.take("ws2", dayUse("vc-1", "host", 0, 1, "1000", "att-1"))
	_, err = f.l.Take("ws1", dayUse("vc-1", "host", 0, 1, "1000", "att-4"), "system")
	wantErr(t, err, ErrClaimed, "a fourth record over the used day")
	released, err := f.l.Release("ws1", first.ID, "carol")
	if err != nil || released.State != Released || released.Releaser != "carol" {
		t.Fatalf("%+v %v", released, err)
	}
	if repeat, err := f.l.Release("ws1", first.ID, "dave"); err != nil || repeat != released {
		t.Fatalf("a repeated release returns the release: %+v %v", repeat, err)
	}
	retaken := f.take("ws1", dayUse("vc-1", "host", 0, 1, "1000", "att-1"))
	if retaken.ID != "use-5" {
		t.Fatalf("a released record is taken again under a new use: %+v", retaken)
	}
	if held, found := f.l.ActiveFor("ws1", "vc-1", Consumer{Kind: KindVMAttribution, ID: "att-1"}); !found || held.ID != "use-5" {
		t.Fatalf("%+v %v", held, found)
	}
	if _, found := f.l.ActiveFor("ws2", "vc-1", Consumer{Kind: KindVMAttribution, ID: "att-2"}); found {
		t.Fatal("another workspace's use")
	}
}

func TestMalformedTakesAndReleasesAreRefused(t *testing.T) {
	f := newFixture(t, testSettings())
	good := dayUse("vc-1", "host", 0, 1, "1000", "att-1")
	for name, change := range map[string]func(*Use){
		"a costpool consumer":     func(u *Use) { u.Consumer.Kind = "costpool_power_basis" },
		"an empty consumer":       func(u *Use) { u.Consumer.ID = "" },
		"a host with a space":     func(u *Use) { u.Host = "a host" },
		"no source":               func(u *Use) { u.Source = "" },
		"an empty period":         func(u *Use) { u.To = u.From },
		"a reversed period":       func(u *Use) { u.From, u.To = u.To, u.From },
		"a fraction of a second":  func(u *Use) { u.To = u.To.Add(time.Millisecond) },
		"no start":                func(u *Use) { u.From = time.Time{} },
		"a leading zero":          func(u *Use) { u.Microjoules = "01" },
		"a negative amount":       func(u *Use) { u.Microjoules = "-1" },
		"a decimal amount":        func(u *Use) { u.Microjoules = "1.5" },
		"an empty amount":         func(u *Use) { u.Microjoules = "" },
		"thirty-one digits":       func(u *Use) { u.Microjoules = strings.Repeat("9", 31) },
		"an identifier too long":  func(u *Use) { u.Consumer.ID = strings.Repeat("a", 129) },
		"a sign in the amount":    func(u *Use) { u.Microjoules = "+5" },
		"a space after an amount": func(u *Use) { u.Microjoules = "5 " },
	} {
		use := good
		change(&use)
		_, err := f.l.Take("ws1", use, "system")
		wantErr(t, err, ErrInvalid, name)
	}
	_, err := f.l.Take("", good, "system")
	wantErr(t, err, ErrInvalid, "no workspace")
	_, err = f.l.Take("ws1", good, "")
	wantErr(t, err, ErrInvalid, "no actor")
	held := f.take("ws1", alter(good, func(u *Use) { u.Microjoules = strings.Repeat("9", 30) }))
	_, err = f.l.Release("ws2", held.ID, "carol")
	wantErr(t, err, ErrNotFound, "another workspace's use")
	_, err = f.l.Release("ws1", "use-9", "carol")
	wantErr(t, err, ErrNotFound, "a missing use")
	_, err = f.l.UseOf("ws2", held.ID)
	wantErr(t, err, ErrNotFound, "another workspace's read")
	_, err = f.l.Release("ws1", held.ID, "")
	wantErr(t, err, ErrInvalid, "no releaser")
	var nothing *Ledger
	_, err = nothing.Take("ws1", good, "system")
	wantErr(t, err, ErrInvalid, "no ledger")
	if _, err := NewLedger(nil); err != ErrInvalid {
		t.Fatal("no clock")
	}
}

func alter(use Use, change func(*Use)) Use {
	change(&use)
	return use
}

func TestLimitsCapacityAndAFailedAppend(t *testing.T) {
	settings := testSettings()
	settings.Limits.Workspaces, settings.Limits.Uses = 1, 2
	f := newFixture(t, settings)
	f.take("ws1", dayUse("vc-1", "host", 0, 1, "1", "att-1"))
	_, err := f.l.Take("ws2", dayUse("vc-1", "host", 0, 1, "1", "att-1"), "system")
	wantErr(t, err, ErrLimit, "a second workspace")
	used := f.take("ws1", dayUse("vc-1", "host", 1, 1, "1", "att-2"))
	_, err = f.l.Take("ws1", dayUse("vc-1", "host", 2, 1, "1", "att-3"), "system")
	wantErr(t, err, ErrLimit, "two active uses fill the limit")
	if _, err := f.l.Release("ws1", used.ID, "carol"); err != nil {
		t.Fatal(err)
	}
	if again := f.take("ws1", dayUse("vc-1", "host", 2, 1, "1", "att-3")); again.ID != "use-3" {
		t.Fatalf("a released use no longer counts: %+v", again)
	}
	before := len(f.journal.lines)
	settings = testSettings()
	g := newFixture(t, settings)
	g.l.mu.Lock()
	g.l.settings.JournalBytes = g.journal.Size() + 100
	g.l.mu.Unlock()
	_, err = g.l.Take("ws1", dayUse("vc-1", "host", 0, 1, "1", "att-1"), "system")
	wantErr(t, err, ErrCapacity, "a full journal")
	if uses, _ := g.l.Uses("ws1"); len(uses) != 0 || len(g.journal.lines) != 1 || g.l.Failed() {
		t.Fatalf("capacity is refused before the append: %+v %d", uses, len(g.journal.lines))
	}
	f.journal.fail = true
	_, err = f.l.Release("ws1", "use-1", "carol")
	wantErr(t, err, ErrJournal, "a failed append")
	f.journal.fail = false
	if !f.l.Failed() || len(f.journal.lines) != before {
		t.Fatal("a failed append stops the ledger")
	}
	_, err = f.l.Take("ws1", dayUse("vc-1", "host", 5, 1, "1", "att-9"), "system")
	wantErr(t, err, ErrJournal, "a write after the failure")
	if held, err := f.l.UseOf("ws1", "use-1"); err != nil || held.State != Active {
		t.Fatalf("reads keep the journaled state: %+v %v", held, err)
	}
}

func TestInUseTreatsAZeroToAsOpenEnded(t *testing.T) {
	f := newFixture(t, testSettings())
	f.take("ws1", dayUse("vc-1", "host", 3, 2, "1", "att-1"))
	for name, c := range map[string]struct {
		host     string
		from, to time.Time
		want     bool
	}{
		"before, open-ended":    {"host", base, time.Time{}, true},
		"after, open-ended":     {"host", base.Add(5 * day), time.Time{}, false},
		"inside, open-ended":    {"host", base.Add(4 * day), time.Time{}, true},
		"touching the start":    {"host", base, base.Add(3 * day), false},
		"one second inside":     {"host", base, base.Add(3*day + time.Second), true},
		"another host":          {"host-b", base, time.Time{}, false},
		"touching the end":      {"host", base.Add(5 * day), base.Add(6 * day), false},
		"covering the whole":    {"host", base, base.Add(9 * day), true},
		"the last second":       {"host", base.Add(5*day - time.Second), base.Add(5 * day), true},
		"the second after it":   {"host", base.Add(5 * day), base.Add(5*day + time.Second), false},
		"another source's host": {"host", base, time.Time{}, true},
	} {
		source := "vc-1"
		if name == "another source's host" {
			source = "vc-2"
			c.want = false
		}
		got, err := f.l.InUse("ws1", source, c.host, c.from, c.to)
		if err != nil || got != c.want {
			t.Errorf("%s: %v %v", name, got, err)
		}
	}
	if got, err := f.l.InUse("ws2", "vc-1", "host", base, time.Time{}); err != nil || got {
		t.Fatal("another workspace")
	}
	if _, err := f.l.InUse("ws1", "vc-1", "host", base.Add(day), base); err != ErrInvalid {
		t.Fatal("a reversed period")
	}
	if _, err := f.l.Release("ws1", "use-1", "carol"); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.l.InUse("ws1", "vc-1", "host", base, time.Time{}); got {
		t.Fatal("a released use holds nothing")
	}
}
