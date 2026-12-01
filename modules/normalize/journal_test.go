package normalize

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"sync"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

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

func (m *memoryJournal) ops(t testing.TB) []Op {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Op
	for _, line := range m.lines {
		var op Op
		decoder := json.NewDecoder(bytes.NewReader(line))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&op); err != nil {
			t.Fatal(err)
		}
		out = append(out, op)
	}
	return out
}

func testSettings(t testing.TB) Settings {
	return Settings{Limits: testLimits(), Profile: decimal.ProfileSpec{ID: "synthetic", Revision: "7", InputIntegerDigits: 12, InputScale: 4, ResultIntegerDigits: 14, ResultScale: 6, IntermediateDigits: 40}}
}

func journaled(t *testing.T) (*harness, *memoryJournal) {
	t.Helper()
	h := newHarness(t, nil)
	journal := &memoryJournal{}
	if err := h.r.Restore(nil, journal, testSettings(t)); err != nil {
		t.Fatal(err)
	}
	return h, journal
}

func restarted(t *testing.T, h *harness, ops []Op, settings Settings) (*harness, *memoryJournal, error) {
	t.Helper()
	limits := settings.Limits
	r, err := NewRegistry(limits, testProfile(t), h.clock.read)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.UseInputs(h.inputs); err != nil {
		t.Fatal(err)
	}
	journal := &memoryJournal{}
	err = r.Restore(ops, journal, settings)
	return &harness{t: t, r: r, clock: h.clock, inputs: h.inputs}, journal, err
}

func randomHistory(t *testing.T, seed int64) map[string]int {
	random := rand.New(rand.NewSource(seed))
	h, journal := journaled(t)
	h.declare(testEntries())
	h.declare(fullEntries())
	h.adopt("ws2", mapping, 1)
	var bump sync.Map
	h.inputs.set(func(at Subject, s *ManifestState) error {
		if _, moved := bump.Load(fmt.Sprintf("%s/%d", at.WorkspaceID, s.Number)); moved {
			s.Latest = s.Number + 1
		}
		return nil
	})
	h.eligible("seed-a")
	h.eligible("seed-b")
	if err := h.r.ProposeReplacement("ws1", countKey, "seed-b", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := h.r.ApproveReplacement("ws1", countKey, "seed-b", "bob", allowed); err != nil {
		t.Fatal(err)
	}
	spaces := []string{"ws1", "ws2", "ws3"}
	ids := []string{"ws1/seed-a", "ws1/seed-b"}
	for step := 0; step < 220; step++ {
		h.clock.advance(time.Duration(random.Intn(90)) * time.Second)
		space := spaces[random.Intn(len(spaces))]
		switch random.Intn(13) {
		case 0, 1:
			rows := 1 + random.Intn(3)
			s := in(space, spec(fmt.Sprintf("r%d", step), 1, rows))
			s.Revision = uint64(1 + random.Intn(2))
			if adopted, _, _ := h.r.Adoption(space, mapping); adopted != nil && random.Intn(5) > 0 {
				s.Revision = adopted.Revision
			}
			if random.Intn(4) > 0 {
				s.Expected = map[string]map[string]string{"billed": {"USD": fmt.Sprint(rows)}}
			}
			if _, err := h.r.Open(s); err == nil {
				ids = append(ids, space+"/"+s.ID)
			}
		case 2, 3, 9, 10:
			if len(ids) == 0 {
				continue
			}
			pick := ids[random.Intn(len(ids))]
			var ws, id string
			fmt.Sscanf(pick, "%3s/%s", &ws, &id)
			view, err := h.r.Run(ws, id)
			if err != nil {
				continue
			}
			var rows []Row
			for index := 0; index < view.Spec.Rows; index++ {
				key := fmt.Sprintf("k%d", index)
				if random.Intn(12) == 0 {
					key = "k0"
				}
				amount := "1"
				if random.Intn(5) == 0 {
					amount = "2"
				}
				if random.Intn(15) == 0 {
					amount = "x"
				}
				rows = append(rows, good(key, amount, "USD"))
			}
			h.r.Check(ws, id, 1, rows)
			h.r.Close(ws, id)
		case 4:
			if len(ids) > 0 {
				var ws, id string
				fmt.Sscanf(ids[random.Intn(len(ids))], "%3s/%s", &ws, &id)
				if random.Intn(2) == 0 {
					h.r.Abandon(ws, id, TransferFailed)
				} else {
					h.r.Discard(ws, id, WrongInput)
				}
			}
		case 5:
			h.r.Effective(space, countKey)
		case 6:
			if random.Intn(3) > 0 {
				continue
			}
			bump.Store(fmt.Sprintf("%s/%d", space, 1+random.Intn(3)), true)
			h.r.Effective(space, countKey)
		case 7:
			if len(ids) > 0 {
				var ws, id string
				fmt.Sscanf(ids[random.Intn(len(ids))], "%3s/%s", &ws, &id)
				h.r.ProposeReplacement(ws, countKey, id, "alice")
				h.r.ApproveReplacement(ws, countKey, id, "bob", allowed)
			}
		case 11:
			if random.Intn(2) == 0 {
				h.r.Evict(h.clock.at, time.Duration(1+random.Intn(20))*time.Minute, time.Duration(1+random.Intn(20))*time.Minute, func(held Held) bool { return random.Intn(3) == 0 })
			}
		case 8:
			h.r.ProposeAdoption(space, mapping, uint64(1+random.Intn(2)), "carol")
			if random.Intn(2) == 0 {
				h.r.ApproveAdoption(space, mapping, uint64(1+random.Intn(2)), "dave", allowed)
			} else {
				h.r.WithdrawAdoption(space, mapping, uint64(1+random.Intn(2)), "carol")
			}
		}
	}
	want := h.r.dump()
	ops := journal.ops(t)
	kinds := map[string]int{}
	for _, op := range ops {
		kinds[op.Kind]++
	}
	first, again, err := restarted(t, h, ops, testSettings(t))
	if err != nil {
		t.Fatalf("seed %d: %v", seed, err)
	}
	if got := first.r.dump(); got != want {
		t.Fatalf("seed %d: one restart differs\n%s\n---\n%s", seed, want, got)
	}
	second, _, err := restarted(t, h, append(ops, again.ops(t)...), testSettings(t))
	if err != nil {
		t.Fatalf("seed %d: %v", seed, err)
	}
	if got := second.r.dump(); got != want {
		t.Fatalf("seed %d: two restarts differ", seed)
	}
	return kinds
}

func TestRandomHistoriesReplayIdentically(t *testing.T) {
	seen := map[string]int{}
	for seed := int64(1); seed <= 32; seed++ {
		for kind, count := range randomHistory(t, seed) {
			seen[kind] += count
		}
	}
	for _, kind := range []string{OpOpen, OpCheck, OpClose, OpAbandon, OpDiscard, OpSupersede, OpReplacePropose, OpReplaceApprove, OpPropose, OpApprove, OpWithdraw, OpEvict} {
		if seen[kind] == 0 {
			t.Errorf("no history recorded %s", kind)
		}
	}
}

func TestDamagedJournalsFailClosed(t *testing.T) {
	h, journal := journaled(t)
	h.declare(fullEntries())
	h.eligible("r1")
	ops := journal.ops(t)
	settings := testSettings(t)
	cases := map[string]func([]Op) []Op{
		"a record without time": func(o []Op) []Op { o[2].At = time.Time{}; return o },
		"no settings first":     func(o []Op) []Op { return o[1:] },
		"an unknown kind":       func(o []Op) []Op { o[3].Kind = "rename"; return o },
		"a check for a missing run": func(o []Op) []Op {
			return append(o, Op{Kind: OpCheck, At: start, Workspace: "ws1", ID: "r9", Chunk: 1, Rows: []Row{good("a", "1", "USD")}})
		},
		"a superseded other run": func(o []Op) []Op {
			k := countKey
			return append(o, Op{Kind: OpSupersede, At: start, Workspace: "ws1", ID: "r9", Count: &k})
		},
		"a mapping out of order":      func(o []Op) []Op { o[2].Expected = 5; return o },
		"an open without inputs":      func(o []Op) []Op { return append(o, Op{Kind: OpOpen, At: start, Spec: &RunSpec{}}) },
		"a run opened twice":          func(o []Op) []Op { return append(o, o[firstOf(o, OpOpen)]) },
		"settings that are not valid": func(o []Op) []Op { o[0].Settings = &Settings{Profile: settings.Profile}; return o },
		"a close that was refused":    func(o []Op) []Op { i := firstOf(o, OpCheck); return append(o[:i:i], o[i+1:]...) },
	}
	for name, damage := range cases {
		copied := append([]Op(nil), ops...)
		restored, _, err := restarted(t, h, damage(copied), settings)
		if !errors.Is(err, ErrJournal) || !restored.r.Failed() {
			t.Fatalf("%s: %v", name, err)
		}
		if _, err := restored.r.Run("ws1", "r1"); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%s: a failed registry still answers: %v", name, err)
		}
	}
	used := newHarness(t, nil)
	used.declare(fullEntries())
	wantErr(t, used.r.Restore(ops, &memoryJournal{}, settings), ErrConflict, "restoring into a registry in use")
	journal.mu.Lock()
	journal.fail = true
	journal.mu.Unlock()
	_, err := h.r.Open(spec("r2", 1, 2))
	wantErr(t, err, ErrJournal, "a journal that cannot be written")
	if !h.r.Failed() {
		t.Fatal("a failed write leaves the registry running")
	}
	_, err = h.r.Run("ws1", "r1")
	wantErr(t, err, ErrInvalid, "after a failed write")
}

func firstOf(ops []Op, kind string) int {
	for index, op := range ops {
		if op.Kind == kind {
			return index
		}
	}
	return -1
}

func TestSettingsChangesBetweenRestarts(t *testing.T) {
	h, journal := journaled(t)
	h.declare(fullEntries())
	h.eligible("r1")
	ops := journal.ops(t)
	wider := testSettings(t)
	wider.Limits.Runs, wider.Limits.Rows, wider.Limits.WorkspaceRows, wider.Limits.TotalRows = 300, 2000000, 2000000, 8000000
	restored, written, err := restarted(t, h, ops, wider)
	if err != nil {
		t.Fatal(err)
	}
	if got := written.ops(t); len(got) != 1 || got[0].Kind != OpSettings || got[0].Settings.Limits.Runs != 300 {
		t.Fatalf("a changed setting is recorded once: %+v", got)
	}
	if restored.r.limits.Runs != 300 || restored.r.dump() != h.r.dump() {
		t.Fatal("the stored runs replay under their recorded settings")
	}
	if _, again, err := restarted(t, h, append(ops, written.ops(t)...), wider); err != nil || len(again.ops(t)) != 0 {
		t.Fatal("unchanged settings are not recorded again", err)
	}
	narrower := testSettings(t)
	narrower.Limits.Rows, narrower.Limits.WorkspaceRows, narrower.Limits.TotalRows = 1, 1, 1
	if _, _, err := restarted(t, h, ops, narrower); !errors.Is(err, ErrJournal) {
		t.Fatal("limits below the stored rows start", err)
	}
	other := testSettings(t)
	other.Profile.Revision = "8"
	if _, _, err := restarted(t, h, ops, other); !errors.Is(err, ErrInvalid) {
		t.Fatal("a profile that differs from the registry", err)
	}
}

func TestTheCountedPointerSurvivesARestart(t *testing.T) {
	h, journal := journaled(t)
	h.declare(fullEntries())
	h.adopt("ws2", mapping, 1)
	h.eligible("r1")
	h.eligible("r2")
	h.open(spec("open", 1, 2))
	h.inputs.set(func(_ Subject, s *ManifestState) error { s.OriginalsUnavailable = true; return nil })
	restored, _, err := restarted(t, h, journal.ops(t), testSettings(t))
	if err != nil {
		t.Fatal(err)
	}
	view, err := restored.r.Effective("ws1", countKey)
	if err != nil || view != (EffectiveView{Run: "r1", Manifest: 2, Standing: StandingUnavailable}) {
		t.Fatalf("after a restart: %+v %v", view, err)
	}
	h.inputs.set(nil)
	if view, err := restored.r.Effective("ws1", countKey); err != nil || view != (EffectiveView{Run: "r1", Manifest: 2, Standing: Counted, Usable: true}) {
		t.Fatalf("after re-attach: %+v %v", view, err)
	}
	if standing, err := restored.r.Standing("ws1", "r2"); err != nil || standing != Candidate {
		t.Fatal(standing, err)
	}
	for _, read := range []func() error{
		func() error { _, err := restored.r.Run("ws2", "r1"); return err },
		func() error { _, err := restored.r.Standing("ws2", "r1"); return err },
	} {
		wantErr(t, read(), ErrNotFound, "another workspace after a restart")
	}
	if view, err := restored.r.Effective("ws2", countKey); err != nil || view.Run != "" {
		t.Fatal("another workspace sees the pointer after a restart", view, err)
	}
	h.inputs.set(func(_ Subject, s *ManifestState) error {
		s.Holds = func(key RowKey, _ string) bool { return key.Key != "z" }
		return nil
	})
	_, err = restored.r.Check("ws1", "open", 1, []Row{good("a", "1", "USD"), good("z", "1", "USD")})
	wantErr(t, err, ErrRecordMismatch, "an open run checks live records after a restart")
	if state, err := restored.r.Check("ws1", "open", 1, []Row{good("a", "1", "USD"), good("b", "1", "USD")}); err != nil || state != Open {
		t.Fatal(state, err)
	}
}

func TestAReadThatSupersedesIsJournaled(t *testing.T) {
	h, journal := journaled(t)
	h.declare(fullEntries())
	h.eligible("r1")
	h.eligible("r2")
	h.inputs.set(func(_ Subject, s *ManifestState) error { s.Latest = s.Number + 1; return nil })
	if view := h.effective(); view.Standing != InputSuperseded {
		t.Fatal(view)
	}
	h.inputs.set(nil)
	restored, _, err := restarted(t, h, journal.ops(t), testSettings(t))
	if err != nil || restored.r.dump() != h.r.dump() {
		t.Fatal("a supersession made by a read is replayed", err)
	}
	if view, _ := restored.r.Effective("ws1", countKey); view.Run != "" {
		t.Fatal("the pointer came back after a restart", view)
	}
}
