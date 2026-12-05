package costpool

import (
	"errors"
	"fmt"
	"maps"
	"math/big"
	"math/rand"
	"slices"
	"testing"
)

func TestRandomCoversNeverCoverAHostTwice(t *testing.T) {
	opened, refused, covered, shared := 0, 0, 0, 0
	hosts := []string{"h1", "h2", "h3", "h4"}
	sources := []string{"vc-1", "vc-2"}
	for seed := int64(0); seed < 300; seed++ {
		rnd := rand.New(rand.NewSource(seed))
		h := newHarness(t, func(l *Limits) { l.Pools, l.Versions = 3, 12 })
		h.r.UseInventory(stated{"ws1/vc-1": hosts, "ws1/vc-2": hosts})
		pick := func(list []string) string { return list[rnd.Intn(len(list))] }
		for step := 0; step < 14; step++ {
			pool := pick([]string{"dc-1", "dc-2", "dc-3"})
			number := 1 + rnd.Intn(12)
			span := spans()[rnd.Intn(5)]
			var covers []Cover
			for count := rnd.Intn(3); count > 0; count-- {
				cover := Cover{Kind: VCenterSource, Source: pick(sources)}
				if rnd.Intn(2) == 0 {
					cover.Kind, cover.ID = HostCover, pick(hosts)
					for _, other := range hosts {
						if other != cover.ID && rnd.Intn(8) > 0 {
							cover.Excluding = append(cover.Excluding, other)
						}
					}
				} else if rnd.Intn(2) == 0 {
					cover.Excluding = []string{pick(hosts)}
				}
				covers = append(covers, cover)
			}
			spec := Spec{WorkspaceID: "ws1", Pool: pool, Version: number, Currency: "KRW", PeriodStart: span.from, PeriodEnd: span.to, Owner: "owner", Quantum: "1", Covers: covers}
			before := h.r.dump()
			_, err := h.r.Open(spec, "operator-1")
			incomplete := false
			for _, cover := range covers {
				if cover.Kind == HostCover && len(cover.Excluding) < len(hosts)-1 {
					incomplete = true
				}
			}
			if incomplete && errors.Is(err, ErrCoverIncomplete) {
				refused++
			}
			if err == nil {
				opened++
			}
			if incomplete && err == nil {
				t.Fatalf("seed %d: an incomplete exclusion list was accepted: %+v", seed, covers)
			}
			if err != nil && h.r.dump() != before {
				t.Fatalf("seed %d: a refusal changed the registry", seed)
			}
			if err == nil && rnd.Intn(3) > 0 {
				if _, err := h.r.PutComponent("ws1", pool, number, Component{ID: "p", Kind: PowerCost, Amount: "1", Evidence: "doc", Power: &Power{Grade: Estimated, Source: "m", PUE: "1.2", From: span.from, To: span.to}}, "operator-1"); err != nil {
					t.Fatalf("seed %d: %v", seed, err)
				}
			}
			if rnd.Intn(6) == 0 {
				h.r.Withdraw("ws1", pick([]string{"dc-1", "dc-2", "dc-3"}), 1+rnd.Intn(12), ByOperator, "operator-1")
			}
			if err := h.r.audit(); err != nil {
				t.Fatalf("seed %d: %v", seed, err)
			}
		}
		for _, source := range sources {
			for _, name := range append(slices.Clone(hosts), "h9") {
				for at := spans()[0].from; at.Before(spans()[4].to); at = at.Add(day) {
					owners := map[string]bool{}
					for pool, home := range h.r.workspaces["ws1"] {
						for _, held := range home.versions {
							if held.state == Withdrawn || held.spec.PeriodStart.After(at) || !at.Before(held.spec.PeriodEnd) {
								continue
							}
							for _, cover := range held.spec.Covers {
								if cover.reaches(source, name) {
									owners[pool] = owners[pool] || held.powered()
								}
							}
						}
					}
					if len(owners) > 1 && slices.Contains(hosts, name) {
						t.Fatalf("seed %d: %s/%s at %v is covered by %v", seed, source, name, at, owners)
					}
					got, err := h.r.Covered("ws1", source, name, at, at.Add(day))
					if err != nil || got != Covered && got != NotCovered {
						t.Fatalf("seed %d: %s %v", seed, got, err)
					}
					again, _ := h.r.Covered("ws1", source, name, at, at.Add(day))
					if again != got {
						t.Fatalf("seed %d: one host answered both covered and none", seed)
					}
					if len(owners) > 1 {
						shared++
					}
					if got == Covered {
						covered++
					}
					powered := slices.ContainsFunc(slices.Collect(maps.Values(owners)), func(on bool) bool { return on })
					if (got == Covered) != powered {
						t.Fatalf("seed %d: %s/%s at %v answered %s for %v", seed, source, name, at, got, owners)
					}
				}
			}
		}
	}
	if opened < 300 || refused < 100 || covered < 1000 || shared == 0 {
		t.Fatalf("opened %d refused %d covered %d shared %d", opened, refused, covered, shared)
	}
}

func TestRandomDirectComponentsConserveTheTotal(t *testing.T) {
	recorded := 0
	for seed := int64(0); seed < 400; seed++ {
		rnd := rand.New(rand.NewSource(seed))
		h := newHarness(t, nil)
		quantum := []string{"1", "0.1", "0.01"}[rnd.Intn(3)]
		spec := covered(header(1, 10, 0))
		spec.Quantum = quantum
		h.open(spec)
		scale := len(quantum) - 1
		if scale > 0 {
			scale--
		}
		amount := func() string {
			value := big.NewInt(int64(rnd.Intn(1_000_000)))
			text := value.String()
			if scale == 0 {
				return text
			}
			for len(text) <= scale {
				text = "0" + text
			}
			return text[:len(text)-scale] + "." + text[len(text)-scale:]
		}
		h.put(1, cost("fee", Facility, amount()))
		weights := []string{fmt.Sprint(1 + rnd.Intn(9)), fmt.Sprint(1 + rnd.Intn(9)), fmt.Sprint(rnd.Intn(9))}
		h.basis(1, shares(weights...))
		direct := map[string]*big.Rat{}
		for index := rnd.Intn(4); index > 0; index-- {
			target, value := []string{"t1", "t2"}[rnd.Intn(2)], amount()
			h.put(1, claimed(fmt.Sprint("d", index), value, target))
			add, _ := new(big.Rat).SetString(value)
			if direct[target] == nil {
				direct[target] = new(big.Rat)
			}
			direct[target].Add(direct[target], add)
		}
		if err := second(h.r.RecordApproval("ws1", "dc-1", 1, approved)); err != nil {
			if !errors.Is(err, ErrRejected) || weights[0]+weights[1]+weights[2] != "000" {
				t.Fatalf("seed %d: %v", seed, err)
			}
			continue
		}
		recorded++
		view := h.view(1)
		total, _ := new(big.Rat).SetString(view.Figures.Total)
		sum := new(big.Rat)
		page, err := h.r.Shares("ws1", "dc-1", 1, "", 4)
		if err != nil {
			t.Fatal(err)
		}
		for _, share := range page {
			value, _ := new(big.Rat).SetString(share.Amount)
			sum.Add(sum, value)
			if share.Direct != "" {
				stated, _ := new(big.Rat).SetString(share.Direct)
				if direct[share.Target] == nil || stated.Cmp(direct[share.Target]) != 0 || value.Cmp(stated) < 0 {
					t.Fatalf("seed %d: %+v", seed, share)
				}
			} else if direct[share.Target] != nil {
				t.Fatalf("seed %d: %s lost its direct amount", seed, share.Target)
			}
		}
		if sum.Cmp(total) != 0 || !slices.ContainsFunc(page, func(s Share) bool { return s.Target == "t1" }) {
			t.Fatalf("seed %d: shares %v of %v", seed, sum, total)
		}
		if err := h.r.audit(); err != nil {
			t.Fatal(err)
		}
	}
	if recorded < 300 {
		t.Fatalf("only %d recorded", recorded)
	}
}
