package server

import (
	"fmt"
	"math/big"
	"math/rand"
	"slices"
	"strings"
	"testing"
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
