package vmhistory

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

func deliveredBy(collection string) Window {
	return Window{ID: "w-1", Collection: collection, Artifact: "art-" + collection, Facts: []Fact{hostFact("host-a", 1), {Record: 2, Counter: bareCounter(energyInterval("e1", "host-a"))},
		{Series: &Series{Counter: "e1", Samples: samples(1, 12, 10)}}}}
}

func TestACounterFirstStatedByAnUncountedCollectionCountsOnceARedeliveryCompletes(t *testing.T) {
	for _, first := range []Standing{Unavailable, NotCountable, Superseded} {
		h := newHarness(t, roomy)
		port := collections{"c1": first, "c2": Running}
		h.wire(port)
		if changed, err := h.r.ApplyWindow("ws1", "vc-1", deliveredBy("c1")); err != nil || changed != 14 {
			t.Fatalf("%s: the first delivery %d %v", first, changed, err)
		}
		energy := func() []string {
			out := h.usage("host-a", at(1), at(1).Add(55*time.Minute))
			return out.Energy.Reasons
		}
		if got := energy(); !slices.Contains(got, string(first)) {
			t.Fatalf("%s: before the redelivery %v", first, got)
		}
		if changed, err := h.r.ApplyWindow("ws1", "vc-1", deliveredBy("c2")); err != nil || changed != 14 {
			t.Fatalf("%s: the redelivery adds its origin to every fact: %d %v", first, changed, err)
		}
		if got := energy(); !slices.Contains(got, string(Running)) || slices.Contains(got, string(first)) {
			t.Fatalf("%s: while the redelivery runs %v", first, got)
		}
		port["c2"] = Effective
		for _, standing := range append([]Standing{Effective}, standingOrder...) {
			if got := energy(); slices.Contains(got, string(standing)) {
				t.Fatalf("%s: after the redelivery completes %v", first, got)
			}
		}
		counters, err := h.r.Counters("ws1", "vc-1", "host-a", "", 4)
		if err != nil || len(counters.Items) != 1 || fmt.Sprint(counters.Items[0].Counter.Origins) != "[{c1 art-c1 2 } {c2 art-c2 2 }]" {
			t.Fatalf("%s: the counter origins %+v %v", first, counters, err)
		}
		port["c3"] = Running
		if changed, err := h.r.ApplyWindow("ws1", "vc-1", deliveredBy("c3")); err != nil || changed != 0 {
			t.Fatalf("%s: a later delivery beside the effective one: %d %v", first, changed, err)
		}
	}
}

func TestAFactRedeliveredByAnUncountedEffectiveCollectionIsNotSuperseded(t *testing.T) {
	h := newHarness(t, roomy)
	port := collections{"c1": Unavailable, "c2": Running}
	h.wire(port)
	for _, collection := range []string{"c1", "c2"} {
		if _, err := h.r.ApplyWindow("ws1", "vc-1", deliveredBy(collection)); err != nil {
			t.Fatal(err)
		}
	}
	port["c1"], port["c2"] = Superseded, NotCountable
	got := h.usage("host-a", at(1), at(1).Add(55*time.Minute)).Energy.Reasons
	if !slices.Contains(got, string(NotCountable)) || slices.Contains(got, string(Superseded)) {
		t.Fatalf("a redelivered fact %v", got)
	}
	only := newHarness(t, roomy)
	only.wire(collections{"c1": Superseded})
	if _, err := only.r.ApplyWindow("ws1", "vc-1", deliveredBy("c1")); err != nil {
		t.Fatal(err)
	}
	if got := only.usage("host-a", at(1), at(1).Add(55*time.Minute)).Energy.Reasons; !slices.Contains(got, string(Superseded)) {
		t.Fatalf("a fact the effective collection did not redeliver %v", got)
	}
}
