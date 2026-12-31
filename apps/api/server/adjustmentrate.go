package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/adjustments"
	"strings"
)

func matchesBaseRate(v adjustments.View, a adjustments.Entry, f map[string]string) bool {
	basis := f["input_basis"]
	if basis != "base_line" && basis != "base_scope" {
		return true
	}
	b := v.Draft.Base
	if !validEntryMetadata(f) || b.Scale < 0 || b.Scale > 4 || a.Line == monthlyDocumentLine {
		return false
	}
	rate, ok := correctionParse(f["input_rate"], 4)
	if !ok || rate.Sign() <= 0 || rate.Int64() > 1000000 || !rate.IsInt64() {
		return false
	}
	commitment := func(id string) bool {
		return strings.HasPrefix(id, "discount-ri-") || strings.HasPrefix(id, "discount-sp-")
	}
	var source adjustments.SourceLine
	count := 0
	for _, l := range v.Draft.Lines {
		if l.ID == monthlyDocumentLine {
			continue
		}
		count++
		if l.ID == a.Line {
			source = l
		}
	}
	if source.ID == "" || basis == "base_scope" && count != 1 {
		return false
	}
	if commitment(a.ID) {
		if source.Charge == "monthly-bundle" {
			return false
		}
		for _, e := range v.Entries {
			if e.Active && e.Entry.Line == a.Line && commitment(e.Entry.ID) {
				return false
			}
		}
	}
	n, err := adjustmentNumber(source.Amount, b.Scale)
	if err != nil || n.Sign() <= 0 {
		return false
	}
	if strings.HasPrefix(a.ID, "discount-") {
		rate.Neg(rate)
	}
	actual, err := adjustmentNumber(a.Amount, b.Scale)
	return err == nil && b.MatchesRate(n, rate, actual)
}

func currentRateBasis(f map[string]string) bool {
	basis := f["input_basis"]
	if strings.HasPrefix(f["entry"], "discount-ri-") || strings.HasPrefix(f["entry"], "discount-sp-") {
		return basis == "base_line"
	}
	return basis == "" || basis == "base_line" || basis == "base_scope"
}
