package contracts

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"
)

type tape struct {
	lines [][]byte
	fail  bool
}

func (m *tape) Record(op Op) error {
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

func decodeOp(t testing.TB, line []byte) Op {
	t.Helper()
	var op Op
	decoder := json.NewDecoder(bytes.NewReader(line))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&op); err != nil {
		t.Fatalf("%s: %v", line, err)
	}
	return op
}

func (m *tape) ops(t testing.TB) []Op {
	t.Helper()
	ops := []Op{}
	for _, line := range m.lines {
		ops = append(ops, decodeOp(t, line))
	}
	return ops
}

func recorded(t testing.TB, limits Limits) (book, *tape) {
	t.Helper()
	b := unrestored(t, limits)
	journal := &tape{}
	if err := b.r.Restore(nil, journal); err != nil {
		t.Fatal(err)
	}
	return b, journal
}

func restored(t testing.TB, limits Limits, ops []Op) (*Registry, error) {
	t.Helper()
	registry, err := NewRegistry(limits, func() time.Time { return time.Date(2031, 1, 1, 0, 0, 0, 0, time.UTC) })
	if err != nil {
		t.Fatal(err)
	}
	return registry, registry.Restore(ops, discard{})
}

func sampleHistory(t testing.TB) (book, *tape) {
	t.Helper()
	b, journal := recorded(t, testLimits)
	grace := policyWith(func(p *Policy) { p.GraceDays = 0 })
	steps := []error{
		second(b.r.Amend("w1", "c1", 0, "w-start", nil, evs(t, "a start 2026-06-10 1 term=2027-06-01"), "", &grace)),
		second(b.r.SetPolicy("w1", "c1", 1, "w-policy", policyWith(func(p *Policy) { p.From, p.Cycle, p.GraceDays = day(t, "2027-01-01"), Quarterly, 30 }), day(t, "2026-12-03"))),
		second(b.r.Amend("w1", "c1", 2, "w-end", nil, evs(t, "e end 2027-02-01"), "", nil)),
		second(b.r.Amend("w1", "c1", 3, "w-again", []string{"e"}, evs(t, "b renew 2027-03-01 term=2027-05-01"), ContractContinues, nil)),
		second(b.r.Amend("w1", "c1", 4, "w-end-2", nil, evs(t, "f end 2027-04-01"), "", nil)),
		second(b.r.RecordEvidence("w1", "c1", 5, "w-gap", Evidence{Kind: Missing, Reason: SourceUnavailable, OwnerID: "owner-7", FollowUp: "task-9"})),
		second(b.r.RecordEvidence("w1", "c1", 6, "w-proof", Evidence{Kind: Secured, Reference: "evidence-1", CoveredUntil: day(t, "2027-04-01"), Resolves: []string{"w-gap"}})),
		second(b.r.Settle("w1", "c1", 7, "w-settle", day(t, "2027-05-01"))),
		second(b.r.Reopen("w1", "c1", 8, "w-reopen", LateCredit)),
		second(b.r.Amend("w1", "c2", 0, "w-future", nil, evs(t, "a start 2027-01-01 2"), "", &testPolicy)),
		second(b.r.Void("w1", "c2", 1, "w-void", day(t, "2026-12-03"))),
	}
	for index, err := range steps {
		if err != nil {
			t.Fatalf("step %d: %v", index+1, err)
		}
	}
	return b, journal
}

func second[T any](_ T, err error) error { return err }

func TestDayText(t *testing.T) {
	for _, c := range []struct {
		text string
		want Day
	}{
		{"", Day{}},
		{"0001-01-01", day(t, "1-1-1")},
		{"2026-12-03", day(t, "2026-12-03")},
		{"2028-02-29", day(t, "2028-02-29")},
		{"9999-12-31", day(t, "9999-12-31")},
	} {
		var got Day
		if err := got.UnmarshalText([]byte(c.text)); err != nil || got != c.want {
			t.Errorf("%q decodes as %v %v", c.text, got, err)
		}
		if text, err := c.want.MarshalText(); err != nil || string(text) != c.text {
			t.Errorf("%v encodes as %q %v", c.want, text, err)
		}
	}
	for _, text := range []string{"0000-01-01", "10000-01-01", "2026-1-01", "2026-01-1", "2026-02-29", "2026-13-01", "2026-00-10", "2026-04-31", " 2026-01-01", "2026-01-01 ", "2026/01/01", "20260101", "2026-01-01T00:00:00Z", "null", "+2026-01-01"} {
		held := day(t, "2026-12-03")
		if err := held.UnmarshalText([]byte(text)); !errors.Is(err, ErrInvalid) || held != day(t, "2026-12-03") {
			t.Errorf("%q decodes as %v %v", text, held, err)
		}
	}
	if _, err := (Day{n: -1}).MarshalText(); !errors.Is(err, ErrInvalid) {
		t.Errorf("a day before the first: %v", err)
	}
	var zero struct {
		Day Day `json:"day"`
	}
	if data, _ := json.Marshal(zero); string(data) != `{"day":""}` {
		t.Errorf("the zero day encodes as %s", data)
	}
	random := rand.New(rand.NewSource(1792))
	for round := 0; round < 20000; round++ {
		made := Day{n: int32(1 + random.Int63n(lastDay))}
		data, err := json.Marshal(made)
		var back Day
		if err != nil || json.Unmarshal(data, &back) != nil || back != made || string(data) != `"`+made.String()+`"` {
			t.Fatalf("%v encodes as %s and decodes as %v", made, data, back)
		}
	}
}

func TestWritesAreRecordedOnceBeforeTheyApply(t *testing.T) {
	b, journal := recorded(t, testLimits)
	b.want("the start", b.amend("", nil, "a start 2026-06-01 1"), nil)
	b.want("a refused batch", b.amend("", nil, "b resume 2026-06-02"), ErrRejected)
	if _, err := b.r.Amend("w1", "c1", 0, "write-1", nil, evs(t, "a start 2026-06-01 1"), "", &testPolicy); err != nil {
		t.Fatal(err)
	}
	b.want("a refused settle", b.settle("2026-07-01"), ErrState)
	if len(journal.lines) != 1 {
		t.Fatalf("a refusal or a repeat was recorded: %d records", len(journal.lines))
	}
	op := decodeOp(t, journal.lines[0])
	records, _ := b.r.Records("w1", "c1")
	if op.Workspace != "w1" || op.Contract != "c1" || !sameRecord(records[0], op.Record) {
		t.Errorf("the recorded write %+v; stored %+v", op, records[0])
	}
	journal.fail = true
	version, _ := b.r.QueryVersion("w1")
	b.want("a write the journal refuses", b.amend("", nil, "b suspend 2026-06-05"), ErrJournal)
	if b.sequence() != 1 || b.life(1) != "a start 2026-06-01 1; " || !b.r.Failed() {
		t.Errorf("a write that was not recorded applied: %d %q %v", b.sequence(), b.life(1), b.r.Failed())
	}
	if after, _ := b.r.QueryVersion("w1"); after != version {
		t.Errorf("the query version moved from %d to %d", version, after)
	}
	journal.fail = false
	for name, err := range map[string]error{
		"a later batch":      b.amend("", nil, "b suspend 2026-06-05"),
		"a repeat":           second(b.r.Amend("w1", "c1", 0, "write-1", nil, evs(t, "a start 2026-06-01 1"), "", &testPolicy)),
		"evidence":           b.missing("gap", NotAttempted),
		"a policy":           second(b.r.SetPolicy("w1", "c1", 1, "p", policyWith(func(p *Policy) { p.From = day(t, "2027-01-01") }), day(t, "2026-12-03"))),
		"a void":             second(b.r.Void("w1", "c1", 1, "v", day(t, "2026-05-01"))),
		"another contract":   second(b.r.Amend("w1", "c2", 0, "x", nil, evs(t, "a start 2026-06-01 1"), "", &testPolicy)),
		"restore after fail": b.r.Restore(nil, journal),
	} {
		if !errors.Is(err, ErrJournal) && !(name == "restore after fail" && errors.Is(err, ErrConflict)) {
			t.Errorf("%s after a failed append: %v", name, err)
		}
	}
	if len(journal.lines) != 1 {
		t.Errorf("a failed registry recorded %d records", len(journal.lines))
	}
	if events, err := b.r.Lifecycle("w1", "c1", 1); err != nil || len(events) != 1 {
		t.Errorf("reads after a failed append: %v %v", events, err)
	}
	for _, kind := range []string{"evidence", "settle", "reopen", "policy", "void", "first"} {
		one, journal := recorded(t, testLimits)
		one.want("an ended contract", one.amend("", nil, "a start 2027-01-01 1", "e end 2027-02-01"), nil)
		if kind == "settle" || kind == "reopen" {
			one.want("secured", one.secured("2027-02-01"), nil)
		}
		if kind == "reopen" {
			one.want("settled", one.settle("2027-02-01"), nil)
		}
		journal.fail = true
		before, _ := one.r.Records("w1", "c1")
		var err error
		switch kind {
		case "evidence":
			err = one.missing("gap", NotAttempted)
		case "settle":
			err = one.settle("2027-02-01")
		case "reopen":
			err = one.reopen(LateSource)
		case "policy":
			_, err = one.r.SetPolicy("w1", "c1", one.sequence(), "p", policyWith(func(p *Policy) { p.From = day(t, "2027-01-01") }), day(t, "2026-12-03"))
		case "void":
			_, err = one.r.Void("w1", "c1", one.sequence(), "v", day(t, "2026-12-03"))
		case "first":
			_, err = one.r.Amend("w1", "c9", 0, "x", nil, evs(t, "a start 2027-01-01 1"), "", &testPolicy)
		}
		after, _ := one.r.Records("w1", "c1")
		policies, _ := one.r.Policies("w1", "c1", one.sequence())
		if !errors.Is(err, ErrJournal) || len(after) != len(before) || one.life(one.sequence()) != "a start 2027-01-01 1; e end 2027-02-01 0; " || len(policies) != 1 {
			t.Errorf("%s with a failing journal: %v %d %q %d", kind, err, len(after), one.life(one.sequence()), len(policies))
		}
		if _, err := one.r.Sequence("w1", "c9"); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: a contract was created without a record", kind)
		}
	}
}

func TestRestoreReplaysTheRecordedTimeAndToday(t *testing.T) {
	b, journal := sampleHistory(t)
	ops := journal.ops(t)
	registry, err := restored(t, testLimits, ops)
	if err != nil {
		t.Fatal(err)
	}
	for _, contract := range []string{"c1", "c2"} {
		live, _ := b.r.Records("w1", contract)
		back, _ := registry.Records("w1", contract)
		if len(live) != len(back) {
			t.Fatalf("%s: %d records restored of %d", contract, len(back), len(live))
		}
		for index := range live {
			if !sameRecord(live[index], back[index]) || back[index].At.Year() != 2026 {
				t.Errorf("%s record %d restored as %+v; stored %+v", contract, index+1, back[index], live[index])
			}
		}
	}
	later := []Op{}
	for _, op := range ops {
		op.Record.At = time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
		later = append(later, op)
	}
	if _, err := restored(t, testLimits, later); err != nil {
		t.Errorf("a void and a policy version replay with their recorded today, not the replay time: %v", err)
	}
	if _, err := restored(t, testLimits, nil); err != nil {
		t.Errorf("an empty journal: %v", err)
	}
	next, err := NewRegistry(testLimits, func() time.Time { return time.Date(2027, 6, 1, 8, 0, 0, 0, time.FixedZone("x", 3600)) })
	if err != nil {
		t.Fatal(err)
	}
	more := &tape{}
	if err := next.Restore(ops, more); err != nil {
		t.Fatal(err)
	}
	if _, err := next.RecordEvidence("w1", "c1", 9, "w-proof-2", Evidence{Kind: Secured, Reference: "evidence-2", CoveredUntil: day(t, "2027-04-01")}); err != nil {
		t.Fatal(err)
	}
	if len(more.lines) != 1 || decodeOp(t, more.lines[0]).Record.Sequence != 10 || !decodeOp(t, more.lines[0]).Record.At.Equal(time.Date(2027, 6, 1, 7, 0, 0, 0, time.UTC)) ||
		!strings.Contains(string(more.lines[0]), `"at":"2027-06-01T07:00:00Z"`) {
		t.Errorf("a write after the restore records %s", more.lines)
	}
}

func TestRestoreRefusesARecordThatDoesNotReplay(t *testing.T) {
	_, journal := sampleHistory(t)
	ops := journal.ops(t)
	edited := func(index int, change func(*Op)) []Op {
		copied := append([]Op(nil), ops...)
		op := copied[index]
		op.Record = copyRecord(op.Record)
		change(&op)
		copied[index] = op
		return copied
	}
	for _, c := range []struct {
		name string
		ops  []Op
	}{
		{"no time", edited(1, func(op *Op) { op.Record.At = time.Time{} })},
		{"no sequence", edited(0, func(op *Op) { op.Record.Sequence = 0 })},
		{"a sequence gap", edited(1, func(op *Op) { op.Record.Sequence = 3 })},
		{"an unknown kind", edited(1, func(op *Op) { op.Record.Kind = "rename" })},
		{"a batch that carries a settle day", edited(2, func(op *Op) { op.Record.AsOf = day(t, "2027-01-01") })},
		{"a batch that carries today", edited(2, func(op *Op) { op.Record.Today = day(t, "2027-01-01") })},
		{"a void that carries an event", edited(10, func(op *Op) { op.Record.Events = evs(t, "z end 2027-02-01") })},
		{"a settle that carries a policy", edited(7, func(op *Op) { op.Record.Policy = &testPolicy })},
		{"another settlement state", edited(2, func(op *Op) { op.Record.State = NoSettlement })},
		{"a policy record without a policy", edited(1, func(op *Op) { op.Record.Policy = nil })},
		{"a policy record without today", edited(1, func(op *Op) { op.Record.Today = Day{} })},
		{"a first batch without a policy", edited(0, func(op *Op) { op.Record.Policy = nil })},
		{"a later batch with a policy", edited(2, func(op *Op) { op.Record.Policy = &testPolicy })},
		{"a first batch with a zero policy", edited(0, func(op *Op) { op.Record.Policy = &Policy{} })},
		{"a void on the start day", edited(10, func(op *Op) { op.Record.Today = day(t, "2027-01-01") })},
		{"a policy version before its today", edited(1, func(op *Op) { op.Record.Today = day(t, "2027-01-02") })},
		{"a settle before the grace day", edited(7, func(op *Op) { op.Record.AsOf = day(t, "2027-04-30") })},
		{"a record of another workspace", edited(1, func(op *Op) { op.Workspace = "w2" })},
		{"evidence before the contract", append([]Op{ops[5]}, ops...)},
		{"a repeated record", append(append([]Op(nil), ops[:2]...), ops[1:]...)},
		{"records out of order", append([]Op{ops[1], ops[0]}, ops[2:]...)},
		{"a write ID reused", edited(2, func(op *Op) { op.Record.Write = "w-policy" })},
	} {
		registry, err := restored(t, testLimits, c.ops)
		if !errors.Is(err, ErrJournal) || !registry.Failed() {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if _, err := registry.Amend("w9", "c9", 0, "x", nil, evs(t, "a start 2027-01-01 1"), "", &testPolicy); !errors.Is(err, ErrJournal) {
			t.Errorf("%s: a write after a failed restore: %v", c.name, err)
		}
	}
	for _, c := range []struct {
		name   string
		limits Limits
		limit  string
	}{
		{"fewer workspaces", Limits{Workspaces: 1, Contracts: 3, Writes: 60, Reserve: 2, Batch: 6}, LimitWorkspaces},
		{"fewer contracts", Limits{Workspaces: 2, Contracts: 1, Writes: 60, Reserve: 2, Batch: 6}, LimitContracts},
		{"fewer writes", Limits{Workspaces: 2, Contracts: 3, Writes: 7, Reserve: 1, Batch: 6}, LimitWrites},
		{"smaller batches", Limits{Workspaces: 2, Contracts: 3, Writes: 60, Reserve: 2, Batch: 1}, LimitBatch},
	} {
		if c.name == "fewer workspaces" {
			other := append(append([]Op(nil), ops...), ops[9])
			other[len(other)-1].Workspace = "w2"
			if _, err := restored(t, testLimits, other); err != nil {
				t.Fatalf("a second workspace: %v", err)
			}
			_, err := restored(t, c.limits, other)
			var over *LimitError
			if !errors.As(err, &over) || over.Limit != c.limit {
				t.Errorf("%s: %v", c.name, err)
			}
			continue
		}
		registry, err := restored(t, c.limits, ops)
		var over *LimitError
		if !errors.As(err, &over) || !errors.Is(err, ErrJournal) || !registry.Failed() || over.Limit != c.limit {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	if _, err := restored(t, Limits{Workspaces: 1, Contracts: 2, Writes: 8, Reserve: 1, Batch: 2}, ops); err != nil {
		t.Errorf("the tightest limits that hold the history: %v", err)
	}
	used, _ := recorded(t, testLimits)
	if err := used.r.Restore(nil, nil); !errors.Is(err, ErrConflict) {
		t.Errorf("a second restore: %v", err)
	}
	early := unrestored(t, testLimits)
	early.want("a write before the restore", early.amend("", nil, "a start 2026-06-01 1"), ErrJournal)
	if err := early.r.Restore(nil, nil); !errors.Is(err, ErrInvalid) || early.r.Failed() {
		t.Errorf("a restore without a recorder: %v", err)
	}
	early.want("a write after a restore without a recorder", early.amend("", nil, "a start 2026-06-01 1"), ErrJournal)
	if err := early.r.Restore(ops[:1], discard{}); err != nil {
		t.Errorf("a restore after refused writes: %v", err)
	}
	if err := early.r.Restore(nil, discard{}); !errors.Is(err, ErrConflict) {
		t.Errorf("a restore into a registry that holds writes: %v", err)
	}
	var none *Registry
	if err := none.Restore(nil, nil); !errors.Is(err, ErrInvalid) || none.Failed() {
		t.Errorf("no registry: %v", err)
	}
	if err := (&Registry{}).Restore(nil, nil); !errors.Is(err, ErrInvalid) {
		t.Errorf("a registry that is not built: %v", err)
	}
}

type refusing struct {
	tape
	refuse bool
}

func (m *refusing) Record(op Op) error {
	if m.refuse {
		return fmt.Errorf("%w: too large", ErrNotRecorded)
	}
	return m.tape.Record(op)
}

func TestARecorderRefusalLeavesTheRegistryWorking(t *testing.T) {
	b := unrestored(t, testLimits)
	journal := &refusing{}
	if err := b.r.Restore(nil, journal); err != nil {
		t.Fatal(err)
	}
	b.want("the start", b.amend("", nil, "a start 2026-06-01 1"), nil)
	journal.refuse = true
	if err := b.amend("", nil, "b suspend 2026-07-01"); !errors.Is(err, ErrNotRecorded) || errors.Is(err, ErrJournal) || b.r.Failed() {
		t.Fatalf("a refused record: %v %v", err, b.r.Failed())
	}
	if b.sequence() != 1 || b.life(1) != "a start 2026-06-01 1; " {
		t.Errorf("a refused record changed the registry: %d %q", b.sequence(), b.life(1))
	}
	journal.refuse = false
	b.want("a write after a refusal", b.amend("", nil, "b suspend 2026-07-01"), nil)
	if len(journal.lines) != 2 || decodeOp(t, journal.lines[1]).Record.Sequence != 2 {
		t.Errorf("records after a refusal: %s", journal.lines)
	}
}

func TestOnlyTheReplayedRecordWritesDuringReplay(t *testing.T) {
	_, journal := sampleHistory(t)
	ops := journal.ops(t)
	registry, err := NewRegistry(testLimits, func() time.Time { return time.Date(2031, 1, 1, 0, 0, 0, 0, time.UTC) })
	if err != nil {
		t.Fatal(err)
	}
	registry.mu.Lock()
	registry.restored, registry.replaying = true, true
	registry.mu.Unlock()
	if _, err := registry.Amend("w1", "c1", 0, "w-start", nil, ops[0].Record.Events, "", ops[0].Record.Policy); !errors.Is(err, ErrJournal) {
		t.Errorf("a write during replay without a pending record: %v", err)
	}
	registry.mu.Lock()
	registry.pending = &ops[0]
	registry.mu.Unlock()
	if _, err := registry.Amend("w1", "c1", 0, "foreign", nil, ops[0].Record.Events, "", ops[0].Record.Policy); !errors.Is(err, ErrJournal) {
		t.Errorf("a foreign write during replay: %v", err)
	}
	if _, err := registry.Amend("w1", "c1", 0, "w-start", nil, ops[0].Record.Events, "", ops[0].Record.Policy); !errors.Is(err, ErrJournal) {
		t.Errorf("the pending record was not consumed by the foreign write: %v", err)
	}
	if _, err := registry.Sequence("w1", "c1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a write landed during replay: %v", err)
	}
}
