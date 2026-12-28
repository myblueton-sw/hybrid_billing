package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/csv"
	"encoding/json"
	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type cloudMonth struct {
	Source, Period string
	Rows           int64
	Groups         map[string]string
}

var isoUnit = regexp.MustCompile("^[A-Z]{3}$")

func (m *cloudMonth) add(account, sub, service, unit, value string, n int64) error {
	if strings.TrimSpace(account) == "" || strings.TrimSpace(service) == "" || len(account)+len(sub)+len(service) > 1500 || !isoUnit.MatchString(unit) || n < 1 || n > 1000000000-m.Rows {
		return invalidDelivery
	}
	key, _ := json.Marshal([]string{account, sub, service, unit})
	v, e := focusread.ParseAmount(value)
	if e != nil {
		return invalidDelivery
	}
	if prev, ok := m.Groups[string(key)]; ok {
		old, e := decimal.Parse(money, prev)
		if e != nil {
			return invalidDelivery
		}
		v, e = decimal.Add(money, old, v)
		if e != nil {
			return invalidDelivery
		}
	} else if len(m.Groups) >= 50000 {
		return invalidDelivery
	}
	m.Groups[string(key)] = v.String()
	m.Rows += n
	return nil
}
func atBoundary(v string, t time.Time) bool {
	for _, layout := range []string{time.RFC3339Nano, time.DateOnly, "01/02/2006", "2006-01-02 15:04:05", "01/02/2006 15:04:05"} {
		if x, e := time.Parse(layout, v); e == nil && x.Equal(t) {
			return true
		}
	}
	return false
}

type chargeWindow struct{ from, to time.Time }

func (m *cloudMonth) parse(s cloudSource, windows map[string]chargeWindow, raw []byte, name string, start time.Time, budget *int64) error {
	var src io.Reader = bytes.NewReader(raw)
	if strings.HasSuffix(name, ".gz") {
		z, e := gzip.NewReader(src)
		if e != nil {
			return invalidDelivery
		}
		defer z.Close()
		src = z
	}
	limit := &io.LimitedReader{R: src, N: *budget + 1}
	reader := csv.NewReader(limit)
	h, e := reader.Read()
	if e != nil {
		return invalidDelivery
	}
	idx := map[string]int{}
	for i, k := range h {
		k = strings.TrimPrefix(k, "\ufeff")
		if _, ok := idx[k]; ok {
			return invalidDelivery
		}
		idx[k] = i
	}
	for _, k := range []string{"BillingAccountId", "SubAccountId", "ServiceName", "BillingCurrency", "BilledCost", "BillingPeriodStart", "BillingPeriodEnd"} {
		if _, ok := idx[k]; !ok {
			return invalidDelivery
		}
	}
	end := start.AddDate(0, 1, 0)
	for {
		r, e := reader.Read()
		if e == io.EOF && limit.N > 0 {
			*budget = limit.N - 1
			return nil
		}
		if e != nil || !atBoundary(r[idx["BillingPeriodStart"]], start) || !atBoundary(r[idx["BillingPeriodEnd"]], end) {
			return invalidDelivery
		}
		if s.Provider == "azure" {
			if !strings.EqualFold(r[idx["SubAccountId"]], s.Project) {
				return unsafeScope
			}
		} else {
			if r[idx["BillingAccountId"]] != s.Tenant {
				return unsafeScope
			}
			a, ok := idx["ChargePeriodStart"]
			b, yes := idx["ChargePeriodEnd"]
			if !ok || !yes {
				return invalidDelivery
			}
			from, e := time.Parse(time.RFC3339Nano, r[a])
			to, err := time.Parse(time.RFC3339Nano, r[b])
			if e != nil || err != nil || !to.After(from) {
				return invalidDelivery
			}
			w := windows[name]
			if w.from.IsZero() || from.Before(w.from) {
				w.from = from
			}
			if to.After(w.to) {
				w.to = to
			}
			windows[name] = w
		}
		if e = m.add(r[idx["BillingAccountId"]], r[idx["SubAccountId"]], r[idx["ServiceName"]], r[idx["BillingCurrency"]], r[idx["BilledCost"]], 1); e != nil {
			return e
		}
	}
}

type blob struct {
	Name, Etag string
	Size       int64
	Properties struct {
		LastModified  time.Time
		Etag          string
		ContentLength int64
	}
}

func (c callCLI) objects(ctx context.Context, s cloudSource, start time.Time, m *cloudMonth) error {
	azure := s.Provider == "azure"
	var files []blob
	home, _ := os.UserHomeDir()
	prefix := "FOCUS Reports/" + start.Format("2006/01") + "/"
	common := []string{"--namespace-name", "bling", "--bucket-name", s.Container, "--region", s.Region, "--profile", "DEFAULT", "--config-file", filepath.Join(home, ".oci", "config"), "--auth", "api_key"}
	if azure {
		prefix = s.Prefix + start.Format("20060102") + "-" + start.AddDate(0, 1, -1).Format("20060102") + "/"
		common = []string{"--subscription", s.Project, "--account-name", s.Dataset, "--container-name", s.Container, "--auth-mode", "login"}
		if e := c.read(ctx, &files, "az", append([]string{"storage", "blob", "list", "--prefix", prefix, "--num-results", "5000", "-o", "json"}, common...)...); e != nil {
			return e
		}
		if len(files) >= 5000 {
			return invalidDelivery
		}
	} else {
		var list struct{ Data []blob }
		if e := c.read(ctx, &list, "oci", append([]string{"os", "object", "list", "--prefix", prefix, "--fields", "name,size,etag", "--all", "--output", "json"}, common...)...); e != nil {
			return e
		}
		files = list.Data
	}
	get := func(f blob) ([]byte, error) {
		if f.Etag == "" || f.Size < 1 || f.Size > 64<<20 {
			return nil, invalidDelivery
		}
		var raw []byte
		var err error
		if azure {
			dir, e := os.MkdirTemp("", "hb-blob-")
			if e != nil {
				return nil, invalidDelivery
			}
			defer os.RemoveAll(dir)
			file := filepath.Join(dir, "part")
			_, err = c(ctx, "az", append([]string{"storage", "blob", "download", "--file", file, "--name", f.Name, "--if-match", f.Etag, "--no-progress", "-o", "none"}, common...)...)
			if err == nil {
				st, e := os.Stat(file)
				if e != nil || st.Size() != f.Size {
					return nil, invalidDelivery
				}
				raw, err = os.ReadFile(file)
			}
		} else {
			raw, err = c(ctx, "oci", append([]string{"os", "object", "get", "--name", f.Name, "--if-match", f.Etag, "--file", "-"}, common...)...)
		}
		if err != nil || int64(len(raw)) != f.Size {
			return nil, invalidDelivery
		}
		return raw, nil
	}
	index := map[string]blob{}
	var latest blob
	tie := false
	for _, f := range files {
		if !strings.HasPrefix(f.Name, prefix) || path.Clean(f.Name) != f.Name || strings.ContainsAny(f.Name, "\\\r\n") || index[f.Name].Name != "" {
			return invalidDelivery
		}
		if azure {
			f.Size = f.Properties.ContentLength
			f.Etag = f.Properties.Etag
			if path.Base(f.Name) == "manifest.json" {
				t := f.Properties.LastModified
				if t.IsZero() {
					return invalidDelivery
				}
				if t.After(latest.Properties.LastModified) {
					latest = f
					tie = false
				} else if t.Equal(latest.Properties.LastModified) {
					tie = true
				}
			}
		}
		index[f.Name] = f
	}
	if azure {
		if latest.Name == "" {
			return noFiles
		}
		if tie {
			return invalidDelivery
		}
		raw, e := get(latest)
		if e != nil {
			return e
		}
		var manifest struct {
			ExportConfig struct{ ResourceId string }
			BlobCount    int
			Blobs        []struct {
				BlobName  string
				ByteCount int64
			}
		}
		if json.Unmarshal(raw, &manifest) != nil || manifest.BlobCount != len(manifest.Blobs) || manifest.BlobCount == 0 {
			return invalidDelivery
		}
		if !strings.EqualFold(manifest.ExportConfig.ResourceId, "/subscriptions/"+s.Project+"/providers/Microsoft.CostManagement/exports/"+s.Name) {
			return unsafeScope
		}
		files = nil
		for _, part := range manifest.Blobs {
			f, ok := index[part.BlobName]
			if !ok || path.Dir(f.Name) != path.Dir(latest.Name) || part.ByteCount != f.Size {
				return invalidDelivery
			}
			files = append(files, f)
			delete(index, f.Name)
		}
	}
	if len(files) > 1000 {
		return invalidDelivery
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	windows := map[string]chargeWindow{}
	budget := int64(256 << 20)
	for _, f := range files {
		if !strings.HasSuffix(f.Name, ".csv") && !strings.HasSuffix(f.Name, ".csv.gz") {
			return invalidDelivery
		}
		raw, e := get(f)
		if e != nil {
			return e
		}
		if e = m.parse(s, windows, raw, f.Name, start, &budget); e != nil {
			return e
		}
		if w, ok := windows[f.Name]; ok {
			for k, v := range windows {
				if k != f.Name && v.from.Before(w.to) && w.from.Before(v.to) {
					return invalidDelivery
				}
			}
		}
	}
	return nil
}
func (c callCLI) collect(ctx context.Context, s cloudSource, start time.Time) (cloudMonth, error) {
	m := cloudMonth{Source: s.fingerprint(), Period: start.Format("2006-01"), Groups: map[string]string{}}
	if s.Provider == "gcp" {
		raw, e := c.google(ctx, s, start)
		if e != nil {
			return m, e
		}
		var rows []struct{ BillingAccountId, SubAccountId, ServiceName, BillingCurrency, BilledCost, N string }
		if json.Unmarshal(raw, &rows) != nil {
			return m, invalidDelivery
		}
		for _, r := range rows {
			n, e := strconv.ParseInt(r.N, 10, 64)
			if e != nil || m.add(r.BillingAccountId, r.SubAccountId, r.ServiceName, r.BillingCurrency, r.BilledCost, n) != nil {
				return m, invalidDelivery
			}
		}
	} else if e := c.objects(ctx, s, start, &m); e != nil {
		return m, e
	}
	if m.Rows == 0 {
		return m, noFiles
	}
	return m, nil
}
