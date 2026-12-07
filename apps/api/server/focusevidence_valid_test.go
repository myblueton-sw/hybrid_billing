package server

import (
	"encoding/json"
	"net/url"
	"strconv"
)

func evidenceSha(v any) bool {
	s, ok := v.(string)
	return ok && validSha.MatchString(s)
}

func (c *overviewCheck) evidenceEnvelope(d map[string]any, query url.Values, profile, classification string) {
	schema, _ := jsonInt(d["schema"])
	scale, _ := jsonInt(d["scale"])
	c.need(schema == 1 && scale == 18 && d["profile"] == profile && d["classification"] == classification && d["financial_authority"] == false, "literals")
	c.need(evidenceSha(d["snapshot"]) && evidenceSha(d["source_snapshot"]) && evidenceSha(d["mapping_digest"]) && jsonNullOrText(d["company"], 64), "digests")
	c.need(jsonText(d["observed_at"], 64) && d["period_basis"] == focusPeriodBasis, "observed and basis")
	versions := jsonList(d["versions"])
	c.need(versions != nil && len(versions) <= 32, "versions")
	selection := jsonObject(d["selection"])
	for _, k := range []string{"period", "provider", "account", "q"} {
		want := ""
		if k == "period" {
			want = "all"
		}
		if query.Has(k) {
			want = query.Get(k)
		}
		c.need(selection[k] == want, "selection %s %v want %s", k, selection[k], want)
	}
	c.need(!query.Has("snapshot") || query.Get("snapshot") == d["snapshot"], "snapshot echo")
	coverage := jsonObject(d["coverage"])
	slices, _ := jsonInt(coverage["slices"])
	finalized, _ := jsonInt(coverage["finalized_slices"])
	c.need(jsonCount(coverage["slices"]) && jsonCount(coverage["finalized_slices"]) && finalized <= slices && jsonNullOrText(coverage["complete_through"], 64) &&
		coverage["expectations"] == focusExpectations, "coverage %v", coverage)
	options := jsonObject(d["options"])
	for name, rule := range map[string]struct {
		max int
		ok  func(any) bool
	}{"providers": {128, func(v any) bool { return jsonText(v, 64) }}, "periods": {120, func(v any) bool { s, _ := v.(string); return validPeriod.MatchString(s) }},
		"currencies": {64, func(v any) bool { s, _ := v.(string); return validCurrency.MatchString(s) }}} {
		list, ok := options[name].([]any)
		c.need(ok && len(list) <= rule.max, "options %s", name)
		for _, v := range list {
			c.need(rule.ok(v), "option %s %v", name, v)
		}
	}
	provider, _ := selection["provider"].(string)
	period, _ := selection["period"].(string)
	c.need(provider == "" || contains(evidenceStrings(options["providers"]), provider), "selected provider is offered")
	c.need(period == "all" || contains(evidenceStrings(options["periods"]), period), "selected period is offered")
}

func evidenceStrings(v any) []string {
	out := []string{}
	for _, item := range jsonList(v) {
		s, _ := item.(string)
		out = append(out, s)
	}
	return out
}

func (c *overviewCheck) evidenceAmounts(where string, v any, rows int, currencies []string) {
	c.amounts(where, v, rows)
	for _, item := range jsonList(v) {
		a := jsonObject(item)
		n, _ := jsonInt(a["rows"])
		currency, _ := a["currency"].(string)
		c.need(n > 0 && contains(currencies, currency), "%s currency %s offered with rows", where, currency)
	}
}

func (c *overviewCheck) evidenceAccounts(d map[string]any, query url.Values, rowCount int) {
	count, _ := jsonInt(d["account_count"])
	matches, _ := jsonInt(d["account_matches"])
	after, _ := jsonInt(d["account_after"])
	c.need(jsonCount(d["account_count"]) && jsonCount(d["account_matches"]) && matches <= count && count <= rowCount, "account counts")
	accounts := jsonList(d["accounts"])
	c.need(accounts != nil && len(accounts) == min(25, matches-after), "account page")
	want, _ := strconv.Atoi(query.Get("account_after"))
	c.need(after == want, "account_after echo")
	var next any
	if after+len(accounts) < matches {
		next = json.Number(strconv.Itoa(after + len(accounts)))
	}
	c.need(d["next_account_after"] == next, "next_account_after %v", d["next_account_after"])
	selection := jsonObject(d["selection"])
	seen := map[string]bool{}
	for _, item := range accounts {
		a := jsonObject(item)
		id, _ := a["id"].(string)
		rows, _ := jsonInt(a["rows"])
		c.need(evidenceSha(id) && !seen[id] && jsonText(a["tenant"], 64) && jsonText(a["provider"], 64) && jsonText(a["billing_account"], 4096) &&
			jsonNullOrText(a["sub_account"], 4096) && rows > 0 && rows <= rowCount, "account %v", a)
		c.need(selection["provider"] == "" || a["provider"] == selection["provider"], "account provider")
		seen[id] = true
	}
}

func validCommitmentsBody(d map[string]any, query url.Values) []string {
	c := &overviewCheck{}
	c.evidenceEnvelope(d, query, commitmentProfile, commitmentClassified)
	counts := map[string]int{}
	for _, k := range []string{"authorized_rows", "row_count", "identified_rows", "unidentified_rows", "group_count", "account_count", "account_matches"} {
		counts[k], _ = jsonInt(d[k])
		c.need(jsonCount(d[k]), "count %s", k)
	}
	c.need(counts["row_count"] <= counts["authorized_rows"] && counts["identified_rows"]+counts["unidentified_rows"] == counts["row_count"] &&
		counts["group_count"] <= counts["identified_rows"] && counts["account_matches"] <= counts["account_count"], "count relations %v", counts)
	currencies := evidenceStrings(jsonObject(d["options"])["currencies"])
	c.evidenceAmounts("identified", d["identified_amounts"], counts["identified_rows"], currencies)
	c.evidenceAmounts("unidentified", d["unidentified_amounts"], counts["unidentified_rows"], currencies)
	reasons, total := jsonObject(d["unidentified_reasons"]), 0
	c.need(len(reasons) == len(focusFieldStates), "reason keys %v", reasons)
	for _, state := range focusFieldStates {
		n, ok := jsonInt(reasons[state])
		c.need(ok && jsonCount(reasons[state]), "reason %s", state)
		total += n
	}
	c.need(total == counts["unidentified_rows"], "reasons sum %d", total)
	groups := jsonList(d["groups"])
	after, _ := jsonInt(d["after"])
	want, _ := strconv.Atoi(query.Get("after"))
	c.need(groups != nil && len(groups) == min(25, counts["group_count"]-after) && after == want, "group page")
	var next any
	if after+len(groups) < counts["group_count"] {
		next = json.Number(strconv.Itoa(after + len(groups)))
	}
	c.need(d["next_after"] == next, "next_after")
	if after == 0 && next == nil {
		c.need(len(groups) == counts["group_count"] && (counts["identified_rows"] == 0) == (len(groups) == 0), "complete groups cover identified rows")
	}
	c.evidenceAccounts(d, query, counts["row_count"])
	c.need(d["selected"] == nil && query.Get("group") == "" && query.Get("row_after") == "", "selected without a group")
	return c.problems
}

func validMarketplaceBody(d map[string]any, query url.Values) []string {
	c := &overviewCheck{}
	c.evidenceEnvelope(d, query, marketplaceProfile, marketplaceClassified)
	rowCount, _ := jsonInt(d["row_count"])
	authorized, _ := jsonInt(d["authorized_rows"])
	c.need(jsonCount(d["row_count"]) && jsonCount(d["authorized_rows"]) && rowCount <= authorized, "rows")
	counts := jsonObject(d["counts"])
	candidate, _ := jsonInt(counts["candidate"])
	same, _ := jsonInt(counts["no_difference"])
	unknown, _ := jsonInt(counts["unknown"])
	c.need(len(counts) == 3 && jsonCount(counts["candidate"]) && jsonCount(counts["no_difference"]) && jsonCount(counts["unknown"]) && candidate+same+unknown == rowCount, "counts %v", counts)
	currencies := evidenceStrings(jsonObject(d["options"])["currencies"])
	c.evidenceAmounts("candidate", d["candidate_amounts"], candidate, currencies)
	c.evidenceAmounts("unknown", d["unknown_amounts"], unknown, currencies)
	rows := jsonList(d["rows"])
	after, _ := jsonInt(d["after"])
	want, _ := strconv.Atoi(query.Get("after"))
	c.need(rows != nil && len(rows) == min(25, candidate-after) && after == want, "row page")
	var next any
	if after+len(rows) < candidate {
		next = json.Number(strconv.Itoa(after + 25))
	}
	c.need(d["next_after"] == next, "next_after")
	for _, a := range jsonList(d["candidate_amounts"]) {
		for _, basis := range focusBases {
			present := 0
			for _, r := range rows {
				if _, ok := jsonObject(r)[basis].(string); ok && jsonObject(r)["currency"] == jsonObject(a)["currency"] {
					present++
				}
			}
			p, _ := jsonInt(jsonObject(jsonObject(a)[basis])["present"])
			c.need(present <= p, "candidate rows within totals")
		}
	}
	c.evidenceAccounts(d, query, rowCount)
	c.need(d["selected"] == nil && query.Get("row") == "", "selected without a row")
	return c.problems
}
