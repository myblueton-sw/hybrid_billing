package focus

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBatch15(t *testing.T) {
	flags, headers := model15(t, true)
	layout, err := LayoutFor15(Digest15, flags, headers)
	if err != nil {
		t.Fatal(err)
	}
	const start = "2026-01-01T00:00:00Z"
	const end = "2026-02-01T00:00:00Z"
	s := Statement15{"Issuer", "Account", "Invoice", "USD", start, end, "1", map[string]string{"line": "1"}}
	m := Manifest15{"Sample", Digest15, flags, map[string]Reference15{}, Metadata15{DataGenerator: "Sample", RecencyLastUpdated: end}}
	files := map[string]string{}
	complete := true
	for _, h := range headers {
		name := h.Dataset
		id, schema := "instance-"+name, "schema-"+name
		m.References[name] = Reference15{id, schema, false, nil}
		m.Metadata.DatasetInstance = append(m.Metadata.DatasetInstance, Instance15{id, name, name})
		m.Metadata.Recency = append(m.Metadata.Recency, Recency15{id, end, &complete, nil})
		def := Schema15{id, schema, Version15, start, nil}
		values := map[string]string{"InvoiceIssuerName": s.Issuer, "BillingAccountId": s.Account, "InvoiceId": s.Invoice, "InvoiceDetailId": "line", "InvoiceIssueStatus": "Issued", "BillingPeriodStatus": "Closed", "ChargeCategory": "Usage", "PricingCategory": "Standard", "SkuId": "sku", "SkuPriceId": "price", "ConsumedQuantity": "1", "ConsumedUnit": "Hours", "PricingQuantity": "1", "PricingUnit": "Hours", "UnitPriceType": "List", "ContractCommitmentId": "commitment", "ContractCommitmentBenefitCategory": "Availability", "ContractCommitmentLifecycleStatus": "Active", "ContractCommitmentPaymentModel": "All Upfront", "BillingCurrency": "USD", "ContractCommitmentCost": "1", "PricingCurrencyContractCommitmentCost": "1", "ContractApplied": `{"Elements":[{"ContractId":"C","ContractCommitmentId":"commitment","ContractCommitmentAppliedCost":1}]}`}
		for _, id := range []string{"ListUnitPrice", "ContractedUnitPrice", "PricingCurrencyListUnitPrice", "PricingCurrencyContractedUnitPrice"} {
			values[id] = "1"
		}
		if name == "ContractCommitment" {
			values["ContractId"] = "C"
		}
		var row []string
		for _, c := range layout.fields[name] {
			d := Definition15{ColumnName: c.ID, DataType: c.Kind}
			if c.ID == "Tags" {
				d.ProviderTagPrefixes = []string{}
			}
			def.ColumnDefinition = append(def.ColumnDefinition, d)
			v, ok := values[c.ID]
			if !ok && !c.Nullable {
				v = "Sample"
				switch c.Kind {
				case "Decimal":
					v = "1"
				case "Object", "Array":
					v = examples15[c.ID]
				case "Date/Time":
					v = start
					if strings.HasSuffix(c.ID, "End") {
						v = end
					}
				case "String":
					if strings.HasSuffix(c.ID, "Currency") {
						v = "USD"
					} else if a := allowed15[c.ID]; len(a) > 0 {
						v = a[0]
					}
				}
			}
			row = append(row, v)
		}
		m.Metadata.Schema = append(m.Metadata.Schema, def)
		var b bytes.Buffer
		if err := csv.NewWriter(&b).WriteAll([][]string{h.Columns, row}); err != nil {
			t.Fatal(err)
		}
		files[name+".csv"] = b.String()
	}
	for name, obj := range map[string]any{"manifest.json": m, "statements.json": []Statement15{s}} {
		b, err := json.Marshal(obj)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = string(b)
	}
	dir := t.TempDir()
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for name, data := range files {
		write(name, data)
	}
	counts, err := CheckBatch15(dir)
	if err != nil || len(counts) != 6 || counts["Statements"] != 1 {
		t.Fatal(counts, err)
	}
	reject := func(name, data string) {
		t.Helper()
		if data == files[name] {
			t.Fatal("unchanged input", name)
		}
		write(name, data)
		if result, err := CheckBatch15(dir); result != nil || err == nil {
			t.Fatal("accepted", name, result)
		}
		write(name, files[name])
	}
	reject("manifest.json", strings.Replace(files["manifest.json"], "DatasetInstanceComplete\":true", "DatasetInstanceComplete\":false", 1))
	reject("manifest.json", strings.Replace(files["manifest.json"], "Generator", "generator", 1))
	reject("statements.json", strings.Replace(files["statements.json"], `"Total":"1"`, `"Total":"4"`, 1))
	reject("ContractCommitment.csv", strings.Replace(files["ContractCommitment.csv"], "commitment", "other", 1))
	reject("CostAndUsage.csv", strings.Replace(files["CostAndUsage.csv"], "price", "unlisted", 1))
	reject("InvoiceDetail.csv", strings.Replace(files["InvoiceDetail.csv"], "Issued", "Open", 1))
	reject("BillingPeriod.csv", strings.Replace(files["BillingPeriod.csv"], "Closed", "Open", 1))
	for _, flag := range []string{"ContractCommitments", "UnitPricing"} {
		reject("manifest.json", strings.Replace(files["manifest.json"], flag+`":true`, flag+`":false`, 1))
	}
	_, price, _ := strings.Cut(files["SkuPrice.csv"], "\n")
	other := strings.Replace(price, "USD", "EUR", 1)
	reject("SkuPrice.csv", files["SkuPrice.csv"]+strings.Replace(other, "sku", "other", 1))
	for _, name := range []string{"SkuPrice.csv", "CostAndUsage.csv"} {
		_, record, _ := strings.Cut(files[name], "\n")
		reject(name, files[name]+record+record)
	}

	for i, schema := range m.Metadata.Schema {
		name := m.Metadata.DatasetInstance[i].FocusDatasetID
		ref := m.References[name]
		ref.ExtensionTypes = map[string]string{}
		file := name + ".csv"
		records, err := csv.NewReader(strings.NewReader(files[file])).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		encode := func() string {
			var buf bytes.Buffer
			if err := csv.NewWriter(&buf).WriteAll(records); err != nil {
				t.Fatal(err)
			}
			return buf.String()
		}
		for _, tc := range []struct{ column, kind, value string }{
			{"x_Region", "String", "West"},
			{"x_BilledCost", "Decimal", "-999.50"},
			{"x_Updated", "Date/Time", start},
			{"x_Details", "Object", `{"team":"sales"}`},
			{"x_Groups", "Array", `["one"]`},
		} {
			ref.ExtensionTypes[tc.column] = tc.kind
			schema.ColumnDefinition = append(schema.ColumnDefinition, Definition15{ColumnName: tc.column, DataType: tc.kind})
			records[0] = append(records[0], tc.column)
			records[1] = append(records[1], tc.value)
		}
		m.References[name] = ref
		m.Metadata.Schema[i] = schema
		raw, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		files["manifest.json"] = string(raw)
		write("manifest.json", string(raw))
		files[file] = encode()
		write(file, files[file])
		if got, err := CheckBatch15(dir); err != nil || got[name] != 1 {
			t.Fatal(name, got, err)
		}
		if name != "CostAndUsage" {
			continue
		}
		reject("manifest.json", strings.Replace(string(raw), `"x_Region":"String"`, `"x_Unknown":"String"`, 1))
		for j, invalid := range []string{"  ", "1/3", "2026-02-30T00:00:00Z", `{"a":1,"a":2}`, "{}"} {
			index := len(records[1]) - 5 + j
			value := records[1][index]
			records[1][index] = invalid
			reject(file, encode())
			records[1][index] = value
		}
		records[1][len(records[1])-1] = ""
		write(file, encode())
		if _, err := CheckBatch15(dir); err != nil {
			t.Fatal(err)
		}
		write(file, files[file])
	}

	usage := m.References["CostAndUsage"]
	usage.TimeSeries = true
	m.References["CostAndUsage"] = usage
	const mid = "2026-01-15T00:00:00Z"
	incomplete := false
	sectors := []Sector15{{mid, end, end, &complete}, {start, mid, mid, &complete}}
	for i, report := range m.Metadata.Recency {
		if report.DatasetInstanceID == usage.DatasetInstanceID {
			m.Metadata.Recency[i] = Recency15{usage.DatasetInstanceID, end, nil, sectors}
		}
	}
	manifest := func() string {
		raw, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	files["manifest.json"] = manifest()
	write("manifest.json", files["manifest.json"])
	if got, err := CheckBatch15(dir); err != nil || got["CostAndUsage"] != 1 {
		t.Fatal(got, err)
	}
	sectors[0].TimeSectorComplete = &incomplete
	reject("manifest.json", manifest())
	sectors[0].TimeSectorComplete = &complete
	sectors[0].TimeSectorStart = "2026-01-15T00:00:01Z"
	reject("manifest.json", manifest())
	sectors[0].TimeSectorStart = mid
	sectors[0].TimeSectorEnd = "2026-01-31T23:59:59Z"
	reject("manifest.json", manifest())
	sectors[0].TimeSectorEnd = end
	sectors[1].TimeSectorStart = "2026-01-01T00:00:01Z"
	reject("manifest.json", manifest())
}
