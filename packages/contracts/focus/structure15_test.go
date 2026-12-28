package focus

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func model15(t *testing.T, all bool) (map[string]bool, []Header15) {
	t.Helper()
	c, err := catalogue()
	if err != nil {
		t.Fatal(err)
	}
	flags := map[string]bool{}
	for _, name := range c.Conditions {
		flags[name] = all
	}
	headers := []Header15{}
	for _, d := range c.Datasets {
		if !all && d.Requires != "" {
			continue
		}
		h := Header15{Version: Version15, Dataset: d.ID}
		for _, col := range d.Columns {
			if all || col.Level == "Mandatory" {
				h.Columns = append(h.Columns, col.ID)
			}
		}
		headers = append(headers, h)
	}
	return flags, headers
}
func TestStructure15(t *testing.T) {
	b := Contract15()
	disk, err := os.ReadFile("1.5.json")
	if err != nil || !slices.Equal(b, disk) {
		t.Fatal(err)
	}
	b[0] = 0
	c, err := catalogue()
	if err != nil || len(c.Datasets) != 5 || len(c.Conditions) != 26 {
		t.Fatal(err)
	}
	for i, d := range c.Datasets {
		if len(d.Columns) != []int{69, 6, 22, 30, 23}[i] {
			t.Fatal(d.ID)
		}
	}
	flags, headers := model15(t, false)
	if l, err := LayoutFor15(Digest15, flags, headers); err != nil || l.IncludesPreview() || len(headers[0].Columns) != 21 {
		t.Fatal(err)
	}
	for _, bad := range []string{"ProviderName", "BilledCost", "x_", "private-value"} {
		h := headers[0]
		h.Columns = append(slices.Clone(h.Columns), bad)
		if _, err := LayoutFor15(Digest15, flags, []Header15{h}); err == nil || strings.Contains(err.Error(), "private-value") {
			t.Fatal(err)
		}
	}
	if _, err := LayoutFor15(Digest12, flags, headers); err == nil {
		t.Fatal("digest")
	}
	delete(flags, "Regions")
	if _, err := LayoutFor15(Digest15, flags, headers); err == nil {
		t.Fatal("implicit condition")
	}
	flags, headers = model15(t, true)
	l, err := LayoutFor15(Digest15, flags, headers)
	if err != nil || !l.IncludesPreview() {
		t.Fatal(err)
	}
	for i, h := range headers {
		bad := slices.Clone(headers)
		bad[i].Version = Version12
		if _, err := LayoutFor15(Digest15, flags, bad); err == nil {
			t.Fatal("mixed version")
		}
		if _, err := LayoutFor15(Digest15, flags, slices.Delete(slices.Clone(headers), i, i+1)); err == nil {
			t.Fatal(h.Dataset)
		}
		for j, col := range c.Datasets[i].Columns {
			bad = slices.Clone(headers)
			bad[i].Columns = slices.Delete(slices.Clone(h.Columns), j, j+1)
			if _, err := LayoutFor15(Digest15, flags, bad); (err == nil) != (col.Level == "Recommended") {
				t.Fatal(col.ID, err)
			}
			for _, k := range col.When {
				flags[k] = false
				if _, err := LayoutFor15(Digest15, flags, bad); err != nil {
					t.Fatal(col.ID, k, err)
				}
				flags[k] = true
			}
		}
	}
	if _, err := LayoutFor15(Digest15, flags, append(headers, headers[0])); err == nil {
		t.Fatal("duplicate dataset")
	}
}
func TestStructure15Values(t *testing.T) {
	flags, headers := model15(t, true)
	l, err := LayoutFor15(Digest15, flags, headers)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range headers {
		cells := []*string{}
		for _, col := range l.fields[h.Dataset] {
			v := "value"
			switch col.Kind {
			case "Decimal":
				v = "-9007199254740993.123456789012345678"
			case "Object":
				v = `{"example":12345678901234567890}`
			case "Array":
				v = "[]"
			case "Date/Time":
				v = "2026-01-01T00:00:00Z"
				if strings.HasSuffix(col.ID, "End") {
					v = "2026-02-01T00:00:00Z"
				}
			case "String":
				if strings.HasSuffix(col.ID, "Currency") {
					v = "USD"
				}
			}
			if example, ok := examples15[col.ID]; ok {
				v = example
			}
			if choices := allowed15[col.ID]; len(choices) > 0 {
				v = choices[0]
			}
			switch col.ID {
			case "ContractCommitmentPaymentUpfrontPercentage", "QuantityTierMinimum":
				v = "0"
			case "ListUnitPrice", "ContractedUnitPrice", "PricingCurrencyListUnitPrice", "PricingCurrencyContractedUnitPrice", "UnitPrice", "QuantityTierMaximum", "ContractCommitmentDiscountPercentage":
				v = "1"
			case "UnitPriceType":
				v = "Contracted"
			case "ChargeCategory":
				if h.Dataset == "SkuPrice" {
					v = "Purchase"
				}
			}
			cells = append(cells, &v)
		}
		if err := l.CheckRow(h.Dataset, cells); err != nil {
			t.Fatal(err)
		}
		if l.CheckRow(h.Dataset, cells[1:]) == nil {
			t.Fatal("width")
		}
		for i, col := range l.fields[h.Dataset] {
			original := cells[i]
			if _, found := allowed15[col.ID]; found {
				invalid := "invalid"
				cells[i] = &invalid
				if l.CheckRow(h.Dataset, cells) == nil {
					t.Fatal(col.ID)
				}
				cells[i] = original
			}
			if col.ID == h.Dataset+"LastUpdated" {
				earlier := "2025-01-01T00:00:00Z"
				cells[i] = &earlier
				if l.CheckRow(h.Dataset, cells) == nil {
					t.Fatal(col.ID)
				}
				cells[i] = original
			}
			cells[i] = nil
			nullable := col.Nullable
			switch h.Dataset {
			case "CostAndUsage":
				switch col.ID {
				case "ListUnitPrice", "ContractedUnitPrice", "PricingCurrencyListUnitPrice", "PricingCurrencyContractedUnitPrice", "ConsumedQuantity", "ConsumedUnit", "PricingQuantity", "PricingUnit", "SkuPriceId", "CommitmentDiscountId", "CommitmentDiscountStatus":
					nullable = false
				}
			case "ContractCommitment":
				switch col.ID {
				case "BillingCurrency", "ContractCommitmentCost", "PricingCurrencyContractCommitmentCost", "ContractCommitmentUnit", "ContractCommitmentQuantity", "ContractCommitmentDiscountPercentage":
					nullable = false
				}
			case "SkuPrice":
				if col.ID == "PurchasePaymentModel" || col.ID == "ContractId" {
					nullable = false
				}
			}
			if err := l.CheckRow(h.Dataset, cells); (err == nil) != nullable {
				t.Fatal(col.ID, err)
			}
			cells[i] = original
		}
		if h.Dataset != "CostAndUsage" {
			continue
		}
		for name, bads := range map[string][]string{
			"BilledCost":       {"1e2", "1.0000000000000000001", "123456789012345678901", "NaN", ""},
			"Tags":             {`{"x":[1e3]}`, `{"a":0.1234567890123456789}`, `{"x":{"key":1,"key":2}}`, "[]", "null", "{", strings.Repeat("{\"x\":", 34) + "0" + strings.Repeat("}", 34)},
			"RequesterDetails": {"{}", "[invalid]"},
			"BillingCurrency":  {"usd", "USD "},
			"ChargePeriodEnd":  {"2026-01-01T00:00:00Z", "2026-02-30T00:00:00Z", "2026-02-01T00:00:00+01:00"},
		} {
			i := slices.Index(h.Columns, name)
			original := cells[i]
			for _, v := range bads {
				cells[i] = &v
				if l.CheckRow(h.Dataset, cells) == nil {
					t.Fatal(name)
				}
			}
			cells[i] = original
		}
	}
}

func TestConditionalRows15(t *testing.T) {
	sku := map[string]string{"ChargeCategory": "Usage", "UnitPriceType": "List"}
	commitment := map[string]string{"ContractCommitmentCategory": "Usage", "ContractCommitmentQuantity": "1", "ContractCommitmentUnit": "Hours", "ContractCommitmentPaymentModel": "No Upfront"}
	for _, x := range []struct {
		dataset    string
		fields     map[string]string
		key, value string
		valid      bool
	}{
		{"SkuPrice", sku, "UnitPrice", "-0.000000000000000001", false},
		{"SkuPrice", sku, "UnitPrice", "0", true},
		{"SkuPrice", sku, "QuantityTierMinimum", "", true},
		{"SkuPrice", sku, "QuantityTierMinimum", "1", true},
		{"SkuPrice", sku, "QuantityTierMaximum", "1", false},
		{"SkuPrice", sku, "QuantityTierMaximum", "1.000000000000000001", true},
		{"SkuPrice", sku, "PurchasePaymentModel", "No Upfront", false},
		{"ContractCommitment", commitment, "ContractCommitmentPaymentUpfrontPercentage", "", true},
		{"ContractCommitment", commitment, "ContractCommitmentPaymentModel", "Partial Upfront", false},
		{"ContractCommitment", commitment, "ContractCommitmentPaymentUpfrontPercentage", "0.999999999999999999", true},
		{"ContractCommitment", commitment, "ContractCommitmentPaymentUpfrontPercentage", "1", false},
		{"ContractCommitment", commitment, "ContractCommitmentPaymentModel", "All Upfront", false},
		{"ContractCommitment", commitment, "ContractCommitmentPaymentInterval", "One-Time", true},
		{"ContractCommitment", commitment, "ContractCommitmentUnit", "", false},
	} {
		x.fields[x.key] = x.value
		if err := rowRules15(x.dataset, x.fields); (err == nil) != x.valid {
			t.Fatal(x.key, x.value, err)
		}
	}
}

func TestChargePrices15(t *testing.T) {
	for _, id := range []string{"ListUnitPrice", "ContractedUnitPrice", "PricingCurrencyListUnitPrice", "PricingCurrencyContractedUnitPrice"} {
		fields := []column15{{ID: id}, {ID: "SkuPriceId"}}
		for _, tc := range []struct {
			category, sku, value string
			valid                bool
		}{
			{"Usage", "sku", "0", true}, {"Usage", "sku", "", false}, {"Usage", "sku", "-0.000000000000000001", false}, {"Credit", "", "", true}, {"Credit", "", "1", false}, {"Tax", "", "1", false}, {"Credit", "sku", "1", true},
		} {
			f := map[string]string{"ChargeClass": "Correction", "ChargeCategory": tc.category, "SkuPriceId": tc.sku, id: tc.value, "BilledCost": "0", "ListCost": "0", "ContractedCost": "0", "EffectiveCost": "0"}
			if (costRules15(fields, f) == nil) != tc.valid {
				t.Fatal(id, tc)
			}
		}
	}
}

func TestCostFrequency15(t *testing.T) {
	for _, tc := range []struct {
		category, class, frequency, sku, pricing string
		valid                                    bool
	}{
		{"Purchase", "", "Recurring", "a", "Standard", true},
		{"Purchase", "Correction", "Usage-Based", "a", "Standard", false},
		{"Purchase", "", "One-Time", "a", "", false},
		{"Usage", "", "Usage-Based", "a", "Dynamic", true},
		{"Tax", "", "One-Time", "", "Standard", false},
		{"Adjustment", "", "One-Time", "", "Other", false},
		{"Usage", "Correction", "Usage-Based", "", "", true},
	} {
		f := map[string]string{"ChargeCategory": tc.category, "ChargeClass": tc.class, "ChargeFrequency": tc.frequency, "SkuPriceId": tc.sku, "PricingCategory": tc.pricing}
		if tc.sku != "" {
			f["PricingQuantity"], f["PricingUnit"] = "1", "Hours"
		}
		if (costRules15([]column15{{ID: "SkuPriceId"}, {ID: "PricingCategory"}}, f) == nil) != tc.valid {
			t.Fatal(tc)
		}
	}
	if err := costRules15(nil, map[string]string{"ChargeCategory": "Purchase", "PricingQuantity": "1", "PricingUnit": "Hours"}); err != nil {
		t.Fatal(err)
	}
}
