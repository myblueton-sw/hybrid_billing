package invoicetax

import (
	"cmp"
	"errors"
	"math/big"
	"slices"
	"strconv"
	"strings"
)

var ErrDiscount = errors.New("invalid invoice discount")

const Proportional = "proportional_largest_remainder"

type DiscountScope struct {
	DocumentID, Jurisdiction, Version string
}

type Discount struct {
	ID, Kind, Rule  string
	Scope           DiscountScope
	Currency, Scale string
	RatePPM         int64
	Boundary        Boundary
	Basis           Basis
	Treatment       Treatment
	AmountMinor     int64
}

type DiscountLine struct {
	Line
	Jurisdiction, DiscountID string
}

type Allocation struct {
	LineID, DiscountID                       string
	OriginalMinor, ShareMinor, AdjustedMinor int64
}

type discountGroup struct {
	discount Discount
	weight   big.Int
	members  []int
}

func CalculateDiscounted(p Profile, scope DiscountScope, lines []DiscountLine, discounts []Discount) (Document, []Allocation, error) {
	if len(lines) == 0 || len(lines) > MaxLines || len(discounts) == 0 || len(discounts) > len(lines) ||
		!tokenPattern.MatchString(scope.DocumentID) || !tokenPattern.MatchString(scope.Jurisdiction) || !tokenPattern.MatchString(scope.Version) || p.Scale == nil {
		return Document{}, nil, ErrDiscount
	}
	groups := make(map[string]*discountGroup, len(discounts))
	for _, d := range discounts {
		if !tokenPattern.MatchString(d.ID) || groups[d.ID] != nil || d.Kind != "discount" || d.Rule != Proportional || d.AmountMinor <= 0 ||
			d.Scope != scope || d.Currency != p.Currency || d.Scale != strconv.Itoa(*p.Scale) || d.RatePPM != p.RatePPM || d.Boundary != p.Boundary ||
			(d.Basis != Inclusive && d.Basis != Exclusive) || (d.Treatment != Taxable && d.Treatment != Exempt && d.Treatment != ZeroRated) {
			return Document{}, nil, ErrDiscount
		}
		groups[d.ID] = &discountGroup{discount: d}
	}
	ordered := slices.Clone(lines)
	slices.SortFunc(ordered, func(a, b DiscountLine) int { return strings.Compare(a.ID, b.ID) })
	shares := make([]Allocation, len(ordered))
	for i, l := range ordered {
		if !tokenPattern.MatchString(l.ID) || i > 0 && ordered[i-1].ID == l.ID || l.QuoteMinor < 0 || l.Currency != p.Currency || l.Jurisdiction != scope.Jurisdiction {
			return Document{}, nil, ErrDiscount
		}
		shares[i] = Allocation{LineID: l.ID, DiscountID: l.DiscountID, OriginalMinor: l.QuoteMinor}
		if l.DiscountID == "" {
			continue
		}
		g := groups[l.DiscountID]
		if g == nil || g.discount.Basis != l.Basis || g.discount.Treatment != l.Treatment {
			return Document{}, nil, ErrDiscount
		}
		g.members = append(g.members, i)
		g.weight.Add(&g.weight, big.NewInt(l.QuoteMinor))
	}
	for _, g := range groups {
		if !g.apportion(shares) {
			return Document{}, nil, ErrDiscount
		}
	}
	adjusted := make([]Line, len(ordered))
	for i, l := range ordered {
		shares[i].AdjustedMinor = l.QuoteMinor - shares[i].ShareMinor
		adjusted[i] = l.Line
		adjusted[i].QuoteMinor = shares[i].AdjustedMinor
	}
	doc, err := Calculate(p, adjusted)
	if err != nil {
		return Document{}, nil, err
	}
	return doc, shares, nil
}

func (g *discountGroup) apportion(shares []Allocation) bool {
	amount := big.NewInt(g.discount.AmountMinor)
	if amount.Cmp(&g.weight) > 0 {
		return false
	}
	type remainder struct {
		index int
		value *big.Int
	}
	ranked := make([]remainder, 0, len(g.members))
	left := g.discount.AmountMinor
	for _, i := range g.members {
		product := new(big.Int).Mul(amount, big.NewInt(shares[i].OriginalMinor))
		rem := new(big.Int)
		product.QuoRem(product, &g.weight, rem)
		shares[i].ShareMinor = product.Int64()
		left -= shares[i].ShareMinor
		if rem.Sign() != 0 {
			ranked = append(ranked, remainder{i, rem})
		}
	}
	slices.SortFunc(ranked, func(a, b remainder) int {
		if order := b.value.Cmp(a.value); order != 0 {
			return order
		}
		return cmp.Compare(a.index, b.index)
	})
	for _, r := range ranked[:left] {
		shares[r.index].ShareMinor++
	}
	return true
}
