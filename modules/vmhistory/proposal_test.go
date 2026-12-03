package vmhistory

import (
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"
)

type usesPort struct {
	answer UseAnswer
	asked  []string
}

func (u *usesPort) InUse(workspaceID, source, asset string, from, to time.Time) UseAnswer {
	u.asked = append(u.asked, fmt.Sprintf("%s/%s/%s %s %s", workspaceID, source, asset, stamp(from), stamp(to)))
	return u.answer
}

func onlyBob(actor string) bool { return actor == "bob" }

func (h *harness) approved(p Proposal) {
	h.t.Helper()
	if view, err := h.r.Propose("ws1", "vc-1", p, "alice"); err != nil || view.State != ProposalPending {
		h.t.Fatalf("propose %s: %+v %v", p.ID, view, err)
	}
	if view, err := h.r.ApproveProposal("ws1", "vc-1", p.ID, "bob", everyone); err != nil || view.State != ProposalApproved {
		h.t.Fatalf("approve %s: %+v %v", p.ID, view, err)
	}
}

func operatorSpan(id, asset string, from, to int) Span {
	return alter(sized(id, asset, from, to, "2", "1 GiB", "1 GiB", "org-a"), func(s *Span) { s.Basis, s.Origins = BasisOperator, nil })
}

func TestOperatorFactsCountOnlyAfterTwoPersonApproval(t *testing.T) {
	h := newHarness(t, nil)
	h.asset(machine("vm-1"))
	h.asset(alter(machine("host-a"), func(a *Asset) { a.Kind = Host }))
	p := Proposal{ID: "p1", Kind: ProposeSpan, Span: &Span{}}
	*p.Span = operatorSpan("op", "vm-1", 0, 2)
	_, err := h.r.Propose("ws1", "vc-1", p, "alice")
	wantErr(t, err, ErrUnavailable, "no uses port")
	if err.Error() != "dependency_unavailable" {
		t.Fatal(err)
	}
	port := &usesPort{answer: UseFree}
	h.r.Wire(Ports{Collections: collections{}, Uses: port})
	for name, stated := range map[string]Proposal{
		"no identifier":   alter(p, func(q *Proposal) { q.ID = "" }),
		"an unknown kind": alter(p, func(q *Proposal) { q.Kind = "span_resize" }),
		"no span":         alter(p, func(q *Proposal) { q.Span = nil }),
		"an event basis": alter(p, func(q *Proposal) {
			q.Span = &Span{}
			*q.Span = alter(operatorSpan("op", "vm-1", 0, 2), func(s *Span) { s.Basis = BasisEvent })
		}),
		"a stated origin": alter(p, func(q *Proposal) {
			q.Span = &Span{}
			*q.Span = alter(operatorSpan("op", "vm-1", 0, 2), func(s *Span) { s.Origins = delivery() })
		}),
		"a malformed span": alter(p, func(q *Proposal) {
			q.Span = &Span{}
			*q.Span = alter(operatorSpan("op", "vm-1", 0, 2), func(s *Span) { s.CPUs = "x" })
		}),
		"a second payload":     alter(p, func(q *Proposal) { q.Group = &MeterGroup{} }),
		"a target with a span": alter(p, func(q *Proposal) { q.Target = "s" }),
	} {
		_, err := h.r.Propose("ws1", "vc-1", stated, "alice")
		wantErr(t, err, ErrInvalid, name)
	}
	_, err = h.r.Propose("ws1", "vc-1", p, "")
	wantErr(t, err, ErrInvalid, "no proposer")
	_, err = h.r.Propose("ws2", "vc-1", p, "alice")
	wantErr(t, err, ErrNotFound, "another workspace")
	_, err = h.r.Propose("ws1", "vc-1", alter(p, func(q *Proposal) { q.Span = &Span{}; *q.Span = operatorSpan("op", "vm-9", 0, 2) }), "alice")
	wantErr(t, err, ErrNotFound, "an unknown asset")
	_, err = h.r.Propose("ws1", "vc-1", alter(p, func(q *Proposal) { q.Span = &Span{}; *q.Span = operatorSpan("op", "vm-1", 0, 24*60) }), "alice")
	wantErr(t, err, ErrRejected, "a span past the registry's time")
	port.answer = UseHeld
	_, err = h.r.Propose("ws1", "vc-1", p, "alice")
	wantErr(t, err, ErrInUse, "a span inside a fact in use")
	if err.Error() != "the stored state or a rule does not allow this step: fact_in_use" {
		t.Fatal(err)
	}
	port.answer, port.asked = UseFree, nil
	before := h.r.dump()
	view, err := h.r.Propose("ws1", "vc-1", p, "alice")
	if err != nil || view.State != ProposalPending || view.Proposer != "alice" || view.Proposal.Span.Basis != BasisOperator || !view.Proposed.Equal(start) {
		t.Fatalf("%+v %v", view, err)
	}
	if fmt.Sprint(port.asked) != "[ws1/vc-1/vm-1 "+stamp(at(0))+" "+stamp(at(2))+"]" {
		t.Fatalf("the in-use check names the span's asset and time: %v", port.asked)
	}
	h.unchanged(before, "a proposal")
	if got := cfg(h.usage("vm-1", at(0), at(2))); got != "incomplete[not_covered] 0/7200" {
		t.Fatalf("a proposed span does not count: %s", got)
	}
	if again, err := h.r.Propose("ws1", "vc-1", p, "alice"); err != nil || !reflect.DeepEqual(again, view) {
		t.Fatalf("a repeat: %+v %v", again, err)
	}
	_, err = h.r.Propose("ws1", "vc-1", p, "carol")
	wantErr(t, err, ErrConflict, "the same proposal by another person")
	_, err = h.r.Propose("ws1", "vc-1", alter(p, func(q *Proposal) { q.Span = &Span{}; *q.Span = operatorSpan("op", "vm-1", 0, 3) }), "alice")
	wantErr(t, err, ErrConflict, "the same identifier for another span")
	_, err = h.r.ApproveProposal("ws1", "vc-1", "p1", "alice", everyone)
	wantErr(t, err, ErrRejected, "the proposer approves")
	_, err = h.r.ApproveProposal("ws1", "vc-1", "p1", "bob", onlyBob)
	wantErr(t, err, ErrRejected, "the proposer lost the right")
	_, err = h.r.ApproveProposal("ws1", "vc-1", "p1", "carol", onlyBob)
	wantErr(t, err, ErrRejected, "an approver without the right")
	_, err = h.r.ApproveProposal("ws1", "vc-1", "p9", "bob", everyone)
	wantErr(t, err, ErrNotFound, "an unknown proposal")
	_, err = h.r.ApproveProposal("ws2", "vc-1", "p1", "bob", everyone)
	wantErr(t, err, ErrNotFound, "another workspace")
	_, err = h.r.ApproveProposal("ws1", "vc-1", "p1", "bob", nil)
	wantErr(t, err, ErrInvalid, "no rights check")
	port.answer = UseHeld
	_, err = h.r.ApproveProposal("ws1", "vc-1", "p1", "bob", everyone)
	wantErr(t, err, ErrInUse, "a fact that came into use after the proposal")
	port.answer = UseUnknown
	_, err = h.r.ApproveProposal("ws1", "vc-1", "p1", "bob", everyone)
	wantErr(t, err, ErrUnavailable, "the uses port did not answer")
	h.unchanged(before, "refused approvals")
	if pending, err := h.r.ProposalOf("ws1", "vc-1", "p1"); err != nil || pending.State != ProposalPending {
		t.Fatalf("%+v %v", pending, err)
	}
	port.answer = UseFree
	h.clock.advance(time.Minute)
	approved, err := h.r.ApproveProposal("ws1", "vc-1", "p1", "bob", everyone)
	if err != nil || approved.State != ProposalApproved || approved.Approver != "bob" || !approved.Decided.Equal(start.Add(time.Minute)) {
		t.Fatalf("%+v %v", approved, err)
	}
	h.r.Wire(Ports{Collections: collections{"col-1": Running}, Uses: port})
	if got := cfg(h.usage("vm-1", at(0), at(2))); got != "incomplete[collection_running] 7200/0 org-a:7200 cpu=14400/0 mem=7730941132800/0 disk=7730941132800/0" {
		t.Fatalf("an approved operator span counts while the asset's collection runs: %s", got)
	}
	h.r.Wire(Ports{Collections: collections{}, Uses: port})
	if got := cfg(h.usage("vm-1", at(0), at(2))); got != "complete[] 7200/0 org-a:7200 cpu=14400/0 mem=7730941132800/0 disk=7730941132800/0" {
		t.Fatalf("an approved operator span is billable: %s", got)
	}
	spans, _ := h.r.Spans("ws1", "vc-1", "vm-1", time.Time{}, 4)
	if fmt.Sprint(spans.Items[0].Origins) != "[{  0 p1}]" || spans.Items[0].Basis != BasisOperator {
		t.Fatalf("%+v", spans.Items[0])
	}
	if again, err := h.r.ApproveProposal("ws1", "vc-1", "p1", "bob", everyone); err != nil || !reflect.DeepEqual(again, approved) {
		t.Fatalf("a repeated approval: %+v %v", again, err)
	}
	_, err = h.r.ApproveProposal("ws1", "vc-1", "p1", "carol", everyone)
	wantErr(t, err, ErrConflict, "a second approver")
	if again, err := h.r.Propose("ws1", "vc-1", p, "alice"); err != nil || !reflect.DeepEqual(again, approved) {
		t.Fatalf("a repeated proposal after approval: %+v %v", again, err)
	}
	_, err = h.r.PutSpan("ws1", "vc-1", alter(operatorSpan("op", "vm-1", 0, 2), func(s *Span) { s.Basis, s.Origins = BasisEvent, delivery() }))
	wantErr(t, err, ErrConflict, "a collected span under the operator span's identifier")
	_, err = h.r.VoidSpan("ws1", "vc-1", "op", ByOperator)
	wantErr(t, err, ErrRejected, "an operator span voided by one person")
	_, err = h.r.Propose("ws1", "vc-1", Proposal{ID: "p2", Kind: VoidSpanProposal, Target: "op", Reason: WithdrawnAtSource}, "carol")
	wantErr(t, err, ErrInvalid, "an operator fact is not withdrawn at the source")
	h.approved(Proposal{ID: "p2", Kind: VoidSpanProposal, Target: "op", Reason: ByOperator})
	if got := cfg(h.usage("vm-1", at(0), at(2))); got != "incomplete[not_covered] 0/7200" {
		t.Fatalf("a voided operator span: %s", got)
	}
	_, err = h.r.Propose("ws1", "vc-1", Proposal{ID: "p3", Kind: VoidSpanProposal, Target: "op", Reason: ByOperator}, "alice")
	wantErr(t, err, ErrRejected, "a void of a voided span")
	h.span(sized("collected", "vm-1", 2, 3, "1", "", "", ""))
	h.approved(Proposal{ID: "p4", Kind: VoidSpanProposal, Target: "collected", Reason: WrongReport})
	if page, _ := h.r.Spans("ws1", "vc-1", "vm-1", time.Time{}, 4); len(page.Items) != 0 {
		t.Fatalf("%+v", page)
	}
	placed := Placement{ID: "pl", VM: "vm-1", Host: "host-a", From: at(0), To: at(4), Basis: BasisOperator}
	h.approved(Proposal{ID: "p5", Kind: ProposePlacement, Placement: &placed})
	if page, _ := h.r.Placements("ws1", "vc-1", "vm-1", time.Time{}, 4); len(page.Items) != 1 || fmt.Sprint(page.Items[0].Origins) != "[{  0 p5}]" {
		t.Fatalf("%+v", page)
	}
	_, err = h.r.VoidPlacement("ws1", "vc-1", "pl", ByOperator)
	wantErr(t, err, ErrRejected, "an operator placement voided by one person")
	port.asked = nil
	h.approved(Proposal{ID: "p6", Kind: VoidPlacementProposal, Target: "pl", Reason: ByOperator})
	if len(port.asked) != 4 || port.asked[0] != "ws1/vc-1/vm-1 "+stamp(at(0))+" "+stamp(at(4)) || port.asked[1] != "ws1/vc-1/host-a "+stamp(at(0))+" "+stamp(at(4)) {
		t.Fatalf("a placement is checked for its VM and its host at proposal and approval: %v", port.asked)
	}
}

func TestAProposalIsWithdrawnOrClosedAndBounded(t *testing.T) {
	h := newHarness(t, nil)
	h.r.Wire(Ports{Collections: collections{}, Uses: &usesPort{answer: UseFree}})
	h.asset(machine("vm-1"))
	p := Proposal{ID: "p1", Kind: ProposeSpan, Span: &Span{}}
	*p.Span = operatorSpan("op", "vm-1", 0, 2)
	if _, err := h.r.Propose("ws1", "vc-1", p, "alice"); err != nil {
		t.Fatal(err)
	}
	_, err := h.r.WithdrawProposal("ws1", "vc-1", "p1", "bob")
	wantErr(t, err, ErrRejected, "a withdrawal by another person")
	_, err = h.r.WithdrawProposal("ws1", "vc-1", "p9", "alice")
	wantErr(t, err, ErrNotFound, "an unknown proposal")
	_, err = h.r.WithdrawProposal("ws2", "vc-1", "p1", "alice")
	wantErr(t, err, ErrNotFound, "another workspace")
	h.clock.advance(time.Minute)
	view, err := h.r.WithdrawProposal("ws1", "vc-1", "p1", "alice")
	if err != nil || view.State != ProposalWithdrawn || !view.Decided.Equal(start.Add(time.Minute)) {
		t.Fatalf("%+v %v", view, err)
	}
	if again, err := h.r.WithdrawProposal("ws1", "vc-1", "p1", "alice"); err != nil || !reflect.DeepEqual(again, view) {
		t.Fatalf("a repeated withdrawal: %+v %v", again, err)
	}
	_, err = h.r.ApproveProposal("ws1", "vc-1", "p1", "bob", everyone)
	wantErr(t, err, ErrConflict, "an approval after the withdrawal")
	_, err = h.r.Propose("ws1", "vc-1", p, "alice")
	wantErr(t, err, ErrConflict, "a withdrawn identifier proposed again")
	_, err = h.r.CloseProposal("ws1", "vc-1", "p1", "system", func(string) bool { return false })
	wantErr(t, err, ErrConflict, "a closure after the withdrawal")
	p.ID = "p2"
	if _, err := h.r.Propose("ws1", "vc-1", p, "alice"); err != nil {
		t.Fatal(err)
	}
	_, err = h.r.CloseProposal("ws1", "vc-1", "p2", "system", everyone)
	wantErr(t, err, ErrRejected, "a proposer who still holds the right")
	_, err = h.r.CloseProposal("ws1", "vc-1", "p2", "system", nil)
	wantErr(t, err, ErrInvalid, "no rights check")
	closed, err := h.r.CloseProposal("ws1", "vc-1", "p2", "system", onlyBob)
	if err != nil || closed.State != ProposalClosed || closed.Closer != "system" || closed.Closing != RequesterLostRight || closed.Approver != "" {
		t.Fatalf("%+v %v", closed, err)
	}
	_, err = h.r.ApproveProposal("ws1", "vc-1", "p2", "bob", everyone)
	wantErr(t, err, ErrConflict, "an approval after the closure")
	_, err = h.r.WithdrawProposal("ws1", "vc-1", "p2", "alice")
	wantErr(t, err, ErrConflict, "a withdrawal after the closure")
	if got, err := h.r.ProposalOf("ws1", "vc-1", "p2"); err != nil || !reflect.DeepEqual(got, closed) {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := h.r.ProposalOf("ws2", "vc-1", "p2"); err != ErrNotFound {
		t.Fatal(err)
	}
	closed.Proposal.Span.ID = "changed"
	if got, _ := h.r.ProposalOf("ws1", "vc-1", "p2"); got.Proposal.Span.ID != "op" {
		t.Fatal("a listed proposal shares its span")
	}
	h.span(sized("s", "vm-1", 4, 5, "1", "", "", ""))
	for index := 0; index < maxProposals; index++ {
		if _, err := h.r.Propose("ws1", "vc-1", Proposal{ID: fmt.Sprintf("v%d", index), Kind: VoidSpanProposal, Target: "s", Reason: ByOperator}, "alice"); err != nil {
			t.Fatal(index, err)
		}
	}
	_, err = h.r.Propose("ws1", "vc-1", Proposal{ID: "one-more", Kind: VoidSpanProposal, Target: "s", Reason: ByOperator}, "alice")
	wantErr(t, err, ErrLimit, "pending proposals are bounded")
	if _, err := h.r.WithdrawProposal("ws1", "vc-1", "v0", "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.Propose("ws1", "vc-1", Proposal{ID: "one-more", Kind: VoidSpanProposal, Target: "s", Reason: ByOperator}, "alice"); err != nil {
		t.Fatalf("decided proposals do not count against the pending bound: %v", err)
	}
}

func TestMeterGroupsNeedTwoPersons(t *testing.T) {
	for _, name := range []string{"PutMeterGroup", "VoidMeterGroup"} {
		if _, found := reflect.TypeOf(&Registry{}).MethodByName(name); found {
			t.Fatalf("%s lets one person sum or split meters", name)
		}
	}
	h := newHarness(t, nil)
	port := &usesPort{answer: UseFree}
	h.r.Wire(Ports{Collections: collections{}, Uses: port})
	h.asset(machine("vm-1"))
	h.put(summed("a", "vm-1", "J", RolePrimary))
	h.put(summed("b", "vm-1", "J", RolePrimary))
	h.samples("a", 1, "10", "10")
	h.samples("b", 1, "20", "20")
	group := MeterGroup{ID: "g", Asset: "vm-1", Group: GroupEnergy, Members: []string{"b", "a"}, Additive: true}
	p := Proposal{ID: "p1", Kind: ProposeMeterGroup, Group: &group}
	for name, c := range map[string]struct {
		stated Proposal
		want   error
	}{
		"one member": {alter(p, func(q *Proposal) {
			q.Group = &MeterGroup{ID: "g", Asset: "vm-1", Group: GroupEnergy, Members: []string{"a"}}
		}), ErrInvalid},
		"a stated origin": {alter(p, func(q *Proposal) {
			q.Group = &MeterGroup{ID: "g", Asset: "vm-1", Group: GroupEnergy, Members: []string{"a", "b"}, Origins: delivery()}
		}), ErrInvalid},
		"an unknown member": {alter(p, func(q *Proposal) {
			q.Group = &MeterGroup{ID: "g", Asset: "vm-1", Group: GroupEnergy, Members: []string{"a", "z"}}
		}), ErrNotFound},
		"another quantity": {alter(p, func(q *Proposal) {
			q.Group = &MeterGroup{ID: "g", Asset: "vm-1", Group: GroupCPUUsed, Members: []string{"a", "b"}}
		}), ErrRejected},
		"a void with no target":      {Proposal{ID: "p1", Kind: VoidGroupProposal, Reason: ByOperator}, ErrInvalid},
		"a void of an unknown group": {Proposal{ID: "p1", Kind: VoidGroupProposal, Target: "zz", Reason: ByOperator}, ErrNotFound},
	} {
		_, err := h.r.Propose("ws1", "vc-1", c.stated, "alice")
		wantErr(t, err, c.want, name)
	}
	before := h.r.dump()
	view, err := h.r.Propose("ws1", "vc-1", p, "alice")
	if err != nil || fmt.Sprint(view.Proposal.Group.Members) != "[a b]" {
		t.Fatalf("%+v %v", view, err)
	}
	if fmt.Sprint(port.asked) != "[ws1/vc-1/vm-1 "+stamp(machine("vm-1").Created)+" ]" {
		t.Fatalf("a group is checked over the asset's life: %v", port.asked)
	}
	h.unchanged(before, "a proposed group")
	if got := joulesOf(h.usage("vm-1", five(0), five(2))); got != "incomplete[counters_overlap] J=- Wh=- a:primary=20 b:primary=40" {
		t.Fatalf("a proposed group sums nothing: %s", got)
	}
	_, err = h.r.ApproveProposal("ws1", "vc-1", "p1", "alice", everyone)
	wantErr(t, err, ErrRejected, "the proposer approves the group")
	h.put(summed("c", "vm-1", "J", RolePrimary))
	if _, err := h.r.VoidCounter("ws1", "vc-1", "b", WithdrawnAtSource); err != nil {
		t.Fatal(err)
	}
	_, err = h.r.ApproveProposal("ws1", "vc-1", "p1", "bob", everyone)
	wantErr(t, err, ErrRejected, "a member voided after the proposal")
	if pending, _ := h.r.ProposalOf("ws1", "vc-1", "p1"); pending.State != ProposalPending {
		t.Fatalf("%+v", pending)
	}
	if _, err := h.r.WithdrawProposal("ws1", "vc-1", "p1", "alice"); err != nil {
		t.Fatal(err)
	}
	g := newHarness(t, nil)
	g.r.Wire(Ports{Collections: collections{}, Uses: &usesPort{answer: UseFree}})
	g.asset(machine("vm-1"))
	g.put(summed("a", "vm-1", "J", RolePrimary))
	g.put(summed("b", "vm-1", "J", RolePrimary))
	g.samples("a", 1, "10", "10")
	g.samples("b", 1, "20", "20")
	g.approved(p)
	if got := joulesOf(g.usage("vm-1", five(0), five(2))); got != "complete[] J=60 Wh=- a:primary=20 b:primary=40" {
		t.Fatalf("an approved additive group sums its members: %s", got)
	}
	views, err := g.r.MeterGroups("ws1", "vc-1", "vm-1")
	if err != nil || fmt.Sprint(views) != "[{{g vm-1 energy [a b] true [{  0 p1}]} live}]" {
		t.Fatalf("%v %v", views, err)
	}
	_, err = g.r.Propose("ws1", "vc-1", alter(p, func(q *Proposal) { q.ID = "p2" }), "alice")
	wantErr(t, err, ErrConflict, "a group that already exists")
	_, err = g.r.Propose("ws1", "vc-1", Proposal{ID: "p3", Kind: VoidGroupProposal, Target: "g", Reason: WithdrawnAtSource}, "bob")
	wantErr(t, err, ErrInvalid, "a group is not withdrawn at the source")
	if _, err := g.r.Propose("ws1", "vc-1", Proposal{ID: "p3", Kind: VoidGroupProposal, Target: "g", Reason: WrongReport}, "bob"); err != nil {
		t.Fatal(err)
	}
	_, err = g.r.ApproveProposal("ws1", "vc-1", "p3", "bob", everyone)
	wantErr(t, err, ErrRejected, "the proposer approves the void")
	if got := joulesOf(g.usage("vm-1", five(0), five(2))); got != "complete[] J=60 Wh=- a:primary=20 b:primary=40" {
		t.Fatalf("a proposed void splits nothing: %s", got)
	}
	closed, err := g.r.CloseProposal("ws1", "vc-1", "p3", "system", func(actor string) bool { return actor != "bob" })
	if err != nil || closed.State != ProposalClosed {
		t.Fatalf("%+v %v", closed, err)
	}
	if _, err := g.r.Propose("ws1", "vc-1", Proposal{ID: "p4", Kind: VoidGroupProposal, Target: "g", Reason: WrongReport}, "bob"); err != nil {
		t.Fatal(err)
	}
	if view, err := g.r.ApproveProposal("ws1", "vc-1", "p4", "alice", everyone); err != nil || view.State != ProposalApproved {
		t.Fatalf("%+v %v", view, err)
	}
	if got := joulesOf(g.usage("vm-1", five(0), five(2))); got != "incomplete[counters_overlap] J=- Wh=- a:primary=20 b:primary=40" {
		t.Fatalf("a voided group sums nothing: %s", got)
	}
	_, err = g.r.Propose("ws1", "vc-1", Proposal{ID: "p5", Kind: VoidGroupProposal, Target: "g", Reason: WrongReport}, "bob")
	wantErr(t, err, ErrRejected, "a void of a voided group")
}

func TestConcurrentApprovalsApplyAProposalOnce(t *testing.T) {
	for round := 0; round < 20; round++ {
		h := newHarness(t, nil)
		h.r.Wire(Ports{Collections: collections{}, Uses: &usesPort{answer: UseFree}})
		h.asset(machine("vm-1"))
		p := Proposal{ID: "p1", Kind: ProposeSpan, Span: &Span{}}
		*p.Span = operatorSpan("op", "vm-1", 0, 2)
		if _, err := h.r.Propose("ws1", "vc-1", p, "alice"); err != nil {
			t.Fatal(err)
		}
		results := make([]error, 6)
		var group sync.WaitGroup
		begin := make(chan struct{})
		for index := range results {
			group.Add(1)
			go func() {
				defer group.Done()
				<-begin
				if index == 5 {
					_, results[index] = h.r.WithdrawProposal("ws1", "vc-1", "p1", "alice")
					return
				}
				_, results[index] = h.r.ApproveProposal("ws1", "vc-1", "p1", fmt.Sprintf("approver-%d", index), everyone)
			}()
		}
		close(begin)
		group.Wait()
		decided := 0
		for _, err := range results {
			switch {
			case err == nil:
				decided++
			case err != ErrConflict:
				t.Fatal(err)
			}
		}
		view, _ := h.r.ProposalOf("ws1", "vc-1", "p1")
		page, _ := h.r.Spans("ws1", "vc-1", "vm-1", time.Time{}, 4)
		if decided != 1 || (view.State == ProposalApproved) != (len(page.Items) == 1) || view.State == ProposalPending {
			t.Fatalf("round %d: %v %s %d spans", round, results, view.State, len(page.Items))
		}
	}
}
