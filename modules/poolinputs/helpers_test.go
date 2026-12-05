package poolinputs

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

func profileOf(t testing.TB) decimal.Profile {
	t.Helper()
	made, err := decimal.NewProfile(decimal.ProfileSpec{ID: "synthetic", Revision: "1", InputIntegerDigits: 12, InputScale: 4, ResultIntegerDigits: 16, ResultScale: 4, IntermediateDigits: 40})
	if err != nil {
		t.Fatal(err)
	}
	return made
}

var limits = Limits{Lines: 400, Page: 7, Map: 8}

func date(month, dayOfMonth int) time.Time {
	return time.Date(2026, time.Month(month), dayOfMonth, 0, 0, 0, 0, time.UTC)
}

func inputs() Inputs {
	return Inputs{CountKey: "key-1", Run: "run-1", Manifest: "m-1", Revision: "rev-1", Pool: "pool-a", Currency: "KRW", Quantum: "0.01",
		Fields:      Fields{Account: "account", ChargeStart: "start", ChargeEnd: "end", Cost: "cost", Currency: "currency", Direct: "service", Tag: "team"},
		Direct:      map[string]string{"db": "org-1", "cache": "org-2"},
		Tag:         map[string]string{"blue": "org-3"},
		Ratio:       Selector{Field: "category", Value: "network"},
		Usage:       Selector{Field: "category", Value: "compute"},
		Reservation: Selector{Field: "pricing", Value: "reserved"},
	}
}

type spell struct {
	from, until time.Time
	pool        string
}

type world struct {
	t         testing.TB
	workspace string
	lines     []Line
	members   map[string][]spell
	pages     []Page
	stale     func(*Page)
	failLines error
	failSeg   error
	bend      func([]Segment) []Segment
	lineCalls int
	segCalls  int
}

func (w *world) Lines(workspace, countKey, after string, limit int) (Page, error) {
	w.lineCalls++
	if workspace != w.workspace || countKey != "key-1" {
		w.t.Errorf("lines asked for %s/%s", workspace, countKey)
	}
	if w.failLines != nil {
		return Page{}, w.failLines
	}
	if w.pages != nil {
		index := 0
		if after != "" {
			fmt.Sscanf(after, "p%d", &index)
		}
		return w.pages[index], nil
	}
	start := 0
	if after != "" {
		fmt.Sscanf(after, "l%d", &start)
	}
	end := min(start+limit, len(w.lines))
	page := Page{Run: "run-1", Manifest: "m-1", Standing: Counted, Lines: w.lines[start:end]}
	if end < len(w.lines) {
		page.Next = fmt.Sprintf("l%d", end)
	}
	if w.stale != nil {
		w.stale(&page)
	}
	return page, nil
}

func (w *world) Segments(workspace, revision, account string, from, until time.Time) ([]Segment, error) {
	w.segCalls++
	if workspace != w.workspace || revision != "rev-1" {
		w.t.Errorf("segments asked for %s/%s", workspace, revision)
	}
	if w.failSeg != nil {
		return nil, w.failSeg
	}
	segments := timeline(w.members[account], from, until)
	if w.bend != nil {
		segments = w.bend(segments)
	}
	return segments, nil
}

func timeline(spells []spell, from, until time.Time) []Segment {
	var out []Segment
	cursor := from
	for _, one := range spells {
		start, end := maxTime(one.from, from), minTime(one.until, until)
		if !start.Before(end) {
			continue
		}
		if cursor.Before(start) {
			out = append(out, Segment{From: cursor, Until: start})
		}
		out = append(out, Segment{From: start, Until: end, Pool: one.pool})
		cursor = end
	}
	if cursor.Before(until) {
		out = append(out, Segment{From: cursor, Until: until})
	}
	return out
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func newWorld(t testing.TB, lines ...Line) *world {
	return &world{t: t, workspace: "ws1", lines: lines, members: map[string][]spell{
		"acct-a": {{date(1, 1), date(12, 1), "pool-a"}},
		"acct-b": {{date(1, 1), date(12, 1), "pool-b"}},
		"acct-j": {{date(1, 1), date(6, 15), "pool-b"}, {date(6, 15), date(12, 1), "pool-a"}},
		"acct-m": {{date(1, 1), date(6, 15), "pool-b"}, {date(6, 15), date(12, 1), "pool-c"}},
	}}
}

type cells map[string]string

func line(id, account, cost string, extra cells) Line {
	made := Line{ID: id, Cells: map[string]Cell{
		"account":  {Text: account},
		"start":    {Text: "2026-06-01T00:00:00Z"},
		"end":      {Text: "2026-06-02T00:00:00Z"},
		"cost":     {Text: cost},
		"currency": {Text: "KRW"},
	}}
	for field, text := range extra {
		made.Cells[field] = Cell{Text: text}
	}
	for field, cell := range made.Cells {
		text := cell.Text
		switch text {
		case "<null>":
			made.Cells[field] = Cell{Null: true}
		case "<absent>":
			delete(made.Cells, field)
		}
	}
	return made
}

func classified(t testing.TB, in Inputs, w *world) (Result, error) {
	t.Helper()
	batch, err := Load(w.workspace, in, w, w, limits)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	return Classify(profileOf(t), in, batch, limits)
}

func want(t testing.TB, err, expected error, what string) {
	t.Helper()
	if !errors.Is(err, expected) {
		t.Fatalf("%s: got %v, want %v", what, err, expected)
	}
}
