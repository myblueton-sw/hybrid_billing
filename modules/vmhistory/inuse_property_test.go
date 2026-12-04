package vmhistory

import (
	"errors"
	"fmt"
	"math/rand"
	"testing"
	"time"
)

type heldHosts map[string][][2]time.Time

func (u heldHosts) InUse(_, _, asset string, from, to time.Time) UseAnswer {
	for _, held := range u[asset] {
		if held[0].Before(to) && from.Before(held[1]) {
			return UseHeld
		}
	}
	return UseFree
}

func TestAVMFactIsInUseExactlyWhenAHostItWasPlacedOnHoldsAUseOverThoseSeconds(t *testing.T) {
	rng := rand.New(rand.NewSource(20261203))
	hosts := []string{"host-a", "host-b", "host-c"}
	refused, admitted := 0, 0
	for round := range 200 {
		h := newHarness(t, func(l *Limits) { l.Assets, l.Spans = 8, 12 })
		h.asset(machine("vm-1"))
		for _, id := range hosts {
			h.asset(alter(machine(id), func(a *Asset) { a.Kind = Host }))
		}
		type placed struct {
			host     string
			from, to int
		}
		var all []placed
		for hour, n := rng.Intn(4), 0; hour < 44; n++ {
			length := 1 + rng.Intn(8)
			p := placed{host: hosts[rng.Intn(len(hosts))], from: hour, to: hour + length}
			id := fmt.Sprintf("p-%d", n)
			if _, err := h.r.PutPlacement("ws1", "vc-1", Placement{ID: id, VM: "vm-1", Host: p.host, From: at(p.from), To: at(p.to), Basis: BasisEvent, Origins: delivery()}); err != nil {
				t.Fatalf("round %d placement %d: %v", round, n, err)
			}
			if rng.Intn(4) == 0 {
				if _, err := h.r.VoidPlacement("ws1", "vc-1", id, WrongReport); err != nil {
					t.Fatal(err)
				}
			}
			all = append(all, p)
			hour = p.to + rng.Intn(3)
		}
		first := rng.Intn(40)
		last := first + 1 + rng.Intn(48-first)
		h.span(sized("s-1", "vm-1", first, last, "2", "1 GiB", "1 GiB", "org-a"))
		uses := heldHosts{}
		for _, id := range hosts {
			for range rng.Intn(3) {
				from := rng.Intn(48)
				uses[id] = append(uses[id], [2]time.Time{at(from), at(from + 1 + rng.Intn(6))})
			}
		}
		h.r.Wire(Ports{Collections: collections{}, Uses: uses})
		want := false
		for _, p := range all {
			from, to := max(p.from, first), min(p.to, last)
			if from < to && uses.InUse("ws1", "vc-1", p.host, at(from), at(to)) == UseHeld {
				want = true
			}
		}
		_, err := h.r.Propose("ws1", "vc-1", Proposal{ID: "void", Kind: VoidSpanProposal, Target: "s-1", Reason: WrongReport}, "alice")
		switch {
		case want && !errors.Is(err, ErrInUse):
			t.Fatalf("round %d: a span fed a host second in use but was admitted: %v (%v %d-%d %v)", round, err, all, first, last, uses)
		case !want && err != nil:
			t.Fatalf("round %d: a span no use holds was refused: %v (%v %d-%d %v)", round, err, all, first, last, uses)
		case want:
			refused++
		default:
			admitted++
		}
	}
	if refused < 20 || admitted < 20 {
		t.Fatalf("the cases do not cover both answers: %d refused, %d admitted", refused, admitted)
	}
}

func TestVoidingAMappingIsInUseThroughTheSpansOfItsKey(t *testing.T) {
	h := newHarness(t, nil)
	h.asset(machine("vm-1"))
	h.asset(machine("vm-2"))
	h.asset(alter(machine("host-a"), func(a *Asset) { a.Kind = Host }))
	h.span(sized("s-1", "vm-1", 0, 10, "2", "1 GiB", "1 GiB", "key-a"))
	h.span(sized("s-2", "vm-2", 0, 10, "2", "1 GiB", "1 GiB", "key-b"))
	for id, vm := range map[string]string{"p-1": "vm-1", "p-2": "vm-2"} {
		if _, err := h.r.PutPlacement("ws1", "vc-1", Placement{ID: id, VM: vm, Host: "host-a", From: at(0), To: at(10), Basis: BasisEvent, Origins: delivery()}); err != nil {
			t.Fatal(err)
		}
	}
	h.r.Wire(Ports{Collections: collections{}, Uses: &usesPort{answer: UseFree}, Organisations: &orgPort{known: map[string][]string{"ws1": {"org-1"}}}})
	h.approved(Proposal{ID: "m", Kind: ProposeOrgMap, Map: &OrgMap{ID: "map-a", Key: "key-a", Organization: "org-1", From: at(4)}})
	h.r.Wire(Ports{Collections: collections{}, Uses: heldHosts{"host-a": {{at(2), at(3)}}}})
	if _, err := h.r.Propose("ws1", "vc-1", Proposal{ID: "v", Kind: VoidOrgMapProposal, Target: "map-a", Reason: WrongReport}, "alice"); err != nil {
		t.Fatalf("a use before the mapping starts: %v", err)
	}
	h.r.Wire(Ports{Collections: collections{}, Uses: heldHosts{"host-a": {{at(5), at(6)}}}})
	_, err := h.r.ApproveProposal("ws1", "vc-1", "v", "bob", everyone)
	wantErr(t, err, ErrInUse, "a use of a host the mapped key's VM ran on")
	port := &usesPort{answer: UseFree}
	h.r.Wire(Ports{Collections: collections{}, Uses: port})
	if _, err := h.r.ApproveProposal("ws1", "vc-1", "v", "bob", everyone); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(port.asked) != "[ws1/vc-1/vm-1 "+stamp(at(4))+" "+stamp(at(10))+" ws1/vc-1/host-a "+stamp(at(4))+" "+stamp(at(10))+"]" {
		t.Fatalf("only the mapped key's VM and its host from the mapping's start: %v", port.asked)
	}
}
