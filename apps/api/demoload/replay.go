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
	for _, account := range demoAccounts {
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
			row.Customer = account.Customer
			row.Contract = customerOf(account.Customer).Contract
			row.Request = request
			selected = append(selected, *row)
		}
		if len(selected) == 0 {
			return Dataset{}, nil, errors.New("empty provider projection")
		}
		if provider == "Google Cloud" {
			var billed, effective []string
			for _, v := range selected {
				billed = append(billed, v.Billed)
				effective = append(effective, v.Effective)
			}
			b, err := exactSum(billed)
			if err != nil {
				return Dataset{}, nil, err
			}
			e, err := exactSum(effective)
			if err != nil {
				return Dataset{}, nil, err
			}
			selected = []ReplayRow{{Service: "Google Cloud services", Category: "Other", Charge: "Usage", Month: month, Billed: b, Effective: e}}
		}
		if err := file.encodeReplay(p, selected); err != nil {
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
		qty, unit, price := "1", "Months", v.Billed
		consumed, consumedUnit := "", ""
		if v.Charge == "Credit" {
			qty, unit, price = "0", "Credits", "0"
		}
		if v.Charge == "Usage" {
			consumed, consumedUnit = qty, unit
		}
		desc := strings.Join([]string{"FOCUS 1.0", v.Month, v.Service, v.Charge}, " / ")
		if v.Category == "" {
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
