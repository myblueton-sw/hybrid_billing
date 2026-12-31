package main

import (
	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
	"net/url"
	"testing"
)

func TestInternalMonth(t *testing.T) {
	l := ledgerCopy["ko"]
	rows := []focusread.ServiceCost{{Currency: "USD", Amount: "-12.355", Total: true}}
	f := url.Values{"invoice": {"INV-1"}, "amount": {"-12.35"}, "contracts": {"A C1 1\nB C2 1\nC C3 1\nD C4 1\nE C5 1"}}
	s := calculate(rows, f, l)
	if s.Status != l.Different || s.Total != "-12.36" || s.Lines[0].Amount.String() != "-2.48" || s.Difference != "-0.005" || s.Rounding != "0.005" {
		t.Fatal(s)
	}
	f.Set("amount", "-12.355")
	if calculate(rows, f, l).Status != l.Match {
		t.Fatal("exact")
	}
	f.Del("amount")
	f.Del("invoice")
	if s = calculate(rows, f, l); s.Status != l.Pending || len(s.Lines) != 5 {
		t.Fatal("provisional")
	}
	for _, bad := range []string{"A C1 1\nA C1 2", "A C1 0", "A C1 0.5", "A C1 -2"} {
		f.Set("contracts", bad)
		if calculate(rows, f, l).Error != l.Bad {
			t.Fatal("weight")
		}
	}
	if calculate(append(rows, focusread.ServiceCost{Currency: "EUR", Amount: "1", Total: true}), f, l).Error != l.Unsupported {
		t.Fatal("currency")
	}
}
