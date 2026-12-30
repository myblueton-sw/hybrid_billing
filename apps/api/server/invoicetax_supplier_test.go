package server

import (
	"fmt"
	"math/rand"
	"testing"
)

func TestInvoiceTaxSupplier(t *testing.T) {
	base := supplierTaxEvidence{Row: "item", Currency: "USD", Scale: "2", Placement: "embedded", Recovery: "recoverable", PassThrough: "exclude", Source: "110", Net: "100", Tax: "10", Gross: "110"}
	for _, change := range []func(*supplierTaxEvidence){
		func(s *supplierTaxEvidence) { s.Currency = "KRW" }, func(s *supplierTaxEvidence) { s.Scale = "0" },
		func(s *supplierTaxEvidence) { s.Source = "100" }, func(s *supplierTaxEvidence) { s.Gross = "111" },
		func(s *supplierTaxEvidence) { s.Recovery = "" }, func(s *supplierTaxEvidence) { s.PassThrough = "" },
		func(s *supplierTaxEvidence) { s.Placement = "unknown" }, func(s *supplierTaxEvidence) { s.Tax = "10.001" },
		func(s *supplierTaxEvidence) { s.TaxRow = "row" }, func(s *supplierTaxEvidence) { s.Placement = "separate"; s.Source = s.Net },
		func(s *supplierTaxEvidence) {
			s.Placement = "separate"
			s.Source = s.Net
			s.TaxRow = s.Row
			s.SeparateTax = s.Tax
		},
		func(s *supplierTaxEvidence) {
			s.Placement = "separate"
			s.Source = s.Net
			s.TaxRow = "another"
			s.SeparateTax = "11"
		},
	} {
		bad := base
		change(&bad)
		if bad.matches("100", "USD", 2, map[string]bool{}) {
			t.Fatalf("unexpected acceptance %+v", bad)
		}
	}
	for seed := int64(0); seed < 1000; seed++ {
		rng := rand.New(rand.NewSource(seed))
		net, tax := rng.Intn(100000), 1+rng.Intn(1000)
		s := base
		s.Net, s.Tax, s.Gross = fmt.Sprint(net), fmt.Sprint(tax), fmt.Sprint(net+tax)
		s.Source = s.Gross
		switch seed % 3 {
		case 1:
			s.Placement = "excluded"
			s.Source = s.Net
		case 2:
			s.Placement = "separate"
			s.Source = s.Net
			s.TaxRow = "tax"
			s.SeparateTax = s.Tax
		}
		for _, recoverable := range []bool{true, false} {
			if !recoverable {
				s.Recovery = "nonrecoverable"
			}
			for _, include := range []bool{false, true} {
				s.PassThrough = "exclude"
				if include {
					s.PassThrough = "include"
				}
				for _, cost := range []string{s.Net, s.Gross, fmt.Sprint(net + 2*tax)} {
					want := (!include && cost == s.Net) || (include && !recoverable && cost == s.Gross)
					if s.matches(cost, "USD", 2, map[string]bool{}) != want {
						t.Fatalf("seed %d %+v cost %s", seed, s, cost)
					}
				}
			}
		}
	}
}
