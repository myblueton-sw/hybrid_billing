package focus

import (
	"errors"
	"math/big"
	"slices"
)

var allowed15 = map[string][]string{
	"BillingPeriodStatus":                   {"Open", "Closed"},
	"InvoiceIssueStatus":                    {"Open", "Issued", "Voided"},
	"ChargeCategory":                        {"Usage", "Purchase", "Tax", "Credit", "Adjustment"},
	"ChargeClass":                           {"Correction"},
	"ChargeFrequency":                       {"One-Time", "Recurring", "Usage-Based"},
	"CommitmentDiscountCategory":            {"Spend", "Usage"},
	"CommitmentDiscountStatus":              {"Used", "Unused"},
	"CapacityReservationStatus":             {"Used", "Unused"},
	"PricingCategory":                       {"Standard", "Dynamic", "Committed", "Other"},
	"PricingCurrencyCategory":               {"Payable", "Consumable"},
	"PurchasePaymentModel":                  {"No Upfront", "Partial Upfront", "All Upfront"},
	"ContractCommitmentCategory":            {"Spend", "Usage"},
	"ContractCommitmentLifecycleStatus":     {"Proposed", "Pending", "Active", "Exhausted", "Expired", "Canceled", "Superseded"},
	"ContractCommitmentBenefitCategory":     {"Discount", "Entitlement", "Availability", "Other"},
	"ContractCommitmentOfferCategory":       {"Public", "Negotiated"},
	"ContractCommitmentFulfillmentInterval": {"Hourly", "Daily", "Weekly", "Monthly", "Quarterly", "Semi-Annual", "Annual", "Full Period", "Transactional", "Custom"},
	"ContractCommitmentPaymentInterval":     {"One-Time", "Monthly", "Quarterly", "Semi-Annual", "Annual", "Custom"},
	"ContractCommitmentModel":               {"Continuous", "Discontinuous"},
	"ContractCommitmentPaymentModel":        {"No Upfront", "Partial Upfront", "All Upfront"},
}

func rowRules15(dataset string, f map[string]string) error {
	if f[dataset+"LastUpdated"] < f[dataset+"Created"] {
		return errors.New("update precedes creation")
	}
	switch dataset {
	case "SkuPrice":
		price, ok := new(big.Rat).SetString(f["UnitPrice"])
		if !ok || price.Sign() < 0 {
			return errors.New("invalid SKU unit price")
		}
		switch f["ChargeCategory"] {
		case "Purchase":
			if f["PurchasePaymentModel"] == "" {
				return errors.New("missing purchase model")
			}
		case "Usage", "Credit":
			if f["PurchasePaymentModel"] != "" || f["PurchaseDurationType"] != "" {
				return errors.New("unexpected purchase terms")
			}
		default:
			return errors.New("invalid SKU charge category")
		}
		switch f["UnitPriceType"] {
		case "List":
			if f["ContractId"] != "" {
				return errors.New("list price has contract")
			}
		case "Base", "Contracted":
			if f["ContractId"] == "" {
				return errors.New("missing price contract")
			}
		}
		if f["QuantityTierMinimum"] == "" && f["QuantityTierMaximum"] == "" {
			return nil
		}
		min, ok := new(big.Rat).SetString(f["QuantityTierMinimum"])
		if !ok || min.Sign() < 0 {
			return errors.New("invalid minimum quantity")
		}
		if v := f["QuantityTierMaximum"]; v != "" {
			max, ok := new(big.Rat).SetString(v)
			if !ok || max.Cmp(min) <= 0 {
				return errors.New("invalid maximum quantity")
			}
		}
	case "ContractCommitment":
		if f["ContractCommitmentCategory"] == "Spend" && (f["BillingCurrency"] == "" || f["ContractCommitmentCost"] == "" || f["PricingCurrency"] != "" && f["PricingCurrencyContractCommitmentCost"] == "") {
			return errors.New("missing spend commitment cost or currency")
		}
		quantity := f["ContractCommitmentQuantity"] != ""
		if quantity != (f["ContractCommitmentUnit"] != "") || !quantity && f["ContractCommitmentCategory"] == "Usage" {
			return errors.New("missing commitment quantity or unit")
		}
		if f["ContractCommitmentModel"] == "Continuous" && f["ContractCommitmentFulfillmentInterval"] == "Full Period" {
			return errors.New("invalid fulfillment interval")
		}
		benefit, discount := f["ContractCommitmentBenefitCategory"], f["ContractCommitmentDiscountPercentage"]
		if benefit == "Discount" && discount == "" || benefit == "Availability" && discount != "" {
			return errors.New("invalid discount applicability")
		}
		one := big.NewRat(1, 1)
		if discount != "" {
			d, ok := new(big.Rat).SetString(discount)
			if !ok || d.Sign() < 0 || d.Cmp(one) > 0 {
				return errors.New("invalid discount percentage")
			}
		}
		model := f["ContractCommitmentPaymentModel"]
		if model == "All Upfront" && f["ContractCommitmentPaymentInterval"] != "One-Time" {
			return errors.New("invalid upfront interval")
		}
		if f["ContractCommitmentPaymentUpfrontPercentage"] == "" && model != "Partial Upfront" {
			return nil
		}
		upfront, ok := new(big.Rat).SetString(f["ContractCommitmentPaymentUpfrontPercentage"])
		if !ok {
			return errors.New("invalid upfront percentage")
		}

		if model == "All Upfront" && upfront.Cmp(one) != 0 ||
			model == "Partial Upfront" && (upfront.Sign() <= 0 || upfront.Cmp(one) >= 0) ||
			model == "No Upfront" && upfront.Sign() != 0 {
			return errors.New("invalid upfront terms")
		}
	}
	return nil
}

func allowedValue15(id, value string) bool {
	values, ok := allowed15[id]
	return !ok || slices.Contains(values, value)
}

func costRules15(fields []column15, f map[string]string) error {
	has := func(id string) bool { return slices.ContainsFunc(fields, func(c column15) bool { return c.ID == id }) }
	category := f["ChargeCategory"]
	usage := category == "Usage"
	regular := f["ChargeClass"] != "Correction" && (usage || category == "Purchase")
	consumed, priced := f["ConsumedQuantity"] != "", f["PricingQuantity"] != ""
	if consumed != (f["ConsumedUnit"] != "") || priced != (f["PricingUnit"] != "") {
		return errors.New("quantity and unit must occur together")
	}
	unused := f["CommitmentDiscountStatus"] == "Unused"
	if consumed && (!usage || unused) || usage && !unused && regular && has("ConsumedQuantity") && !consumed {
		return errors.New("invalid consumed quantity")
	}
	if regular && !priced || category == "Tax" && priced {
		return errors.New("invalid pricing quantity")
	}
	if has("SkuPriceId") && f["SkuPriceId"] == "" && (priced || consumed) {
		return errors.New("quantity without SKU price")
	}
	for _, id := range []string{"SkuId", "SkuPriceId"} {
		if regular && has(id) && f[id] == "" || category == "Tax" && f[id] != "" {
			return errors.New("invalid charge SKU")
		}
	}
	if category == "Purchase" && f["ChargeFrequency"] == "Usage-Based" {
		return errors.New("usage frequency on purchase")
	}
	if has("PricingCategory") {
		present := f["PricingCategory"] != ""
		if regular && !present || present && (category == "Tax" || has("SkuPriceId") && f["SkuPriceId"] == "") {
			return errors.New("invalid pricing category applicability")
		}
	}
	for _, id := range []string{"ListUnitPrice", "ContractedUnitPrice", "PricingCurrencyListUnitPrice", "PricingCurrencyContractedUnitPrice"} {
		if !has(id) {
			continue
		}
		value := f[id]
		if value == "" {
			if regular || f["SkuPriceId"] != "" {
				return errors.New("missing charge unit price")
			}
			continue
		}
		price, ok := new(big.Rat).SetString(value)
		if category == "Tax" || has("SkuPriceId") && f["SkuPriceId"] == "" || !ok || price.Sign() < 0 {
			return errors.New("invalid charge unit price")
		}
	}
	if has("CommitmentDiscountId") && has("CommitmentDiscountStatus") {
		discount, status := f["CommitmentDiscountId"], f["CommitmentDiscountStatus"]
		if discount == "" && status != "" || discount != "" && usage && status == "" {
			return errors.New("invalid commitment status")
		}
		if usage && unused && has("ResourceId") && f["ResourceId"] != discount {
			return errors.New("unused commitment resource mismatch")
		}
	}
	if category == "Credit" || category == "Tax" {
		billed, ok := new(big.Rat).SetString(f["BilledCost"])
		if !ok {
			return errors.New("invalid billed cost")
		}
		for _, id := range []string{"EffectiveCost", "ListCost", "ContractedCost"} {
			if category == "Tax" && id != "EffectiveCost" {
				continue
			}
			amount, ok := new(big.Rat).SetString(f[id])
			if !ok || billed.Cmp(amount) != 0 {
				return errors.New("charge cost basis mismatch")
			}
		}
	}
	return nil
}
