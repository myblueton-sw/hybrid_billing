package reconcile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"sort"
	"strings"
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

func testSpec() decimal.ProfileSpec {
	return decimal.ProfileSpec{ID: "synthetic", Revision: "1", InputIntegerDigits: 12, InputScale: 4, ResultIntegerDigits: 14, ResultScale: 6, IntermediateDigits: 40}
}

func testSettings() Settings {
	limits := testLimits()
	limits.Page = 50
	return Settings{Limits: limits, Rounding: map[string]string{"USD": "0.05", "KRW": "1"}, Profile: testSpec()}
}

func restart(t testing.TB, clock *testClock, ops []Op, settings Settings) (*Registry, *memoryJournal, error) {
	t.Helper()
	profile, err := decimal.NewProfile(settings.Profile)
	if err != nil {
		t.Fatal(err)
	}
	r, err := NewRegistry(settings.Limits, settings.Rounding, profile, clock.read)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.UseEvidence(prefixEvidence{}); err != nil {
		t.Fatal(err)
	}
	journal := &memoryJournal{}
	return r, journal, r.Restore(ops, journal, settings, DefaultProfile())
}

func journaled(t testing.TB) (*harness, *memoryJournal) {
	t.Helper()
	clock := &testClock{at: start}
	r, journal, err := restart(t, clock, nil, testSettings())
	if err != nil {
		t.Fatal(err)
	}
	return &harness{t: t, r: r, clock: clock}, journal
}

func (r *Registry) profileDump() string {
	r.pmu.RLock()
	defer r.pmu.RUnlock()
	var out []string
	for _, held := range r.versions {
		out = append(out, fmt.Sprintf("%+v", r.viewOf(held)))
	}
	if r.pending != nil {
		out = append(out, fmt.Sprintf("pending %+v", r.viewOf(r.pending)))
	}
	return strings.Join(out, "\n")
}

func (r *Registry) state(t testing.TB) string {
	t.Helper()
	r.mu.Lock()
	spaces := map[string]*workspace{}
	for id, ws := range r.workspaces {
		spaces[id] = ws
	}
	r.mu.Unlock()
	var names [][2]string
	for id, ws := range spaces {
		ws.mu.Lock()
		for name := range ws.runs {
			names = append(names, [2]string{id, name})
		}
		ws.mu.Unlock()
	}
	sort.Slice(names, func(i, j int) bool { return names[i][0]+"/"+names[i][1] < names[j][0]+"/"+names[j][1] })
	out := []string{r.dump(), r.profileDump()}
	for _, name := range names {
		ready, err := r.Readiness(name[0], name[1])
		view, viewErr := r.Run(name[0], name[1])
		if err != nil || viewErr != nil {
			t.Fatal(err, viewErr)
		}
		out = append(out, fmt.Sprintf("%s/%s %+v %+v", name[0], name[1], ready, view))
	}
	return strings.Join(out, "\n")
}

var people = []string{"alice", "bob", "carol"}

func randomBases(random *rand.Rand) []Basis {
	var out []Basis
	for len(out) == 0 {
		for _, basis := range bases {
			if random.Intn(3) > 0 {
				out = append(out, basis)
			}
		}
	}
	random.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

func randomHistory(t *testing.T, seed int64, reached map[string]int) (*harness, *memoryJournal) {
	t.Helper()
	random := rand.New(rand.NewSource(seed))
	h, journal := journaled(t)
	spaces := []string{"ws1", "ws2", "ws3"}
	specs := map[string]RunSpec{}
	var ids []string
	amount := func() string { return spell(random, int64(random.Intn(400000)-50000)) }
	for step := 0; step < 160; step++ {
		h.clock.advance(time.Duration(random.Intn(90)) * time.Second)
		pick := RunSpec{WorkspaceID: "ws9", ID: "nowhere", Currency: "USD"}
		if len(ids) > 0 && random.Intn(20) > 0 {
			pick = specs[ids[random.Intn(len(ids))]]
		}
		kind, err := "", error(nil)
		switch roll := random.Intn(16); {
		case roll < 4:
			kind = "open-document"
			currency := []string{"USD", "KRW"}[random.Intn(2)]
			spec := RunSpec{WorkspaceID: spaces[random.Intn(3)], ID: fmt.Sprintf("d%d", step), Basis: ProviderDocument, Issuer: "aws", Account: "acct-1", Document: fmt.Sprintf("inv-%d", random.Intn(3)),
				Revision: 1 + random.Intn(3), Currency: currency, Total: amount(), Input: "manifest:1", Parts: 1 + random.Intn(3), Rounding: "0"}
			if random.Intn(3) == 0 {
				spec.Rounding = map[string]string{"USD": "0.05", "KRW": "1"}[currency]
			}
			if random.Intn(10) == 0 && len(ids) > 0 {
				spec = specs[ids[random.Intn(len(ids))]]
			}
			_, err = h.r.Open(spec)
			if err == nil && specs[spec.ID].ID == "" {
				specs[spec.ID] = spec
				ids = append(ids, spec.ID)
			}
		case roll < 5:
			kind = "open-other"
			spec := RunSpec{WorkspaceID: spaces[random.Intn(3)], ID: fmt.Sprintf("o%d", step), Basis: IndependentPrice, Customer: "cust-1", Period: "2026-10", Charge: fmt.Sprintf("charge-%d", random.Intn(4)),
				QuantityComplete: random.Intn(2) == 0, QuantityEvidence: "usage:1", PriceEvidence: "pricebook:1"}
			if random.Intn(2) == 0 {
				spec = RunSpec{WorkspaceID: spec.WorkspaceID, ID: spec.ID, Basis: InternalCost, Customer: "cust-1", Period: "2026-10", Pool: fmt.Sprintf("pool-%d", random.Intn(4)), Cost: spell(random, int64(random.Intn(90000))), Currency: "KRW", PoolEvidence: "ledger:1", AllocationEvidence: "alloc:1"}
			}
			_, err = h.r.Open(spec)
			if err == nil {
				specs[spec.ID] = spec
				ids = append(ids, spec.ID)
			}
		case roll < 8:
			kind = "post"
			part := fmt.Sprintf("p%d", random.Intn(6))
			_, err = h.r.Post(pick.WorkspaceID, pick.ID, Part{ID: part, Amount: amount(), Currency: pick.Currency, Kind: Billed, Source: fmt.Sprintf("src-%s-%d", pick.ID, random.Intn(6))})
		case roll < 10:
			kind = "explain"
			line := Line{ID: fmt.Sprintf("l%d", random.Intn(6)), Category: categories[random.Intn(len(categories))], Amount: amount(), Currency: pick.Currency, Evidence: "doc:1"}
			if line.Category != Rounding {
				line.ItemType, line.Item = []ItemType{DocumentLine, InternalItem}[random.Intn(2)], fmt.Sprintf("item-%d", random.Intn(5))
			} else {
				line.Amount = "0.01"
			}
			_, err = h.r.Explain(pick.WorkspaceID, pick.ID, line)
		case roll < 12:
			kind = "close"
			_, _, err = h.r.Close(pick.WorkspaceID, pick.ID)
		case roll < 13:
			kind = "void"
			err = h.r.Void(pick.WorkspaceID, pick.ID, []VoidReason{VoidSuperseded, WrongFigures, VoidedBy}[random.Intn(3)])
		case roll < 14:
			kind = "propose"
			active, _ := h.r.ActiveProfile()
			made := DefaultProfile()
			made.Bases, made.Provisional = randomBases(random), random.Intn(4) > 0
			base := active.Version
			if random.Intn(6) == 0 {
				base--
			}
			_, err = h.r.ProposeProfile(base, made, people[random.Intn(3)])
		case roll < 15:
			kind = "approve"
			pending, _ := h.r.PendingProfile()
			_, err = h.r.ApproveProfile(pending.Version, pending.Profile.Bases, people[random.Intn(3)], func(actor string) bool { return actor != "carol" })
		default:
			kind = "withdraw"
			pending, _ := h.r.PendingProfile()
			err = h.r.WithdrawProfile(pending.Version, pending.Profile.Bases, people[random.Intn(3)])
		}
		reached[kind+" "+errName(err)]++
		if errName(err) == "unknown" || errName(err) == "journal" {
			t.Fatalf("seed %d step %d %s: %v", seed, step, kind, err)
		}
	}
	return h, journal
}

func TestRandomHistoriesReplayToTheSameStateAfterOneAndTwoRestarts(t *testing.T) {
	reached := map[string]int{}
	for seed := int64(1); seed <= 32; seed++ {
		h, journal := randomHistory(t, seed, reached)
		want := h.r.state(t)
		ops := journal.ops(t)
		first, again, err := restart(t, h.clock, ops, testSettings())
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if got := first.state(t); got != want {
			t.Fatalf("seed %d: the first restart differs:\n%s\n---\n%s", seed, want, got)
		}
		if extra := again.ops(t); len(extra) != 0 {
			t.Fatalf("seed %d: an unchanged restart wrote %d records", seed, len(extra))
		}
		second, _, err := restart(t, h.clock, append(ops, again.ops(t)...), testSettings())
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if got := second.state(t); got != want {
			t.Fatalf("seed %d: the second restart differs", seed)
		}
	}
	for _, kind := range []string{"open-document ok", "open-document scope", "open-other ok", "open-other scope", "post ok", "explain ok", "close ok", "void ok", "propose ok",
		"propose conflict", "approve ok", "approve rejected", "withdraw ok", "withdraw rejected"} {
		if reached[kind] == 0 {
			t.Errorf("no history reached %q: %v", kind, reached)
		}
	}
}

func approved(t testing.TB, h *harness, stated Profile) int {
	t.Helper()
	active, err := h.r.ActiveProfile()
	if err != nil {
		t.Fatal(err)
	}
	proposed, err := h.r.ProposeProfile(active.Version, stated, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ApproveProfile(proposed.Version, proposed.Profile.Bases, "bob", allowAll); err != nil {
		t.Fatal(err)
	}
	return proposed.Version
}

func only(list ...Basis) Profile {
	made := DefaultProfile()
	made.Bases = list
	return made
}

func TestAProfileChangeAppliesOnlyToNewRuns(t *testing.T) {
	h, journal := journaled(t)
	h.open(priced("price-1"))
	h.open(doc("doc-1", 1, "USD", "10", 1))
	if got := h.ready("price-1"); got != "ready[] undetermined" {
		t.Fatal(got)
	}
	if number := approved(t, h, only(ProviderDocument)); number != 2 {
		t.Fatal(number)
	}
	_, err := h.r.Open(pooled("pool-1"))
	wantErr(t, err, ErrScopeUndetermined, "a basis the active profile leaves out")
	wantErr(t, second(h.r.Open(priced("price-2"))), ErrScopeUndetermined, "a second independent price")
	h.post("doc-1", bill("p1", "10"))
	if h.close("doc-1") != Explained {
		t.Fatal("the run opened under version 1 did not close")
	}
	h.open(euro("doc-2", 1, 1))
	for id, want := range map[string]int{"price-1": 1, "doc-1": 1, "doc-2": 2} {
		if number, err := h.r.RunProfile("ws1", id); err != nil || number != want {
			t.Fatalf("%s holds version %d: %v", id, number, err)
		}
	}
	check := func(r *Registry) {
		for id, want := range map[string]string{"price-1": "ready[] undetermined", "doc-1": "ready[] determined"} {
			out, err := r.Readiness("ws1", id)
			if err != nil || fmt.Sprintf("%s%v %s", out.Verdict, out.Reasons, out.Cost) != want {
				t.Fatalf("%s at use: %+v %v", id, out, err)
			}
		}
	}
	check(h.r)
	approved(t, h, only(IndependentPrice))
	check(h.r)
	restarted, _, err := restart(t, h.clock, journal.ops(t), testSettings())
	if err != nil {
		t.Fatal(err)
	}
	check(restarted)
	if active, err := restarted.ActiveProfile(); err != nil || active.Version != 3 || active.Profile.Bases[0] != IndependentPrice || active.Proposer != "alice" || active.Approver != "bob" {
		t.Fatalf("%+v %v", active, err)
	}
	if first, err := restarted.ProfileVersion(1); err != nil || !first.Installed || first.State != ProfileReplaced || !first.Profile.Provisional {
		t.Fatalf("%+v %v", first, err)
	}
	if restarted.state(t) != h.r.state(t) {
		t.Fatal("the restart differs")
	}
}

func TestAMissingProfileRefusesWithScopeUndetermined(t *testing.T) {
	clock := &testClock{at: start}
	r, err := NewRegistry(testLimits(), testRounding, testProfile(t), clock.read)
	if err != nil {
		t.Fatal(err)
	}
	for _, spec := range []RunSpec{doc("d1", 1, "USD", "10", 1), priced("p1"), pooled("c1")} {
		wantErr(t, second(r.Open(spec)), ErrScopeUndetermined, string(spec.Basis))
	}
	wantErr(t, second(r.ActiveProfile()), ErrScopeUndetermined, "the active profile")
	wantErr(t, second(r.ProposeProfile(1, DefaultProfile(), "alice")), ErrScopeUndetermined, "a proposal without a profile")
	r.mu.Lock()
	admitted := len(r.workspaces)
	r.mu.Unlock()
	if admitted != 0 || r.runs.Load() != 0 {
		t.Fatalf("a refusal admitted %d workspaces and %d runs", admitted, r.runs.Load())
	}
}

func TestProfileChangesNeedTwoPersons(t *testing.T) {
	h := newHarness(t, nil)
	for name, change := range map[string]func(*Profile){
		"name": func(p *Profile) { p.Name = "reconcile-profile-v2" }, "scope": func(p *Profile) { p.ScopeRule = "same_issuer" }, "split": func(p *Profile) { p.SplitDocuments = true },
		"price": func(p *Profile) { p.PriceEvidence = "declared" }, "none": func(p *Profile) { p.Bases = nil }, "unknown": func(p *Profile) { p.Bases = append(p.Bases, "fixed_fee") },
		"twice": func(p *Profile) { p.Bases = []Basis{InternalCost, InternalCost} }} {
		made := DefaultProfile()
		change(&made)
		wantErr(t, second(h.r.ProposeProfile(1, made, "alice")), ErrInvalid, name)
		wantErr(t, second(h.r.InstallProfile(made)), ErrInvalid, name)
	}
	wantErr(t, second(h.r.ProposeProfile(1, DefaultProfile(), "alice")), ErrRejected, "no change")
	wantErr(t, second(h.r.ProposeProfile(2, only(InternalCost), "alice")), ErrConflict, "a base that is not active")
	wantErr(t, second(h.r.InstallProfile(only(InternalCost))), ErrConflict, "a second installation")
	if view, err := h.r.InstallProfile(DefaultProfile()); err != nil || view.Version != 1 {
		t.Fatal(view, err)
	}
	both := []Basis{InternalCost, ProviderDocument}
	proposed, err := h.r.ProposeProfile(1, only(InternalCost, ProviderDocument), "alice")
	if err != nil || proposed.Version != 2 || proposed.State != ProfileProposed || proposed.Profile.Bases[0] != ProviderDocument {
		t.Fatal(proposed, err)
	}
	if again, err := h.r.ProposeProfile(1, only(ProviderDocument, InternalCost), "alice"); err != nil || again.Proposed != proposed.Proposed {
		t.Fatal(again, err)
	}
	wantErr(t, second(h.r.ProposeProfile(1, only(InternalCost), "alice")), ErrConflict, "a second pending change")
	wantErr(t, second(h.r.ProposeProfile(1, only(ProviderDocument, InternalCost), "bob")), ErrConflict, "the same change by another proposer")
	wantErr(t, second(h.r.ApproveProfile(2, both, "alice", allowAll)), ErrRejected, "self-approval")
	denied := func(actor string) func(string) bool { return func(asked string) bool { return asked != actor } }
	wantErr(t, second(h.r.ApproveProfile(2, both, "bob", denied("alice"))), ErrRejected, "a proposer who lost the right")
	wantErr(t, second(h.r.ApproveProfile(2, both, "bob", denied("bob"))), ErrRejected, "an approver without the right")
	wantErr(t, second(h.r.ApproveProfile(3, both, "bob", allowAll)), ErrNotFound, "a version that was not proposed")
	wantErr(t, second(h.r.ApproveProfile(2, both, "bob", nil)), ErrInvalid, "no right check")
	wantErr(t, h.r.WithdrawProfile(2, both, "bob"), ErrRejected, "a withdrawal by another person")
	wantErr(t, h.r.WithdrawProfile(3, both, "alice"), ErrConflict, "a withdrawal of another version")
	if active, _ := h.r.ActiveProfile(); active.Version != 1 {
		t.Fatal("a refused approval changed the profile", active)
	}
	h.clock.advance(time.Minute)
	done, err := h.r.ApproveProfile(2, both, "bob", allowAll)
	if err != nil || done.State != ProfileActive || done.Approver != "bob" || done.Decided.Equal(done.Proposed) {
		t.Fatal(done, err)
	}
	if again, err := h.r.ApproveProfile(2, both, "bob", allowAll); err != nil || fmt.Sprint(again) != fmt.Sprint(done) {
		t.Fatal(again, err)
	}
	wantErr(t, second(h.r.ApproveProfile(2, both, "carol", allowAll)), ErrConflict, "a decided version approved by another person")
	wantErr(t, second(h.r.PendingProfile()), ErrNotFound, "no pending change")
	wantErr(t, h.r.WithdrawProfile(2, both, "alice"), ErrNotFound, "a withdrawal of a decided version")
	wantErr(t, second(h.r.ProfileVersion(9)), ErrNotFound, "an unknown version")
	if first, _ := h.r.ProfileVersion(1); first.State != ProfileReplaced {
		t.Fatal(first)
	}
}

func baseOps(t *testing.T) ([]Op, *harness) {
	t.Helper()
	h, journal := journaled(t)
	h.open(doc("d1", 1, "USD", "10", 1))
	h.post("d1", bill("p1", "9"))
	h.explain("d1", explain("l1", Tax, "1", "tax-1"))
	h.close("d1")
	approved(t, h, only(ProviderDocument))
	h.open(doc("d2", 2, "USD", "10", 1))
	return journal.ops(t), h
}

func TestADamagedJournalStopsTheRegistry(t *testing.T) {
	ops, h := baseOps(t)
	if len(ops) != 9 || ops[0].Kind != OpSettings || ops[1].Kind != OpProfileInstall || ops[2].Kind != OpOpen || ops[8].Kind != OpOpen || ops[8].Version != 2 {
		t.Fatalf("%d records: %+v", len(ops), ops)
	}
	clone := func() []Op {
		data, _ := json.Marshal(ops)
		var out []Op
		if err := json.Unmarshal(data, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	insert := func(o []Op, at int, op Op) []Op {
		out := append(append([]Op(nil), o[:at]...), op)
		return append(out, o[at:]...)
	}
	drop := func(o []Op, at int) []Op { return append(append([]Op(nil), o[:at]...), o[at+1:]...) }
	cases := map[string]func([]Op) []Op{
		"no settings first":       func(o []Op) []Op { return o[1:] },
		"an unknown kind":         func(o []Op) []Op { o[3].Kind = "bogus"; return o },
		"no time":                 func(o []Op) []Op { o[3].At = time.Time{}; return o },
		"settings that are wrong": func(o []Op) []Op { o[0].Settings.Limits.Runs = 0; return o },
		"no settings body":        func(o []Op) []Op { o[0].Settings = nil; return o },
		"a decimal profile":       func(o []Op) []Op { o[0].Settings.Profile.InputScale = 0; return o },
		"a repeated open":         func(o []Op) []Op { return insert(o, 3, o[2]) },
		"a repeated post":         func(o []Op) []Op { return insert(o, 4, o[3]) },
		"a repeated close":        func(o []Op) []Op { return insert(o, 6, o[5]) },
		"a repeated install":      func(o []Op) []Op { return insert(o, 2, o[1]) },
		"a repeated approval":     func(o []Op) []Op { return insert(o, 8, o[7]) },
		"another version":         func(o []Op) []Op { o[8].Version = 1; return o },
		"a missing run":           func(o []Op) []Op { o[3].ID = "elsewhere"; return o },
		"another workspace":       func(o []Op) []Op { o[4].Workspace = "ws2"; return o },
		"an open without spec":    func(o []Op) []Op { o[2].Spec = nil; return o },
		"an open with a target":   func(o []Op) []Op { o[2].Workspace = "ws1"; return o },
		"a post without a part":   func(o []Op) []Op { o[3].Part = nil; return o },
		"a self-approval":         func(o []Op) []Op { o[7].Actor = o[6].Actor; return o },
		"an install of version 2": func(o []Op) []Op { o[1].Version = 2; return o },
		"no profile at all":       func(o []Op) []Op { return drop(o, 1) },
		"an approval first":       func(o []Op) []Op { return drop(o, 6) },
		"a changed amount":        func(o []Op) []Op { o[3].Part.Amount = "1.00001"; return o },
		"a part beyond the count": func(o []Op) []Op {
			extra := o[3]
			extra.Part = &Part{ID: "p2", Amount: "1", Currency: "USD", Kind: Billed, Source: "x"}
			return insert(o, 4, extra)
		},
	}
	for name, damage := range cases {
		r, _, err := restart(t, h.clock, damage(clone()), testSettings())
		if !errors.Is(err, ErrJournal) || !r.Failed() {
			t.Errorf("%s: %v", name, err)
			continue
		}
		for index, refused := range []error{second(r.Run("ws1", "d1")), second(r.Readiness("ws1", "d1")), second(r.ActiveProfile()), second(r.Open(doc("x", 3, "USD", "1", 1))),
			second(r.Holder("ws1", Subject{Basis: ProviderDocument, Issuer: "aws", Account: "acct-1", Document: "inv-100", Revision: 1, Currency: "USD"})), second(r.Parts("ws1", "d1", 0, 1))} {
			if !errors.Is(refused, ErrJournal) {
				t.Errorf("%s: read %d after a stop: %v", name, index, refused)
			}
		}
	}
	if r, _, err := restart(t, h.clock, clone(), testSettings()); err != nil || r.state(t) != h.r.state(t) {
		t.Fatal("the undamaged journal", err)
	}
}

func TestRestoreRefusesWrongCallsWithoutStopping(t *testing.T) {
	h, journal := journaled(t)
	wantErr(t, h.r.Restore(nil, journal, testSettings(), DefaultProfile()), ErrConflict, "a second restore")
	clock := &testClock{at: start}
	r, err := NewRegistry(testLimits(), testRounding, testProfile(t), clock.read)
	if err != nil {
		t.Fatal(err)
	}
	other := testSettings()
	other.Profile.ID = "other"
	wrongRounding := testSettings()
	wrongRounding.Rounding = map[string]string{"usd": "1"}
	zero := testSettings()
	zero.Limits.Lines = 0
	for name, settings := range map[string]Settings{"another decimal profile": other, "a rounding": wrongRounding, "a limit": zero} {
		wantErr(t, r.Restore(nil, nil, settings, DefaultProfile()), ErrInvalid, name)
	}
	wantErr(t, r.Restore(nil, nil, testSettings(), only()), ErrInvalid, "an initial profile")
	if r.Failed() {
		t.Fatal("a refused call stopped the registry")
	}
	var none *Registry
	wantErr(t, none.Restore(nil, nil, testSettings(), DefaultProfile()), ErrInvalid, "no registry")
}

func raisedSettings() Settings {
	raised := testSettings()
	raised.Limits.Lines, raised.Limits.Parts, raised.Rounding["USD"] = 200, 2000, "0.10"
	return raised
}

func TestSettingsChangesBetweenRestarts(t *testing.T) {
	ops, h := baseOps(t)
	raised := raisedSettings()
	r, journal, err := restart(t, h.clock, ops, raised)
	if err != nil {
		t.Fatal(err)
	}
	appended := journal.ops(t)
	if len(appended) != 1 || appended[0].Kind != OpSettings || appended[0].Settings.Limits.Lines != 200 || r.state(t) != h.r.state(t) {
		t.Fatalf("%+v %v", appended, err)
	}
	if _, err := r.Open(doc("d3", 3, "USD", "10", 1500)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Open(inSpace("ws2", doc("d4", 1, "USD", "10", 1))); err != nil {
		t.Fatal(err)
	}
	ops = append(ops, journal.ops(t)...)
	if _, again, err := restart(t, h.clock, ops, raised); err != nil || len(again.ops(t)) != 0 {
		t.Fatalf("the same settings again: %v", err)
	}
	if _, _, err := restart(t, h.clock, ops, testSettings()); !errors.Is(err, ErrJournal) {
		t.Fatalf("a stored run above the current part limit: %v", err)
	}
	for name, change := range map[string]func(*Settings){
		"runs": func(s *Settings) { s.Limits.Runs = 2 }, "workspaces": func(s *Settings) { s.Limits.Workspaces = 1 }, "total": func(s *Settings) { s.Limits.Runs, s.Limits.TotalRuns = 3, 3 },
		"rounding": func(s *Settings) { s.Rounding = map[string]string{"USD": "0.01"} }, "parts": func(s *Settings) { s.Limits.Parts = 1499 }, "lines": func(s *Settings) { s.Limits.Lines = 1 }} {
		lowered := raisedSettings()
		change(&lowered)
		if name == "lines" {
			r, _, err := restart(t, h.clock, ops, lowered)
			if err != nil {
				t.Fatalf("one line per run still holds what is stored: %v", err)
			}
			if _, err := r.Explain("ws2", "d4", explain("l9", Tax, "1", "tax-9")); err != nil {
				t.Fatal(err)
			}
			if _, err := r.Explain("ws2", "d4", explain("l8", Tax, "1", "tax-8")); !errors.Is(err, ErrLimit) {
				t.Fatalf("the current line limit is not in force: %v", err)
			}
			continue
		}
		if r, _, err := restart(t, h.clock, ops, lowered); !errors.Is(err, ErrJournal) || !r.Failed() {
			t.Errorf("%s below what is stored: %v", name, err)
		}
	}
	narrow := testSettings()
	narrow.Profile.InputIntegerDigits = 1
	narrow.Profile.Revision = "2"
	if _, _, err := restart(t, h.clock, ops[:9], narrow); !errors.Is(err, ErrJournal) {
		t.Fatalf("stored amounts beyond the current decimal profile: %v", err)
	}
	if _, _, err := restart(t, h.clock, ops[:2], narrow); err != nil {
		t.Fatalf("a narrower decimal profile with nothing stored: %v", err)
	}
	tampered := append(append([]Op(nil), ops[:9]...), Op{Kind: OpSettings, At: ops[8].At, Settings: &Settings{Limits: testLimits(), Profile: testSpec()}})
	tampered[len(tampered)-1].Settings.Limits.Parts = 100
	tampered = append(tampered, Op{Kind: OpOpen, At: ops[8].At, Version: 2, Spec: &RunSpec{WorkspaceID: "ws1", ID: "big", Basis: ProviderDocument, Issuer: "aws", Account: "acct-2", Document: "inv-9",
		Revision: 1, Currency: "USD", Total: "1", Input: "m", Parts: 500, Rounding: "0"}})
	if _, _, err := restart(t, h.clock, tampered, raised); !errors.Is(err, ErrJournal) {
		t.Fatalf("a run above the recorded part limit replays under the current one: %v", err)
	}
}

func TestAFailedWriteStopsTheRegistry(t *testing.T) {
	for name, act := range map[string]func(h *harness) error{
		"open":     func(h *harness) error { return second(h.r.Open(doc("d2", 1, "KRW", "10", 1))) },
		"post":     func(h *harness) error { return second(h.r.Post("ws1", "d1", bill("p1", "10"))) },
		"explain":  func(h *harness) error { return second(h.r.Explain("ws1", "d1", explain("l1", Tax, "1", "t"))) },
		"close":    func(h *harness) error { return third(h.r.Close("ws1", "d1")) },
		"void":     func(h *harness) error { return h.r.Void("ws1", "d1", WrongFigures) },
		"propose":  func(h *harness) error { return second(h.r.ProposeProfile(1, only(InternalCost), "alice")) },
		"approve":  func(h *harness) error { return second(h.r.ApproveProfile(2, []Basis{InternalCost}, "bob", allowAll)) },
		"withdraw": func(h *harness) error { return h.r.WithdrawProfile(2, []Basis{InternalCost}, "alice") },
	} {
		h, journal := journaled(t)
		h.open(doc("d1", 1, "USD", "10", 1))
		if name == "approve" || name == "withdraw" {
			if _, err := h.r.ProposeProfile(1, only(InternalCost), "alice"); err != nil {
				t.Fatal(err)
			}
		}
		if name == "close" {
			h.post("d1", bill("p1", "10"))
		}
		kept := journal.ops(t)
		journal.fail = true
		if err := act(h); !errors.Is(err, ErrJournal) || !h.r.Failed() {
			t.Fatalf("%s: %v", name, err)
		}
		journal.fail = false
		for index, refused := range []error{second(h.r.Run("ws1", "d1")), second(h.r.Readiness("ws1", "d1")), second(h.r.Post("ws1", "d1", bill("p9", "1"))), second(h.r.ActiveProfile()),
			second(h.r.PendingProfile()), second(h.r.Current("ws1", "aws", "acct-1", "inv-100")), second(h.r.Lines("ws1", "d1", 0, 1)), second(h.r.RunProfile("ws1", "d1")), second(h.r.ProfileVersion(1))} {
			if !errors.Is(refused, ErrJournal) {
				t.Errorf("%s: call %d after a failed write: %v", name, index, refused)
			}
		}
		if len(journal.ops(t)) != len(kept) {
			t.Fatalf("%s: a stopped registry wrote", name)
		}
		restored, _, err := restart(t, h.clock, kept, testSettings())
		if err != nil {
			t.Fatal(name, err)
		}
		if view, err := restored.Run("ws1", "d1"); err != nil || view.State != Open || view.Lines != 0 {
			t.Fatalf("%s: the restart holds the change that was not written: %+v %v", name, view, err)
		}
	}
	journal := &memoryJournal{fail: true}
	clock := &testClock{at: start}
	r, err := NewRegistry(testLimits(), testRounding, testProfile(t), clock.read)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Restore(nil, journal, testSettings(), DefaultProfile()); !errors.Is(err, ErrJournal) || !r.Failed() {
		t.Fatalf("a settings record that was not written: %v", err)
	}
}

func TestConcurrentWritersReplayInLockOrder(t *testing.T) {
	h, journal := journaled(t)
	var group sync.WaitGroup
	for worker := 0; worker < 6; worker++ {
		group.Add(1)
		go func(worker int) {
			defer group.Done()
			space := fmt.Sprintf("ws%d", worker%3)
			for step := 0; step < 40; step++ {
				id := fmt.Sprintf("w%d-%d", worker, step)
				spec := doc(id, 1, "USD", "10", 1)
				spec.WorkspaceID, spec.Document = space, id
				if step%3 == 0 {
					spec = priced(id)
					spec.WorkspaceID, spec.Charge = space, id
				}
				if _, err := h.r.Open(spec); err != nil && !errors.Is(err, ErrScopeUndetermined) {
					t.Error(err)
					return
				}
				h.r.Post(space, id, bill("p", "10"))
				h.r.Close(space, id)
				h.r.Readiness(space, id)
			}
		}(worker)
	}
	group.Add(1)
	go func() {
		defer group.Done()
		for round := 0; round < 30; round++ {
			active, err := h.r.ActiveProfile()
			if err != nil {
				t.Error(err)
				return
			}
			next := only(ProviderDocument)
			if active.Version%2 == 0 {
				next = DefaultProfile()
			}
			proposed, err := h.r.ProposeProfile(active.Version, next, people[round%2])
			if err == nil {
				_, err = h.r.ApproveProfile(proposed.Version, proposed.Profile.Bases, people[(round+1)%2], allowAll)
			}
			if err != nil {
				t.Error(err)
				return
			}
		}
	}()
	group.Wait()
	restored, _, err := restart(t, h.clock, journal.ops(t), testSettings())
	if err != nil {
		t.Fatal(err)
	}
	if restored.state(t) != h.r.state(t) {
		t.Fatal("concurrent writers did not replay to the same state")
	}
}

func TestAProfileApprovalIsBoundToTheProposedBases(t *testing.T) {
	h, journal := journaled(t)
	reviewed := []Basis{ProviderDocument}
	if _, err := h.r.ProposeProfile(1, only(ProviderDocument), "alice"); err != nil {
		t.Fatal(err)
	}
	if err := h.r.WithdrawProfile(2, reviewed, "alice"); err != nil {
		t.Fatal(err)
	}
	replaced, err := h.r.ProposeProfile(1, only(InternalCost, IndependentPrice), "alice")
	if err != nil || replaced.Version != 2 {
		t.Fatal(replaced, err)
	}
	written, before := len(journal.ops(t)), h.r.state(t)
	wantErr(t, second(h.r.ApproveProfile(2, reviewed, "bob", allowAll)), ErrConflict, "an approval of the bases that were withdrawn")
	wantErr(t, h.r.WithdrawProfile(2, reviewed, "alice"), ErrConflict, "a withdrawal of the bases that were withdrawn")
	wantErr(t, second(h.r.ApproveProfile(2, nil, "bob", allowAll)), ErrInvalid, "an approval without bases")
	wantErr(t, second(h.r.ApproveProfile(2, []Basis{InternalCost, InternalCost}, "bob", allowAll)), ErrInvalid, "an approval with a repeated basis")
	if len(journal.ops(t)) != written || h.r.state(t) != before {
		t.Fatal("a refused approval changed the profile")
	}
	if pending, err := h.r.PendingProfile(); err != nil || pending.Proposed != replaced.Proposed || fmt.Sprint(pending.Profile.Bases) != "[independent_price internal_cost]" {
		t.Fatal(pending, err)
	}
	done, err := h.r.ApproveProfile(2, []Basis{InternalCost, IndependentPrice}, "bob", allowAll)
	if err != nil || done.State != ProfileActive || fmt.Sprint(done.Profile.Bases) != "[independent_price internal_cost]" {
		t.Fatal(done, err)
	}
	wantErr(t, second(h.r.ApproveProfile(2, reviewed, "bob", allowAll)), ErrConflict, "a repeat that names other bases")
	if again, err := h.r.ApproveProfile(2, done.Profile.Bases, "bob", allowAll); err != nil || fmt.Sprint(again) != fmt.Sprint(done) {
		t.Fatal(again, err)
	}
	ops := journal.ops(t)
	last := ops[len(ops)-1]
	if last.Kind != OpProfileApprove || last.Profile == nil || fmt.Sprint(last.Profile.Bases) != "[independent_price internal_cost]" {
		t.Fatalf("%+v", last)
	}
	restored, _, err := restart(t, h.clock, ops, testSettings())
	if err != nil || restored.state(t) != h.r.state(t) {
		t.Fatal("a journal with bound decisions does not replay", err)
	}
	settled := *last.Profile
	for name, change := range map[string]func(p *Profile){
		"other bases":         func(p *Profile) { p.Bases = reviewed },
		"another provisional": func(p *Profile) { p.Provisional = !p.Provisional },
		"bases out of order":  func(p *Profile) { p.Bases = []Basis{InternalCost, IndependentPrice} },
		"another price rule":  func(p *Profile) { p.PriceEvidence = "other" },
		"no bases at all":     func(p *Profile) { p.Bases = nil },
	} {
		made := settled
		made.Bases = append([]Basis(nil), settled.Bases...)
		change(&made)
		forged := append([]Op(nil), ops...)
		forged[len(forged)-1].Profile = &made
		if _, _, err := restart(t, h.clock, forged, testSettings()); err == nil {
			t.Fatalf("an approval record with %s replayed", name)
		}
	}
	forged := append([]Op(nil), ops...)
	for index, op := range forged {
		if op.Kind == OpProfileWithdraw {
			made := *op.Profile
			made.Provisional = !made.Provisional
			forged[index].Profile = &made
		}
	}
	if _, _, err := restart(t, h.clock, forged, testSettings()); err == nil {
		t.Fatal("a withdrawal record of another profile replayed")
	}
}

func TestAProfileJournalWithoutDecisionBasesReplaysUnchanged(t *testing.T) {
	h, journal := journaled(t)
	steps := []error{
		second(h.r.ProposeProfile(1, only(ProviderDocument), "alice")), h.r.WithdrawProfile(2, []Basis{ProviderDocument}, "alice"),
		second(h.r.ProposeProfile(1, only(ProviderDocument, InternalCost), "alice")), second(h.r.ApproveProfile(2, []Basis{ProviderDocument, InternalCost}, "bob", allowAll)),
	}
	for index, err := range steps {
		if err != nil {
			t.Fatal(index, err)
		}
	}
	var old []Op
	for _, op := range journal.ops(t) {
		if op.Kind == OpProfileApprove || op.Kind == OpProfileWithdraw {
			op.Profile = nil
		}
		line, err := json.Marshal(op)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(line, []byte(`"profile":{"name"`)) != (op.Kind == OpProfilePropose || op.Kind == OpProfileInstall) {
			t.Fatalf("%s", line)
		}
		var decoded Op
		decoder := json.NewDecoder(bytes.NewReader(line))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&decoded); err != nil {
			t.Fatal(err)
		}
		again, err := json.Marshal(decoded)
		if err != nil || !bytes.Equal(again, line) {
			t.Fatalf("a record without decision bases changes when written again:\n%s\n%s", line, again)
		}
		old = append(old, decoded)
	}
	restored, _, err := restart(t, h.clock, old, testSettings())
	if err != nil || restored.state(t) != h.r.state(t) {
		t.Fatal("a journal without decision bases does not replay", err)
	}
	if active, err := restored.ActiveProfile(); err != nil || active.Version != 2 || active.Approver != "bob" || fmt.Sprint(active.Profile.Bases) != "[provider_document internal_cost]" {
		t.Fatal(active, err)
	}
}
