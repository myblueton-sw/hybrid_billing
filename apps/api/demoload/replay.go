package demoload

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

var oracleProvider = DemoProvider{ID: "sample-provider-05", Name: "Oracle", Publisher: "Oracle", Issuer: "Oracle", Short: "oci"}
var oracleAccount = DemoAccount{Key: "media-oci", Customer: "demo-media", Provider: oracleProvider.ID, ID: "synthetic-oci-media", Name: "Demo Media Oracle (synthetic)", Sub: "synthetic-oci-media-sub", SubName: "media-oci (synthetic)", Primary: true}

type ReplayLine struct {
	SKU, Service, Billed, Discount string
}

func replayDiscount(customer string, v ReplayRow) string {
	if v.Charge != "Usage" || v.Negatives != 0 {
		return ""
	}
	switch {
	case customer == northCustomer && v.Service == "Amazon Relational Database Service":
		return "0.03"
	case customer == "demo-fintech" && v.Service == "Azure ExpressRoute":
		return "0.05"
	case customer == "demo-retail" && v.Service == "Google Cloud services":
		return "0.04"
	case customer == "demo-media" && v.Service == "COMPUTE":
		return "0.1"
	}
	return ""
}

type Replay struct {
	Rows []ReplayRow `json:"rows"`
}
type ReplayRow struct {
	Provider  string `json:"provider"`
	Month     string `json:"month"`
	Service   string `json:"service"`
	Category  string `json:"category"`
	Charge    string `json:"charge"`
	Currency  string `json:"currency"`
	Rows      int    `json:"rows"`
	Billed    string `json:"billed"`
	Effective string `json:"effective"`
	Accounts  int    `json:"accounts"`
	Units     int    `json:"units"`
	Negatives int    `json:"negatives"`
	Customer  string `json:"customer"`
	Contract  string `json:"contract"`
	Request   string `json:"request"`
}

func ReadReplay(path string) (*Replay, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 65536 {
		return nil, errors.New("invalid sample summary file")
	}
	b, err := io.ReadAll(io.LimitReader(f, 65537))
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(b)) != "7275f24909840c81a22df03e0ff2f19dc664ed506ff334657daf6353171c462a" {
		return nil, errors.New("expected the pinned FOCUS 1.0 replay summary")
	}
	var r Replay
	if err = json.Unmarshal(b, &r.Rows); err != nil {
		return nil, err
	}
	return &r, nil
}

func (r *Replay) Project(today time.Time) (Dataset, []ReplayRow, error) {
	period := FirstMonthAfter(today)
	d := Dataset{Version: "FOCUS 1.0 replay", Reference: today, Months: []time.Time{period}}
	rows := append([]ReplayRow(nil), r.Rows...)
	for _, account := range append(DemoAccounts(), oracleAccount) {
		if !account.Primary {
			continue
		}
		p := providerOf(account.Provider)
		if p.Short == "vsphere" {
			continue
		}
		provider, month := p.Name, "2024-09"
		if provider == "Microsoft Azure" {
			provider = "Microsoft"
		}
		if provider == "Google Cloud" {
			month = "2024-03"
		}
		file := DatasetFile{Account: account, Period: period, Offset: 1, Currency: datasetCurrency}
		request := (&loader{}).runID(file) + "-charge"
		var selected []ReplayRow
		for i := range rows {
			row := &rows[i]
			if row.Provider != provider || row.Month != month || row.Currency != "USD" || !contains([]string{"Usage", "Purchase", "Credit"}, row.Charge) {
				continue
			}
			if provider == "Oracle" && (row.Service == "KMS" || row.Service == "TELEMETRY") {
				if strings.Trim(row.Billed, "0.") != "" || strings.Trim(row.Effective, "0.") != "" {
					return Dataset{}, nil, errors.New("unexpected nonzero Oracle cost")
				}
				continue
			}
			row.Customer = account.Customer
			row.Contract = customerOf(account.Customer).Contract
			row.Request = request
			selected = append(selected, *row)
		}
		if len(selected) == 0 {
			return Dataset{}, nil, errors.New("empty provider projection")
		}
		grouped := make([]ReplayRow, 0, len(selected))
		groups := map[string]int{}
		for _, v := range selected {
			if provider == "Google Cloud" {
				v.Service, v.Category = "Google Cloud services", "Other"
			} else if provider == "Oracle" {
				switch v.Service {
				case "ORALB", "OCI_NATIVE_DNS", "NETWORK":
					v.Service, v.Category = "Oracle networking", "Networking"
				case "BLOCK_STORAGE", "FILESTORAGESERVICE", "OBJECTSTORE":
					v.Service, v.Category = "Oracle storage", "Storage"
				default:
					grouped = append(grouped, v)
					continue
				}
			} else {
				grouped = append(grouped, v)
				continue
			}
			n, ok := groups[v.Service]
			if !ok {
				groups[v.Service] = len(grouped)
				grouped = append(grouped, v)
				continue
			}
			g := &grouped[n]
			g.Negatives += v.Negatives
			if g.Charge != v.Charge {
				g.Negatives++
			}
			var err error
			g.Billed, err = exactSum([]string{g.Billed, v.Billed})
			if err != nil {
				return Dataset{}, nil, err
			}
			g.Effective, err = exactSum([]string{g.Effective, v.Effective})
			if err != nil {
				return Dataset{}, nil, err
			}
		}
		if err := file.encodeReplay(p, grouped); err != nil {
			return Dataset{}, nil, err
		}
		d.Files = append(d.Files, file)
	}
	return d, rows, nil
}

func (f *DatasetFile) encodeReplay(p DemoProvider, groups []ReplayRow) error {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.Write(datasetColumns); err != nil {
		return err
	}
	a := f.Account
	start, end := f.Period.Format(time.RFC3339), f.Period.AddDate(0, 1, 0).Format(time.RFC3339)
	var costs []string
	for i, v := range groups {
		sku := fmt.Sprintf("replay-%s-%03d", p.Short, i+1)
		f.ReplayLines = append(f.ReplayLines, ReplayLine{SKU: sku, Service: v.Service, Billed: v.Billed, Discount: replayDiscount(a.Customer, v)})
		qty, unit, price := "1", "Months", v.Billed
		consumed, consumedUnit := "", ""
		if v.Charge == "Credit" {
			qty, unit, price = "0", "Credits", "0"
		}
		if v.Charge == "Usage" {
			consumed, consumedUnit = qty, unit
		}
		desc := strings.Join([]string{"FOCUS 1.0", v.Month, v.Service, v.Charge}, " / ")
		if p.ID == oracleProvider.ID && (v.Category == "" || v.Category == "Others") {
			v.Category = "Other"
		} else if v.Category == "" {
			v.Category = "Unclassified"
		}
		record := []string{a.ID, a.Name, a.Sub, a.SubName, datasetCurrency, start, end, start, end, v.Charge, "", desc, v.Service, v.Category, "", sku, sku, "", "", "", "{}", p.Name, p.Publisher, p.Issuer, v.Billed, v.Effective, price, price, consumed, qty, price, price, consumedUnit, unit}
		if err := w.Write(record); err != nil {
			return err
		}
		costs = append(costs, v.Billed)
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return err
	}
	total, err := exactSum(costs)
	if err != nil {
		return err
	}
	f.Raw, f.Total, f.Rows = buf.Bytes(), total, len(costs)
	return nil
}
