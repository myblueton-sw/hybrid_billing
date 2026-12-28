package focus

import (
	"math/big"
	"math/rand"
	"slices"
	"strings"
	"testing"
)

func TestInvoice15(t *testing.T) {
	flags, headers := model15(t, true)
	l, err := LayoutFor15(Digest15, flags, headers)
	if err != nil {
		t.Fatal(err)
	}
	const start = "2026-01-01T00:00:00Z"
	const end = "2026-02-01T00:00:00Z"
	s := Statement15{"Issuer", "Account", "Invoice", "USD", start, end, "95", map[string]string{"usage": "100", "credit": "-10", "tax": "5"}}
	row := func(dataset, id, category, cost string) []*string {
		var cells []*string
		values := map[string]string{"ChargeFrequency": "Usage-Based", "InvoiceIssuerName": s.Issuer, "BillingAccountId": s.Account, "InvoiceId": s.Invoice, "BillingCurrency": s.Currency, "InvoiceDetailId": id, "InvoiceIssueStatus": "Issued", "BillingPeriodStatus": "Closed", "BilledCost": cost, "ChargeCategory": category}
		if dataset == "CostAndUsage" && (category == "Credit" || category == "Tax") {
			values["EffectiveCost"] = cost
			if category == "Credit" {
				values["ListCost"], values["ContractedCost"] = cost, cost
			}
		}
		if dataset == "CostAndUsage" && (category == "Usage" || category == "Purchase") {
			for _, id := range []string{"ListUnitPrice", "ContractedUnitPrice", "PricingCurrencyListUnitPrice", "PricingCurrencyContractedUnitPrice"} {
				values[id] = "1"
			}
			values["PricingCategory"] = "Standard"
			if category == "Purchase" {
				values["ChargeFrequency"] = "One-Time"
			}
			values["SkuId"], values["SkuPriceId"] = "sku", "price"
			values["PricingQuantity"], values["PricingUnit"] = "1", "Hours"
			if category == "Usage" {
				values["ConsumedQuantity"], values["ConsumedUnit"] = "1", "Hours"
			}
		}
		for _, col := range l.fields[dataset] {
			v, ok := values[col.ID]
			if !ok {
				if col.Nullable {
					cells = append(cells, nil)
					continue
				}
				v = "Example"
				switch col.Kind {
				case "Date/Time":
					v = start
					if strings.HasSuffix(col.ID, "End") {
						v = end
					}
				case "Decimal":
					v = "1"
				case "String":
					if strings.HasSuffix(col.ID, "Currency") {
						v = "USD"
					}
				case "Object", "Array":
					v = examples15[col.ID]
					if v == "" {
						v = "{}"
					}
				}
			}
			cells = append(cells, &v)
		}
		return cells
	}
	period := row("BillingPeriod", "", "", "")
	rows := func(dataset string) [][]*string {
		return [][]*string{row(dataset, "usage", "Usage", "100"), row(dataset, "credit", "Credit", "-10"), row(dataset, "tax", "Tax", "5")}
	}
	details, u := rows("InvoiceDetail"), rows("CostAndUsage")
	check := func(want string) {
		t.Helper()
		err := l.CheckIssuedInvoice(s, period, details, u)
		if want == "" && err != nil || want != "" && (err == nil || err.Error() != want) {
			t.Fatalf("want %q got %v", want, err)
		}
	}
	check("")
	set := func(dataset string, r []*string, key, v string) func() {
		i := slices.IndexFunc(l.fields[dataset], func(c column15) bool { return c.ID == key })
		prev := r[i]
		r[i] = &v
		return func() { r[i] = prev }
	}
	for _, id := range []string{"ListCost", "ContractedCost", "EffectiveCost"} {
		undo := set("CostAndUsage", u[1], id, "-10.0000")
		check("")
		undo()
		undo = set("CostAndUsage", u[1], id, "-10.000000000000000001")
		check("charge cost basis mismatch")
		undo()
	}
	undoTax := set("CostAndUsage", u[2], "EffectiveCost", "-5")
	check("charge cost basis mismatch")
	undoTax()
	undoUpdate := set("InvoiceDetail", details[0], "InvoiceDetailLastUpdated", end)
	undoCreate := set("InvoiceDetail", details[0], "InvoiceDetailCreated", end)
	check("detail created after period close")
	undoCreate()
	undoUpdate()
	restore := set("InvoiceDetail", details[1], "InvoiceDetailId", "usage")
	check("duplicate, provisional or unmatched detail")
	restore()
	for _, x := range []struct{ dataset, key, v, err string }{
		{"BillingPeriod", "BillingPeriodStatus", "Open", "closed period mismatch"},
		{"InvoiceDetail", "InvoiceIssueStatus", "Open", "duplicate, provisional or unmatched detail"},
		{"InvoiceDetail", "BilledCost", "100.000000000000000001", "statement line mismatch"},
		{"CostAndUsage", "InvoiceIssuerName", "Other", "invoice scope mismatch"},
		{"CostAndUsage", "InvoiceDetailId", "other", "unmatched usage or tax"},
		{"CostAndUsage", "InvoiceDetailId", "credit", "missing or misclassified usage"},
		{"CostAndUsage", "ChargeCategory", "Tax", "invalid consumed quantity"},
		{"CostAndUsage", "BillingCurrency", "EUR", "invoice scope mismatch"},
		{"CostAndUsage", "BillingAccountId", "Direct", "invoice scope mismatch"},
		{"CostAndUsage", "BilledCost", "99", ""},
		{"CostAndUsage", "BilledCost", "98.999999999999999999", "detail variance"},
	} {
		undo := set(x.dataset, map[string][]*string{"BillingPeriod": period, "InvoiceDetail": details[0], "CostAndUsage": u[0]}[x.dataset], x.key, x.v)
		check(x.err)
		undo()
	}
	original := u[0]
	u[0] = row("CostAndUsage", "usage", "Tax", "100")
	check("unmatched usage or tax")
	u[0] = original
	for _, x := range []struct{ key, value, want string }{{"SkuId", "different", "inconsistent SKU parent"}, {"PricingUnit", "GB", "inconsistent SKU pricing unit"}, {"ServiceProviderName", "different", ""}} {
		extra := row("CostAndUsage", "usage", "Usage", "0")
		set("CostAndUsage", extra, x.key, x.value)
		if x.key == "ServiceProviderName" {
			set("CostAndUsage", extra, "PricingUnit", "GB")
		}
		u = append(u, extra)
		check(x.want)
		u = u[:3]
	}
	u = append(u, row("CostAndUsage", "usage", "Purchase", "0"))
	check("inconsistent SKU charge category")
	u = u[:3]
	correction := row("CostAndUsage", "usage", "Credit", "-2")
	set("CostAndUsage", correction, "ChargeClass", "Correction")
	u = append(u, correction, row("CostAndUsage", "usage", "Adjustment", "2"))
	check("")
	u = u[:3]
	s.Total = "94"
	check("statement total mismatch")
	s.Total = "95"
	s.Currency = "ZZZ"
	check("unsupported billing currency")
	s.Currency = "USD"
	set("CostAndUsage", u[0], "BilledCost", "100.75")
	u[1] = row("CostAndUsage", "credit", "Credit", "-9.25")
	u[2] = row("CostAndUsage", "tax", "Tax", "4.25")
	check("non-tax variance")
	u[1] = row("CostAndUsage", "credit", "Credit", "-10")
	u[2] = row("CostAndUsage", "tax", "Tax", "5.75")
	check("invoice variance")
	u = rows("CostAndUsage")
	u = append(u, row("CostAndUsage", "usage", "Usage", "-9007199254740993.000000000000000001"), row("CostAndUsage", "usage", "Usage", "9007199254740993.000000000000000001"))
	for seed := int64(0); seed < 32; seed++ {
		rng := rand.New(rand.NewSource(seed))
		rng.Shuffle(len(u), func(i, j int) { u[i], u[j] = u[j], u[i] })
		rng.Shuffle(len(details), func(i, j int) { details[i], details[j] = details[j], details[i] })
		if err := l.CheckIssuedInvoice(s, period, details, u); err != nil {
			t.Fatal(seed, err)
		}
	}
}

func TestInvoice15Tolerance(t *testing.T) {
	for _, units := range []int64{1, 100} {
		for _, n := range []int64{1, 200, 201, 1000} {
			for _, sign := range []int64{-1, 1} {
				a := comparison15{rows: n * n}
				a.usage.SetFrac64(sign*max(n, 200), 2*units)
				if !a.within(units) {
					t.Fatal(n, sign)
				}
				a.usage.Add(&a.usage, big.NewRat(sign, 1000000000000000000))
				if a.within(units) {
					t.Fatal(n, sign)
				}
			}
		}
	}
}
