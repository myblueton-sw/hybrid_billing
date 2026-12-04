package vmhistory

import (
	"slices"
	"testing"
	"time"
)

func TestAForgedQuantityRecordDoesNotReplay(t *testing.T) {
	s := newScene(t)
	s.profileChange(2, func(p *Profile) { p.CPUBasis = "used" })
	s.profileChange(3, func(p *Profile) {})
	s.vm("vm-1", "2", "cust-a")
	s.mapKey("map-a", "cust-a", "org-1", october.Add(-10*day), time.Time{})
	s.seal(2, "vm-1")
	s.qseal("q-1", "org-1", october, october.Add(2*day))
	ops := s.journal.ops(t)
	if _, _, err := restart(t, &testClock{at: s.clock.at}, ops, s.settings, s.ports()); err != nil {
		t.Fatalf("the journal as written: %v", err)
	}
	quantity := slices.IndexFunc(ops, func(op Op) bool { return op.Kind == OpQuantityStatement })
	frozen := slices.IndexFunc(ops, func(op Op) bool {
		return op.Kind == OpProposal && op.Proposal.Aggregate != nil && op.Proposal.Aggregate.Asset == "vm-1" && op.Proposal.Aggregate.Day == dayText(0)
	})
	aggregateForged := func(change func(*Result)) func([]Op) []Op {
		return func(ops []Op) []Op {
			out := slices.Clone(ops)
			proposal := *out[frozen].Proposal
			made := proposal.Aggregate.copied()
			change(made.Result)
			proposal.Aggregate = &made
			out[frozen].Proposal = &proposal
			return out
		}
	}
	quantityForged := func(change func(*QuantityStatement)) func([]Op) []Op {
		return func(ops []Op) []Op {
			out := slices.Clone(ops)
			made := out[quantity].Quantity.copied()
			change(&made)
			out[quantity].Quantity = &made
			return out
		}
	}
	both := func(st *QuantityStatement, cpu string) {
		st.CPUSeconds, st.Citations[0].CPUSeconds = cpu, cpu
	}
	for name, forge := range map[string]func([]Op) []Op{
		"a cpu not stated":            aggregateForged(func(r *Result) { r.Configuration.Entries[0].CPU.NotStatedSeconds = 1 }),
		"a memory not stated":         aggregateForged(func(r *Result) { r.Configuration.Entries[0].Memory.NotStatedSeconds = 1 }),
		"a disk not stated":           aggregateForged(func(r *Result) { r.Configuration.Entries[0].Disk.NotStatedSeconds = 1 }),
		"a frozen used basis":         aggregateForged(func(r *Result) { r.Profile = 2 }),
		"a frozen unknown profile":    aggregateForged(func(r *Result) { r.Profile = 9 }),
		"an incomplete day":           aggregateForged(func(r *Result) { r.Configuration.Result = Incomplete }),
		"overlapping key seconds":     aggregateForged(func(r *Result) { r.Configuration.Entries[0].Seconds++ }),
		"another amount":              quantityForged(func(st *QuantityStatement) { both(st, "345601") }),
		"a total that is not the sum": quantityForged(func(st *QuantityStatement) { st.CPUSeconds = "1" }),
		"a key without an entry":      quantityForged(func(st *QuantityStatement) { st.Citations[0].Key = "cust-z" }),
		"another organisation":        quantityForged(func(st *QuantityStatement) { st.Organization = "org-2" }),
		"a day no aggregate tiles": quantityForged(func(st *QuantityStatement) {
			st.To = st.To.Add(day)
			st.Citations[0].To = st.To
		}),
		"a run starting inside a day": quantityForged(func(st *QuantityStatement) { st.Citations[0].From = st.Citations[0].From.Add(time.Hour) }),
		"a run ending inside a day":   quantityForged(func(st *QuantityStatement) { st.Citations[0].To = st.Citations[0].To.Add(-time.Hour) }),
		"a host cited as a VM":        quantityForged(func(st *QuantityStatement) { st.Citations[0].VM = "vm-9" }),
		"another quantum":             quantityForged(func(st *QuantityStatement) { st.Quantum = "0.001" }),
		"an exclusion without a reason": quantityForged(func(st *QuantityStatement) {
			st.Excluded = []QuantityExclusion{{VM: "vm-1", From: st.From, To: st.To}}
		}),
		"the same days under another id": func(ops []Op) []Op {
			again := ops[quantity]
			again.ID = "q-2"
			return append(slices.Clone(ops), again)
		},
		"the same id again": func(ops []Op) []Op {
			again := ops[quantity]
			again.Quantity = &QuantityStatement{Organization: "org-1", From: october.Add(5 * day), To: october.Add(6 * day), Quantum: QuantityQuantum, CPUSeconds: "0", MemoryByteSeconds: "0", DiskByteSeconds: "0"}
			return append(slices.Clone(ops), again)
		},
		"a quantity record without a statement": func(ops []Op) []Op {
			out := slices.Clone(ops)
			out[quantity].Quantity = nil
			return out
		},
		"a statement on another kind": func(ops []Op) []Op {
			out := slices.Clone(ops)
			out[frozen].Quantity = out[quantity].Quantity
			return out
		},
	} {
		if _, _, err := restart(t, &testClock{at: s.clock.at}, forge(ops), s.settings, s.ports()); err == nil {
			t.Fatalf("%s: replayed", name)
		}
	}
	for name, change := range map[string]func(*Result){
		"a cpu not stated":    func(r *Result) { r.Configuration.Entries[0].CPU.NotStatedSeconds = 1 },
		"a memory not stated": func(r *Result) { r.Configuration.Entries[0].Memory.NotStatedSeconds = 1 },
		"a disk not stated":   func(r *Result) { r.Configuration.Entries[0].Disk.NotStatedSeconds = 1 },
		"a frozen used basis": func(r *Result) { r.Profile = 2 },
	} {
		without := slices.Delete(aggregateForged(change)(ops), quantity, quantity+1)
		if _, _, err := restart(t, &testClock{at: s.clock.at}, without, s.settings, s.ports()); err != nil {
			t.Fatalf("%s: the forged aggregate alone replays, so only the quantity record refuses it: %v", name, err)
		}
	}
}

func TestTheFrozenEntriesOfOneDayHoldDisjointSeconds(t *testing.T) {
	s := newScene(t)
	s.asset(machine("vm-1"))
	keys := []string{"cust-a", "cust-b", ""}
	edges := []int{-240, 3, 7, 12, 20, 31, 40, 480}
	for index := range len(edges) - 1 {
		s.span(sized(keys[index%3]+"-"+dayText(index), "vm-1", edges[index], edges[index+1], "2", "4 GiB", "10 GiB", keys[index%3]))
	}
	for from := -240; from < 480; from += 5 {
		if err := second(s.r.PutSpan("ws1", "vc-1", sized("x", "vm-1", from, from+1, "1", "1 GiB", "1 GiB", "cust-c"))); err != ErrRejected {
			t.Fatalf("a span overlapping the live spans at %d: %v", from, err)
		}
	}
	s.seal(2, "vm-1")
	for _, view := range s.days("vm-1", dayText(0), dayText(1)) {
		frozen := view.Result.Configuration
		seconds := int64(0)
		if frozen.None != nil {
			seconds = frozen.None.Seconds
		}
		for _, entry := range frozen.Entries {
			seconds += entry.Seconds
		}
		if view.Standing != "" || frozen.Result != Complete || seconds != view.Result.Window || frozen.Covered != view.Result.Window {
			t.Fatalf("the keys of a cited day overlap: %s", cfg(view.Result))
		}
		held := s.r.workspaces["ws1"]["vc-1"].aggregates[view.Aggregate]
		if _, reasons := s.r.citable(s.r.workspaces["ws1"]["vc-1"], held, "cust-a", "org-1"); !slices.Equal(reasons, []string{OrganisationUnmapped}) {
			t.Fatalf("%v", reasons)
		}
		doubled := alter(*held, func(a *aggregate) {
			made := a.spec.copied()
			made.Result.Configuration.Entries[0].Seconds *= 2
			a.spec = made
		})
		if _, reasons := s.r.citable(s.r.workspaces["ws1"]["vc-1"], &doubled, "cust-a", "org-1"); !slices.Equal(reasons, []string{SecondsNotDisjoint}) {
			t.Fatalf("keys whose seconds sum past the day are never cited: %v", reasons)
		}
	}
}
