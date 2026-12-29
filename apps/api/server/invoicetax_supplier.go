package server

import (
	"math/big"
	"strconv"
)

type supplierTaxEvidence struct {
	Row, TaxRow, Currency, Scale         string
	Placement, Recovery, PassThrough     string
	Source, SeparateTax, Net, Tax, Gross string
}

func (s supplierTaxEvidence) matches(cost, currency string, scale int, used map[string]bool) bool {
	if !validRequestID(s.Row) || used[s.Row] || s.Currency != currency || s.Scale != strconv.Itoa(scale) {
		return false
	}
	used[s.Row] = true
	net, n := correctionParse(s.Net, scale)
	tax, t := correctionParse(s.Tax, scale)
	gross, g := correctionParse(s.Gross, scale)
	source, a := correctionParse(s.Source, scale)
	rated, r := correctionParse(cost, scale)
	if !n || !t || !g || !a || !r || new(big.Int).Add(net, tax).Cmp(gross) != 0 {
		return false
	}
	if s.Placement != "separate" && (s.TaxRow != "" || s.SeparateTax != "") {
		return false
	}
	switch s.Placement {
	case "embedded":
		if source.Cmp(gross) != 0 {
			return false
		}
	case "separate":
		separate, ok := correctionParse(s.SeparateTax, scale)
		if !ok || !validRequestID(s.TaxRow) || used[s.TaxRow] || separate.Cmp(tax) != 0 || source.Cmp(net) != 0 {
			return false
		}
		used[s.TaxRow] = true
	case "excluded":
		if source.Cmp(net) != 0 {
			return false
		}
	default:
		return false
	}
	if s.Recovery != "recoverable" && s.Recovery != "nonrecoverable" {
		return false
	}
	switch s.PassThrough {
	case "include":
		return s.Recovery == "nonrecoverable" && rated.Cmp(gross) == 0
	case "exclude":
		return rated.Cmp(net) == 0
	default:
		return false
	}
}
