package costpool

import (
	"errors"
	"math/rand"
	"testing"
	"time"
)

type counted struct {
	stated
	calls int
}

func (c *counted) Hosts(workspaceID, source string, from, to time.Time) ([]string, bool) {
	c.calls++
	return c.stated.Hosts(workspaceID, source, from, to)
}

func TestEveryOpKindRestoresWithoutPortsOrClock(t *testing.T) {
	h := everyKind(t)
	ops := h.tape.ops(t)
	reads := 0
	made, err := NewRegistry(h.r.limits, h.r.profile, func() time.Time { reads++; return start })
	if err != nil {
		t.Fatal(err)
	}
	port := &counted{stated: stated{"ws1/vc-1": {"h9"}}}
	made.UseInventory(port)
	if err := made.Restore(ops, &tape{}); err != nil {
		t.Fatal(err)
	}
	if reads != 0 || port.calls != 0 {
		t.Fatalf("the restore read the clock %d times and the inventory %d times", reads, port.calls)
	}
	if made.dump() != h.r.dump() {
		t.Fatal("the restore differs")
	}
	from, to := month(10)
	for _, host := range []string{"h1", "h2", "h3"} {
		live, _ := h.r.Covered("ws1", "vc-1", host, from, to)
		again, _ := made.Covered("ws1", "vc-1", host, from, to)
		if live != again {
			t.Fatalf("%s: %s %s", host, live, again)
		}
	}
	if made.Failed() {
		t.Fatal("failed")
	}
}

func TestRestorePreconditions(t *testing.T) {
	h := newHarness(t, nil)
	wantErr(t, h.r.Restore(nil, &tape{}), ErrConflict, "a second restore")
	plain, _ := NewRegistry(testLimits(), profileOf(t, 12, 14), func() time.Time { return start })
	wantErr(t, plain.Restore(nil, nil), ErrInvalid, "no recorder")
	wantErr(t, plain.Restore(nil, (*tape)(nil)), ErrInvalid, "a typed nil recorder")
	plain.Standing("ws1", "dc-1", 1)
	wantErr(t, plain.Restore(nil, &tape{}), ErrConflict, "after a read")
	written, _ := NewRegistry(testLimits(), profileOf(t, 12, 14), func() time.Time { return time.Time{} })
	if _, err := written.Open(header(1, 10, 0), "operator-1"); err != nil {
		t.Fatal(err)
	}
	wantErr(t, written.Restore(nil, &tape{}), ErrConflict, "after a write")
	var none *Registry
	wantErr(t, none.Restore(nil, &tape{}), ErrInvalid, "no registry")
	if none.Failed() {
		t.Fatal("a nil registry")
	}
}

func TestRestoreRefusesBrokenJournals(t *testing.T) {
	h := everyKind(t)
	ops := h.tape.ops(t)
	index := func(kind string) int {
		for at, op := range ops {
			if op.Kind == kind {
				return at
			}
		}
		t.Fatal(kind)
		return 0
	}
	without := func(at int) []Op { return append(append([]Op(nil), ops[:at]...), ops[at+1:]...) }
	changed := func(at int, change func(*Op)) []Op {
		out := append([]Op(nil), ops...)
		copied := out[at]
		change(&copied)
		out[at] = copied
		return out
	}
	opened := index(OpOpen)
	for name, broken := range map[string][]Op{
		"the registration dropped": without(index(OpRegister)),
		"an op repeated":           append(append([]Op(nil), ops...), ops[index(OpRelease)]),
		"an earlier time":          changed(index(OpUse), func(op *Op) { op.At = start }),
		"no time":                  changed(0, func(op *Op) { op.At = time.Time{} }),
		"a zoned time":             changed(0, func(op *Op) { op.At = op.At.In(time.FixedZone("kst", 9*3600)) }),
		"a fraction of a nanosecond lost": changed(0, func(op *Op) {
			op.At = op.At.Add(time.Nanosecond)
		}),
		"an unknown kind":               changed(0, func(op *Op) { op.Kind = "rename" }),
		"an open without a spec":        changed(opened, func(op *Op) { op.Spec = nil }),
		"a component without body":      changed(index(OpComponent), func(op *Op) { op.Component = nil }),
		"a basis without body":          changed(index(OpBasis), func(op *Op) { op.Basis = nil }),
		"a measure without body":        changed(index(OpMeasuredBasis), func(op *Op) { op.Measured = nil }),
		"an approval without body":      changed(index(OpApproval), func(op *Op) { op.Approval = nil }),
		"a register without body":       changed(index(OpRegister), func(op *Op) { op.Record = nil }),
		"a use without consumer":        changed(index(OpUse), func(op *Op) { op.Consumer = nil }),
		"a release without consumer":    changed(index(OpRelease), func(op *Op) { op.Consumer = nil }),
		"a proposal without facts":      changed(index(OpReleaseProposal), func(op *Op) { op.Stranded = nil }),
		"a cancel without consumer":     changed(index(OpReleaseCancel), func(op *Op) { op.Consumer = nil }),
		"another workspace in the spec": changed(opened, func(op *Op) { op.Workspace = "ws2" }),
		"an inventory answer missing":   changed(opened, func(op *Op) { op.Inventory = nil }),
		"an inventory with a new host": changed(opened, func(op *Op) {
			op.Inventory = []Answer{{Source: "vc-1", Hosts: []string{"h1", "h2", "h3"}, Known: true}}
		}),
		"an unknown inventory":         changed(opened, func(op *Op) { op.Inventory = []Answer{{Source: "vc-1", Known: false}} }),
		"an extra answer":              changed(index(OpAsset), func(op *Op) { op.Inventory = []Answer{{Source: "vc-1", Known: true}} }),
		"an answer for another source": changed(opened, func(op *Op) { op.Inventory = []Answer{{Source: "vc-2", Hosts: []string{"h1"}, Known: true}} }),
		"facts made false":             changed(index(OpReleaseApproval), func(op *Op) { op.Stranded = &Stranded{ConsumerMissing: true} }),
		"another approver":             changed(index(OpReleaseApproval), func(op *Op) { op.Actor = "proposer-2" }),
		"another withdraw reason":      changed(index(OpWithdraw), func(op *Op) { op.Reason = "lost" }),
		"a use of msp":                 changed(index(OpUse), func(op *Op) { op.Targets = []string{"t1", "t3"} }),
		"another use time":             changed(index(OpUse), func(op *Op) { op.At = op.At.Add(time.Hour) }),
	} {
		refusedConfig(t, h.r, broken, name)
	}
	cut := rand.New(rand.NewSource(1))
	for round := 0; round < 20; round++ {
		at := cut.Intn(len(ops))
		swapped := append([]Op(nil), ops...)
		other := cut.Intn(len(ops))
		if swapped[at].At.Equal(swapped[other].At) {
			continue
		}
		swapped[at], swapped[other] = swapped[other], swapped[at]
		made := fresh(t, h.r)
		if err := made.Restore(swapped, &tape{}); err == nil && made.dump() == h.r.dump() {
			t.Fatalf("a swapped journal restores the same state: %d %d", at, other)
		}
	}
}

func TestCraftedJournalsThatBreakAnInvariantAreRefused(t *testing.T) {
	base := newHarness(t, nil)
	base.enrol(recordOf("srv-1", Server, Depreciation, "800", entryOf(10, "400")))
	base.open(header(1, 10, 0))
	base.asset(1, Asset{ID: "srv-1"})
	base.put(1, scheduled("dep", Depreciation, "srv-1", 10))
	base.basis(1, shares("60", "20", "20"))
	base.record(1)
	base.use(1, charge, "t1")
	ops := base.tape.ops(t)
	last := ops[len(ops)-1].At
	at := func(op Op) Op {
		op.At = last
		return op
	}
	other := header(2, 10, 0)
	tilted := header(3, 10, 0)
	tilted.PeriodStart = tilted.PeriodStart.Add(day)
	tilted.PeriodEnd = tilted.PeriodEnd.Add(day)
	coveredElsewhere := pooled(header(1, 10, 0), "dc-2", source("vc-1"))
	powered := pooled(header(4, 9, 0), "dc-1", source("vc-1"))
	for name, crafted := range map[string][]Op{
		"a second use of a share":        {at(Op{Kind: OpUse, Workspace: "ws1", Actor: "operator-1", Pool: "dc-1", Number: 1, Targets: []string{"t1"}, Consumer: &sale})},
		"a use of an msp share":          {at(Op{Kind: OpUse, Workspace: "ws1", Actor: "operator-1", Pool: "dc-1", Number: 1, Targets: []string{"t3"}, Consumer: &sale})},
		"a withdrawal of a used version": {at(Op{Kind: OpWithdraw, Workspace: "ws1", Actor: "operator-1", Pool: "dc-1", Number: 1, Reason: ByOperator})},
		"an overlapping current version": {
			at(Op{Kind: OpOpen, Workspace: "ws1", Actor: "operator-1", Spec: &tilted}),
			at(Op{Kind: OpComponent, Workspace: "ws1", Actor: "operator-1", Pool: "dc-1", Number: 3, Component: &Component{ID: "fee", Kind: Facility, Amount: "1", Evidence: "doc-fee"}}),
			at(Op{Kind: OpBasis, Workspace: "ws1", Actor: "operator-1", Pool: "dc-1", Number: 3, Basis: &Basis{ID: "b", Measure: ReservedCapacity, Capacity: "1", Targets: []Target{{ID: "m", Bearer: MSP, Weight: "1"}}}}),
			at(Op{Kind: OpApproval, Workspace: "ws1", Actor: "approver-1", Pool: "dc-1", Number: 3, Approval: &approved}),
		},
		"an entry backing two versions": {
			at(Op{Kind: OpOpen, Workspace: "ws1", Actor: "operator-1", Spec: &other}),
			at(Op{Kind: OpAsset, Workspace: "ws1", Actor: "operator-1", Pool: "dc-1", Number: 2, Asset: "srv-1"}),
			at(Op{Kind: OpComponent, Workspace: "ws1", Actor: "operator-1", Pool: "dc-1", Number: 2, Component: &Component{ID: "dep", Kind: Depreciation, Asset: "srv-1", Evidence: "doc-dep", Entry: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)}}),
			at(Op{Kind: OpBasis, Workspace: "ws1", Actor: "operator-1", Pool: "dc-1", Number: 2, Basis: &Basis{ID: "b", Measure: ReservedCapacity, Capacity: "1", Targets: []Target{{ID: "m", Bearer: MSP, Weight: "1"}}}}),
			at(Op{Kind: OpApproval, Workspace: "ws1", Actor: "approver-1", Pool: "dc-1", Number: 2, Approval: &approved}),
		},
		"an entry over the cap":       {at(Op{Kind: OpRegister, Workspace: "ws1", Actor: "author-1", Record: &Record{ID: "srv-2", External: "tag-srv-2", Pool: "dc-1", Kind: Server, Method: Depreciation, Currency: "KRW", Cap: "1", Evidence: "e", Entries: []Entry{entryOf(10, "2")}}})},
		"an external reference twice": {at(Op{Kind: OpRegister, Workspace: "ws1", Actor: "author-1", Record: &Record{ID: "srv-3", External: "tag-srv-1", Pool: "dc-1", Kind: Server, Method: Depreciation, Currency: "KRW", Cap: "1", Evidence: "e", Entries: []Entry{entryOf(10, "1")}}})},
		"an asset in another pool": {
			at(Op{Kind: OpOpen, Workspace: "ws1", Actor: "operator-1", Spec: &coveredElsewhere}),
			at(Op{Kind: OpAsset, Workspace: "ws1", Actor: "operator-1", Pool: "dc-2", Number: 1, Asset: "srv-1"}),
		},
		"a cover in two pools": {
			at(Op{Kind: OpOpen, Workspace: "ws1", Actor: "operator-1", Spec: &powered}),
			at(Op{Kind: OpOpen, Workspace: "ws1", Actor: "operator-1", Spec: func() *Spec { spec := pooled(header(1, 9, 0), "dc-3", source("vc-1")); return &spec }()}),
		},
		"a cited entry of another period": {
			at(Op{Kind: OpOpen, Workspace: "ws1", Actor: "operator-1", Spec: func() *Spec { spec := header(5, 11, 0); return &spec }()}),
			at(Op{Kind: OpAsset, Workspace: "ws1", Actor: "operator-1", Pool: "dc-1", Number: 5, Asset: "srv-1"}),
			at(Op{Kind: OpComponent, Workspace: "ws1", Actor: "operator-1", Pool: "dc-1", Number: 5, Component: &Component{ID: "dep", Kind: Depreciation, Asset: "srv-1", Evidence: "doc-dep", Entry: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)}}),
		},
		"a release by the proposer": {
			at(Op{Kind: OpReleaseProposal, Workspace: "ws1", Actor: "a", Consumer: &charge, Stranded: &gone}),
			at(Op{Kind: OpReleaseApproval, Workspace: "ws1", Actor: "a", Consumer: &charge, Stranded: &gone}),
		},
	} {
		refusedConfig(t, base.r, append(append([]Op(nil), ops...), crafted...), name)
	}
}

func TestAWriteIsRecordedBeforeItChanges(t *testing.T) {
	h := everyKind(t)
	ops := h.tape.ops(t)
	for at, op := range ops {
		for _, refusal := range []error{ErrNotRecorded, errors.New("disk full")} {
			made := fresh(t, h.r)
			made.UseInventory(stated{"ws1/vc-1": {"h1", "h2"}})
			recorder := &tape{}
			if err := made.Restore(ops[:at], recorder); err != nil {
				t.Fatal(err)
			}
			recorder.refuse = refusal
			before := made.dump()
			err := made.dispatch(op)
			if made.dump() != before {
				t.Fatalf("%s changed the registry although the recorder refused it", op.Kind)
			}
			if errors.Is(refusal, ErrNotRecorded) {
				if !errors.Is(err, ErrNotRecorded) || made.Failed() {
					t.Fatalf("%s: %v", op.Kind, err)
				}
				recorder.refuse = nil
				if err := made.dispatch(op); err != nil || len(recorder.bodies) != 1 {
					t.Fatalf("%s after a refusal: %v", op.Kind, err)
				}
				continue
			}
			if !errors.Is(err, ErrJournal) || !made.Failed() {
				t.Fatalf("%s: %v", op.Kind, err)
			}
			recorder.refuse = nil
			if err := made.dispatch(op); !errors.Is(err, ErrJournal) || made.dump() != before {
				t.Fatalf("%s after a failed journal: %v", op.Kind, err)
			}
		}
	}
}

func TestRandomHistoriesRestoreFromAnyPrefix(t *testing.T) {
	limits := Limits{Pools: 2, Versions: 12, Assets: 1, Components: 4, Targets: 3, Page: 2, Listed: 1, MaxPeriod: 40 * day, Intermediate: 40, Registered: 64, Revisions: 4, Entries: 6, Provenance: 4, Covers: 4, Hosts: 8}
	restoredCount, corrupted := 0, 0
	for seed := int64(1); seed <= 4000; seed++ {
		rnd := rand.New(rand.NewSource(seed))
		clock := &testClock{at: start}
		r, err := NewRegistry(limits, profileOf(t, 12, 14), clock.read)
		if err != nil {
			t.Fatal(err)
		}
		recorded := journal(t, r)
		g := &generator{t: t, rnd: rand.New(rand.NewSource(seed)), r: r, w: newWorld(limits), limits: limits, reached: map[string]int{}, counted: map[string]bool{}, gone: map[address]bool{}}
		cut, snapshot, length := rnd.Intn(30), "", 0
		for step := 0; step < 30; step++ {
			g.step()
			clock.advance(time.Second)
			if step == cut {
				snapshot, length = r.dump(), len(recorded.ops(t))
			}
		}
		ops := recorded.ops(t)
		if prefix := restored(t, r, ops[:length]); prefix.dump() != snapshot {
			t.Fatalf("seed %d: the prefix of %d records differs", seed, length)
		}
		restoredCount++
		if len(ops) == 0 {
			continue
		}
		broken := append([]Op(nil), ops...)
		at := rnd.Intn(len(broken))
		switch rnd.Intn(3) {
		case 0:
			broken[at].Actor = "someone else"
		case 1:
			broken = append(broken[:at], append([]Op{broken[at]}, broken[at:]...)...)
		default:
			broken[at].Number += 50
		}
		made := fresh(t, r)
		if err := made.Restore(broken, &tape{}); !errors.Is(err, ErrConfig) {
			t.Fatalf("seed %d: a corrupted record %d (%s) restored: %v", seed, at, ops[at].Kind, err)
		}
		corrupted++
	}
	if restoredCount != 4000 || corrupted < 3000 {
		t.Fatalf("%d restored, %d corrupted", restoredCount, corrupted)
	}
}

func TestTheAuditFindsOverlappingCurrentVersions(t *testing.T) {
	h := newHarness(t, nil)
	h.whole(header(1, 10, 0), "100")
	h.fill(header(2, 10, 1), "200")
	h.record(2)
	if err := h.r.audited(); err != nil {
		t.Fatal(err)
	}
	h.r.find("ws1", "dc-1", 1).superseded = false
	if err := h.r.audited(); err == nil {
		t.Fatal("two current versions of one period")
	}
}

type meddler struct{ tape }

func (m *meddler) Record(op Op) error {
	if op.Spec != nil && len(op.Spec.Covers) > 0 {
		op.Spec.Covers[0].Source = "meddled"
		if len(op.Spec.Covers[0].Excluding) > 0 {
			op.Spec.Covers[0].Excluding[0] = "meddled"
		}
	}
	if op.Component != nil && op.Component.Power != nil {
		op.Component.Power.Source = "meddled"
	}
	return nil
}

func TestARecorderCannotChangeTheRegistry(t *testing.T) {
	clock := &testClock{at: start}
	r, err := NewRegistry(testLimits(), profileOf(t, 12, 14), clock.read)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Restore(nil, &meddler{}); err != nil {
		t.Fatal(err)
	}
	r.UseInventory(stated{"ws1/vc-1": {"h1", "h2"}})
	h := &harness{t: t, r: r, clock: clock}
	h.open(pooled(header(1, 10, 0), "dc-1", host("vc-1", "h1", "h2")))
	h.put(1, power("p1", "1", Estimated, 10))
	view := h.view(1)
	if view.Spec.Covers[0].Source != "vc-1" || view.Spec.Covers[0].Excluding[0] != "h2" {
		t.Fatalf("%+v", view.Spec.Covers)
	}
	if page, _ := r.Components("ws1", "dc-1", 1, "", 4); page[0].Power.Source != "meter-1" {
		t.Fatalf("%+v", page[0].Power)
	}
}

func TestRestoreAfterARegistration(t *testing.T) {
	written, _ := NewRegistry(testLimits(), profileOf(t, 12, 14), func() time.Time { return time.Time{} })
	if _, err := written.RegisterAsset("ws1", recordOf("srv-1", Server, Depreciation, "800", entryOf(10, "400")), "author-1"); err != nil {
		t.Fatal(err)
	}
	wantErr(t, written.Restore(nil, &tape{}), ErrConflict, "after a registration")
	wantErr(t, (&Registry{}).UseInventory(stated{}), ErrInvalid, "an unbuilt registry")
}

func TestRepeatsAreNotRecorded(t *testing.T) {
	h := used(t)
	h.use(1, charge, "t1")
	if err := h.r.ProposeRelease("ws1", charge, gone, "a"); err != nil {
		t.Fatal(err)
	}
	count := len(h.tape.ops(t))
	if err := h.r.ProposeRelease("ws1", charge, gone, "a"); err != nil {
		t.Fatal(err)
	}
	h.use(1, charge, "t1")
	if _, err := h.r.Open(header(1, 10, 0), "operator-1"); err != nil {
		t.Fatal(err)
	}
	h.record(1)
	h.r.ReleaseShares("ws1", sale, "server")
	if err := h.r.CancelRelease("ws1", balance, "a"); !errors.Is(err, ErrNotFound) {
		t.Fatal("a cancel for a consumer without uses", err)
	}
	if got := len(h.tape.ops(t)); got != count {
		t.Fatalf("repeats recorded %d ops", got-count)
	}
}
