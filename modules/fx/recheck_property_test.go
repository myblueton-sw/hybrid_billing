package fx

import (
	"fmt"
	"math/rand"
	"sort"
	"testing"
	"time"
)

type machine struct {
	t       *testing.T
	random  *rand.Rand
	r       *Registry
	clock   *testClock
	ids     []string
	states  map[string]string
	marks   map[string]int
	keys    []Key
	places  []PolicyAttributes
	needs   map[string][]Need
	tally   map[string]int
	version map[string]int
	recent  Key
}

func (m *machine) at() time.Time {
	now := m.clock.read()
	if m.r.now.After(now) {
		return m.r.now
	}
	return now
}

func (m *machine) probe(id string, far bool) string {
	m.r.mu.Lock()
	defer m.r.mu.Unlock()
	s := m.r.workspaces["ws"]
	entries := []Entry{}
	for _, n := range s.snapshots[id].needs {
		local := localOf(m.at(), n)
		if far {
			local = farLocal
		}
		entry, _, err := (&resolver{r: m.r, s: s, local: local}).resolve(n)
		if err != nil {
			return "error " + err.Error()
		}
		entries = append(entries, entry)
	}
	return contentDigest("ws", entries)
}

func (m *machine) rateEntries(id string) []Entry {
	m.r.mu.Lock()
	defer m.r.mu.Unlock()
	s := m.r.workspaces["ws"]
	out := []Entry{}
	for index, n := range s.snapshots[id].needs {
		stored := s.snapshots[id].snapshot.Entries[index]
		if stored.Kind != EntryRate {
			continue
		}
		entry, _, _ := (&resolver{r: m.r, s: s, local: localOf(m.at(), n)}).resolve(n)
		out = append(out, stored, entry)
	}
	return out
}

func (m *machine) pick(list []string) string { return list[m.random.Intn(len(list))] }

func (m *machine) day(from string, span int) string {
	first, _ := parseDate(from)
	return dateText(first.AddDate(0, 0, m.random.Intn(span)))
}

func (m *machine) trigger() string {
	r, random := m.r, m.random
	k := m.keys[random.Intn(len(m.keys))]
	k.Date = m.day("2026-10-01", 51)
	if m.recent != (Key{}) && random.Intn(2) == 0 {
		k = m.recent
	}
	top := 0
	if views, err := r.Observation("ws", k); err == nil {
		top = len(views)
	}
	number := 1 + random.Intn(top+1)
	switch random.Intn(12) {
	case 0:
		m.recent = k
		r.RecordObservation("ws", ObservationInput{Key: k, Revision: top + 1, Unit: 1, Value: m.pick([]string{"1350", "905", "1450", "1351"}), Origin: OriginManual, Evidence: "doc", Recorder: "clerk"})
		return "observation"
	case 1:
		r.RecordObservationApproval("ws", k, number, "boss", "ok")
		return "observation approval"
	case 2:
		m.recent = k
		r.VoidObservation("ws", k, number, "clerk", "doc", "mistake")
		return "void"
	case 3:
		r.RecordVoidApproval("ws", k, number, "boss", "ok")
		return "void approval"
	case 4:
		attempts := 0
		if views, err := r.Attempts("ws", k); err == nil {
			attempts = len(views)
		}
		out := FetchOutcome{Key: k, Attempt: attempts + 1, Provider: "fxsim", Actor: "fx-fetch"}
		switch random.Intn(3) {
		case 0:
			out.Outcome, out.Failure = OutcomeFailed, FailureTimeout
		case 1:
			out.Outcome = OutcomeNotPublished
		default:
			out.Outcome, out.Unit, out.Value = OutcomeFetched, 1, m.pick([]string{"1350", "905", "1450"})
		}
		r.RecordFetchOutcome("ws", out)
		return "fetch " + out.Outcome
	case 5:
		view, _ := r.Calendar("ws", "kr")
		in := calendarInput(len(view.Revisions) + 1)
		in.Holidays = []string{m.day("2026-10-01", 51)}
		r.RecordCalendarRevision("ws", "kr", in)
		return "calendar"
	case 6:
		view, _ := r.Calendar("ws", "kr")
		r.RecordCalendarApproval("ws", "kr", len(view.Revisions), []string{"boss"}, "ok")
		return "calendar approval"
	case 7, 8:
		a := m.places[random.Intn(len(m.places))]
		id := fmt.Sprintf("%s-%s-%s-%s", a.Level, a.Key, a.Source, a.Target)
		v := m.randomVersion(m.version[id]+1, m.day("2026-11-13", 8))
		if _, err := r.RecordPolicyVersion("ws", id, a, v); err == nil {
			m.version[id]++
		}
		return "policy version"
	case 9:
		a := m.places[random.Intn(len(m.places))]
		id := fmt.Sprintf("%s-%s-%s-%s", a.Level, a.Key, a.Source, a.Target)
		r.RecordPolicyApproval("ws", id, 1+random.Intn(m.version[id]+1), Approvals{Approvers: []string{"boss"}, Reference: "ok"})
		return "policy approval"
	case 10:
		a := m.places[random.Intn(len(m.places))]
		id := fmt.Sprintf("%s-%s-%s-%s", a.Level, a.Key, a.Source, a.Target)
		r.WithdrawPolicyVersion("ws", id, 1+random.Intn(m.version[id]+1), "boss", "mistake")
		return "policy withdrawal"
	}
	if random.Intn(4) == 0 {
		r.SetOffset([]int{0, 540, -300}[random.Intn(3)])
		return "offset"
	}
	r.SetQuanta(map[string]string{"KRW": m.pick([]string{"1", "0.01"}), "USD": "1", "JPY": "1", "EUR": "1"})
	return "quanta"
}

func replayed(t *testing.T, live *Registry, limits Limits, recorded *tape, tally map[string]int) {
	t.Helper()
	lines := recorded.lines(t)
	again, err := restored(t, limits, lines)
	if err != nil {
		t.Fatalf("replay of %d records: %v", len(lines), err)
	}
	if !sameState(live, again) {
		t.Fatalf("the replay of %d records differs from the live registry", len(lines))
	}
	last := map[string]int{}
	for _, op := range decoded(t, lines) {
		tally["record "+op.Kind]++
		if len(op.Marks) > 0 {
			tally["record marks"]++
		}
		for _, m := range op.Marks {
			if m.Mark != last[m.Snapshot]+1 {
				t.Fatalf("snapshot %s marked %d after %d", m.Snapshot, m.Mark, last[m.Snapshot])
			}
			last[m.Snapshot] = m.Mark
		}
	}
	live.mu.Lock()
	defer live.mu.Unlock()
	for id, st := range live.workspaces["ws"].snapshots {
		if st.snapshot.Mark != last[id] {
			t.Fatalf("snapshot %s holds mark %d, the journal %d", id, st.snapshot.Mark, last[id])
		}
	}
}

func (m *machine) randomVersion(number int, effective string) VersionInput {
	v := pricing(VersionInput{Version: number, Effective: effective, Author: "author", RateSource: "bank", Series: "deal", Construction: ConstructionDirect})
	switch m.random.Intn(5) {
	case 0:
		v.Method, v.Rule = MethodDated, RuleHold
	case 1:
		v.Method, v.Rule, v.MaxDays = MethodDated, RulePreviousRecorded, 1+m.random.Intn(4)
	case 2:
		v.Method, v.Rule, v.MaxDays, v.Calendar = MethodDated, RulePreviousBusinessDay, 1+m.random.Intn(4), "kr"
	case 3:
		v.Method, v.Month, v.Averaging, v.LeastDays = MethodMonthlyAverage, MonthPrevious, Averaging, 1+m.random.Intn(5)
	default:
		v.Method, v.Month, v.Averaging, v.Calendar = MethodMonthlyAverage, MonthPrevious, AveragingBusinessDays, "kr"
	}
	return v
}

func (m *machine) transition() string {
	r, random := m.r, m.random
	id := m.ids[random.Intn(len(m.ids))]
	was := m.states[id]
	switch random.Intn(4) {
	case 0:
		same := m.probe(id, false) == m.contentOf(id)
		_, err := r.ReleaseSnapshot("ws", id, "rel", "ok")
		want := "rejected"
		if was == SnapshotReleased || was == SnapshotPrepared && same {
			want, m.states[id] = "ok", SnapshotReleased
		}
		if kind(err) != want {
			m.t.Fatalf("release of %s %s: %v, the model %s", was, id, err, want)
		}
		return "release"
	case 1:
		if random.Intn(3) == 0 {
			if _, err := r.WithdrawSnapshot("ws", id, "boss", "stopped"); err != nil {
				m.t.Fatalf("withdraw %s: %v", id, err)
			}
			m.states[id] = SnapshotWithdrawn
		}
		return "withdraw"
	case 2:
		_, err := r.Convert("ws", id, []Line{line("a", "n0", "1", m.needs[id][0].Source, StateSource)})
		if (err == nil) != (was == SnapshotReleased) || (err != nil && kind(err) != "rejected") {
			m.t.Fatalf("convert of %s %s: %v", was, id, err)
		}
		return "convert"
	}
	check, err := r.Recheck("ws", id)
	if was != SnapshotRecheckPending {
		if kind(err) != "rejected" {
			m.t.Fatalf("recheck of %s %s: %v", was, id, err)
		}
		return "recheck refused"
	}
	if err != nil || check.Mark != m.marks[id] || (len(check.Changed) == 0) != (m.probe(id, false) == m.contentOf(id)) {
		m.t.Fatalf("recheck of %s: %v %+v, mark %d", id, err, check, m.marks[id])
	}
	if len(check.Changed) == 0 {
		if _, err := r.ClearRecheck("ws", id, check.Mark); err != nil {
			m.t.Fatalf("clear %s: %v", id, err)
		}
		m.states[id] = SnapshotReleased
		return "clear"
	}
	if _, err := r.MarkStale("ws", id, check.Mark, check.Changed); err != nil {
		m.t.Fatalf("stale %s: %v", id, err)
	}
	m.states[id] = SnapshotStale
	return "stale"
}

func (m *machine) contentOf(id string) string {
	snap, _ := m.r.Snapshot("ws", id)
	return snap.ContentDigest
}

func (m *machine) step() {
	before, prior := map[string][2]string{}, map[string]string{}
	for _, id := range m.ids {
		before[id], prior[id] = [2]string{m.probe(id, false), m.probe(id, true)}, m.states[id]
	}
	var name string
	moved := false
	switch choice := m.random.Intn(10); {
	case choice < 6:
		name = m.trigger()
	case choice < 9:
		name, moved = m.transition(), true
	default:
		m.clock.set(m.clock.read().Add(time.Duration(m.random.Intn(72)) * time.Hour))
		name = "time"
	}
	m.tally[name]++
	for _, id := range m.ids {
		snap, _ := m.r.Snapshot("ws", id)
		was := prior[id]
		watched := was == SnapshotReleased || was == SnapshotRecheckPending
		changed := before[id] != [2]string{m.probe(id, false), m.probe(id, true)}
		switch {
		case moved:
			if snap.State != m.states[id] || snap.Mark != m.marks[id] {
				m.t.Fatalf("%s left %s in %s mark %d, the model %s mark %d", name, id, snap.State, snap.Mark, m.states[id], m.marks[id])
			}
		case name == "time" || !watched:
			if snap.State != was || snap.Mark != m.marks[id] {
				m.t.Fatalf("%s moved %s from %s to %s", name, id, was, snap.State)
			}
		case snap.Mark == m.marks[id]+1 && snap.State == SnapshotRecheckPending:
			m.states[id], m.marks[id] = SnapshotRecheckPending, snap.Mark
			m.tally["marked"]++
			if !changed {
				m.tally["marked without a change"]++
			}
		case snap.Mark != m.marks[id] || snap.State != was:
			m.t.Fatalf("%s left %s in %s mark %d, the model %s mark %d", name, id, snap.State, snap.Mark, was, m.marks[id])
		case changed && was == SnapshotReleased:
			m.t.Fatalf("%s changed the resolution of %s without a mark", name, id)
		}
		if snap.State == SnapshotReleased {
			rated := m.rateEntries(id)
			for index := 0; index < len(rated); index += 2 {
				if contentDigest("ws", rated[index:index+1]) != contentDigest("ws", rated[index+1:index+2]) {
					m.t.Fatalf("after %s the released %s converts at a superseded rate", name, id)
				}
			}
		}
	}
}

func TestSnapshotStatesAgainstAModelAndMarksAgainstReResolution(t *testing.T) {
	random := rand.New(rand.NewSource(2097))
	tally := map[string]int{}
	for round := 0; round < 120; round++ {
		limits := testLimits()
		limits.Keys, limits.Revisions, limits.Policies, limits.Versions, limits.Snapshots, limits.Attempts = 1000, 20, 40, 40, 40, 20
		clock := &testClock{now: setup}
		r, recorded := recording(t, limits, clock.read)
		r.SetQuanta(map[string]string{"KRW": "1", "USD": "1", "JPY": "1", "EUR": "1"})
		m := &machine{t: t, random: random, r: r, clock: clock, states: map[string]string{}, marks: map[string]int{}, needs: map[string][]Need{}, tally: tally, version: map[string]int{}}
		recordCalendar(t, r, "kr", calendarInput(1), "boss")
		pairs := [][2]string{{"USD", "KRW"}, {"JPY", "KRW"}}
		for _, pair := range pairs {
			m.keys = append(m.keys, Key{Source: "bank", Series: "deal", Base: pair[0], Quote: pair[1]})
			for _, level := range [][2]string{{LevelCustomer, "cust-1"}, {LevelContract, "con-1"}, {LevelContract, "con-2"}, {LevelMSP, ""}} {
				m.places = append(m.places, PolicyAttributes{Level: level[0], Key: level[1], Purpose: "billing", Source: pair[0], Target: pair[1]})
			}
		}
		for _, a := range m.places {
			if random.Intn(3) == 0 {
				continue
			}
			id := fmt.Sprintf("%s-%s-%s-%s", a.Level, a.Key, a.Source, a.Target)
			v := m.randomVersion(1, "2026-01-01")
			if a.Level == LevelContract && random.Intn(3) == 0 {
				v = VersionInput{Version: 1, Effective: "2026-01-01", Author: "author", Method: MethodDefaultAllowed}
			}
			asOfSetup(r, func() {
				if _, err := r.RecordPolicyVersion("ws", id, a, v); err != nil {
					t.Fatalf("policy %s: %v", id, err)
				}
			})
			m.version[id] = 1
			if random.Intn(5) != 0 {
				approveVersion(t, r, id, 1)
			}
		}
		for _, k := range m.keys {
			for day := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC); day.Before(time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)); day = day.AddDate(0, 0, 1) {
				if random.Intn(5) != 0 {
					k.Date = dateText(day)
					feed(t, r, k, 1, 1, m.pick([]string{"1350", "905", "1450"}))
				}
			}
		}
		clock.set(start)
		for index := 0; index < 6; index++ {
			id := fmt.Sprintf("s%d", index)
			needs := []Need{}
			for count := 1 + random.Intn(3); count > 0; count-- {
				pair := pairs[random.Intn(len(pairs))]
				needs = append(needs, Need{ID: fmt.Sprintf("n%d", len(needs)), Purpose: "billing", Source: pair[0], Target: pair[1], Customer: m.pick([]string{"cust-1", "cust-2"}),
					Contract: m.pick([]string{"con-1", "con-2"}), Date: m.day("2026-10-25", 27)})
			}
			if _, err := r.Prepare("ws", id, "preparer", needs); err != nil {
				t.Fatal(err)
			}
			m.ids, m.needs[id], m.states[id] = append(m.ids, id), needs, SnapshotPrepared
			if random.Intn(4) != 0 {
				if _, err := r.ReleaseSnapshot("ws", id, "rel", "ok"); err != nil {
					t.Fatal(err)
				}
				m.states[id] = SnapshotReleased
			}
		}
		middle := random.Intn(60)
		for step := 0; step < 60; step++ {
			if step == middle {
				replayed(t, r, limits, recorded, tally)
			}
			m.step()
		}
		replayed(t, r, limits, recorded, tally)
	}
	names := []string{}
	for name, count := range tally {
		names = append(names, fmt.Sprintf("%s=%d", name, count))
	}
	sort.Strings(names)
	t.Log(names)
	for _, name := range []string{"observation", "observation approval", "void", "void approval", "fetch failed", "fetch fetched", "fetch not_published", "calendar", "calendar approval",
		"policy version", "policy approval", "policy withdrawal", "quanta", "offset",
		"record " + OpObservation, "record " + OpObservationApproval, "record " + OpVoid, "record " + OpVoidApproval, "record " + OpFetchOutcome,
		"record " + OpCalendarRevision, "record " + OpCalendarApproval, "record " + OpPolicyVersion, "record " + OpPolicyApproval, "record " + OpPolicyWithdrawal,
		"record " + OpSnapshotPrepare, "record " + OpSnapshotRelease, "record " + OpSnapshotWithdrawal, "record " + OpRecheckClear, "record " + OpSnapshotStale,
		"record " + OpQuanta, "record " + OpOffset, "record marks", "release", "withdraw", "convert", "clear", "stale", "recheck refused", "time", "marked"} {
		if tally[name] < 20 {
			t.Errorf("%s reached %d times", name, tally[name])
		}
	}
}
