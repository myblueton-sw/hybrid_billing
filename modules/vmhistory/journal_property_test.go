package vmhistory

import (
	"fmt"
	"math/rand"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type replayer struct {
	t         *testing.T
	rnd       *rand.Rand
	h         *harness
	journal   *memoryJournal
	standings collections
	uses      *usesPort
	settings  Settings
	reached   map[string]int
}

func (g *replayer) pick(options ...string) string { return options[g.rnd.Intn(len(options))] }

func (g *replayer) where() (string, string) { return g.pick("ws1", "ws2"), g.pick("vc-1", "vc-2") }

func (g *replayer) origin() []Origin {
	return []Origin{{Collection: g.pick("col-a", "col-b", "col-c"), Artifact: "art", Record: g.rnd.Intn(5)}}
}

func (g *replayer) hour() time.Time { return at(g.rnd.Intn(24)) }

func (g *replayer) asset() Asset {
	id := g.pick("vm-1", "vm-2", "host-1", "host-2")
	spec := Asset{ID: id, Kind: VM, Created: october.Add(-time.Duration(1+g.rnd.Intn(2)) * day), Revision: 1 + g.rnd.Intn(3), Origins: g.origin()}
	if id[0] == 'h' {
		spec.Kind = Host
	}
	if g.rnd.Intn(5) == 0 {
		spec.Deleted = at(30 + g.rnd.Intn(40))
	}
	if g.rnd.Intn(4) == 0 {
		spec.InstanceUUID = g.pick("0123abcd-0000-4000-8000-00000000000a", "0123abcd-0000-4000-8000-00000000000b")
	}
	return spec
}

func (g *replayer) span() Span {
	first := g.rnd.Intn(40)
	spec := sized(fmt.Sprintf("s%d", g.rnd.Intn(8)), g.pick("vm-1", "vm-2", "host-1"), first, first+1+g.rnd.Intn(6), g.pick("1", "2", ""), g.pick("1 GiB", ""), "", g.pick("org-a", ""))
	spec.Basis, spec.Origins = Basis(g.pick("event", "bracketed", "extended", "")), g.origin()
	return spec
}

func (g *replayer) placement() Placement {
	first := g.rnd.Intn(40)
	return Placement{ID: fmt.Sprintf("p%d", g.rnd.Intn(6)), VM: g.pick("vm-1", "vm-2"), Host: g.pick("host-1", "host-2"), From: at(first), To: at(first + 1 + g.rnd.Intn(4)), Basis: BasisEvent, Origins: g.origin()}
}

func (g *replayer) counter() Counter {
	id := fmt.Sprintf("c%d", g.rnd.Intn(4))
	if id == "c0" || id == "c1" {
		return Counter{ID: id, Asset: g.pick("host-1", "host-2"), Unit: "J", MaxGap: 3600, Quantity: QuantityEnergy, Kind: KindInterval, Role: RolePrimary, Interval: 300, Origins: g.origin()}
	}
	return hb200(Counter{ID: id, Asset: g.pick("host-1", "vm-1"), Unit: "kWh", MaxGap: 3600, Origins: g.origin()})
}

func (g *replayer) readings() []Reading {
	var out []Reading
	seen := map[int64]bool{}
	for count := 1 + g.rnd.Intn(4); count > 0; count-- {
		moment := g.hour().Add(time.Duration(g.rnd.Intn(3)) * 300 * time.Second)
		if seen[moment.Unix()] {
			continue
		}
		seen[moment.Unix()] = true
		out = append(out, Reading{At: moment, Value: fmt.Sprint(g.rnd.Intn(50)), Generation: 1 + g.rnd.Intn(2), Revision: 1 + g.rnd.Intn(2), Origins: g.origin()})
	}
	return out
}

func (g *replayer) window() Window {
	w := Window{ID: fmt.Sprintf("w%d", g.rnd.Intn(4)), Collection: g.pick("col-a", "col-b", "col-c"), Artifact: "art"}
	used := map[string]bool{}
	for count := 1 + g.rnd.Intn(5); count > 0; count-- {
		fact := Fact{Record: g.rnd.Intn(5)}
		switch g.rnd.Intn(5) {
		case 0:
			spec := g.asset()
			spec.Origins = nil
			fact.Asset = &spec
		case 1:
			fact.Span = bareSpan(g.span())
		case 2:
			spec := g.placement()
			spec.Origins = nil
			fact.Placement = &spec
		case 3:
			fact.Counter = bareCounter(g.counter())
		default:
			id := fmt.Sprintf("c%d", g.rnd.Intn(4))
			if used[id] {
				continue
			}
			used[id] = true
			series := Series{Counter: id}
			for _, reading := range g.readings() {
				series.Samples = append(series.Samples, Sample{At: reading.At.Unix(), Value: reading.Value, Generation: reading.Generation, Revision: reading.Revision, Record: g.rnd.Intn(9)})
			}
			fact = Fact{Series: &series}
		}
		w.Facts = append(w.Facts, fact)
	}
	return w
}

func (g *replayer) proposal() Proposal {
	id := fmt.Sprintf("q%d", g.rnd.Intn(4))
	switch g.rnd.Intn(4) {
	case 0:
		spec := g.span()
		spec.Basis, spec.Origins = BasisOperator, nil
		return Proposal{ID: id, Kind: ProposeSpan, Span: &spec}
	case 1:
		spec := g.placement()
		spec.Basis, spec.Origins = BasisOperator, nil
		return Proposal{ID: id, Kind: ProposePlacement, Placement: &spec}
	case 2:
		return Proposal{ID: id, Kind: ProposeMeterGroup, Group: &MeterGroup{ID: "g" + id, Asset: g.pick("host-1", "host-2"), Group: GroupEnergy, Members: []string{"c0", "c1"}, Additive: true}}
	}
	kind := ProposalKind(g.pick(string(VoidSpanProposal), string(VoidPlacementProposal), string(VoidGroupProposal)))
	return Proposal{ID: id, Kind: kind, Target: g.pick("s1", "s2", "p1", "p2", "gq1", "gq2"), Reason: ByOperator}
}

func (g *replayer) voidReading(ws, name string) error {
	id := fmt.Sprintf("c%d", g.rnd.Intn(4))
	page, err := g.h.r.Readings(ws, name, id, time.Time{}, 50)
	if err != nil || len(page.Items) == 0 {
		_, err = g.h.r.VoidReading(ws, name, id, g.hour(), 1, WithdrawnAtSource)
		return err
	}
	held := page.Items[g.rnd.Intn(len(page.Items))]
	_, err = g.h.r.VoidReading(ws, name, id, held.At, held.Revision, WithdrawnAtSource)
	return err
}

func (g *replayer) checkpoint(ws, name string) Checkpoint {
	stream := Stream(g.pick(string(StreamInventory), string(StreamEvents), string(StreamSamples)))
	from := g.hour()
	if held, err := g.h.r.CheckpointOf(ws, name, stream); err == nil && g.rnd.Intn(4) > 0 {
		from = held.To
	}
	return Checkpoint{Stream: stream, From: from, To: from.Add(time.Duration(1+g.rnd.Intn(2)) * time.Hour), Collection: g.pick("col-a", "col-b"), Expired: g.rnd.Intn(3) == 0}
}

func (g *replayer) step() {
	ws, name := g.where()
	g.h.clock.advance(time.Duration(g.rnd.Intn(600)) * time.Second)
	var err error
	action := g.rnd.Intn(21)
	switch action {
	case 0, 1:
		err = g.h.r.PutAsset(ws, name, g.asset())
	case 2:
		_, err = g.h.r.PutSpan(ws, name, g.span())
	case 3:
		_, err = g.h.r.PutPlacement(ws, name, g.placement())
	case 4:
		_, err = g.h.r.PutCounter(ws, name, g.counter())
	case 5, 6:
		_, err = g.h.r.PutReadings(ws, name, fmt.Sprintf("c%d", g.rnd.Intn(4)), g.readings())
	case 7, 8:
		_, err = g.h.r.ApplyWindow(ws, name, g.window())
	case 9:
		switch g.rnd.Intn(4) {
		case 0:
			_, err = g.h.r.VoidSpan(ws, name, fmt.Sprintf("s%d", g.rnd.Intn(8)), WithdrawnAtSource)
		case 1:
			_, err = g.h.r.VoidPlacement(ws, name, fmt.Sprintf("p%d", g.rnd.Intn(6)), WithdrawnAtSource)
		case 2:
			_, err = g.h.r.VoidCounter(ws, name, fmt.Sprintf("c%d", g.rnd.Intn(4)), WithdrawnAtSource)
		default:
			err = g.voidReading(ws, name)
		}
	case 10, 11:
		_, err = g.h.r.Propose(ws, name, g.proposal(), g.pick("alice", "carol"))
	case 12:
		_, err = g.h.r.ApproveProposal(ws, name, fmt.Sprintf("q%d", g.rnd.Intn(4)), g.pick("bob", "alice"), everyone)
	case 13:
		_, err = g.h.r.WithdrawProposal(ws, name, fmt.Sprintf("q%d", g.rnd.Intn(4)), g.pick("alice", "carol"))
	case 16:
		_, err = g.h.r.CloseProposal(ws, name, fmt.Sprintf("q%d", g.rnd.Intn(4)), "sweep", func(actor string) bool { return actor == "alice" })
	case 17, 18:
		switch g.rnd.Intn(3) {
		case 0:
			_, err = g.h.r.VoidSpan(ws, name, fmt.Sprintf("s%d", g.rnd.Intn(8)), WithdrawnAtSource)
		case 1:
			_, err = g.h.r.VoidPlacement(ws, name, fmt.Sprintf("p%d", g.rnd.Intn(6)), WithdrawnAtSource)
		default:
			err = g.voidReading(ws, name)
		}
	case 14:
		active, _ := g.h.r.ActiveProfile()
		changed := DefaultProfile()
		changed.StillSeconds = int64(600 * (1 + g.rnd.Intn(4)))
		switch g.rnd.Intn(4) {
		case 0:
			_, err = g.h.r.ProposeProfile(active.Version, changed, g.pick("alice", "carol"))
		case 1:
			_, err = g.h.r.ApproveProfile(active.Version+1, "bob", everyone)
		case 2:
			err = g.h.r.WithdrawProfile(active.Version+1, g.pick("alice", "carol"))
		default:
			_, err = g.h.r.CloseProfile(active.Version+1, "sweep", func(actor string) bool { return actor == "alice" })
		}
	case 15:
		g.standings[g.pick("col-a", "col-b", "col-c")] = Standing(g.pick(string(Effective), string(Superseded), string(Running)))
	case 19:
		g.uses.answer = UseAnswer(g.pick(string(UseFree), string(UseFree), string(UseHeld)))
	case 20:
		_, err = g.h.r.PutCheckpoint(ws, name, g.checkpoint(ws, name))
	}
	g.reached[fmt.Sprintf("%d/%v", action, err == nil)]++
}

func TestRandomOperationSequencesReplayToTheSameState(t *testing.T) {
	limits := Limits{Sources: 2, Assets: 4, Spans: 6, Counters: 3, Readings: 20, Batch: 4, Page: 50, MaxPeriod: 40 * day, MaxGap: 7200, Workspaces: 2, Placements: 4}
	settings := Settings{Limits: limits, JournalBytes: 1 << 30, WorkspaceBytes: 1 << 28}
	reached, kinds := map[string]int{}, map[string]int{}
	for seed := int64(1); seed <= 300; seed++ {
		standings, uses := collections{}, &usesPort{answer: UseFree}
		h, journal := journaled(t, settings, Ports{Collections: standings, Uses: uses})
		g := &replayer{t: t, rnd: rand.New(rand.NewSource(seed)), h: h, journal: journal, standings: standings, uses: uses, settings: settings, reached: reached}
		middle, midState := 0, ""
		for step := 0; step < 200; step++ {
			g.step()
			if step == 100 {
				middle, midState = journal.count(), h.r.state()
			}
		}
		ops := journal.ops(t)
		for _, op := range ops {
			kinds[op.Kind]++
			if op.Kind == OpWindowApplied && op.Window.Parts > 1 {
				kinds["window/parts"]++
			}
		}
		r, written, err := restart(t, h.clock, ops, settings, Ports{Collections: collections{}, Uses: &usesPort{answer: UseHeld}})
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if got, want := r.state(), h.r.state(); got != want || written.count() != 0 {
			t.Fatalf("seed %d: the replay differs:\n%s\n---\n%s", seed, want, got)
		}
		r, _, err = restart(t, h.clock, ops[:middle], settings, Ports{})
		if err != nil || r.state() != midState {
			t.Fatalf("seed %d: the replay of the first %d records differs: %v", seed, middle, err)
		}
	}
	for _, kind := range append(append([]string(nil), allKinds...), "window/parts") {
		if kinds[kind] < 20 && kind != OpSettings && kind != OpProfileInstall {
			t.Errorf("%s written %d times", kind, kinds[kind])
		}
	}
	for action := 0; action <= 20; action++ {
		if action != 15 && action != 19 && (reached[fmt.Sprintf("%d/true", action)] < 20 || reached[fmt.Sprintf("%d/false", action)] < 10) {
			t.Errorf("action %d: %v %v", action, reached[fmt.Sprintf("%d/true", action)], reached[fmt.Sprintf("%d/false", action)])
		}
	}
	if t.Failed() {
		t.Logf("%v %v", kinds, reached)
	}
}

func TestConcurrentWorkspacesReplayWhateverTheRecordTimeOrder(t *testing.T) {
	var reads atomic.Int64
	clock := func() time.Time { return start.Add(time.Duration(reads.Add(1)) * time.Millisecond * 1000) }
	settings := journalSettings()
	settings.Limits.Readings, settings.Limits.Workspaces = 400, 4
	r, err := NewRegistry(settings.Limits, clock)
	if err != nil {
		t.Fatal(err)
	}
	r.Wire(Ports{Collections: collections{}})
	journal := &memoryJournal{}
	if err := r.Restore(nil, journal, settings, DefaultProfile()); err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	for _, ws := range []string{"ws1", "ws2", "ws3"} {
		group.Add(1)
		go func(ws string) {
			defer group.Done()
			if err := r.PutAsset(ws, "vc-1", host("h")); err != nil {
				t.Error(err)
				return
			}
			if _, err := r.PutCounter(ws, "vc-1", energyInterval("e", "h")); err != nil {
				t.Error(err)
				return
			}
			for hour := 0; hour < 40; hour++ {
				w := Window{ID: fmt.Sprintf("w%d", hour), Collection: "col-1", Artifact: "art-1", Facts: []Fact{{Series: &Series{Counter: "e", Samples: samples(hour, 3, 0)}}}}
				if _, err := r.ApplyWindow(ws, "vc-1", w); err != nil {
					t.Error(err)
					return
				}
			}
		}(ws)
	}
	group.Wait()
	ops := journal.ops(t)
	descending := 0
	for index := 1; index < len(ops); index++ {
		if ops[index].At.Before(ops[index-1].At) {
			descending++
		}
	}
	replayed, _, err := restart(t, &testClock{at: start}, ops, settings, Ports{Collections: collections{}})
	if err != nil || replayed.state() != r.state() {
		t.Fatalf("%v", err)
	}
	t.Logf("%d of %d records carry a time earlier than the record before", descending, len(ops))
}
