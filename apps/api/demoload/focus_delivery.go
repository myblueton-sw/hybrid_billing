package demoload

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
)

type DemoField struct {
	Name     string
	Type     string
	Level    string
	Nullable bool
	Evidence string
}

type FocusProfile struct {
	ID, Name, Version, Route, Grant, Product, Unit, Cadence, Guide string
	absent, extensions, empty                                      string
	Cumulative                                                     bool
}

func FocusProfiles() []FocusProfile { return slices.Clone(focusProfiles) }

func (p FocusProfile) Account() string { return "demo-" + p.ID + "-01" }

func (p FocusProfile) Fields() []DemoField {
	fields := slices.Clone(standardFields[p.Version])
	absent := strings.Fields(p.absent)
	for i, f := range fields {
		if p.ID == "ovh" || p.ID == "grafana" {
			fields[i].Evidence = "reference"
		}
		if slices.Contains(absent, f.Name) {
			fields[i].Evidence = "unverified"
			if p.ID == "grafana" || p.ID == "ovh" {
				fields[i].Evidence = "model"
			}
		}
	}
	for _, name := range strings.Fields(p.extensions) {
		kind := "String"
		switch name {
		case "x_Discounts", "x_Credits", "x_Labels", "x_Project", "x_ProjectLabels", "x_SystemLabels", "x_Tags", "x_UsageBasedDiscountIds", "x_ProjectMetadata":
			kind = "JSON"
		case "x_BilledDateEnd", "x_BilledDateStart", "x_UpdatedAt", "x_ExportTime", "x_ServicePeriodStart", "x_ServicePeriodEnd", "x_BillingExchangeRateDate":
			kind = "Date/Time"
		case "UsageQuantity", "x_CurrencyConversionRate", "x_DiscountQuantity", "x_OfferCredit", "x_PricingCurrencyRate", "x_BilledCostInUsd", "x_ContractedCostInUsd", "x_EffectiveCostInUsd", "x_ListCostInUsd", "x_PartnerCreditRate", "x_BillingExchangeRate", "x_PricingBlockSize", "x_PriceEffectivePriceDefault", "x_PriceListPriceConsumptionModel", "x_CostAtEffectivePriceDefault", "x_CostAtListConsumptionModel":
			kind = "Decimal"
		case "x_PartnerCreditApplied", "x_SkuIsCreditEligible":
			kind = "Boolean"
		}
		fields = append(fields, DemoField{name, kind, "Provider", true, "extension"})
	}
	return fields
}

func (p FocusProfile) Columns() []DemoField {
	var cols []DemoField
	for _, f := range p.Fields() {
		if f.Evidence != "unverified" {
			cols = append(cols, f)
		}
	}
	return cols
}

const DemoDays = 31
const DemoPeriod = "2026-01"

func Cents(n int) string {
	if n < 0 {
		return "-" + Cents(-n)
	}
	return fmt.Sprintf("%d.%02d", n/100, n%100)
}

func (p FocusProfile) row(day, part int, cols []DemoField) []string {
	start := time.Date(2026, 1, day, part*12, 0, 0, 0, time.UTC)
	duration := 12 * time.Hour
	if p.ID == "coreweave" {
		duration = time.Hour
		start = time.Date(2026, 1, day, part, 0, 0, 0, time.UTC)
	}
	from, to := start.Format(time.RFC3339), start.Add(duration).Format(time.RFC3339)
	cost := Cents(100 + day + part*37 + int(p.ID[0]))
	quantity, unit := "1", p.Unit
	category, frequency := "Compute", "Usage-Based"
	switch p.ID {
	case "redis":
		category, frequency = "Databases", "Recurring"
	case "atlas", "pinecone":
		category = "Databases"
	case "magalu", "oci", "stackit":
		category = "Storage"
	case "grafana":
		category = "Management and Governance"
	}
	r := map[string]string{
		"BillingAccountId": p.Account(), "BillingAccountName": "Demo " + p.Name, "BillingAccountType": "Account",
		"BillingCurrency": "USD", "PricingCurrency": "USD", "BillingPeriodStart": DemoPeriod + "-01T00:00:00Z", "BillingPeriodEnd": "2026-02-01T00:00:00Z",
		"ChargePeriodStart": from, "ChargePeriodEnd": to, "ChargeDescription": p.Product + " · " + unit,
		"ChargeCategory": "Usage", "ChargeFrequency": frequency, "PricingCategory": "Standard",
		"ConsumedQuantity": quantity, "ConsumedUnit": unit, "PricingUnit": unit, "PricingQuantity": quantity,
		"UsageQuantity": quantity, "UsageUnit": unit, "ServiceName": p.Product, "ServiceCategory": category, "ServiceSubcategory": p.Product,
		"ServiceProviderName": p.Name, "PublisherName": p.Name, "ProviderName": p.Name, "HostProviderName": p.Name, "InvoiceIssuerName": p.Name, "InvoiceIssuer": p.Name,
		"ResourceId": p.Account() + "-resource-" + strconv.Itoa(part+1), "ResourceType": p.Product, "ResourceName": "demo-" + p.ID,
		"SubAccountId": p.Account() + "-project", "SubAccountName": "Analytics", "SubAccountType": "Project",
		"RegionId": "demo-east-1", "RegionName": "Demo East", "AvailabilityZone": "demo-east-1a", "SkuId": p.ID + "-sku", "SkuPriceId": p.ID + "-price",
		"SkuMeter": unit, "SkuPriceDetails": `{"tier":"standard"}`, "Tags": `{"team":"analytics","environment":"demo"}`,
		"x_Operation": p.Product, "x_ServiceCode": p.ID, "x_OrganizationId": p.Account(), "x_ProductFamily": p.Product,
		"x_CostAttribution": "calibrated_estimate", "x_ServiceCategory": p.Product, "x_AccountId": p.Account(), "x_BillingAccountId": p.Account(),
		"x_PricingCurrency": "USD", "x_ExportTime": to, "x_ServicePeriodEnd": to, "x_BilledDateEnd": to, "x_CostType": "regular", "x_Discounts": "{}",
	}
	for _, k := range []string{"BilledCost", "ContractedCost", "ContractedUnitPrice", "EffectiveCost", "ListCost", "ListUnitPrice", "PricingCurrencyEffectiveCost", "PricingCurrencyListUnitPrice", "PricingCurrencyContractedUnitPrice"} {
		r[k] = cost
	}
	if p.ID == "tencent" {
		r["Tags"] = `[{"key":"team","value":"analytics"}]`
	}
	if p.ID == "aws" && day == 7 && part == 1 {
		r["ChargeCategory"] = "Credit"
		r["ChargeDescription"] = "Demo credit"
		for _, k := range []string{"BilledCost", "ContractedCost", "ListCost", "EffectiveCost", "PricingCurrencyEffectiveCost"} {
			r[k] = "-0.25"
		}
		for _, k := range []string{"ConsumedQuantity", "ConsumedUnit", "PricingUnit", "PricingQuantity", "PricingCategory", "ContractedUnitPrice", "ListUnitPrice", "PricingCurrencyContractedUnitPrice", "PricingCurrencyListUnitPrice"} {
			r[k] = ""
		}
	}
	values := make([]string, len(cols))
	empty := strings.Fields(p.empty)
	for i, f := range cols {
		v, ok := r[f.Name]
		if !ok && f.Evidence == "extension" {
			switch f.Type {
			case "Date/Time":
				v = from
			case "Decimal":
				v = cost
				if strings.HasSuffix(f.Name, "Rate") || strings.HasSuffix(f.Name, "Size") {
					v = "1"
				}
			case "Boolean":
				v = "false"
			case "JSON":
				v = "[]"
				if f.Name == "x_Project" || f.Name == "x_ProjectMetadata" {
					v = `{"name":"Analytics"}`
				}
			default:
				v = "demo-" + p.ID + "-" + f.Name
			}
		}
		if !slices.Contains(empty, f.Name) {
			values[i] = v
		}
	}
	return values
}

type DemoDelivery struct {
	Day   int
	Parts [][]byte
}

var ErrDelivery = errors.New("invalid synthetic delivery")

func headers(cols []DemoField) []string {
	names := make([]string, len(cols))
	for i, f := range cols {
		names[i] = f.Name
	}
	return names
}

func writeCSV(w io.Writer, cols []DemoField, rows [][]string) error {
	c := csv.NewWriter(w)
	if err := c.Write(headers(cols)); err != nil {
		return err
	}
	return c.WriteAll(rows)
}

func (p FocusProfile) deliverPart(cols []DemoField, rows [][]string) ([]byte, error) {
	var buf bytes.Buffer
	switch {
	case p.ID == "pinecone":
		z := zip.NewWriter(&buf)
		file, err := z.Create("usage.csv")
		if err != nil {
			return nil, err
		}
		if err = writeCSV(file, cols, rows); err != nil {
			return nil, err
		}
		if err = z.Close(); err != nil {
			return nil, err
		}
	case p.Route == "objects" || p.Route == "report" || p.ID == "ibm" || p.ID == "grafana":
		z := gzip.NewWriter(&buf)
		if err := writeCSV(z, cols, rows); err != nil {
			return nil, err
		}
		if err := z.Close(); err != nil {
			return nil, err
		}
	default:
		enc := json.NewEncoder(&buf)
		for _, row := range rows {
			values := map[string]string{}
			for i, f := range cols {
				values[f.Name] = row[i]
			}
			if err := enc.Encode(values); err != nil {
				return nil, err
			}
		}
	}
	return buf.Bytes(), nil
}

func (p FocusProfile) Delivery(day int) (DemoDelivery, error) {
	if day < 1 || day > DemoDays {
		return DemoDelivery{}, ErrDelivery
	}
	d := DemoDelivery{Day: day}
	cols := p.Columns()
	if len(cols) == 0 {
		return d, ErrDelivery
	}
	for part := 0; part < 2; part++ {
		var rows [][]string
		begin := day
		if p.Cumulative {
			begin = 1
		}
		for i := begin; i <= day; i++ {
			rows = append(rows, p.row(i, part, cols))
		}
		b, err := p.deliverPart(cols, rows)
		if err != nil {
			return d, err
		}
		d.Parts = append(d.Parts, b)
	}
	return d, nil
}

func (p FocusProfile) readPart(b []byte, cols []DemoField) ([][]string, error) {
	if len(b) == 0 || len(b) > 256<<10 {
		return nil, ErrDelivery
	}
	var raw io.ReadCloser
	switch {
	case p.ID == "pinecone":
		reader, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if err != nil || len(reader.File) != 1 || reader.File[0].Name != "usage.csv" {
			return nil, ErrDelivery
		}
		raw, err = reader.File[0].Open()
		if err != nil {
			return nil, ErrDelivery
		}
	case p.Route == "objects" || p.Route == "report" || p.ID == "ibm" || p.ID == "grafana":
		reader, err := gzip.NewReader(bytes.NewReader(b))
		if err != nil {
			return nil, ErrDelivery
		}
		raw = reader
	default:
		dec := json.NewDecoder(bytes.NewReader(b))
		var rows [][]string
		for len(rows) <= DemoDays {
			var obj map[string]string
			err := dec.Decode(&obj)
			if err == io.EOF {
				return rows, nil
			}
			if err != nil || len(obj) != len(cols) {
				return nil, ErrDelivery
			}
			row := make([]string, len(cols))
			for i, f := range cols {
				v, ok := obj[f.Name]
				if !ok {
					return nil, ErrDelivery
				}
				row[i] = v
			}
			rows = append(rows, row)
		}
		return nil, ErrDelivery
	}
	defer raw.Close()
	data, err := io.ReadAll(io.LimitReader(raw, 512<<10))
	if err != nil || len(data) >= 512<<10 {
		return nil, ErrDelivery
	}
	table, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil || len(table) < 2 || !slices.Equal(table[0], headers(cols)) {
		return nil, ErrDelivery
	}
	return table[1:], nil
}

func (p FocusProfile) Verify(d DemoDelivery) ([][]string, error) {
	if d.Day < 1 || d.Day > DemoDays || len(d.Parts) != 2 {
		return nil, ErrDelivery
	}
	cols := p.Columns()
	count := 1
	if p.Cumulative {
		count = d.Day
	}
	rows := make([][]string, count*2)
	for part, b := range d.Parts {
		input, err := p.readPart(b, cols)
		if err != nil || len(input) != count {
			return nil, ErrDelivery
		}
		for idx, row := range input {
			if !slices.Equal(row, p.row(d.Day-count+1+idx, part, cols)) {
				return nil, ErrDelivery
			}
			rows[idx*2+part] = row
		}
	}
	return rows, nil
}
