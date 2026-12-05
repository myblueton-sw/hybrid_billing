package poolinputs

import (
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"
	"time"
)

func randomTargets(rnd *rand.Rand) []Target {
	count := 1 + rnd.Intn(8)
	targets := make([]Target, count)
	for index := range targets {
		from := date(5, 20).Add(time.Duration(rnd.Intn(60)) * day)
		targets[index] = Target{ID: fmt.Sprintf("org-%d", index), From: from, Until: from.Add(time.Duration(1+rnd.Intn(50)) * day)}
	}
	return targets
}

func usageOnly(t testing.TB) Result {
	t.Helper()
	in := inputs()
	in.Direct, in.Tag, in.Fields.Direct, in.Fields.Tag = nil, nil, "", ""
	result, err := classified(t, in, newWorld(t,
		line("l1", "acct-a", "6", cells{"category": "compute"}),
		line("l2", "acct-a", "4", cells{"category": "network"}),
		line("l3", "acct-a", "5", cells{"pricing": "reserved"}),
	))
	if err != nil || len(result.Steps) != 3 {
		t.Fatalf("%+v %v", result, err)
	}
	return result
}

func flatWeights(plan Plan) string {
	var out []string
	for _, chunk := range plan.Chunks {
		for _, one := range chunk.Weights {
			out = append(out, string(chunk.Step)+":"+one.Target+"="+one.Weight)
		}
	}
	return strings.Join(out, " ")
}

func TestJoinAndLeaveTouchOnlyTheirOwnInterval(t *testing.T) {
	in := inputs()
	in.Direct, in.Tag, in.Fields.Direct, in.Fields.Tag = nil, nil, "", ""
	result := usageOnly(t)
	profile := profileOf(t)
	reached := map[string]int{}
	for seed := int64(1); seed <= 300; seed++ {
		rnd := rand.New(rand.NewSource(seed))
		targets := randomTargets(rnd)
		june := Basis{From: date(6, 1), Until: date(7, 1), Source: "vm-source", Measure: CPUSeconds, Size: 1 + rnd.Intn(4), Targets: targets, Ratios: map[string]string{}, Reservations: map[string]string{}}
		for _, target := range targets {
			june.Ratios[target.ID] = fmt.Sprint(rnd.Intn(5))
			june.Reservations[target.ID] = fmt.Sprint(rnd.Intn(5))
		}
		statements := &ledger{t: t, workspace: "ws1"}
		plan, err := Weights(profile, "ws1", in, june, result, statements, limits)
		if err != nil || plan.Held {
			t.Fatalf("seed %d: %+v %v", seed, plan, err)
		}
		for _, call := range statements.calls {
			parts := strings.Split(call, "/")
			if parts[3] < "2026-06-01" || parts[4] > "2026-07-01" || parts[3] >= parts[4] {
				t.Fatalf("seed %d: a statement outside the period: %s", seed, call)
			}
		}
		inside := map[string]bool{}
		for _, target := range targets {
			from, until, active := active(target, june.From, june.Until)
			inside[target.ID] = active
			if active {
				reached["active"]++
				days := int(until.Sub(from) / day)
				if !strings.Contains(flatWeights(plan), "usage:"+target.ID+"="+fmt.Sprint(days*10)) {
					t.Fatalf("seed %d: %s usage is not its own interval of %d days: %s", seed, target.ID, days, flatWeights(plan))
				}
			} else {
				reached["outside"]++
			}
		}
		for _, chunk := range plan.Chunks {
			for _, one := range chunk.Weights {
				if !inside[one.Target] {
					t.Fatalf("seed %d: %s weighs outside its interval", seed, one.Target)
				}
			}
		}
		shuffled := june
		shuffled.Targets = append([]Target(nil), targets...)
		rnd.Shuffle(len(shuffled.Targets), func(i, j int) { shuffled.Targets[i], shuffled.Targets[j] = shuffled.Targets[j], shuffled.Targets[i] })
		again, err := Weights(profile, "ws1", in, shuffled, result, &ledger{t: t, workspace: "ws1"}, limits)
		if err != nil || !reflect.DeepEqual(again, plan) {
			t.Fatalf("seed %d: the target order changes the plan", seed)
		}
		recut := june
		recut.Size = 1 + rnd.Intn(9)
		cut, err := Weights(profile, "ws1", in, recut, result, &ledger{t: t, workspace: "ws1"}, limits)
		if err != nil || flatWeights(cut) != flatWeights(plan) || !reflect.DeepEqual(cut.Statements, plan.Statements) {
			t.Fatalf("seed %d: a re-cut changes the weights", seed)
		}
		moved := june
		moved.Targets = append([]Target(nil), targets...)
		pick := rnd.Intn(len(moved.Targets))
		one := moved.Targets[pick]
		switch {
		case !one.From.Before(date(7, 1)):
			one.From = date(7, 1).Add(time.Duration(rnd.Intn(20)) * day)
			one.Until = one.From.Add(time.Duration(1+rnd.Intn(20)) * day)
			reached["moved/join"]++
		case !one.Until.Before(date(7, 1).Add(day)):
			one.Until = date(7, 1).Add(time.Duration(1+rnd.Intn(30)) * day)
			reached["moved/leave"]++
		default:
			reached["moved/none"]++
		}
		moved.Targets[pick] = one
		other, err := Weights(profile, "ws1", in, moved, result, &ledger{t: t, workspace: "ws1"}, limits)
		if err != nil || !reflect.DeepEqual(other, plan) {
			t.Fatalf("seed %d: a change in July moves June: %s / %s", seed, flatWeights(other), flatWeights(plan))
		}
	}
	for key, floor := range map[string]int{"active": 600, "outside": 150, "moved/leave": 40, "moved/join": 40} {
		if reached[key] < floor {
			t.Errorf("%s reached %d times, want at least %d", key, reached[key], floor)
		}
	}
	t.Log(reached)
}
