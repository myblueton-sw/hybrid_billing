package vmhistory

import (
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"
)

func bareCounter(spec Counter) *Counter {
	spec.Origins = nil
	return &spec
}

func bareSpan(spec Span) *Span {
	spec.Origins = nil
	return &spec
}

func hostFact(id string, record int) Fact {
	return Fact{Record: record, Asset: &Asset{ID: id, Kind: Host, Created: october.Add(-10 * day), Revision: 1}}
}

func TestAWindowFailingMidValidationWritesNothing(t *testing.T) {
	h, journal := journaled(t, journalSettings(), Ports{Collections: collections{}})
	h.asset(host("host-a"))
	before, written := h.r.state(), journal.count()
	good := []Fact{hostFact("host-b", 1), {Record: 2, Counter: bareCounter(energyInterval("e1", "host-b"))}, {Series: &Series{Counter: "e1", Samples: samples(1, 4, 10)}}}
	for name, last := range map[string]Fact{
		"an unknown asset":       {Record: 9, Span: bareSpan(sized("s1", "vm-9", 0, 2, "1", "", "", ""))},
		"an unaligned sample":    {Series: &Series{Counter: "e2", Samples: []Sample{{At: at(1).Unix() + 7, Value: "1", Generation: 1, Revision: 1}}}},
		"an unknown counter":     {Series: &Series{Counter: "e9", Samples: samples(1, 1, 0)}},
		"a malformed span":       {Record: 9, Span: bareSpan(alter(sized("s1", "host-b", 0, 2, "1", "", "", ""), func(s *Span) { s.CPUs = "x" }))},
		"a future span":          {Record: 9, Span: bareSpan(sized("s1", "host-b", 0, 24*60, "1", "", "", ""))},
		"a conflicting revision": {Record: 9, Asset: &Asset{ID: "host-a", Kind: VM, Created: october.Add(-10 * day), Revision: 1}},
	} {
		facts := append(append([]Fact(nil), good...), Fact{Record: 3, Counter: bareCounter(energyInterval("e2", "host-b"))}, last)
		changed, err := h.r.ApplyWindow("ws1", "vc-1", Window{ID: "w1", Collection: "col-1", Artifact: "art-1", Facts: facts})
		if err == nil || changed != 0 {
			t.Fatalf("%s: %d %v", name, changed, err)
		}
		if h.r.state() != before || journal.count() != written {
			t.Fatalf("%s left part of the window:\n%s", name, h.r.state())
		}
	}
	for name, w := range map[string]Window{
		"no identifier":         {Collection: "c", Artifact: "a", Facts: good},
		"no facts":              {ID: "w", Collection: "c", Artifact: "a"},
		"a stated part":         {ID: "w", Collection: "c", Artifact: "a", Part: 1, Facts: good},
		"two payloads":          {ID: "w", Collection: "c", Artifact: "a", Facts: []Fact{{Asset: good[0].Asset, Counter: good[1].Counter}}},
		"a stated origin":       {ID: "w", Collection: "c", Artifact: "a", Facts: []Fact{{Asset: &Asset{ID: "x", Kind: VM, Created: october, Revision: 1, Origins: delivery()}}}},
		"a series twice":        {ID: "w", Collection: "c", Artifact: "a", Facts: []Fact{good[2], good[2]}},
		"a series record":       {ID: "w", Collection: "c", Artifact: "a", Facts: []Fact{{Record: 1, Series: good[2].Series}}},
		"a negative record":     {ID: "w", Collection: "c", Artifact: "a", Facts: []Fact{{Record: -1, Asset: good[0].Asset}}},
		"too many facts":        {ID: "w", Collection: "c", Artifact: "a", Facts: []Fact{{Series: &Series{Counter: "e1", Samples: make([]Sample, 10*maxWindowParts+1)}}}},
		"an empty series":       {ID: "w", Collection: "c", Artifact: "a", Facts: []Fact{{Series: &Series{Counter: "e1"}}}},
		"no artifact":           {ID: "w", Collection: "c", Facts: good},
		"a malformed workspace": {ID: "w w", Collection: "c", Artifact: "a", Facts: good},
	} {
		wantErr(t, second(h.r.ApplyWindow("ws1", "vc-1", w)), ErrInvalid, name)
	}
	wantErr(t, second(h.r.ApplyWindow("ws9", "vc-1", Window{ID: "w", Collection: "c", Artifact: "a", Facts: good[2:]})), ErrNotFound, "a new workspace without assets")
	future := Fact{Asset: &Asset{ID: "late", Kind: VM, Created: start.Add(time.Hour), Revision: 1}}
	wantErr(t, second(h.r.ApplyWindow("ws9", "vc-1", Window{ID: "w", Collection: "c", Artifact: "a", Facts: []Fact{future}})), ErrRejected, "a future asset in a new workspace")
	if h.r.Admitted() != 1 || h.r.state() != before || journal.count() != written {
		t.Fatal("a refused window admitted a workspace or wrote")
	}
	if changed, err := h.r.ApplyWindow("ws1", "vc-1", Window{ID: "w1", Collection: "col-1", Artifact: "art-1", Facts: good}); err != nil || changed != 6 {
		t.Fatalf("the valid window: %d %v", changed, err)
	}
	after := journal.count()
	if changed, err := h.r.ApplyWindow("ws1", "vc-1", Window{ID: "w1", Collection: "col-1", Artifact: "art-1", Facts: good}); err != nil || changed != 0 || journal.count() != after {
		t.Fatalf("a repeated window writes nothing: %d %v", changed, err)
	}
}

func TestACrashBeforeTheWindowMarkerAppliesNothing(t *testing.T) {
	h, journal := journaled(t, journalSettings(), Ports{Collections: collections{}})
	h.asset(host("host-a"))
	before, kept := h.r.state(), journal.count()
	facts := []Fact{{Record: 1, Counter: bareCounter(energyInterval("e1", "host-a"))}, {Series: &Series{Counter: "e1", Samples: samples(1, 10, 2)}}, {Record: 2, Counter: bareCounter(energyInterval("e2", "host-a"))},
		{Series: &Series{Counter: "e2", Samples: samples(1, 10, 20)}}, {Record: 3, Span: bareSpan(sized("s1", "host-a", 0, 2, "16", "", "", ""))}}
	w := Window{ID: "samples-1", Collection: "col-1", Artifact: "art-1", Facts: facts}
	if changed, err := h.r.ApplyWindow("ws1", "vc-1", w); err != nil || changed != 23 {
		t.Fatalf("%d %v", changed, err)
	}
	ops := journal.ops(t)
	records := ops[kept:]
	if len(records) != 4 || records[3].Kind != OpWindowApplied || records[3].Window.Parts != 3 || records[3].Window.Count != 23 {
		t.Fatalf("records %+v", records)
	}
	if got := records[1].Window.Facts; got[0].Series == nil || got[0].Series.Counter != "e1" || len(got[0].Series.Samples) != 1 {
		t.Fatalf("a series split across records: %+v", got[0])
	}
	live := h.r.state()
	for cut := kept; cut < len(ops); cut++ {
		r, _, err := restart(t, h.clock, ops[:cut], journalSettings(), Ports{Collections: collections{}})
		if err != nil || unspent(r.state()) != unspent(before) {
			t.Fatalf("a crash after %d records: %v\n%s", cut-kept, err, r.state())
		}
		again, written, err := restart(t, h.clock, ops[:cut], journalSettings(), Ports{Collections: collections{}})
		if err != nil {
			t.Fatal(err)
		}
		if changed, err := again.ApplyWindow("ws1", "vc-1", w); err != nil || changed != 23 {
			t.Fatalf("the window fetched again after a crash at %d: %d %v", cut-kept, changed, err)
		}
		resumed := append(append([]Op(nil), ops[:cut]...), written.ops(t)...)
		r, _, err = restart(t, h.clock, resumed, journalSettings(), Ports{Collections: collections{}})
		if err != nil || r.state() != again.state() || strings.Count(r.state(), "e1") != strings.Count(live, "e1") {
			t.Fatalf("orphan records then the full window, cut %d: %v", cut-kept, err)
		}
	}
	r, _, err := restart(t, h.clock, ops, journalSettings(), Ports{Collections: collections{}})
	if err != nil || r.state() != live {
		t.Fatalf("the whole window: %v", err)
	}
}

func unspent(state string) string {
	_, rest, _ := strings.Cut(state, "\n")
	return rest
}

func batchLimits() Limits {
	return Limits{Sources: 2, Assets: 200, Spans: 10, Counters: 64, Readings: 200000, Batch: 2048, Page: 500, MaxPeriod: 366 * day, MaxGap: 900}
}

func TestWindowRecordsStayUnderHalfALineAtTheBatchBound(t *testing.T) {
	if RecordBound != 1<<19 {
		t.Fatalf("RecordBound %d", RecordBound)
	}
	settings := Settings{Limits: batchLimits(), JournalBytes: 1 << 30, WorkspaceBytes: 1 << 30}
	for _, extra := range []int{0, 1} {
		h, journal := journaled(t, settings, Ports{Collections: collections{}})
		h.asset(host("host-a"))
		h.clock.at = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
		meter := energyInterval("e1", "host-a")
		meter.MaxGap = 900
		facts := []Fact{{Series: &Series{Counter: "e1", Samples: samples(0, 2048-extra, 0)}}}
		if extra == 1 {
			facts = append([]Fact{{Record: 1, Counter: bareCounter(meter)}}, facts...)
			facts = append(facts, Fact{Record: 2, Span: bareSpan(sized("s1", "host-a", 0, 2, "8", "", "", ""))})
		} else {
			if _, err := h.r.PutCounter("ws1", "vc-1", meter); err != nil {
				t.Fatal(err)
			}
		}
		kept := journal.count()
		changed, err := h.r.ApplyWindow("ws1", "vc-1", Window{ID: "w", Collection: "col-1", Artifact: "art-1", Facts: facts})
		if err != nil || changed != 2048+extra {
			t.Fatalf("%d %v", changed, err)
		}
		records := journal.lines[kept:]
		if len(records) != 2+extra {
			t.Fatalf("a window of %d facts wrote %d records", 2048+extra, len(records))
		}
		for _, line := range records {
			if len(line)+RecordFrame > RecordBound {
				t.Fatalf("a record of %d bytes", len(line))
			}
		}
		h.replayed(journal, settings, Ports{Collections: collections{}})
	}
	long := strings.Repeat("x", 120)
	var facts []Fact
	for index := 0; index < 2048; index++ {
		facts = append(facts, Fact{Record: maxRecord, Span: &Span{ID: fmt.Sprintf("%s%08d", long, index), Asset: long + "-asset", From: at(0), To: at(1), CPUs: "1000000", Memory: Size{Value: "999999999999999.999999", Unit: "TiB"},
			Disk: Size{Value: "999999999999999.999999", Unit: "TiB"}, Organization: long + "-organisation", Basis: BasisBracketed}})
	}
	w := Window{ID: long + "-window", Collection: long + "-collection", Artifact: long + "-artifact"}
	ops, err := w.records(long+"-ws", long+"-source", start, facts, 2048)
	if err != nil || len(ops) < 3 {
		t.Fatalf("the largest facts at the batch bound: %d %v", len(ops), err)
	}
	for _, op := range ops {
		if size := encodedLen(op) + RecordFrame; size > RecordBound {
			t.Fatalf("a record of %d bytes", size)
		}
	}
	if count := ops[len(ops)-1].Window.Count; count != 2048 {
		t.Fatalf("marker count %d", count)
	}
}

func heldPerReading(t *testing.T, clock *testClock, ops []Op, settings Settings, standings collections, readings int) (int64, time.Duration, error) {
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	began := time.Now()
	r, _, err := restart(t, clock, ops, settings, Ports{Collections: standings})
	took := time.Since(began)
	runtime.GC()
	runtime.ReadMemStats(&after)
	runtime.KeepAlive(r)
	runtime.KeepAlive(ops)
	return (int64(after.HeapAlloc) - int64(before.HeapAlloc)) / int64(readings), took, err
}

type measured struct {
	readings int
	bytes    int64
}

func hourWindow(hour, series int, collection string) Window {
	w := Window{ID: fmt.Sprintf("samples:%s:%02d", collection, hour), Collection: collection, Artifact: "intake:" + strings.Repeat("ab", 32)}
	for index := 0; index < series; index++ {
		values := make([]Sample, 12)
		for slot := range values {
			at := october.Add(time.Duration(hour)*time.Hour + time.Duration(slot+1)*300*time.Second)
			values[slot] = Sample{At: at.Unix(), Value: fmt.Sprintf("%d", 100000+(hour*977+index*131+slot*17)%900000), Generation: 1, Revision: 1, Record: index*12 + slot}
		}
		w.Facts = append(w.Facts, Fact{Series: &Series{Counter: fmt.Sprintf("host-%03d:power.energy.summation", index), Samples: values}})
	}
	return w
}

func TestMeasuredJournalBytesPerReadingAndOrigin(t *testing.T) {
	const series = 50
	limits := batchLimits()
	settings := Settings{Limits: limits, JournalBytes: 1 << 34, WorkspaceBytes: 1 << 34}
	standings := collections{}
	h, journal := journaled(t, settings, Ports{Collections: standings})
	for index := 0; index < series; index++ {
		id := fmt.Sprintf("host-%03d", index)
		h.asset(host(id))
		meter := energyInterval(id+":power.energy.summation", id)
		meter.MaxGap = 900
		if _, err := h.r.PutCounter("ws1", "vc-1", meter); err != nil {
			t.Fatal(err)
		}
	}
	size := func() int64 { return journal.Size() }
	first, readings := size(), 0
	for hour := 0; hour < 24; hour++ {
		changed, err := h.r.ApplyWindow("ws1", "vc-1", hourWindow(hour, series, "vcsim-v1:binding-1:samples:2026-10-01"))
		if err != nil || changed != series*12 {
			t.Fatalf("hour %d: %d %v", hour, changed, err)
		}
		readings += changed
	}
	reading := measured{readings: readings, bytes: size() - first}
	standings["vcsim-v1:binding-1:samples:2026-10-01"] = Superseded
	first, middle := size(), journal.count()
	added := 0
	for hour := 0; hour < 24; hour++ {
		changed, err := h.r.ApplyWindow("ws1", "vc-1", hourWindow(hour, series, "vcsim-v1:binding-1:samples:2026-10-01-again"))
		if err != nil || changed != series*12 {
			t.Fatalf("hour %d again: %d %v", hour, changed, err)
		}
		added += changed
	}
	origin := measured{readings: added, bytes: size() - first}
	perReading, perOrigin := float64(reading.bytes)/float64(reading.readings), float64(origin.bytes)/float64(origin.readings)
	if readings != series*288 || perReading > 120 || perOrigin > 120 {
		t.Fatalf("%d readings at %.1f B, %d origins at %.1f B", readings, perReading, added, perOrigin)
	}
	ops := journal.ops(t)
	single, took, err := heldPerReading(t, h.clock, ops[:middle], settings, standings, readings)
	if err != nil {
		t.Fatal(err)
	}
	double, _, err := heldPerReading(t, h.clock, ops, settings, standings, readings)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("journal %d B for %d readings: %.1f B per reading; %d origin additions: %.1f B each; replay of one day (%d records) in %v; held about %d B per reading with one origin and %d B with two",
		size(), readings, perReading, added, perOrigin, middle, took, single, double)
	runtime.KeepAlive(h)
	if !json.Valid(journal.lines[len(journal.lines)-1]) {
		t.Fatal("the last record")
	}
}
