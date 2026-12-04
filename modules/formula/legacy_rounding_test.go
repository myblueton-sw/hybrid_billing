package formula

import (
	"math/big"
	"math/rand"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/exact"
)

type legacyFraction struct {
	num *big.Int
	den *big.Int
}

func legacyPower(scale int) *big.Int {
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)
}

func legacyWhole(value int64) legacyFraction {
	return legacyFraction{num: big.NewInt(value), den: big.NewInt(1)}
}

func legacyLowest(num, den *big.Int) legacyFraction {
	if den.Sign() < 0 {
		num, den = new(big.Int).Neg(num), new(big.Int).Neg(den)
	}
	divisor := new(big.Int).GCD(nil, nil, new(big.Int).Abs(num), den)
	return legacyFraction{num: new(big.Int).Quo(num, divisor), den: new(big.Int).Quo(den, divisor)}
}

func legacyOf(value decimal.Decimal) legacyFraction {
	return legacyLowest(value.Coefficient(), legacyPower(value.Scale()))
}

func (f legacyFraction) plus(other legacyFraction) legacyFraction {
	num := new(big.Int).Mul(f.num, other.den)
	num.Add(num, new(big.Int).Mul(other.num, f.den))
	return legacyLowest(num, new(big.Int).Mul(f.den, other.den))
}

func (f legacyFraction) minus(other legacyFraction) legacyFraction {
	return f.plus(legacyFraction{num: new(big.Int).Neg(other.num), den: other.den})
}

func (f legacyFraction) times(other legacyFraction) legacyFraction {
	return legacyLowest(new(big.Int).Mul(f.num, other.num), new(big.Int).Mul(f.den, other.den))
}

func (f legacyFraction) over(other legacyFraction) legacyFraction {
	return legacyLowest(new(big.Int).Mul(f.num, other.den), new(big.Int).Mul(f.den, other.num))
}

func (f legacyFraction) sign() int { return f.num.Sign() }

func (f legacyFraction) less(other legacyFraction) bool {
	return new(big.Int).Mul(f.num, other.den).Cmp(new(big.Int).Mul(other.num, f.den)) < 0
}

func (f legacyFraction) digits() int {
	num, den := len(new(big.Int).Abs(f.num).String()), len(f.den.String())
	if den > num {
		return den
	}
	return num
}

func (f legacyFraction) text() string {
	if f.den.Cmp(big.NewInt(1)) == 0 {
		return f.num.String()
	}
	return f.num.String() + "/" + f.den.String()
}

func legacyRound(num, den *big.Int, mode string) *big.Int {
	quotient, remainder := new(big.Int).QuoRem(num, den, new(big.Int))
	away := big.NewInt(int64(remainder.Sign()))
	twice := new(big.Int).Mul(new(big.Int).Abs(remainder), big.NewInt(2))
	half := twice.Cmp(den)
	up := false
	switch mode {
	case "away_from_zero":
		up = true
	case "floor":
		up = remainder.Sign() < 0
	case "ceiling":
		up = remainder.Sign() > 0
	case "half_up":
		up = half >= 0
	case "half_even":
		up = half > 0 || (half == 0 && quotient.Bit(0) == 1)
	}
	if up {
		quotient.Add(quotient, away)
	}
	return quotient
}

func (f legacyFraction) quanta(scale int, mode string) *big.Int {
	return legacyRound(new(big.Int).Mul(f.num, legacyPower(scale)), f.den, mode)
}

var legacyModes = []string{"toward_zero", "away_from_zero", "floor", "ceiling", "half_up", "half_even"}

type legacyPair struct {
	old legacyFraction
	new exact.Fraction
}

func legacyRatio(t *testing.T, num, den *big.Int) legacyPair {
	t.Helper()
	top, ok := exact.Units(num, 0)
	bottom, okBottom := exact.Units(den, 0)
	value, okOver := top.Over(bottom)
	if !ok || !okBottom || !okOver {
		t.Fatalf("%s/%s cannot be formed", num, den)
	}
	return legacyPair{old: legacyFraction{num: new(big.Int).Set(num), den: new(big.Int).Set(den)}, new: value}
}

func legacyDecimal(t *testing.T, profile decimal.Profile, text string) legacyPair {
	t.Helper()
	parsed, err := decimal.Parse(profile, text)
	if err != nil {
		t.Fatalf("%s: %v", text, err)
	}
	value, ok := exact.Of(parsed)
	if !ok {
		t.Fatalf("%s cannot be formed", text)
	}
	return legacyPair{old: legacyOf(parsed), new: value}
}

func legacyBig(random *rand.Rand, digits int) *big.Int {
	value := new(big.Int)
	for index := 0; index < digits; index++ {
		value.Mul(value, big.NewInt(10)).Add(value, big.NewInt(int64(random.Intn(10))))
	}
	return value
}

func legacyText(random *rand.Rand, negative bool) string {
	sign := ""
	if negative && random.Intn(2) == 0 {
		sign = "-"
	}
	scale := random.Intn(5)
	whole := legacyBig(random, 1+random.Intn(6)).String()
	if scale == 0 {
		return sign + whole
	}
	fraction := legacyBig(random, scale).String()
	for len(fraction) < scale {
		fraction = "0" + fraction
	}
	return sign + whole + "." + fraction
}

func legacyCompare(t *testing.T, what string, pair legacyPair, counts map[string]int) {
	t.Helper()
	reduced := legacyLowest(pair.old.num, pair.old.den)
	if reduced.text() != pair.new.Text() || reduced.digits() != pair.new.Digits() {
		t.Fatalf("%s: text %s and %d digits, now %s and %d", what, reduced.text(), reduced.digits(), pair.new.Text(), pair.new.Digits())
	}
	if pair.old.sign() != pair.new.Sign() {
		t.Fatalf("%s: sign %d, now %d", what, pair.old.sign(), pair.new.Sign())
	}
	for scale := 0; scale <= 8; scale++ {
		for _, mode := range legacyModes {
			got, ok := pair.new.Quanta(scale, mode)
			want := pair.old.quanta(scale, mode)
			if !ok || got.Cmp(want) != 0 {
				t.Fatalf("%s at %d under %s: %s, now %s (%v)", what, scale, mode, want, got, ok)
			}
		}
		scaled := new(big.Int).Mul(pair.old.num, legacyPower(scale))
		if remainder := new(big.Int).Rem(scaled, pair.old.den); remainder.Sign() != 0 && new(big.Int).Rem(new(big.Int).Mul(scaled, big.NewInt(2)), pair.old.den).Sign() == 0 {
			counts["tie"]++
			if pair.old.sign() < 0 {
				counts["negative tie"]++
			}
		}
	}
	if pair.old.sign() == 0 {
		counts["zero"]++
	}
}

func TestTheExactPrimitiveRoundsAsTheRemovedFractionsDid(t *testing.T) {
	profile, err := decimal.NewProfile(decimal.ProfileSpec{ID: "wide", Revision: "1", InputIntegerDigits: 9, InputScale: 4, ResultIntegerDigits: 18, ResultScale: 6, IntermediateDigits: 60})
	if err != nil {
		t.Fatal(err)
	}
	random := rand.New(rand.NewSource(207))
	counts := map[string]int{}
	pers := []int64{1, 1000, 1000000}
	for round := 0; round < 50000; round++ {
		common := new(big.Int).Add(legacyBig(random, random.Intn(6)), big.NewInt(1))
		num := new(big.Int).Mul(legacyBig(random, random.Intn(12)), common)
		if random.Intn(2) == 0 {
			num.Neg(num)
		}
		if random.Intn(20) == 0 {
			num.SetInt64(0)
		}
		den := new(big.Int).Mul(new(big.Int).Add(legacyBig(random, random.Intn(8)), big.NewInt(1)), common)
		legacyCompare(t, num.String()+"/"+den.String(), legacyRatio(t, num, den), counts)

		value := legacyDecimal(t, profile, legacyText(random, true))
		what := value.old.text()
		for step := 0; step < 1+random.Intn(4); step++ {
			other := legacyDecimal(t, profile, legacyText(random, true))
			switch random.Intn(6) {
			case 0:
				value = legacyPair{old: value.old.plus(other.old), new: value.new.Plus(other.new)}
				what += " plus " + other.old.text()
			case 1:
				value = legacyPair{old: value.old.minus(other.old), new: value.new.Minus(other.new)}
				what += " minus " + other.old.text()
			case 2:
				value = legacyPair{old: value.old.times(other.old), new: value.new.Times(other.new)}
				what += " times " + other.old.text()
			case 3:
				per := pers[random.Intn(len(pers))]
				over, ok := value.new.Over(exact.Whole(per))
				if !ok {
					t.Fatalf("%s over %d refused", what, per)
				}
				value = legacyPair{old: value.old.over(legacyWhole(per)), new: over}
				what += " over per " + legacyWhole(per).text()
			case 4:
				margin := legacyDecimal(t, profile, "0."+legacyBig(random, 1+random.Intn(4)).String())
				factor := legacyPair{old: legacyWhole(1).minus(margin.old), new: exact.Whole(1).Minus(margin.new)}
				over, ok := value.new.Over(factor.new)
				if !ok {
					t.Fatalf("%s over %s refused", what, factor.old.text())
				}
				value = legacyPair{old: value.old.over(factor.old), new: over}
				what += " over 1-" + margin.old.text()
				counts["margin"]++
			default:
				if other.old.sign() == 0 {
					continue
				}
				over, ok := value.new.Over(other.new)
				if !ok {
					t.Fatalf("%s over %s refused", what, other.old.text())
				}
				value = legacyPair{old: value.old.over(other.old), new: over}
				what += " over " + other.old.text()
			}
			if value.old.less(legacyWhole(0)) != value.new.Less(exact.Whole(0)) {
				t.Fatalf("%s: order differs", what)
			}
		}
		legacyCompare(t, what, value, counts)

		scale := random.Intn(5)
		units := value.old.quanta(scale, legacyModes[random.Intn(len(legacyModes))])
		seen, ok := exact.Units(units, scale)
		if want := legacyLowest(units, legacyPower(scale)); !ok || want.text() != seen.Text() || want.digits() != seen.Digits() || want.sign() != seen.Sign() {
			t.Fatalf("%s seen as an amount at %d: %s, now %s", what, scale, want.text(), seen.Text())
		}
		if units.Sign() != 0 && new(big.Int).GCD(nil, nil, new(big.Int).Abs(units), legacyPower(scale)).Cmp(big.NewInt(1)) != 0 {
			counts["unreduced amount"]++
		}
	}
	if counts["tie"] < 5000 || counts["negative tie"] < 1000 || counts["zero"] < 2000 || counts["margin"] < 5000 || counts["unreduced amount"] < 5000 {
		t.Fatalf("the cases are too narrow: %v", counts)
	}
	t.Logf("cases: %v", counts)
}
