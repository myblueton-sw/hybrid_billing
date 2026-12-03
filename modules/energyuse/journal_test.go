package energyuse

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestEveryOpKindRoundTripsByteIdenticallyAndIsPinned(t *testing.T) {
	at := base.Add(40 * day)
	use := dayUse("vc-1", "host", 0, 1, "261048276432", "att-1")
	pins := map[string]struct {
		op   Op
		want string
	}{
		OpSettings: {Op{Kind: OpSettings, At: at, Settings: &Settings{Limits: Limits{Workspaces: 2, Uses: 100000}, JournalBytes: 268435456}},
			`{"kind":"settings","at":"2026-11-10T00:00:00Z","settings":{"limits":{"workspaces":2,"uses":100000},"journal_bytes":268435456}}`},
		OpTake: {Op{Kind: OpTake, At: at, Workspace: "ws1", ID: "use-1", Actor: "system", Use: &use},
			`{"kind":"take","at":"2026-11-10T00:00:00Z","workspace":"ws1","id":"use-1","actor":"system","use":{"Source":"vc-1","Host":"host","From":"2026-10-01T00:00:00Z","To":"2026-10-02T00:00:00Z","Microjoules":"261048276432","Consumer":{"Kind":"vm_attribution","ID":"att-1"}}}`},
		OpRelease: {Op{Kind: OpRelease, At: at, Workspace: "ws1", ID: "use-1", Actor: "carol"},
			`{"kind":"release","at":"2026-11-10T00:00:00Z","workspace":"ws1","id":"use-1","actor":"carol"}`},
	}
	digest := sha256.New()
	for _, kind := range []string{OpSettings, OpTake, OpRelease} {
		pin := pins[kind]
		data, err := json.Marshal(pin.op)
		if err != nil || string(data) != pin.want {
			t.Fatalf("%s:\n%s\n%s", kind, data, pin.want)
		}
		var back Op
		if err := json.Unmarshal(data, &back); err != nil {
			t.Fatal(err)
		}
		again, _ := json.Marshal(back)
		if string(again) != string(data) {
			t.Fatalf("%s does not round-trip: %s", kind, again)
		}
		digest.Write(data)
	}
	if got := hex.EncodeToString(digest.Sum(nil)); got != "bb5e0d579140488b65c8b258f340d78536387fb04c5d15290e36d1cbfea06122" {
		t.Fatalf("pin digest %s", got)
	}
}

func TestARestartReplaysToTheIdenticalState(t *testing.T) {
	f := newFixture(t, testSettings())
	f.take("ws1", dayUse("vc-1", "host", 0, 1, "1000", "att-1"))
	f.clock.at = f.clock.at.Add(time.Hour)
	f.take("ws1", dayUse("vc-1", "host", 1, 1, "2000", "att-2"))
	f.take("ws2", dayUse("vc-1", "host", 0, 1, "3000", "att-1"))
	f.clock.at = f.clock.at.Add(-30 * time.Minute)
	if _, err := f.l.Release("ws1", "use-1", "carol"); err != nil {
		t.Fatal(err)
	}
	f.take("ws1", dayUse("vc-1", "host", 0, 1, "1000", "att-1"))
	want := f.l.state()
	again, journal, err := restart(t, &testClock{at: base}, f.journal.ops(t), testSettings(), f.ports)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.state(); got != want {
		t.Fatalf("replay:\n%s\n---\n%s", want, got)
	}
	if len(journal.lines) != 0 {
		t.Fatal("unchanged settings append nothing")
	}
	changed := testSettings()
	changed.Limits.Uses = 10
	third, journal, err := restart(t, &testClock{at: base}, f.journal.ops(t), changed, f.ports)
	if err != nil || len(journal.lines) != 1 || !strings.Contains(string(journal.lines[0]), `"uses":10`) {
		t.Fatalf("changed settings are recorded: %v %d", err, len(journal.lines))
	}
	if third.state() == want {
		t.Fatal("the state shows the current settings")
	}
	tight := testSettings()
	tight.Limits.Uses = 2
	if _, _, err := restart(t, &testClock{at: base}, f.journal.ops(t), tight, f.ports); !errors.Is(err, ErrJournal) {
		t.Fatalf("settings that no longer hold the stored uses: %v", err)
	}
	if _, _, err := restart(t, &testClock{at: base}, f.journal.ops(t), Settings{}, f.ports); err != ErrInvalid {
		t.Fatalf("invalid current settings: %v", err)
	}
	if err := again.Restore(nil, nil, testSettings()); err != ErrConflict {
		t.Fatalf("a second restore: %v", err)
	}
}

func TestForgedOrInconsistentRecordsAreRefused(t *testing.T) {
	f := newFixture(t, testSettings())
	f.take("ws1", dayUse("vc-1", "host", 0, 1, "1000", "att-1"))
	ops := f.journal.ops(t)
	at := ops[1].At
	take := func(id, record string, first int) Op {
		use := dayUse("vc-1", "host", first, 1, "1", record)
		return Op{Kind: OpTake, At: at, Workspace: "ws1", ID: id, Actor: "system", Use: &use}
	}
	for name, tail := range map[string][]Op{
		"a use id out of order":       {take("use-3", "att-2", 1)},
		"an overlapping use":          {take("use-2", "att-2", 0)},
		"the record used twice":       {take("use-2", "att-1", 1)},
		"a release of a missing use":  {{Kind: OpRelease, At: at, Workspace: "ws1", ID: "use-9", Actor: "carol"}},
		"a release twice":             {{Kind: OpRelease, At: at, Workspace: "ws1", ID: "use-1", Actor: "carol"}, {Kind: OpRelease, At: at, Workspace: "ws1", ID: "use-1", Actor: "carol"}},
		"a release carrying a use":    {{Kind: OpRelease, At: at, Workspace: "ws1", ID: "use-1", Actor: "carol", Use: ops[1].Use}},
		"a take without a use":        {{Kind: OpTake, At: at, Workspace: "ws1", ID: "use-2", Actor: "system"}},
		"an unknown kind":             {{Kind: "borrow", At: at, Workspace: "ws1", ID: "use-2", Actor: "system"}},
		"a record without a time":     {{Kind: OpRelease, Workspace: "ws1", ID: "use-1", Actor: "carol"}},
		"settings for a workspace":    {{Kind: OpSettings, At: at, Workspace: "ws1", Settings: ops[0].Settings}},
		"settings that are not valid": {{Kind: OpSettings, At: at, Settings: &Settings{}}},
		"a third workspace":           {alter2(take("use-1", "att-1", 0), "ws2"), alter2(take("use-1", "att-1", 0), "ws3")},
		"a use with a fraction":       {func() Op { op := take("use-2", "att-2", 1); op.Use.To = op.Use.To.Add(time.Millisecond); return op }()},
		"a use with a non-UTC location": {func() Op {
			op := take("use-2", "att-2", 1)
			op.Use.From = op.Use.From.In(time.FixedZone("x", 3600))
			return op
		}()},
	} {
		if _, _, err := restart(t, &testClock{at: base}, append(append([]Op(nil), ops...), tail...), testSettings(), f.ports); !errors.Is(err, ErrJournal) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, _, err := restart(t, &testClock{at: base}, ops[1:], testSettings(), f.ports); !errors.Is(err, ErrJournal) {
		t.Errorf("a record before any settings: %v", err)
	}
}

func alter2(op Op, workspace string) Op {
	op.Workspace = workspace
	return op
}
