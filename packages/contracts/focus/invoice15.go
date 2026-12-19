package focus

import (
	"errors"
	"math/big"
)

type Statement15 struct {
	Issuer, Account, Invoice, Currency, Start, End, Total string
	Details                                               map[string]string
}

type comparison15 struct {
	stated, usage big.Rat
	rows          int64
}

func (a *comparison15) add(n *big.Rat) {
	a.usage.Add(&a.usage, n)
	a.rows++
}

func (a *comparison15) within(units int64) bool {
	delta := new(big.Rat).Sub(&a.usage, &a.stated)
	delta.Abs(delta).Mul(delta, big.NewRat(units, 1))
	if delta.Cmp(big.NewRat(100, 1)) <= 0 {
		return true
	}
	return delta.Mul(delta, delta).Cmp(big.NewRat(a.rows, 4)) <= 0
}

type invoiceLine15 struct {
	comparison15
	category, first string
	mixed           bool
}

func (l Layout15) CheckIssuedInvoice(s Statement15, period []*string, details, usage [][]*string) error {
	if !l.payable || len(details) == 0 || len(details) != len(s.Details) || len(usage) < len(details) || !decimal15.MatchString(s.Total) {
		return errors.New("incomplete statement")
	}
	var units int64
	switch s.Currency {
	case "USD", "EUR":
		units = 100
	case "JPY", "KRW":
		units = 1
	default:
		return errors.New("unsupported billing currency")
	}
	if err := l.CheckRow("BillingPeriod", period); err != nil {
		return err
	}
	p := l.invoiceFields("BillingPeriod", period)
	if !s.sameWindow(p) || p["BillingPeriodStatus"] != "Closed" {
		return errors.New("closed period mismatch")
	}
	var total, net comparison15
	lines := map[string]*invoiceLine15{}
	type skuTerms struct{ parent, unit, category string }
	prices := map[[2]string]skuTerms{}
	for _, dataset := range []string{"InvoiceDetail", "CostAndUsage"} {
		rows := details
		if dataset == "CostAndUsage" {
			rows = usage
		}
		for _, cells := range rows {
			if err := l.CheckRow(dataset, cells); err != nil {
				return err
			}
			f := l.invoiceFields(dataset, cells)
			id := f["InvoiceDetailId"]
			if !s.sameWindow(f) || id == "" || s.Invoice == "" || f["InvoiceId"] != s.Invoice || f["BillingAccountId"] != s.Account || f["BillingCurrency"] != s.Currency {
				return errors.New("invoice scope mismatch")
			}
			cat := f["ChargeCategory"]
			switch cat {
			case "Usage", "Purchase", "Tax", "Credit", "Adjustment":
			default:
				return errors.New("unknown charge category")
			}
			amount, ok := new(big.Rat).SetString(f["BilledCost"])
			if !ok {
				return errors.New("missing billed cost")
			}
			line := lines[id]
			if dataset == "InvoiceDetail" {
				if f["InvoiceDetailCreated"] > p["BillingPeriodLastUpdated"] {
					return errors.New("detail created after period close")
				}
				if line != nil || f["InvoiceIssueStatus"] != "Issued" || !decimal15.MatchString(s.Details[id]) {
					return errors.New("duplicate, provisional or unmatched detail")
				}
				line = &invoiceLine15{category: cat}
				line.stated.SetString(s.Details[id])
				if amount.Cmp(&line.stated) != 0 {
					return errors.New("statement line mismatch")
				}
				lines[id] = line
				total.stated.Add(&total.stated, amount)
				if cat != "Tax" {
					net.stated.Add(&net.stated, amount)
				}
				continue
			}
			if price := f["SkuPriceId"]; price != "" {
				key := [2]string{f["ServiceProviderName"], price}
				prev := prices[key]
				if sku := f["SkuId"]; sku != "" {
					if prev.parent != "" && prev.parent != sku {
						return errors.New("inconsistent SKU parent")
					}
					prev.parent = sku
				}
				if unit := f["PricingUnit"]; unit != "" {
					if prev.unit != "" && prev.unit != unit {
						return errors.New("inconsistent SKU pricing unit")
					}
					prev.unit = unit
				}
				if cat == "Usage" || cat == "Purchase" {
					if prev.category != "" && prev.category != cat {
						return errors.New("inconsistent SKU charge category")
					}
					prev.category = cat
				}
				prices[key] = prev
			}
			if line == nil || (cat == "Tax") != (line.category == "Tax") {
				return errors.New("unmatched usage or tax")
			}
			if line.rows == 0 {
				line.first = cat
			}
			line.mixed = line.mixed || line.first != cat
			line.add(amount)
			total.add(amount)
			if cat != "Tax" {
				net.add(amount)
			}
		}
	}
	expected, _ := new(big.Rat).SetString(s.Total)
	if total.stated.Cmp(expected) != 0 {
		return errors.New("statement total mismatch")
	}
	for _, line := range lines {
		if line.rows == 0 || line.mixed && line.category != "Usage" || !line.mixed && line.category != line.first {
			return errors.New("missing or misclassified usage")
		}
	}
	for _, line := range lines {
		if !line.within(units) {
			return errors.New("detail variance")
		}
	}
	if !net.within(units) {
		return errors.New("non-tax variance")
	}
	if !total.within(units) {
		return errors.New("invoice variance")
	}
	return nil
}

func (s Statement15) sameWindow(f map[string]string) bool {
	return f["InvoiceIssuerName"] == s.Issuer && f["BillingPeriodStart"] == s.Start && f["BillingPeriodEnd"] == s.End
}

func (l Layout15) invoiceFields(dataset string, cells []*string) map[string]string {
	f := map[string]string{}
	for i, c := range l.fields[dataset] {
		switch c.ID {
		case "SkuPriceId", "SkuId", "ServiceProviderName", "PricingUnit", "InvoiceDetailCreated", "BillingPeriodLastUpdated", "InvoiceIssuerName", "BillingPeriodStart", "BillingPeriodEnd", "BillingPeriodStatus", "InvoiceId", "InvoiceDetailId", "InvoiceIssueStatus", "BillingAccountId", "BillingCurrency", "ChargeCategory", "BilledCost":
			if cells[i] != nil {
				f[c.ID] = *cells[i]
			}
		}
	}
	return f
}
