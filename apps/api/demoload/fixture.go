package demoload

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"
)

var decimalText = regexp.MustCompile(`^-?[0-9]{1,30}(\.[0-9]{1,30})?$`)

type fixture struct {
	raw      []byte
	account  string
	currency string
	period   time.Time
	total    string
	rows     int
}

func (f fixture) label() string { return f.period.Format("2006-01") }

func (f fixture) firstDay() string { return f.period.Format(time.DateOnly) }

func (f fixture) nextMonth() string { return f.period.AddDate(0, 1, 0).Format(time.DateOnly) }

func parseFixture(raw []byte) (fixture, error) {
	records, err := csv.NewReader(bytes.NewReader(raw)).ReadAll()
	if err != nil {
		return fixture{}, fmt.Errorf("the fixture is not CSV: %w", err)
	}
	if len(records) < 2 {
		return fixture{}, errors.New("the fixture has no rows")
	}
	column := map[string]int{}
	for i, name := range records[0] {
		column[strings.TrimPrefix(name, "\ufeff")] = i
	}
	for _, name := range []string{"BillingAccountId", "BillingCurrency", "BillingPeriodStart", "BilledCost"} {
		if _, ok := column[name]; !ok {
			return fixture{}, fmt.Errorf("the fixture has no %s column", name)
		}
	}
	single := map[string]map[string]bool{"BillingAccountId": {}, "BillingCurrency": {}, "BillingPeriodStart": {}}
	var costs []string
	for _, row := range records[1:] {
		for name := range single {
			single[name][row[column[name]]] = true
		}
		costs = append(costs, row[column["BilledCost"]])
	}
	values := map[string]string{}
	for name, seen := range single {
		if len(seen) != 1 {
			return fixture{}, fmt.Errorf("the fixture must hold one %s, found %d", name, len(seen))
		}
		for value := range seen {
			values[name] = value
		}
	}
	period, err := time.Parse(time.RFC3339, values["BillingPeriodStart"])
	if err != nil || period.Location() != time.UTC || period.Day() != 1 || !period.Equal(period.Truncate(24*time.Hour)) {
		return fixture{}, errors.New("the fixture's BillingPeriodStart must be the first day of a month at 00:00:00Z")
	}
	total, err := exactSum(costs)
	if err != nil {
		return fixture{}, err
	}
	return fixture{raw: raw, account: values["BillingAccountId"], currency: values["BillingCurrency"], period: period, total: total, rows: len(costs)}, nil
}

func exactSum(values []string) (string, error) {
	scale := 0
	for _, v := range values {
		if !decimalText.MatchString(v) {
			return "", fmt.Errorf("the fixture has a BilledCost %q that is not a plain decimal", v)
		}
		if _, frac, ok := strings.Cut(v, "."); ok {
			scale = max(scale, len(frac))
		}
	}
	sum := new(big.Int)
	for _, v := range values {
		whole, frac, _ := strings.Cut(v, ".")
		negative := strings.HasPrefix(whole, "-")
		digits := strings.TrimPrefix(whole, "-") + frac + strings.Repeat("0", scale-len(frac))
		n, _ := new(big.Int).SetString(digits, 10)
		if negative {
			n.Neg(n)
		}
		sum.Add(sum, n)
	}
	sign := ""
	if sum.Sign() < 0 {
		sign = "-"
		sum.Neg(sum)
	}
	text := sum.String()
	if len(text) <= scale {
		text = strings.Repeat("0", scale-len(text)+1) + text
	}
	whole, frac := text[:len(text)-scale], strings.TrimRight(text[len(text)-scale:], "0")
	if frac == "" {
		return sign + whole, nil
	}
	return sign + whole + "." + frac, nil
}
