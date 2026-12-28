package focusread

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type ServiceCost struct {
	Currency, Service, Amount string
	Total                     bool
}
type costGroup struct{ currency, service string }

var invalidCost = errors.New("cost snapshot validation failed")
var currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)
var costProfile, _ = decimal.NewProfile(decimal.ProfileSpec{ID: "focus-exact", Revision: "1", InputIntegerDigits: 20, InputScale: 18, ResultIntegerDigits: 26, ResultScale: 18, IntermediateDigits: 90})

func Costs(ctx context.Context, req Request, r Result) ([]ServiceCost, error) {
	if req.check() != nil || r.State != Complete || r.Revision < 1 || r.Rows != r.ExpectedRows || r.Rows < 0 || len(r.Problems) != 0 || req.SubAccountID == "" || req.ExpectedExportARN == "" || r.Document != Document(req.Export, req.Period) {
		return nil, invalidCost
	}
	dir := filepath.Join(req.Downloads, req.Workspace, req.Connection, documentDir(req.Export, req.Period), strconv.Itoa(r.Revision))
	raw, err := os.ReadFile(filepath.Join(dir, manifestName))
	if err != nil || len(raw) > maxManifestBytes || digest(raw) != r.Manifest {
		return nil, invalidCost
	}
	m, files, n, err := parseManifest(raw, req)
	if err != nil || m.ExecutionID != r.ExecutionID || m.ExportARN != req.ExpectedExportARN || len(files) != len(r.Files) || n != r.Rows {
		return nil, invalidCost
	}
	sums := map[costGroup]decimal.Decimal{}
	var rows int64
	for i, file := range files {
		f := r.Files[i]
		if f.Name != file.name || !f.Kept || f.Rows < 0 || f.Rows > n-rows {
			return nil, invalidCost
		}
		if err := sumPart(ctx, filepath.Join(dir, file.name), req, f, sums); err != nil {
			return nil, err
		}
		rows += f.Rows
	}
	if rows != n {
		return nil, invalidCost
	}
	var out []ServiceCost
	for k, v := range sums {
		out = append(out, ServiceCost{Currency: k.currency, Service: k.service, Amount: v.String(), Total: k.service == ""})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Currency != b.Currency {
			return a.Currency < b.Currency
		}
		if a.Total != b.Total {
			return b.Total
		}
		return a.Service < b.Service
	})
	return out, nil
}

func sumPart(ctx context.Context, path string, req Request, part File, sums map[costGroup]decimal.Decimal) error {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != part.Bytes || part.Bytes > DefaultMaxFileBytes {
		return invalidCost
	}
	file, err := os.Open(path)
	if err != nil {
		return invalidCost
	}
	defer file.Close()
	h := sha256.New()
	gz, err := gzip.NewReader(io.TeeReader(io.LimitReader(file, part.Bytes+1), h))
	if err != nil {
		return invalidCost
	}
	defer gz.Close()
	reader := csv.NewReader(&boundedCSV{r: gz, left: DefaultMaxUnpacked})
	reader.ReuseRecord = true
	header, err := reader.Read()
	if err != nil {
		return invalidCost
	}
	columns := map[string]int{}
	for i, key := range header {
		if _, dup := columns[key]; dup || key == "" {
			return invalidCost
		}
		columns[key] = i
	}
	for _, k := range []string{"BillingCurrency", "ServiceName", "BilledCost", "BillingPeriodStart", "BillingPeriodEnd", "SubAccountId"} {
		if _, ok := columns[k]; !ok {
			return invalidCost
		}
	}
	start, err := time.Parse("2006-01", req.Period)
	if err != nil {
		return invalidCost
	}
	end := start.AddDate(0, 1, 0)
	var count int64
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil || row[columns["SubAccountId"]] != req.SubAccountID {
			return invalidCost
		}
		from, e1 := time.Parse(time.RFC3339Nano, row[columns["BillingPeriodStart"]])
		to, e2 := time.Parse(time.RFC3339Nano, row[columns["BillingPeriodEnd"]])
		unit, service := row[columns["BillingCurrency"]], row[columns["ServiceName"]]
		value, err := ParseAmount(row[columns["BilledCost"]])
		if err != nil || e1 != nil || e2 != nil || !from.Equal(start) || !to.Equal(end) || !currencyCode.MatchString(unit) || strings.TrimSpace(service) == "" || len(service) > 512 {
			return invalidCost
		}
		for _, key := range []costGroup{{unit, service}, {unit, ""}} {
			if old, ok := sums[key]; ok {
				sum, err := decimal.Add(costProfile, old, value)
				if err != nil {
					return invalidCost
				}
				sums[key] = sum
			} else {
				sums[key] = value
			}
		}
		count++
		if len(sums) > 10000 || count > part.Rows {
			return invalidCost
		}
	}
	if count != part.Rows || hex.EncodeToString(h.Sum(nil)) != part.SHA256 {
		return invalidCost
	}
	return nil
}

var scientific = regexp.MustCompile(`^(-?)(0|[1-9][0-9]*)(?:[.]([0-9]+))?[eE]([+-]?[0-9]{1,2})$`)

func ParseAmount(text string) (decimal.Decimal, error) {
	if !strings.ContainsAny(text, "Ee") {
		return decimal.Parse(costProfile, text)
	}
	if len(text) > 48 {
		return decimal.Decimal{}, invalidCost
	}
	m := scientific.FindStringSubmatch(text)
	if m == nil {
		return decimal.Decimal{}, invalidCost
	}
	exp, err := strconv.Atoi(m[4])
	if err != nil || exp < -38 || exp > 38 {
		return decimal.Decimal{}, invalidCost
	}
	digits := m[2] + m[3]
	pos := len(m[2]) + exp
	if pos < 1 {
		digits = strings.Repeat("0", 1-pos) + digits
		pos = 1
	}
	if pos > len(digits) {
		digits += strings.Repeat("0", pos-len(digits))
	}
	whole := strings.TrimLeft(digits[:pos], "0")
	if whole == "" {
		whole = "0"
	}
	if tail := strings.TrimRight(digits[pos:], "0"); tail != "" {
		whole += "." + tail
	}
	return decimal.Parse(costProfile, m[1]+whole)
}
