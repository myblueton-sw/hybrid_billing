package fx

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func pinnedHistory(t testing.TB) (*Registry, *tape, *testClock) {
	t.Helper()
	clock := &testClock{now: setup}
	r, recorded := recording(t, testLimits(), clock.read)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(r.SetOffset(540))
	must(r.SetOffset(540))
	must(r.SetQuanta(map[string]string{"KRW": "1", "USD": "0.01"}))
	_, err := r.RecordCalendarRevision("ws", "kr", CalendarInput{Revision: 1, From: "2026-01-01", To: "2026-12-31", Weekend: []int{0, 6}, Holidays: []string{"2026-11-09"}, Evidence: "gazette", Author: "clerk"})
	must(err)
	_, err = r.RecordCalendarApproval("ws", "kr", 1, []string{"boss"}, "ok")
	must(err)
	v := dated(1, "2026-01-01", ConstructionDirect)
	v.Rule, v.MaxDays, v.Calendar = RulePreviousBusinessDay, 3, "kr"
	_, err = r.RecordPolicyVersion("ws", "usd", attrs(LevelContract, "con-1", "USD", "KRW"), v)
	must(err)
	_, err = r.RecordPolicyApproval("ws", "usd", 1, Approvals{Approvers: []string{"boss", "cfo"}, Reference: "ok"})
	must(err)
	k := key("USD", "KRW", "2026-11-10")
	_, err = r.RecordFetchOutcome("ws", FetchOutcome{Key: k, Attempt: 1, Outcome: OutcomeFetched, Unit: 1, Value: "1350", Provider: "fxsim", Actor: "fx-fetch"})
	must(err)
	clock.set(start)
	_, err = r.Prepare("ws", "s", "preparer", []Need{{ID: "n", Purpose: "billing", Source: "USD", Target: "KRW", Customer: "cust-1", Contract: "con-1", Date: "2026-11-10", Offset: -60}})
	must(err)
	_, err = r.ReleaseSnapshot("ws", "s", "rel", "ok")
	must(err)
	_, err = r.RecordObservation("ws", ObservationInput{Key: k, Revision: 2, Unit: 1, Value: "1351", Origin: OriginManual, Evidence: "doc", Recorder: "clerk"})
	must(err)
	_, err = r.ClearRecheck("ws", "s", 1)
	if kind(err) != "rejected" {
		t.Fatalf("clear of a changed snapshot: %v", err)
	}
	_, err = r.MarkStale("ws", "s", 1, []string{"n"})
	must(err)
	_, err = r.RecordObservationApproval("ws", k, 2, "boss", "ok")
	must(err)
	_, err = r.VoidObservation("ws", k, 2, "clerk", "doc", "mistake")
	must(err)
	_, err = r.RecordVoidApproval("ws", k, 2, "boss", "ok")
	must(err)
	_, err = r.Prepare("ws", "t", "preparer", []Need{need("n", "USD", "KRW", "2026-11-06")})
	must(err)
	_, err = r.ReleaseSnapshot("ws", "t", "rel", "ok")
	must(err)
	_, err = r.WithdrawPolicyVersion("ws", "usd", 1, "boss", "mistake")
	must(err)
	_, err = r.ClearRecheck("ws", "t", 1)
	if kind(err) != "rejected" {
		t.Fatalf("clear after a withdrawal: %v", err)
	}
	_, err = r.WithdrawSnapshot("ws", "t", "boss", "stopped")
	must(err)
	return r, recorded, clock
}

func TestTheJournalFormatIsPinned(t *testing.T) {
	_, recorded, _ := pinnedHistory(t)
	want := []string{
		`{"kind":"offset","at":"2023-12-01T03:00:00Z","offset":540}`,
		`{"kind":"quanta","at":"2023-12-01T03:00:00Z","quanta":["KRW:1","USD:0.01"]}`,
		`{"kind":"calendar_revision","at":"2023-12-01T03:00:00Z","workspace":"ws","id":"kr","calendar":{"revision":1,"from":"2026-01-01","to":"2026-12-31","weekend":[0,6],"holidays":["2026-11-09"],"evidence":"gazette","author":"clerk"}}`,
		`{"kind":"calendar_approval","at":"2023-12-01T03:00:00Z","workspace":"ws","id":"kr","number":1,"reference":"ok","approvers":["boss"]}`,
		`{"kind":"policy_version","at":"2023-12-01T03:00:00Z","workspace":"ws","id":"usd","attributes":{"level":"contract","key":"con-1","purpose":"billing","source":"USD","target":"KRW"},` +
			`"version":{"version":1,"effective":"2026-01-01","author":"author","method":"dated","rate_source":"bank","series":"deal","construction":"direct","rule":"previous_business_day","max_days":3,` +
			`"spread":"0","fee":"0","quote_scale":2,"quote_mode":"half_even","tolerance":"0.0001","quantum":"1","amount_mode":"half_even","order":"convert_after_source_charges","calendar":"kr"}}`,
		`{"kind":"policy_approval","at":"2023-12-01T03:00:00Z","workspace":"ws","id":"usd","number":1,"reference":"ok","approvers":["boss","cfo"]}`,
		`{"kind":"fetch_outcome","at":"2023-12-01T03:00:00Z","workspace":"ws","fetch":{"key":{"source":"bank","series":"deal","base":"USD","quote":"KRW","date":"2026-11-10"},"attempt":1,"outcome":"fetched","unit":1,"value":"1350","provider":"fxsim","actor":"fx-fetch"}}`,
		`{"kind":"snapshot_prepare","at":"2026-11-13T03:00:00Z","workspace":"ws","id":"s","actor":"preparer","needs":[{"id":"n","purpose":"billing","source":"USD","target":"KRW","customer":"cust-1","contract":"con-1","date":"2026-11-10","offset":-60}],"content":"` + contentOf(t, "s") + `"}`,
		`{"kind":"snapshot_release","at":"2026-11-13T03:00:00Z","workspace":"ws","id":"s","actor":"rel","reference":"ok"}`,
		`{"kind":"observation","at":"2026-11-13T03:00:00Z","workspace":"ws","observation":{"key":{"source":"bank","series":"deal","base":"USD","quote":"KRW","date":"2026-11-10"},"revision":2,"unit":1,"value":"1351","origin":"manual","evidence":"doc","recorder":"clerk"},"marks":[{"workspace":"ws","snapshot":"s","mark":1}]}`,
		`{"kind":"snapshot_stale","at":"2026-11-13T03:00:00Z","workspace":"ws","id":"s","number":1,"changed":["n"]}`,
		`{"kind":"observation_approval","at":"2026-11-13T03:00:00Z","workspace":"ws","key":{"source":"bank","series":"deal","base":"USD","quote":"KRW","date":"2026-11-10"},"number":2,"actor":"boss","reference":"ok"}`,
		`{"kind":"void","at":"2026-11-13T03:00:00Z","workspace":"ws","key":{"source":"bank","series":"deal","base":"USD","quote":"KRW","date":"2026-11-10"},"number":2,"actor":"clerk","evidence":"doc","reason":"mistake"}`,
		`{"kind":"void_approval","at":"2026-11-13T03:00:00Z","workspace":"ws","key":{"source":"bank","series":"deal","base":"USD","quote":"KRW","date":"2026-11-10"},"number":2,"actor":"boss","reference":"ok"}`,
		`{"kind":"snapshot_prepare","at":"2026-11-13T03:00:00Z","workspace":"ws","id":"t","actor":"preparer","needs":[{"id":"n","purpose":"billing","source":"USD","target":"KRW","customer":"cust-1","contract":"con-1","date":"2026-11-06"}],"content":"` + contentOf(t, "t") + `"}`,
		`{"kind":"snapshot_release","at":"2026-11-13T03:00:00Z","workspace":"ws","id":"t","actor":"rel","reference":"ok"}`,
		`{"kind":"policy_withdrawal","at":"2026-11-13T03:00:00Z","workspace":"ws","id":"usd","number":1,"actor":"boss","reason":"mistake","marks":[{"workspace":"ws","snapshot":"t","mark":1}]}`,
		`{"kind":"snapshot_withdrawal","at":"2026-11-13T03:00:00Z","workspace":"ws","id":"t","actor":"boss","reason":"stopped"}`,
	}
	got := recorded.lines(t)
	if len(got) != len(want) {
		t.Fatalf("%d records:\n%s", len(got), strings.Join(got, "\n"))
	}
	for index := range want {
		if got[index] != want[index] {
			t.Errorf("record %d:\n got %s\nwant %s", index+1, got[index], want[index])
		}
	}
}

func contentOf(t testing.TB, id string) string {
	t.Helper()
	r, _, _ := pinnedHistory(t)
	snap, err := r.Snapshot("ws", id)
	if err != nil {
		t.Fatal(err)
	}
	return snap.ContentDigest
}

func TestAReplayReproducesTheRegistry(t *testing.T) {
	live, recorded, _ := pinnedHistory(t)
	lines := recorded.lines(t)
	again, err := restored(t, testLimits(), lines)
	if err != nil || !sameState(live, again) {
		t.Fatalf("replay: %v", err)
	}
	for cut := 0; cut <= len(lines); cut++ {
		if _, err := restored(t, testLimits(), lines[:cut]); err != nil {
			t.Errorf("a journal cut after %d records: %v", cut, err)
		}
	}
	if _, err := again.Prepare("ws", "u", "preparer", []Need{need("n", "USD", "KRW", "2026-11-06")}); err != nil {
		t.Fatalf("a write after the replay: %v", err)
	}
}

func TestACorruptedJournalIsRefused(t *testing.T) {
	_, recorded, _ := pinnedHistory(t)
	lines := recorded.lines(t)
	edit := func(index int, old, new string) []string {
		out := append([]string{}, lines...)
		if !strings.Contains(out[index], old) {
			t.Fatalf("record %d holds no %s", index+1, old)
		}
		out[index] = strings.Replace(out[index], old, new, 1)
		return out
	}
	without := func(index int) []string { return append(append([]string{}, lines[:index]...), lines[index+1:]...) }
	for name, changed := range map[string][]string{
		"a content digest":        edit(7, `"content":"`, `"content":"0`),
		"a mark number":           edit(9, `"mark":1`, `"mark":2`),
		"a missing mark":          edit(9, `,"marks":[{"workspace":"ws","snapshot":"s","mark":1}]`, ``),
		"an invented mark":        edit(11, `"reference":"ok"}`, `"reference":"ok","marks":[{"workspace":"ws","snapshot":"s","mark":2}]}`),
		"a stale list":            edit(10, `"changed":["n"]`, `"changed":["m"]`),
		"a stale mark":            edit(10, `"number":1`, `"number":2`),
		"a dropped approval":      without(3),
		"a repeated record":       append(append([]string{}, lines...), lines[len(lines)-1]),
		"an unknown kind":         edit(0, `"kind":"offset"`, `"kind":"settings"`),
		"no time":                 edit(0, `"at":"2023-12-01T03:00:00Z",`, ``),
		"an earlier time":         edit(8, `"at":"2026-11-13T03:00:00Z"`, `"at":"2023-11-13T03:00:00Z"`),
		"a time outside UTC":      edit(8, `"at":"2026-11-13T03:00:00Z"`, `"at":"2026-11-13T12:00:00+09:00"`),
		"no payload":              edit(2, `,"calendar":{`, `,"other":{`),
		"another workspace":       edit(8, `"workspace":"ws"`, `"workspace":"other"`),
		"a refused write":         edit(5, `"approvers":["boss","cfo"]`, `"approvers":["author"]`),
		"an offset out of bounds": edit(0, `"offset":540`, `"offset":900`),
	} {
		r, err := restored(t, testLimits(), changed)
		if !errors.Is(err, ErrJournal) {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !r.Failed() {
			t.Errorf("%s: the registry is not failed", name)
		}
		if _, err := r.RecordObservation("ws", ObservationInput{Key: key("JPY", "KRW", "2026-11-10"), Revision: 1, Unit: 1, Value: "9", Origin: OriginManual, Evidence: "doc", Recorder: "clerk"}); !errors.Is(err, ErrJournal) {
			t.Errorf("%s: a write after a refused replay: %v", name, err)
		}
	}
	used, _, _ := pinnedHistory(t)
	if err := used.Restore(nil, &tape{}); kind(err) != "conflict" {
		t.Errorf("a restore into a used registry: %v", err)
	}
	unrecorded, _ := NewRegistry(testProfile(t), testLimits(), func() time.Time { return setup })
	if err := unrecorded.SetOffset(60); err != nil {
		t.Fatal(err)
	}
	if err := unrecorded.Restore(nil, &tape{}); kind(err) != "conflict" {
		t.Errorf("a restore after an unrecorded write: %v", err)
	}
	fresh, _ := NewRegistry(testProfile(t), testLimits(), func() time.Time { return setup })
	if err := fresh.Restore(nil, nil); kind(err) != "invalid" {
		t.Errorf("no recorder: %v", err)
	}
}

func TestAFailedRecordStopsTheRegistry(t *testing.T) {
	r, recorded := recording(t, testLimits(), func() time.Time { return setup })
	k := key("USD", "KRW", "2026-11-10")
	in := ObservationInput{Key: k, Revision: 1, Unit: 1, Value: "1350", Origin: OriginManual, Evidence: "doc", Recorder: "clerk"}
	recorded.fail = ErrNotRecorded
	if _, err := r.RecordObservation("ws", in); !errors.Is(err, ErrNotRecorded) || r.Failed() {
		t.Fatalf("a refused record: %v %v", err, r.Failed())
	}
	if _, err := r.Observation("ws", k); kind(err) != "not_found" {
		t.Fatalf("a refused record changed the registry: %v", err)
	}
	recorded.fail = errors.New("the disk is full")
	if _, err := r.RecordObservation("ws", in); !errors.Is(err, ErrJournal) || !r.Failed() {
		t.Fatalf("a failed record: %v", err)
	}
	recorded.fail = nil
	if _, err := r.RecordObservation("ws", in); !errors.Is(err, ErrJournal) {
		t.Fatalf("a write after a failure: %v", err)
	}
	if err := r.SetOffset(60); !errors.Is(err, ErrJournal) {
		t.Fatalf("a setting after a failure: %v", err)
	}
	if len(recorded.ops) != 0 {
		t.Fatalf("records: %d", len(recorded.ops))
	}
}

func TestStaleNeedsTheMarkAndTheChangesOfARecheck(t *testing.T) {
	r := usdWorld(t)
	prepare(t, r, "s", need("n", "USD", "KRW", "2026-11-10"), need("m", "USD", "KRW", "2026-11-12"))
	manual(t, r, key("USD", "KRW", "2026-11-10"), 2, 1, "1360")
	feed(t, r, key("USD", "KRW", "2026-11-11"), 1, 1, "1351")
	feed(t, r, key("USD", "KRW", "2026-11-12"), 1, 1, "1352")
	for name, c := range map[string]struct {
		mark    int
		changed []string
		want    string
	}{
		"an older mark":   {1, []string{"n", "m"}, "conflict"},
		"a newer mark":    {3, []string{"n", "m"}, "conflict"},
		"fewer changes":   {2, []string{"n"}, "rejected"},
		"another order":   {2, []string{"m", "n"}, "rejected"},
		"no mark":         {0, []string{"n"}, "invalid"},
		"an unknown need": {2, []string{"x"}, "not_found"},
	} {
		if _, err := r.MarkStale("ws", "s", c.mark, c.changed); kind(err) != c.want {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := r.MarkStale("ws", "s", 2, []string{"n", "m"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.MarkStale("ws", "s", 1, []string{"n", "m"}); kind(err) != "conflict" {
		t.Errorf("a repeat with another mark: %v", err)
	}
}
