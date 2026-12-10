package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var (
	validSha      = regexp.MustCompile(`^[a-f0-9]{64}$`)
	validNumeric  = regexp.MustCompile(`^-?(?:0|[1-9]\d{0,37})$`)
	validCurrency = regexp.MustCompile(`^[A-Z]{3}$`)
	validPeriod   = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)
	validMonth    = regexp.MustCompile(`^\d{4}-\d{2}$`)
	validOrdinal  = regexp.MustCompile(`^\d{1,5}$`)
)

func decodeOverview(raw []byte) (map[string]any, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var out map[string]any
	return out, d.Decode(&out)
}

type overviewCheck struct{ problems []string }

func (c *overviewCheck) need(ok bool, format string, args ...any) {
	if !ok {
		c.problems = append(c.problems, fmt.Sprintf(format, args...))
	}
}

func jsonInt(v any) (int, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	i, err := strconv.Atoi(string(n))
	return i, err == nil
}

func jsonCount(v any) bool {
	n, ok := jsonInt(v)
	return ok && n >= 0 && n <= 10000
}

func jsonText(v any, max int) bool {
	s, ok := v.(string)
	return ok && len([]rune(s)) <= max
}

func jsonNullOrText(v any, max int) bool { return v == nil || jsonText(v, max) }

func jsonNumeric(v any) bool {
	if v == nil {
		return true
	}
	s, ok := v.(string)
	return ok && validNumeric.MatchString(s)
}

func jsonList(v any) []any {
	list, _ := v.([]any)
	return list
}

func jsonObject(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func (c *overviewCheck) amounts(where string, v any, expected int) {
	list, ok := v.([]any)
	c.need(ok && len(list) <= 64, "%s amounts list", where)
	seen, rows := map[string]bool{}, 0
	for _, item := range list {
		a := jsonObject(item)
		currency, _ := a["currency"].(string)
		c.need(validCurrency.MatchString(currency) && !seen[currency], "%s currency %v", where, a["currency"])
		seen[currency] = true
		n, _ := jsonInt(a["rows"])
		c.need(jsonCount(a["rows"]), "%s rows", where)
		rows += n
		for _, basis := range focusBases {
			m := jsonObject(a[basis])
			present, _ := jsonInt(m["present"])
			missing, _ := jsonInt(m["missing"])
			c.need(m != nil && jsonCount(m["present"]) && jsonCount(m["missing"]) && present+missing == n && jsonNumeric(m["coefficient"]) &&
				(present == 0) == (m["coefficient"] == nil), "%s %s %s measure %v", where, currency, basis, m)
		}
	}
	if expected >= 0 {
		c.need(rows == expected, "%s amounts rows %d want %d", where, rows, expected)
	}
}

func (c *overviewCheck) providers(d map[string]any, rowCount int) {
	total := 0
	for _, p := range jsonList(d["providers"]) {
		for _, a := range jsonList(jsonObject(p)["amounts"]) {
			n, _ := jsonInt(jsonObject(a)["rows"])
			total += n
		}
	}
	c.need(total == rowCount, "provider rows %d want %d", total, rowCount)
	for _, item := range jsonList(d["amounts"]) {
		a := jsonObject(item)
		for _, basis := range focusBases {
			present, missing, sum := 0, 0, new(big.Int)
			for _, p := range jsonList(d["providers"]) {
				for _, part := range jsonList(jsonObject(p)["amounts"]) {
					part := jsonObject(part)
					if part["currency"] != a["currency"] {
						continue
					}
					m := jsonObject(part[basis])
					x, _ := jsonInt(m["present"])
					y, _ := jsonInt(m["missing"])
					present, missing = present+x, missing+y
					if text, ok := m["coefficient"].(string); ok {
						n, _ := new(big.Int).SetString(text, 10)
						sum.Add(sum, n)
					}
				}
			}
			m := jsonObject(a[basis])
			wantPresent, _ := jsonInt(m["present"])
			wantMissing, _ := jsonInt(m["missing"])
			var got any
			if present > 0 {
				got = sum.String()
			}
			c.need(present == wantPresent && missing == wantMissing && got == m["coefficient"], "provider %s %s totals %v %d %d", a["currency"], basis, got, present, missing)
		}
	}
}

func (c *overviewCheck) providerNames(v any, options map[string]any) {
	if v == nil {
		return
	}
	names, ok := v.([]any)
	c.need(ok && len(names) <= 128, "provider_names")
	known, seen := map[any]bool{}, map[any]bool{}
	for _, p := range jsonList(options["providers"]) {
		known[p] = true
	}
	for _, item := range names {
		entry := jsonObject(item)
		name, _ := entry["name"].(string)
		c.need(entry != nil && known[entry["provider"]] && !seen[entry["provider"]] && utf8.RuneCountInString(name) <= 128 && strings.TrimFunc(name, focusNameSpace) == name && name != "", "provider name %v", item)
		seen[entry["provider"]] = true
	}
}

func validOverviewBody(d map[string]any, query url.Values) []string {
	c := &overviewCheck{}
	schema, _ := jsonInt(d["schema"])
	scale, _ := jsonInt(d["scale"])
	sha := func(v any) bool { s, ok := v.(string); return ok && validSha.MatchString(s) }
	c.need(schema == 1 && scale == 18 && sha(d["snapshot"]) && sha(d["source_snapshot"]), "header")
	c.need(d["classification"] == focusClassified && d["financial_authority"] == false && d["period_basis"] == focusPeriodBasis && jsonText(d["observed_at"], 64), "literals")
	c.need(jsonNullOrText(d["company"], 4096) && d["company_mapping"] == focusCompanyMap, "company")
	tenants := jsonList(d["tenants"])
	c.need(tenants != nil && len(tenants) <= 10000, "tenants")
	for _, item := range tenants {
		t := jsonObject(item)
		c.need(jsonText(t["key"], 4096) && jsonText(t["timezone"], 128), "tenant %v", t)
	}
	versions := jsonList(d["versions"])
	c.need(versions != nil && len(versions) <= 32, "versions")
	for _, v := range versions {
		c.need(jsonText(v, 16), "version %v", v)
	}
	coverage := jsonObject(d["coverage"])
	slices, _ := jsonInt(coverage["slices"])
	finalized, _ := jsonInt(coverage["finalized_slices"])
	c.need(jsonCount(d["delivery_count"]) && jsonCount(coverage["slices"]) && jsonCount(coverage["finalized_slices"]) && finalized <= slices &&
		jsonNullOrText(coverage["complete_through"], 64) && coverage["expectations"] == focusExpectations, "coverage %v", coverage)
	rowCount, _ := jsonInt(d["row_count"])
	authorized, _ := jsonInt(d["authorized_rows"])
	provenance, sum := jsonObject(d["provenance"]), 0
	c.need(provenance != nil, "provenance")
	for k, v := range provenance {
		n, _ := jsonInt(v)
		sum += n
		c.need(contains([]string{"official-public", "official-public-subset", "synthetic-contract-fixture", focusUnclassified}, k) && jsonCount(v), "provenance %s", k)
	}
	c.need(sum == rowCount, "provenance sum %d want %d", sum, rowCount)
	options := jsonObject(d["options"])
	for name, rule := range map[string]struct {
		max int
		ok  func(any) bool
	}{"providers": {128, func(v any) bool { return jsonText(v, 4096) }}, "periods": {120, func(v any) bool { s, _ := v.(string); return validPeriod.MatchString(s) }},
		"currencies": {64, func(v any) bool { s, _ := v.(string); return validCurrency.MatchString(s) }}} {
		list, ok := options[name].([]any)
		c.need(ok && len(list) <= rule.max, "options %s", name)
		for _, v := range list {
			c.need(rule.ok(v), "option %s %v", name, v)
		}
	}
	c.providerNames(d["provider_names"], options)
	c.need(jsonCount(d["authorized_rows"]) && jsonCount(d["row_count"]) && rowCount <= authorized, "counts")
	c.amounts("total", d["amounts"], rowCount)
	selection := jsonObject(d["selection"])
	defaults := map[string]string{"period": "all", "provider": "", "account": "", "basis": "billed_cost", "q": ""}
	for k, fallback := range defaults {
		want := fallback
		if query.Has(k) {
			want = query.Get(k)
		}
		c.need(selection[k] == want, "selection %s %v want %s", k, selection[k], want)
	}
	providers := jsonList(d["providers"])
	c.need(providers != nil && len(providers) <= 128, "providers")
	for _, p := range providers {
		c.need(jsonText(jsonObject(p)["provider"], 4096), "provider name")
		c.amounts("provider", jsonObject(p)["amounts"], -1)
	}
	c.providers(d, rowCount)
	months := jsonList(d["months"])
	c.need(months != nil && len(months) <= 120, "months")
	for _, m := range months {
		period, _ := jsonObject(m)["period"].(string)
		c.need(validMonth.MatchString(period), "month %s", period)
		c.amounts("month", jsonObject(m)["amounts"], -1)
	}
	accountCount, _ := jsonInt(d["account_count"])
	matches, _ := jsonInt(d["account_matches"])
	c.need(jsonCount(d["account_count"]) && jsonCount(d["account_matches"]) && matches <= accountCount, "account counts")
	accounts, ok := d["accounts"].([]any)
	c.need(ok && len(accounts) <= 25, "accounts")
	for _, item := range accounts {
		a := jsonObject(item)
		rows, _ := jsonInt(a["rows"])
		c.need(sha(a["id"]) && jsonText(a["tenant"], 4096) && jsonText(a["provider"], 4096) && jsonText(a["billing_account"], 4096) && jsonNullOrText(a["sub_account"], 4096) && jsonCount(a["rows"]), "account %v", a["id"])
		c.amounts("account", a["amounts"], rows)
	}
	rows, ok := d["rows"].([]any)
	c.need(ok && len(rows) <= 25, "rows")
	for _, item := range rows {
		r := jsonObject(item)
		ordinal, _ := r["ordinal"].(string)
		currency, _ := r["currency"].(string)
		c.need(sha(r["id"]) && sha(r["account"]) && jsonNullOrText(r["consumed_unit"], 4096) && jsonNullOrText(r["pricing_unit"], 4096), "row ids %v", r["id"])
		for _, k := range focusNumbers {
			c.need(jsonNumeric(r[k]), "row %s %v", k, r[k])
		}
		c.need(jsonText(r["billing_start"], 64) && jsonText(r["billing_end"], 64) && jsonText(r["provider"], 4096) && jsonText(r["billing_account"], 4096) &&
			jsonNullOrText(r["sub_account"], 4096) && jsonNullOrText(r["service"], 4096) && validCurrency.MatchString(currency) && jsonText(r["charge_month"], 7) &&
			jsonText(r["charge_start"], 64) && jsonText(r["charge_end"], 64) && jsonText(r["evidence_class"], 64) && jsonText(r["batch"], 64) && validOrdinal.MatchString(ordinal), "row %v", r["id"])
	}
	after, _ := jsonInt(d["after"])
	accountAfter, _ := jsonInt(d["account_after"])
	queryInt := func(k string) int { n, _ := strconv.Atoi(query.Get(k)); return n }
	c.need(jsonCount(d["after"]) && after == queryInt("after") && jsonCount(d["account_after"]) && accountAfter == queryInt("account_after"), "offsets")
	c.need(len(rows) == min(25, rowCount-after) && len(accounts) == min(25, matches-accountAfter), "page sizes %d %d", len(rows), len(accounts))
	next := func(at, total int) any {
		if at+25 < total {
			return json.Number(strconv.Itoa(at + 25))
		}
		return nil
	}
	c.need(d["next_after"] == next(after, rowCount) && d["next_account_after"] == next(accountAfter, matches), "next %v %v", d["next_after"], d["next_account_after"])
	c.need(!query.Has("snapshot") || query.Get("snapshot") == d["snapshot"], "snapshot echo")
	return c.problems
}
