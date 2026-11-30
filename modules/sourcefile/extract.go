package sourcefile

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
)

var ErrExtraction = errors.New("the original could not be extracted")

type Extracted struct {
	Key      string
	Locator  string
	Amount   string
	Currency string
}

type Extractor interface {
	Method() string
	Extract(original []byte) ([]Extracted, error)
}

type Misread string

const (
	DecimalMisread  Misread = "decimal"
	CurrencyMisread Misread = "currency"
)

const SyntheticMethod = "synthetic-fixture:v1"

type SyntheticLine struct {
	Key      string `json:"key"`
	Locator  string `json:"locator"`
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
}

type SyntheticScan struct {
	Lines []SyntheticLine `json:"lines"`
}

type SyntheticExtractor struct {
	Misreads map[string]Misread
}

func (SyntheticExtractor) Method() string { return SyntheticMethod }

func (e SyntheticExtractor) Extract(original []byte) ([]Extracted, error) {
	decoder := json.NewDecoder(bytes.NewReader(original))
	decoder.DisallowUnknownFields()
	var scan SyntheticScan
	if err := decoder.Decode(&scan); err != nil || len(scan.Lines) == 0 {
		return nil, ErrExtraction
	}
	out := make([]Extracted, 0, len(scan.Lines))
	for _, line := range scan.Lines {
		read := Extracted{Key: line.Key, Locator: line.Locator, Amount: line.Amount, Currency: line.Currency}
		switch e.Misreads[line.Key] {
		case DecimalMisread:
			read.Amount = strings.Replace(read.Amount, ".", "", 1)
		case CurrencyMisread:
			read.Currency = map[string]string{"USD": "EUR", "EUR": "USD"}[read.Currency]
			if read.Currency == "" {
				read.Currency = "XXX"
			}
		}
		out = append(out, read)
	}
	return out, nil
}
