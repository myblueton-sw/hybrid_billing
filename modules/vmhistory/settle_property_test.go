package vmhistory

import (
	"fmt"
	"math/big"
	"math/rand"
	"slices"
	"sort"
	"testing"
	"time"
)

func TestProRataPartsAreNonNegativeAndSumToTheDelta(t *testing.T) {
	for seed := int64(1); seed <= 2000; seed++ {
		rnd := rand.New(rand.NewSource(seed))
		amount := new(big.Int).Rand(rnd, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(1+rnd.Intn(18))), nil))
		length := int64(1 + rnd.Intn(86400))
		from := at(0).Add(time.Duration(rnd.Intn(100000)) * time.Second)
		to := from.Add(time.Duration(length) * time.Second)
		cuts := []time.Time{from, to}
		for count := rnd.Intn(6); count > 0; count-- {
			cuts = append(cuts, from.Add(time.Duration(rnd.Int63n(length+1))*time.Second))
		}
		sort.Slice(cuts, func(a, b int) bool { return cuts[a].Before(cuts[b]) })
		sum := new(big.Int)
		for index := 0; index+1 < len(cuts); index++ {
			part := share(amount, from, to, cuts[index], cuts[index+1])
			exactPart := new(big.Rat).SetFrac(new(big.Int).Mul(amount, big.NewInt(seconds(stretch{from: cuts[index], to: cuts[index+1]}))), big.NewInt(length))
			gap := new(big.Rat).Sub(new(big.Rat).SetInt(part), exactPart)
			if part.Sign() < 0 || part.Cmp(amount) > 0 || gap.Abs(gap).Cmp(big.NewRat(1, 1)) >= 0 {
				t.Fatalf("seed %d: part %s of %s over [%s,%s) in %d s", seed, part, amount, cuts[index], cuts[index+1], length)
			}
			sum.Add(sum, part)
		}
		if sum.Cmp(amount) != 0 {
			t.Fatalf("seed %d: parts sum to %s, the delta is %s", seed, sum, amount)
		}
	}
}

type settleHistory struct {
	readings []Reading
	losses   []stretch
	expired  *stretch
}

func settleCase(rnd *rand.Rand, resets bool) settleHistory {
	var out settleHistory
	moment := at(0).Add(time.Duration(rnd.Intn(600)) * time.Second)
	value, generation := big.NewInt(int64(rnd.Intn(1000))), 1
	for moment.Before(at(8)) {
		out.readings = append(out.readings, Reading{At: moment, Value: exact(value), Generation: generation, Revision: 1})
		step := 60 + rnd.Intn(3500)
		if rnd.Intn(12) == 0 {
			step = 3601 + rnd.Intn(1800)
		}
		moment = moment.Add(time.Duration(step) * time.Second)
		value.Add(value, big.NewInt(rnd.Int63n(50000000)))
		switch {
		case resets && rnd.Intn(10) == 0:
			generation++
			value = big.NewInt(rnd.Int63n(1000000))
		case resets && rnd.Intn(14) == 0 && value.Sign() > 0:
			value.Quo(value, big.NewInt(2))
		}
	}
	edges := []int64{}
	for count := rnd.Intn(7); count > 0; count-- {
		edges = append(edges, rnd.Int63n(8*3600))
	}
	sort.Slice(edges, func(a, b int) bool { return edges[a] < edges[b] })
	for index := 0; index+1 < len(edges); index += 2 {
		if edges[index] < edges[index+1] {
			out.losses = append(out.losses, stretch{from: tick(edges[index]), to: tick(edges[index+1])})
		}
	}
	if rnd.Intn(4) == 0 {
		hour := int64(rnd.Intn(8))
		out.expired = &stretch{from: tick(hour * 3600), to: tick((hour + 1) * 3600)}
	}
	return out
}

func settleLimits(l *Limits) { l.Readings, l.Batch, l.Spans = 400, 400, 40 }

func (c settleHistory) build(t *testing.T, rule string, losses, expired bool) *harness {
	h := newHarness(t, settleLimits)
	h.r.Wire(Ports{Collections: collections{}, Uses: &usesPort{answer: UseFree}})
	if rule != "" {
		h.rule(rule)
	}
	h.asset(machine("vm"))
	h.counter("wh", "vm", "Wh")
	h.read("wh", c.readings...)
	if losses {
		for index, held := range c.losses {
			h.approved(lossProposal(fmt.Sprint("p", index), fmt.Sprint("l", index), "vm", GroupEnergy, held.from, held.to))
		}
	}
	if expired && c.expired != nil {
		if _, err := h.r.PutCheckpoint("ws1", "vc-1", Checkpoint{Stream: StreamSamples, From: c.expired.from, To: c.expired.to, Collection: "col-1", Expired: true}); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

func ratOf(text string) *big.Rat {
	value, _ := new(big.Rat).SetString(text)
	return value
}

func interpolated(readings []Reading, from, to time.Time) *big.Rat {
	sum := new(big.Rat)
	for index := 0; index+1 < len(readings); index++ {
		a, b := readings[index], readings[index+1]
		first, last := later(a.At, from), earlier(b.At, to)
		if !last.After(first) {
			continue
		}
		delta := new(big.Rat).Sub(ratOf(b.Value), ratOf(a.Value))
		delta.Mul(delta, big.NewRat(3600*seconds(stretch{from: first, to: last}), seconds(stretch{from: a.At, to: b.At})))
		sum.Add(sum, delta)
	}
	return sum
}

func aligned(rnd *rand.Rand) time.Time { return tick(int64(rnd.Intn(33)) * 900) }

func TestProRataIsAdditiveOverAdjoiningAlignedPeriodsAndConservesTheDelta(t *testing.T) {
	reached := map[string]int{}
	for seed := int64(1); seed <= 300; seed++ {
		rnd := rand.New(rand.NewSource(seed))
		c := settleCase(rnd, false)
		h := c.build(t, RuleProRata, false, false)
		for trial := 0; trial < 12; trial++ {
			edges := []time.Time{aligned(rnd), aligned(rnd), aligned(rnd)}
			sort.Slice(edges, func(a, b int) bool { return edges[a].Before(edges[b]) })
			if !edges[0].Before(edges[1]) || !edges[1].Before(edges[2]) {
				continue
			}
			whole, left, right := h.usage("vm", edges[0], edges[2]), h.usage("vm", edges[0], edges[1]), h.usage("vm", edges[1], edges[2])
			if whole.Energy.Result != Settled && whole.Energy.Result != Complete {
				reached["withheld"]++
				continue
			}
			for _, part := range []Result{left, right} {
				if part.Energy.Result != Settled && part.Energy.Result != Complete {
					t.Fatalf("seed %d: %s over [%s,%s) while the union is %s", seed, settledText(part), part.WindowStart, part.WindowEnd, settledText(whole))
				}
			}
			if sum := new(big.Rat).Add(ratOf(left.Energy.Joules), ratOf(right.Energy.Joules)); sum.Cmp(ratOf(whole.Energy.Joules)) != 0 {
				t.Fatalf("seed %d: %s + %s against %s", seed, left.Energy.Joules, right.Energy.Joules, whole.Energy.Joules)
			}
			oracle := interpolated(c.readings, edges[0], edges[2])
			gap := new(big.Rat).Sub(ratOf(whole.Energy.Joules), oracle)
			if gap.Abs(gap).Cmp(big.NewRat(2, 1000000)) >= 0 {
				t.Fatalf("seed %d: %s J against the exact pro rata %s J", seed, whole.Energy.Joules, oracle.FloatString(9))
			}
			if (whole.Energy.Result == Settled) != slices.Contains(whole.Energy.Settlements, BoundarySettled) || whole.Energy.Unbilled != 0 {
				t.Fatalf("seed %d: %s", seed, settledText(whole))
			}
			reached[whole.Energy.Result]++
			if left.Energy.Result == Settled && right.Energy.Result == Settled {
				reached["split"]++
			}
		}
	}
	for key, least := range map[string]int{Settled: 300, "split": 200, "withheld": 50} {
		if reached[key] < least {
			t.Errorf("%s reached %d times, want at least %d (%v)", key, reached[key], least, reached)
		}
	}
	t.Logf("%v", reached)
}

func settleable(reason string) bool {
	return slices.Contains([]string{CounterReset, CounterDecrease, CounterGap, NotRead, MeterStill}, reason)
}

func TestSettlementOnlyRemovesBoundaryAndAcceptedReasonsAndNeverChangesEnergyOrExpiredWindows(t *testing.T) {
	reached := map[string]int{}
	for seed := int64(1); seed <= 300; seed++ {
		rnd := rand.New(rand.NewSource(seed))
		c := settleCase(rnd, true)
		none, pro := c.build(t, "", false, true), c.build(t, RuleProRata, false, true)
		lossNone, lossPro := c.build(t, "", true, true), c.build(t, RuleProRata, true, true)
		for trial := 0; trial < 12; trial++ {
			from, to := tick(rnd.Int63n(8*3600)), tick(rnd.Int63n(8*3600))
			if rnd.Intn(2) == 0 {
				from, to = aligned(rnd), aligned(rnd)
			}
			if !from.Before(to) {
				continue
			}
			base, settled := none.usage("vm", from, to), pro.usage("vm", from, to)
			accepted, both := lossNone.usage("vm", from, to), lossPro.usage("vm", from, to)
			if !slices.Contains(base.Energy.Reasons, BoundaryNotRead) {
				if en(base) != en(settled) || len(settled.Energy.Settlements) != 0 {
					t.Fatalf("seed %d [%s,%s): none %s, pro rata %s", seed, from, to, en(base), settledText(settled))
				}
			} else {
				for _, reason := range settled.Energy.Reasons {
					if !slices.Contains(base.Energy.Reasons, reason) {
						t.Fatalf("seed %d: pro rata adds %s: %s against %s", seed, reason, settledText(settled), settledText(base))
					}
				}
				if base.Energy.Joules != "" && settled.Energy.Joules != "" && ratOf(settled.Energy.Joules).Cmp(ratOf(base.Energy.Joules)) < 0 {
					t.Fatalf("seed %d: pro rata lowers %s to %s", seed, base.Energy.Joules, settled.Energy.Joules)
				}
				reached["boundary/"+settled.Energy.Result]++
			}
			for _, pair := range [][2]Result{{base, accepted}, {settled, both}} {
				without, with := pair[0], pair[1]
				same := alter(with, func(r *Result) { r.Energy.Result, r.Energy.Reasons = without.Energy.Result, without.Energy.Reasons })
				if without.Energy.Joules == "" && with.Energy.Result == Settled && with.Energy.Joules == "0" && with.Energy.Total == "0" {
					same.Energy.Joules, same.Energy.Total = "", ""
					reached["accepted/zero"]++
				}
				if joulesOf(without) != joulesOf(same) {
					t.Fatalf("seed %d: an accepted loss changes energy: %s against %s", seed, joulesOf(with), joulesOf(without))
				}
				for _, reason := range without.Energy.Reasons {
					if !slices.Contains(with.Energy.Reasons, reason) && !settleable(reason) {
						t.Fatalf("seed %d: an accepted loss removes %s: %s", seed, reason, settledText(with))
					}
				}
				for _, reason := range with.Energy.Reasons {
					if !slices.Contains(without.Energy.Reasons, reason) {
						t.Fatalf("seed %d: an accepted loss adds %s", seed, reason)
					}
				}
				if len(with.Energy.Reasons) < len(without.Energy.Reasons) {
					reached["accepted/"+with.Energy.Result]++
				}
			}
			for _, out := range []Result{base, settled, accepted, both} {
				result := out.Energy.Result
				if (result == Complete || result == Settled) != (len(out.Energy.Reasons) == 0) || (result == Settled) != (len(out.Energy.Settlements) > 0 && len(out.Energy.Reasons) == 0) {
					t.Fatalf("seed %d: %s", seed, settledText(out))
				}
				if c.expired != nil && overlaps([]stretch{*c.expired}, out.WindowStart, out.WindowEnd) {
					if result == Complete || result == Settled || out.Energy.Reasons[len(out.Energy.Reasons)-1] != SourceRetentionExceeded {
						t.Fatalf("seed %d: a result over an expired window: %s", seed, settledText(out))
					}
					reached["expired"]++
				}
			}
		}
	}
	for key, least := range map[string]int{"boundary/" + Settled: 30, "boundary/" + Incomplete: 100, "accepted/" + Settled: 20, "accepted/" + Incomplete: 20, "expired": 100} {
		if reached[key] < least {
			t.Errorf("%s reached %d times, want at least %d (%v)", key, reached[key], least, reached)
		}
	}
	t.Logf("%v", reached)
}
