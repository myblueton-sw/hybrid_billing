package focus

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"sort"
	"unicode/utf8"
)

type Manifest15 struct {
	Generator, Digest string
	Conditions        map[string]bool
	References        map[string]Reference15
	Metadata          Metadata15
}

func readFile15(root *os.Root, name string, limit int64) ([]byte, error) {
	failure := fmt.Errorf("missing, invalid or oversized %s", name)
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, failure
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, failure
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, failure
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(b)) != info.Size() || !utf8.Valid(b) {
		return nil, failure
	}
	return b, nil
}

func exactInput15(input, output any) bool {
	switch v := input.(type) {
	case map[string]any:
		m, ok := output.(map[string]any)
		if !ok {
			return false
		}
		for k, item := range v {
			other, exists := m[k]
			if !exists || !exactInput15(item, other) {
				return false
			}
		}
		return true
	case []any:
		a, ok := output.([]any)
		if !ok || len(a) != len(v) {
			return false
		}
		for i, item := range v {
			if !exactInput15(item, a[i]) {
				return false
			}
		}
		return true
	default:
		return input == output
	}
}

func decodeFile15(root *os.Root, name string, dst any) error {
	b, err := readFile15(root, name, 4<<20)
	if err != nil {
		return err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	failure := fmt.Errorf("invalid %s", name)
	if !json.Valid(b) || !validJSON15(d, 0) || json.Unmarshal(b, dst) != nil {
		return failure
	}
	encoded, err := json.Marshal(dst)
	var input, output any
	if err != nil || json.Unmarshal(b, &input) != nil || json.Unmarshal(encoded, &output) != nil || !exactInput15(input, output) {
		return failure
	}
	return nil
}

func csvReader15(b []byte) (*csv.Reader, error) {
	quoted := false
	start, fields := 0, 1
	for i, c := range b {
		if i-start > 3<<20 || fields > 256 {
			return nil, errors.New("CSV record limit exceeded")
		}
		switch c {
		case '"':
			quoted = !quoted
		case ',':
			if !quoted {
				fields++
			}
		case '\n':
			if !quoted {
				start = i + 1
				fields = 1
			}
		}
	}
	return csv.NewReader(bytes.NewReader(b)), nil
}

func CheckBatch15(dir string) (map[string]int, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errors.New("cannot open snapshot")
	}
	defer root.Close()
	var m Manifest15
	var statements []Statement15
	if err := decodeFile15(root, "manifest.json", &m); err != nil {
		return nil, err
	}
	if err := decodeFile15(root, "statements.json", &statements); err != nil {
		return nil, err
	}
	if len(statements) == 0 || !m.Conditions["PayableInvoices"] || !m.Conditions["UnitPricing"] || !m.Conditions["ContractCommitments"] {
		return nil, errors.New("payable statements, unit pricing and contract commitments required")
	}
	readers := map[string]*csv.Reader{}
	var headers []Header15
	remaining := int64(64 << 20)
	for _, name := range []string{"BillingPeriod", "ContractCommitment", "SkuPrice", "InvoiceDetail", "CostAndUsage"} {
		data, err := readFile15(root, name+".csv", remaining)
		if err != nil {
			return nil, err
		}
		remaining -= int64(len(data))
		r, err := csvReader15(data)
		if err != nil {
			return nil, err
		}
		h, err := r.Read()
		if err != nil {
			return nil, fmt.Errorf("invalid %s header", name)
		}
		headers = append(headers, Header15{Version: Version15, Dataset: name, Columns: h})
		readers[name] = r
	}
	l, err := LayoutFor15(m.Digest, m.Conditions, headers)
	if err != nil {
		return nil, err
	}
	if err := l.CheckMetadata(m.Generator, m.References, m.Metadata); err != nil {
		return nil, err
	}
	if len(m.Metadata.Recency) != len(headers) {
		return nil, errors.New("missing recency")
	}
	usage := m.References["CostAndUsage"]
	var windowStart, windowEnd string
	for _, report := range m.Metadata.Recency {
		if usage.TimeSeries && report.DatasetInstanceID == usage.DatasetInstanceID {
			sectors := report.TimeSectors
			sort.Slice(sectors, func(i, j int) bool { return sectors[i].TimeSectorStart < sectors[j].TimeSectorStart })
			for i, sector := range sectors {
				if !*sector.TimeSectorComplete || i > 0 && sector.TimeSectorStart != windowEnd {
					return nil, errors.New("incomplete CostAndUsage time coverage")
				}
				windowEnd = sector.TimeSectorEnd
			}
			windowStart = sectors[0].TimeSectorStart
			continue
		}
		if report.DatasetInstanceComplete == nil || !*report.DatasetInstanceComplete {
			return nil, errors.New("complete snapshots required")
		}
	}
	for name, r := range m.References {
		if r.TimeSeries && name != "CostAndUsage" {
			return nil, errors.New("unsupported snapshot profile")
		}
		for i, field := range l.fields[name] {
			if field.extension != "" {
				l.fields[name][i].Kind = r.ExtensionTypes[field.extension]
			}
		}
	}
	rows := map[string][][]*string{}
	counts := map[string]int{"Statements": len(statements)}
	total := 0
	for _, h := range headers {
		name := h.Dataset
		for {
			record, err := readers[name].Read()
			if err == io.EOF {
				break
			}
			total++
			if err != nil || total > 100000 {
				return nil, fmt.Errorf("invalid or excessive %s records", name)
			}
			cells := make([]*string, len(record))
			for i := range record {
				if record[i] != "" {
					cells[i] = &record[i]
				}
			}
			if err := l.CheckRow(name, cells); err != nil {
				return nil, fmt.Errorf("%s record %d: %w", name, len(rows[name])+1, err)
			}
			rows[name] = append(rows[name], cells)
		}
		counts[name] = len(rows[name])
		if counts[name] == 0 {
			return nil, fmt.Errorf("empty %s", name)
		}
	}
	if err := l.joinBatch15(statements, rows, windowStart, windowEnd); err != nil {
		return nil, err
	}
	return counts, nil
}

type priceKey15 struct{ provider, id, contract, currency, kind string }
type priceWindow15 struct{ start, end, sku, unit, category string }
type catalogPrices15 map[priceKey15][]priceWindow15

func (prices catalogPrices15) matches(k priceKey15, f map[string]string) bool {
	windows := prices[k]
	at := f["ChargePeriodStart"]
	i := sort.Search(len(windows), func(i int) bool { return windows[i].start > at })
	if i == 0 {
		return false
	}
	p := windows[i-1]
	cat := f["ChargeCategory"]
	return (p.end == "" || at < p.end) && (f["SkuId"] == "" || p.sku == f["SkuId"]) && (f["PricingUnit"] == "" || p.unit == f["PricingUnit"]) && (cat != "Usage" && cat != "Purchase" || p.category == cat)
}

func (l Layout15) joinBatch15(statements []Statement15, rows map[string][][]*string, windowStart, windowEnd string) error {
	fields := func(name string, cells []*string) map[string]string {
		f := map[string]string{}
		for i, c := range l.fields[name] {
			if c.ID != "" && cells[i] != nil {
				f[c.ID] = *cells[i]
			}
		}
		return f
	}
	type key = [2]string
	periods := map[key][]*string{}
	for _, row := range rows["BillingPeriod"] {
		f := fields("BillingPeriod", row)
		k := key{f["InvoiceIssuerName"], f["BillingPeriodStart"]}
		if periods[k] != nil || f["BillingPeriodStatus"] != "Closed" {
			return errors.New("duplicate or open billing period")
		}
		periods[k] = row
	}
	commitments := map[key]key{}
	for _, row := range rows["ContractCommitment"] {
		f := fields("ContractCommitment", row)
		k := key{f["ServiceProviderName"], f["ContractCommitmentId"]}
		if _, ok := commitments[k]; ok {
			return errors.New("duplicate commitment")
		}
		commitments[k] = key{f["ContractId"], f["InvoiceIssuerName"]}
	}
	prices := catalogPrices15{}
	terms := map[key][5]string{}
	tier := func(v string) string {
		if v == "" {
			return ""
		}
		n, _ := new(big.Rat).SetString(v)
		return n.RatString()
	}
	for _, row := range rows["SkuPrice"] {
		f := fields("SkuPrice", row)
		k := priceKey15{f["ServiceProviderName"], f["SkuPriceId"], f["ContractId"], f["PricingCurrency"], f["UnitPriceType"]}
		if k.kind != "List" && k.kind != "Base" && k.kind != "Contracted" {
			return errors.New("unsupported price type")
		}
		id := key{k.provider, k.id}
		fixed := [5]string{f["SkuId"], f["PricingUnit"], f["ChargeCategory"], tier(f["QuantityTierMinimum"]), tier(f["QuantityTierMaximum"])}
		if prev, exists := terms[id]; exists && prev != fixed {
			return errors.New("inconsistent SKU price terms")
		}
		terms[id] = fixed
		prices[k] = append(prices[k], priceWindow15{f["SkuPriceEffectiveStart"], f["SkuPriceEffectiveEnd"], f["SkuId"], f["PricingUnit"], f["ChargeCategory"]})
	}
	for _, ws := range prices {
		sort.Slice(ws, func(i, j int) bool { return ws[i].start < ws[j].start })
		for i := 1; i < len(ws); i++ {
			if ws[i-1].end == "" || ws[i-1].end > ws[i].start {
				return errors.New("overlapping SKU prices")
			}
		}
	}
	type group struct{ details, usage [][]*string }
	groups := map[key]*group{}
	for _, s := range statements {
		k := key{s.Issuer, s.Invoice}
		if groups[k] != nil {
			return errors.New("duplicate statement")
		}
		groups[k] = &group{}
	}
	for _, name := range []string{"InvoiceDetail", "CostAndUsage"} {
		for _, row := range rows[name] {
			f := fields(name, row)
			g := groups[key{f["InvoiceIssuerName"], f["InvoiceId"]}]
			if g == nil {
				return errors.New("unmatched invoice")
			}
			if name == "InvoiceDetail" {
				g.details = append(g.details, row)
				continue
			}
			if windowStart != "" && (f["ChargePeriodStart"] < windowStart || f["ChargePeriodEnd"] > windowEnd) {
				return errors.New("charge outside complete CostAndUsage time coverage")
			}
			g.usage = append(g.usage, row)
			k := priceKey15{f["ServiceProviderName"], f["SkuPriceId"], "", f["PricingCurrency"], "List"}
			if k.currency == "" {
				k.currency = f["BillingCurrency"]
			}
			if k.id != "" && !prices.matches(k, f) {
				return errors.New("unmatched SKU list price")
			}
			if raw := f["ContractApplied"]; raw != "" {
				var applied struct {
					Elements []struct{ ContractId, ContractCommitmentId string }
				}
				if json.Unmarshal([]byte(raw), &applied) != nil {
					return errors.New("invalid application")
				}
				for _, a := range applied.Elements {
					if commitments[key{k.provider, a.ContractCommitmentId}] != (key{a.ContractId, f["InvoiceIssuerName"]}) {
						return errors.New("unmatched contract commitment")
					}
					k.contract, k.kind = a.ContractId, "Contracted"
					if k.id != "" && len(prices[k]) != 0 && !prices.matches(k, f) {
						return errors.New("contract price scope mismatch")
					}
				}
			}
		}
	}
	for _, s := range statements {
		g := groups[key{s.Issuer, s.Invoice}]
		if err := l.CheckIssuedInvoice(s, periods[key{s.Issuer, s.Start}], g.details, g.usage); err != nil {
			return err
		}
	}
	return nil
}
