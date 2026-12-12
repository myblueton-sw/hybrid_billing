package server

import (
	"fmt"
	"math/big"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
)

func billRunRowOf(kind string) billRunFacts {
	approved := billRunApprovalFact{state: billRunApprovalApproved}
	switch kind {
	case billRunHeld:
		return billRunFacts{held: &billRunHeldRead{Stage: "issue", Reason: "dispute"}, current: []billRunApprovalFact{approved}}
	case billRunWaived:
		return billRunFacts{waived: true}
	case billRunInvoiced:
		return billRunFacts{invoiced: true, current: []billRunApprovalFact{approved}}
	case billRunApproved:
		return billRunFacts{current: []billRunApprovalFact{approved}}
	case billRunInReview:
		return billRunFacts{current: []billRunApprovalFact{{state: billRunApprovalPending}}}
	case billRunCalculated:
		return billRunFacts{current: []billRunApprovalFact{{state: billRunApprovalNone}}}
	case "stale_pending":
		return billRunFacts{stale: true}
	case "rejected":
		return billRunFacts{current: []billRunApprovalFact{{state: billRunApprovalNone, rejected: true}}}
	}
	return billRunFacts{}
}

func TestBillRunRowStatusFirstMatchWins(t *testing.T) {
	approved := billRunApprovalFact{state: billRunApprovalApproved}
	pending := billRunApprovalFact{state: billRunApprovalPending}
	none := billRunApprovalFact{state: billRunApprovalNone}
	held := &billRunHeldRead{Stage: "approve", Reason: "dispute"}
	for name, c := range map[string]struct {
		facts    billRunFacts
		status   string
		blockers []string
	}{
		"held before waived and invoiced":         {billRunFacts{held: held, waived: true, invoiced: true, current: []billRunApprovalFact{approved}}, billRunHeld, nil},
		"waived before invoiced":                  {billRunFacts{waived: true, invoiced: true}, billRunWaived, nil},
		"waived without a candidate":              {billRunFacts{waived: true}, billRunWaived, nil},
		"invoiced before approved":                {billRunFacts{invoiced: true, current: []billRunApprovalFact{approved}}, billRunInvoiced, nil},
		"approved":                                {billRunFacts{current: []billRunApprovalFact{approved}}, billRunApproved, nil},
		"every candidate approved":                {billRunFacts{current: []billRunApprovalFact{approved, approved}}, billRunApproved, nil},
		"pending":                                 {billRunFacts{current: []billRunApprovalFact{pending}}, billRunInReview, nil},
		"approved and pending":                    {billRunFacts{current: []billRunApprovalFact{approved, pending}}, billRunInReview, nil},
		"a candidate without a request":           {billRunFacts{current: []billRunApprovalFact{approved, none}}, billRunCalculated, nil},
		"calculated":                              {billRunFacts{current: []billRunApprovalFact{none}}, billRunCalculated, nil},
		"rejected":                                {billRunFacts{current: []billRunApprovalFact{{state: billRunApprovalNone, rejected: true}}}, billRunCalculated, []string{blockerApprovalRejected}},
		"rejected then pending again":             {billRunFacts{current: []billRunApprovalFact{{state: billRunApprovalPending, rejected: true}}}, billRunInReview, nil},
		"not calculated":                          {billRunFacts{}, billRunNotCalculated, nil},
		"stale candidate with a pending request":  {billRunFacts{stale: true}, billRunNotCalculated, []string{blockerChangedAfterCalc}},
		"stale beside a newer current candidate":  {billRunFacts{stale: true, current: []billRunApprovalFact{none}}, billRunCalculated, nil},
		"approved with the approve item open":     {billRunFacts{approveOpen: true, current: []billRunApprovalFact{approved}}, billRunApproved, []string{blockerApprovalNotRecord}},
		"in review with the approve item open":    {billRunFacts{approveOpen: true, current: []billRunApprovalFact{pending}}, billRunInReview, nil},
		"an approval no longer current":           {billRunFacts{current: []billRunApprovalFact{{state: billRunApprovalNone, stale: true}}}, billRunCalculated, []string{blockerApprovalStale}},
		"a stale approval and a rejection":        {billRunFacts{current: []billRunApprovalFact{{state: billRunApprovalNone, stale: true, rejected: true}}}, billRunCalculated, []string{blockerApprovalRejected, blockerApprovalStale}},
		"a stale approval beside a pending one":   {billRunFacts{current: []billRunApprovalFact{{state: billRunApprovalPending, stale: true}}}, billRunInReview, nil},
		"held keeps the rejected blocker visible": {billRunFacts{held: held, current: []billRunApprovalFact{{state: billRunApprovalNone, rejected: true}}}, billRunHeld, []string{blockerApprovalRejected}},
	} {
		status, blockers := billRunRowStatus(c.facts)
		if status != c.status || fmt.Sprint(blockers) != fmt.Sprint(append([]string{}, c.blockers...)) {
			t.Errorf("%s: %s %v, want %s %v", name, status, blockers, c.status, c.blockers)
		}
	}
}

func TestBillRunStatusTableOfTheDesign(t *testing.T) {
	for _, c := range []struct {
		rows    []string
		closed  bool
		status  string
		blocked map[int]string
	}{
		{rows: []string{billRunNotCalculated, billRunApproved}, status: billRunOpen},
		{rows: []string{billRunCalculated, billRunInReview}, status: billRunCalculated},
		{rows: []string{billRunInReview, billRunApproved}, status: billRunInReview},
		{rows: []string{billRunApproved, billRunWaived}, status: billRunApproved},
		{rows: []string{billRunApproved, billRunInvoiced}, status: billRunApproved},
		{rows: []string{billRunWaived, billRunWaived}, status: billRunApproved},
		{rows: []string{billRunApproved, billRunHeld}, status: billRunOpen},
		{rows: nil, status: billRunOpen},
		{rows: []string{"stale_pending", billRunApproved}, status: billRunOpen, blocked: map[int]string{0: blockerChangedAfterCalc}},
		{rows: []string{"rejected", billRunApproved}, status: billRunCalculated, blocked: map[int]string{0: blockerApprovalRejected}},
		{rows: []string{billRunApproved, billRunCalculated}, closed: true, status: billRunClosed},
		{rows: []string{billRunInvoiced, billRunInvoiced, billRunApproved, billRunWaived}, closed: true, status: billRunClosed},
	} {
		statuses := []string{}
		for index, kind := range c.rows {
			status, blockers := billRunRowStatus(billRunRowOf(kind))
			statuses = append(statuses, status)
			if want, ok := c.blocked[index]; ok != slices.Contains(blockers, want) || !ok && len(blockers) > 0 {
				t.Errorf("%v row %d: blockers %v", c.rows, index, blockers)
			}
		}
		if got := billRunRunStatus(true, c.closed, statuses); got != c.status {
			t.Errorf("%v closed %v: %s, want %s", c.rows, c.closed, got, c.status)
		}
	}
	if got := billRunRunStatus(false, false, []string{billRunApproved}); got != billRunNoRun {
		t.Fatal("a period without a cycle", got)
	}
}

func TestBillRunRunStatusIsTheLowestRankProperty(t *testing.T) {
	r := rand.New(rand.NewSource(20261212))
	for range 500 {
		rows := []string{}
		for range r.Intn(6) {
			rows = append(rows, billRunRowStatuses[r.Intn(len(billRunRowStatuses))])
		}
		lowest := 3
		for _, row := range rows {
			switch row {
			case billRunNotCalculated, billRunHeld:
				lowest = 0
			case billRunCalculated:
				lowest = min(lowest, 1)
			case billRunInReview:
				lowest = min(lowest, 2)
			}
		}
		want := []string{billRunOpen, billRunCalculated, billRunInReview, billRunApproved}[lowest]
		if len(rows) == 0 {
			want = billRunOpen
		}
		if got := billRunRunStatus(true, false, rows); got != want {
			t.Fatalf("%v: %s, want %s", rows, got, want)
		}
		if got := billRunRunStatus(true, true, rows); got != billRunClosed {
			t.Fatalf("closed %v: %s", rows, got)
		}
	}
}

func billRunRat(t *testing.T, text string) *big.Rat {
	t.Helper()
	v, ok := new(big.Rat).SetString(text)
	if !ok {
		t.Fatalf("not a number %q", text)
	}
	return v
}

func drawBillRunAmount(r *rand.Rand) string {
	whole := fmt.Sprint(r.Int63n(1_000_000_000_000))
	text := whole
	if scale := r.Intn(7); scale > 0 {
		digits := []byte{}
		for range scale {
			digits = append(digits, byte('0'+r.Intn(10)))
		}
		text += "." + string(digits)
	}
	if r.Intn(5) == 0 && strings.Trim(text, "0.") != "" {
		text = "-" + text
	}
	return text
}

func TestBillRunFiguresMarginIsChargeMinusCostPerCurrencyAndBasisProperty(t *testing.T) {
	currencies, bases := []string{"USD", "EUR", "KRW"}, []string{"billed", "effective"}
	for seed := int64(1); seed <= 300; seed++ {
		r := rand.New(rand.NewSource(seed))
		rows := make([][]billRunFigure, 1+r.Intn(4))
		all := []billRunFigure{}
		for index := range rows {
			for range r.Intn(4) {
				f := billRunFigure{currency: currencies[r.Intn(3)], basis: bases[r.Intn(2)], charge: drawBillRunAmount(r), cost: drawBillRunAmount(r), costable: r.Intn(8) != 0}
				if !f.costable {
					f.cost = ""
				}
				rows[index] = append(rows[index], f)
				all = append(all, f)
			}
		}
		statuses, billed, waived := []string{}, []billRunFigure{}, []billRunFigure{}
		for _, row := range rows {
			status := billRunRowStatuses[r.Intn(len(billRunRowStatuses))]
			statuses = append(statuses, status)
			if status == billRunWaived {
				waived = append(waived, row...)
			} else {
				billed = append(billed, row...)
			}
		}
		totalCharge, totalMargin, totalWaived, err := billRunTotals(statuses, rows)
		if err != nil {
			t.Fatal(seed, err)
		}
		billRunSameMoney(t, seed, "run total is the non-waived rows", totalCharge, billed)
		billRunSameMoney(t, seed, "waived component is the waived rows", totalWaived, waived)
		if onlyBilled, onlyMargin, _ := billRunFigures(billed); fmt.Sprint(onlyBilled, onlyMargin) != fmt.Sprint(totalCharge, totalMargin) {
			t.Fatalf("seed %d: run margin %v, billed rows %v", seed, totalMargin, onlyMargin)
		}
		runCharge, runMargin, err := billRunFigures(all)
		if err != nil {
			t.Fatal(seed, err)
		}
		wantCharge, wantCost, costable := map[string]*big.Rat{}, map[[2]string]*big.Rat{}, map[[2]string]bool{}
		groupCharge := map[[2]string]*big.Rat{}
		for _, f := range all {
			key := [2]string{f.currency, f.basis}
			if wantCharge[f.currency] == nil {
				wantCharge[f.currency] = new(big.Rat)
			}
			if groupCharge[key] == nil {
				groupCharge[key], wantCost[key], costable[key] = new(big.Rat), new(big.Rat), true
			}
			wantCharge[f.currency].Add(wantCharge[f.currency], billRunRat(t, f.charge))
			groupCharge[key].Add(groupCharge[key], billRunRat(t, f.charge))
			if f.costable {
				wantCost[key].Add(wantCost[key], billRunRat(t, f.cost))
			} else {
				costable[key] = false
			}
		}
		if len(runCharge) != len(wantCharge) || len(runMargin) != len(groupCharge) {
			t.Fatalf("seed %d: %v %v", seed, runCharge, runMargin)
		}
		for _, m := range runCharge {
			if billRunRat(t, m.Amount).Cmp(wantCharge[m.Currency]) != 0 {
				t.Fatalf("seed %d: charge %v, want %s", seed, m, wantCharge[m.Currency].RatString())
			}
		}
		for _, m := range runMargin {
			key := [2]string{m.Currency, m.CostBasis}
			if billRunRat(t, m.Charge).Cmp(groupCharge[key]) != 0 {
				t.Fatalf("seed %d: group charge %v", seed, m)
			}
			if !costable[key] {
				if m.Absent != billRunMarginAbsent || m.Margin != "" || m.Cost != "" {
					t.Fatalf("seed %d: margin without a cost %v", seed, m)
				}
				continue
			}
			want := new(big.Rat).Sub(groupCharge[key], wantCost[key])
			if m.Absent != "" || billRunRat(t, m.Cost).Cmp(wantCost[key]) != 0 || billRunRat(t, m.Margin).Cmp(want) != 0 {
				t.Fatalf("seed %d: margin %v, want %s", seed, m, want.RatString())
			}
			if groupCharge[key].Sign() == 0 {
				if m.Percent != "" {
					t.Fatalf("seed %d: a percentage of a zero charge %v", seed, m)
				}
				continue
			}
			exact := new(big.Rat).Mul(new(big.Rat).Quo(want, groupCharge[key]), big.NewRat(100, 1))
			gap := new(big.Rat).Sub(billRunRat(t, m.Percent), exact)
			if gap.Abs(gap).Cmp(big.NewRat(1, 200)) > 0 || strings.Contains(m.Percent, ".") && len(strings.SplitN(m.Percent, ".", 2)[1]) > 2 {
				t.Fatalf("seed %d: margin percent %s, exact %s", seed, m.Percent, exact.FloatString(6))
			}
		}
		summed := map[string]*big.Rat{}
		for _, row := range rows {
			rowCharge, _, err := billRunFigures(row)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range rowCharge {
				if summed[m.Currency] == nil {
					summed[m.Currency] = new(big.Rat)
				}
				summed[m.Currency].Add(summed[m.Currency], billRunRat(t, m.Amount))
			}
		}
		for currency, want := range wantCharge {
			if summed[currency] == nil || summed[currency].Cmp(want) != 0 {
				t.Fatalf("seed %d: rows sum to %v, run %s", seed, summed[currency], want.RatString())
			}
		}
	}
}

func TestBillRunAmountsAreExactDecimalText(t *testing.T) {
	for text, want := range map[string]string{"0": "0", "-0": "0", "1.50": "1.5", "0.001": "0.001", "-12.340": "-12.34", "100": "100"} {
		v, err := parseBillRunAmount(text)
		if err != nil || v.String() != want {
			t.Errorf("%s: %s %v", text, v, err)
		}
	}
	for _, bad := range []string{"", "01", "1.", ".5", "1e3", "+1", "1,0", strings.Repeat("9", 81)} {
		if _, err := parseBillRunAmount(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
	a, _ := parseBillRunAmount("0.1")
	b, _ := parseBillRunAmount("0.2")
	if got := a.plus(b, 1).String(); got != "0.3" {
		t.Fatal(got)
	}
	if got := a.plus(b, -1).String(); got != "-0.1" {
		t.Fatal(got)
	}
	if _, _, err := billRunFigures([]billRunFigure{{currency: "USD", basis: "billed", charge: "x", costable: true, cost: "1"}}); err == nil {
		t.Fatal("a malformed charge summed")
	}
}

func billRunSameMoney(t *testing.T, seed int64, label string, got []billRunMoney, rows []billRunFigure) {
	t.Helper()
	want := map[string]*big.Rat{}
	for _, f := range rows {
		if want[f.currency] == nil {
			want[f.currency] = new(big.Rat)
		}
		want[f.currency].Add(want[f.currency], billRunRat(t, f.charge))
	}
	if len(got) != len(want) {
		t.Fatalf("seed %d: %s: %v", seed, label, got)
	}
	for _, m := range got {
		if want[m.Currency] == nil || billRunRat(t, m.Amount).Cmp(want[m.Currency]) != 0 {
			t.Fatalf("seed %d: %s: %v", seed, label, m)
		}
	}
}

func TestBillRunMarginPercentRoundsHalfEvenToTwoDecimals(t *testing.T) {
	for _, c := range []struct{ margin, charge, want string }{
		{"1", "3", "33.33"}, {"2", "3", "66.67"}, {"-1", "3", "-33.33"}, {"-2", "3", "-66.67"},
		{"0.00125", "1", "0.12"}, {"0.00135", "1", "0.14"}, {"-0.00125", "1", "-0.12"}, {"-0.00135", "1", "-0.14"},
		{"5", "-10", "-50"}, {"0", "7", "0"}, {"15", "15", "100"}, {"1", "8", "12.5"},
	} {
		m, _ := parseBillRunAmount(c.margin)
		base, _ := parseBillRunAmount(c.charge)
		if got, ok := m.percentOf(base); !ok || got != c.want {
			t.Errorf("%s / %s: %s, want %s", c.margin, c.charge, got, c.want)
		}
	}
	m, _ := parseBillRunAmount("1")
	if got, ok := m.percentOf(billRunZero()); ok || got != "" {
		t.Fatal("a percentage of zero", got)
	}
	_, margins, err := billRunFigures([]billRunFigure{{currency: "USD", basis: "billed", charge: "0", cost: "1", costable: true}, {currency: "EUR", basis: "billed", charge: "10"}})
	if err != nil || margins[0].Percent != "" || margins[0].Absent == "" || margins[1].Percent != "" || margins[1].Margin != "-1" {
		t.Fatalf("absent percentages %+v %v", margins, err)
	}
}

func TestBillRunEvidenceFailuresSplitStaleFromUnavailable(t *testing.T) {
	for code, stale := range map[commands.Code]bool{commands.EvidenceStale: true, commands.PrerequisiteFailed: true, commands.DependencyUnavailable: false, commands.AuthorityUnavailable: false, commands.UnsupportedCapability: false} {
		got, err := billRunEvidenceStale(commands.Fail(code))
		if got != stale || (err == nil) != stale {
			t.Errorf("%s: stale %v, %v", code, got, err)
		}
	}
}
