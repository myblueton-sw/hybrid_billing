package invoicetax

import (
	"errors"
	"math"
	"math/big"
	"regexp"
	"slices"
	"strings"
)

type Basis string
type Treatment string
type Boundary string
type Rounding string

const (
	Inclusive     Basis     = "inclusive"
	Exclusive     Basis     = "exclusive"
	Taxable       Treatment = "taxable"
	Exempt        Treatment = "exempt"
	ZeroRated     Treatment = "zero_rated"
	Pending       Treatment = "pending"
	Unsupported   Treatment = "unsupported"
	OutOfScope    Treatment = "out_of_scope"
	ReverseCharge Treatment = "reverse_charge"
	HalfUp        Rounding  = "half_up"
	PerLine       Boundary  = "line"
	PerBasisGroup Boundary  = "basis_group"
	million       int64     = 1_000_000
	MaxLines                = 10_000
)

var (
	ErrProfile      = errors.New("invalid synthetic tax profile")
	ErrLines        = errors.New("invalid invoice lines")
	ErrOverflow     = errors.New("invoice amount exceeds minor unit limit")
	tokenPattern    = regexp.MustCompile("^[A-Za-z0-9_-]{1,64}$")
	currencyPattern = regexp.MustCompile("^[A-Z]{3}$")
)

type Profile struct {
	Currency string
	Scale    *int
	RatePPM  int64
	Rounding Rounding
	Boundary Boundary
}

type Line struct {
	ID, Currency string
	QuoteMinor   int64
	Basis        Basis
	Treatment    Treatment
	Reason       string
}

type Amounts struct{ Net, Tax, Gross int64 }

type Result struct {
	Line
	Split *Amounts
}

type Document struct {
	Lines []Result
	Total *Amounts
}

func Calculate(p Profile, lines []Line) (Document, error) {
	if !currencyPattern.MatchString(p.Currency) || p.Scale == nil || *p.Scale < 0 || *p.Scale > 9 ||
		p.RatePPM <= 0 || p.RatePPM > million || p.Rounding != HalfUp ||
		(p.Boundary != PerLine && p.Boundary != PerBasisGroup) {
		return Document{}, ErrProfile
	}
	if len(lines) == 0 || len(lines) > MaxLines {
		return Document{}, ErrLines
	}
	doc := Document{Lines: make([]Result, len(lines))}
	hold := false
	for i, l := range lines {
		if !tokenPattern.MatchString(l.ID) || !tokenPattern.MatchString(l.Reason) || l.Currency != p.Currency ||
			l.QuoteMinor < 0 || (l.Basis != Inclusive && l.Basis != Exclusive) {
			return Document{}, ErrLines
		}
		switch l.Treatment {
		case Taxable, Exempt, ZeroRated:
		case Pending, Unsupported, OutOfScope, ReverseCharge:
			hold = true
		default:
			return Document{}, ErrLines
		}
		doc.Lines[i].Line = l
	}
	slices.SortFunc(doc.Lines, func(a, b Result) int { return strings.Compare(a.ID, b.ID) })
	for i := 1; i < len(doc.Lines); i++ {
		if doc.Lines[i-1].ID == doc.Lines[i].ID {
			return Document{}, ErrLines
		}
	}
	if hold {
		return doc, nil
	}
	for i := range doc.Lines {
		l := &doc.Lines[i]
		l.Split = &Amounts{Net: l.QuoteMinor, Gross: l.QuoteMinor}
	}
	allocate(doc.Lines, Exclusive, p.RatePPM, million, p.Boundary)
	allocate(doc.Lines, Inclusive, million, million+p.RatePPM, p.Boundary)
	total := Amounts{}
	for _, l := range doc.Lines {
		a := l.Split
		if a.Net > math.MaxInt64-a.Tax {
			return Document{}, ErrOverflow
		}
		a.Gross = a.Net + a.Tax
		if total.Gross > math.MaxInt64-a.Gross {
			return Document{}, ErrOverflow
		}
		total.Net += a.Net
		total.Tax += a.Tax
		total.Gross += a.Gross
	}
	doc.Total = &total
	return doc, nil
}

type fraction struct {
	index     int
	remainder int64
}

func allocate(lines []Result, basis Basis, num, den int64, boundary Boundary) {
	var residuals []fraction
	var sum int64
	for i, l := range lines {
		if l.Treatment != Taxable || l.Basis != basis {
			continue
		}
		var q, r big.Int
		q.Mul(big.NewInt(l.QuoteMinor), big.NewInt(num))
		q.QuoRem(&q, big.NewInt(den), &r)
		units, rem := q.Int64(), r.Int64()
		if boundary == PerLine {
			if rem*2 >= den {
				units++
			}
		} else if rem > 0 {
			residuals = append(residuals, fraction{i, rem})
			sum += rem
		}
		if basis == Inclusive {
			l.Split.Net = units
			l.Split.Tax = l.QuoteMinor - units
		} else {
			l.Split.Tax = units
		}
	}
	slices.SortStableFunc(residuals, func(a, b fraction) int { return int(b.remainder - a.remainder) })
	count := (sum + den/2) / den
	for _, f := range residuals[:count] {
		a := lines[f.index].Split
		if basis == Inclusive {
			a.Net++
			a.Tax--
		} else {
			a.Tax++
		}
	}
}
