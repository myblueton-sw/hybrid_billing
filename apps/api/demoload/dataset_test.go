package demoload

import (
	"bytes"
	"encoding/csv"
	"math/big"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/contracts/focus"
)

const goldenDigest = "5be1310da323f62faf2ed19290ce798c6e496310110355537ed8ed1041282c65"

var goldenDay = time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)

func scaled(t *testing.T, text string) *big.Int {
	t.Helper()
	if !decimalText.MatchString(text) {
		t.Fatalf("%q is not a plain decimal", text)
	}
	whole, frac, _ := strings.Cut(text, ".")
	if len(frac) > 12 {
		t.Fatalf("%q has more than 12 fractional digits", text)
	}
	n, _ := new(big.Int).SetString(strings.TrimPrefix(whole, "-")+frac+strings.Repeat("0", 12-len(frac)), 10)
	if strings.HasPrefix(whole, "-") {
		n.Neg(n)
	}
	return n
}

func TestTheDatasetIsAPureFunctionOfTheReferenceDay(t *testing.T) {
	a, err := BuildDataset(goldenDay)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := BuildDataset(goldenDay.Add(13 * time.Hour))
	if a.Digest() != b.Digest() || a.Digest() != goldenDigest {
		t.Fatalf("digest %s and %s, want %s", a.Digest(), b.Digest(), goldenDigest)
	}
	later, _ := BuildDataset(goldenDay.AddDate(0, 1, 0))
	if later.Digest() == a.Digest() || later.Chargeable().Format("2006-01") != "2027-02" {
		t.Fatal("a later reference month gave the same months")
	}
}

func TestAWSStyleAccountsUseOnlyTheDocumentedPlaceholderIDs(t *testing.T) {
	documented := map[string]bool{"111122223333": true, "444455556666": true, "777788889999": true}
	for _, a := range DemoAccounts() {
		if a.Provider == "sample-provider-01" && (!documented[a.ID] || !documented[a.Sub]) {
			t.Errorf("%s uses %s / %s", a.Key, a.ID, a.Sub)
		}
	}
}

func TestTheDatasetShape(t *testing.T) {
	d, err := BuildDataset(goldenDay)
	if err != nil {
		t.Fatal(err)
	}
	months := []string{}
	for _, m := range d.Months {
		months = append(months, m.Format("2006-01"))
	}
	if !slices.Equal(months, []string{"2026-10", "2026-11", "2026-12", "2027-01"}) || d.Version != DatasetVersion {
		t.Fatalf("months %v", months)
	}
	if len(DemoProviders()) != 4 || len(DemoCustomers()) != 4 || len(DemoAccounts()) != 9 || len(d.Files) != 36 {
		t.Fatalf("%d providers, %d customers, %d accounts, %d files", len(DemoProviders()), len(DemoCustomers()), len(DemoAccounts()), len(d.Files))
	}
	names := map[string]string{}
	for _, p := range DemoProviders() {
		names[p.ID] = p.Name
	}
	if !maps(names, map[string]string{"sample-provider-01": "AWS", "sample-provider-02": "Microsoft Azure", "sample-provider-03": "Google Cloud", "sample-provider-04": "VMware vSphere (on-premises)"}) {
		t.Fatalf("names %v", names)
	}
	primaries, providers, connected := map[string]int{}, map[string]bool{}, 0
	for _, a := range DemoAccounts() {
		if customerOf(a.Customer).ID == "" || names[a.Provider] == "" || !strings.Contains(a.Name, "(synthetic)") || !strings.Contains(a.SubName, "(synthetic)") {
			t.Errorf("account %+v", a)
		}
		providers[a.Provider] = true
		if a.Primary {
			primaries[a.Customer]++
		}
		if a.Connected {
			connected++
			if a.ID != syntheticAccount || a.Provider != "sample-provider-01" || !a.Primary {
				t.Errorf("the connected account %+v", a)
			}
		}
	}
	if len(providers) != 4 || connected != 1 || len(primaries) != 4 {
		t.Fatalf("providers %v, connected %d, primaries %v", providers, connected, primaries)
	}
	for customer, n := range primaries {
		if n != 1 {
			t.Errorf("%s has %d charged accounts", customer, n)
		}
	}
	if rows := d.Rows(); rows < 2500 || rows > 3600 || rows >= datasetRowCap {
		t.Fatalf("%d rows", rows)
	}
}

func TestEveryFileIsConformingFocusWithAnExactTotal(t *testing.T) {
	d, err := BuildDataset(goldenDay)
	if err != nil {
		t.Fatal(err)
	}
	allowed := focus.Columns12()
	categories := []string{"Usage", "Purchase", "Tax", "Credit"}
	serviceCategories := []string{"AI and Machine Learning", "Analytics", "Business Applications", "Compute", "Databases", "Developer Tools", "Multicloud", "Identity", "Integration",
		"Internet of Things", "Management and Governance", "Media", "Migration", "Mobile", "Networking", "Security", "Storage", "Web", "Other"}
	grand := new(big.Int)
	for _, f := range d.Files {
		name := f.Account.Key + " " + f.Label()
		if f.Rows < 60 || f.Rows > 120 || len(f.Raw) >= 16<<20 {
			t.Errorf("%s: %d rows, %d bytes", name, f.Rows, len(f.Raw))
		}
		fx, err := parseFixture(f.Raw)
		if err != nil || fx.account != f.Account.ID || fx.currency != "USD" || !fx.period.Equal(f.Period) || fx.total != f.Total || fx.rows != f.Rows {
			t.Fatalf("%s: %+v %v", name, fx, err)
		}
		records, _ := csv.NewReader(bytes.NewReader(f.Raw)).ReadAll()
		col := map[string]int{}
		for i, h := range records[0] {
			if !slices.Contains(allowed, h) {
				t.Fatalf("%s: column %s is not FOCUS 1.2", name, h)
			}
			col[h] = i
		}
		get := func(row []string, h string) string { return row[col[h]] }
		sum := new(big.Int)
		taxes := 0
		for _, row := range records[1:] {
			category := get(row, "ChargeCategory")
			start, _ := time.Parse(time.RFC3339, get(row, "ChargePeriodStart"))
			end, _ := time.Parse(time.RFC3339, get(row, "ChargePeriodEnd"))
			if start.Before(f.Period) || end.After(f.Period.AddDate(0, 1, 0)) || !start.Before(end) || get(row, "BillingPeriodStart") != f.Period.Format(time.RFC3339) {
				t.Fatalf("%s: a row outside its period %v", name, row)
			}
			if !slices.Contains(categories, category) || !slices.Contains(serviceCategories, get(row, "ServiceCategory")) || get(row, "ProviderName") != providerOf(f.Account.Provider).Name {
				t.Fatalf("%s: row %v", name, row)
			}
			billed := get(row, "BilledCost")
			if _, frac, _ := strings.Cut(billed, "."); len(frac) < 2 || len(frac) > 6 || get(row, "EffectiveCost") != billed {
				t.Fatalf("%s: cost %s", name, billed)
			}
			sum.Add(sum, scaled(t, billed))
			quantity := get(row, "PricingQuantity")
			switch category {
			case "Tax":
				taxes++
				if quantity != "" || get(row, "SkuPriceId") != "" || get(row, "ListUnitPrice") != "" || get(row, "ConsumedQuantity") != "" || get(row, "ListCost") != billed {
					t.Fatalf("%s: tax row %v", name, row)
				}
				continue
			case "Usage":
				if get(row, "ConsumedQuantity") != quantity || get(row, "ConsumedUnit") != get(row, "PricingUnit") || strings.HasPrefix(billed, "-") {
					t.Fatalf("%s: usage row %v", name, row)
				}
			default:
				if get(row, "ConsumedQuantity") != "" || get(row, "ConsumedUnit") != "" {
					t.Fatalf("%s: %s row with consumption %v", name, category, row)
				}
			}
			if quantity == "" || get(row, "SkuPriceId") == "" || get(row, "PricingUnit") == "" || strings.HasPrefix(quantity, "-") {
				t.Fatalf("%s: priced row %v", name, row)
			}
			q := scaled(t, quantity)
			for _, pair := range [][2]string{{"ListUnitPrice", "ListCost"}, {"ContractedUnitPrice", "ContractedCost"}} {
				product := new(big.Int).Mul(scaled(t, get(row, pair[0])), q)
				if product.Cmp(new(big.Int).Mul(scaled(t, get(row, pair[1])), big.NewInt(1000000000000))) != 0 {
					t.Fatalf("%s: %s x PricingQuantity != %s in %v", name, pair[0], pair[1], row)
				}
			}
			if category != "Credit" && get(row, "ContractedCost") != billed {
				t.Fatalf("%s: billed %s, contracted %s", name, billed, get(row, "ContractedCost"))
			}
		}
		if (f.Offset < 1) != (taxes == 1) {
			t.Fatalf("%s: %d tax rows", name, taxes)
		}
		if want := scaled(t, f.Total); sum.Cmp(want) != 0 {
			t.Fatalf("%s: rows sum %s, total %s", name, sum, f.Total)
		}
		if usd := new(big.Int).Quo(sum, big.NewInt(1000000000000)); usd.Cmp(big.NewInt(2000)) < 0 || usd.Cmp(big.NewInt(40000)) > 0 {
			t.Fatalf("%s: USD %s outside 2,000 to 40,000", name, f.Total)
		}
		grand.Add(grand, sum)
	}
	if grand.Sign() <= 0 {
		t.Fatal("no cost")
	}
}

func TestEveryAccountGrowsOrHoldsAcrossTheFourMonths(t *testing.T) {
	d, _ := BuildDataset(goldenDay)
	for _, a := range DemoAccounts() {
		first, _ := d.File(a.Key, d.Months[0])
		last, _ := d.File(a.Key, d.Chargeable())
		low := new(big.Int).Mul(scaled(t, first.Total), big.NewInt(90))
		if new(big.Int).Mul(scaled(t, last.Total), big.NewInt(100)).Cmp(low) < 0 {
			t.Errorf("%s fell from %s to %s", a.Key, first.Total, last.Total)
		}
	}
}

func maps(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}
