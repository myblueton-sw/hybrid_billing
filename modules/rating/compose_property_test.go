package rating

import (
	"math/rand"
	"reflect"
	"sort"
	"testing"
)

func preferred(contract, template Policy, line Line) string {
	for _, level := range []Level{SKU, Service, Contract, Group, Default} {
		key := map[Level]string{SKU: line.SKU, Service: line.Service, Group: line.Group}[level]
		if level != Contract && level != Default && key == "" {
			continue
		}
		for _, from := range []Policy{contract, template} {
			for _, rule := range from.Rules {
				if rule.Level == level && rule.Key == key {
					return rule.ID
				}
			}
		}
	}
	return ""
}

func shuffled(rnd *rand.Rand, p Policy) Policy {
	p.Rules = append([]Rule(nil), p.Rules...)
	rnd.Shuffle(len(p.Rules), func(a, b int) { p.Rules[a], p.Rules[b] = p.Rules[b], p.Rules[a] })
	return p
}

func TestComposeAgainstAPrecedenceModel(t *testing.T) {
	profile := profileOf(t, 12, 4, 14)
	reached := map[string]int{}
	for seed := int64(1); seed <= 3000; seed++ {
		rnd := rand.New(rand.NewSource(seed))
		made := generate(rnd)
		contract := made.policy
		template := contract
		template.ID, template.Version, template.Eligible, template.Rules = "tpl", "v9", nil, nil
		source := generate(rnd).policy
		for source.Quantum != contract.Quantum {
			source = generate(rnd).policy
		}
		for _, rule := range source.Rules {
			if rule.Level != Group && rule.Level != Default {
				continue
			}
			rule.ID = "t-" + rule.ID
			if rule.Level == Group && rnd.Intn(2) == 0 {
				rule.Key = "g2"
			}
			template.Rules = append(template.Rules, rule)
		}
		lines := append([]Line(nil), made.lines...)
		for index := range lines {
			if rnd.Intn(3) == 0 {
				lines[index].Group = "g2"
			}
		}
		composed, err := Compose(contract, template)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if again, err := Compose(shuffled(rnd, contract), shuffled(rnd, template)); err != nil || !reflect.DeepEqual(again, composed) {
			t.Fatalf("seed %d: the order of input rules changed the composition", seed)
		}
		if !sort.SliceIsSorted(composed.Rules, func(a, b int) bool { return composed.Rules[a].ID < composed.Rules[b].ID }) {
			t.Fatalf("seed %d: composed rules out of order", seed)
		}
		compiled, err := Compile(profile, testLimits(), composed)
		if err != nil {
			t.Fatalf("seed %d: %v %+v", seed, err, composed)
		}
		for _, line := range lines {
			found, _ := compiled.match(line, Period{})
			want := preferred(contract, template, line)
			if (found == nil) != (want == "") || (found != nil && found.spec.ID != want) {
				t.Fatalf("seed %d: line %+v went to %v, the model %q", seed, line, found, want)
			}
			if found != nil {
				reached[string(found.spec.Level)+"/"+found.spec.Source]++
			}
		}
		labelled, err := compiled.Rate(lines)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		plain := composed
		plain.Rules = append([]Rule(nil), composed.Rules...)
		for index := range plain.Rules {
			plain.Rules[index].Source = ""
		}
		bare := rate(t, plain, lines...)
		for index := range labelled.Traces {
			first := labelled.Traces[index].Steps[0]
			if first.Name != StepSource || first.Outcome == "" {
				t.Fatalf("seed %d: a trace without its source %+v", seed, labelled.Traces[index])
			}
			labelled.Traces[index].Steps = labelled.Traces[index].Steps[1:]
		}
		if !reflect.DeepEqual(labelled, bare) {
			t.Fatalf("seed %d: labels changed the result", seed)
		}
		want := rateModel(composed, lines)
		if ratOf(bare.Total).Cmp(want.total) != 0 {
			t.Fatalf("seed %d: total %s, the model %s", seed, bare.Total, want.total.RatString())
		}
	}
	for _, need := range []string{"sku/contract", "service/contract", "contract/contract", "group/contract", "group/template", "default/contract", "default/template"} {
		if reached[need] < 50 {
			t.Fatalf("the generator reached %s %d times: %v", need, reached[need], reached)
		}
	}
}
