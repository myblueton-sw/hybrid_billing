package server

import (
	"fmt"
	"math/big"
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/fx"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

const reportSeeds = 200

type reportSpec struct {
	id, month, basis, customer, provider string
	currency, costBasis                  string
	issuance                             organizations.IssuancePath
	path                                 rating.Path
	profile                              string
	total                                string
	costs                                []string
	costCurrency                         string
}

func reportUnit(spec reportSpec) reportCandidate {
	if spec.basis == "" {
		spec.basis = reportFinal
	}
	if spec.costBasis == "" {
		spec.costBasis = string(rating.Billed)
	}
	if spec.issuance == "" {
		spec.issuance = organizations.ExternalInvoice
	}
	if spec.path == "" {
		spec.path = rating.Resale
	}
	if spec.profile == "" {
		spec.profile = spec.currency
	}
	lines := []rating.Line{}
	for index, cost := range spec.costs {
		currency := spec.currency
		if spec.costCurrency != "" {
			currency = spec.costCurrency
		}
		lines = append(lines, rating.Line{ID: fmt.Sprintf("l%d", index), Cost: cost, Currency: currency})
	}
	in := chargeInput{Lines: lines, Policy: rating.Policy{Path: spec.path}}
	in.Normalized.BillingProfile = organizations.BillingProfile{Path: spec.issuance, Currency: spec.profile}
	in.Normalized.Binding.Provider = spec.provider
	view := chargeCandidate{Envelope: chargeEnvelope{Input: in, Result: rating.Result{Currency: spec.currency, CostBasis: rating.Basis(spec.costBasis), Total: spec.total}}}
	return reportCandidate{id: spec.id, month: spec.month, basis: spec.basis, customer: spec.customer, provider: spec.provider, view: view}
}

type reportLine struct{ amount, atQuoted, fee string }

func reportConverted(id, month, source, total, target, snapshot string, lines []reportLine, roundA, roundF string) reportCandidate {
	c := reportUnit(reportSpec{id: id, month: month, customer: "cust", provider: "prov", currency: source, total: total, costs: []string{"1"}, profile: target})
	in := c.view.Envelope.Input
	in.FX = &fxBinding{Snapshot: snapshot}
	amounts, fees := big.NewRat(0, 1), big.NewRat(0, 1)
	converted := []fx.Converted{}
	charges := []rating.Charge{}
	for index, line := range lines {
		amount, _ := new(big.Rat).SetString(line.amount)
		fee, _ := new(big.Rat).SetString(line.fee)
		amounts.Add(amounts, amount)
		fees.Add(fees, fee)
		converted = append(converted, fx.Converted{Line: fmt.Sprintf("charge-%d", index+1), Kind: fx.ResultConverted, Currency: target, Amount: line.amount, AtQuoted: line.atQuoted, Fee: line.fee,
			Total: reportRatText(new(big.Rat).Add(amount, fee))})
		charges = append(charges, rating.Charge{Amount: "0"})
	}
	sourceRat, _ := new(big.Rat).SetString(total)
	groupTotal := new(big.Rat).Add(amounts, fees)
	group := fx.Group{Currency: target, Lines: len(lines), Source: sourceRat.RatString(), Amounts: reportRatText(amounts), Fees: reportRatText(fees), Total: reportRatText(groupTotal), AmountDifference: roundA, FeeDifference: roundF}
	c.view.Envelope.Input = in
	c.view.Envelope.Result.Charges = charges
	c.view.Envelope.FXResult = &fxCaptureResult{Currency: target, Total: reportRatText(groupTotal), Charges: fx.Charges{Result: fx.Result{Lines: converted}, Groups: []fx.Group{group}}}
	return c
}

func reportRatText(r *big.Rat) string {
	text := r.FloatString(6)
	text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	if text == "" || text == "-" || text == "-0" {
		return "0"
	}
	return text
}

func reportRat(t *testing.T, text string) *big.Rat {
	t.Helper()
	r, ok := new(big.Rat).SetString(text)
	if !ok {
		t.Fatalf("not a number %q", text)
	}
	return r
}

func reportFigures(t *testing.T, candidates ...reportCandidate) reportFiguresRead {
	t.Helper()
	out, err := reportFiguresOf(candidates)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func reportAmountOf(r *rand.Rand) string {
	cents := r.Int63n(2000000) - 400000
	return reportRatText(big.NewRat(cents, 100))
}

func TestReportFiguresNeverAddAcrossCurrenciesAndRollUpTheSameWay(t *testing.T) {
	currencies, bases := []string{"USD", "EUR", "KRW"}, []string{"billed", "effective"}
	for seed := range int64(reportSeeds) {
		r := rand.New(rand.NewSource(seed))
		candidates := []reportCandidate{}
		want := map[string]*big.Rat{}
		for index := range 1 + r.Intn(30) {
			currency, basis := currencies[r.Intn(3)], bases[r.Intn(2)]
			spec := reportSpec{id: fmt.Sprintf("c%03d", index), month: fmt.Sprintf("2026-%02d", 1+r.Intn(6)), basis: []string{reportFinal, reportProvisional}[r.Intn(2)],
				customer: fmt.Sprintf("cust-%d", r.Intn(4)), provider: []string{"", "aws", "azure"}[r.Intn(3)], currency: currency, costBasis: basis, total: reportAmountOf(r),
				costs: []string{reportAmountOf(r), reportAmountOf(r)}, issuance: []organizations.IssuancePath{organizations.ExternalInvoice, organizations.InternalChargeback}[r.Intn(2)],
				path: []rating.Path{rating.Resale, rating.Direct}[r.Intn(2)]}
			c := reportUnit(spec)
			candidates = append(candidates, c)
			key := fmt.Sprint(c.basis, currency, basis, reportKindOf(c.view.Envelope.Input), reportPathOf(c.view.Envelope.Input))
			if want[key] == nil {
				want[key] = new(big.Rat)
			}
			want[key].Add(want[key], reportRat(t, spec.total))
		}
		totals := map[string]string{}
		for _, by := range []string{reportByMonth, reportByCustomer, reportByProvider} {
			body, err := reportPageOf(reportQuery{by: by}, nil, candidates, func(id string) string { return "name " + id }, time.Unix(0, 0))
			if err != nil {
				t.Fatal(err)
			}
			totals[by] = fmt.Sprint(body.Totals)
			for _, basis := range []struct {
				name    string
				figures reportFiguresRead
			}{{reportFinal, body.Totals.Final}, {reportProvisional, body.Totals.Provisional}} {
				for _, m := range basis.figures.Margin {
					key := fmt.Sprint(basis.name, m.Currency, m.CostBasis, m.Kind, m.Path)
					if want[key] == nil || reportRat(t, m.Charge).Cmp(want[key]) != 0 {
						t.Fatalf("seed %d: %s charge %s, want %v", seed, key, m.Charge, want[key])
					}
					if m.Margin != "" {
						if m.Kind != reportKindSale || m.Path != reportPathResale || reportRat(t, m.Margin).Cmp(new(big.Rat).Sub(reportRat(t, m.Charge), reportRat(t, m.Cost))) != 0 {
							t.Fatalf("seed %d: margin %+v", seed, m)
						}
					}
				}
			}
		}
		if totals[reportByMonth] != totals[reportByCustomer] || totals[reportByMonth] != totals[reportByProvider] {
			t.Fatalf("seed %d: rollups differ", seed)
		}
	}
}

func TestReportFXIdentityHoldsAndLineRoundingIsNeverAdded(t *testing.T) {
	for seed := range int64(reportSeeds) {
		r := rand.New(rand.NewSource(seed))
		lines := []reportLine{}
		for range 1 + r.Intn(8) {
			amount := r.Int63n(400000) - 100000
			lines = append(lines, reportLine{amount: fmt.Sprint(amount), atQuoted: fmt.Sprint(amount - r.Int63n(50) + 10), fee: fmt.Sprint(r.Int63n(30) - 5)})
		}
		c := reportConverted("c1", "2026-12", "USD", "15.25", "KRW", "snap-1", lines, fmt.Sprint(r.Intn(3)-1), "0")
		got := reportFigures(t, c)
		if len(got.FX) != 1 || got.FX[0].Absent != "" {
			t.Fatalf("seed %d: fx %+v", seed, got.FX)
		}
		e := got.FX[0]
		sum := new(big.Rat).Add(reportRat(t, e.AtQuoted), reportRat(t, e.Spread))
		sum.Add(sum, reportRat(t, e.Fee))
		if sum.Cmp(reportRat(t, e.Billed)) != 0 || e.SourceTotal != "15.25" || e.Billed != got.Billed[0].Converted || got.Billed[0].Currency != "KRW" {
			t.Fatalf("seed %d: identity %+v %+v", seed, e, got.Billed)
		}
		spread := new(big.Rat)
		for _, line := range lines {
			spread.Add(spread, new(big.Rat).Sub(reportRat(t, line.amount), reportRat(t, line.atQuoted)))
		}
		if spread.Cmp(reportRat(t, e.Spread)) != 0 {
			t.Fatalf("seed %d: spread sign or value %s", seed, e.Spread)
		}
	}
}

func TestReportFXSourceIsAFractionComparedNeverSummed(t *testing.T) {
	c := reportConverted("c1", "2026-12", "USD", "10.005", "KRW", "snap-1", []reportLine{{"13507", "13500", "13"}}, "0", "0")
	if source := c.view.Envelope.FXResult.Charges.Groups[0].Source; source != "2001/200" {
		t.Fatalf("source %s", source)
	}
	got := reportFigures(t, c)
	if got.FX[0].Absent != "" || got.FX[0].SourceTotal != "10.005" || got.FX[0].Spread != "7" || got.FX[0].Fee != "13" || got.Billed[0].Total != "13520" {
		t.Fatalf("fractional source %+v %+v", got.FX, got.Billed)
	}
	c.view.Envelope.FXResult.Charges.Groups[0].Source = "4002/400"
	if got := reportFigures(t, c); got.FX[0].Absent != "" {
		t.Fatalf("an equal fraction %+v", got.FX)
	}
	c.view.Envelope.FXResult.Charges.Groups[0].Source = "2003/200"
	if got := reportFigures(t, c); got.FX[0].Absent != reportFXInconsistent || got.FX[0].Billed != "" || got.Billed[0].Absent != reportFXInconsistent || got.Billed[0].Total != "" {
		t.Fatalf("an unequal fraction %+v %+v", got.FX, got.Billed)
	}
}

func TestReportFXIntegrityChecksOmitThePairAndTheBilledEntry(t *testing.T) {
	good := func() reportCandidate {
		return reportConverted("c1", "2026-12", "USD", "15", "KRW", "snap-1", []reportLine{{"20000", "19900", "50"}, {"250", "249", "1"}}, "1", "0")
	}
	cases := map[string]func(c *reportCandidate){
		"binding missing": func(c *reportCandidate) { c.view.Envelope.Input.FX = nil },
		"result missing":  func(c *reportCandidate) { c.view.Envelope.FXResult = nil },
		"two groups": func(c *reportCandidate) {
			g := c.view.Envelope.FXResult.Charges.Groups
			c.view.Envelope.FXResult.Charges.Groups = append(g, g[0])
		},
		"profile currency":     func(c *reportCandidate) { c.view.Envelope.Input.Normalized.BillingProfile.Currency = "JPY" },
		"same currency":        func(c *reportCandidate) { c.view.Envelope.Result.Currency = "KRW" },
		"line count":           func(c *reportCandidate) { c.view.Envelope.Result.Charges = c.view.Envelope.Result.Charges[:1] },
		"line not converted":   func(c *reportCandidate) { c.view.Envelope.FXResult.Charges.Lines[0].Kind = fx.ResultHeld },
		"line currency":        func(c *reportCandidate) { c.view.Envelope.FXResult.Charges.Lines[0].Currency = "JPY" },
		"line total":           func(c *reportCandidate) { c.view.Envelope.FXResult.Charges.Lines[0].Total = "1" },
		"line amount text":     func(c *reportCandidate) { c.view.Envelope.FXResult.Charges.Lines[0].Amount = "1/3" },
		"group amounts":        func(c *reportCandidate) { c.view.Envelope.FXResult.Charges.Groups[0].Amounts = "1" },
		"group fees":           func(c *reportCandidate) { c.view.Envelope.FXResult.Charges.Groups[0].Fees = "1" },
		"group total":          func(c *reportCandidate) { c.view.Envelope.FXResult.Charges.Groups[0].Total = "1" },
		"recorded total":       func(c *reportCandidate) { c.view.Envelope.FXResult.Total = "1" },
		"rounding text":        func(c *reportCandidate) { c.view.Envelope.FXResult.Charges.Groups[0].AmountDifference = "x" },
		"group source":         func(c *reportCandidate) { c.view.Envelope.FXResult.Charges.Groups[0].Source = "16" },
		"spread not recorded":  func(c *reportCandidate) { c.view.Envelope.FXResult.Charges.Lines[1].AtQuoted = "" },
		"result currency":      func(c *reportCandidate) { c.view.Envelope.FXResult.Currency = "JPY" },
		"group currency":       func(c *reportCandidate) { c.view.Envelope.FXResult.Charges.Groups[0].Currency = "JPY" },
		"group line count":     func(c *reportCandidate) { c.view.Envelope.FXResult.Charges.Groups[0].Lines = 3 },
		"rounding fee text":    func(c *reportCandidate) { c.view.Envelope.FXResult.Charges.Groups[0].FeeDifference = "" },
		"line fee text":        func(c *reportCandidate) { c.view.Envelope.FXResult.Charges.Lines[0].Fee = "" },
		"line quoted fraction": func(c *reportCandidate) { c.view.Envelope.FXResult.Charges.Lines[0].AtQuoted = "1/2" },
	}
	other := reportConverted("c2", "2026-12", "EUR", "3", "KRW", "snap-2", []reportLine{{"4000", "3990", "4"}}, "0", "0")
	other.view.Envelope.Input.Normalized.BillingProfile.Currency = "KRW"
	unconverted := reportUnit(reportSpec{id: "c3", month: "2026-12", currency: "KRW", total: "700", costs: []string{"600"}})
	for name, change := range cases {
		c := good()
		change(&c)
		got := reportFigures(t, c, other, unconverted)
		var pair, second *reportFXRead
		for index := range got.FX {
			if got.FX[index].SourceCurrency == "EUR" {
				second = &got.FX[index]
			} else {
				pair = &got.FX[index]
			}
		}
		want := reportFXInconsistent
		if name == "spread not recorded" {
			want = reportSpreadMissing
		}
		if pair == nil || pair.Absent != want || pair.Billed != "" || pair.Spread != "" || pair.Candidates != 1 {
			t.Fatalf("%s: pair %+v", name, got.FX)
		}
		if second == nil || second.Absent != "" || second.Billed != "4004" {
			t.Fatalf("%s: another pair was affected %+v", name, got.FX)
		}
		key := c.view.Envelope.Input.Normalized.BillingProfile.Currency
		if key == "" && c.view.Envelope.FXResult != nil {
			key = c.view.Envelope.FXResult.Currency
		}
		for _, b := range got.Billed {
			if b.Currency == key && (b.Absent != reportFXInconsistent || b.Total != "") {
				t.Fatalf("%s: billed %+v", name, got.Billed)
			}
		}
	}
	got := reportFigures(t, good(), other, unconverted)
	if len(got.Billed) != 1 || got.Billed[0].Total != "25005" || got.Billed[0].Converted != "24305" || got.Billed[0].NotConverted != "700" {
		t.Fatalf("billed %+v", got.Billed)
	}
	if got.FX[1].RoundingAmount != "1" || got.FX[1].AtQuoted != "20149" || got.FX[1].Spread != "101" || got.FX[1].Fee != "51" || got.FX[1].Billed != "20301" {
		t.Fatalf("components %+v", got.FX[1])
	}
}

func TestReportMarginReasonsFollowTheRecordedPathsInOrder(t *testing.T) {
	cases := []struct {
		name     string
		issuance organizations.IssuancePath
		path     rating.Path
		cost     string
		reason   string
	}{
		{"sale resale", organizations.ExternalInvoice, rating.Resale, "USD", ""},
		{"no profile path", "none", rating.Direct, "EUR", reportPathMissing},
		{"chargeback", organizations.InternalChargeback, rating.Direct, "EUR", reportNotSale},
		{"direct", organizations.ExternalInvoice, rating.Direct, "EUR", reportNotResale},
		{"unknown policy path", organizations.ExternalInvoice, "none", "USD", reportNotResale},
		{"other currency", organizations.ExternalInvoice, rating.Resale, "EUR", billRunMarginAbsent},
	}
	for _, tc := range cases {
		c := reportUnit(reportSpec{id: "c", month: "2026-12", currency: "USD", total: "10", costs: []string{"8"}, issuance: tc.issuance, path: tc.path, costCurrency: tc.cost})
		if tc.issuance == "none" {
			c.view.Envelope.Input.Normalized.BillingProfile.Path = ""
		}
		if tc.path == "none" {
			c.view.Envelope.Input.Policy.Path = ""
		}
		m := reportFigures(t, c).Margin[0]
		if m.Absent != tc.reason || (tc.reason == "") != (m.Margin == "2" && m.Percent == "20") {
			t.Fatalf("%s: %+v", tc.name, m)
		}
		if tc.reason != "" && tc.reason != billRunMarginAbsent && m.Cost == "" && tc.cost == "USD" {
			t.Fatalf("%s: cost dropped %+v", tc.name, m)
		}
	}
}

func TestReportMarginPercentIsAbsentWhenTheChargeIsNotPositive(t *testing.T) {
	for _, total := range []string{"0", "-5"} {
		c := reportUnit(reportSpec{id: "c", month: "2026-12", currency: "USD", total: total, costs: []string{"2"}})
		m := reportFigures(t, c).Margin[0]
		if m.Margin == "" || m.Percent != "" || m.PercentAbsent != reportChargeNotAbove || m.Absent != "" {
			t.Fatalf("%s: %+v", total, m)
		}
		_, margins, err := billRunFigures([]billRunFigure{{currency: "USD", basis: "billed", charge: total, cost: "2", costable: true}})
		if err != nil {
			t.Fatal(err)
		}
		if total == "-5" && margins[0].Percent == "" {
			t.Fatalf("B08 keeps a signed percent for a negative charge (residual R11) %+v", margins[0])
		}
	}
}

func TestReportBilledIsKeyedByTheRecordedProfileCurrency(t *testing.T) {
	ok := reportUnit(reportSpec{id: "a", month: "2026-12", currency: "USD", total: "10", costs: []string{"8"}})
	mismatch := reportUnit(reportSpec{id: "b", month: "2026-12", currency: "EUR", total: "4", costs: []string{"1"}, profile: "USD"})
	got := reportFigures(t, ok)
	if len(got.Billed) != 1 || got.Billed[0].Currency != "USD" || got.Billed[0].NotConverted != "10" || got.Billed[0].Converted != "0" || got.Billed[0].Total != "10" {
		t.Fatalf("billed %+v", got.Billed)
	}
	got = reportFigures(t, ok, mismatch)
	if len(got.Billed) != 1 || got.Billed[0].Absent != reportBilledMismatch || got.Billed[0].Total != "" {
		t.Fatalf("mismatch %+v", got.Billed)
	}
	none := reportUnit(reportSpec{id: "c", month: "2026-12", currency: "USD", total: "1", costs: []string{"1"}})
	none.view.Envelope.Input.Normalized.BillingProfile.Currency = ""
	got = reportFigures(t, ok, none)
	if len(got.Billed) != 2 || got.Billed[0].Currency != "" || got.Billed[0].Absent != reportBilledNoCurrency || got.Billed[1].Total != "10" {
		t.Fatalf("not recorded %+v", got.Billed)
	}
}

func TestReportCursorRoundTripsAndFitsTheLongestMultiByteName(t *testing.T) {
	name := strings.Repeat("가", orgNameBytes/3)
	id := strings.Repeat("c", maxRequestID)
	for _, c := range []reportCursor{{by: reportByCustomer, basis: reportProvisional, key: name, id: id}, {by: reportByProvider, basis: reportFinal}, {by: reportByMonth, basis: reportFinal, key: "2026-12", id: "2026-12"}} {
		text := reportCursorText(c)
		back, ok := reportCursorOf(text)
		if !ok || back != c || len(text) > reportCursorChars || !reportCursorForm.MatchString(text) {
			t.Fatalf("cursor %q (%d) -> %+v %v", text, len(text), back, ok)
		}
	}
	long := reportCursorText(reportCursor{by: reportByCustomer, basis: reportFinal, key: strings.Repeat("k", reportKeyBytes), id: id})
	if len(long) != reportCursorChars {
		t.Fatalf("the bound is sized from the real limits: %d", len(long))
	}
	for _, bad := range []string{"", "!!", strings.Repeat("A", reportCursorChars+1), "AAAA", reportCursorText(reportCursor{by: reportByMonth, basis: reportFinal})[:3]} {
		if _, ok := reportCursorOf(bad); ok {
			t.Fatalf("accepted %q", bad)
		}
	}
	if !reportLess(reportByProvider, reportCursor{key: "zzz", id: "zzz"}, reportCursor{}) || reportLess(reportByProvider, reportCursor{}, reportCursor{key: "a", id: "a"}) {
		t.Fatal("not recorded providers sort last")
	}
}

func reportPagingWorld(count int) []reportCandidate {
	out := []reportCandidate{}
	for index := range count {
		out = append(out, reportUnit(reportSpec{id: fmt.Sprintf("c%03d", index), month: "2026-11", basis: reportProvisional, customer: fmt.Sprintf("cust-%03d", index), currency: "USD", total: "1", costs: []string{"1"}}))
	}
	return out
}

func TestReportPagesResumeBySortPositionWhenDataChanges(t *testing.T) {
	names := map[string]string{}
	label := func(id string) string {
		if name, ok := names[id]; ok {
			return name
		}
		return "Name " + id
	}
	candidates := reportPagingWorld(250)
	q := reportQuery{by: reportByCustomer}
	seen := map[string]bool{}
	first, err := reportPageOf(q, nil, candidates, label, time.Unix(0, 0))
	if err != nil || len(first.Rows) != reportPage || first.Next == "" || first.Totals.Provisional.Candidates != 250 {
		t.Fatalf("first page %d %q %v", len(first.Rows), first.Next, err)
	}
	for _, row := range first.Rows {
		seen[*row.Customer] = true
	}
	for index := range candidates[:50] {
		candidates[index].basis = reportFinal
	}
	names["cust-150"] = "Aaa renamed"
	cursor, ok := reportCursorOf(first.Next)
	if !ok {
		t.Fatal("cursor")
	}
	q.after = &cursor
	second, err := reportPageOf(q, nil, candidates, label, time.Unix(0, 0))
	if err != nil || len(second.Rows) != reportPage || *second.Rows[0].Customer != "cust-100" || second.Totals.Final.Candidates != 50 || second.Totals.Provisional.Candidates != 200 {
		t.Fatalf("second page %v %d %v", err, len(second.Rows), second.Totals)
	}
	for _, row := range second.Rows {
		if seen[*row.Customer] && row.Basis == reportProvisional {
			t.Fatalf("a row with an unchanged position repeated: %s", *row.Customer)
		}
		if *row.Customer == "cust-150" {
			t.Fatal("the renamed customer moved before the cursor")
		}
		seen[*row.Customer] = true
	}
	cursor, _ = reportCursorOf(second.Next)
	q.after = &cursor
	third, err := reportPageOf(q, nil, candidates, label, time.Unix(0, 0))
	if err != nil || third.Next != "" || len(third.Rows) != 49 {
		t.Fatalf("third page %v %d %q", err, len(third.Rows), third.Next)
	}
	gone := reportCursor{by: reportByCustomer, basis: reportProvisional, key: "Name cust-0995", id: "cust-0995"}
	q.after = &gone
	if rest, err := reportPageOf(q, nil, candidates, label, time.Unix(0, 0)); err != nil || len(rest.Rows) == 0 || *rest.Rows[0].Customer != "cust-100" {
		t.Fatalf("a cursor whose row is gone resumes after its position: %v", err)
	}
}

func TestReportProviderNamedNoneStaysApartFromNotRecorded(t *testing.T) {
	candidates := []reportCandidate{
		reportUnit(reportSpec{id: "a", month: "2026-11", provider: "", currency: "USD", total: "1", costs: []string{"1"}}),
		reportUnit(reportSpec{id: "b", month: "2026-11", provider: "none", currency: "USD", total: "2", costs: []string{"1"}}),
		reportUnit(reportSpec{id: "c", month: "2026-11", provider: "zeta", currency: "USD", total: "3", costs: []string{"1"}}),
	}
	body, err := reportPageOf(reportQuery{by: reportByProvider}, nil, candidates, func(string) string { return "" }, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, row := range body.Rows {
		got = append(got, fmt.Sprintf("%s:%v:%s", *row.Provider, *row.ProviderRecorded, row.Figures.Margin[0].Charge))
	}
	if strings.Join(got, " ") != "none:true:2 zeta:true:3 :false:1" {
		t.Fatalf("provider rows %v", got)
	}
	none := reportQuery{by: reportByProvider, providerSet: true, providerNone: true}
	named := reportQuery{by: reportByProvider, providerSet: true, provider: "none"}
	for q, want := range map[*reportQuery]string{&none: "a", &named: "b"} {
		kept := []string{}
		for _, c := range candidates {
			if q.keeps(c.customer, c.provider) {
				kept = append(kept, c.id)
			}
		}
		if strings.Join(kept, ",") != want {
			t.Fatalf("filter %+v kept %v", *q, kept)
		}
	}
}
