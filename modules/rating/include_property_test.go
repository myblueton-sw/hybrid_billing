package rating

import (
	"fmt"
	"math/rand"
	"testing"
)

func TestInclusionsAgainstAModel(t *testing.T) {
	reached := map[string]int{}
	keys := []Inclusion{{SKU, "k1"}, {SKU, "k2"}, {SKU, "k3"}, {Service, "s1"}, {Service, "s2"}, {Service, "s3"}}
	for seed := int64(1); seed <= 3000; seed++ {
		rnd := rand.New(rand.NewSource(seed))
		whole := flatWith("a-whole", Contract, "", "500")
		group := flatWith("b-group", Group, "g1", "70")
		var rules []Rule
		owner := map[Inclusion]string{}
		withGroup := rnd.Intn(3) > 0
		for _, key := range keys {
			switch rnd.Intn(4) {
			case 1:
				rules = append(rules, marked("m-"+key.Key, key.Level, key.Key, "0.1"))
			case 2:
				whole.Includes = append(whole.Includes, key)
				owner[key] = whole.ID
			case 3:
				if !withGroup {
					continue
				}
				group.Includes = append(group.Includes, key)
				owner[key] = group.ID
			}
		}
		if len(whole.Includes) > 0 {
			rules = append(rules, whole)
		}
		if withGroup {
			rules = append(rules, group)
		}
		withDefault := rnd.Intn(2) == 0
		if withDefault {
			rules = append(rules, marked("z-default", Default, "", "0.5"))
		}
		if len(rules) == 0 {
			rules = append(rules, marked("z-default", Default, "", "0.5"))
			withDefault = true
		}
		rnd.Shuffle(len(rules), func(a, b int) { rules[a], rules[b] = rules[b], rules[a] })
		p := policy(rules...)
		defined := map[Inclusion]bool{}
		for _, rule := range rules {
			if rule.Type == Markup && rule.Level != Default {
				defined[Inclusion{rule.Level, rule.Key}] = true
			}
		}
		var lines []Line
		want := map[string]string{}
		for index, count := 0, rnd.Intn(12); index < count; index++ {
			line := Line{ID: fmt.Sprintf("l%02d", index), Class: CSPUsage, SKU: []string{"", "k1", "k2", "k3", "k9"}[rnd.Intn(5)], Service: []string{"", "s1", "s2", "s3"}[rnd.Intn(4)], Group: []string{"", "g1"}[rnd.Intn(2)], Cost: "10", Currency: "KRW"}
			lines = append(lines, line)
			sku, service := Inclusion{SKU, line.SKU}, Inclusion{Service, line.Service}
			switch {
			case line.SKU != "" && owner[sku] != "":
				want[line.ID] = owner[sku]
			case line.Service != "" && owner[service] != "":
				want[line.ID] = owner[service]
			case line.SKU != "" && defined[sku]:
				want[line.ID] = "m-" + line.SKU
			case line.Service != "" && defined[service]:
				want[line.ID] = "m-" + line.Service
			case line.Group == "g1" && withGroup:
				want[line.ID] = group.ID
			case withDefault:
				want[line.ID] = "z-default"
			}
		}
		out := rate(t, p, lines...)
		got := map[string]string{}
		flats := map[string]int{}
		for _, charge := range out.Charges {
			if charge.Line != "" {
				got[charge.Line] = charge.Rule
			} else if charge.Kind == FlatCharge {
				flats[charge.Rule]++
			}
		}
		for _, each := range out.Covered {
			if got[each.Line] != "" {
				t.Fatalf("seed %d: the covered line %s charged", seed, each.Line)
			}
			got[each.Line] = each.Rule
		}
		members := map[string]int{}
		for _, line := range lines {
			if got[line.ID] != want[line.ID] {
				t.Fatalf("seed %d: line %+v went to %q, the model %q", seed, line, got[line.ID], want[line.ID])
			}
			members[want[line.ID]]++
			if want[line.ID] == whole.ID || want[line.ID] == group.ID {
				reached["covered/"+want[line.ID]]++
			}
		}
		for _, id := range []string{whole.ID, group.ID} {
			if (flats[id] == 1) != (members[id] > 0) || flats[id] > 1 {
				t.Fatalf("seed %d: the flat fee %s charged %d times for %d lines", seed, id, flats[id], members[id])
			}
		}
		reached["lines"] += len(lines)
	}
	for _, need := range []string{"covered/a-whole", "covered/b-group"} {
		if reached[need] < 500 {
			t.Fatalf("reached %v", reached)
		}
	}
}
