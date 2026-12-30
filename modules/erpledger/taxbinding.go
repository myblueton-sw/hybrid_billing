package erpledger

import (
	"encoding/hex"
	"strings"
)

func TaxBinding(workspace string, sub Submission) string {
	texts := []string{"erp_approved_tax_v1", workspace, sub.Key, sub.Connection, sub.Purpose, sub.Customer, sub.Period, sub.Path, sub.Anchor, sub.TaxCandidate, sub.TaxApproval, sub.TaxGross}
	for _, l := range sub.Lines {
		texts = append(texts, l.ID, l.Source, l.Product, l.TaxCode, l.Quantity, l.Net, l.Tax)
	}
	return hashOf(texts...)
}

func validTaxBinding(workspace string, sub Submission) bool {
	if sub.TaxCandidate == "" && sub.TaxApproval == "" && sub.TaxGross == "" && sub.TaxBinding == "" {
		return true
	}
	if sub.Purpose != PurposeInvoice || sub.Path != PathDirect || len(sub.TaxGross) == 0 || len(sub.TaxGross) > maxNumberBytes {
		return false
	}
	for _, d := range []string{sub.TaxApproval, sub.TaxCandidate, sub.TaxBinding} {
		if len(d) != 64 || strings.ToLower(d) != d {
			return false
		}
		if _, err := hex.DecodeString(d); err != nil {
			return false
		}
	}
	return sub.TaxBinding == TaxBinding(workspace, sub)
}
