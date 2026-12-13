package server

import (
	"math/big"
	"math/rand"
	"net/http"
	"strconv"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

func fxRat(t *testing.T, text string) *big.Rat {
	t.Helper()
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		t.Fatalf("not a number %q", text)
	}
	return value
}

func TestV10ConversionRoundingKeepsLinesGroupsAndSignsTogether(t *testing.T) {
	v := fxV10World(t, "1350.37")
	v.release(t, "snap-dec")
	in := v.captured(t, "c-dec").Envelope.Input
	store := &v.s.chargeProducer.candidates
	random := rand.New(rand.NewSource(528))
	kinds := []string{rating.Rated, rating.PassedAtCost, rating.DiscountCharge, rating.FlatCharge}
	quantum := big.NewRat(1, 1)
	for round := range 300 {
		count := 1 + random.Intn(40)
		result := rating.Result{Currency: "USD"}
		total := new(big.Rat)
		for index := range count {
			cents := random.Int63n(1000001) - 500000
			kind := kinds[random.Intn(len(kinds))]
			if kind == rating.DiscountCharge && cents > 0 {
				cents = -cents
			}
			amount := new(big.Rat).SetFrac64(cents, 100)
			total.Add(total, amount)
			result.Charges = append(result.Charges, rating.Charge{Rule: "r" + strconv.Itoa(index), Kind: kind, Line: "l" + strconv.Itoa(index), Amount: amount.FloatString(2)})
		}
		result.Total = total.FloatString(2)
		converted, err := store.fx.convert(in, result)
		if err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		group := converted.Charges.Groups[0]
		amounts, fees, sum := new(big.Rat), new(big.Rat), new(big.Rat)
		for index, line := range converted.Charges.Lines {
			amount, fee, lineTotal := fxRat(t, line.Amount), fxRat(t, line.Fee), fxRat(t, line.Total)
			if new(big.Rat).Add(amount, fee).Cmp(lineTotal) != 0 {
				t.Fatalf("round %d line %d: %s + %s != %s", round, index, line.Amount, line.Fee, line.Total)
			}
			source := fxRat(t, result.Charges[index].Amount)
			if source.Sign() != 0 && amount.Sign() != 0 && source.Sign() != amount.Sign() {
				t.Fatalf("round %d line %d: %s converted to %s", round, index, result.Charges[index].Amount, line.Amount)
			}
			amounts.Add(amounts, amount)
			fees.Add(fees, fee)
			sum.Add(sum, lineTotal)
		}
		if amounts.Cmp(fxRat(t, group.Amounts)) != 0 || fees.Cmp(fxRat(t, group.Fees)) != 0 || sum.Cmp(fxRat(t, group.Total)) != 0 || group.Total != converted.Total {
			t.Fatalf("round %d: group %+v differs from its lines", round, group)
		}
		bound := new(big.Rat).Mul(quantum, big.NewRat(int64(count), 1))
		for name, difference := range map[string]string{"amount": group.AmountDifference, "fee": group.FeeDifference} {
			if new(big.Rat).Abs(fxRat(t, difference)).Cmp(bound) > 0 {
				t.Fatalf("round %d: the %s difference %s exceeds %d quanta", round, name, difference, count)
			}
		}
	}
}

func TestAThousandLineConvertedV10CandidateFitsOrRefusesWhole(t *testing.T) {
	costs := make([]string, 1000)
	for index := range costs {
		costs[index] = strconv.Itoa(1 + index%97)
	}
	v := fxV10World(t, "1350.37", costs...)
	v.release(t, "snap-dec")
	got := v.take("c-big")
	if got.status != http.StatusOK {
		if got.status != http.StatusUnprocessableEntity || got.body["code"] != string(commands.PrerequisiteFailed) {
			t.Fatalf("a refused thousand-line capture: %s", got.raw)
		}
		store := &v.s.chargeProducer.candidates
		store.mu.Lock()
		_, kept := store.records[[2]string{SampleWorkspace, "c-big"}]
		store.mu.Unlock()
		if kept {
			t.Fatal("a refused thousand-line capture left a record")
		}
		t.Logf("a thousand-line converted v10 capture refuses: %s", got.raw)
		return
	}
	record := v.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "c-big"}]
	candidate := v.candidate(t, "c-big")
	if len(candidate.Envelope.Input.Lines) != 1000 || candidate.Envelope.FXResult == nil || len(candidate.Envelope.FXResult.Charges.Lines) != len(candidate.Envelope.Result.Charges) || len(record.envelope) > candidateBytes {
		t.Fatalf("a thousand-line converted v10 candidate: %d lines, %d bytes", len(candidate.Envelope.Input.Lines), len(record.envelope))
	}
	t.Logf("a thousand-line converted v10 envelope is %d bytes", len(record.envelope))
}

func TestTheLinkIndexIsPresentWithoutAJournalAndCopiesItsFacts(t *testing.T) {
	var none *chargeLinkIndex
	none.add(pricingpolicy.BindingLink{Scope: usdScope(), Run: "r"})
	none.reset(nil)
	if facts := none.of(usdScope()); len(facts) != 0 {
		t.Fatalf("a nil index %+v", facts)
	}
	index := newChargeLinkIndex()
	if facts := index.of(usdScope()); len(facts) != 0 {
		t.Fatalf("a new index %+v", facts)
	}
	index.add(pricingpolicy.BindingLink{Scope: usdScope(), Run: "r", From: pricingDay("2026-12-01"), To: pricingDay("2027-01-01")})
	facts := index.of(usdScope())
	facts[0].Run = "changed"
	if again := index.of(usdScope()); len(again) != 1 || again[0].Run != "r" {
		t.Fatalf("the index handed out its own slice %+v", again)
	}
	f := setup(t, SeedSample).ready()
	if f.s.chargeProducer.linkIndex == nil {
		t.Fatal("a server without links has no index")
	}
	if facts := f.s.chargeProducer.linkIndex.of(usdScope()); len(facts) != 0 {
		t.Fatalf("a fresh server index %+v", facts)
	}
}
