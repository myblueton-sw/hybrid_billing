package marketplace

import (
	"fmt"
	"math/big"
	"math/rand"
	"reflect"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/exact"
)

func randomAmount(rng *rand.Rand) string {
	units := rng.Int63n(10000000)
	scale := rng.Intn(5)
	text := new(big.Rat).SetFrac(big.NewInt(units), new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)).FloatString(scale)
	return text
}

func randomBenefit(rng *rand.Rand) Benefit {
	switch rng.Intn(3) {
	case 0:
		return applied(randomAmount(rng))
	case 1:
		return notApplied()
	}
	return unknown()
}

func rat(text string) *big.Rat {
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		panic(text)
	}
	return value
}

func referenceCharge(tx Transaction, facts Facts, p PolicyTerms) (string, map[string]*big.Rat, *big.Rat, *big.Rat) {
	if tx.Role == RoleSeller {
		return HoldSellerTransaction, nil, nil, nil
	}
	if tx.Collector != CollectorMSP {
		return HoldCollectedElsewhere, nil, nil, nil
	}
	rate := rat(p.Rate)
	scope := map[string]bool{}
	for _, k := range p.Scope {
		scope[k] = true
	}
	private := tx.Type == TypePrivate || tx.Type == TypeChannelPrivate
	marked := func(l Line) bool { return l.Discount.State == Applied || private && l.Kind == KindSoftware }
	if rate.Sign() > 0 {
		for _, l := range facts.Lines {
			if scope[l.Kind] && !marked(l) && l.Discount.State == Unknown {
				return HoldSourceUnknown, nil, nil, nil
			}
		}
	}
	quantum := rat(p.Quantum)
	out := map[string]*big.Rat{}
	total, charged := new(big.Rat), new(big.Rat)
	for _, l := range facts.Lines {
		value := rat(l.Charged)
		discount := new(big.Rat)
		if scope[l.Kind] && (marked(l) && p.SourceDiscounted == Included || !marked(l) && l.Discount.State == NotApplied) {
			raw := new(big.Rat).Mul(value, rate)
			steps := new(big.Rat).Quo(raw, quantum)
			whole := new(big.Int).Quo(steps.Num(), steps.Denom())
			discount = new(big.Rat).Mul(new(big.Rat).SetInt(whole), quantum)
		}
		amount := new(big.Rat).Sub(value, discount)
		out[l.Source] = amount
		total.Add(total, amount)
		charged.Add(charged, value)
	}
	return "", out, total, charged
}

func TestRandomChargesAgainstAReference(t *testing.T) {
	rng := rand.New(rand.NewSource(212))
	roles := []string{RoleBuyer, RoleReseller, RoleSeller}
	offers := []string{TypePublic, TypePrivate}
	kinds := []string{KindSoftware, KindInfrastructure, KindOther}
	seen := map[string]int{}
	for round := 0; round < 3000; round++ {
		role, offer := roles[rng.Intn(3)], offers[rng.Intn(2)]
		collector := CollectorMSP
		if role != RoleBuyer && rng.Intn(4) == 0 {
			collector = CollectorMarketplace
		}
		if role == RoleReseller && rng.Intn(3) == 0 {
			offer = TypeChannelPrivate
		}
		tx := deal("tx", role, ChannelMarketplace, offer, collector)
		facts := Facts{}
		for index := 0; index < 1+rng.Intn(5); index++ {
			l := line(fmt.Sprintf("l%d", index), kinds[rng.Intn(3)], randomAmount(rng), randomBenefit(rng))
			facts.Lines = append(facts.Lines, l)
		}
		if rng.Intn(2) == 0 {
			facts.Recognitions = []Recognition{{Program: "p", State: Unknown}}
		}
		rate := []string{"0", "0.1", "0.2", "0.333", "0.99999999", "0.05"}[rng.Intn(6)]
		source := Excluded
		if rate != "0" && rng.Intn(2) == 0 {
			source = Included
		}
		scope := []string{}
		for _, k := range kinds {
			if rng.Intn(2) == 0 {
				scope = append(scope, k)
			}
		}
		if len(scope) == 0 {
			scope = []string{KindSoftware}
		}
		p := terms("pol", "1", "tx", rate, scope, source)
		p.Quantum = []string{"1", "0.1", "0.01", "0.001", "0.0001"}[rng.Intn(5)]
		r := open(t)
		record(t, r, tx)
		write(t, r, "tx", "2026-03", 1, facts)
		approve(t, r, p)
		v := compute(t, sealed(t, r, "tx", "2026-03", 1), policyFor(t, r, "tx", "2026-03"))
		hold, want, total, charged := referenceCharge(tx, facts, p)
		seen[hold]++
		if v.Hold != hold {
			t.Fatalf("round %d hold %q want %q", round, v.Hold, hold)
		}
		if hold != "" {
			continue
		}
		if rat(v.Total).Cmp(total) != 0 || rat(v.ChargedTotal).Cmp(charged) != 0 || rat(v.Margin).Cmp(new(big.Rat).Sub(total, charged)) != 0 {
			t.Fatalf("round %d totals %s %s %s want %s %s", round, v.Total, v.ChargedTotal, v.Margin, total.RatString(), charged.RatString())
		}
		sum := new(big.Rat)
		for _, l := range v.Lines {
			amount := rat(l.Amount)
			if amount.Cmp(want[l.Source]) != 0 || amount.Sign() < 0 || amount.Cmp(rat(l.Charged)) > 0 {
				t.Fatalf("round %d line %+v want %s", round, l, want[l.Source].RatString())
			}
			if new(big.Rat).Add(amount, rat(l.Discount)).Cmp(rat(l.Charged)) != 0 {
				t.Fatalf("round %d discount %+v", round, l)
			}
			sum.Add(sum, amount)
		}
		if sum.Cmp(total) != 0 || total.Cmp(charged) > 0 {
			t.Fatalf("round %d sum", round)
		}
		if len(facts.Recognitions) > 0 {
			without := Facts{Lines: facts.Lines}
			q := open(t)
			record(t, q, tx)
			write(t, q, "tx", "2026-03", 1, without)
			approve(t, q, p)
			w := compute(t, sealed(t, q, "tx", "2026-03", 1), policyFor(t, q, "tx", "2026-03"))
			if w.Total != v.Total || amounts(w) != amounts(v) {
				t.Fatalf("round %d a recognition changed an amount", round)
			}
		}
	}
	for _, hold := range []string{"", HoldSellerTransaction, HoldCollectedElsewhere, HoldSourceUnknown} {
		if seen[hold] < 50 {
			t.Errorf("hold %q reached %d times", hold, seen[hold])
		}
	}
}

func truncated(value, quantum *big.Rat) *big.Rat {
	steps := new(big.Rat).Quo(value, quantum)
	whole := new(big.Int).Quo(steps.Num(), steps.Denom())
	return new(big.Rat).Mul(new(big.Rat).SetInt(whole), quantum)
}

func absRat(value *big.Rat) *big.Rat { return new(big.Rat).Abs(value) }

func TestRoundingOnceBySignAgainstAReference(t *testing.T) {
	rng := rand.New(rand.NewSource(213))
	signs := map[int]int{}
	for round := 0; round < 3000; round++ {
		units := new(big.Int).Rand(rng, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(1+rng.Intn(16))), nil))
		if rng.Intn(2) == 0 {
			units.Neg(units)
		}
		valueScale, scale := rng.Intn(9), rng.Intn(5)
		value, _ := exact.Units(units, valueScale)
		amount, residue, ok := roundOnce(value, scale)
		if !ok {
			t.Fatalf("round %d refused", round)
		}
		ref := new(big.Rat).SetFrac(units, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(valueScale)), nil))
		quantum := new(big.Rat).SetFrac(big.NewInt(1), new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil))
		want := truncated(ref, quantum)
		gotAmount, gotResidue := rat(fractionText(t, amount)), rat(fractionText(t, residue))
		signs[ref.Sign()]++
		if gotAmount.Cmp(want) != 0 || new(big.Rat).Add(gotAmount, gotResidue).Cmp(ref) != 0 ||
			absRat(gotAmount).Cmp(absRat(ref)) > 0 || absRat(gotResidue).Cmp(quantum) >= 0 || gotResidue.Sign()*ref.Sign() < 0 {
			t.Fatalf("round %d %s at %d: %s + %s", round, ref.RatString(), scale, gotAmount.RatString(), gotResidue.RatString())
		}
	}
	if signs[-1] < 1000 || signs[1] < 1000 {
		t.Fatalf("signs %v", signs)
	}
}

func fractionText(t testing.TB, f exact.Fraction) string {
	t.Helper()
	text, ok := format(f)
	if !ok {
		t.Fatalf("format %s", f.Text())
	}
	return text
}

func TestRandomRoundedChargesAgainstAReference(t *testing.T) {
	rng := rand.New(rand.NewSource(2131))
	table := map[string]string{"USD": "0.01", "JPY": "1", "KRW": "1", "EUR": "0.1", "BHD": "0.001", "XAU": "0.0001"}
	q, err := NewQuanta("q2", table)
	if err != nil {
		t.Fatal(err)
	}
	currencies := []string{"USD", "JPY", "KRW", "EUR", "BHD", "XAU", "CHF"}
	kinds := []string{KindSoftware, KindInfrastructure, KindOther}
	seen := map[string]int{}
	for round := 0; round < 1500; round++ {
		currency := currencies[rng.Intn(len(currencies))]
		tx := buyerPrivate("tx")
		tx.Type = []string{TypePublic, TypePrivate}[rng.Intn(2)]
		tx.Term.Currency = currency
		facts := Facts{}
		for index := 0; index < 1+rng.Intn(5); index++ {
			benefit := notApplied()
			if rng.Intn(3) == 0 {
				benefit = applied(randomAmount(rng))
			}
			facts.Lines = append(facts.Lines, line(fmt.Sprintf("l%d", index), kinds[rng.Intn(3)], randomAmount(rng), benefit))
		}
		rate := []string{"0", "0.1", "0.2", "0.333", "0.99999999", "0.05"}[rng.Intn(6)]
		source := Excluded
		if rate != "0" && rng.Intn(2) == 0 {
			source = Included
		}
		p := terms("pol", "1", "tx", rate, kinds[:1+rng.Intn(3)], source)
		p.Quantum = []string{"1", "0.1", "0.01", "0.001", "0.0001"}[rng.Intn(5)]
		r := open(t)
		record(t, r, tx)
		write(t, r, "tx", "2026-03", 1, facts)
		approve(t, r, p)
		c, err := ComputeCharge(sealed(t, r, "tx", "2026-03", 1), policyFor(t, r, "tx", "2026-03"))
		if err != nil {
			t.Fatal(err)
		}
		out, err := RoundCharge(c, q)
		if err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		v := out.View()
		quantumText, known := table[currency]
		if !known {
			seen["held"]++
			if v.Hold != HoldCurrencyQuantumUnknown || len(v.Lines) != 0 || v.Total != "" {
				t.Fatalf("round %d unknown currency %+v", round, v)
			}
			continue
		}
		seen[currency]++
		_, want, exactTotal, charged := referenceCharge(tx, facts, p)
		qc, qp, rateRat := rat(quantumText), rat(p.Quantum), rat(rate)
		byLine := map[string]Line{}
		for _, l := range facts.Lines {
			byLine[l.Source] = l
		}
		total, residues := new(big.Rat), new(big.Rat)
		for _, l := range v.Lines {
			ex, amount, residue := want[l.Source], rat(l.Amount), rat(l.Residue)
			if rat(l.Exact).Cmp(ex) != 0 || amount.Cmp(truncated(ex, qc)) != 0 || new(big.Rat).Add(amount, residue).Cmp(ex) != 0 ||
				absRat(amount).Cmp(absRat(ex)) > 0 || absRat(residue).Cmp(qc) >= 0 {
				t.Fatalf("round %d line %+v want %s", round, l, ex.RatString())
			}
			value := rat(l.Charged)
			ideal := value
			bound := new(big.Rat).Set(qc)
			private := tx.Type == TypePrivate
			marked := byLine[l.Source].Discount.State == Applied || private && l.Kind == KindSoftware
			inScope := false
			for _, k := range p.Scope {
				inScope = inScope || k == l.Kind
			}
			if inScope && (marked && source == Included || !marked && byLine[l.Source].Discount.State == NotApplied) {
				ideal = new(big.Rat).Sub(value, new(big.Rat).Mul(value, rateRat))
				bound.Add(bound, qp)
			}
			if absRat(new(big.Rat).Sub(amount, ideal)).Cmp(bound) >= 0 {
				t.Fatalf("round %d combined bound %+v", round, l)
			}
			total.Add(total, amount)
			residues.Add(residues, residue)
		}
		if rat(v.Total).Cmp(total) != 0 || rat(v.Residue).Cmp(residues) != 0 || rat(v.ExactTotal).Cmp(exactTotal) != 0 ||
			new(big.Rat).Add(total, residues).Cmp(exactTotal) != 0 || rat(v.ChargedTotal).Cmp(charged) != 0 ||
			rat(v.Margin).Cmp(new(big.Rat).Sub(total, charged)) != 0 || v.Quantum != quantumText || v.QuantaVersion != "q2" {
			t.Fatalf("round %d totals %+v", round, v)
		}
		lines, err := ConversionLines(out)
		if err != nil {
			t.Fatal(err)
		}
		for _, cl := range lines {
			if rat(cl.Exact).Cmp(want[cl.Source]) != 0 || cl.Currency != currency {
				t.Fatalf("round %d conversion %+v", round, cl)
			}
		}
	}
	for _, key := range append([]string{"held"}, currencies[:6]...) {
		if seen[key] < 100 {
			t.Errorf("%s reached %d times", key, seen[key])
		}
	}
}

type refVersion struct {
	first, end, state, author, approver string
}

func monthAt(index int) string {
	return fmt.Sprintf("%04d-%02d", 2025+index/12, 1+index%12)
}

func TestRandomVersionHistoriesAgainstAReference(t *testing.T) {
	rng := rand.New(rand.NewSource(2132))
	limits := testLimits()
	limits.Revisions = 1000
	tx := deal("tx-1", RoleReseller, ChannelMarketplace, TypePrivate, CollectorMSP)
	outcomes := map[string]int{}
	for round := 0; round < 200; round++ {
		r, err := NewRegistry(testProfile(t), limits, (&testClock{now: start}).read)
		if err != nil {
			t.Fatal(err)
		}
		record(t, r, tx)
		ref := []refVersion{{first: "2026-01", end: "2026-12", state: VersionApproved}}
		latest := func() refVersion {
			found := ref[0]
			for _, v := range ref {
				if v.state == VersionApproved {
					found = v
				}
			}
			return found
		}
		voided := false
		for step := 0; step < 12; step++ {
			authors := []string{"author-1", "author-2"}
			switch op := rng.Intn(6); {
			case op <= 2:
				number := len(ref) + 1
				if rng.Intn(8) == 0 {
					number++
				}
				first := monthAt(6 + rng.Intn(36))
				end := monthAt(12 + rng.Intn(36))
				if end < first {
					first, end = end, first
				}
				v := nextVersion(tx, number, first)
				v.TermEnd = end
				author := authors[rng.Intn(2)]
				_, err := r.ProposeVersion("ws", v, author)
				want := "ok"
				if voided || number != len(ref)+1 || ref[len(ref)-1].state == VersionPending || first < latest().first || first < "2026-01" || first > latest().end {
					want = "rejected"
				}
				outcomes["propose "+want]++
				if kind(err) != want {
					t.Fatalf("round %d step %d propose %+v: %v want %s", round, step, v, err, want)
				}
				if want == "ok" {
					ref = append(ref, refVersion{first: first, end: end, state: VersionPending, author: author})
				}
			case op == 3 || op == 4:
				number := len(ref)
				approver := authors[rng.Intn(2)]
				_, err := r.ApproveVersion("ws", "tx-1", number, approver)
				last := &ref[number-1]
				want := "ok"
				switch {
				case last.state == VersionApproved && last.approver == approver:
				case last.state == VersionApproved:
					want = "conflict"
				case last.state != VersionPending || approver == last.author || voided:
					want = "rejected"
				}
				if number == 1 {
					want = "invalid"
				}
				outcomes["approve "+want]++
				if kind(err) != want {
					t.Fatalf("round %d step %d approve %d: %v want %s", round, step, number, err, want)
				}
				if want == "ok" {
					last.state, last.approver = VersionApproved, approver
				}
			default:
				if rng.Intn(4) == 0 {
					if _, err := r.VoidTransaction("ws", "tx-1", VoidReasonWithdrawn, evidenceA, "author-1"); err != nil {
						t.Fatal(err)
					}
					if _, err := r.ApproveVoid("ws", "tx-1", "approver-1"); err != nil {
						t.Fatal(err)
					}
					voided = true
					continue
				}
				number := len(ref)
				author := authors[rng.Intn(2)]
				_, err := r.WithdrawVersion("ws", "tx-1", number, author)
				last := &ref[number-1]
				want := "ok"
				if number == 1 {
					want = "invalid"
				} else if !(last.state == VersionWithdrawn && last.author == author) && (last.state != VersionPending || last.author != author) {
					want = "rejected"
				}
				outcomes["withdraw "+want]++
				if kind(err) != want {
					t.Fatalf("round %d step %d withdraw: %v want %s", round, step, err, want)
				}
				if want == "ok" {
					last.state = VersionWithdrawn
				}
			}
		}
		for index := 0; index < 60; index++ {
			month := monthAt(index)
			v, err := r.Terms("ws", "tx-1", month)
			if err != nil {
				t.Fatal(err)
			}
			number, in := 1, ref[0]
			for at, candidate := range ref {
				if candidate.state == VersionApproved && candidate.first <= month {
					number, in = at+1, candidate
				}
			}
			state := TermActive
			if month < "2026-01" {
				state = TermNotStarted
			} else if month > in.end {
				state = TermEnded
			}
			if v.Version != number || v.End != in.end || v.State != state || v.Voided != voided {
				t.Fatalf("round %d %s: %+v want %d %s %s", round, month, v, number, in.end, state)
			}
		}
	}
	for _, key := range []string{"propose ok", "propose rejected", "approve ok", "approve rejected", "approve conflict", "withdraw ok", "withdraw rejected"} {
		if outcomes[key] < 20 {
			t.Errorf("%s reached %d times", key, outcomes[key])
		}
	}
}

func signedReference(tx Transaction, facts Facts, p PolicyTerms) (map[string]*big.Rat, *big.Rat, *big.Rat) {
	plain := Facts{Lines: append([]Line{}, facts.Lines...)}
	for index := range plain.Lines {
		plain.Lines[index].Credit = false
	}
	_, magnitude, _, _ := referenceCharge(tx, plain, p)
	out, total, charged := map[string]*big.Rat{}, new(big.Rat), new(big.Rat)
	for _, l := range facts.Lines {
		value, ex := rat(l.Charged), new(big.Rat).Set(magnitude[l.Source])
		if l.Credit {
			value, ex = value.Neg(value), ex.Neg(ex)
		}
		out[l.Source] = ex
		total.Add(total, ex)
		charged.Add(charged, value)
	}
	return out, total, charged
}

func TestRandomCreditChargesAgainstAReference(t *testing.T) {
	rng := rand.New(rand.NewSource(2133))
	table := map[string]string{"USD": "0.01", "JPY": "1", "EUR": "0.1", "BHD": "0.001", "XAU": "0.0001"}
	q, err := NewQuanta("q3", table)
	if err != nil {
		t.Fatal(err)
	}
	currencies := []string{"USD", "JPY", "EUR", "BHD", "XAU"}
	kinds := []string{KindSoftware, KindInfrastructure, KindOther}
	seen := map[string]int{}
	for round := 0; round < 1500; round++ {
		currency := currencies[rng.Intn(len(currencies))]
		if round%4 == 0 {
			currency = "USD"
		}
		tx := buyerPrivate("tx")
		tx.Type = []string{TypePublic, TypePrivate}[rng.Intn(2)]
		tx.Term.Currency = currency
		first, facts, twins, of := Facts{}, Facts{}, map[string]string{}, map[string]string{}
		count := 1 + rng.Intn(4)
		if round%4 == 0 {
			count = 4
		}
		for index := 0; index < count; index++ {
			benefit := notApplied()
			if rng.Intn(3) == 0 {
				benefit = applied(randomAmount(rng))
			}
			mode, amount := rng.Intn(3), randomAmount(rng)
			switch {
			case round%4 == 0 && mode == 2:
				amount = fmt.Sprintf("0.0%d0", 1+rng.Intn(3))
			case round%4 == 0:
				amount, mode = fmt.Sprintf("0.0%d%d", 1+rng.Intn(2), 5+rng.Intn(5)), 0
			case rng.Intn(4) == 0:
				amount = fmt.Sprintf("0.0%d%d", rng.Intn(3), 1+rng.Intn(9))
			}
			l := line(fmt.Sprintf("l%d", index), kinds[rng.Intn(3)], amount, benefit)
			first.Lines = append(first.Lines, l)
			if mode != 2 || rat(amount).Sign() == 0 {
				facts.Lines = append(facts.Lines, l)
			}
			if mode == 0 || rat(amount).Sign() == 0 {
				continue
			}
			c := l
			c.Source, c.Credit, c.List = l.Source+"-r", true, ""
			if round%4 != 0 && rng.Intn(2) == 0 {
				c.Charged = new(big.Rat).Mul(rat(amount), big.NewRat(int64(1+rng.Intn(9)), 10)).FloatString(6)
			} else if mode == 1 {
				twins[l.Source] = c.Source
			}
			facts.Lines = append(facts.Lines, c)
			of[c.Source] = l.Source
		}
		rate := []string{"0", "0.1", "0.2", "0.333", "0.99999999", "0.05"}[rng.Intn(6)]
		if round%4 == 0 {
			rate = "0"
		}
		source := Excluded
		if rate != "0" && rng.Intn(2) == 0 {
			source = Included
		}
		p := terms("pol", "1", "tx", rate, kinds[:1+rng.Intn(3)], source)
		p.Quantum = []string{"1", "0.1", "0.01", "0.001", "0.0001"}[rng.Intn(5)]
		r := open(t)
		record(t, r, tx)
		statement := refundedStatement(t, r, "tx", "2026-03", first, facts, of)
		approve(t, r, p)
		c, err := ComputeCharge(statement, policyFor(t, r, "tx", "2026-03"))
		if err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		want, exactTotal, charged := signedReference(tx, facts, p)
		v := c.View()
		if exactTotal.Sign() < 0 {
			seen["negative"]++
			if v.Hold != HoldNegativeTotal || len(v.Lines) != 0 || v.Total != "" {
				t.Fatalf("round %d negative %+v", round, v)
			}
			if _, err := ViewForCustomer(c); kind(err) != "rejected" {
				t.Fatalf("round %d customer use", round)
			}
			continue
		}
		qp, rateRat := rat(p.Quantum), rat(rate)
		for _, l := range v.Lines {
			ex, value, discount := want[l.Source], rat(l.Charged), rat(l.Discount)
			if rat(l.Amount).Cmp(ex) != 0 || new(big.Rat).Sub(value, discount).Cmp(ex) != 0 || ex.Sign()*value.Sign() < 0 || discount.Sign()*value.Sign() < 0 ||
				absRat(discount).Cmp(new(big.Rat).Mul(absRat(value), rateRat)) > 0 {
				t.Fatalf("round %d P1 by sign %+v want %s", round, l, ex.RatString())
			}
			if twin, ok := twins[l.Source]; ok {
				seen["twin"]++
				if new(big.Rat).Add(ex, want[twin]).Sign() != 0 {
					t.Fatalf("round %d P3 %s", round, l.Source)
				}
			}
		}
		if rat(v.Total).Cmp(exactTotal) != 0 || rat(v.ChargedTotal).Cmp(charged) != 0 || rat(v.Margin).Cmp(new(big.Rat).Sub(exactTotal, charged)) != 0 {
			t.Fatalf("round %d totals %+v", round, v)
		}
		out, err := RoundCharge(c, q)
		if err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		rv, qc := out.View(), rat(table[currency])
		roundedTotal := new(big.Rat)
		for _, l := range facts.Lines {
			roundedTotal.Add(roundedTotal, truncated(want[l.Source], qc))
		}
		if roundedTotal.Sign() < 0 {
			seen["rounded negative"]++
			if rv.Hold != HoldNegativeTotal || len(rv.Lines) != 0 || rv.Total != "" {
				t.Fatalf("round %d rounded negative %+v", round, rv)
			}
			if _, err := ConversionLines(out); kind(err) != "rejected" {
				t.Fatalf("round %d conversion", round)
			}
			continue
		}
		total, residues := new(big.Rat), new(big.Rat)
		for _, l := range rv.Lines {
			ex, amount, residue := want[l.Source], rat(l.Amount), rat(l.Residue)
			if rat(l.Exact).Cmp(ex) != 0 || amount.Cmp(truncated(ex, qc)) != 0 || new(big.Rat).Add(amount, residue).Cmp(ex) != 0 ||
				absRat(amount).Cmp(absRat(ex)) > 0 || absRat(residue).Cmp(qc) >= 0 || residue.Sign()*ex.Sign() < 0 {
				t.Fatalf("round %d P2 by sign %+v want %s", round, l, ex.RatString())
			}
			value := rat(l.Charged)
			ideal := new(big.Rat).Sub(value, new(big.Rat).Mul(value, rateRat))
			if absRat(new(big.Rat).Sub(amount, ideal)).Cmp(new(big.Rat).Add(qc, qp)) >= 0 && absRat(new(big.Rat).Sub(amount, value)).Cmp(qc) >= 0 {
				t.Fatalf("round %d combined bound %+v", round, l)
			}
			if ex.Sign() < 0 && residue.Sign() != 0 {
				seen["credit residue"]++
			}
			total.Add(total, amount)
			residues.Add(residues, residue)
		}
		if rat(rv.Total).Cmp(total) != 0 || total.Cmp(roundedTotal) != 0 || rat(rv.Residue).Cmp(residues) != 0 || rat(rv.ExactTotal).Cmp(exactTotal) != 0 ||
			new(big.Rat).Add(total, residues).Cmp(exactTotal) != 0 || rat(rv.Margin).Cmp(new(big.Rat).Sub(total, charged)) != 0 {
			t.Fatalf("round %d rounded totals %+v", round, rv)
		}
		cv, err := ViewForCustomer(out)
		if err != nil || rat(cv.Total).Cmp(total) != 0 {
			t.Fatalf("round %d customer %v", round, err)
		}
		seen["kept"]++
	}
	for key, floor := range map[string]int{"negative": 150, "rounded negative": 20, "twin": 300, "credit residue": 100, "kept": 500} {
		if seen[key] < floor {
			t.Errorf("%s reached %d times", key, seen[key])
		}
	}
}

func TestRandomRefundsAgainstAReference(t *testing.T) {
	rng := rand.New(rand.NewSource(2134))
	seen := map[string]int{}
	for round := 0; round < 200; round++ {
		r := refundSetup(t)
		charged := map[string]*big.Rat{"sw-1": rat("800"), "infra-1": rat("200")}
		refunded := map[string]*big.Rat{"sw-1": new(big.Rat), "infra-1": new(big.Rat)}
		type accepted struct{ source, original, amount string }
		kept := []accepted{}
		for step := 0; step < 6; step++ {
			original := []string{"sw-1", "infra-1"}[rng.Intn(2)]
			amount := randomAmount(rng)
			if rng.Intn(2) == 0 {
				amount = new(big.Rat).Sub(charged[original], refunded[original]).FloatString(8)
			}
			source := fmt.Sprintf("refund-%d", rng.Intn(5))
			_, err := r.RecordEvent("ws", refundOf(fmt.Sprintf("e%d", step), source, original, amount))
			sum := new(big.Rat).Add(refunded[original], rat(amount))
			reused := false
			for _, a := range kept {
				reused = reused || a.source == source
			}
			want := "ok"
			switch {
			case rat(amount).Sign() == 0:
				want = "invalid"
			case reused:
				want = "rejected"
			case sum.Cmp(charged[original]) > 0:
				want = "rejected"
			}
			if kind(err) != want {
				t.Fatalf("round %d step %d %s %s: %v want %s", round, step, original, amount, err, want)
			}
			seen[want]++
			if want == "ok" {
				refunded[original] = sum
				kept = append(kept, accepted{source, original, amount})
			}
		}
		for original, total := range refunded {
			if total.Cmp(charged[original]) > 0 {
				t.Fatalf("round %d refunds exceed %s", round, original)
			}
		}
		facts := exampleFacts()
		facts.Recognitions = nil
		applied := map[string]bool{}
		for _, a := range kept {
			if rng.Intn(2) == 0 {
				continue
			}
			base, _ := lineOf(exampleFacts(), a.original)
			l := base
			l.Source, l.Charged, l.Credit, l.List = a.source, a.amount, true, ""
			facts.Lines = append(facts.Lines, l)
			applied[a.source] = true
		}
		write(t, r, "tx-1", "2026-03", 2, facts)
		sealed(t, r, "tx-1", "2026-03", 2)
		tasks, err := r.Tasks("ws", TaskFilter{Kind: EventRefund})
		if err != nil || len(tasks) != len(kept) {
			t.Fatalf("round %d tasks %v", round, err)
		}
		open := 0
		for _, task := range tasks {
			want := TaskOpen
			if applied[task.Source] {
				want = TaskResolved
			}
			if task.State != want {
				t.Fatalf("round %d task %+v", round, task)
			}
			if want == TaskOpen {
				open++
			}
		}
		holds, _ := r.EventHolds("ws", "tx-1", "2026-03")
		if (open > 0) != (len(holds) == 1) {
			t.Fatalf("round %d holds %v with %d open", round, holds, open)
		}
		seen[fmt.Sprintf("open %t", open > 0)]++
	}
	for _, key := range []string{"ok", "rejected", "open true", "open false"} {
		if seen[key] < 20 {
			t.Errorf("%s reached %d times", key, seen[key])
		}
	}
}

type refFee struct {
	f    FeeSchedule
	last string
}

func refSpecificity(f FeeSchedule) int {
	score := 0
	if f.Agreement != FeeAny {
		score += 4
	}
	if f.Product != FeeAny {
		score += 2
	}
	if f.Region != FeeAny {
		score++
	}
	return score
}

func TestRandomFeeSchedulesAgainstAReference(t *testing.T) {
	rng := rand.New(rand.NewSource(2134))
	pick := func(options ...string) string { return options[rng.Intn(len(options))] }
	seen := map[string]int{}
	for round := 0; round < 1000; round++ {
		r := feeRegistry(t)
		tx := deal("tx-1", RoleReseller, ChannelMarketplace, TypePrivate, CollectorMSP)
		region := map[string]string{}
		if rng.Intn(2) == 0 {
			v := nextVersion(tx, 2, monthAt(12+rng.Intn(12)))
			v.Region = pick("eu", "us")
			approveVersion(t, r, v)
			for index := 0; index < 12; index++ {
				if month := monthAt(12 + index); month >= v.First {
					region[month] = v.Region
				}
			}
		}
		approved := []*refFee{}
		for index := 0; index < 6+rng.Intn(8); index++ {
			first, last := 12+rng.Intn(12), 12+rng.Intn(12)
			if first > last {
				first, last = last, first
			}
			f := FeeSchedule{ID: pick("a", "b", "c"), Version: fmt.Sprintf("v%d", index), Provider: "aws", Agreement: pick(FeeAny, "agr-1", "agr-2"),
				Product: pick(FeeAny, "prod-1"), Channel: pick(ChannelMarketplace, ChannelMarketplace, ChannelDirect), Region: pick(FeeAny, FeeAny, "eu", "us"),
				First: monthAt(first), Last: monthAt(last), Rate: new(big.Rat).SetFrac64(rng.Int63n(100000000), 100000000).FloatString(8),
				Fixed: new(big.Rat).SetFrac64(rng.Int63n(100000), 100).FloatString(2), Currency: pick("USD", "USD", "USD", "EUR"), Evidence: evidenceA}
			if _, err := r.ProposeFee("ws", f, "author-1"); err != nil {
				t.Fatalf("round %d propose: %v", round, err)
			}
			_, err := r.ApproveFee("ws", f.ID, f.Version, "approver-1")
			want, superseded := "ok", []*refFee{}
			for _, other := range approved {
				o := other.f
				if o.Provider != f.Provider || o.Agreement != f.Agreement || o.Product != f.Product || o.Channel != f.Channel || o.Region != f.Region ||
					o.Currency != f.Currency || o.First > f.Last || f.First > other.last {
					continue
				}
				if o.ID != f.ID || o.First >= f.First || f.Last < other.last {
					want = "rejected"
				}
				superseded = append(superseded, other)
			}
			if kind(err) != want {
				t.Fatalf("round %d approve %+v: %v want %s", round, f, err, want)
			}
			seen[want]++
			if want == "ok" {
				for _, other := range superseded {
					other.last = monthBefore(f.First)
					seen["superseded"]++
				}
				approved = append(approved, &refFee{f: f, last: f.Last})
			}
		}
		for index := 0; index < 12; index++ {
			month := monthAt(12 + index)
			grossRat := rat(randomAmount(rng))
			if rng.Intn(2) == 0 {
				grossRat.Neg(grossRat)
			}
			gross := grossRat.FloatString(4)
			got, err := r.ExpectedFee("ws", "tx-1", month, "USD", gross)
			if err != nil {
				t.Fatalf("round %d expected: %v", round, err)
			}
			var best *refFee
			ties := 0
			for _, c := range approved {
				f, reg := c.f, region[month]
				if f.Channel != ChannelMarketplace || f.Currency != "USD" || month < f.First || month > c.last ||
					f.Agreement != FeeAny && f.Agreement != "agr-1" || f.Product != FeeAny && f.Product != "prod-1" || f.Region != FeeAny && f.Region != reg {
					continue
				}
				switch {
				case best == nil || refSpecificity(f) > refSpecificity(best.f):
					best, ties = c, 0
				case refSpecificity(f) == refSpecificity(best.f):
					ties++
				}
			}
			if ties != 0 {
				t.Fatalf("round %d: equally specific schedules both apply in %s", round, month)
			}
			if best == nil {
				seen["missing"]++
				if !reflect.DeepEqual(got.Findings, []string{FindingFeeScheduleMissing}) || got.Expected != "" {
					t.Fatalf("round %d %s missing: %+v", round, month, got)
				}
				continue
			}
			share := truncated(new(big.Rat).Mul(grossRat, rat(best.f.Rate)), rat("0.01"))
			want := new(big.Rat).Add(share, rat(best.f.Fixed))
			if grossRat.Sign() < 0 {
				want = new(big.Rat).Sub(share, rat(best.f.Fixed))
				seen["negative"]++
			}
			if got.Schedule != best.f.ID || got.Version != best.f.Version || rat(got.Expected).Cmp(want) != 0 || len(got.Findings) != 0 ||
				absRat(new(big.Rat).Sub(want, new(big.Rat).Add(new(big.Rat).Mul(grossRat, rat(best.f.Rate)), new(big.Rat).Mul(big.NewRat(int64(grossRat.Sign()), 1), rat(best.f.Fixed))))).Cmp(rat("0.01")) >= 0 {
				t.Fatalf("round %d %s: %+v want %s/%s %s", round, month, got, best.f.ID, best.f.Version, want.RatString())
			}
			seen[fmt.Sprintf("specificity %d", refSpecificity(best.f))]++
			if index == 0 && grossRat.Sign() > 0 {
				reported := new(big.Rat).Set(want)
				differs := rng.Intn(2) == 0
				if differs {
					reported.Add(reported, rat(pick("0.01", "-0.01", "0.00000001")))
				}
				if reported.Sign() < 0 {
					continue
				}
				net := new(big.Rat).Sub(grossRat, reported)
				f := SettlementFacts{Month: month, State: SettlementReported, Currency: "USD", Gross: gross, Fee: reported.FloatString(8), Refund: "0", Tax: "0", Hold: "0", Net: net.FloatString(8), Report: "rep"}
				if _, err := r.RecordSettlement("ws", "tx-1", "s1", 1, f); err != nil {
					t.Fatalf("round %d settlement: %v", round, err)
				}
				c, err := r.CheckFee("ws", "tx-1", "s1")
				if err != nil || (len(c.Findings) == 1 && c.Findings[0] == FindingFeeDiffers) != differs || len(c.Findings) > 1 || c.Expectation.Expected != got.Expected {
					t.Fatalf("round %d P10: %+v %v differs %t", round, c, err, differs)
				}
				seen[fmt.Sprintf("differs %t", differs)]++
			}
		}
	}
	for key, floor := range map[string]int{"ok": 500, "rejected": 100, "superseded": 30, "missing": 200, "negative": 300, "specificity 0": 50, "specificity 4": 50, "specificity 7": 20, "differs true": 20, "differs false": 20} {
		if seen[key] < floor {
			t.Errorf("%s reached %d times", key, seen[key])
		}
	}
}

func TestRandomSettlementsAndReversalsAgainstAReference(t *testing.T) {
	rng := rand.New(rand.NewSource(2135))
	seen := map[string]int{}
	for round := 0; round < 400; round++ {
		r := settlementRegistry(t)
		figures := make([]*big.Rat, 5)
		for index := range figures {
			figures[index] = rat(randomAmount(rng))
			if rng.Intn(3) == 0 {
				figures[index] = new(big.Rat)
			}
		}
		net := new(big.Rat).Set(figures[0])
		for _, part := range figures[1:] {
			net.Sub(net, part)
		}
		preserved := rng.Intn(4) != 0
		if !preserved {
			net.Add(net, rat("0.0001"))
		}
		text := func(value *big.Rat) string { return value.FloatString(4) }
		f := SettlementFacts{State: []string{SettlementExpected, SettlementReported, SettlementPaid}[rng.Intn(3)], Currency: "USD", Gross: text(figures[0]), Fee: text(figures[1]),
			Refund: text(figures[2]), Tax: text(figures[3]), Hold: text(figures[4]), Net: text(net)}
		if rng.Intn(2) == 0 {
			f.Kind = KindSettlement
		}
		if rng.Intn(2) == 0 {
			f.Month = "2026-03"
		}
		receivedOK := true
		if f.State != SettlementExpected {
			f.Report = "rep"
		}
		if f.State == SettlementPaid {
			f.Payout, f.Received = "pay", text(absRat(net))
			receivedOK = net.Sign() >= 0
		}
		v, err := r.RecordSettlement("ws", "tx-1", "s1", 1, f)
		if f.State == SettlementPaid && net.Sign() < 0 {
			if kind(err) != "rejected" {
				t.Fatalf("round %d negative paid: %v", round, err)
			}
			seen["negative paid"]++
			continue
		}
		if err != nil {
			t.Fatalf("round %d: %v %+v", round, err, f)
		}
		wantJudged := JudgedHeld
		if preserved && receivedOK {
			wantJudged = JudgedConsistent
		}
		label := "marketplace_settlement_v1"
		if f.Month != "" || net.Sign() < 0 {
			label = "marketplace_settlement_v2"
		}
		fields := []string{label, "ws", "tx-1", "aws", "agr-1", "s1", "1", f.State, "USD", v.Facts.Gross, v.Facts.Fee, v.Facts.Refund, v.Facts.Tax, v.Facts.Hold, v.Facts.Net, f.Report, f.Payout, v.Facts.Received}
		if label == "marketplace_settlement_v2" {
			fields = append(fields, "", f.Month, "", "0")
		}
		if v.Judged != wantJudged || v.Received || (len(v.Findings) == 1) != (f.State == SettlementPaid) || v.Digest != printed(fields...) ||
			(v.Disposition == DispositionOpen) != (net.Sign() < 0) {
			t.Fatalf("round %d: %+v want %s", round, v, wantJudged)
		}
		seen[label+" "+wantJudged]++
		plain := f
		plain.Kind = ""
		if again, err := r.RecordSettlement("ws", "tx-1", "s1", 1, plain); err != nil || again.Digest != v.Digest {
			t.Fatalf("round %d kind form: %v", round, err)
		}
		reversal := negated(v.Facts, "s1", 1)
		reversal.State, reversal.Report, reversal.Payout, reversal.Received = SettlementReported, "rep-r", "", ""
		if rng.Intn(3) == 0 {
			index := rng.Intn(6)
			targets := []*string{&reversal.Gross, &reversal.Fee, &reversal.Refund, &reversal.Tax, &reversal.Hold, &reversal.Net}
			*targets[index] = text(new(big.Rat).Add(rat(*targets[index]), rat(pick(rng, "0.0001", "-0.0001", "1"))))
			if _, err := r.RecordSettlement("ws", "tx-1", "r1", 1, reversal); kind(err) != "invalid" {
				t.Fatalf("round %d mismatch %d: %v", round, index, err)
			}
			seen["mismatch"]++
			continue
		}
		back, err := r.RecordSettlement("ws", "tx-1", "r1", 1, reversal)
		if err != nil || back.Judged != v.Judged && f.State != SettlementPaid {
			t.Fatalf("round %d reversal: %v %+v", round, err, back)
		}
		for index, pair := range [][2]string{{v.Facts.Gross, back.Facts.Gross}, {v.Facts.Fee, back.Facts.Fee}, {v.Facts.Refund, back.Facts.Refund},
			{v.Facts.Tax, back.Facts.Tax}, {v.Facts.Hold, back.Facts.Hold}, {v.Facts.Net, back.Facts.Net}} {
			if new(big.Rat).Add(rat(pair[0]), rat(pair[1])).Sign() != 0 {
				t.Fatalf("round %d P5 figure %d: %v", round, index, pair)
			}
		}
		if (back.Disposition == DispositionOpen) != (net.Sign() > 0) {
			t.Fatalf("round %d reversal disposition %+v", round, back)
		}
		seen["reversal"]++
	}
	for key, floor := range map[string]int{"negative paid": 20, "mismatch": 50, "reversal": 100, "marketplace_settlement_v1 consistent": 10, "marketplace_settlement_v2 consistent": 50,
		"marketplace_settlement_v2 held": 20} {
		if seen[key] < floor {
			t.Errorf("%s reached %d times", key, seen[key])
		}
	}
}

func pick(rng *rand.Rand, options ...string) string { return options[rng.Intn(len(options))] }

func TestRandomPayoutsAgainstAReference(t *testing.T) {
	rng := rand.New(rand.NewSource(2136))
	seen := map[string]int{}
	text := func(value *big.Rat) string { return value.FloatString(4) }
	for round := 0; round < 300; round++ {
		r := settlementRegistry(t)
		reference := new(big.Rat)
		members, clawbacks := []PayoutEntry{}, []PayoutEntry{}
		for index := 0; index < 1+rng.Intn(4); index++ {
			net := new(big.Rat).Add(rat(randomAmount(rng)), rat("0.0001"))
			fee := rat(randomAmount(rng))
			id := fmt.Sprintf("m%d", index)
			recordSettlement(t, r, id, 1, paidFacts(text(new(big.Rat).Add(net, fee)), text(fee), text(net), "pay"))
			members = append(members, entry(id, 1, text(net)))
			reference.Add(reference, net)
		}
		for index := 0; index < rng.Intn(4); index++ {
			owed := new(big.Rat).Add(rat(randomAmount(rng)), rat("0.0001"))
			gross := rat(randomAmount(rng))
			id := fmt.Sprintf("c%d", index)
			recordSettlement(t, r, id, 1, reportedFacts(text(gross), text(new(big.Rat).Add(gross, owed)), text(new(big.Rat).Neg(owed))))
			clawbacks = append(clawbacks, entry(id, 1, text(owed)))
			reference.Sub(reference, owed)
		}
		amount := new(big.Rat).Set(reference)
		if rng.Intn(3) == 0 {
			amount.Add(amount, rat(pick(rng, "0.0001", "-0.0001", "1", "-1")))
		}
		if amount.Sign() < 0 {
			amount.SetInt64(0)
		}
		differs := amount.Cmp(reference) != 0
		if rng.Intn(4) == 0 {
			bad := append([]PayoutEntry{}, members...)
			index := rng.Intn(len(bad))
			bad[index].Amount = text(new(big.Rat).Add(rat(bad[index].Amount), rat(pick(rng, "0.0001", "1"))))
			if _, err := r.RecordPayout("ws", payout("pay", text(amount), bad, clawbacks)); kind(err) != "invalid" {
				t.Fatalf("round %d mismatched member: %v", round, err)
			}
			seen["mismatch"]++
		}
		rng.Shuffle(len(members), func(a, b int) { members[a], members[b] = members[b], members[a] })
		v, err := r.RecordPayout("ws", payout("pay", text(amount), members, clawbacks))
		if err != nil || rat(v.Expected).Cmp(reference) != 0 || (v.Judged == JudgedHeld) != differs || (len(v.Findings) == 1) != differs {
			t.Fatalf("round %d: %v %+v want %s", round, err, v, reference.FloatString(8))
		}
		for _, e := range v.Payout.Members {
			if s := view(t, r, e.Settlement); s.Received == differs {
				t.Fatalf("round %d member %s: %+v", round, e.Settlement, s)
			}
		}
		for _, e := range v.Payout.Clawbacks {
			if s := view(t, r, e.Settlement); (s.Disposition == DispositionOffset) == differs {
				t.Fatalf("round %d clawback %s: %+v", round, e.Settlement, s)
			}
		}
		if differs {
			seen["differs"]++
		} else {
			seen["consistent"]++
		}
		if reference.Sign() < 0 {
			seen["negative"]++
		}
		if len(clawbacks) > 0 {
			seen["clawbacks"]++
		}
	}
	for key, floor := range map[string]int{"differs": 60, "consistent": 120, "mismatch": 40, "clawbacks": 150, "negative": 10} {
		if seen[key] < floor {
			t.Errorf("%s reached %d times", key, seen[key])
		}
	}
}
