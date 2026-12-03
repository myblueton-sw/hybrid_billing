package energyuse

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

var base = time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)

const day = 24 * time.Hour

type testClock struct{ at time.Time }

func (c *testClock) read() time.Time { return c.at }

type memoryJournal struct {
	mu    sync.Mutex
	lines [][]byte
	fail  bool
}

func (m *memoryJournal) Record(op Op) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail {
		return errors.New("disk full")
	}
	data, err := json.Marshal(op)
	if err != nil {
		return err
	}
	m.lines = append(m.lines, data)
	return nil
}

func (m *memoryJournal) Size() int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	var total int64
	for _, line := range m.lines {
		total += int64(len(line)) + RecordFrame
	}
	return total
}

func (m *memoryJournal) ops(t testing.TB) []Op {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Op, 0, len(m.lines))
	for _, line := range m.lines {
		var op Op
		decoder := json.NewDecoder(bytes.NewReader(line))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&op); err != nil {
			t.Fatalf("%v: %s", err, line)
		}
		out = append(out, op)
	}
	return out
}

type answer struct {
	mu      sync.Mutex
	hawkeye Coverage
	pool    Coverage
	asked   []string
	during  func()
}

func (a *answer) HawkEye(workspaceID, source, host string, from, to time.Time) Coverage {
	a.mu.Lock()
	a.asked = append(a.asked, fmt.Sprintf("hawkeye %s/%s/%s %d-%d", workspaceID, source, host, from.Unix(), to.Unix()))
	during, out := a.during, a.hawkeye
	a.mu.Unlock()
	if during != nil {
		during()
	}
	return out
}

func (a *answer) Pool(workspaceID, source, host string, from, to time.Time) Coverage {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.asked = append(a.asked, fmt.Sprintf("pool %s/%s/%s", workspaceID, source, host))
	return a.pool
}

func testSettings() Settings {
	return Settings{Limits: Limits{Workspaces: 2, Uses: 50}, JournalBytes: 1 << 20}
}

type fixture struct {
	t       testing.TB
	l       *Ledger
	journal *memoryJournal
	ports   *answer
	clock   *testClock
}

func restart(t testing.TB, clock *testClock, ops []Op, settings Settings, ports *answer) (*Ledger, *memoryJournal, error) {
	t.Helper()
	l, err := NewLedger(clock.read)
	if err != nil {
		t.Fatal(err)
	}
	l.Wire(Ports{HawkEye: ports, Pool: ports})
	journal := &memoryJournal{}
	return l, journal, l.Restore(ops, journal, settings)
}

func newFixture(t testing.TB, settings Settings) *fixture {
	t.Helper()
	clock := &testClock{at: base.Add(40 * day)}
	ports := &answer{hawkeye: None, pool: None}
	l, journal, err := restart(t, clock, nil, settings, ports)
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{t: t, l: l, journal: journal, ports: ports, clock: clock}
}

func dayUse(source, host string, first, days int, micro, record string) Use {
	return Use{Source: source, Host: host, From: base.Add(time.Duration(first) * day), To: base.Add(time.Duration(first+days) * day), Microjoules: micro, Consumer: Consumer{Kind: KindVMAttribution, ID: record}}
}

func (f *fixture) take(workspaceID string, use Use) UseView {
	f.t.Helper()
	view, err := f.l.Take(workspaceID, use, "system")
	if err != nil || view.State != Active || view.Use != use {
		f.t.Fatalf("take %+v: %+v %v", use, view, err)
	}
	return view
}

func wantErr(t testing.TB, err, want error, what string) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("%s: got %v, want %v", what, err, want)
	}
}

func (l *Ledger) state() string {
	var out []string
	for _, workspace := range l.Workspaces() {
		uses, _ := l.Uses(workspace)
		for _, use := range uses {
			data, _ := json.Marshal(use)
			out = append(out, workspace+" "+string(data))
		}
	}
	l.mu.Lock()
	out = append(out, fmt.Sprintf("settings %+v failed %v", l.settings, l.failed.Load()))
	l.mu.Unlock()
	sort.Strings(out)
	return strings.Join(out, "\n")
}
