package server

import (
	"encoding/json"
	"math/big"

	"testing"
	"time"
)

func TestFocusOperatingMonths(t *testing.T) {
	c := collectSampleCycle(t, t.TempDir())
	previous := map[string]string{}
	for _, period := range []string{"2026-01", "2026-02"} {
		start, _ := time.Parse("2006-01", period)
		end := start.AddDate(0, 1, 0)
		days := end.AddDate(0, 0, -1).Day()
		m, err := c.book.month(period)
		if err != nil || len(m.summary.Items) != 21 || len(m.details) != 21 || m.summary.Days != days {
			t.Fatal(period, err)
		}
		for _, item := range m.summary.Items {
			detail := m.details[item.ID]
			columns := item.FocusProfile.Columns()
			dates := map[string]bool{}
			quantity := map[string]bool{}
			total := new(big.Rat)
			credits := 0
			if item.Rows != len(detail.Rows) || item.Bytes <= 0 || item.Received != days {
				t.Fatal(item.ID)
			}
			for _, row := range detail.Rows {
				if len(row) != len(columns) {
					t.Fatal(item.ID, len(row))
				}
				values := map[string]string{}
				for i, f := range columns {
					v := row[i]
					values[f.Name] = v
					if v == "" {
						if !f.Nullable && !(item.ID == "tencent" && (f.Name == "ServiceCategory" || f.Name == "EffectiveCost")) {
							t.Errorf("%s missing %s", item.ID, f.Name)
						}
						continue
					}
					switch f.Type {
					case "Decimal":
						if _, ok := new(big.Rat).SetString(v); !ok {
							t.Fatalf("%s invalid %s", item.ID, f.Name)
						}
					case "Date/Time":
						if _, err := time.Parse(time.RFC3339, v); err != nil {
							t.Fatal(item.ID, f.Name)
						}
					case "JSON":
						if !json.Valid([]byte(v)) {
							t.Fatal(item.ID, f.Name)
						}
					case "Boolean":
						if v != "true" && v != "false" {
							t.Fatal(item.ID, f.Name)
						}
					}
				}
				if values["BillingAccountId"] != item.Account {
					t.Fatal(item.ID, "account")
				}
				from, e := time.Parse(time.RFC3339, values["ChargePeriodStart"])
				to, e2 := time.Parse(time.RFC3339, values["ChargePeriodEnd"])
				if e != nil || e2 != nil || from.Before(start) || !from.Before(to) || to.After(end) {
					t.Fatal(item.ID, period, from, to)
				}
				if value := values["BillingPeriodEnd"]; value != "" && value != end.Format(time.RFC3339) {
					t.Fatal(item.ID, "month")
				}
				dates[from.Format("2006-01-02")] = true
				quantity[values["ConsumedQuantity"]+values["UsageQuantity"]+values["PricingQuantity"]] = true
				if item.ID == "coreweave" {
					if values["BilledCost"] != "" || item.Amount != "" || values["ConsumedQuantity"] == "" {
						t.Fatal("usage only")
					}
					continue
				}
				n, ok := new(big.Rat).SetString(values["BilledCost"])
				if !ok {
					t.Fatal(item.ID, "cost")
				}
				if n.Sign() < 0 {
					credits++
					if values["ChargeCategory"] != "Credit" {
						t.Fatal(item.ID, "credit")
					}
				}
				if item.ID == "aws" && values["PricingCategory"] == "Committed" {
					for _, name := range []string{"ListUnitPrice", "PricingCurrencyListUnitPrice"} {
						unit, ok := new(big.Rat).SetString(values[name])
						qty, valid := new(big.Rat).SetString(values["PricingQuantity"])
						if !ok || !valid || unit.Mul(unit, qty).RatString() != mustSampleTotal(t, values["ListCost"]) {
							t.Fatal(period, name, "inconsistent list price")
						}
					}
				}
				total.Add(total, n)
			}
			if item.ID == "aws" && credits != 1 || len(dates) != days {
				t.Fatal(item.ID, len(dates), credits)
			}
			if item.ID != "coreweave" && (total.RatString() != mustSampleTotal(t, item.Amount) || previous[item.ID] == item.Amount) {
				t.Fatal(item.ID, period, item.Amount)
			}
			if len(quantity) < 2 && !quantity[""] {
				t.Fatal(item.ID, "constant usage")
			}
			previous[item.ID] = item.Amount
		}
	}
}

func mustSampleTotal(t *testing.T, amount string) string {
	v, ok := new(big.Rat).SetString(amount)
	if !ok {
		t.Fatal("invalid amount")
	}
	return v.RatString()
}
