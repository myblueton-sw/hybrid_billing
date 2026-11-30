package intake

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"
)

type memoryJournal struct {
	ops  []Op
	fail bool
}

func (m *memoryJournal) Record(op Op) error {
	if m.fail {
		return errors.New("disk full")
	}
	data, err := json.Marshal(op)
	if err != nil {
		return err
	}
	var back Op
	if err := json.Unmarshal(data, &back); err != nil {
		return err
	}
	m.ops = append(m.ops, back)
	return nil
}

func journaled(t testing.TB, change func(*Limits), journal *memoryJournal) *harness {
	t.Helper()
	h := newHarness(t, change)
	if err := h.r.Restore(journal.ops, journal); err != nil {
		t.Fatalf("restore: %v", err)
	}
	return h
}

func restarted(t testing.TB, change func(*Limits), journal *memoryJournal, at time.Time) *harness {
	t.Helper()
	h := newHarness(t, change)
	h.clock.at = at
	if err := h.r.Restore(journal.ops, journal); err != nil {
		t.Fatalf("restore: %v", err)
	}
	return h
}

func history(t testing.TB, h *harness, random *rand.Rand, steps int, prefix string) {
	t.Helper()
	var ids []string
	for step := 0; step < steps; step++ {
		h.clock.advance(time.Duration(1+random.Intn(90)) * time.Minute)
		at := october
		if random.Intn(3) == 0 {
			at.WorkspaceID = "ws2"
		}
		id := fmt.Sprintf("%s%d", prefix, step)
		pick := func() string {
			if len(ids) == 0 {
				return "none"
			}
			return ids[random.Intn(len(ids))]
		}
		ws := func(name string) string {
			if _, err := h.r.Artifact("ws2", name); err == nil {
				return "ws2"
			}
			return "ws1"
		}
		switch random.Intn(10) {
		case 0, 1, 2:
			chunk := []Record{rec(fmt.Sprintf("k%d", random.Intn(5)), fmt.Sprint(1+random.Intn(4)), "USD")}
			s := original(t, id, fmt.Sprintf("d%d", random.Intn(3)), uint64(1+random.Intn(2)), chunk)
			s.Subject = at
			if random.Intn(4) == 0 {
				s.Collection = "col-1"
			}
			if _, _, err := h.r.Register(s); err == nil {
				ids = append(ids, id)
				h.r.Stage(at.WorkspaceID, id, 1, chunk)
			}
		case 3:
			s := scan(id, fmt.Sprintf("x%d", step), 1)
			s.Subject = at
			if _, _, err := h.r.Register(s); err != nil {
				continue
			}
			ids = append(ids, id)
			h.r.Seal(at.WorkspaceID, id)
			chunk := []Record{rec(fmt.Sprintf("e%d", step), "2", "EUR")}
			d := derived(t, id+"x", fmt.Sprintf("x%d", step), 1, id, chunk)
			d.Subject = at
			if _, _, err := h.r.Register(d); err == nil {
				ids = append(ids, id+"x")
				h.r.Stage(at.WorkspaceID, id+"x", 1, chunk)
				staged, _ := h.r.Staged(at.WorkspaceID, id+"x")
				h.r.Verify(at.WorkspaceID, id+"x", claimOf(h.r, at.WorkspaceID, id+"x", staged.Digest, "verifier:1", "e1"))
			}
		case 4, 5:
			name := pick()
			h.r.Seal(ws(name), name)
		case 6:
			name := pick()
			h.r.Abandon(ws(name), name, Superseded)
		case 7:
			name := pick()
			h.r.Retire(ws(name), name, Reissued)
		case 8:
			if view, err := h.r.Status(at); err == nil {
				h.r.Publish(at, view.Latest)
			}
		case 9:
			h.clock.advance(31 * day)
			h.r.Evict(h.clock.at, 30*day, 60*day, func(item Held) bool { return item.Collection != "" })
		}
	}
}

func TestReplayEqualsLiveStateAfterOneAndTwoRestarts(t *testing.T) {
	random := rand.New(rand.NewSource(8081))
	for round := 0; round < 30; round++ {
		journal := &memoryJournal{}
		live := journaled(t, nil, journal)
		history(t, live, random, 60, "a")
		first := restarted(t, nil, journal, live.clock.at)
		if got, want := first.r.dump(), live.r.dump(); got != want {
			t.Fatalf("round %d after one restart:\n%s\n---\n%s", round, want, got)
		}
		history(t, first, random, 40, "b")
		second := restarted(t, nil, journal, first.clock.at)
		if got, want := second.r.dump(), first.r.dump(); got != want {
			t.Fatalf("round %d after two restarts:\n%s\n---\n%s", round, want, got)
		}
		if round == 0 && len(journal.ops) < 50 {
			t.Errorf("only %d records", len(journal.ops))
		}
	}
}

func TestTheJournalStartsWithTheSettingsAndRecordsAChange(t *testing.T) {
	journal := &memoryJournal{}
	h := journaled(t, func(l *Limits) { l.AllowBehind = true }, journal)
	if len(journal.ops) != 1 || journal.ops[0].Kind != OpSettings || !journal.ops[0].Limits.AllowBehind {
		t.Fatalf("%+v", journal.ops)
	}
	h.sealRows("a1", "d1", 1, []Record{rec("k1", "1", "USD")})
	h.register(original(t, "a2", "d1", 2, []Record{rec("k1", "2", "USD")}))
	h.publish(october, 0)
	again := restarted(t, func(l *Limits) { l.AllowBehind = false }, journal, h.clock.at)
	if got, want := again.r.dump(), h.r.dump(); got != want {
		t.Fatalf("a settings change altered the replay:\n%s\n---\n%s", want, got)
	}
	last := journal.ops[len(journal.ops)-1]
	if last.Kind != OpSettings || last.Limits.AllowBehind {
		t.Fatalf("the new settings were not recorded: %+v", last)
	}
	if view := again.status(october); view.WouldRefuse != RefuseBlocked || view.Blockers[0].What != DocumentBehind {
		t.Errorf("the current settings are not in force: %+v", view)
	}
	count := len(journal.ops)
	restarted(t, func(l *Limits) { l.AllowBehind = false }, journal, h.clock.at)
	if len(journal.ops) != count {
		t.Errorf("unchanged settings were recorded again")
	}
}

func TestALimitBelowWhatIsStoredStopsTheRestart(t *testing.T) {
	journal := &memoryJournal{}
	h := journaled(t, nil, journal)
	h.sealRows("a1", "d1", 1, []Record{rec("k1", "1", "USD"), rec("k2", "1", "USD")})
	small := newHarness(t, func(l *Limits) { l.Records = 1 })
	if err := small.r.Restore(journal.ops, journal); !errors.Is(err, ErrJournal) || !small.r.Failed() {
		t.Fatalf("%v", err)
	}
	if _, _, err := small.r.Register(base("x", "dx", 1)); err != ErrInvalid {
		t.Errorf("a failed registry accepted a change: %v", err)
	}
}

func TestADamagedJournalFailsClosed(t *testing.T) {
	journal := &memoryJournal{}
	h := journaled(t, nil, journal)
	h.sealRows("a1", "d1", 1, []Record{rec("k1", "1", "USD")})
	h.publish(october, 0)
	clean := append([]Op(nil), journal.ops...)
	cases := map[string]func([]Op) []Op{
		"no settings":        func(ops []Op) []Op { return ops[1:] },
		"no time":            func(ops []Op) []Op { ops[1].At = time.Time{}; return ops },
		"unknown kind":       func(ops []Op) []Op { ops[1].Kind = "rename"; return ops },
		"bad settings":       func(ops []Op) []Op { ops[0].Limits = &Limits{}; return ops },
		"empty settings":     func(ops []Op) []Op { ops[0].Limits = nil; return ops },
		"missing artifact":   func(ops []Op) []Op { ops[2].ID = "zz"; return ops },
		"changed manifest":   func(ops []Op) []Op { ops[len(ops)-1].Content = digestOf("other"); return ops },
		"publish no subject": func(ops []Op) []Op { ops[len(ops)-1].Subject = nil; return ops },
		"register no spec":   func(ops []Op) []Op { ops[1].Spec = nil; return ops },
		"verify no claim":    func(ops []Op) []Op { return append(ops, Op{Kind: OpVerify, At: start}) },
		"reordered":          func(ops []Op) []Op { ops[1], ops[2] = ops[2], ops[1]; return ops },
		"wrong eviction": func(ops []Op) []Op {
			return append(ops, Op{Kind: OpEvict, At: start, Unsealed: day, Retention: day, Gone: []Held{{WorkspaceID: "ws1", Artifact: "a1"}}})
		},
		"wrong reattach": func(ops []Op) []Op {
			return append(ops, Op{Kind: OpReattach, At: start, Workspace: "ws1", ID: "a1", Digest: digestOf("x")})
		},
	}
	for name, damage := range cases {
		ops := damage(append([]Op(nil), clean...))
		fresh := newHarness(t, nil)
		if err := fresh.r.Restore(ops, nil); !errors.Is(err, ErrJournal) || !fresh.r.Failed() {
			t.Errorf("%s: %v", name, err)
		}
	}
	used := newHarness(t, nil)
	used.register(base("x", "dx", 1))
	if err := used.r.Restore(clean, nil); err != ErrConflict {
		t.Errorf("a registry in use: %v", err)
	}
	var missing *Registry
	if err := missing.Restore(clean, nil); err != ErrInvalid {
		t.Error(err)
	}
}

func TestARecorderFailureStopsTheRegistry(t *testing.T) {
	journal := &memoryJournal{}
	h := journaled(t, nil, journal)
	journal.fail = true
	if _, _, err := h.r.Register(base("a1", "d1", 1)); err != ErrJournal || !h.r.Failed() {
		t.Fatalf("%v", err)
	}
	if _, err := h.r.Status(october); err != ErrInvalid {
		t.Errorf("a failed registry answered: %v", err)
	}
}

func TestUnavailableOriginalsAreRefusedUntilReattached(t *testing.T) {
	h := newHarness(t, nil)
	chunk := []Record{rec("k1", "1", "USD")}
	a := h.sealRows("a1", "d1", 1, chunk)
	original := scan("scan", "d2", 1)
	h.register(original)
	ocr := derived(t, "ocr", "d2", 1, "scan", []Record{rec("k2", "2", "USD")})
	h.register(ocr)
	h.stage(ocr, []Record{rec("k2", "2", "USD")})
	if err := h.r.Abandon("ws1", "ocr", Superseded); err != nil {
		t.Fatal(err)
	}
	h.publish(october, 0)
	for _, id := range []string{"a1", "scan"} {
		if err := h.r.MarkUnavailable("ws1", id); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.r.MarkUnavailable("ws9", "a1"); err != ErrNotFound {
		t.Error(err)
	}
	view := h.status(october)
	if !view.OriginalsUnavailable || view.BytesUnavailable != 3 || view.WouldRefuse != RefuseBlocked || view.Blockers[0] != (Blocker{What: BytesMissing, Document: "d1"}) {
		t.Fatalf("%+v", view)
	}
	if manifest := h.manifest(october, 1); !manifest.OriginalsUnavailable {
		t.Errorf("%+v", manifest)
	}
	if held := h.view("a1"); !held.Unavailable {
		t.Error("the artifact does not show the mark")
	}
	if _, err := h.r.Publish(october, 1); err != ErrRejected {
		t.Errorf("a publication over an unavailable original: %v", err)
	}
	if err := h.r.Verify("ws1", "ocr", claimOf(h.r, "ws1", "ocr", digestOf("x"), "verifier:1", "e1")); err != ErrUnavailable || !errors.Is(err, ErrRejected) {
		t.Errorf("a verification against an unavailable original: %v", err)
	}
	if err := h.r.Reattach("ws1", "a1", digestOf("other")); err != ErrConflict {
		t.Errorf("a different digest: %v", err)
	}
	if err := h.r.Reattach("ws2", "a1", a.Bytes); err != ErrNotFound {
		t.Errorf("another workspace: %v", err)
	}
	if err := h.r.Reattach("ws1", "a1", a.Bytes); err != nil {
		t.Fatal(err)
	}
	if err := h.r.Reattach("ws1", "scan", original.Bytes); err != nil {
		t.Fatal(err)
	}
	view = h.status(october)
	if view.OriginalsUnavailable || view.BytesUnavailable != 0 || view.WouldRefuse != RefuseNone {
		t.Errorf("after re-attaching: %+v", view)
	}
	h.sealRows("a3", "d3", 1, []Record{rec("k3", "3", "USD")})
	if err := h.r.MarkUnavailable("ws1", "a1"); err != nil {
		t.Fatal(err)
	}
	h.r.Retire("ws1", "a1", Reissued)
	if view := h.status(october); view.WouldRefuse != RefuseUnavailable || !view.OriginalsUnavailable {
		t.Errorf("the latest manifest as a base: %+v", view)
	}
	if _, err := h.r.Publish(october, 1); err != ErrUnavailable {
		t.Errorf("a publication on an unavailable base: %v", err)
	}
	if err := h.r.Reattach("ws1", "a1", a.Bytes); err != nil {
		t.Fatal(err)
	}
	h.publish(october, 1)
	if strings.Contains(h.r.dump(), "unavailable=true") {
		t.Error("a mark survived re-attaching")
	}
}

func TestContradictionsExtractionsAndEmptySweepsReplay(t *testing.T) {
	journal := &memoryJournal{}
	h := journaled(t, nil, journal)
	chunk := []Record{rec("k1", "1", "USD")}
	s := original(t, "a1", "d1", 1, chunk, chunk)
	h.register(s)
	h.stage(s, chunk)
	if state, err := h.r.Stage("ws1", "a1", 2, chunk); err != nil || state != Inconsistent {
		t.Fatalf("%v %v", state, err)
	}
	h.register(scan("scan", "d2", 1))
	if _, _, err := h.r.Seal("ws1", "scan"); err != nil {
		t.Fatal(err)
	}
	extracted := []Record{rec("k2", "2", "USD")}
	ocr := derived(t, "ocr", "d2", 1, "scan", extracted)
	h.seal(ocr, extracted)
	count := len(journal.ops)
	if _, err := h.r.Evict(h.clock.at, day, day, none); err != nil {
		t.Fatal(err)
	}
	if len(journal.ops) != count {
		t.Errorf("an eviction that removed nothing was recorded")
	}
	again := restarted(t, nil, journal, h.clock.at)
	if got, want := again.r.dump(), h.r.dump(); got != want {
		t.Fatalf("\n%s\n---\n%s", want, got)
	}
	if err := again.r.MarkUnavailable("ws1", "scan"); err != nil {
		t.Fatal(err)
	}
	if view := again.status(october); view.WouldRefuse != RefuseBlocked || view.Blockers[0] != (Blocker{What: BytesMissing, Document: "d2"}) || view.BytesUnavailable != 2 {
		t.Errorf("an extraction over an unavailable original: %+v", view)
	}
}
