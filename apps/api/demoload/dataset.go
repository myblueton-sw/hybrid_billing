package demoload

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"
	"time"
)

var datasetColumns = []string{"BillingAccountId", "BillingAccountName", "SubAccountId", "SubAccountName", "BillingCurrency", "BillingPeriodStart", "BillingPeriodEnd",
	"ChargePeriodStart", "ChargePeriodEnd", "ChargeCategory", "ChargeClass", "ChargeDescription", "ServiceName", "ServiceCategory", "CommitmentDiscountStatus", "SkuId",
	"SkuPriceId", "RegionId", "RegionName", "ResourceId", "Tags", "ProviderName", "PublisherName", "InvoiceIssuerName", "BilledCost", "EffectiveCost", "ListCost",
	"ContractedCost", "ConsumedQuantity", "PricingQuantity", "ListUnitPrice", "ContractedUnitPrice", "ConsumedUnit", "PricingUnit"}

const (
	datasetCurrency = "USD"
	datasetMonths   = 4
	datasetRowCap   = 10000
	microsPerUSD    = 1000000
)

type DatasetFile struct {
	ReplayLines []ReplayLine
	Account     DemoAccount
	Period      time.Time
	Offset      int
	Raw         []byte
	Rows        int
	Currency    string
	Total       string
}

func (f DatasetFile) Label() string { return f.Period.Format("2006-01") }

type Dataset struct {
	Version   string
	Reference time.Time
	Months    []time.Time
	Files     []DatasetFile
}

func (d Dataset) Rows() int {
	n := 0
	for _, f := range d.Files {
		n += f.Rows
	}
	return n
}

func (d Dataset) Digest() string {
	sum := sha256.New()
	for _, f := range d.Files {
		fmt.Fprintf(sum, "%s %s %d %s\n", f.Account.Key, f.Label(), f.Rows, f.Total)
		sum.Write(f.Raw)
	}
	return hex.EncodeToString(sum.Sum(nil))
}

func (d Dataset) Chargeable() time.Time { return d.Months[len(d.Months)-1] }

func (d Dataset) File(key string, period time.Time) (DatasetFile, bool) {
	for _, f := range d.Files {
		if f.Account.Key == key && f.Period.Equal(period) {
			return f, true
		}
	}
	return DatasetFile{}, false
}

func BuildDataset(today time.Time) (Dataset, error) {
	chargeable := FirstMonthAfter(today)
	d := Dataset{Version: DatasetVersion, Reference: today.UTC()}
	for offset := -2; offset <= 1; offset++ {
		d.Months = append(d.Months, chargeable.AddDate(0, offset-1, 0))
	}
	for index, account := range demoAccounts {
		for month, period := range d.Months {
			f, err := buildFile(index, account, period, month-2)
			if err != nil {
				return Dataset{}, err
			}
			d.Files = append(d.Files, f)
		}
	}
	if d.Rows() >= datasetRowCap {
		return Dataset{}, fmt.Errorf("the demo dataset has %d rows; the overview counts fewer than %d", d.Rows(), datasetRowCap)
	}
	return d, nil
}

type datasetRow struct {
	day                                  int
	category, service, serviceCat        string
	sku, skuPrice, region, regionName    string
	resource, description, tags          string
	billed, list, contracted             int64
	quantity, unitPrice, contractedPrice int64
	unit                                 string
	hasQuantity, hasUsage, wholeMonth    bool
}

func buildFile(index int, account DemoAccount, period time.Time, offset int) (DatasetFile, error) {
	p := providerOf(account.Provider)
	rng := rand.New(rand.NewPCG(datasetSeed, uint64(index)<<8|uint64(offset+2)))
	target := account.base * microsPerUSD
	for k := 0; k < offset+2; k++ {
		target = target * (100 + account.growth) / 100
	}
	target = target * int64(97+rng.IntN(7)) / 100
	n := 60 + rng.IntN(61)
	days := period.AddDate(0, 1, -1).Day()
	var rows []datasetRow
	fee := cents(target * 4 / 100)
	rows = append(rows, datasetRow{day: 1, category: "Purchase", service: p.supportName, serviceCat: "Other", sku: p.support.id, skuPrice: p.Short + "-" + p.support.id,
		region: p.regions[0][0], regionName: p.regions[0][1], description: p.support.label + ", monthly fee (synthetic)", tags: tags(account, "shared"),
		quantity: 100, unitPrice: fee / 100, contractedPrice: fee / 100, unit: "Months", hasQuantity: true, wholeMonth: true})
	budget := target - fee
	if offset < 1 {
		tax := cents(target * 3 / 100)
		rows = append(rows, datasetRow{day: 1, category: "Tax", service: "Tax", serviceCat: "Other", region: p.regions[0][0], regionName: p.regions[0][1],
			description: "Sales tax on " + period.Format("January 2006") + " charges (synthetic)", tags: "{}", billed: tax, list: tax, contracted: tax, wholeMonth: true})
		budget -= tax
	}
	if rng.IntN(3) == 0 {
		credit := -cents(target * int64(10+rng.IntN(16)) / 1000)
		svc := p.services[0]
		rows = append(rows, datasetRow{day: 1, category: "Credit", service: svc.name, serviceCat: svc.category, sku: "credit", skuPrice: p.Short + "-" + svc.short + "-credit",
			region: p.regions[0][0], regionName: p.regions[0][1], description: "Service credit (synthetic)", tags: tags(account, "shared"), billed: credit, list: 0, contracted: 0,
			unit: "Credits", hasQuantity: true, wholeMonth: true})
	}
	usage := n - len(rows)
	total := 0
	for _, s := range p.services {
		total += s.weight
	}
	for i := 0; i < usage; i++ {
		share := budget / int64(usage-i)
		if i < usage-1 {
			share = share * int64(50+rng.IntN(101)) / 100
		}
		share = max(share, 10000)
		pick := rng.IntN(total)
		svc := p.services[0]
		for _, s := range p.services {
			if pick < s.weight {
				svc = s
				break
			}
			pick -= s.weight
		}
		sku := svc.skus[rng.IntN(len(svc.skus))]
		region := p.regions[rng.IntN(len(p.regions))]
		quantity := max(share/sku.price, 1)
		price := sku.price * (100 - p.discount) / 100
		row := datasetRow{day: 1 + rng.IntN(days), category: "Usage", service: svc.name, serviceCat: svc.category, sku: svc.short + "-" + sku.id,
			skuPrice: p.Short + "-" + svc.short + "-" + sku.id + "-" + region[0], region: region[0], regionName: region[1],
			resource: fmt.Sprintf("syn-%s-%s-%02d", account.Key, svc.short, 1+rng.IntN(12)), description: sku.label + " in " + region[1] + " (synthetic)",
			tags: tags(account, []string{"prod", "prod", "staging", "dev"}[rng.IntN(4)]), quantity: quantity, unitPrice: sku.price, contractedPrice: price,
			unit: svc.unit, hasQuantity: true, hasUsage: true}
		budget -= quantity * price
		rows = append(rows, row)
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].day < rows[j].day })
	return encodeFile(account, p, period, offset, rows)
}

func cents(micros int64) int64 { return micros / 10000 * 10000 }

func tags(account DemoAccount, env string) string {
	return `{"env":"` + env + `","owner":"` + strings.SplitN(account.Key, "-", 2)[0] + `","dataset":"synthetic"}`
}

func encodeFile(account DemoAccount, p DemoProvider, period time.Time, offset int, rows []datasetRow) (DatasetFile, error) {
	var out bytes.Buffer
	w := csv.NewWriter(&out)
	if err := w.Write(datasetColumns); err != nil {
		return DatasetFile{}, err
	}
	instant := func(t time.Time) string { return t.Format(time.RFC3339) }
	next := period.AddDate(0, 1, 0)
	var costs []string
	for _, r := range rows {
		start, end := period.AddDate(0, 0, r.day-1), period.AddDate(0, 0, r.day)
		if r.wholeMonth {
			start, end = period, next
		}
		list, contracted, billed := r.list, r.contracted, r.billed
		quantity, unitPrice, contractedPrice, consumed, consumedUnit, unit := "", "", "", "", "", ""
		if r.hasQuantity {
			list, contracted = r.unitPrice*r.quantity, r.contractedPrice*r.quantity
			if r.category != "Credit" {
				billed = contracted
			}
			quantity, unitPrice, contractedPrice, unit = decimal(r.quantity, 2, 0), decimal(r.unitPrice, 4, 2), decimal(r.contractedPrice, 4, 2), r.unit
		}
		if r.hasUsage {
			consumed, consumedUnit = quantity, unit
		}
		cost := decimal(billed, 6, 2)
		costs = append(costs, cost)
		record := []string{account.ID, account.Name, account.Sub, account.SubName, datasetCurrency, instant(period), instant(next), instant(start), instant(end),
			r.category, "", r.description, r.service, r.serviceCat, "", r.sku, r.skuPrice, r.region, r.regionName, r.resource, r.tags, p.Name, p.Publisher, p.Issuer,
			cost, cost, decimal(list, 6, 2), decimal(contracted, 6, 2), consumed, quantity, unitPrice, contractedPrice, consumedUnit, unit}
		if err := w.Write(record); err != nil {
			return DatasetFile{}, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return DatasetFile{}, err
	}
	total, err := exactSum(costs)
	if err != nil {
		return DatasetFile{}, err
	}
	return DatasetFile{Account: account, Period: period, Offset: offset, Raw: out.Bytes(), Rows: len(rows), Currency: datasetCurrency, Total: total}, nil
}

func decimal(n int64, scale, keep int) string {
	sign := ""
	if n < 0 {
		sign, n = "-", -n
	}
	text := fmt.Sprintf("%0*d", scale+1, n)
	whole, frac := text[:len(text)-scale], text[len(text)-scale:]
	for len(frac) > keep && strings.HasSuffix(frac, "0") {
		frac = frac[:len(frac)-1]
	}
	if frac == "" {
		return sign + whole
	}
	return sign + whole + "." + frac
}
