package invoicetax

import (
	"fmt"
	"math"
	"math/big"
	"math/rand"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func profile(b Boundary) Profile {
	scale := 2
	return Profile{"USD", &scale, 100_000, HalfUp, b}
}

func quote(id string, amount int64, b Basis) Line {
	return Line{id, "USD", amount, b, Taxable, "fixture"}
}

func calculate(t *testing.T, p Profile, lines ...Line) Document {
	t.Helper()
	d, e := Calculate(p, lines)
	if e != nil || d.Total == nil {
		t.Fatalf("expected completed result, got %+v %v", d, e)
	}
	return d
}

func TestExamples(t *testing.T) {
	p := profile(PerBasisGroup)
	for _, c := range []struct {
		b    Basis
		n    int64
		want Amounts
	}{
		{Inclusive, 11000, Amounts{10000, 1000, 11000}},
		{Exclusive, 11000, Amounts{11000, 1100, 12100}},
		{Inclusive, 1100, Amounts{1000, 100, 1100}},
		{Exclusive, 92233720368548, Amounts{92233720368548, 9223372036855, 101457092405403}},
		{Inclusive, 9223372036855, Amounts{8384883669868, 838488366987, 9223372036855}},
		{Inclusive, 0, Amounts{}},
	} {
		d := calculate(t, p, quote("a", c.n, c.b))
		if *d.Total != c.want || *d.Lines[0].Split != c.want {
			t.Fatalf("%+v got %+v", c, *d.Total)
		}
	}
	mixed := calculate(t, p, quote("a", 11000, Inclusive), quote("b", 11000, Exclusive))
	if *mixed.Total != (Amounts{21000, 2100, 23100}) {
		t.Fatal(*mixed.Total)
	}
	original := mixed.Lines[0].Split
	credit := calculate(t, p, quote("c", 1100, Inclusive)).Total
	if (Amounts{original.Net - credit.Net, original.Tax - credit.Tax, original.Gross - credit.Gross}) != (Amounts{9000, 900, 9900}) {
		t.Fatal("credit magnitude")
	}
	if d := calculate(t, p, quote("x", 5, Exclusive), quote("y", 6, Inclusive)); d.Total.Tax != 2 {
		t.Fatal(*d.Total)
	}
	a, b := quote("a", 5, Exclusive), quote("b", 5, Exclusive)
	if d := calculate(t, p, b, a); d.Total.Tax != 1 || d.Lines[0].ID != "a" || d.Lines[0].Split.Tax != 1 {
		t.Fatal(d)
	}
	if d := calculate(t, profile(PerLine), a, b); d.Total.Tax != 2 {
		t.Fatal(d)
	}
	if calculate(t, p, a).Total.Tax+calculate(t, p, b).Total.Tax != 2 {
		t.Fatal("split documents")
	}
	if d := calculate(t, p, quote("a", 2, Exclusive), quote("b", 4, Exclusive)); d.Lines[1].Split.Tax != 1 {
		t.Fatal("remainder priority")
	}
	p.RatePPM = 1000000
	if d := calculate(t, p, quote("a", 1, Inclusive), quote("b", 1, Inclusive)); d.Lines[0].Split.Net != 1 || d.Lines[1].Split.Net != 0 {
		t.Fatal("inclusive tie")
	}
	if d := calculate(t, p, quote("a", math.MaxInt64, Inclusive)); d.Total.Gross != math.MaxInt64 || d.Total.Net != 1<<62 {
		t.Fatal(d)
	}
}

func TestTreatments(t *testing.T) {
	p := profile(PerBasisGroup)
	lines := []Line{quote("a", 100, Inclusive), quote("b", 100, Exclusive), quote("c", 100, Exclusive)}
	lines[0].Treatment = Exempt
	lines[1].Treatment = ZeroRated
	d := calculate(t, p, lines...)
	if *d.Total != (Amounts{300, 10, 310}) || d.Lines[0].Split.Tax != 0 || d.Lines[1].Split.Tax != 0 {
		t.Fatal(d)
	}
	for _, tr := range []Treatment{Pending, Unsupported, ReverseCharge, OutOfScope} {
		lines[0].Treatment = tr
		d, e := Calculate(p, lines)
		if e != nil || d.Total != nil || len(d.Lines) != len(lines) {
			t.Fatal(d, e)
		}
		for i, r := range d.Lines {
			if r.Line != lines[i] || r.Split != nil {
				t.Fatal(r)
			}
		}
	}
}

func TestRefusals(t *testing.T) {
	p := profile(PerLine)
	a := quote("a", 1, Exclusive)
	reject := func(p Profile, want error, lines ...Line) {
		t.Helper()
		d, e := Calculate(p, lines)
		if e != want || d.Lines != nil || d.Total != nil {
			t.Fatalf("got %v %+v want %v", e, d, want)
		}
	}
	for _, mutate := range []func(*Profile){
		func(p *Profile) { p.Currency = "usd" }, func(p *Profile) { p.Scale = nil },
		func(p *Profile) { n := -1; p.Scale = &n }, func(p *Profile) { n := 10; p.Scale = &n },
		func(p *Profile) { p.RatePPM = 0 }, func(p *Profile) { p.RatePPM = 1000001 },
		func(p *Profile) { p.Rounding = "" }, func(p *Profile) { p.Boundary = "pooled" },
	} {
		q := p
		mutate(&q)
		reject(q, ErrProfile, a)
	}
	reject(Profile{}, ErrProfile)
	reject(p, ErrLines)
	reject(p, ErrLines, a, a)
	reject(p, ErrLines, make([]Line, MaxLines+1)...)
	for _, mutate := range []func(*Line){
		func(l *Line) { l.ID = "요금" },
		func(l *Line) { l.Reason = "면세" },
		func(l *Line) { l.ID = "" }, func(l *Line) { l.ID = strings.Repeat("x", 65) }, func(l *Line) { l.Reason = " " },
		func(l *Line) { l.Currency = "EUR" }, func(l *Line) { l.Basis = "" }, func(l *Line) { l.QuoteMinor = -1 },
		func(l *Line) { l.Treatment = "partial" }, func(l *Line) { l.Treatment = "compound" },
	} {
		l := a
		mutate(&l)
		reject(p, ErrLines, l)
	}
	hold := quote("b", 0, Exclusive)
	hold.Treatment = Pending
	reject(p, ErrLines, hold, a, a)
	reject(p, ErrOverflow, quote("a", math.MaxInt64, Exclusive))
	reject(p, ErrOverflow, a, quote("b", math.MaxInt64, Inclusive))
	lines := make([]Line, MaxLines)
	for i := range lines {
		lines[i] = quote(fmt.Sprint(i), 5, Exclusive)
	}
	if d := calculate(t, profile(PerBasisGroup), lines...); d.Total.Tax != MaxLines/2 {
		t.Fatal(d.Total)
	}
}

func rounded(v *big.Rat) int64 {
	r := new(big.Rat).Add(v, big.NewRat(1, 2))
	return new(big.Int).Quo(r.Num(), r.Denom()).Int64()
}

func TestConservation(t *testing.T) {
	for seed := int64(0); seed < 1500; seed++ {
		rng := rand.New(rand.NewSource(seed))
		p := profile([]Boundary{PerLine, PerBasisGroup}[seed%2])
		*p.Scale = rng.Intn(10)
		p.RatePPM = 1 + rng.Int63n(million)
		lines := make([]Line, 1+rng.Intn(24))
		var net, tax, gross, expectedTax, inclusiveNet, exclusiveTax int64
		var inc, exc big.Rat
		exact := make([]*big.Rat, len(lines))
		for i := range lines {
			n := rng.Int63n(1 << 45)
			basis := []Basis{Inclusive, Exclusive}[rng.Intn(2)]
			lines[i] = quote(fmt.Sprintf("%03d", i), n, basis)
			if rng.Intn(5) == 0 {
				lines[i].Treatment = Exempt
				continue
			}
			v := big.NewRat(n, 1)
			exact[i] = v
			rate := big.NewRat(p.RatePPM, million)
			if basis == Inclusive {
				v.Quo(v, new(big.Rat).Add(big.NewRat(1, 1), rate))
				expectedTax += n
				if p.Boundary == PerLine {
					expectedTax -= rounded(v)
				} else {
					inc.Add(&inc, v)
				}
			} else {
				v.Mul(v, rate)
				if p.Boundary == PerLine {
					expectedTax += rounded(v)
				} else {
					exc.Add(&exc, v)
				}
			}
		}
		expectedTax += rounded(&exc) - rounded(&inc)
		d := calculate(t, p, lines...)
		checkAwards(t, seed, p, d, exact)
		for i, l := range d.Lines {
			a := l.Split
			if l.Line != lines[i] || a.Net < 0 || a.Tax < 0 || a.Gross != a.Net+a.Tax || l.Basis == Inclusive && a.Gross != l.QuoteMinor || l.Basis == Exclusive && a.Net != l.QuoteMinor {
				t.Fatalf("seed %d line %d", seed, i)
			}
			if l.Treatment == Taxable {
				if l.Basis == Inclusive {
					inclusiveNet += a.Net
				} else {
					exclusiveTax += a.Tax
				}
			}
			net += a.Net
			tax += a.Tax
			gross += a.Gross
		}
		if p.Boundary == PerBasisGroup && (inclusiveNet != rounded(&inc) || exclusiveTax != rounded(&exc)) {
			t.Fatalf("seed %d basis group mismatch", seed)
		}
		if tax != expectedTax || *d.Total != (Amounts{net, tax, gross}) {
			t.Fatalf("seed %d got %+v expected tax %d", seed, d.Total, expectedTax)
		}
		rng.Shuffle(len(lines), func(i, j int) { lines[i], lines[j] = lines[j], lines[i] })
		before := slices.Clone(lines)
		if !reflect.DeepEqual(d, calculate(t, p, lines...)) || !slices.Equal(lines, before) {
			t.Fatalf("seed %d mutation or order", seed)
		}
	}
}

func checkAwards(t *testing.T, seed int64, p Profile, d Document, exact []*big.Rat) {
	t.Helper()
	var missed, awarded [2]*big.Rat
	for i, l := range d.Lines {
		v := exact[i]
		if v == nil {
			if l.Split.Tax != 0 {
				t.Fatalf("seed %d exempt line %d", seed, i)
			}
			continue
		}
		k, units := 0, l.Split.Tax
		if l.Basis == Inclusive {
			k, units = 1, l.Split.Net
		}
		if p.Boundary == PerLine {
			if units != rounded(v) {
				t.Fatalf("seed %d line rounding %d", seed, i)
			}
			continue
		}
		floor := new(big.Int).Quo(v.Num(), v.Denom())
		rem := new(big.Rat).Sub(v, new(big.Rat).SetInt(floor))
		switch units - floor.Int64() {
		case 0:
			if awarded[k] != nil && rem.Cmp(awarded[k]) > 0 {
				t.Fatalf("seed %d missed larger remainder %d", seed, i)
			}
			if missed[k] == nil || rem.Cmp(missed[k]) > 0 {
				missed[k] = rem
			}
		case 1:
			if rem.Sign() == 0 || missed[k] != nil && rem.Cmp(missed[k]) <= 0 {
				t.Fatalf("seed %d incorrect award %d", seed, i)
			}
			if awarded[k] == nil || rem.Cmp(awarded[k]) < 0 {
				awarded[k] = rem
			}
		default:
			t.Fatalf("seed %d non-adjacent allocation %d", seed, i)
		}
	}
}
