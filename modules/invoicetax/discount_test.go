package invoicetax

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"math/rand"
	"reflect"
	"slices"
	"testing"
)

func offer(id string, amount int64, b Basis) Discount {
	return Discount{ID: id, Kind: "discount", Rule: Proportional, Scope: DiscountScope{"doc", "region", "v1"}, Currency: "USD", Scale: "2", RatePPM: 100000, Boundary: PerLine, Basis: b, Treatment: Taxable, AmountMinor: amount}
}

func eligible(id string, q int64, d Discount) DiscountLine {
	l := quote(id, q, d.Basis)
	l.Treatment = d.Treatment
	return DiscountLine{l, d.Scope.Jurisdiction, d.ID}
}

func runOffer(t *testing.T, lines []DiscountLine, ds ...Discount) (Document, []Allocation) {
	t.Helper()
	doc, shares, err := CalculateDiscounted(profile(PerLine), ds[0].Scope, lines, ds)
	if err != nil {
		t.Fatal(err)
	}
	return doc, shares
}

func TestDiscountExamples(t *testing.T) {
	a, b := offer("inc", 1100, Inclusive), offer("exc", 1100, Exclusive)
	lines := []DiscountLine{eligible("b", 11000, b), eligible("a", 11000, a)}
	doc, shares := runOffer(t, lines, a, b)
	if *doc.Lines[0].Split != (Amounts{9000, 900, 9900}) || *doc.Lines[1].Split != (Amounts{9900, 990, 10890}) || *doc.Total != (Amounts{18900, 1890, 20790}) {
		t.Fatal(doc.Total)
	}
	for i, l := range doc.Lines {
		if shares[i] != (Allocation{l.ID, lines[1-i].DiscountID, 11000, 1100, 9900}) || l.QuoteMinor != 9900 {
			t.Fatal(shares)
		}
	}
	reversed, other := runOffer(t, lines, b, a)
	if !reflect.DeepEqual(doc, reversed) || !reflect.DeepEqual(shares, other) {
		t.Fatal("discount order")
	}
	a.AmountMinor = 1
	tie := []DiscountLine{eligible("z", 5, a), eligible("a", 5, a), eligible("n", 0, a)}
	_, s := runOffer(t, tie, a)
	if s[0].ShareMinor != 1 || s[1].ShareMinor != 0 || s[2].ShareMinor != 0 {
		t.Fatal(s)
	}
	for _, id := range []string{"one", "two"} {
		a.Scope.DocumentID = id
		_, s = runOffer(t, tie[:1], a)
		if s[0].ShareMinor != 1 {
			t.Fatal("split", s)
		}
	}
	a.AmountMinor = math.MaxInt64
	large := []DiscountLine{eligible("a", math.MaxInt64, a), eligible("b", math.MaxInt64, a)}
	doc, s = runOffer(t, large, a)
	if doc.Total.Gross != math.MaxInt64 || s[0].ShareMinor != 1<<62 || s[1].ShareMinor != (1<<62)-1 {
		t.Fatal(s)
	}
	doc, _ = runOffer(t, large[:1], a)
	if *doc.Total != (Amounts{}) {
		t.Fatal("full")
	}
	for _, tr := range []Treatment{ZeroRated, Exempt} {
		a.Treatment = tr
		a.AmountMinor = 10
		doc, _ = runOffer(t, []DiscountLine{eligible("x", 100, a)}, a)
		if *doc.Total != (Amounts{90, 0, 90}) {
			t.Fatal(tr)
		}
	}
}

func TestDiscountRefusal(t *testing.T) {
	a := offer("inc", 1, Inclusive)
	l := eligible("a", 5, a)
	refuse := func(lines []DiscountLine, ds ...Discount) {
		t.Helper()
		doc, shares, err := CalculateDiscounted(profile(PerLine), a.Scope, lines, ds)
		if !errors.Is(err, ErrDiscount) || doc.Total != nil || doc.Lines != nil || shares != nil {
			t.Fatal(err, doc, shares)
		}
	}
	for _, edit := range []func(*Discount){
		func(d *Discount) { d.AmountMinor = 0 }, func(d *Discount) { d.AmountMinor = -1 }, func(d *Discount) { d.AmountMinor = 6 },
		func(d *Discount) { d.Scope.DocumentID = "other" }, func(d *Discount) { d.Scope.Jurisdiction = "other" }, func(d *Discount) { d.Scope.Version = "old" },
		func(d *Discount) { d.Kind = "payment" }, func(d *Discount) { d.Kind = "credit" }, func(d *Discount) { d.Kind = "withholding" },
		func(d *Discount) { d.Currency = "EUR" }, func(d *Discount) { d.Scale = "3" }, func(d *Discount) { d.Rule = "unknown" },
		func(d *Discount) { d.Basis = Exclusive }, func(d *Discount) { d.RatePPM++ }, func(d *Discount) { d.Boundary = PerBasisGroup },
		func(d *Discount) { d.Treatment = Exempt }, func(d *Discount) { d.ID = "" },
	} {
		d := a
		edit(&d)
		refuse([]DiscountLine{l}, d)
	}
	refuse(nil, a)
	refuse([]DiscountLine{l})
	refuse([]DiscountLine{l, l}, a)
	refuse([]DiscountLine{l, eligible("b", 5, offer("missing", 1, Inclusive))}, a)
	refuse([]DiscountLine{l, eligible("b", 5, a)}, a, a)
	refuse([]DiscountLine{l, eligible("b", 5, a)}, a, offer("other", 1, Inclusive))
	refuse([]DiscountLine{eligible("a", 0, a)}, a)
	refuse([]DiscountLine{eligible("a", -2, a)}, a)
	pending := eligible("p", 10, a)
	pending.Treatment = Pending
	refuse([]DiscountLine{l, pending}, a)
	pending.DiscountID = ""
	doc, s := runOffer(t, []DiscountLine{pending, l}, a)
	if doc.Total != nil || doc.Lines[0].Split != nil || s[0].ShareMinor != 1 || s[1].ShareMinor != 0 {
		t.Fatal(doc, s)
	}
	a.AmountMinor = 6
	refuse([]DiscountLine{pending, l}, a)
	d := offer("exc", 1, Exclusive)
	doc, s, err := CalculateDiscounted(profile(PerLine), d.Scope, []DiscountLine{eligible("a", math.MaxInt64, d)}, []Discount{d})
	if err != ErrOverflow || doc.Lines != nil || s != nil {
		t.Fatal("post discount overflow")
	}
}

func TestDiscountOracle(t *testing.T) {
	for seed := int64(0); seed < 1500; seed++ {
		rng := rand.New(rand.NewSource(seed))
		d := offer("offer", 1, []Basis{Inclusive, Exclusive}[seed%2])
		p := profile([]Boundary{PerLine, PerBasisGroup}[seed/2%2])
		d.Boundary = p.Boundary
		lines := make([]DiscountLine, 2+rng.Intn(14))
		var w int64
		for i := range lines {
			q := rng.Int63n(1000000000000)
			lines[i] = eligible(fmt.Sprintf("%02d", i), q, d)
			if i > 0 && rng.Intn(3) == 0 {
				lines[i].DiscountID = ""
			} else {
				w += q
			}
		}
		if w == 0 {
			t.Fatal(seed)
		}
		d.AmountMinor = 1 + rng.Int63n(w)
		before := slices.Clone(lines)
		doc, a, e := CalculateDiscounted(p, d.Scope, lines, []Discount{d})
		if e != nil || len(a) != len(lines) || !slices.Equal(before, lines) {
			t.Fatal(seed, e)
		}
		var sum int64
		errorsByLine := make([]*big.Rat, len(a))
		for i, x := range a {
			l := lines[i]
			if x.LineID != l.ID || x.OriginalMinor != l.QuoteMinor || x.ShareMinor < 0 || x.AdjustedMinor < 0 || x.AdjustedMinor+x.ShareMinor != x.OriginalMinor || doc.Lines[i].QuoteMinor != x.AdjustedMinor {
				t.Fatal(seed, x)
			}
			sum += x.ShareMinor
			if l.DiscountID == "" {
				if x.ShareMinor != 0 {
					t.Fatal(seed, x)
				}
				continue
			}
			exact := new(big.Rat).Mul(big.NewRat(d.AmountMinor, w), big.NewRat(l.QuoteMinor, 1))
			delta := new(big.Rat).Sub(big.NewRat(x.ShareMinor, 1), exact)
			if delta.Cmp(big.NewRat(1, 1)) >= 0 || delta.Cmp(big.NewRat(-1, 1)) <= 0 {
				t.Fatal(seed, x)
			}
			errorsByLine[i] = delta
		}
		if sum != d.AmountMinor {
			t.Fatal(seed, sum)
		}
		for i, x := range errorsByLine {
			if x == nil || x.Sign() <= 0 {
				continue
			}
			for j, y := range errorsByLine {
				if y == nil || y.Sign() >= 0 {
					continue
				}
				diff := new(big.Rat).Sub(x, y).Cmp(big.NewRat(1, 1))
				if diff > 0 || diff == 0 && i > j {
					t.Fatal(seed, i, j)
				}
			}
		}
		rng.Shuffle(len(lines), func(i, j int) { lines[i], lines[j] = lines[j], lines[i] })
		again, b, err := CalculateDiscounted(p, d.Scope, lines, []Discount{d})
		if err != nil || !reflect.DeepEqual(again, doc) || !slices.Equal(a, b) {
			t.Fatal(seed, err)
		}
	}
}
