package vmhistory

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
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

func (m *memoryJournal) Size() int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	var total int64
	for _, line := range m.lines {
		total += int64(len(line)) + RecordFrame
	}
	return total
}

func (m *memoryJournal) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.lines)
}

func decodeOp(t testing.TB, line []byte) Op {
	t.Helper()
	var op Op
	decoder := json.NewDecoder(bytes.NewReader(line))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&op); err != nil {
		t.Fatalf("%v: %s", err, line)
	}
	return op
}

func (m *memoryJournal) ops(t testing.TB) []Op {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Op, 0, len(m.lines))
	for _, line := range m.lines {
		out = append(out, decodeOp(t, line))
	}
	return out
}

func journalSettings() Settings {
	limits := testLimits()
	limits.Page = 50
	return Settings{Limits: limits, JournalBytes: 1 << 30, WorkspaceBytes: 1 << 29}
}

func restart(t testing.TB, clock *testClock, ops []Op, settings Settings, ports Ports) (*Registry, *memoryJournal, error) {
	t.Helper()
	r, err := NewRegistry(settings.Limits, clock.read)
	if err != nil {
		t.Fatal(err)
	}
	r.Wire(ports)
	journal := &memoryJournal{}
	return r, journal, r.Restore(ops, journal, settings, DefaultProfile())
}

func journaled(t testing.TB, settings Settings, ports Ports) (*harness, *memoryJournal) {
	t.Helper()
	clock := &testClock{at: start}
	r, journal, err := restart(t, clock, nil, settings, ports)
	if err != nil {
		t.Fatal(err)
	}
	return &harness{t: t, r: r, clock: clock}, journal
}

func (r *Registry) state() string {
	var out []string
	r.mu.Lock()
	out = append(out, fmt.Sprintf("admitted %d spent %v", len(r.locks), r.spent))
	for ws, book := range r.zones {
		for _, held := range book.entries {
			out = append(out, fmt.Sprintf("zone %s %+v", ws, book.view(held)))
		}
		if book.pending != nil {
			out = append(out, fmt.Sprintf("zone %s pending %+v", ws, book.view(book.pending)))
		}
	}
	for ws, held := range r.marks {
		for key, mark := range held.latest {
			out = append(out, fmt.Sprintf("checkpoint %s %s %+v expired=%+v", ws, key, mark, held.expired[key]))
		}
	}
	spaces, locks := map[string]map[string]*source{}, map[string]*sync.Mutex{}
	for id, sources := range r.workspaces {
		spaces[id], locks[id] = sources, r.locks[id]
	}
	r.mu.Unlock()
	for ws, sources := range spaces {
		locks[ws].Lock()
		unlock := locks[ws].Unlock
		for name, home := range sources {
			prefix := ws + "/" + name
			out = append(out, fmt.Sprintf("source %s sequence=%d pending=%d", prefix, home.sequence, home.pending))
			for id, owner := range home.assets {
				var live, meters, groups, on, hosting []string
				for _, held := range owner.live {
					live = append(live, held.spec.ID)
				}
				for _, held := range owner.counters {
					meters = append(meters, held.spec.ID)
				}
				for _, held := range owner.groups {
					groups = append(groups, held.spec.ID)
				}
				for _, held := range owner.on {
					on = append(on, held.spec.ID)
				}
				for _, held := range owner.hosting {
					hosting = append(hosting, held.spec.ID)
				}
				sort.Strings(hosting)
				out = append(out, fmt.Sprintf("asset %s/%s %+v %s spans=%d placed=%d change=%d live=%v counters=%v groups=%v on=%v hosting=%v", prefix, id, owner.spec, owner.print, owner.spans, owner.placed, owner.change, live, meters, groups, on, hosting))
			}
			for id, held := range home.spans {
				out = append(out, fmt.Sprintf("span %s/%s %+v %s %s %s %s", prefix, id, held.spec, held.print, held.state, held.reason, held.owner.spec.ID))
			}
			for id, held := range home.placements {
				out = append(out, fmt.Sprintf("placement %s/%s %+v %s %s %s", prefix, id, held.spec, held.print, held.state, held.reason))
			}
			for id, held := range home.groups {
				out = append(out, fmt.Sprintf("group %s/%s %+v %s %s %s", prefix, id, held.spec, held.print, held.state, held.reason))
			}
			for id, held := range home.losses {
				out = append(out, fmt.Sprintf("loss %s/%s %+v %s %s %s", prefix, id, held.spec, held.state, held.reason, held.owner.spec.ID))
			}
			for id, held := range home.proposals {
				view, _ := json.Marshal(held.view())
				out = append(out, fmt.Sprintf("proposal %s/%s %s", prefix, id, view))
			}
			for id, held := range home.aggregates {
				spec, _ := json.Marshal(held.spec)
				out = append(out, fmt.Sprintf("aggregate %s/%s %s %s %s", prefix, id, held.state, held.owner.spec.ID, spec))
			}
			for id, held := range home.maps {
				out = append(out, fmt.Sprintf("map %s/%s %+v %s %s", prefix, id, held.spec, held.state, held.reason))
			}
			for id, held := range home.scopes {
				out = append(out, fmt.Sprintf("scope %s/%s %+v %s %s", prefix, id, held.spec, held.state, held.reason))
			}
			for key, held := range home.scoped {
				var ids []string
				for _, each := range held {
					ids = append(ids, each.spec.ID)
				}
				out = append(out, fmt.Sprintf("scoped %s/%s %v", prefix, key, ids))
			}
			for key, held := range home.keyed {
				var ids []string
				for _, each := range held {
					ids = append(ids, each.spec.ID)
				}
				out = append(out, fmt.Sprintf("keyed %s/%s %v", prefix, key, ids))
			}
			for id, held := range home.records {
				spec, _ := json.Marshal(held.spec)
				out = append(out, fmt.Sprintf("attribution %s/%s %s %s %s %s %s", prefix, id, held.state, held.owner.spec.ID, held.actor, held.at, spec))
			}
			for id, held := range home.statements {
				spec, _ := json.Marshal(held.spec)
				out = append(out, fmt.Sprintf("statement %s/%s %s %s %s", prefix, id, held.actor, held.at, spec))
			}
			for key, held := range home.claims {
				out = append(out, fmt.Sprintf("claims %s/%v %d", prefix, key, len(held)))
			}
			for id, held := range home.quantities {
				spec, _ := json.Marshal(held.spec)
				out = append(out, fmt.Sprintf("quantity %s/%s %s %s %s", prefix, id, held.actor, held.at, spec))
			}
			for vm, held := range home.qclaims {
				out = append(out, fmt.Sprintf("qclaims %s/%s %+v", prefix, vm, held))
			}
			for id, count := range home.citing {
				out = append(out, fmt.Sprintf("citing %s/%s %d", prefix, id, count))
			}
			for id, owner := range home.assets {
				var ids []string
				for _, held := range owner.records {
					ids = append(ids, held.id)
				}
				out = append(out, fmt.Sprintf("asset records %s/%s %v", prefix, id, ids))
			}
			for id, owner := range home.assets {
				var ids []string
				for _, held := range owner.aggregates {
					ids = append(ids, held.id)
				}
				out = append(out, fmt.Sprintf("asset aggregates %s/%s %v evicted=%+v", prefix, id, ids, owner.evicted))
			}
			for id, twins := range home.uuids {
				var ids []string
				for _, twin := range twins {
					ids = append(ids, twin.spec.ID)
				}
				sort.Strings(ids)
				out = append(out, fmt.Sprintf("uuid %s/%s %v", prefix, id, ids))
			}
			for id, meter := range home.counters {
				var parts []string
				for _, held := range meter.readings {
					parts = append(parts, fmt.Sprintf("%+v %s %s %s %s", held.spec, held.print, held.micro, held.state, held.reason))
				}
				sort.Strings(parts)
				var live []int64
				for _, held := range meter.live {
					live = append(live, held.spec.At.Unix())
				}
				out = append(out, fmt.Sprintf("counter %s/%s %+v %s %s %s %v live=%v gone=%v buried=%d", prefix, id, meter.spec, meter.print, meter.state, meter.reason, parts, live, meter.gone, meter.buried))
			}
		}
		unlock()
	}
	sort.Strings(out)
	r.pmu.RLock()
	for _, held := range r.versions {
		out = append(out, fmt.Sprintf("profile %+v", r.viewOf(held)))
	}
	if r.pending != nil {
		out = append(out, fmt.Sprintf("pending %+v", r.viewOf(r.pending)))
	}
	r.pmu.RUnlock()
	return strings.Join(out, "\n")
}

func (h *harness) replayed(journal *memoryJournal, settings Settings, ports Ports) (*Registry, *memoryJournal) {
	h.t.Helper()
	r, again, err := restart(h.t, &testClock{at: h.clock.at}, journal.ops(h.t), settings, ports)
	if err != nil {
		h.t.Fatal(err)
	}
	if got, want := r.state(), h.r.state(); got != want {
		h.t.Fatalf("replay differs from the live state:\n%s\n---\n%s", want, got)
	}
	return r, again
}

func host(id string) Asset {
	return alter(machine(id), func(a *Asset) { a.Kind = Host })
}

func energyInterval(id, asset string) Counter {
	return Counter{ID: id, Asset: asset, Unit: "J", MaxGap: 3600, Quantity: QuantityEnergy, Kind: KindInterval, Role: RolePrimary, Interval: 300, Origins: delivery()}
}

func samples(first, count int, record int) []Sample {
	out := make([]Sample, count)
	for index := range out {
		out[index] = Sample{At: at(first).Unix() + int64(index)*300, Value: fmt.Sprintf("%d.25", 1000+index), Generation: 1, Revision: 1, Record: record + index}
	}
	return out
}

func fullHistory(t *testing.T) (*harness, *memoryJournal, collections) {
	standings := collections{}
	port := &usesPort{answer: UseFree}
	h, journal := journaled(t, journalSettings(), Ports{Collections: standings, Uses: port})
	h.asset(machine("vm-1"))
	h.asset(host("host-a"))
	h.asset(alter(machine("vm-1"), func(a *Asset) { a.Revision, a.InstanceUUID = 2, "0123abcd-0000-4000-8000-00000000000a" }))
	h.span(sized("s1", "vm-1", 0, 4, "2", "4 GiB", "", "org-a"))
	h.span(sized("s2", "vm-1", 4, 6, "2", "4 GiB", "", "org-a"))
	steps := []error{
		second(h.r.PutPlacement("ws1", "vc-1", Placement{ID: "p1", VM: "vm-1", Host: "host-a", From: at(0), To: at(4), Basis: BasisEvent, Origins: delivery()})),
		second(h.r.PutPlacement("ws1", "vc-1", Placement{ID: "p2", VM: "vm-1", Host: "host-a", From: at(4), To: at(6), Basis: BasisEvent, Origins: delivery()})),
		second(h.r.PutCounter("ws1", "vc-1", hb200(Counter{ID: "c1", Asset: "host-a", Unit: "kWh", MaxGap: 3600}))),
		second(h.r.PutCounter("ws1", "vc-1", hb200(Counter{ID: "c2", Asset: "host-a", Unit: "kWh", MaxGap: 3600}))),
		second(h.r.PutCounter("ws1", "vc-1", hb200(Counter{ID: "c3", Asset: "host-a", Unit: "kWh", MaxGap: 3600}))),
		second(h.r.PutReadings("ws1", "vc-1", "c1", []Reading{rd(0, "1", 1), rd(1, "2", 1), rd(2, "3", 1)})),
	}
	standings["col-1"] = Superseded
	again := from("col-2")
	steps = append(steps,
		h.r.PutAsset("ws1", "vc-1", alter(host("host-a"), func(a *Asset) { a.Origins = again })),
		second(h.r.PutSpan("ws1", "vc-1", alter(sized("s1", "vm-1", 0, 4, "2", "4 GiB", "", "org-a"), func(s *Span) { s.Origins = again }))),
		second(h.r.PutPlacement("ws1", "vc-1", Placement{ID: "p1", VM: "vm-1", Host: "host-a", From: at(0), To: at(4), Basis: BasisEvent, Origins: again})),
		second(h.r.PutCounter("ws1", "vc-1", hb200(Counter{ID: "c1", Asset: "host-a", Unit: "kWh", MaxGap: 3600, Origins: again}))),
		second(h.r.PutReadings("ws1", "vc-1", "c1", []Reading{alter(rd(1, "2", 1), func(x *Reading) { x.Origins = again }), alter(rd(3, "4", 1), func(x *Reading) { x.Origins = again })})),
		second(h.r.VoidReading("ws1", "vc-1", "c1", at(0), 1, WithdrawnAtSource)),
		second(h.r.VoidSpan("ws1", "vc-1", "s2", WithdrawnAtSource)),
		second(h.r.VoidPlacement("ws1", "vc-1", "p2", WithdrawnAtSource)),
		second(h.r.VoidCounter("ws1", "vc-1", "c3", WithdrawnAtSource)),
	)
	delete(standings, "col-1")
	for _, err := range steps {
		if err != nil {
			t.Fatal(err)
		}
	}
	h.approved(Proposal{ID: "op-span", Kind: ProposeSpan, Span: func() *Span { s := operatorSpan("op", "vm-1", 4, 6); return &s }()})
	group := Proposal{ID: "g1", Kind: ProposeMeterGroup, Group: &MeterGroup{ID: "g1", Asset: "host-a", Group: GroupEnergy, Members: []string{"c1", "c2"}, Additive: true}}
	h.approved(group)
	h.approved(Proposal{ID: "l1", Kind: ProposeAcceptLoss, Loss: &AcceptLoss{ID: "loss-1", Asset: "host-a", Group: GroupEnergy, From: at(0), To: at(1), Reference: "INC-1"}})
	h.approved(Proposal{ID: "l2", Kind: ProposeAcceptLoss, Loss: &AcceptLoss{ID: "loss-2", Asset: "host-a", Group: GroupEnergy, From: at(1), To: at(2), Reference: "INC-2"}})
	h.approved(Proposal{ID: "l3", Kind: VoidLossProposal, Target: "loss-2", Reason: WrongReport})
	if _, err := h.r.Propose("ws1", "vc-1", Proposal{ID: "w1", Kind: VoidGroupProposal, Target: "g1", Reason: ByOperator}, "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.WithdrawProposal("ws1", "vc-1", "w1", "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.Propose("ws1", "vc-1", Proposal{ID: "x1", Kind: VoidSpanProposal, Target: "s1", Reason: WrongReport}, "carol"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.CloseProposal("ws1", "vc-1", "x1", "rights-sweep", onlyBob); err != nil {
		t.Fatal(err)
	}
	changed := DefaultProfile()
	changed.StillSeconds = 7200
	for index, decide := range []func(int) error{
		func(n int) error { return second(h.r.ApproveProfile(n, "bob", everyone)) },
		func(n int) error { return h.r.WithdrawProfile(n, "alice") },
		func(n int) error { return second(h.r.CloseProfile(n, "rights-sweep", onlyBob)) },
	} {
		changed.StillSeconds = 7200 + int64(index)*300
		active, err := h.r.ActiveProfile()
		if err != nil {
			t.Fatal(err)
		}
		view, err := h.r.ProposeProfile(active.Version, changed, "alice")
		if err != nil {
			t.Fatal(index, err)
		}
		if err := decide(view.Version); err != nil {
			t.Fatal(index, err)
		}
	}
	h.clock.advance(time.Minute)
	window := Window{ID: "samples-1", Collection: "col-9", Artifact: "art-9", Facts: []Fact{
		{Record: 1, Asset: &Asset{ID: "host-b", Kind: Host, Created: october.Add(-10 * day), Revision: 1}},
		{Record: 2, Counter: func() *Counter { c := energyInterval("e1", "host-b"); c.Origins = nil; return &c }()},
		{Series: &Series{Counter: "e1", Samples: samples(1, 8, 10)}},
		{Record: 4, Span: func() *Span { s := sized("s9", "host-b", 0, 2, "32", "", "", ""); s.Origins = nil; return &s }()},
	}}
	if changed, err := h.r.ApplyWindow("ws1", "vc-1", window); err != nil || changed != 11 {
		t.Fatalf("window: %d %v", changed, err)
	}
	for _, mark := range []Checkpoint{{Stream: StreamSamples, From: october, To: october.Add(time.Hour), Collection: "col-9"},
		{Stream: StreamSamples, From: october.Add(time.Hour), To: october.Add(2 * time.Hour), Collection: "col-9", Expired: true}} {
		if changed, err := h.r.PutCheckpoint("ws1", "vc-1", mark); err != nil || !changed {
			t.Fatalf("checkpoint: %v %v", changed, err)
		}
	}
	return h, journal, standings
}

var allKinds = []string{OpSettings, OpProfileInstall, OpProfilePropose, OpProfileApprove, OpProfileWithdraw, OpProfileClose, OpAdmit, OpAsset, OpSpan, OpPlacement, OpCounter, OpReadings,
	OpOriginAdd, OpSpanVoid, OpPlacementVoid, OpCounterVoid, OpReadingVoid, OpProposal, OpProposalApprove, OpProposalWithdraw, OpProposalClose, OpWindow, OpWindowApplied,
	OpCheckpoint}

func TestEveryOpKindRoundTripsByteIdenticallyAndIsPinned(t *testing.T) {
	_, journal, _ := fullHistory(t)
	firsts := map[string]string{}
	for index, line := range journal.lines {
		op := decodeOp(t, line)
		again, err := json.Marshal(op)
		if err != nil || !bytes.Equal(again, line) {
			t.Fatalf("record %d does not re-encode byte-identically:\n%s\n%s", index+1, line, again)
		}
		if _, seen := firsts[op.Kind]; !seen {
			sum := sha256.Sum256(line)
			firsts[op.Kind] = hex.EncodeToString(sum[:8])
		}
	}
	pins := map[string]string{}
	for _, kind := range allKinds {
		if firsts[kind] == "" {
			t.Errorf("the history writes no %s record", kind)
		}
		pins[kind] = firsts[kind]
	}
	if len(firsts) != len(allKinds) {
		t.Errorf("record kinds %v", firsts)
	}
	want := map[string]string{
		"admit":             "a4f9236f3d1e7875",
		"asset":             "32b649c41c67ddf5",
		"counter":           "116c16d06c500dbb",
		"counter_void":      "1c7b2a843f875aa9",
		"origin_add":        "fb3f90fcbca26098",
		"placement":         "4b90ae02b05c264e",
		"placement_void":    "ff5e58656ab094fa",
		"profile_approve":   "1d05507c25332c95",
		"profile_close":     "1604af5004cac8d0",
		"profile_install":   "e77bbdfabccd247c",
		"profile_propose":   "0bb04c0434cb5324",
		"profile_withdraw":  "a598a5eb4bece416",
		"proposal":          "9585941c396f30f5",
		"proposal_approve":  "eec8a276a533cfe4",
		"proposal_close":    "f49863aaca473416",
		"proposal_withdraw": "7bc742998cd3bfe1",
		"reading_void":      "e8960e114a5f4ff0",
		"readings":          "fc70e3acbb7e68a8",
		"settings":          "fdae5760127025e5",
		"span":              "064cc6c8be921df2",
		"span_void":         "05bdec0cc7def5be",
		"window":            "26b5cd224d6a573b",
		"window_applied":    "62d75c1db273e0e1",
		"checkpoint":        "31b2c5db3cb3829f",
	}
	for kind, sum := range pins {
		if want[kind] != sum {
			t.Errorf("%s pin moved: %s", kind, sum)
		}
	}
}

func TestARestartReplaysToTheIdenticalState(t *testing.T) {
	h, journal, standings := fullHistory(t)
	ports := Ports{Collections: standings, Uses: &usesPort{answer: UseHeld}}
	r, again := h.replayed(journal, journalSettings(), ports)
	if again.count() != 0 {
		t.Fatalf("an unchanged restart wrote %d records", again.count())
	}
	if r.spentBy("ws1") == 0 || r.spentBy("ws1") != h.r.spentBy("ws1") {
		t.Fatalf("workspace journal bytes %d against %d", r.spentBy("ws1"), h.r.spentBy("ws1"))
	}
	changed := journalSettings()
	changed.Limits.Readings = 41
	r2, written, err := restart(t, h.clock, journal.ops(t), changed, ports)
	if err != nil || r2.state() != h.r.state() {
		t.Fatal(err)
	}
	if ops := written.ops(t); len(ops) != 1 || ops[0].Kind != OpSettings || ops[0].Settings.Limits.Readings != 41 {
		t.Fatalf("a changed restart records the settings first: %+v", ops)
	}
	held, err := r2.Held("ws1")
	if err != nil || held.JournalBytes != h.r.spentBy("ws1") || held.Readings != 12 {
		t.Fatalf("%+v %v", held, err)
	}
	tight := journalSettings()
	tight.Limits.Readings = 3
	if _, _, err := restart(t, h.clock, journal.ops(t), tight, ports); !errors.Is(err, ErrJournal) {
		t.Fatalf("settings that no longer hold the state: %v", err)
	}
}

func TestReplayAcceptsRecordTimesThatAreNotMonotonic(t *testing.T) {
	h, journal := journaled(t, journalSettings(), Ports{Collections: collections{}})
	h.asset(machine("vm-1"))
	if err := h.r.PutAsset("ws2", "vc-1", machine("vm-1")); err != nil {
		t.Fatal(err)
	}
	h.clock.advance(time.Hour)
	h.span(sized("s1", "vm-1", 0, 4, "2", "", "", ""))
	ops := journal.ops(t)
	last := len(ops) - 1
	if ops[last].Kind != OpSpan || ops[last-1].Workspace != "ws2" {
		t.Fatalf("%+v", ops[last-1:])
	}
	ops[last-1].At = ops[last].At.Add(time.Minute)
	r, _, err := restart(t, h.clock, ops, journalSettings(), Ports{Collections: collections{}})
	if err != nil || r.state() != h.r.state() {
		t.Fatalf("a later record with an earlier time: %v", err)
	}
	if r.now.Before(ops[last-1].At) {
		t.Fatalf("the registry clock went back to %v", r.now)
	}
}

func TestForgedOrInconsistentRecordsAreRefused(t *testing.T) {
	h, journal, standings := fullHistory(t)
	ports := Ports{Collections: standings, Uses: &usesPort{answer: UseFree}}
	base := journal.ops(t)
	find := func(kind string) int {
		for index, op := range base {
			if op.Kind == kind {
				return index
			}
		}
		t.Fatalf("no %s", kind)
		return 0
	}
	edit := func(index int, change func(*Op)) []Op {
		out := append([]Op(nil), base...)
		op := out[index]
		change(&op)
		out[index] = op
		return out
	}
	remove := func(index int) []Op { return append(append([]Op(nil), base[:index]...), base[index+1:]...) }
	repeat := func(index int) []Op {
		return append(append(append([]Op(nil), base[:index+1]...), base[index]), base[index+1:]...)
	}
	window, marker := find(OpWindow), find(OpWindowApplied)
	for name, ops := range map[string][]Op{
		"no settings first":           base[1:],
		"a record without time":       edit(3, func(op *Op) { op.At = time.Time{} }),
		"an unknown kind":             edit(3, func(op *Op) { op.Kind = "asset_merge" }),
		"an admission repeated":       repeat(find(OpAdmit)),
		"an asset without admission":  remove(find(OpAdmit)),
		"an asset repeated":           repeat(find(OpAsset)),
		"an origin added twice":       repeat(find(OpOriginAdd)),
		"an origin add as a new fact": edit(find(OpOriginAdd), func(op *Op) { op.Kind = OpAsset }),
		"a fact as an origin add":     edit(find(OpSpan), func(op *Op) { op.Kind = OpOriginAdd }),
		"two payloads":                edit(find(OpSpan), func(op *Op) { op.Asset = &Asset{} }),
		"a kind with the wrong payload": edit(find(OpCounter), func(op *Op) {
			op.Kind = OpPlacement
		}),
		"readings repeated":           repeat(find(OpReadings)),
		"a void repeated":             repeat(find(OpSpanVoid)),
		"an approval by the proposer": edit(find(OpProposalApprove), func(op *Op) { op.Actor = "alice" }),
		"a close without its reason":  edit(find(OpProposalClose), func(op *Op) { op.Reason = "" }),
		"a profile record repeated":   repeat(find(OpProfileApprove)),
		"a marker without records":    remove(window),
		"a marker counting more": edit(marker, func(op *Op) {
			op.Window = &Window{ID: op.Window.ID, Parts: op.Window.Parts, Count: op.Window.Count + 1}
		}),
		"a marker for more parts": edit(marker, func(op *Op) {
			op.Window = &Window{ID: op.Window.ID, Parts: op.Window.Parts + 1, Count: op.Window.Count}
		}),
		"a second part first": edit(window, func(op *Op) {
			op.Window = &Window{ID: op.Window.ID, Collection: "col-9", Artifact: "art-9", Part: 2, Facts: op.Window.Facts}
		}),
		"a window applied twice":    append(append([]Op(nil), base...), base[window], base[marker]),
		"settings in a fact record": edit(find(OpSpan), func(op *Op) { op.Settings = &Settings{} }),
		"an empty window part":      edit(window, func(op *Op) { op.Window = &Window{ID: op.Window.ID, Collection: "col-9", Artifact: "art-9", Part: 1} }),
		"a window fact with a stated origin": edit(window, func(op *Op) {
			facts := append([]Fact(nil), op.Window.Facts...)
			asset := *facts[0].Asset
			asset.Origins = delivery()
			facts[0].Asset = &asset
			op.Window = &Window{ID: op.Window.ID, Collection: "col-9", Artifact: "art-9", Part: 1, Facts: facts}
		}),
	} {
		r, _, err := restart(t, h.clock, ops, journalSettings(), ports)
		if !errors.Is(err, ErrJournal) || !r.Failed() {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, _, err := restart(t, h.clock, base, journalSettings(), ports); err != nil {
		t.Fatalf("the unchanged journal: %v", err)
	}
}

func TestAFailedAppendStopsTheRegistryAndLeavesReadsTruthful(t *testing.T) {
	h, journal := journaled(t, journalSettings(), Ports{Collections: collections{}})
	h.asset(machine("vm-1"))
	h.span(sized("s1", "vm-1", 0, 4, "2", "", "", ""))
	before, written := h.r.state(), journal.count()
	journal.fail = true
	_, err := h.r.PutSpan("ws1", "vc-1", sized("s2", "vm-1", 4, 6, "2", "", "", ""))
	if !errors.Is(err, ErrJournal) || !h.r.Failed() {
		t.Fatalf("a failed append: %v", err)
	}
	if h.r.state() != before || journal.count() != written {
		t.Fatal("a failed append left its effect in memory")
	}
	journal.fail = false
	for name, err := range map[string]error{
		"asset":    h.r.PutAsset("ws1", "vc-1", machine("vm-2")),
		"span":     second(h.r.PutSpan("ws1", "vc-1", sized("s3", "vm-1", 6, 8, "2", "", "", ""))),
		"void":     second(h.r.VoidSpan("ws1", "vc-1", "s1", WithdrawnAtSource)),
		"window":   second(h.r.ApplyWindow("ws1", "vc-1", Window{ID: "w", Collection: "c", Artifact: "a", Facts: []Fact{{Asset: &Asset{ID: "x", Kind: VM, Created: october, Revision: 1}}}})),
		"propose":  second(h.r.Propose("ws1", "vc-1", Proposal{ID: "v", Kind: VoidSpanProposal, Target: "s1", Reason: ByOperator}, "alice")),
		"profile":  second(h.r.ProposeProfile(1, alter(DefaultProfile(), func(p *Profile) { p.StillSeconds = 600 }), "alice")),
		"readings": second(h.r.PutReadings("ws1", "vc-1", "c", []Reading{rd(1, "1", 1)})),
	} {
		wantErr(t, err, ErrJournal, name+" after the failure")
	}
	page, err := h.r.Spans("ws1", "vc-1", "vm-1", time.Time{}, 10)
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != "s1" {
		t.Fatalf("reads after the failure: %+v %v", page, err)
	}
	if journal.count() != written || h.r.state() != before {
		t.Fatal("a stopped registry wrote")
	}
}

func TestCapacityIsRefusedBeforeAppend(t *testing.T) {
	probe, probed := journaled(t, journalSettings(), Ports{Collections: collections{}})
	probe.asset(machine("vm-1"))
	settings := journalSettings()
	settings.WorkspaceBytes = probe.r.spentBy("ws1") + 100
	h, journal := journaled(t, settings, Ports{Collections: collections{}})
	h.asset(machine("vm-1"))
	before, written := h.r.state(), journal.count()
	err := h.r.PutAsset("ws1", "vc-1", machine("vm-2"))
	wantErr(t, err, ErrCapacity, "a workspace past its journal budget")
	if err.Error() != "capacity_exhausted" || h.r.Failed() || h.r.state() != before || journal.count() != written {
		t.Fatalf("a refusal at the budget wrote: %v", err)
	}
	if err := h.r.PutAsset("ws2", "vc-1", machine("vm-2")); err != nil {
		t.Fatalf("another workspace continues: %v", err)
	}
	total := journalSettings()
	total.JournalBytes = probed.Size() + 100
	g, _ := journaled(t, total, Ports{Collections: collections{}})
	g.asset(machine("vm-1"))
	wantErr(t, g.r.PutAsset("ws2", "vc-1", machine("vm-1")), ErrCapacity, "the installation journal bound")
	if g.r.Admitted() != 1 || g.r.Failed() {
		t.Fatalf("a refused admission was kept: %d", g.r.Admitted())
	}
}

func TestReplayRefusesAnInvalidRestore(t *testing.T) {
	clock := &testClock{at: start}
	r, _, err := restart(t, clock, nil, journalSettings(), Ports{})
	if err != nil {
		t.Fatal(err)
	}
	wantErr(t, r.Restore(nil, &memoryJournal{}, journalSettings(), DefaultProfile()), ErrConflict, "a second restore")
	for name, settings := range map[string]Settings{
		"no journal bound":   alter(journalSettings(), func(s *Settings) { s.JournalBytes = 0 }),
		"no workspace bound": alter(journalSettings(), func(s *Settings) { s.WorkspaceBytes = 0 }),
		"invalid limits":     alter(journalSettings(), func(s *Settings) { s.Limits.Batch = 0 }),
	} {
		fresh, err := NewRegistry(testLimits(), clock.read)
		if err != nil {
			t.Fatal(err)
		}
		wantErr(t, fresh.Restore(nil, &memoryJournal{}, settings, DefaultProfile()), ErrInvalid, name)
	}
	var missing *Registry
	wantErr(t, missing.Restore(nil, nil, journalSettings(), DefaultProfile()), ErrInvalid, "no registry")
	unjournaled, err := NewRegistry(testLimits(), clock.read)
	if err != nil {
		t.Fatal(err)
	}
	if err := unjournaled.Restore(nil, nil, journalSettings(), DefaultProfile()); err != nil || !strings.HasPrefix(unjournaled.state(), "admitted 0 spent map[]\nprofile {Version:1") {
		t.Fatalf("a restore without a recorder: %v %q", err, unjournaled.state())
	}
}

func TestRepeatedRecordsAreRefusedWithSeveralSources(t *testing.T) {
	ports := Ports{Collections: collections{}, Uses: &usesPort{answer: UseFree}}
	h, journal := journaled(t, journalSettings(), ports)
	for _, name := range []string{"vc-1", "vc-2", "vc-3"} {
		steps := []error{
			h.r.PutAsset("ws1", name, machine("vm-1")),
			h.r.PutAsset("ws1", name, host("host-a")),
			second(h.r.PutSpan("ws1", name, sized("s1", "vm-1", 0, 4, "2", "", "", ""))),
			second(h.r.PutPlacement("ws1", name, Placement{ID: "p1", VM: "vm-1", Host: "host-a", From: at(0), To: at(4), Basis: BasisEvent, Origins: delivery()})),
			second(h.r.PutCounter("ws1", name, hb200(Counter{ID: "c1", Asset: "host-a", Unit: "kWh", MaxGap: 3600}))),
			second(h.r.PutReadings("ws1", name, "c1", []Reading{rd(0, "1", 1), rd(1, "2", 1)})),
			second(h.r.Propose("ws1", name, Proposal{ID: "v1", Kind: VoidSpanProposal, Target: "s1", Reason: ByOperator}, "alice")),
		}
		for _, err := range steps {
			if err != nil {
				t.Fatal(name, err)
			}
		}
	}
	steps := []error{
		second(h.r.VoidSpan("ws1", "vc-1", "s1", WithdrawnAtSource)),
		second(h.r.VoidPlacement("ws1", "vc-2", "p1", WithdrawnAtSource)),
		second(h.r.VoidCounter("ws1", "vc-3", "c1", WithdrawnAtSource)),
		second(h.r.VoidReading("ws1", "vc-2", "c1", at(0), 1, WithdrawnAtSource)),
		second(h.r.WithdrawProposal("ws1", "vc-3", "v1", "alice")),
	}
	for _, err := range steps {
		if err != nil {
			t.Fatal(err)
		}
	}
	base := journal.ops(t)
	if _, _, err := restart(t, h.clock, base, journalSettings(), ports); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{OpSpanVoid, OpPlacementVoid, OpCounterVoid, OpReadingVoid, OpProposalWithdraw} {
		for index, op := range base {
			if op.Kind != kind {
				continue
			}
			ops := append(append(append([]Op(nil), base[:index+1]...), op), base[index+1:]...)
			if r, _, err := restart(t, h.clock, ops, journalSettings(), ports); !errors.Is(err, ErrJournal) || !r.Failed() {
				t.Errorf("a repeated %s: %v", kind, err)
			}
		}
	}
}

func TestAFailedAdmissionLeavesNoWorkspaceBehind(t *testing.T) {
	h, journal := journaled(t, journalSettings(), Ports{Collections: collections{}})
	h.asset(machine("vm-1"))
	spent, before := h.r.spentBy("ws1"), h.r.state()
	journal.fail = true
	wantErr(t, h.r.PutAsset("ws2", "vc-1", machine("vm-1")), ErrJournal, "an admission whose record fails")
	if h.r.Admitted() != 1 || h.r.spentBy("ws2") != 0 || h.r.spentBy("ws1") != spent || len(h.r.Workspaces()) != 1 || h.r.state() != before || !h.r.Failed() {
		t.Fatalf("the failed admission stayed: %d %v %s", h.r.Admitted(), h.r.Workspaces(), h.r.state())
	}
	journal.fail = false
	wantErr(t, h.r.PutAsset("ws2", "vc-1", machine("vm-1")), ErrJournal, "a stopped registry")
	if h.r.Admitted() != 1 {
		t.Fatal("a stopped registry admitted a workspace")
	}
}
