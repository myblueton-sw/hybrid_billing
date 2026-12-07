package server

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

type focusMeasure struct {
	sum              *big.Int
	present, missing int
}

func (m focusMeasure) body() map[string]any {
	var coefficient any
	if m.present > 0 {
		coefficient = m.sum.String()
	}
	return map[string]any{"coefficient": coefficient, "present": m.present, "missing": m.missing}
}

func focusAmounts(facts []*focusFact) ([]map[string]any, error) {
	groups := map[string][]*focusFact{}
	for _, fact := range facts {
		groups[fact.currency] = append(groups[fact.currency], fact)
	}
	out := []map[string]any{}
	for _, currency := range sortedGroupKeys(groups) {
		group := groups[currency]
		entry := map[string]any{"currency": currency, "rows": len(group)}
		for _, basis := range focusBases {
			m := focusMeasure{sum: new(big.Int)}
			for _, fact := range group {
				if n := fact.numbers[basis]; n != nil {
					m.sum.Add(m.sum, n)
					m.present++
				} else {
					m.missing++
				}
			}
			if !focusFits(m.sum) {
				return nil, errFocusBound
			}
			entry[basis] = m.body()
		}
		out = append(out, entry)
	}
	return out, nil
}

func sortedGroupKeys(groups map[string][]*focusFact) []string {
	set := map[string]bool{}
	for k := range groups {
		set[k] = true
	}
	return sortedKeys(set)
}

func (f *focusFact) detail() map[string]any {
	row := map[string]any{"id": f.id, "account": f.account, "provider": f.provider, "billing_account": f.billing, "sub_account": optionalValue(f.sub),
		"service": optionalValue(f.service), "currency": f.currency, "charge_month": f.month, "consumed_unit": optionalValue(f.consumedUnit), "pricing_unit": optionalValue(f.pricingUnit),
		"billing_start": f.billingStart, "billing_end": f.billingEnd, "charge_start": f.chargeStart, "charge_end": f.chargeEnd,
		"evidence_class": focusUnclassified, "batch": f.batch, "ordinal": strconv.Itoa(f.ordinal)}
	for _, name := range focusNumbers {
		if n := f.numbers[name]; n != nil {
			row[name] = n.String()
		} else {
			row[name] = nil
		}
	}
	return row
}

type focusAccount struct {
	id, provider, billing, sub, tenant string
	subValue                           *string
	facts                              []*focusFact
}

func focusProject(workspace string, q focusSelection, source focusCollected, now time.Time) (map[string]any, error) {
	if len(source.facts) > focusCountCap {
		return nil, errFocusBound
	}
	providers, periods, currencies, accountIDs := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, fact := range source.facts {
		providers[fact.provider], periods[fact.month], currencies[fact.currency], accountIDs[fact.account] = true, true, true, true
	}
	if len(providers) > focusProviderCap || len(periods) > focusPeriodCap || len(currencies) > focusCurrencyCap {
		return nil, errFocusBound
	}
	if q.provider != "" && !providers[q.provider] || q.account != "" && !accountIDs[q.account] || q.period != "all" && !periods[q.period] {
		return nil, focusRefusal{status: http.StatusBadRequest, code: focusUnselectable}
	}
	identity := q.identity()
	snapshot := pyDigest(map[string]any{"projection": 2, "source": source.snapshot, "selection": identity})
	if q.pinned && q.snapshot != snapshot {
		return nil, focusRefusal{status: http.StatusConflict, code: focusSnapshotMoved}
	}
	var narrowed, selected []*focusFact
	for _, fact := range source.facts {
		if (q.provider == "" || fact.provider == q.provider) && (q.account == "" || fact.account == q.account) {
			narrowed = append(narrowed, fact)
			if q.period == "all" || fact.month == q.period {
				selected = append(selected, fact)
			}
		}
	}
	groups := map[string]*focusAccount{}
	var accounts []*focusAccount
	for _, fact := range selected {
		a := groups[fact.account]
		if a == nil {
			a = &focusAccount{id: fact.account, provider: fact.provider, billing: fact.billing, subValue: fact.sub, tenant: workspace}
			if fact.sub != nil {
				a.sub = *fact.sub
			}
			groups[fact.account] = a
			accounts = append(accounts, a)
		}
		a.facts = append(a.facts, fact)
	}
	sort.Slice(accounts, func(i, j int) bool {
		x, y := accounts[i], accounts[j]
		for _, pair := range [][2]string{{x.provider, y.provider}, {x.billing, y.billing}, {x.sub, y.sub}, {x.tenant, y.tenant}, {x.id, y.id}} {
			if pair[0] != pair[1] {
				return pair[0] < pair[1]
			}
		}
		return false
	})
	search := strings.ToLower(q.q)
	var found []*focusAccount
	for _, a := range accounts {
		if search == "" || strings.Contains(strings.ToLower(strings.Join([]string{a.provider, a.billing, a.sub, a.tenant}, " ")), search) {
			found = append(found, a)
		}
	}
	if q.accountAfter > len(found) || q.after > len(selected) {
		return nil, focusRefusal{status: http.StatusBadRequest, code: focusPageBad}
	}
	accountPage := []map[string]any{}
	for _, a := range found[q.accountAfter:min(len(found), q.accountAfter+focusPage)] {
		amounts, err := focusAmounts(a.facts)
		if err != nil {
			return nil, err
		}
		accountPage = append(accountPage, map[string]any{"id": a.id, "tenant": a.tenant, "provider": a.provider, "billing_account": a.billing, "sub_account": optionalValue(a.subValue),
			"native_ancestry": "unverified", "amounts": amounts, "rows": len(a.facts)})
	}
	rowPage := []map[string]any{}
	for _, fact := range selected[q.after:min(len(selected), q.after+focusPage)] {
		rowPage = append(rowPage, fact.detail())
	}
	total, err := focusAmounts(selected)
	if err != nil {
		return nil, err
	}
	byProvider := []map[string]any{}
	for _, provider := range sortedKeys(focusSet(selected, func(f *focusFact) string { return f.provider })) {
		amounts, err := focusAmounts(focusWhere(selected, func(f *focusFact) bool { return f.provider == provider }))
		if err != nil {
			return nil, err
		}
		byProvider = append(byProvider, map[string]any{"provider": provider, "amounts": amounts})
	}
	byMonth := []map[string]any{}
	for _, month := range sortedKeys(focusSet(narrowed, func(f *focusFact) string { return f.month })) {
		amounts, err := focusAmounts(focusWhere(narrowed, func(f *focusFact) bool { return f.month == month }))
		if err != nil {
			return nil, err
		}
		byMonth = append(byMonth, map[string]any{"period": month, "amounts": amounts})
	}
	provenance := map[string]int{}
	if len(selected) > 0 {
		provenance[focusUnclassified] = len(selected)
	}
	var through any
	for _, run := range source.runs {
		if through == nil || run.period < through.(string) {
			through = run.period
		}
	}
	return map[string]any{"schema": 1, "scale": focusScale, "snapshot": snapshot, "source_snapshot": source.snapshot, "selection": identity,
		"classification": focusClassified, "financial_authority": false, "observed_at": now.UTC().Format(time.RFC3339Nano), "period_basis": focusPeriodBasis,
		"company": nil, "company_mapping": focusCompanyMap, "tenants": []map[string]any{{"key": workspace, "timezone": focusTimezone}},
		"versions": source.versions, "delivery_count": len(source.runs),
		"coverage":   map[string]any{"slices": len(source.runs), "finalized_slices": len(source.runs), "complete_through": through, "expectations": focusExpectations},
		"provenance": provenance, "options": map[string]any{"providers": sortedKeys(providers), "periods": sortedKeys(periods), "currencies": sortedKeys(currencies)},
		"authorized_rows": len(source.facts), "row_count": len(selected), "amounts": total, "providers": byProvider, "months": byMonth,
		"account_count": len(accounts), "account_matches": len(found), "accounts": accountPage, "next_account_after": focusNext(q.accountAfter, len(found)),
		"rows": rowPage, "next_after": focusNext(q.after, len(selected)), "after": q.after, "account_after": q.accountAfter}, nil
}

func focusNext(at, total int) any {
	if at+focusPage < total {
		return at + focusPage
	}
	return nil
}

func focusSet(facts []*focusFact, key func(*focusFact) string) map[string]bool {
	out := map[string]bool{}
	for _, f := range facts {
		out[key(f)] = true
	}
	return out
}

func focusWhere(facts []*focusFact, keep func(*focusFact) bool) []*focusFact {
	var out []*focusFact
	for _, f := range facts {
		if keep(f) {
			out = append(out, f)
		}
	}
	return out
}

func pyDigest(v any) string {
	sum := sha256.Sum256([]byte(pyCanonical(v)))
	return hex.EncodeToString(sum[:])
}

func pyCanonical(v any) string {
	var b strings.Builder
	pyWrite(&b, v)
	return b.String()
}

func pyWrite(b *strings.Builder, v any) {
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(x))
	case int:
		b.WriteString(strconv.Itoa(x))
	case string:
		pyString(b, x)
	case []any:
		b.WriteByte('[')
		for i, item := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			pyWrite(b, item)
		}
		b.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			pyString(b, k)
			b.WriteByte(':')
			pyWrite(b, x[k])
		}
		b.WriteByte('}')
	default:
		panic(fmt.Sprintf("pyCanonical: %T", v))
	}
}

func pyString(b *strings.Builder, s string) {
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\b':
			b.WriteString(`\b`)
		case r == '\f':
			b.WriteString(`\f`)
		case r >= 0x20 && r <= 0x7e:
			b.WriteRune(r)
		case r > 0xffff:
			hi, lo := utf16.EncodeRune(r)
			fmt.Fprintf(b, `\u%04x\u%04x`, hi, lo)
		default:
			fmt.Fprintf(b, `\u%04x`, r)
		}
	}
	b.WriteByte('"')
}
