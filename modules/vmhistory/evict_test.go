package vmhistory

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"
)

const retained = 30 * day

func evictScene(t *testing.T, days int) *scene {
	s := newScene(t)
	s.energyHost("host", "8", days, pulse)
	s.seal(days, "host")
	return s
}

func stepElevenOnly(t *testing.T) {
	evictUnclaimed = true
	t.Cleanup(func() { evictUnclaimed = false })
}

func (s *scene) evict(retention time.Duration) Evicted {
	s.t.Helper()
	out, err := s.r.Evict("ws1", retention)
	if err != nil {
		s.t.Fatalf("evict: %v", err)
	}
	return out
}

func (s *scene) usesAnswer(answer UseAnswer) *usesPort {
	port := &usesPort{answer: answer}
	ports := s.ports()
	ports.Uses = port
	s.r.Wire(ports)
	return port
}

func dayPrint(view DayView) string {
	out := view
	out.Result = copyResult(view.Result)
	out.Result.Sequence, out.Result.Change = 0, 0
	if view.Frozen != nil {
		frozen := copyResult(*view.Frozen)
		frozen.Sequence, frozen.Change = 0, 0
		out.Frozen = &frozen
	}
	data, _ := json.Marshal(out)
	return string(data)
}

func (s *scene) dayPrints(asset string, first, last int) []string {
	s.t.Helper()
	var out []string
	for _, view := range s.days(asset, dayText(first), dayText(last)) {
		out = append(out, dayPrint(view))
	}
	return out
}

const interior = (daySeconds-2*3600)/300 - 1

func TestEvictionRemovesTheRawReadingsInsideASettledDayAndLeavesATombstone(t *testing.T) {
	stepElevenOnly(t)
	s := evictScene(t, 4)
	beforeDays := s.dayPrints("host", 0, 3)
	held, _ := s.r.Held("ws1")
	s.clock.advance(retained - time.Second)
	if out := s.evict(retained); out != (Evicted{}) {
		t.Fatalf("a day is evicted before its approval is older than the retention: %+v", out)
	}
	s.clock.advance(time.Second)
	out := s.evict(retained)
	if out.Days != 4 || out.Readings != 4*interior {
		t.Fatalf("%+v, want 4 days and %d readings", out, 4*interior)
	}
	after, _ := s.r.Held("ws1")
	if after.Readings != held.Readings-int64(out.Readings) {
		t.Fatalf("held readings %d then %d", held.Readings, after.Readings)
	}
	stones, err := s.r.Evictions("ws1", "vc-1", "host")
	if err != nil || len(stones) != 4 || stones[1].Day.Aggregate != "host-d1" || !stones[1].Day.From.Equal(october.Add(day)) || stones[1].Day.Readings != interior || len(stones[1].Day.Digest) != 64 || !stones[1].Evicted.Equal(s.clock.at) {
		t.Fatalf("%+v %v", stones, err)
	}
	for n, view := range s.days("host", dayText(0), dayText(3)) {
		if view.Standing != RawEvicted || view.Frozen == nil || view.Result.Energy.Result != Incomplete || view.Result.Energy.Joules != "" || dayPrint(DayView{Result: *view.Frozen}) == beforeDays[n] {
			t.Fatalf("day %d after eviction: %+v", n, view)
		}
		var was DayView
		if json.Unmarshal([]byte(beforeDays[n]), &was) != nil || printOf(*view.Frozen) != printOf(was.Result) {
			t.Fatalf("day %d: the frozen result changed", n)
		}
	}
	if got := s.usage("host", october.Add(day), october.Add(day+time.Hour)); !slices.Contains(got.Energy.Reasons, RawEvicted) || got.Energy.Result != Incomplete {
		t.Fatalf("a raw read over an evicted day: %s", en(got))
	}
	if again := s.evict(retained); again != (Evicted{}) {
		t.Fatalf("a second eviction: %+v", again)
	}
	inside := Reading{At: october.Add(day + 6*time.Hour), Value: "1", Generation: 1, Revision: 2, Origins: delivery()}
	wantErr(t, second(s.r.PutReadings("ws1", "vc-1", "host-e", []Reading{inside})), ErrEvicted, "a reading inside an evicted day")
	edge := alter(inside, func(r *Reading) { r.At, r.Revision = october.Add(day), 1 })
	wantErr(t, second(s.r.PutReadings("ws1", "vc-1", "host-e", []Reading{edge})), ErrEvicted, "a repeat of a kept reading on an evicted day's edge")
	wantErr(t, second(s.r.VoidReading("ws1", "vc-1", "host-e", inside.At, 1, ByOperator)), ErrEvicted, "voiding an evicted reading")
	wantErr(t, second(s.r.ProposeAggregate("ws1", "vc-1", "host-d1-r2", "host", dayText(1), "alice")), ErrEvicted, "a new revision of an evicted day")
	wantErr(t, second(s.r.RecordAttribution("ws1", "vc-1", "att-1", "host", dayText(1), "carol")), ErrAttributionBlocked, "an attribution of an evicted day")
	s.replayed(s.journal, s.settings, s.ports())
}

func TestEvictArgumentsAreConservative(t *testing.T) {
	stepElevenOnly(t)
	s := evictScene(t, 1)
	s.clock.advance(retained + time.Hour)
	before := s.r.state()
	for name, c := range map[string]struct {
		workspace string
		retention time.Duration
		want      error
	}{
		"below the 30-day floor":   {"ws1", retained - time.Second, ErrInvalid},
		"no retention":             {"ws1", 0, ErrInvalid},
		"a negative retention":     {"ws1", -retained, ErrInvalid},
		"a fraction of a second":   {"ws1", retained + time.Millisecond, ErrInvalid},
		"above the longest":        {"ws1", (longestRetention + 1) * time.Second, ErrInvalid},
		"a malformed workspace":    {"w s", retained, ErrInvalid},
		"a workspace not admitted": {"ws2", retained, ErrNotFound},
	} {
		wantErr(t, second(s.r.Evict(c.workspace, c.retention)), c.want, name)
	}
	if s.r.state() != before {
		t.Fatal("a refused eviction changed the state")
	}
	var missing *Registry
	wantErr(t, second(missing.Evict("ws1", retained)), ErrInvalid, "no registry")
	s.journal.fail = true
	if _, err := s.r.Evict("ws1", retained); err != ErrJournal {
		t.Fatalf("a failed append: %v", err)
	}
	if s.r.state() != before {
		t.Fatal("a failed append changed the state")
	}
	wantErr(t, second(s.r.Evict("ws1", retained)), ErrJournal, "a stopped journal")
}

func TestTheRetentionRunsFromTheLaterOfTheDayEndAndItsApproval(t *testing.T) {
	stepElevenOnly(t)
	s := evictScene(t, 1)
	retention := 40 * day
	if !october.Add(day + retention).Before(s.clock.at) {
		t.Fatal("the day end must already be past the retention")
	}
	s.clock.advance(retention - time.Second)
	if out := s.evict(retention); out != (Evicted{}) {
		t.Fatalf("evicted before the approval is older than the retention: %+v", out)
	}
	s.clock.advance(time.Second)
	if out := s.evict(retention); out.Days != 1 {
		t.Fatalf("%+v", out)
	}
}

func TestAnUnavailableOrHeldUseKeepsTheDay(t *testing.T) {
	stepElevenOnly(t)
	for _, c := range []struct {
		answer UseAnswer
		want   error
	}{{UseHeld, nil}, {UseUnknown, ErrUnavailable}, {"", ErrUnavailable}} {
		s := evictScene(t, 2)
		port := s.usesAnswer(c.answer)
		s.clock.advance(retained + time.Hour)
		before := s.r.state()
		out, err := s.r.Evict("ws1", retained)
		if out != (Evicted{}) || err != c.want || s.r.state() != before {
			t.Fatalf("%q: %+v %v", c.answer, out, err)
		}
		if len(port.asked) != 2 || port.asked[0] != fmt.Sprintf("ws1/vc-1/host %s %s", stamp(october), stamp(october.Add(day))) {
			t.Fatalf("%q asked %v", c.answer, port.asked)
		}
	}
	s := evictScene(t, 1)
	ports := s.ports()
	ports.Uses = nil
	s.r.Wire(ports)
	s.clock.advance(retained + time.Hour)
	if out, err := s.r.Evict("ws1", retained); out != (Evicted{}) || err != ErrUnavailable {
		t.Fatalf("no uses port: %+v %v", out, err)
	}
}

func TestAVMDayAsksForItsHostsAndKeepsWhileAHostDayIsRecorded(t *testing.T) {
	stepElevenOnly(t)
	s := newScene(t)
	s.energyHost("host", "8", 2, pulse)
	s.vm("vm-1", "2", "")
	if state, err := s.r.PutCounter("ws1", "vc-1", Counter{ID: "vm-1-c", Asset: "vm-1", Unit: "MHz", MaxGap: 3600, Quantity: QuantityCPUUsed, Kind: KindLevel, Role: RolePrimary, Interval: 300, Origins: delivery()}); err != nil || state != Live {
		t.Fatal(state, err)
	}
	var used []Reading
	for k := range 2 * 288 {
		used = append(used, Reading{At: granuleAt(k + 1), Value: fmt.Sprint(100 + k%7), Generation: 1, Revision: 1, Origins: delivery()})
	}
	for len(used) > 0 {
		size := min(len(used), 500)
		s.read("vm-1-c", used[:size]...)
		used = used[size:]
	}
	s.place("p-vm-1", "vm-1", "host", at(-240), at(24*20))
	s.seal(2, "host", "vm-1")
	s.record("att-0", "host", 0)
	port := s.usesAnswer(UseFree)
	s.clock.advance(retained + time.Hour)
	out := s.evict(retained)
	if out.Days != 2 || out.Readings != 2*interior {
		t.Fatalf("%+v", out)
	}
	for _, asset := range []string{"host", "vm-1"} {
		stones, _ := s.r.Evictions("ws1", "vc-1", asset)
		if len(stones) != 1 || stones[0].Day.From != october.Add(day) {
			t.Fatalf("%s: %+v", asset, stones)
		}
	}
	want := []string{
		fmt.Sprintf("ws1/vc-1/host %s %s", stamp(october.Add(day)), stamp(october.Add(2*day))),
		fmt.Sprintf("ws1/vc-1/vm-1 %s %s", stamp(october.Add(day)), stamp(october.Add(2*day))),
		fmt.Sprintf("ws1/vc-1/host %s %s", stamp(october.Add(day)), stamp(october.Add(2*day))),
	}
	if !slices.Equal(port.asked, want) {
		t.Fatalf("asked %v", port.asked)
	}
	if view := s.attributionDays("host", 0, 0)[0]; view.Record == nil || view.Record.ID != "att-0" {
		t.Fatalf("the recorded day is no longer usable: %+v", view)
	}
	s.replayed(s.journal, s.settings, s.ports())
}

func TestADayThatIsNotFinalPendingOrRunningIsKept(t *testing.T) {
	stepElevenOnly(t)
	gapped := newScene(t)
	gapped.energyHost("host", "8", 2, pulse)
	for k := 100; k < 115; k++ {
		if _, err := gapped.r.VoidReading("ws1", "vc-1", "host-e", granuleAt(288+k), 1, WrongReport); err != nil {
			t.Fatal(err)
		}
	}
	gapped.seal(2, "host")
	if view := gapped.days("host", dayText(1), dayText(1))[0]; view.Result.Energy.Result != Incomplete {
		t.Fatalf("%+v", view.Result.Energy)
	}
	gapped.clock.advance(retained + time.Hour)
	if out := gapped.evict(retained); out.Days != 1 || out.Readings != interior {
		t.Fatalf("an incomplete day was evicted: %+v", out)
	}
	if stones, _ := gapped.r.Evictions("ws1", "vc-1", "host"); len(stones) != 1 || stones[0].Day.Aggregate != "host-d0" {
		t.Fatalf("%+v", stones)
	}

	running := evictScene(t, 1)
	running.standings["col-1"] = Running
	running.clock.advance(retained + time.Hour)
	if out, err := running.r.Evict("ws1", retained); out != (Evicted{}) || err != nil {
		t.Fatalf("a day with a running collection: %+v %v", out, err)
	}
	delete(running.standings, "col-1")
	if out := running.evict(retained); out.Days != 1 {
		t.Fatalf("%+v", out)
	}

	pending := evictScene(t, 1)
	revise := func(revision int, value string) {
		reading := Reading{At: granuleAt(100), Value: value, Generation: 1, Revision: revision, Origins: delivery()}
		if _, err := pending.r.PutReadings("ws1", "vc-1", "host-e", []Reading{reading}); err != nil {
			t.Fatal(err)
		}
	}
	revise(2, "1.5")
	if _, err := pending.r.ProposeAggregate("ws1", "vc-1", "host-d0-r2", "host", dayText(0), "alice"); err != nil {
		t.Fatal(err)
	}
	revise(3, pulse(99))
	if view := pending.days("host", dayText(0), dayText(0))[0]; view.Standing != "" {
		t.Fatalf("%+v", view)
	}
	pending.clock.advance(retained + time.Hour)
	if out := pending.evict(retained); out != (Evicted{}) {
		t.Fatalf("a day with a pending revision: %+v", out)
	}
	if _, err := pending.r.WithdrawProposal("ws1", "vc-1", "host-d0-r2", "alice"); err != nil {
		t.Fatal(err)
	}
	if out := pending.evict(retained); out.Days != 1 {
		t.Fatalf("%+v", out)
	}
}

func TestASealedStatementAndItsRecordKeepTheirDays(t *testing.T) {
	stepElevenOnly(t)
	s := chargedOrgs(t)
	s.record("att-0", "host", 0)
	uses := useBook{}
	st := s.draft("org-1", october, october.Add(day), uses)
	if _, err := s.r.SealStatement("ws1", "vc-1", "st-1", st, "carol", uses.check); err != nil {
		t.Fatal(err)
	}
	period := s.draft("org-1", october, october.Add(2*day), uses)
	s.clock.advance(retained + time.Hour)
	out := s.evict(retained)
	if out.Days != 1 {
		t.Fatalf("%+v", out)
	}
	if stones, _ := s.r.Evictions("ws1", "vc-1", "host"); len(stones) != 1 || stones[0].Day.Aggregate != "host-d1" {
		t.Fatalf("%+v", stones)
	}
	views, err := s.r.Statements("ws1", "vc-1")
	if err != nil || len(views) != 1 || encoded(views[0].Statement) != encoded(st) {
		t.Fatalf("%+v %v", views, err)
	}
	again := s.draft("org-1", october, october.Add(2*day), uses)
	if len(again.Citations) != len(period.Citations) || len(again.Excluded) != 1 || again.Excluded[0].Day != dayText(1) || fmt.Sprint(again.Citations) != fmt.Sprint(period.Citations) {
		t.Fatalf("before %s\nafter %s", citedText(period), citedText(again))
	}
	s.replayed(s.journal, s.settings, s.ports())
}

func TestEvictionRecordsReplayAndArePinned(t *testing.T) {
	stepElevenOnly(t)
	s := evictScene(t, 2)
	s.clock.advance(retained + time.Hour)
	s.evict(retained)
	var line []byte
	for index, each := range s.journal.lines {
		op := decodeOp(t, each)
		again, err := json.Marshal(op)
		if err != nil || !bytes.Equal(again, each) {
			t.Fatalf("record %d does not re-encode byte-identically:\n%s\n%s", index+1, each, again)
		}
		if op.Kind == OpEvict {
			line = each
		}
	}
	sum := sha256.Sum256(line)
	if got := hex.EncodeToString(sum[:8]); got != "2b4d36a4bded06a7" {
		t.Errorf("evict pin: %s %d bytes %s", got, len(line), line)
	}
	s.replayed(s.journal, s.settings, Ports{})
	ops := s.journal.ops(t)
	at := slices.IndexFunc(ops, func(op Op) bool { return op.Kind == OpEvict })
	forged := func(change func(*Eviction)) func([]Op) []Op {
		return func(ops []Op) []Op {
			out := slices.Clone(ops)
			made := *out[at].Eviction
			made.Days = slices.Clone(made.Days)
			change(&made)
			out[at].Eviction = &made
			return out
		}
	}
	for name, forge := range map[string]func([]Op) []Op{
		"another digest":            forged(func(e *Eviction) { e.Days[0].Digest = e.Days[1].Digest }),
		"another count":             forged(func(e *Eviction) { e.Days[0].Readings++ }),
		"another margin":            forged(func(e *Eviction) { e.Margin = 3599 }),
		"a retention not yet due":   forged(func(e *Eviction) { e.Retention = int64(retained/time.Second) + 7200 }),
		"a retention below 30 days": forged(func(e *Eviction) { e.Retention = int64(retained/time.Second) - 1 }),
		"an unknown aggregate":      forged(func(e *Eviction) { e.Days[0].Aggregate = "host-d9" }),
		"another asset":             forged(func(e *Eviction) { e.Days[0].Asset = "vm-1" }),
		"other edges":               forged(func(e *Eviction) { e.Days[0].To = e.Days[0].To.Add(time.Hour) }),
		"a day twice":               forged(func(e *Eviction) { e.Days[1] = e.Days[0] }),
		"no days":                   forged(func(e *Eviction) { e.Days = nil }),
		"an id":                     func(ops []Op) []Op { out := slices.Clone(ops); out[at].ID = "x"; return out },
		"an eviction without its record": func(ops []Op) []Op {
			out := slices.Clone(ops)
			out[at].Eviction = nil
			return out
		},
		"another kind with an eviction": func(ops []Op) []Op {
			out := slices.Clone(ops)
			out[at-1].Eviction = out[at].Eviction
			return out
		},
	} {
		if _, _, err := restart(t, &testClock{at: s.clock.at}, forge(ops), s.settings, Ports{}); err == nil {
			t.Fatalf("%s: replayed", name)
		}
	}
}

func TestEvictedReadingsStillCountAgainstTheReadingLimit(t *testing.T) {
	stepElevenOnly(t)
	s := &scene{orgs: &orgPort{}, standings: collections{}, settings: sceneSettings()}
	s.settings.Limits.Readings = 2 * 288
	s.harness, s.journal = journaled(t, s.settings, s.ports())
	s.energyHost("host", "8", 2, pulse)
	s.seal(2, "host")
	s.clock.advance(retained + time.Hour)
	if out := s.evict(retained); out.Days != 2 {
		t.Fatalf("%+v", out)
	}
	late := Reading{At: granuleAt(2*288 + 1), Value: "1", Generation: 1, Revision: 1, Origins: delivery()}
	wantErr(t, second(s.r.PutReadings("ws1", "vc-1", "host-e", []Reading{late})), ErrLimit, "a reading past the limit after eviction")
	if err := s.r.Fits(s.settings); err != nil {
		t.Fatal(err)
	}
	tighter := s.settings
	tighter.Limits.Readings = 2*288 - 1
	wantErr(t, s.r.Fits(tighter), ErrLimit, "settings below the evicted and held readings")
}

func TestALaterProfileThatReachesIntoAnEvictedDayWithholdsItsNeighbour(t *testing.T) {
	stepElevenOnly(t)
	s := evictScene(t, 3)
	s.clock.advance(retained + time.Hour)
	before := s.usage("host", october.Add(2*day), october.Add(3*day))
	sequence := before.Sequence
	stones := s.evict(retained)
	if stones.Days != 3 {
		t.Fatalf("%+v", stones)
	}
	after := s.usage("host", october.Add(3*day), october.Add(3*day+time.Hour))
	if after.Sequence <= sequence {
		t.Fatalf("the eviction did not move the source sequence: %d then %d", sequence, after.Sequence)
	}
	beside := s.usage("host", october.Add(3*day), october.Add(4*day))
	if slices.Contains(beside.Energy.Reasons, RawEvicted) {
		t.Fatalf("a day beside the evicted ones: %s", en(beside))
	}
	s.profileChange(2, func(p *Profile) { p.StillSeconds = 7200 })
	if beside := s.usage("host", october.Add(3*day), october.Add(4*day)); !slices.Contains(beside.Energy.Reasons, RawEvicted) || beside.Energy.Result != Incomplete {
		t.Fatalf("a still reach into an evicted day: %s", en(beside))
	}
}

func TestOnlyTheCurrentRevisionOfADayIsEvicted(t *testing.T) {
	stepElevenOnly(t)
	s := evictScene(t, 1)
	reading := Reading{At: granuleAt(100), Value: "1.5", Generation: 1, Revision: 2, Origins: delivery()}
	if _, err := s.r.PutReadings("ws1", "vc-1", "host-e", []Reading{reading}); err != nil {
		t.Fatal(err)
	}
	s.aggregate("host-d0-r2", "host", dayText(0))
	s.clock.advance(retained + time.Hour)
	if out := s.evict(retained); out.Days != 1 {
		t.Fatalf("%+v", out)
	}
	if stones, _ := s.r.Evictions("ws1", "vc-1", "host"); len(stones) != 1 || stones[0].Day.Aggregate != "host-d0-r2" {
		t.Fatalf("%+v", stones)
	}
	s.replayed(s.journal, s.settings, Ports{})
	ops := s.journal.ops(t)
	at := slices.IndexFunc(ops, func(op Op) bool { return op.Kind == OpEvict })
	made := *ops[at].Eviction
	made.Days = slices.Clone(made.Days)
	made.Days[0].Aggregate = "host-d0"
	ops[at].Eviction = &made
	if _, _, err := restart(t, &testClock{at: s.clock.at}, ops, s.settings, Ports{}); err == nil {
		t.Fatal("an eviction naming a superseded revision replayed")
	}
}
