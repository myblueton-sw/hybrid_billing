package poolinputs

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func many(count int) []Line {
	lines := make([]Line, count)
	for index := range lines {
		account := []string{"acct-a", "acct-b", "acct-j"}[index%3]
		lines[index] = line(fmt.Sprintf("l%03d", index), account, "1", cells{"start": fmt.Sprintf("2026-06-%02dT00:00:00Z", 10+index%9), "end": fmt.Sprintf("2026-06-%02dT06:00:00Z", 10+index%9)})
	}
	return lines
}

func TestLoadPagesThroughTheLinesAndAsksOnceForEachSpan(t *testing.T) {
	w := newWorld(t, many(23)...)
	batch, err := Load("ws1", inputs(), w, w, limits)
	if err != nil || len(batch.Lines) != 23 || w.lineCalls != 4 {
		t.Fatalf("%v, %d lines, %d calls", err, len(batch.Lines), w.lineCalls)
	}
	if len(batch.Members) != 9 || w.segCalls != 9 {
		t.Fatalf("%d spans, %d calls", len(batch.Members), w.segCalls)
	}
	result, err := Classify(profileOf(t), inputs(), batch, limits)
	if err != nil || result.Amount != "12" || result.Outside != 11 {
		t.Fatalf("%+v %v", result, err)
	}
	other := newWorld(t, many(23)...)
	other.workspace = "ws2"
	if _, err := Load("ws2", inputs(), other, other, limits); err != nil {
		t.Fatal(err)
	}
}

func TestLoadRefusesStaleOrBrokenSources(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*world)
		err    error
	}{
		"another run":      {func(w *world) { w.stale = func(p *Page) { p.Run = "run-2" } }, ErrEvidenceStale},
		"another manifest": {func(w *world) { w.stale = func(p *Page) { p.Manifest = "m-2" } }, ErrEvidenceStale},
		"not counted":      {func(w *world) { w.stale = func(p *Page) { p.Standing = "candidate" } }, ErrEvidenceStale},
		"a later page moves": {func(w *world) {
			w.stale = func(p *Page) { p.Run = map[bool]string{true: "run-1", false: "run-2"}[p.Next != ""] }
		}, ErrEvidenceStale},
		"a line failure":   {func(w *world) { w.failLines = errors.New("down") }, ErrPort},
		"a member failure": {func(w *world) { w.failSeg = errors.New("down") }, ErrPort},
		"a gap":            {func(w *world) { w.bend = func(s []Segment) []Segment { s[0].From = s[0].From.Add(day); return s } }, ErrPort},
		"no segment":       {func(w *world) { w.bend = func([]Segment) []Segment { return nil } }, ErrPort},
		"a short cover": {func(w *world) {
			w.bend = func(s []Segment) []Segment { s[0].Until = s[0].From.Add(time.Hour); return s }
		}, ErrPort},
		"a long cover": {func(w *world) {
			w.bend = func(s []Segment) []Segment { s[len(s)-1].Until = s[len(s)-1].Until.Add(day); return s }
		}, ErrPort},
		"an empty segment": {func(w *world) {
			w.bend = func(s []Segment) []Segment { return append([]Segment{{From: s[0].From, Until: s[0].From}}, s...) }
		}, ErrPort},
		"a bad pool": {func(w *world) { w.bend = func(s []Segment) []Segment { s[0].Pool = "pool a"; return s } }, ErrPort},
		"a split inside a day": {func(w *world) {
			w.bend = func(s []Segment) []Segment {
				middle := s[0].From.Add(time.Hour)
				return []Segment{{From: s[0].From, Until: middle, Pool: "pool-a"}, {From: middle, Until: s[0].Until, Pool: "pool-a"}}
			}
		}, ErrPort},
		"a duplicate line":  {func(w *world) { w.lines[1].ID = w.lines[0].ID }, ErrPort},
		"a line without ID": {func(w *world) { w.lines[3].ID = "" }, ErrPort},
		"too many lines":    {func(w *world) { w.lines = many(limits.Lines + 1) }, ErrLimit},
		"an oversized page": {func(w *world) {
			w.pages = []Page{{Run: "run-1", Manifest: "m-1", Standing: Counted, Lines: many(limits.Page + 1)}}
		}, ErrPort},
		"a page that does not move": {func(w *world) {
			w.pages = []Page{{Run: "run-1", Manifest: "m-1", Standing: Counted, Lines: many(1), Next: "p1"}, {Run: "run-1", Manifest: "m-1", Standing: Counted, Lines: many(1)[:0], Next: "p1"}}
		}, ErrPort},
		"a cursor that repeats": {func(w *world) {
			w.pages = []Page{{Run: "run-1", Manifest: "m-1", Standing: Counted, Lines: many(1), Next: "p1"}, {Run: "run-1", Manifest: "m-1", Standing: Counted, Lines: many(2)[1:], Next: "p1"}}
		}, ErrPort},
		"endless pages": {func(w *world) {
			w.pages = make([]Page, 200)
			for index := range w.pages {
				w.pages[index] = Page{Run: "run-1", Manifest: "m-1", Standing: Counted, Next: fmt.Sprintf("p%d", index+1), Lines: []Line{line(fmt.Sprintf("x%d", index), "acct-a", "1", nil)}}
			}
		}, ErrPort},
	} {
		w := newWorld(t, many(12)...)
		c.change(w)
		_, err := Load("ws1", inputs(), w, w, limits)
		if !errors.Is(err, c.err) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestLoadNeedsItsArguments(t *testing.T) {
	w := newWorld(t)
	var none *world
	for name, call := range map[string]func() error{
		"no workspace":   func() error { _, err := Load("", inputs(), w, w, limits); return err },
		"spaced":         func() error { _, err := Load("w s", inputs(), w, w, limits); return err },
		"no lines port":  func() error { _, err := Load("ws1", inputs(), nil, w, limits); return err },
		"nil lines port": func() error { _, err := Load("ws1", inputs(), none, w, limits); return err },
		"no member port": func() error { _, err := Load("ws1", inputs(), w, nil, limits); return err },
		"nil members":    func() error { _, err := Load("ws1", inputs(), w, none, limits); return err },
		"no line limit":  func() error { _, err := Load("ws1", bare(), w, w, Limits{Page: 1, Map: 1}); return err },
		"no page limit":  func() error { _, err := Load("ws1", bare(), w, w, Limits{Lines: 1, Map: 1}); return err },
		"no map limit":   func() error { _, err := Load("ws1", bare(), w, w, Limits{Lines: 1, Page: 1}); return err },
	} {
		want(t, call(), ErrInvalid, name)
	}
	if w.lineCalls+w.segCalls != 0 {
		t.Fatal("a refused load called a port")
	}
	unreadable := newWorld(t, line("l1", "<null>", "1", nil), line("l2", "acct-a", "1", cells{"start": "x"}))
	batch, err := Load("ws1", inputs(), unreadable, unreadable, limits)
	if err != nil || unreadable.segCalls != 0 || len(batch.Members) != 0 {
		t.Fatal("an unreadable line asked for membership", err)
	}
	if _, err := Load("ws1", bare(), w, w, Limits{Lines: 1, Page: 1, Map: 1}); err != nil {
		t.Fatal("the smallest limits", err)
	}
	trailing := newWorld(t)
	trailing.pages = []Page{{Run: "run-1", Manifest: "m-1", Standing: Counted, Lines: many(7), Next: "p1"}, {Run: "run-1", Manifest: "m-1", Standing: Counted, Lines: many(13)[7:], Next: "p2"}, {Run: "run-1", Manifest: "m-1", Standing: Counted}}
	if batch, err := Load("ws1", inputs(), trailing, trailing, Limits{Lines: 13, Page: 7, Map: 8}); err != nil || len(batch.Lines) != 13 {
		t.Fatal("a trailing empty page at the line limit", err)
	}
	trailing.pages = append(trailing.pages[:2:2], Page{Run: "run-1", Manifest: "m-1", Standing: Counted, Next: "p3"}, Page{Run: "run-1", Manifest: "m-1", Standing: Counted})
	if _, err := Load("ws1", inputs(), trailing, trailing, Limits{Lines: 13, Page: 7, Map: 8}); !errors.Is(err, ErrPort) {
		t.Fatal("two trailing empty pages", err)
	}
	exact := newWorld(t, many(limits.Lines)...)
	if _, err := Load("ws1", inputs(), exact, exact, limits); err != nil {
		t.Fatal("exactly the line limit", err)
	}
}

func bare() Inputs {
	in := inputs()
	in.Fields.Direct, in.Fields.Tag, in.Direct, in.Tag = "", "", nil, nil
	return in
}
