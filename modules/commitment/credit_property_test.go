package commitment

import (
	"fmt"
	"math/big"
	"math/rand"
	"testing"
)

func sumRat(texts ...string) *big.Rat {
	total := new(big.Rat)
	for _, text := range texts {
		total.Add(total, ratOf(text))
	}
	return total
}

func TestCreditsAndRecoveryAgainstAReference(t *testing.T) {
	random := rand.New(rand.NewSource(2115))
	amounts := []string{"0", "1", "2.5", "10.005", "33.333", "60", "0.001"}
	met := map[string]int{}
	for round := 0; round < 2000; round++ {
		limits := testLimits()
		limits.Lines, limits.Customers = 20, 6
		c := commitmentOf("c1", PaymentAll, "100000", []string{RecoveryCharged, RecoveryRecovered}[random.Intn(2)])
		c.Quantum = []string{"1", "0.01", "0.001"}[random.Intn(3)]
		lines := []Line{}
		recurring, amortized := new(big.Rat), new(big.Rat)
		usedSources := []string{}
		for index := 0; index < 1+random.Intn(7); index++ {
			rec, am := amounts[random.Intn(len(amounts))], amounts[random.Intn(len(amounts))]
			recurring.Add(recurring, ratOf(rec))
			amortized.Add(amortized, ratOf(am))
			source := fmt.Sprintf("s%d", index)
			if random.Intn(4) == 0 {
				lines = append(lines, Line{Source: source, Kind: LineUnused, Commitment: "c1", Recurring: rec, Amortized: am})
				continue
			}
			account := []string{"acct-a", "acct-b", "acct-c"}[random.Intn(3)]
			lines = append(lines, Line{Source: source, Kind: LineUsed, Commitment: "c1", Account: account, Recurring: rec, Amortized: am, List: amounts[random.Intn(len(amounts))], Usage: "u"})
			usedSources = append(usedSources, source)
		}
		adjustments := []Adjustment{}
		for index := 0; index < random.Intn(4); index++ {
			line := ""
			if len(usedSources) > 0 && random.Intn(2) == 0 {
				line = usedSources[random.Intn(len(usedSources))]
			}
			adjustments = append(adjustments, Adjustment{Source: fmt.Sprintf("k%d", index), Kind: AdjustCredit, Part: []string{PartRecurring, PartAmortized}[random.Intn(2)], Amount: []string{"0", "0.5", "1", "2.5"}[random.Intn(4)], Line: line})
		}
		recovered := []string{}
		for _, name := range []string{"A", "B", "C"} {
			if random.Intn(3) == 0 {
				recovered = append(recovered, name)
			}
		}
		allRecover := c.Recovery == RecoveryRecovered && len(recovered) > 0 && random.Intn(2) == 0
		p := Period{made: true, profile: testProfile(t), limits: limits, commitment: c, month: "2026-05", revision: 1, recovered: recovered, allRecover: allRecover,
			facts: Facts{Recurring: recurring.FloatString(3), Amortized: amortized.FloatString(3), Lines: lines, Adjustments: adjustments, Remaining: ""}, digest: "d"}
		attribution := Attribution{ID: "attr", Version: "1", Mappings: []Mapping{{Account: "acct-a", Customer: "A"}, {Account: "acct-b", Customer: "B"}, {Account: "acct-c", Customer: "C"}}}
		if random.Intn(12) == 0 {
			attribution.Mappings = attribution.Mappings[:2]
		}
		mapped := map[string]string{}
		for _, m := range attribution.Mappings {
			mapped[m.Account] = m.Customer
		}
		bearing := []string{BearMSP, BearCustomer, BearProRataUsed, BearUnattributed}[random.Intn(4)]
		policy := bear(bearing, "")
		if bearing == BearCustomer {
			policy.Customer = "A"
		}
		policy.CreditCustomer = []string{"", "", "A", "D"}[random.Intn(4)]
		a, err := Allocate(p, attribution, policy)
		if err != nil {
			t.Fatalf("round %d allocate: %v", round, err)
		}
		v := a.View()
		usedRec, usedAm, credRec, credAm := map[string]*big.Rat{}, map[string]*big.Rat{}, map[string]*big.Rat{}, map[string]*big.Rat{}
		lineOwner, unmapped := map[string]string{}, false
		for _, line := range lines {
			if line.Kind != LineUsed {
				continue
			}
			name, ok := mapped[line.Account]
			if !ok {
				unmapped = true
				continue
			}
			lineOwner[line.Source] = name
			if usedRec[name] == nil {
				usedRec[name], usedAm[name], credRec[name], credAm[name] = new(big.Rat), new(big.Rat), new(big.Rat), new(big.Rat)
			}
			usedRec[name].Add(usedRec[name], ratOf(line.Recurring))
			usedAm[name].Add(usedAm[name], ratOf(line.Amortized))
		}
		applied, unattributed, allCredits := new(big.Rat), new(big.Rat), new(big.Rat)
		wantHold := ""
		for _, credit := range adjustments {
			amount := ratOf(credit.Amount)
			allCredits.Add(allCredits, amount)
			owner := policy.CreditCustomer
			if credit.Line != "" {
				owner = lineOwner[credit.Line]
			}
			if owner == "" {
				unattributed.Add(unattributed, amount)
				continue
			}
			if usedRec[owner] == nil {
				wantHold = HoldCreditExceedsUse
				continue
			}
			applied.Add(applied, amount)
			if credit.Part == PartRecurring {
				credRec[owner].Add(credRec[owner], amount)
			} else {
				credAm[owner].Add(credAm[owner], amount)
			}
		}
		for name := range usedRec {
			if usedRec[name].Cmp(credRec[name]) < 0 || usedAm[name].Cmp(credAm[name]) < 0 {
				wantHold = HoldCreditExceedsUse
			}
		}
		if unmapped {
			wantHold = HoldAccountNotAttributed
		}
		met["hold "+v.Hold]++
		if wantHold != "" || v.Hold == HoldNoBasis {
			if v.Hold != wantHold && v.Hold != HoldNoBasis {
				t.Fatalf("round %d: hold %q, the reference %q", round, v.Hold, wantHold)
			}
			continue
		}
		if v.Hold != "" {
			t.Fatalf("round %d: hold %q without a reason", round, v.Hold)
		}
		left := sumRat(v.MSPRecurring, v.MSPAmortized, v.RoundingRecurring, v.RoundingAmortized, v.UnattributedRecurring, v.UnattributedAmortized)
		viewApplied := new(big.Rat)
		for _, part := range v.Customers {
			left.Add(left, sumRat(part.UsedRecurring, part.UsedAmortized, part.UnusedRecurring, part.UnusedAmortized))
			left.Sub(left, sumRat(part.CreditRecurring, part.CreditAmortized))
			viewApplied.Add(viewApplied, sumRat(part.CreditRecurring, part.CreditAmortized))
			if credRec[part.Customer] != nil && (ratOf(part.CreditRecurring).Cmp(credRec[part.Customer]) != 0 || ratOf(part.CreditAmortized).Cmp(credAm[part.Customer]) != 0) {
				t.Fatalf("round %d %s: credits %s/%s", round, part.Customer, part.CreditRecurring, part.CreditAmortized)
			}
		}
		right := new(big.Rat).Sub(new(big.Rat).Add(recurring, amortized), applied)
		if left.Cmp(right) != 0 {
			t.Fatalf("round %d: P1a %s against %s", round, left.FloatString(6), right.FloatString(6))
		}
		if new(big.Rat).Add(sumRat(v.UnattributedCreditRec, v.UnattributedCreditAm), viewApplied).Cmp(allCredits) != 0 || sumRat(v.UnattributedCreditRec, v.UnattributedCreditAm).Cmp(unattributed) != 0 {
			t.Fatalf("round %d: P1b", round)
		}
		if unattributed.Sign() > 0 {
			met["unattributed credit"]++
		}
		if applied.Sign() > 0 {
			met["applied credit"]++
		}
		isRecovered := map[string]bool{}
		for _, name := range recovered {
			isRecovered[name] = true
		}
		everyone := allRecover || (len(recovered) == 0 && c.Recovery == RecoveryRecovered)
		if everyone {
			isRecovered = map[string]bool{"A": true, "B": true, "C": true}
		}
		policies := []SalePolicy{}
		for _, part := range v.Customers {
			if random.Intn(6) == 0 {
				continue
			}
			mode := []string{"toward_zero", "away_from_zero", "floor", "ceiling", "half_up", "half_even"}[random.Intn(6)]
			if random.Intn(3) > 0 {
				policies = append(policies, SalePolicy{Customer: part.Customer, ID: "s", Version: "1", Method: MethodCostPlus, Fee: []string{"0", "0.1", "0.25"}[random.Intn(3)], FeeOnUnused: random.Intn(2) == 0, Mode: mode})
			} else {
				policies = append(policies, SalePolicy{Customer: part.Customer, ID: "s", Version: "1", Method: MethodSavingsShare, Share: "0.5", Mode: mode})
			}
		}
		s, err := Sell(a, policies)
		if err != nil {
			t.Fatalf("round %d sell: %v", round, err)
		}
		quantum := ratOf(c.Quantum)
		exactTotal, roundedTotal, recoveredTotal, priced := new(big.Rat), new(big.Rat), new(big.Rat), int64(0)
		for index, charge := range s.Charges {
			part := v.Customers[index]
			var policy *SalePolicy
			for at := range policies {
				if policies[at].Customer == part.Customer {
					policy = &policies[at]
				}
			}
			recoveredPart := new(big.Rat).Sub(ratOf(part.UsedAmortized), ratOf(part.CreditAmortized))
			recoveredPart.Add(recoveredPart, ratOf(part.UnusedAmortized))
			if isRecovered[part.Customer] {
				if !everyone {
					recoveredTotal.Add(recoveredTotal, recoveredPart)
				}
				if ratOf(part.Recovered).Cmp(recoveredPart) != 0 {
					t.Fatalf("round %d %s: recovered %s", round, part.Customer, part.Recovered)
				}
			} else if ratOf(part.Recovered).Sign() != 0 {
				t.Fatalf("round %d %s: P3, a customer outside the set recovered", round, part.Customer)
			}
			if policy == nil || charge.Hold != "" {
				continue
			}
			used := new(big.Rat).Sub(sumRat(part.UsedRecurring, part.UsedAmortized), sumRat(part.CreditRecurring, part.CreditAmortized))
			unused := sumRat(part.UnusedRecurring, part.UnusedAmortized)
			if isRecovered[part.Customer] {
				used = new(big.Rat).Sub(ratOf(part.UsedRecurring), ratOf(part.CreditRecurring))
				unused = ratOf(part.UnusedRecurring)
			}
			var want *big.Rat
			if policy.Method == MethodCostPlus {
				factor := new(big.Rat).Add(big.NewRat(1, 1), ratOf(policy.Fee))
				want = new(big.Rat).Mul(used, factor)
				if policy.FeeOnUnused {
					want.Add(want, new(big.Rat).Mul(unused, factor))
				} else {
					want.Add(want, unused)
				}
			} else {
				if isRecovered[part.Customer] {
					t.Fatalf("round %d %s: P3, savings shared on a recovered customer", round, part.Customer)
				}
				savings := new(big.Rat).Sub(ratOf(part.List), new(big.Rat).Sub(sumRat(part.UsedRecurring, part.UsedAmortized), sumRat(part.CreditRecurring, part.CreditAmortized)))
				want = new(big.Rat).Sub(ratOf(part.List), new(big.Rat).Mul(savings, ratOf(policy.Share)))
				want.Add(want, unused)
			}
			if ratOf(charge.Exact).Cmp(want) != 0 {
				t.Fatalf("round %d %s: exact %s, the reference %s", round, part.Customer, charge.Exact, want.FloatString(6))
			}
			gap := new(big.Rat).Sub(ratOf(charge.Amount), want)
			if gap.Abs(gap).Cmp(quantum) >= 0 {
				t.Fatalf("round %d %s: P6, a charge a quantum or more from its exact value", round, part.Customer)
			}
			exactTotal.Add(exactTotal, want)
			roundedTotal.Add(roundedTotal, ratOf(charge.Amount))
			priced++
		}
		difference := new(big.Rat).Sub(roundedTotal, exactTotal)
		bound := new(big.Rat).Mul(quantum, big.NewRat(priced, 1))
		if ratOf(s.ExactTotal).Cmp(exactTotal) != 0 || ratOf(s.RoundedTotal).Cmp(roundedTotal) != 0 || ratOf(s.RoundingDifference).Cmp(difference) != 0 ||
			new(big.Rat).Abs(difference).Cmp(bound) > 0 {
			t.Fatalf("round %d: P6 totals %+v", round, s)
		}
		if difference.Sign() != 0 {
			met["rounding difference"]++
		}
		if everyone {
			recoveredTotal = new(big.Rat).Sub(amortized, ratOf(v.UnattributedCreditAm))
			for _, part := range v.Customers {
				recoveredTotal.Sub(recoveredTotal, ratOf(part.CreditAmortized))
			}
			met["every customer recovered"]++
			if allRecover {
				met["a month with all and a list"]++
			}
		}
		compared := new(big.Rat).Sub(new(big.Rat).Add(recurring, amortized), allCredits)
		compared.Sub(compared, recoveredTotal)
		if ratOf(s.CostCompared).Cmp(compared) != 0 || ratOf(s.Recovered).Cmp(recoveredTotal) != 0 {
			t.Fatalf("round %d: compared %s recovered %s, the reference %s %s", round, s.CostCompared, s.Recovered, compared.FloatString(6), recoveredTotal.FloatString(6))
		}
		if len(recovered) > 0 && recoveredTotal.Sign() > 0 {
			met["recovered customers"]++
		}
	}
	for _, name := range []string{"hold ", "hold credit_exceeds_use", "hold account_not_attributed", "unattributed credit", "applied credit", "rounding difference", "recovered customers", "every customer recovered", "a month with all and a list"} {
		if met[name] < 5 {
			t.Errorf("%s met %d times", name, met[name])
		}
	}
}
