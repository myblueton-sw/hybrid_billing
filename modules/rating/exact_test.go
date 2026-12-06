package rating

import (
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

func focusExact(t testing.TB) decimal.Profile {
	t.Helper()
	made, err := decimal.NewProfile(decimal.ProfileSpec{ID: "focus-exact", Revision: "1", InputIntegerDigits: 20, InputScale: 18, ResultIntegerDigits: 26, ResultScale: 18, IntermediateDigits: 90})
	if err != nil {
		t.Fatal(err)
	}
	return made
}

func rateExact(t testing.TB, p Policy, lines ...Line) (Result, error) {
	t.Helper()
	p.Currency, p.Quantum = "USD", "0.01"
	compiled, err := Compile(focusExact(t), Limits{Rules: 8, Tiers: 4, Discounts: 3, Lines: 50, Intermediate: 90}, p)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	return compiled.Rate(lines)
}

func usd(id, cost, quantity string) Line {
	return Line{ID: id, Class: CSPUsage, Cost: cost, Quantity: quantity, Currency: "USD"}
}

func TestEighteenFractionalDigitsAreRoundedOnceAtTheQuantum(t *testing.T) {
	thin := "0.004999999999999999"
	out, err := rateExact(t, policy(byDefault(PassThrough, nil)), usd("a", thin, ""), usd("b", thin, ""), usd("c", thin, ""))
	if err != nil {
		t.Fatal(err)
	}
	if out.Total != "0.01" || out.ProfileID != "focus-exact" || !strings.Contains(steps(out, "default"), "base(14999999999999997/1000000000000000000;)") {
		t.Fatalf("the exact sum before one rounding: %s %s", out.Total, steps(out, "default"))
	}
	widest := "99999999999999999999.999999999999999999"
	out, err = rateExact(t, policy(byDefault(PassThrough, nil)), usd("w", widest, ""))
	if err != nil || out.Total != "100000000000000000000" || !strings.Contains(steps(out, "default"), "base(99999999999999999999999999999999999999/1000000000000000000;)") {
		t.Fatalf("twenty integer and eighteen fractional digits: %v %s %s", err, out.Total, steps(out, "default"))
	}
	third := "0.333333333333333333"
	priced := byDefault(UnitPrice, func(r *Rule) { r.Price = Price{Amount: "0.015", Per: 1} })
	out, err = rateExact(t, policy(priced), usd("x", "0", third), usd("y", "0", third), usd("z", "0", third))
	if err != nil || out.Total != "0.01" || !strings.Contains(steps(out, "default"), "=999999999999999999/1000000000000000000") {
		t.Fatalf("eighteen-digit quantities priced before one rounding: %v %s %s", err, out.Total, steps(out, "default"))
	}
	marked := byDefault(Markup, func(r *Rule) { r.Rate = "0.5" })
	out, err = rateExact(t, policy(marked), usd("m", "0.003333333333333333", ""), usd("n", "0.003333333333333333", ""))
	if err != nil || out.Total != "0.01" {
		t.Fatalf("a markup of the exact sum: %v %s %s", err, out.Total, steps(out, "default"))
	}
	_, err = rateExact(t, policy(byDefault(PassThrough, nil)), usd("long", "0.0049999999999999999", ""))
	wantErr(t, err, ErrInvalid, "nineteen fractional digits")
}
