package fx

import (
	"fmt"
	"math/big"
	"math/rand"
	"sort"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/exact"
)

func oracleRound(value *big.Rat, scale int, mode string) *big.Rat {
	scaled := new(big.Rat).Mul(value, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)))
	low := new(big.Int).Div(scaled.Num(), scaled.Denom())
	rest := new(big.Rat).Sub(scaled, new(big.Rat).SetInt(low))
	high := new(big.Int).Add(low, big.NewInt(1))
	if rest.Sign() == 0 {
		high = low
	}
	half := rest.Cmp(big.NewRat(1, 2))
	pick := low
	switch mode {
	case "floor":
	case "ceiling":
		pick = high
	case "toward_zero":
		if scaled.Sign() < 0 {
			pick = high
		}
	case "away_from_zero":
		if scaled.Sign() > 0 {
			pick = high
		}
	case "half_up":
		if half > 0 || (half == 0 && scaled.Sign() > 0) {
			pick = high
		}
	case "half_even":
		if half > 0 || (half == 0 && low.Bit(0) == 1) {
			pick = high
		}
	}
	return new(big.Rat).SetFrac(pick, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil))
}

func ratOf(t *testing.T, text string) *big.Rat {
	t.Helper()
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		t.Fatalf("not a number: %q", text)
	}
	return value
}

type oracleNeed struct {
	held       bool
	sales, fee *big.Rat
}

func TestChargesAgainstARationalOracle(t *testing.T) {
	random := rand.New(rand.NewSource(2094))
	modes := []string{"floor", "ceiling", "toward_zero", "away_from_zero", "half_up", "half_even"}
	r, _ := open(t)
	tally := map[string]int{}
	for round := 0; round < 20000; round++ {
		scale, mode := random.Intn(5), modes[random.Intn(len(modes))]
		quantum := new(big.Rat).SetFrac(big.NewInt(1), new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil))
		id := fmt.Sprintf("s%d", round)
		count := 1 + random.Intn(3)
		needs := make([]oracleNeed, count)
		st := &stored{snapshot: Snapshot{ID: id, State: SnapshotReleased, Release: &Release{Releaser: "rel", Reference: "ok"}}}
		for index := range needs {
			n := need(fmt.Sprintf("n%d", index), "USD", "KRW", "2026-11-10")
			numerator, denominator := 1+random.Int63n(100000), 1+random.Int63n(5000)
			feeThousandths := random.Int63n(4) * random.Int63n(200)
			needs[index] = oracleNeed{held: random.Intn(6) == 0, sales: big.NewRat(numerator, denominator), fee: big.NewRat(feeThousandths, 1000)}
			sales, _ := exact.Whole(numerator).Over(exact.Whole(denominator))
			fee, _ := exact.Whole(feeThousandths).Over(exact.Whole(1000))
			entry := Entry{Need: n, Kind: EntryRate, AmountMode: mode, Policy: "p", Version: 1}
			if needs[index].held {
				entry.Kind, entry.Reason = EntryHeld, ReasonAwaitingApproval
			}
			st.snapshot.Entries = append(st.snapshot.Entries, entry)
			st.rates = append(st.rates, rates{sales: sales, perSource: sales, fee: fee, scale: scale})
		}
		r.mu.Lock()
		r.space("ws").snapshots[id] = st
		r.mu.Unlock()
		lines := make([]Line, 1+random.Intn(8))
		of := make([]int, len(lines))
		for index := range lines {
			of[index] = random.Intn(count)
			amount := fmt.Sprintf("%d.%04d", random.Intn(100000), random.Intn(10000))
			if random.Intn(3) == 0 {
				amount = "-" + amount
			}
			lines[index] = line(fmt.Sprintf("l%d", index), fmt.Sprintf("n%d", of[index]), amount, "USD", StateSource)
		}
		out, err := r.ConvertCharges("ws", id, UseBilling, lines)
		if err != nil {
			t.Fatalf("case %d: %v", round, err)
		}
		type total struct {
			lines                        int
			source, amounts, fees, exact *big.Rat
		}
		totals := map[string]*total{}
		held := 0
		for index, l := range lines {
			got, n := out.Lines[index], needs[of[index]]
			if n.held {
				held++
				if got.Kind != ResultHeld || got.Amount != "" || got.Fee != "" || got.Rate != nil || got.Reason != ReasonAwaitingApproval {
					t.Fatalf("case %d line %d: a held line converted: %+v", round, index, got)
				}
				continue
			}
			source := ratOf(t, l.Amount)
			converted := new(big.Rat).Mul(source, n.sales)
			amount, fee := oracleRound(converted, scale, mode), oracleRound(new(big.Rat).Mul(converted, n.fee), scale, mode)
			if ratOf(t, got.Amount).Cmp(amount) != 0 || ratOf(t, got.Fee).Cmp(fee) != 0 || ratOf(t, got.Total).Cmp(new(big.Rat).Add(amount, fee)) != 0 || ratOf(t, got.Exact).Cmp(converted) != 0 {
				t.Fatalf("case %d line %d %s %s: %+v against %s and %s", round, index, mode, l.Amount, got, amount.RatString(), fee.RatString())
			}
			sum := totals[l.Need]
			if sum == nil {
				sum = &total{source: new(big.Rat), amounts: new(big.Rat), fees: new(big.Rat)}
				totals[l.Need] = sum
			}
			sum.lines++
			sum.source.Add(sum.source, source)
			sum.amounts.Add(sum.amounts, amount)
			sum.fees.Add(sum.fees, fee)
		}
		names := []string{}
		for name := range totals {
			names = append(names, name)
		}
		sort.Strings(names)
		if out.Held != held || len(out.Groups) != len(names) {
			t.Fatalf("case %d: held %d groups %d against %d and %d", round, out.Held, len(out.Groups), held, len(names))
		}
		for index, name := range names {
			g, sum, n := out.Groups[index], totals[name], needs[name[1]-'0']
			exactTotal := new(big.Rat).Mul(sum.source, n.sales)
			once, feeOnce := oracleRound(exactTotal, scale, mode), oracleRound(new(big.Rat).Mul(exactTotal, n.fee), scale, mode)
			amountDifference, feeDifference := new(big.Rat).Sub(sum.amounts, once), new(big.Rat).Sub(sum.fees, feeOnce)
			bound := new(big.Rat).Mul(quantum, big.NewRat(int64(sum.lines), 1))
			if g.Need != name || g.Lines != sum.lines || ratOf(t, g.Source).Cmp(sum.source) != 0 || ratOf(t, g.Amounts).Cmp(sum.amounts) != 0 ||
				ratOf(t, g.AmountOnce).Cmp(once) != 0 || ratOf(t, g.AmountDifference).Cmp(amountDifference) != 0 || ratOf(t, g.Fees).Cmp(sum.fees) != 0 ||
				ratOf(t, g.FeeOnce).Cmp(feeOnce) != 0 || ratOf(t, g.FeeDifference).Cmp(feeDifference) != 0 ||
				ratOf(t, g.Total).Cmp(new(big.Rat).Add(sum.amounts, sum.fees)) != 0 || ratOf(t, g.Exact).Cmp(exactTotal) != 0 {
				t.Fatalf("case %d group %s %s: %+v", round, name, mode, g)
			}
			if new(big.Rat).Abs(amountDifference).Cmp(bound) > 0 || new(big.Rat).Abs(feeDifference).Cmp(bound) > 0 {
				t.Fatalf("case %d group %s: a difference above the bound: %+v", round, name, g)
			}
			if amountDifference.Sign() != 0 {
				tally["amount difference"]++
			}
			if feeDifference.Sign() != 0 {
				tally["fee difference"]++
			}
			if sum.lines > 2 && new(big.Rat).Abs(amountDifference).Cmp(new(big.Rat).Sub(bound, quantum)) == 0 {
				tally["amount difference of lines less one"]++
			}
		}
		if held > 0 {
			tally["held"]++
		}
		r.mu.Lock()
		delete(r.workspaces["ws"].snapshots, id)
		r.mu.Unlock()
	}
	for _, name := range []string{"amount difference", "fee difference", "held", "amount difference of lines less one"} {
		if tally[name] == 0 {
			t.Errorf("never reached: %s", name)
		}
	}
	t.Log(tally)
}
