package marketplace

import (
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/exact"
)

func testQuanta(t testing.TB) Quanta {
	t.Helper()
	q, err := ParseQuanta("q1", DefaultCurrencyQuanta)
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func chargeIn(t testing.TB, currency string, lines []Line, p PolicyTerms) Charge {
	t.Helper()
	r := open(t)
	tx := buyerPrivate("tx-1")
	tx.Term.Currency = currency
	record(t, r, tx)
	write(t, r, "tx-1", "2026-03", 1, Facts{Lines: lines})
	s := sealed(t, r, "tx-1", "2026-03", 1)
	approve(t, r, p)
	c, err := ComputeCharge(s, policyFor(t, r, "tx-1", "2026-03"))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func rounded(t testing.TB, c Charge, q Quanta) ChargeView {
	t.Helper()
	out, err := RoundCharge(c, q)
	if err != nil {
		t.Fatalf("round: %v", err)
	}
	return out.View()
}

func TestQuantaForms(t *testing.T) {
	q := testQuanta(t)
	if q.Version() != "q1" || q.Text() != DefaultCurrencyQuanta {
		t.Fatalf("%s %s", q.Version(), q.Text())
	}
	if quantum, ok := q.Quantum("KRW"); !ok || quantum != "1" {
		t.Fatal("KRW")
	}
	if _, ok := q.Quantum("CHF"); ok {
		t.Fatal("CHF")
	}
	if !strings.Contains(readSource("../../apps/api/server/fxsettings.go"), `FXDefaultQuanta         = "`+DefaultCurrencyQuanta+`"`) {
		t.Fatal("the default differs from the FX default")
	}
	many := []string{}
	for index := 0; index < maxQuantaCurrencies+1; index++ {
		many = append(many, string(rune('A'+index/26%26))+string(rune('A'+index%26))+"X:1")
	}
	for name, text := range map[string]string{
		"empty": "", "no colon": "USD", "lower": "usd:0.01", "long code": "USDX:0.01", "bad quantum": "USD:0.05", "scale five": "USD:0.00001",
		"duplicate": "USD:0.01,USD:0.01", "trailing comma": "USD:0.01,", "too many": strings.Join(many, ","), "space": "USD: 0.01",
	} {
		if _, err := ParseQuanta("q1", text); kind(err) != "invalid" {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, version := range map[string]string{"empty": "", "space": "q 1", "long": strings.Repeat("v", 129)} {
		if _, err := ParseQuanta(version, "USD:0.01"); kind(err) != "invalid" {
			t.Errorf("version %s: %v", name, err)
		}
	}
	if _, err := NewQuanta("q1", nil); kind(err) != "invalid" {
		t.Fatal("empty table")
	}
	table := map[string]string{"USD": "0.01"}
	made, _ := NewQuanta("q1", table)
	table["USD"] = "1"
	if quantum, _ := made.Quantum("USD"); quantum != "0.01" {
		t.Fatal("the table is shared")
	}
	if max, err := ParseQuanta("q1", strings.Join(many[:maxQuantaCurrencies], ",")); err != nil || len(max.Text()) == 0 {
		t.Fatalf("at the bound: %v", err)
	}
}

func TestTheRegistryHoldsOneQuantaVersion(t *testing.T) {
	clock := &testClock{now: start}
	r, err := NewRegistry(testProfile(t), testLimits(), clock.read, WithQuanta(testQuanta(t)))
	if err != nil {
		t.Fatal(err)
	}
	if q, err := r.Quanta(); err != nil || q.Version() != "q1" {
		t.Fatalf("%v", err)
	}
	if _, err := open(t).Quanta(); kind(err) != "not_found" {
		t.Fatalf("without quanta: %v", err)
	}
	for name, options := range map[string][]Option{
		"twice": {WithQuanta(testQuanta(t)), WithQuanta(testQuanta(t))}, "unmade": {WithQuanta(Quanta{})}, "nil": {nil},
	} {
		if _, err := NewRegistry(testProfile(t), testLimits(), clock.read, options...); kind(err) != "invalid" {
			t.Errorf("%s: %v", name, err)
		}
	}
	withQ, _ := NewRegistry(testProfile(t), testLimits(), clock.read, WithQuanta(testQuanta(t)))
	plain := open(t)
	views := []ChargeView{}
	for _, reg := range []*Registry{withQ, plain} {
		record(t, reg, buyerPrivate("tx-1"))
		write(t, reg, "tx-1", "2026-03", 1, exampleFacts())
		s := sealed(t, reg, "tx-1", "2026-03", 1)
		approve(t, reg, terms("pol", "1", "tx-1", "0.2", []string{KindSoftware}, Excluded))
		views = append(views, compute(t, s, policyFor(t, reg, "tx-1", "2026-03")))
	}
	if views[0].Digest != views[1].Digest || views[0].Label != ChargeLabel {
		t.Fatal("quanta changed a v1 charge")
	}
}

func TestTheSourceExampleRoundedInUSD(t *testing.T) {
	r, s := example(t)
	approve(t, r, terms("pol", "1", "tx-1", "0.2", []string{KindSoftware, KindInfrastructure}, Excluded))
	c, _ := ComputeCharge(s, policyFor(t, r, "tx-1", "2026-03"))
	v := rounded(t, c, testQuanta(t))
	got := []string{}
	for _, l := range v.Lines {
		got = append(got, l.Source+"="+l.Exact+">"+l.Amount+"+"+l.Residue)
	}
	if strings.Join(got, " ") != "infra-1=160>160+0 sw-1=800>800+0" || v.Total != "960" || v.ExactTotal != "960" || v.Residue != "0" ||
		v.ChargedTotal != "1000" || v.Margin != "-40" || v.Currency != "USD" || v.Quantum != "0.01" || v.QuantaVersion != "q1" || v.Label != ChargeLabelV2 {
		t.Fatalf("%+v", v)
	}
	cv, err := ViewForCustomer(mustRound(t, c))
	if err != nil || cv.Total != "960" || cv.Lines[0].Amount != "160" || cv.Digest != v.Digest {
		t.Fatalf("customer %+v %v", cv, err)
	}
	q := open(t)
	record(t, q, buyerPrivate("tx-1"))
	write(t, q, "tx-1", "2026-03", 1, exampleFacts())
	s2 := sealed(t, q, "tx-1", "2026-03", 1)
	approve(t, q, terms("pol", "1", "tx-1", "0", []string{KindSoftware}, Excluded))
	c2, _ := ComputeCharge(s2, policyFor(t, q, "tx-1", "2026-03"))
	v2 := rounded(t, c2, testQuanta(t))
	if v2.Lines[0].Amount != "200" || v2.Lines[1].Amount != "800" || v2.Residue != "0" {
		t.Fatalf("800 and 200: %+v", v2.Lines)
	}
}

func mustRound(t testing.TB, c Charge) Charge {
	t.Helper()
	out, err := RoundCharge(c, testQuanta(t))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestALineRoundsOnceTowardZero(t *testing.T) {
	none := terms("pol", "1", "tx-1", "0", []string{KindInfrastructure}, Excluded)
	usd := rounded(t, chargeIn(t, "USD", []Line{line("a", KindInfrastructure, "10.005", notApplied()), line("b", KindInfrastructure, "0.009", notApplied())}, none), testQuanta(t))
	if usd.Lines[0].Amount != "10" || usd.Lines[0].Residue != "0.005" || usd.Lines[1].Amount != "0" || usd.Lines[1].Residue != "0.009" ||
		usd.Total != "10" || usd.ExactTotal != "10.014" || usd.Residue != "0.014" {
		t.Fatalf("USD %+v", usd)
	}
	krw := rounded(t, chargeIn(t, "KRW", []Line{line("a", KindInfrastructure, "1234.99", notApplied()), line("b", KindInfrastructure, "7", notApplied())}, none), testQuanta(t))
	if krw.Lines[0].Amount != "1234" || krw.Lines[0].Residue != "0.99" || krw.Lines[1].Amount != "7" || krw.Lines[1].Residue != "0" || krw.Total != "1241" || krw.Quantum != "1" {
		t.Fatalf("KRW %+v", krw)
	}
	twenty := terms("pol", "1", "tx-1", "0.333", []string{KindInfrastructure}, Excluded)
	twenty.Quantum = "0.0001"
	d := rounded(t, chargeIn(t, "USD", []Line{line("a", KindInfrastructure, "10.01", notApplied())}, twenty), testQuanta(t))
	if d.Lines[0].Discount != "3.3333" || d.Lines[0].Exact != "6.6767" || d.Lines[0].Amount != "6.67" || d.Lines[0].Residue != "0.0067" {
		t.Fatalf("discount then amount %+v", d.Lines[0])
	}
	c := chargeIn(t, "USD", []Line{line("a", KindInfrastructure, "1", notApplied())}, none)
	twice, _ := RoundCharge(c, testQuanta(t))
	if _, err := RoundCharge(twice, testQuanta(t)); kind(err) != "invalid" {
		t.Fatalf("rounded twice: %v", err)
	}
	if _, err := RoundCharge(Charge{}, testQuanta(t)); kind(err) != "invalid" {
		t.Fatal("unmade charge")
	}
	if _, err := RoundCharge(c, Quanta{}); kind(err) != "invalid" {
		t.Fatal("unmade quanta")
	}
	broken := c
	broken.exact = nil
	if _, err := RoundCharge(broken, testQuanta(t)); kind(err) != "invalid" {
		t.Fatal("lines without values")
	}
	shifted := c
	shifted.total = shifted.total.Plus(shifted.total)
	if _, err := RoundCharge(shifted, testQuanta(t)); kind(err) != "self_check" {
		t.Fatalf("a total that is not the sum: %v", err)
	}
}

func TestAnUnknownCurrencyHoldsAndAHoldStaysHeld(t *testing.T) {
	c := chargeIn(t, "CHF", []Line{line("a", KindInfrastructure, "5", notApplied())}, terms("pol", "1", "tx-1", "0", []string{KindInfrastructure}, Excluded))
	held := mustRound(t, c)
	v := held.View()
	if v.Hold != HoldCurrencyQuantumUnknown || len(v.Lines) != 0 || len(v.Recognitions) != 0 || v.Total != "" || v.ChargedTotal != "" || v.Margin != "" ||
		v.ExactTotal != "" || v.Residue != "" || v.Quantum != "" || v.Currency != "CHF" || v.Label != ChargeLabelV2 || v.Digest == "" {
		t.Fatalf("%+v", v)
	}
	if _, err := ViewForCustomer(held); kind(err) != "rejected" {
		t.Fatal("customer view of a held charge")
	}
	if _, err := ConversionLines(held); kind(err) != "rejected" {
		t.Fatal("conversion of a held charge")
	}
	r := open(t)
	record(t, r, deal("tx-1", RoleSeller, ChannelMarketplace, TypePublic, CollectorMarketplace))
	write(t, r, "tx-1", "2026-03", 1, Facts{Lines: []Line{line("a", KindSoftware, "5", notApplied())}})
	s := sealed(t, r, "tx-1", "2026-03", 1)
	approve(t, r, terms("pol", "1", "tx-1", "0", []string{KindSoftware}, Excluded))
	sc, _ := ComputeCharge(s, policyFor(t, r, "tx-1", "2026-03"))
	sv := mustRound(t, sc).View()
	if sv.Hold != HoldSellerTransaction || sv.Label != ChargeLabelV2 || len(sv.Lines) != 0 || sv.Quantum != "" {
		t.Fatalf("%+v", sv)
	}
	if _, err := RoundCharge(mustRound(t, sc), testQuanta(t)); kind(err) != "invalid" {
		t.Fatalf("a held charge rounded twice: %v", err)
	}
	w := open(t)
	sellerCHF := deal("tx-1", RoleSeller, ChannelMarketplace, TypePublic, CollectorMarketplace)
	sellerCHF.Term.Currency = "CHF"
	record(t, w, sellerCHF)
	write(t, w, "tx-1", "2026-03", 1, Facts{Lines: []Line{line("a", KindSoftware, "5", notApplied())}})
	ws := sealed(t, w, "tx-1", "2026-03", 1)
	approve(t, w, terms("pol", "1", "tx-1", "0", []string{KindSoftware}, Excluded))
	wc, _ := ComputeCharge(ws, policyFor(t, w, "tx-1", "2026-03"))
	if v := mustRound(t, wc).View(); v.Hold != HoldSellerTransaction || v.Currency != "CHF" {
		t.Fatalf("the first hold stays: %+v", v)
	}
}

func TestConversionTakesTheExactAmount(t *testing.T) {
	p := terms("pol", "1", "tx-1", "0", []string{KindInfrastructure}, Excluded)
	c := chargeIn(t, "USD", []Line{line("a", KindInfrastructure, "10.005", notApplied())}, p)
	plain, err := ConversionLines(c)
	if err != nil || len(plain) != 1 || plain[0] != (ConversionLine{Source: "a", Kind: KindInfrastructure, Exact: "10.005", Currency: "USD"}) {
		t.Fatalf("%+v %v", plain, err)
	}
	after, err := ConversionLines(mustRound(t, c))
	if err != nil || after[0] != plain[0] {
		t.Fatalf("the rounded amount was offered for conversion: %+v", after)
	}
	once := rat(after[0].Exact)
	once.Mul(once, rat("1300"))
	twice := rat(mustRound(t, c).View().Lines[0].Amount)
	twice.Mul(twice, rat("1300"))
	if once.Cmp(rat("13006.5")) != 0 || twice.Cmp(rat("13000")) != 0 {
		t.Fatalf("%s %s", once.RatString(), twice.RatString())
	}
	if _, err := ConversionLines(Charge{}); kind(err) != "invalid" {
		t.Fatal("unmade")
	}
}

func TestRoundingRefusesAScaleItCannotUse(t *testing.T) {
	if _, _, ok := roundOnce(exact.Whole(5), -1); ok {
		t.Fatal("a negative scale was accepted")
	}
	if amount, residue, ok := roundOnce(exact.Whole(5), 0); !ok || amount.Text() != "5" || residue.Sign() != 0 {
		t.Fatal("a whole value")
	}
}

func TestTheV2DigestIsPinned(t *testing.T) {
	c := chargeIn(t, "USD", []Line{line("a", KindInfrastructure, "10.005", notApplied())}, terms("pol", "1", "tx-1", "0", []string{KindInfrastructure}, Excluded))
	v1 := c.View()
	v := mustRound(t, c).View()
	want := printed(ChargeLabelV2, "market-test", "1", "tx-1", "2026-03", "1", v1.StatementHash, "pol", "1", v1.PolicyDigest, "2026-01", "2026-12", "cust-1", "",
		"USD", "q1", "0.01", "1", "a", KindInfrastructure, "10.005", "0", "10.005", "10", "0.005", "0", "10", "10.005", "-0.005", "10.005", "0.005")
	if v.Digest != want || v1.Label != ChargeLabel || v1.Digest == v.Digest || v1.Lines[0].Exact != "" || v1.Currency != "" {
		t.Fatalf("%+v", v)
	}
}
