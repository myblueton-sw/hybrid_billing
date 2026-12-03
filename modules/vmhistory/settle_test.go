package vmhistory

import (
	"fmt"
	"math/big"
	"testing"
	"time"
)

func minute(hours, minutes int) time.Time {
	return at(hours).Add(time.Duration(minutes) * time.Minute)
}

func (h *harness) rule(name string) {
	h.t.Helper()
	stated := DefaultProfile()
	stated.BoundaryRule = name
	if _, err := h.r.InstallProfile(stated); err != nil {
		h.t.Fatal(err)
	}
}

func settledText(out Result) string {
	return fmt.Sprintf("%s%v J=%s settled=%v %d/%d", out.Energy.Result, out.Energy.Reasons, absent(out.Energy.Joules), out.Energy.Settlements, out.Energy.Settled, out.Energy.Unbilled)
}

func crossingHost(t *testing.T, rule string) *harness {
	h := newHarness(t, roomy)
	h.r.Wire(Ports{Collections: collections{}, Uses: &usesPort{answer: UseFree}})
	if rule != "" {
		h.rule(rule)
	}
	h.asset(host("host"))
	h.counter("wh", "host", "Wh")
	h.read("wh", Reading{At: minute(0, 10), Value: "0", Generation: 1, Revision: 1}, Reading{At: minute(1, 10), Value: "70", Generation: 1, Revision: 1},
		Reading{At: minute(2, 10), Value: "100", Generation: 1, Revision: 1})
	return h
}

func TestProRataSettlesACrossingSegmentAndNoneKeepsTheBoundary(t *testing.T) {
	none := crossingHost(t, "")
	if got := settledText(none.usage("host", at(1), at(2))); got != "incomplete[boundary_not_read] J=- settled=[] 0/0" {
		t.Fatalf("the default rule: %s", got)
	}
	explicit := crossingHost(t, RuleNone)
	if a, b := en(explicit.usage("host", at(1), at(2))), en(none.usage("host", at(1), at(2))); a != b {
		t.Fatalf("an installed none differs from the default: %s against %s", a, b)
	}
	h := crossingHost(t, RuleProRata)
	got := h.usage("host", at(1), at(2))
	if text := settledText(got); text != "settled[] J=132000 settled=[boundary_settled] 3600/0" {
		t.Fatalf("pro rata: %s", text)
	}
	if got.Energy.Covered != 3600 || got.Energy.Uncovered != 0 || got.Energy.Total != "" {
		t.Fatalf("%+v", got.Energy)
	}
	inner := h.usage("host", minute(1, 10), at(2))
	if text := settledText(inner); text != "settled[] J=90000 settled=[boundary_settled] 3000/0" {
		t.Fatalf("one crossed edge: %s", text)
	}
	if text := settledText(h.usage("host", minute(0, 10), minute(2, 10))); text != "complete[] J=360000 settled=[] 0/0" {
		t.Fatalf("no crossed edge stays complete: %s", text)
	}
	whole := h.usage("host", minute(0, 15), minute(2, 0))
	left, right := h.usage("host", minute(0, 15), minute(1, 15)), h.usage("host", minute(1, 15), minute(2, 0))
	if left.Energy.Result != Settled || right.Energy.Result != Settled || joulesSum(left, right) != whole.Energy.Joules {
		t.Fatalf("adjoining aligned periods: %s + %s against %s", settledText(left), settledText(right), settledText(whole))
	}
	for name, edges := range map[string][2]time.Time{
		"a start off the 900 s grid": {minute(1, 0).Add(7 * time.Second), at(2)},
		"an end off the 900 s grid":  {at(1), minute(1, 50)},
	} {
		if text := settledText(h.usage("host", edges[0], edges[1])); text[:len("incomplete[boundary_not_read]")] != "incomplete[boundary_not_read]" {
			t.Fatalf("%s: %s", name, text)
		}
	}
}

func joulesSum(parts ...Result) string {
	sum := new(big.Rat)
	for _, part := range parts {
		value, _ := new(big.Rat).SetString(part.Energy.Joules)
		sum.Add(sum, value)
	}
	return exact(new(big.Int).Quo(new(big.Int).Mul(sum.Num(), million), sum.Denom()))
}

func TestAnIntervalCounterIsSettledOnlyOnItsOwnGrid(t *testing.T) {
	h := newHarness(t, roomy)
	h.rule(RuleProRata)
	h.asset(host("host"))
	hourly := alter(energyInterval("e", "host"), func(c *Counter) { c.Interval = 3600 })
	h.put(hourly)
	h.read("e", Reading{At: at(1), Value: "3600", Generation: 1, Revision: 1}, Reading{At: at(2), Value: "3600", Generation: 1, Revision: 1})
	if text := settledText(h.usage("host", minute(0, 15), at(2))); text != "incomplete[boundary_not_read] J=3600 settled=[] 0/0" {
		t.Fatalf("a 900 s edge inside an hourly interval: %s", text)
	}
	if text := settledText(h.usage("host", at(0), at(2))); text != "complete[] J=7200 settled=[] 0/0" {
		t.Fatalf("hourly edges: %s", text)
	}
}

func TestNoResultOverAnExpiredWindowIsCompleteOrSettled(t *testing.T) {
	h := crossingHost(t, RuleProRata)
	h.span(alter(sized("s", "host", 0, 4, "32", "", "", ""), func(s *Span) { s.Basis = BasisEvent }))
	if _, err := h.r.PutCheckpoint("ws1", "vc-1", Checkpoint{Stream: StreamSamples, From: at(1), To: at(2), Collection: "col-1", Expired: true}); err != nil {
		t.Fatal(err)
	}
	over := h.usage("host", minute(0, 15), minute(1, 15))
	if over.Energy.Result != Incomplete || over.Configuration.Result != Incomplete || over.Energy.Reasons[len(over.Energy.Reasons)-1] != SourceRetentionExceeded ||
		over.Configuration.Reasons[len(over.Configuration.Reasons)-1] != SourceRetentionExceeded {
		t.Fatalf("a period that overlaps the expired window: %s | %s", settledText(over), cfg(over))
	}
	if text := settledText(h.usage("host", at(2), minute(2, 15))); text != "incomplete[boundary_not_read not_read] J=- settled=[] 0/0" {
		t.Fatalf("a segment over the expired window is never settled as a boundary: %s", text)
	}
	if text := settledText(h.usage("host", minute(0, 15), at(1))); text != "incomplete[boundary_not_read] J=- settled=[] 0/0" {
		t.Fatalf("a period whose crossing segment reaches into the expired window: %s", text)
	}
	h.approved(Proposal{ID: "p1", Kind: ProposeAcceptLoss, Loss: &AcceptLoss{ID: "l1", Asset: "host", Group: GroupEnergy, From: at(1), To: at(3), Reference: "INC-7"}})
	if text := settledText(h.usage("host", at(2), minute(2, 15))); text != "incomplete[boundary_not_read] J=- settled=[unbilled_seconds] 0/300" {
		t.Fatalf("an accepted loss never settles a boundary: %s", text)
	}
	if text := settledText(h.usage("host", at(1), at(2))); text[:len("incomplete")] != "incomplete" {
		t.Fatalf("an accepted loss never settles an expired window: %s", text)
	}
	g := newHarness(t, roomy)
	g.r.Wire(Ports{Collections: collections{}, Uses: &usesPort{answer: UseFree}})
	g.asset(host("host"))
	g.counter("wh", "host", "Wh")
	g.read("wh", rd(2, "10", 1), rd(3, "20", 1))
	if _, err := g.r.PutCheckpoint("ws1", "vc-1", Checkpoint{Stream: StreamEvents, From: at(1), To: at(2), Collection: "col-1", Expired: true}); err != nil {
		t.Fatal(err)
	}
	g.approved(lossProposal("p1", "l1", "host", GroupEnergy, at(1), at(3)))
	if text := settledText(g.usage("host", at(1), at(3))); text != "incomplete[not_read source_retention_exceeded] J=36000 settled=[] 0/0" {
		t.Fatalf("unread seconds of an expired window are never accepted: %s", text)
	}
}

func lossProposal(id, loss, asset, group string, from, to time.Time) Proposal {
	return Proposal{ID: id, Kind: ProposeAcceptLoss, Loss: &AcceptLoss{ID: loss, Asset: asset, Group: group, From: from, To: to, Reference: "INC-1"}}
}

func resetHost(t *testing.T) *harness {
	h := newHarness(t, roomy)
	h.r.Wire(Ports{Collections: collections{}, Uses: &usesPort{answer: UseFree}})
	h.asset(host("host"))
	h.counter("wh", "host", "Wh")
	h.read("wh", rd(0, "10", 1), rd(1, "20", 1), rd(2, "5", 2), rd(3, "15", 2))
	return h
}

func TestAnAcceptedLossSettlesAResetAsUnbilledSecondsAndAddsNoEnergy(t *testing.T) {
	h := resetHost(t)
	if text := settledText(h.usage("host", at(0), at(3))); text != "incomplete[counter_reset] J=72000 settled=[] 0/0" {
		t.Fatalf("a reset: %s", text)
	}
	h.approved(lossProposal("p0", "l0", "host", GroupCPUUsed, at(1), at(2)))
	if text := settledText(h.usage("host", at(0), at(3))); text != "incomplete[counter_reset] J=72000 settled=[] 0/0" {
		t.Fatalf("a loss of another group: %s", text)
	}
	h.approved(lossProposal("p2", "l2", "host", GroupEnergy, at(1), minute(1, 30)))
	if text := settledText(h.usage("host", at(0), at(3))); text != "incomplete[counter_reset] J=72000 settled=[] 0/0" {
		t.Fatalf("a loss over the start of the reset: %s", text)
	}
	h.approved(lossProposal("p1", "l1", "host", GroupEnergy, minute(1, 30), at(2)))
	got := h.usage("host", at(0), at(3))
	if text := settledText(got); text != "settled[] J=72000 settled=[unbilled_seconds] 0/3600" {
		t.Fatalf("two adjoining losses over the reset: %s", text)
	}
	if got.Energy.Covered != 7200 || got.Energy.Uncovered != 3600 {
		t.Fatalf("an unbilled second is not covered: %+v", got.Energy)
	}
	if text := settledText(h.usage("host", at(0), at(1))); text != "complete[] J=36000 settled=[] 0/0" {
		t.Fatalf("a loss outside the period settles nothing: %s", text)
	}
	views, err := h.r.Losses("ws1", "vc-1", "host")
	if err != nil || len(views) != 3 || views[0].Loss.ID != "l0" || views[1].Loss.ID != "l2" || views[2].Loss.ID != "l1" || views[1].State != Live || fmt.Sprint(views[1].Loss.Origins) != "[{  0 p2}]" {
		t.Fatalf("%+v %v", views, err)
	}
	h.approved(Proposal{ID: "v1", Kind: VoidLossProposal, Target: "l2", Reason: WrongReport})
	if text := settledText(h.usage("host", at(0), at(3))); text != "incomplete[counter_reset] J=72000 settled=[] 0/0" {
		t.Fatalf("a voided loss: %s", text)
	}
	_, err = h.r.Propose("ws1", "vc-1", Proposal{ID: "v2", Kind: VoidLossProposal, Target: "l2", Reason: WrongReport}, "alice")
	wantErr(t, err, ErrRejected, "a void of a voided loss")
}

func TestAnAcceptedLossSettlesGapsAndUnreadSecondsOnly(t *testing.T) {
	h := newHarness(t, roomy)
	h.r.Wire(Ports{Collections: collections{"col-2": Running}, Uses: &usesPort{answer: UseFree}})
	h.asset(host("host"))
	h.counter("wh", "host", "Wh")
	h.read("wh", rd(1, "10", 1), rd(3, "30", 1), rd(4, "40", 1))
	if text := settledText(h.usage("host", at(0), at(4))); text != "incomplete[counter_gap not_read] J=36000 settled=[] 0/0" {
		t.Fatalf("a gap and an unread hour: %s", text)
	}
	h.approved(lossProposal("p1", "l1", "host", GroupEnergy, at(0), at(3)))
	if text := settledText(h.usage("host", at(0), at(4))); text != "settled[] J=36000 settled=[unbilled_seconds] 0/10800" {
		t.Fatalf("an accepted gap and unread hour: %s", text)
	}
	if text := joulesOf(h.usage("host", at(0), at(1))); text != "settled[] J=0 Wh=0 wh:primary=-" {
		t.Fatalf("an accepted unread hour bills zero: %s", text)
	}
	if text := settledText(h.usage("host", at(0), at(5))); text != "incomplete[not_read] J=36000 settled=[unbilled_seconds] 0/7200" {
		t.Fatalf("a second unread hour outside the loss: %s", text)
	}
	h.counter("wh2", "host", "Wh")
	h.read("wh2", rd(3, "1", 1), rd(4, "2", 1))
	if text := settledText(h.usage("host", at(0), at(4))); text != "incomplete[counters_overlap] J=- settled=[unbilled_seconds] 0/10800" {
		t.Fatalf("an accepted loss never settles an overlap: %s", text)
	}
	g := newHarness(t, roomy)
	g.r.Wire(Ports{Collections: collections{"col-2": Running}, Uses: &usesPort{answer: UseFree}})
	g.asset(host("host"))
	g.counter("wh", "host", "Wh")
	g.read("wh", rd(1, "10", 1), alter(rd(3, "30", 1), func(r *Reading) { r.Origins = []Origin{{Collection: "col-2", Artifact: "a"}} }))
	g.approved(lossProposal("p1", "l1", "host", GroupEnergy, at(0), at(3)))
	if text := settledText(g.usage("host", at(0), at(3))); text != "incomplete[collection_running] J=- settled=[unbilled_seconds] 0/10800" {
		t.Fatalf("an accepted loss never settles a provenance standing: %s", text)
	}
}

func TestAnAcceptedLossNeedsTwoPersonsAndAFittingForm(t *testing.T) {
	h := resetHost(t)
	h.asset(machine("vm-1"))
	port := &usesPort{answer: UseFree}
	h.r.Wire(Ports{Collections: collections{}, Uses: port})
	good := lossProposal("p1", "l1", "host", GroupEnergy, at(1), at(2))
	for name, c := range map[string]struct {
		stated Proposal
		want   error
	}{
		"no loss":          {alter(good, func(p *Proposal) { p.Loss = nil }), ErrInvalid},
		"a span beside it": {alter(good, func(p *Proposal) { p.Span = &Span{} }), ErrInvalid},
		"an unknown group": {lossProposal("p1", "l1", "host", "power", at(1), at(2)), ErrInvalid},
		"no reference": {alter(good, func(p *Proposal) {
			p.Loss = &AcceptLoss{ID: "l1", Asset: "host", Group: GroupEnergy, From: at(1), To: at(2)}
		}), ErrInvalid},
		"an empty period":   {lossProposal("p1", "l1", "host", GroupEnergy, at(2), at(2)), ErrInvalid},
		"a stated origin":   {alter(good, func(p *Proposal) { l := *good.Loss; l.Origins = delivery(); p.Loss = &l }), ErrInvalid},
		"a longest period":  {lossProposal("p1", "l1", "host", GroupEnergy, at(0), at(0).Add(41*day)), ErrInvalid},
		"an unknown asset":  {lossProposal("p1", "l1", "host-z", GroupEnergy, at(1), at(2)), ErrNotFound},
		"before the asset":  {lossProposal("p1", "l1", "host", GroupEnergy, october.Add(-11*day), at(2)), ErrRejected},
		"a void target":     {Proposal{ID: "p1", Kind: VoidLossProposal, Target: "zz", Reason: ByOperator}, ErrNotFound},
		"a source withdraw": {Proposal{ID: "p1", Kind: VoidLossProposal, Target: "l1", Reason: WithdrawnAtSource}, ErrInvalid},
	} {
		_, err := h.r.Propose("ws1", "vc-1", c.stated, "alice")
		wantErr(t, err, c.want, name)
	}
	before := h.r.dump()
	if _, err := h.r.Propose("ws1", "vc-1", good, "alice"); err != nil {
		t.Fatal(err)
	}
	h.unchanged(before, "a proposed loss")
	if text := settledText(h.usage("host", at(0), at(3))); text != "incomplete[counter_reset] J=72000 settled=[] 0/0" {
		t.Fatalf("a proposed loss settles nothing: %s", text)
	}
	_, err := h.r.ApproveProposal("ws1", "vc-1", "p1", "alice", everyone)
	wantErr(t, err, ErrRejected, "the proposer approves the loss")
	port.answer = UseHeld
	_, err = h.r.ApproveProposal("ws1", "vc-1", "p1", "bob", everyone)
	wantErr(t, err, ErrInUse, "a loss over a period in use")
	port.answer = UseFree
	if _, err := h.r.ApproveProposal("ws1", "vc-1", "p1", "bob", everyone); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		stated Proposal
		want   error
	}{
		"the same loss again":         {lossProposal("p5", "l1", "host", GroupEnergy, at(1), at(2)), ErrConflict},
		"an overlapping loss":         {lossProposal("p6", "l6", "host", GroupEnergy, minute(1, 30), at(3)), ErrRejected},
		"another group may overlap":   {lossProposal("p2", "l2", "host", GroupCPUUsed, at(1), at(2)), nil},
		"another asset may overlap":   {lossProposal("p3", "l3", "vm-1", GroupEnergy, at(1), at(2)), nil},
		"an adjoining loss is a loss": {lossProposal("p4", "l4", "host", GroupEnergy, at(2), at(3)), nil},
	} {
		_, err := h.r.Propose("ws1", "vc-1", c.stated, "alice")
		if c.want == nil {
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			continue
		}
		wantErr(t, err, c.want, name)
	}
	_, err = h.r.Losses("ws2", "vc-1", "host")
	wantErr(t, err, ErrNotFound, "another workspace")
}

func TestAStillMemberOfAnAdditiveGroupIsSettledWithoutDroppingTheOthers(t *testing.T) {
	h := newHarness(t, roomy)
	h.r.Wire(Ports{Collections: collections{}, Uses: &usesPort{answer: UseFree}})
	h.asset(host("host"))
	h.put(summed("a", "host", "J", RolePrimary))
	h.put(summed("b", "host", "J", RolePrimary))
	zeros, power := make([]string, 12), make([]string, 12)
	for index := range zeros {
		zeros[index], power[index] = "0", "300"
	}
	h.samples("a", 1, zeros...)
	h.samples("b", 1, power...)
	h.approved(Proposal{ID: "g", Kind: ProposeMeterGroup, Group: &MeterGroup{ID: "g", Asset: "host", Group: GroupEnergy, Members: []string{"a", "b"}, Additive: true}})
	if text := settledText(h.usage("host", at(0), at(1))); text != "incomplete[meter_still] J=3600 settled=[] 0/0" {
		t.Fatalf("a still member: %s", text)
	}
	h.approved(lossProposal("p1", "l1", "host", GroupEnergy, at(0), minute(0, 30)))
	if text := settledText(h.usage("host", at(0), at(1))); text != "incomplete[meter_still] J=3600 settled=[] 0/0" {
		t.Fatalf("a loss over part of the still hour: %s", text)
	}
	h.approved(lossProposal("p2", "l2", "host", GroupEnergy, minute(0, 30), at(1)))
	got := h.usage("host", at(0), at(1))
	if text := settledText(got); text != "settled[] J=3600 settled=[unbilled_seconds] 0/3600" {
		t.Fatalf("an accepted still hour keeps the other member's energy: %s", text)
	}
	if joulesOf(got) != "settled[] J=3600 Wh=1 a:primary=0 b:primary=3600" {
		t.Fatal(joulesOf(got))
	}
}

func TestAnEpochRolledOutOfAnAdditiveGroupIsReDeclaredNamingBothEpochs(t *testing.T) {
	h := newHarness(t, roomy)
	h.r.Wire(Ports{Collections: collections{}, Uses: &usesPort{answer: UseFree}})
	h.asset(host("host"))
	first := alter(summed("a1", "host", "J", RolePrimary), func(c *Counter) { c.Meter = "meter-a" })
	h.put(first)
	h.put(summed("b", "host", "J", RolePrimary))
	tens := make([]string, 12)
	for index := range tens {
		tens[index] = "10"
	}
	h.samples("a1", -11, tens...)
	h.samples("b", -11, tens...)
	h.samples("b", 1, tens...)
	h.approved(Proposal{ID: "g1", Kind: ProposeMeterGroup, Group: &MeterGroup{ID: "g1", Asset: "host", Group: GroupEnergy, Members: []string{"a1", "b"}, Additive: true}})
	h.put(alter(first, func(c *Counter) { c.ID = "a2" }))
	h.samples("a2", 1, tens...)
	if text := settledText(h.usage("host", at(-1), at(1))); text != "incomplete[counters_overlap] J=- settled=[] 0/0" {
		t.Fatalf("a new epoch outside the group withholds the total: %s", text)
	}
	h.approved(Proposal{ID: "v1", Kind: VoidGroupProposal, Target: "g1", Reason: ByOperator})
	h.approved(Proposal{ID: "g2", Kind: ProposeMeterGroup, Group: &MeterGroup{ID: "g2", Asset: "host", Group: GroupEnergy, Members: []string{"a1", "a2", "b"}, Additive: true}})
	if text := settledText(h.usage("host", at(-1), at(1))); text != "complete[] J=480 settled=[] 0/0" {
		t.Fatalf("a group naming both epochs: %s", text)
	}
}

func TestAnAcceptedLossBesideAFullRedundantMeterIsWithheld(t *testing.T) {
	g := newHarness(t, roomy)
	g.r.Wire(Ports{Collections: collections{}, Uses: &usesPort{answer: UseFree}})
	g.asset(host("host"))
	g.counter("wh", "host", "Wh")
	g.read("wh", rd(0, "0", 1), rd(1, "20", 1), rd(2, "5", 2), rd(3, "25", 2))
	if state, err := g.r.PutCounter("ws1", "vc-1", alter(hb200(Counter{ID: "chk", Asset: "host", Unit: "Wh", MaxGap: 3600}), func(c *Counter) { c.Role = RoleRedundant })); err != nil || state != Live {
		t.Fatal(state, err)
	}
	g.read("chk", rd(0, "0", 1), rd(1, "10", 1), rd(2, "20", 1), rd(3, "30", 1))
	if text := settledText(g.usage("host", at(0), at(3))); text != "incomplete[counter_reset] J=144000 settled=[] 0/0" {
		t.Fatalf("a reset beside a redundant meter: %s", text)
	}
	g.approved(lossProposal("p1", "l1", "host", GroupEnergy, at(1), at(2)))
	if text := settledText(g.usage("host", at(0), at(3))); text != "incomplete[meters_disagree] J=144000 settled=[] 0/0" {
		t.Fatalf("an accepted loss the redundant meter cannot cross-check: %s", text)
	}
}

func usedText(out Result) string {
	var text string
	for _, entry := range out.Used {
		text += fmt.Sprintf("%s %s%v total=%s settled=%v unbilled=%d;", entry.Quantity, entry.Result, entry.Reasons, absent(entry.Total), entry.Settlements, entry.Unbilled)
	}
	return text
}

func TestAUsedGroupLossSettlesUnreadSecondsAndNeverABoundary(t *testing.T) {
	for _, rule := range []string{RuleNone, RuleProRata} {
		h := newHarness(t, roomy)
		h.r.Wire(Ports{Collections: collections{}, Uses: &usesPort{answer: UseFree}})
		h.rule(rule)
		h.asset(machine("vm-1"))
		h.put(level("cpu", "vm-1", QuantityCPUUsed, "MHz", RolePrimary))
		h.samples("cpu", 1, "100", "100", "100", "100", "100", "100")
		if text := usedText(h.usage("vm-1", at(0), at(1))); text != "cpu_used incomplete[not_read] total=180000 settled=[] unbilled=0;" {
			t.Fatalf("%s: half an hour read: %s", rule, text)
		}
		if text := usedText(h.usage("vm-1", minute(0, 2), minute(0, 20))); text != "cpu_used incomplete[boundary_not_read] total=90000 settled=[] unbilled=0;" {
			t.Fatalf("%s: a used boundary is never settled: %s", rule, text)
		}
		h.approved(lossProposal("p1", "l1", "vm-1", GroupCPUUsed, minute(0, 30), at(2)))
		if text := usedText(h.usage("vm-1", at(0), at(1))); text != "cpu_used settled[] total=180000 settled=[unbilled_seconds] unbilled=1800;" {
			t.Fatalf("%s: an accepted unread half hour: %s", rule, text)
		}
		if text := usedText(h.usage("vm-1", at(1), at(2))); text != "cpu_used settled[] total=0 settled=[unbilled_seconds] unbilled=3600;" {
			t.Fatalf("%s: a wholly lost hour: %s", rule, text)
		}
		if text := usedText(h.usage("vm-1", minute(0, 2), minute(0, 20))); text != "cpu_used incomplete[boundary_not_read] total=90000 settled=[] unbilled=0;" {
			t.Fatalf("%s: a loss never settles a used boundary: %s", rule, text)
		}
	}
}
