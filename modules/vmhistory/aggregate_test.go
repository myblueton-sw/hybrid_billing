package vmhistory

import (
	"fmt"
	"math/big"
	"slices"
	"strings"
	"testing"
	"time"
)

func aggregateLimits(l *Limits) {
	l.Readings, l.Batch, l.Spans, l.Counters, l.Page = 2000, 1000, 100, 8, 50
}

func dayText(n int) string { return october.AddDate(0, 0, n).Format(time.DateOnly) }

func (h *harness) through(end time.Time, expired ...int) {
	h.t.Helper()
	for _, stream := range []Stream{StreamInventory, StreamEvents, StreamSamples} {
		from := october
		if held, err := h.r.CheckpointOf("ws1", "vc-1", stream); err == nil {
			from = held.To
		}
		for ; from.Before(end); from = earlier(from.Add(day), end) {
			mark := Checkpoint{Stream: stream, From: from, To: earlier(from.Add(day), end), Collection: "col-1", Expired: stream == StreamSamples && slices.Contains(expired, int(from.Sub(october)/day))}
			if _, err := h.r.PutCheckpoint("ws1", "vc-1", mark); err != nil {
				h.t.Fatalf("checkpoint %s %s: %v", stream, from, err)
			}
		}
	}
}

func hourly(first, count int, value func(int) int64) []Reading {
	out := make([]Reading, count)
	for index := range out {
		out[index] = Reading{At: at(first + index), Value: fmt.Sprint(value(first + index)), Generation: 1, Revision: 1, Origins: delivery()}
	}
	return out
}

func climbing(hour int) int64 { return int64(hour)*10 + int64(hour*hour%7) }

func monthHost(t *testing.T) *harness {
	h := newHarness(t, aggregateLimits)
	h.r.Wire(Ports{Collections: collections{}, Uses: &usesPort{answer: UseFree}})
	if _, err := h.r.InstallProfile(DefaultProfile()); err != nil {
		t.Fatal(err)
	}
	h.asset(host("host"))
	h.counter("wh", "host", "Wh")
	h.read("wh", hourly(0, 745, climbing)...)
	h.asset(machine("vm-1"))
	h.span(sized("s1", "vm-1", 0, 240, "2", "4 GiB", "10 GiB", "org-a"))
	h.span(sized("s2", "vm-1", 240, 744, "4", "8 GiB", "10 GiB", "org-b"))
	h.through(november)
	return h
}

func (h *harness) aggregate(id, asset, day string) ProposalView {
	h.t.Helper()
	if view, err := h.r.ProposeAggregate("ws1", "vc-1", id, asset, day, "alice"); err != nil || view.State != ProposalPending {
		h.t.Fatalf("propose %s %s: %+v %v", id, day, view, err)
	}
	view, err := h.r.ApproveProposal("ws1", "vc-1", id, "bob", everyone)
	if err != nil || view.State != ProposalApproved {
		h.t.Fatalf("approve %s %s: %+v %v", id, day, view, err)
	}
	return view
}

func (h *harness) days(asset, first, last string) []DayView {
	h.t.Helper()
	out, err := h.r.Days("ws1", "vc-1", asset, first, last)
	if err != nil {
		h.t.Fatal(err)
	}
	return out
}

func billable(result string) bool { return result == Complete || result == Settled }

func dayJoules(views []DayView) (*big.Int, int64, bool) {
	total, covered := new(big.Int), int64(0)
	for _, view := range views {
		if !billable(view.Result.Energy.Result) {
			return nil, 0, false
		}
		amount, _ := new(big.Int).SetString(view.Result.Energy.Joules, 10)
		total.Add(total, amount)
		covered += view.Result.Energy.Covered
	}
	return total, covered, true
}

func integrals(views []DayView) map[string]string {
	sums := map[string]*big.Int{}
	for _, view := range views {
		for _, entry := range view.Result.Configuration.Entries {
			for name, value := range map[string]string{"cpu": entry.CPU.Integral, "memory": entry.Memory.Integral, "disk": entry.Disk.Integral} {
				key := entry.Organization + "/" + name
				if sums[key] == nil {
					sums[key] = new(big.Int)
				}
				amount, _ := new(big.Int).SetString(value, 10)
				sums[key].Add(sums[key], amount)
			}
		}
	}
	out := map[string]string{}
	for key, sum := range sums {
		out[key] = sum.String()
	}
	return out
}

func TestAMonthOfApprovedAggregatesEqualsTheRawMonth(t *testing.T) {
	h := monthHost(t)
	raw := h.usage("host", october, november)
	rawVM := h.usage("vm-1", october, november)
	if raw.Energy.Result != Complete || rawVM.Configuration.Result != Complete {
		t.Fatalf("%s %s", en(raw), cfg(rawVM))
	}
	for n := range 31 {
		h.aggregate(fmt.Sprintf("h%d", n), "host", dayText(n))
		h.aggregate(fmt.Sprintf("v%d", n), "vm-1", dayText(n))
	}
	hosts, vms := h.days("host", dayText(0), dayText(30)), h.days("vm-1", dayText(0), dayText(30))
	if len(hosts) != 31 || len(vms) != 31 {
		t.Fatalf("%d %d", len(hosts), len(vms))
	}
	for index, view := range hosts {
		if view.Aggregate != fmt.Sprintf("h%d", index) || view.Revision != 1 || view.Standing != "" || view.Zone != DefaultZone || view.Day != dayText(index) || view.To.Sub(view.From) != day {
			t.Fatalf("day %d: %+v", index, view)
		}
	}
	total, covered, whole := dayJoules(hosts)
	if !whole || total.String() != raw.Energy.Joules || covered != raw.Energy.Covered {
		t.Fatalf("the days sum to %v/%d, the raw month is %s/%d", total, covered, raw.Energy.Joules, raw.Energy.Covered)
	}
	entries := map[string]string{}
	for _, entry := range rawVM.Configuration.Entries {
		entries[entry.Organization+"/cpu"], entries[entry.Organization+"/memory"], entries[entry.Organization+"/disk"] = entry.CPU.Integral, entry.Memory.Integral, entry.Disk.Integral
	}
	if fmt.Sprint(integrals(vms)) != fmt.Sprint(entries) {
		t.Fatalf("%v against %v", integrals(vms), entries)
	}
	views, err := h.r.Aggregates("ws1", "vc-1", "host")
	if err != nil || len(views) != 31 || views[0].Proposer != "alice" || views[0].Approver != "bob" || views[0].State != AggregateApproved || views[0].Aggregate.Result.Profile != 1 {
		t.Fatalf("%+v %v", views[0], err)
	}
	if _, err := h.r.Days("ws2", "vc-1", "host", dayText(0), dayText(1)); err != ErrNotFound {
		t.Fatalf("another workspace: %v", err)
	}
	if _, err := h.r.Aggregates("ws1", "vc-2", "host"); err != ErrNotFound {
		t.Fatalf("another source: %v", err)
	}
}

func TestAnAggregateNeedsTwoPersonsAndASealedCollectedDay(t *testing.T) {
	h := newHarness(t, aggregateLimits)
	standings := collections{}
	h.r.Wire(Ports{Collections: standings, Uses: &usesPort{answer: UseFree}})
	h.asset(host("host"))
	h.counter("wh", "host", "Wh")
	h.read("wh", hourly(0, 49, climbing)...)
	_, err := h.r.ProposeAggregate("ws1", "vc-1", "a1", "host", dayText(0), "alice")
	wantErr(t, err, ErrRejected, "no profile installed")
	if _, err := h.r.InstallProfile(DefaultProfile()); err != nil {
		t.Fatal(err)
	}
	_, err = h.r.ProposeAggregate("ws1", "vc-1", "a1", "host", dayText(0), "alice")
	wantErr(t, err, ErrRunning, "no checkpoint")
	h.through(at(12))
	_, err = h.r.ProposeAggregate("ws1", "vc-1", "a1", "host", dayText(0), "alice")
	wantErr(t, err, ErrRunning, "a checkpoint inside the day")
	h.through(at(48))
	for name, c := range map[string]struct {
		id, asset, day string
		want           error
	}{
		"an invalid date":    {"a1", "host", "2026-10-32", ErrInvalid},
		"a date with a time": {"a1", "host", "2026-10-01T00:00", ErrInvalid},
		"an unknown asset":   {"a1", "host-z", dayText(0), ErrNotFound},
		"not sealed yet":     {"a1", "host", "2026-11-12", ErrNotDue},
	} {
		_, err := h.r.ProposeAggregate("ws1", "vc-1", c.id, c.asset, c.day, "alice")
		wantErr(t, err, c.want, name)
	}
	if err.Error() == "" || ErrNotDue.Error() != "aggregate_not_due" || ErrRunning.Error() != "collection_running" {
		t.Fatal("bare codes")
	}
	_, err = h.r.ProposeAggregate("ws2", "vc-1", "a1", "host", dayText(0), "alice")
	wantErr(t, err, ErrNotFound, "another workspace")
	stated := Aggregate{Asset: "host", Day: dayText(0), Zone: DefaultZone, From: october, To: october.Add(day), Revision: 1, Result: &Result{Asset: "host", Profile: 1, Energy: Energy{Result: Complete, Joules: "999"}}}
	_, err = h.r.Propose("ws1", "vc-1", Proposal{ID: "forged", Kind: ProposeAggregate, Aggregate: &stated}, "alice")
	wantErr(t, err, ErrInvalid, "a caller-stated aggregate")
	_, err = h.r.Propose("ws1", "vc-1", Proposal{ID: "forged", Kind: ProposeSpan, Span: &Span{}, Aggregate: &stated}, "alice")
	wantErr(t, err, ErrInvalid, "an aggregate beside a span")
	before := h.r.dump()
	view, err := h.r.ProposeAggregate("ws1", "vc-1", "a1", "host", dayText(0), "alice")
	if err != nil || view.State != ProposalPending || view.Proposal.Aggregate.Result.Energy.Result != Complete || view.Proposal.Aggregate.Result.Energy.Joules != "871200" {
		t.Fatalf("%+v %v", view, err)
	}
	h.unchanged(before, "a proposed aggregate")
	if again, err := h.r.ProposeAggregate("ws1", "vc-1", "a1", "host", dayText(0), "alice"); err != nil || again.Proposal.Aggregate.Day != dayText(0) {
		t.Fatalf("a repeat: %v", err)
	}
	_, err = h.r.ProposeAggregate("ws1", "vc-1", "a1", "host", dayText(1), "alice")
	wantErr(t, err, ErrConflict, "the same id for another day")
	_, err = h.r.ProposeAggregate("ws1", "vc-1", "a2", "host", dayText(0), "carol")
	wantErr(t, err, ErrOverlap, "a second proposal for the day")
	if days := h.days("host", dayText(0), dayText(0)); days[0].Aggregate != "" || days[0].Result.Energy.Result != Complete {
		t.Fatalf("a proposed aggregate is not used: %+v", days[0])
	}
	_, err = h.r.ApproveProposal("ws1", "vc-1", "a1", "alice", everyone)
	wantErr(t, err, ErrRejected, "the proposer approves")
	_, err = h.r.ApproveProposal("ws1", "vc-1", "a1", "bob", onlyBob)
	wantErr(t, err, ErrRejected, "a proposer without the right")
	if _, err := h.r.VoidReading("ws1", "vc-1", "wh", at(4), 1, WithdrawnAtSource); err != nil {
		t.Fatal(err)
	}
	_, err = h.r.ApproveProposal("ws1", "vc-1", "a1", "bob", everyone)
	wantErr(t, err, ErrFactsChanged, "a fact changed after the proposal")
	if _, err := h.r.WithdrawProposal("ws1", "vc-1", "a1", "alice"); err != nil {
		t.Fatal(err)
	}
	h.aggregate("a3", "host", dayText(0))
	_, err = h.r.ProposeAggregate("ws1", "vc-1", "a4", "host", dayText(0), "alice")
	wantErr(t, err, ErrOverlap, "a revision of a day whose facts did not change")
	standings["col-1"] = Running
	_, err = h.r.ProposeAggregate("ws1", "vc-1", "a5", "host", dayText(1), "alice")
	wantErr(t, err, ErrRunning, "a day whose collection runs")
	standings["col-1"] = NotCountable
	if view, err := h.r.ProposeAggregate("ws1", "vc-1", "a5", "host", dayText(1), "alice"); err != nil || view.Proposal.Aggregate.Result.Energy.Result != Incomplete {
		t.Fatalf("an incomplete day is recorded truthfully: %+v %v", view, err)
	}
	delete(standings, "col-1")
	_, err = h.r.ApproveProposal("ws1", "vc-1", "a5", "bob", everyone)
	wantErr(t, err, ErrFactsChanged, "a standing that changed")
	changed := DefaultProfile()
	changed.StillSeconds = 7200
	if _, err := h.r.ProposeProfile(1, changed, "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.WithdrawProposal("ws1", "vc-1", "a5", "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ProposeAggregate("ws1", "vc-1", "a6", "host", dayText(1), "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ApproveProfile(2, "bob", everyone); err != nil {
		t.Fatal(err)
	}
	_, err = h.r.ApproveProposal("ws1", "vc-1", "a6", "bob", everyone)
	wantErr(t, err, ErrFactsChanged, "the profile changed after the proposal")
}

func TestALateFactAfterApprovalStandsSupersededPendingUntilANewRevision(t *testing.T) {
	h := newHarness(t, aggregateLimits)
	h.r.Wire(Ports{Collections: collections{}, Uses: &usesPort{answer: UseFree}})
	if _, err := h.r.InstallProfile(DefaultProfile()); err != nil {
		t.Fatal(err)
	}
	h.asset(host("host"))
	h.counter("wh", "host", "Wh")
	h.read("wh", hourly(0, 10, climbing)...)
	h.read("wh", hourly(14, 35, climbing)...)
	h.through(at(48))
	if text := settledText(h.usage("host", october, october.Add(day))); text != "incomplete[counter_gap] J=705600 settled=[] 0/0" {
		t.Fatal(text)
	}
	h.approved(lossProposal("l", "loss", "host", GroupEnergy, at(9), at(14)))
	settled := h.days("host", dayText(0), dayText(0))[0].Result
	if text := settledText(settled); text != "settled[] J=705600 settled=[unbilled_seconds] 0/18000" {
		t.Fatal(text)
	}
	if settled.Energy.Covered+settled.Energy.Unbilled != settled.Window || settled.Energy.Covered != 68400 {
		t.Fatalf("covered and unbilled seconds are disjoint: %+v", settled.Energy)
	}
	h.aggregate("a1", "host", dayText(0))
	h.read("wh", hourly(10, 4, climbing)...)
	if text := settledText(h.usage("host", october, october.Add(day))); text != "complete[] J=871200 settled=[] 0/0" {
		t.Fatalf("the raw day became complete with more energy: %s", text)
	}
	frozen := h.days("host", dayText(0), dayText(0))[0]
	if frozen.Aggregate != "a1" || frozen.Standing != SupersededPending || frozen.Frozen == nil || settledText(*frozen.Frozen) != "settled[] J=705600 settled=[unbilled_seconds] 0/18000" {
		t.Fatalf("the approved day stays frozen: %+v", frozen)
	}
	if settledText(frozen.Result) != "incomplete[superseded_pending] J=- settled=[] 0/0" || frozen.Result.Energy.Uncovered != 86400 || frozen.Result.Configuration.Result != Incomplete {
		t.Fatalf("the approved day stays frozen: %+v", frozen)
	}
	view, err := h.r.ProposeAggregate("ws1", "vc-1", "a2", "host", dayText(0), "alice")
	if err != nil || view.Proposal.Aggregate.Revision != 2 || view.Proposal.Aggregate.Supersedes != "a1" {
		t.Fatalf("%+v %v", view, err)
	}
	if frozen := h.days("host", dayText(0), dayText(0))[0]; frozen.Aggregate != "a1" {
		t.Fatal("a proposed revision is not used before approval")
	}
	_, err = h.r.ApproveProposal("ws1", "vc-1", "a2", "alice", everyone)
	wantErr(t, err, ErrRejected, "the proposer approves the revision")
	if _, err := h.r.ApproveProposal("ws1", "vc-1", "a2", "bob", everyone); err != nil {
		t.Fatal(err)
	}
	now := h.days("host", dayText(0), dayText(0))[0]
	if now.Aggregate != "a2" || now.Revision != 2 || now.Standing != "" || settledText(now.Result) != "complete[] J=871200 settled=[] 0/0" {
		t.Fatalf("%+v", now)
	}
	views, err := h.r.Aggregates("ws1", "vc-1", "host")
	if err != nil || len(views) != 2 || views[0].ID != "a1" || views[0].State != AggregateSuperseded || views[0].Standing != "" || views[1].State != AggregateApproved {
		t.Fatalf("%+v %v", views, err)
	}
	if text := settledText(*views[0].Aggregate.Result); text != "settled[] J=705600 settled=[unbilled_seconds] 0/18000" {
		t.Fatalf("the superseded revision is kept as it was: %s", text)
	}
}

func TestMarksAndProfilesAgainstAnApprovedDay(t *testing.T) {
	h := newHarness(t, aggregateLimits)
	h.r.Wire(Ports{Collections: collections{}, Uses: &usesPort{answer: UseFree}})
	if _, err := h.r.InstallProfile(DefaultProfile()); err != nil {
		t.Fatal(err)
	}
	h.asset(host("host"))
	h.counter("wh", "host", "Wh")
	h.read("wh", hourly(0, 49, climbing)...)
	h.through(at(48))
	h.aggregate("a1", "host", dayText(0))
	h.aggregate("a2", "host", dayText(1))
	changed := DefaultProfile()
	changed.BoundaryRule, changed.StillSeconds = RuleProRata, 600
	if _, err := h.r.ProposeProfile(1, changed, "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ApproveProfile(2, "bob", everyone); err != nil {
		t.Fatal(err)
	}
	for _, view := range h.days("host", dayText(0), dayText(1)) {
		if view.Standing != "" || view.Result.Profile != 1 {
			t.Fatalf("a profile change re-settles an approved day: %+v", view)
		}
	}
	r := h.r
	r.mu.Lock()
	held := r.marks["ws1"]
	key := markKey("vc-1", StreamSamples)
	held.expired[key] = append(held.expired[key], Checkpoint{Stream: StreamSamples, From: at(30), To: at(31), Collection: "col-1", Expired: true})
	r.mu.Unlock()
	views := h.days("host", dayText(0), dayText(1))
	if views[0].Standing != "" || views[0].Frozen != nil || views[1].Standing != SupersededPending || views[1].Frozen.Energy.Result != Complete || views[1].Result.Energy.Result != Incomplete || views[1].Result.Energy.Joules != "" {
		t.Fatalf("an expired mark that bumps no sequence still shows: %+v", views)
	}
}

func TestSourceRetentionExceededWithholdsOnlyItsDay(t *testing.T) {
	h := newHarness(t, aggregateLimits)
	h.r.Wire(Ports{Collections: collections{}, Uses: &usesPort{answer: UseFree}})
	if _, err := h.r.InstallProfile(DefaultProfile()); err != nil {
		t.Fatal(err)
	}
	h.asset(host("host"))
	h.counter("wh", "host", "Wh")
	h.read("wh", hourly(0, 745, climbing)...)
	h.through(november, 9)
	if out := h.usage("host", october, november); out.Energy.Result != Incomplete || !slices.Contains(out.Energy.Reasons, SourceRetentionExceeded) {
		t.Fatalf("the raw month: %s", en(out))
	}
	views := h.days("host", dayText(0), dayText(30))
	for index, view := range views {
		withheld := view.Result.Energy.Result == Incomplete && slices.Contains(view.Result.Energy.Reasons, SourceRetentionExceeded)
		if withheld != (index == 9) || !withheld && view.Result.Energy.Result != Complete {
			t.Fatalf("day %d: %s", index, settledText(view.Result))
		}
	}
	for n := range 31 {
		h.aggregate(fmt.Sprintf("a%d", n), "host", dayText(n))
	}
	views = h.days("host", dayText(0), dayText(30))
	rest := slices.Delete(slices.Clone(views), 9, 10)
	total, _, whole := dayJoules(rest)
	month := new(big.Int).Sub(big.NewInt(climbing(744)*3600), big.NewInt(climbing(0)*3600))
	tenth := new(big.Int).Sub(big.NewInt(climbing(240)*3600), big.NewInt(climbing(216)*3600))
	if !whole || total.Cmp(new(big.Int).Sub(month, tenth)) != 0 || views[9].Result.Energy.Result != Incomplete {
		t.Fatalf("%v %v", total, whole)
	}
}

func TestASettledDayShowsItsUnbilledSecondsAndNeverAPlainZero(t *testing.T) {
	h := newHarness(t, aggregateLimits)
	h.r.Wire(Ports{Collections: collections{}, Uses: &usesPort{answer: UseFree}})
	if _, err := h.r.InstallProfile(DefaultProfile()); err != nil {
		t.Fatal(err)
	}
	h.asset(host("host"))
	h.counter("wh", "host", "Wh")
	h.read("wh", hourly(24, 25, climbing)...)
	h.through(at(48))
	h.approved(lossProposal("l", "loss", "host", GroupEnergy, at(0), at(24)))
	h.aggregate("a1", "host", dayText(0))
	got := h.days("host", dayText(0), dayText(1))
	unread := got[0].Result.Energy
	if unread.Result != Settled || unread.Joules != "0" || unread.Unbilled != 86400 || unread.Covered != 0 || !slices.Equal(unread.Settlements, []string{UnbilledSeconds}) {
		t.Fatalf("%+v", unread)
	}
	if got[1].Result.Energy.Result != Complete || got[1].Result.Energy.Unbilled != 0 || len(got[1].Result.Energy.Settlements) != 0 {
		t.Fatalf("%+v", got[1].Result.Energy)
	}
	g := newHarness(t, aggregateLimits)
	g.r.Wire(Ports{Collections: collections{}, Uses: &usesPort{answer: UseFree}})
	g.asset(host("host"))
	g.put(summed("a", "host", "J", RolePrimary))
	g.put(summed("b", "host", "J", RolePrimary))
	zeros, power := make([]string, 12), make([]string, 12)
	for index := range zeros {
		zeros[index], power[index] = "0", "300"
	}
	g.samples("a", 1, zeros...)
	g.samples("b", 1, power...)
	g.approved(Proposal{ID: "g", Kind: ProposeMeterGroup, Group: &MeterGroup{ID: "g", Asset: "host", Group: GroupEnergy, Members: []string{"a", "b"}, Additive: true}})
	g.approved(lossProposal("p", "l", "host", GroupEnergy, at(0), at(1)))
	still := g.usage("host", at(0), at(1)).Energy
	if still.Result != Settled || still.Unbilled != 3600 || still.Covered != 0 || still.Uncovered != 3600 || still.Joules != "3600" {
		t.Fatalf("an accepted still hour is unbilled and not covered: %+v", still)
	}
}

func TestAPortOutageShowsATemporaryStandingAndNoUsableDay(t *testing.T) {
	h := newHarness(t, aggregateLimits)
	standings := collections{}
	h.r.Wire(Ports{Collections: standings, Uses: &usesPort{answer: UseFree}})
	if _, err := h.r.InstallProfile(DefaultProfile()); err != nil {
		t.Fatal(err)
	}
	h.asset(host("host"))
	h.counter("wh", "host", "Wh")
	h.read("wh", hourly(0, 25, climbing)...)
	h.through(at(24))
	h.aggregate("a1", "host", dayText(0))
	for _, c := range []struct {
		ports Ports
		want  string
	}{
		{Ports{Collections: collections{"col-1": Running}}, string(Running)},
		{Ports{Collections: collections{"col-1": Unavailable}}, string(Unavailable)},
		{Ports{}, string(Unavailable)},
		{Ports{Collections: collections{"col-1": Superseded}}, SupersededPending},
		{Ports{Collections: standings}, ""},
	} {
		h.r.Wire(c.ports)
		view := h.days("host", dayText(0), dayText(0))[0]
		if view.Standing != c.want || (view.Frozen != nil) != (c.want != "") {
			t.Fatalf("%v: %+v", c.ports, view)
		}
		if c.want != "" && (view.Result.Energy.Result != Incomplete || view.Result.Energy.Joules != "" || view.Result.Energy.Reasons[0] != c.want || view.Frozen.Energy.Joules != "871200") {
			t.Fatalf("%s: %+v", c.want, view.Result.Energy)
		}
		if views, err := h.r.Aggregates("ws1", "vc-1", "host"); err != nil || views[0].Standing != c.want {
			t.Fatalf("%s: %+v %v", c.want, views, err)
		}
	}
}

func TestAnAggregateTooLargeForOneRecordIsRefusedBeforeTheJournal(t *testing.T) {
	h, journal := journaled(t, propertySettings(), Ports{Collections: collections{}, Uses: &usesPort{answer: UseFree}})
	h.r.limits.Spans = 3000
	h.asset(machine("vm-1"))
	pad := strings.Repeat("o", 110)
	for index := range 2880 {
		from := october.Add(time.Duration(index) * 30 * time.Second)
		h.span(Span{ID: fmt.Sprintf("s%d", index), Asset: "vm-1", From: from, To: from.Add(30 * time.Second), CPUs: "2", Memory: Size{Value: "4", Unit: "GiB"}, Disk: Size{Value: "10", Unit: "GiB"},
			Organization: fmt.Sprintf("org-%s-%d", pad, index), Basis: BasisEvent})
	}
	h.through(at(24))
	before := journal.count()
	_, err := h.r.ProposeAggregate("ws1", "vc-1", "big", "vm-1", dayText(0), "alice")
	wantErr(t, err, ErrLimit, "an aggregate over one journal record")
	if journal.count() != before || h.r.Failed() {
		t.Fatal("the refused aggregate reached the journal")
	}
	if _, err := h.r.ProposalOf("ws1", "vc-1", "big"); err != ErrNotFound {
		t.Fatalf("%v", err)
	}
}
