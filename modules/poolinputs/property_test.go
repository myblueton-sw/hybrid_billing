package poolinputs

import (
	"fmt"
	"math/big"
	"math/rand"
	"reflect"
	"testing"
)

var (
	accounts = []string{"acct-a", "acct-b", "acct-c", "acct-j", "acct-n"}
	pools    = []string{"pool-a", "pool-b", "pool-c"}
	costs    = []string{"0", "1", "2.5", "0.0001", "10.10", "3.333", "7", "1000"}
)

func poolOf(account string, dayOfMonth int) string {
	switch account {
	case "acct-a":
		return "pool-a"
	case "acct-b":
		return "pool-b"
	case "acct-c":
		return "pool-c"
	case "acct-j":
		if dayOfMonth >= 15 {
			return "pool-a"
		}
		return "pool-c"
	}
	return ""
}

func propertyWorld(t testing.TB) *world {
	w := newWorld(t)
	w.members = map[string][]spell{
		"acct-a": {{date(1, 1), date(12, 1), "pool-a"}},
		"acct-b": {{date(1, 1), date(12, 1), "pool-b"}},
		"acct-c": {{date(1, 1), date(12, 1), "pool-c"}},
		"acct-j": {{date(1, 1), date(6, 15), "pool-c"}, {date(6, 15), date(12, 1), "pool-a"}},
	}
	return w
}

type drawn struct {
	line    Line
	account string
	day     int
	cost    string
	fields  cells
	held    bool
}

func draw(rnd *rand.Rand, index int, holds bool) drawn {
	account := accounts[rnd.Intn(len(accounts))]
	dayOfMonth := 5 + rnd.Intn(20)
	fields := cells{"start": fmt.Sprintf("2026-06-%02dT%02d:00:00Z", dayOfMonth, rnd.Intn(12)), "end": fmt.Sprintf("2026-06-%02dT%02d:00:00Z", dayOfMonth, 12+rnd.Intn(12))}
	for field, values := range map[string][]string{"service": {"db", "cache", "web", "<null>"}, "team": {"blue", "red", "<absent>"}, "category": {"network", "compute", "storage"}, "pricing": {"reserved", "spot"}} {
		fields[field] = values[rnd.Intn(len(values))]
	}
	cost := costs[rnd.Intn(len(costs))]
	held := false
	if holds && rnd.Intn(12) == 0 {
		held = true
		switch rnd.Intn(3) {
		case 0:
			cost = "-" + costs[1+rnd.Intn(len(costs)-1)]
		case 1:
			cost = "<null>"
		default:
			fields["end"] = "2026-06-20T00:00:01Z"
			fields["start"] = "2026-06-10T00:00:00Z"
			if account == "acct-j" {
				break
			}
			held = false
		}
	}
	return drawn{line: line(fmt.Sprintf("line-%04d", index), account, cost, fields), account: account, day: dayOfMonth, cost: cost, fields: fields, held: held}
}

func model(in Inputs, lines []drawn) (map[Kind]*big.Rat, *big.Rat, int, bool) {
	steps := map[Kind]*big.Rat{}
	total := new(big.Rat)
	count := 0
	held := false
	for _, one := range lines {
		pool := poolOf(one.account, one.day)
		if one.held && one.account == "acct-j" && one.cost[0] != '-' && one.cost != "<null>" {
			held = held || in.Pool == "pool-a" || in.Pool == "pool-c"
			continue
		}
		if pool != in.Pool {
			continue
		}
		if one.held {
			held = true
			continue
		}
		amount, _ := new(big.Rat).SetString(one.cost)
		kind := Common
		switch {
		case in.Direct[one.fields["service"]] != "":
			kind = Direct
		case in.Tag[one.fields["team"]] != "":
			kind = Tag
		case one.fields["category"] == in.Ratio.Value:
			kind = Ratio
		case one.fields["category"] == in.Usage.Value:
			kind = Usage
		case one.fields["pricing"] == in.Reservation.Value:
			kind = Reservation
		}
		if steps[kind] == nil {
			steps[kind] = new(big.Rat)
		}
		steps[kind].Add(steps[kind], amount)
		total.Add(total, amount)
		count++
	}
	return steps, total, count, held
}

func TestClassifyAgainstAnExactModelInAnyOrder(t *testing.T) {
	profile := profileOf(t)
	reached := map[string]int{}
	for seed := int64(1); seed <= 300; seed++ {
		rnd := rand.New(rand.NewSource(seed))
		holds := seed%3 == 0
		var lines []drawn
		for index := 0; index < 5+rnd.Intn(60); index++ {
			lines = append(lines, draw(rnd, index, holds))
		}
		w := propertyWorld(t)
		for _, one := range lines {
			w.lines = append(w.lines, one.line)
		}
		sum := new(big.Rat)
		for _, pool := range pools {
			in := inputs()
			in.Pool, in.Quantum = pool, "0.0001"
			batch, err := Load("ws1", in, w, w, limits)
			if err != nil {
				t.Fatal(err)
			}
			result, err := Classify(profile, in, batch, limits)
			if err != nil {
				t.Fatalf("seed %d %s: %v", seed, pool, err)
			}
			for round := 0; round < 3; round++ {
				shuffled := Batch{Lines: append([]Line(nil), batch.Lines...), Members: batch.Members}
				rnd.Shuffle(len(shuffled.Lines), func(i, j int) { shuffled.Lines[i], shuffled.Lines[j] = shuffled.Lines[j], shuffled.Lines[i] })
				again, err := Classify(profile, in, shuffled, limits)
				if err != nil || !reflect.DeepEqual(again, result) {
					t.Fatalf("seed %d %s: the order of lines changes the result", seed, pool)
				}
			}
			steps, total, count, held := model(in, lines)
			if result.Held != held {
				t.Fatalf("seed %d %s: held %v, the model %v: %+v", seed, pool, result.Held, held, result.Findings)
			}
			if held {
				reached["held"]++
				continue
			}
			got := new(big.Rat)
			claimedLines := 0
			for index, step := range result.Steps {
				amount, _ := new(big.Rat).SetString(step.Amount)
				if steps[step.Kind] == nil || amount.Cmp(steps[step.Kind]) != 0 || amount.Sign() == 0 || index > 0 && rank(result.Steps[index-1].Kind) >= rank(step.Kind) {
					t.Fatalf("seed %d %s: step %+v, the model %v", seed, pool, step, steps[step.Kind])
				}
				got.Add(got, amount)
				claimedLines += step.Lines
				reached["step/"+string(step.Kind)]++
			}
			for kind, amount := range steps {
				if amount.Sign() == 0 {
					continue
				}
				found := false
				for _, step := range result.Steps {
					found = found || step.Kind == kind
				}
				if !found {
					t.Fatalf("seed %d %s: the step %s is missing", seed, pool, kind)
				}
			}
			amount, _ := new(big.Rat).SetString(result.Amount)
			if got.Cmp(total) != 0 || amount.Cmp(total) != 0 || claimedLines > count {
				t.Fatalf("seed %d %s: steps %v, amount %v, the model %v", seed, pool, got, amount, total)
			}
			for _, weights := range []struct {
				kind Kind
				by   []TargetAmount
			}{{Direct, result.Direct}, {Tag, result.Tag}} {
				sumWeights := new(big.Rat)
				for _, one := range weights.by {
					value, _ := new(big.Rat).SetString(one.Amount)
					sumWeights.Add(sumWeights, value)
				}
				expected := steps[weights.kind]
				if expected == nil || expected.Sign() == 0 {
					expected = new(big.Rat)
					if weights.by != nil {
						t.Fatalf("seed %d %s: weights for an omitted %s step", seed, pool, weights.kind)
					}
				}
				if sumWeights.Cmp(expected) != 0 {
					t.Fatalf("seed %d %s: %s weights %v, step %v", seed, pool, weights.kind, sumWeights, expected)
				}
			}
			sum.Add(sum, amount)
			reached["classified"]++
		}
		if !holds {
			members := new(big.Rat)
			for _, one := range lines {
				if poolOf(one.account, one.day) != "" {
					value, _ := new(big.Rat).SetString(one.cost)
					members.Add(members, value)
				}
			}
			if sum.Cmp(members) != 0 {
				t.Fatalf("seed %d: the pools sum to %v, the members' lines to %v", seed, sum, members)
			}
			reached["p7"]++
		}
	}
	for key, floor := range map[string]int{"held": 60, "classified": 600, "p7": 190, "step/direct": 450, "step/tag": 250, "step/ratio": 180, "step/usage": 180, "step/reservation": 100, "step/common": 100} {
		if reached[key] < floor {
			t.Errorf("%s reached %d times, want at least %d", key, reached[key], floor)
		}
	}
	t.Log(reached)
}

func rank(kind Kind) int {
	for index, one := range order {
		if one == kind {
			return index
		}
	}
	return -1
}
