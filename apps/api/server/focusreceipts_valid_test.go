package server

import (
	"encoding/json"
	"math/big"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	receiptInstant  = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.(\d{1,9}))?(Z|\+00:00)$`)
	receiptDecimal  = regexp.MustCompile(`^(0|[1-9][0-9]{0,18})$`)
	receiptVersion  = regexp.MustCompile(`^\d{1,2}\.\d{1,2}$`)
	receiptConnName = regexp.MustCompile(`^([a-z][a-z0-9_-]{0,63})$`)
	receiptReason   = regexp.MustCompile(`^[a-z][a-z0-9_]{0,79}$`)
	receiptStages   = map[string][]string{"delivery": {"registered", "verified", "sealed"},
		"quarantine": {"quarantined", "replacement-requested", "escalated", "resolved", "deleted"},
		"coverage":   {"registered", "verified", "sealed", "quarantined", "replacement-requested", "escalated", "missing", "late"}}
	receiptRequired = map[string][]string{
		"delivery":   {"window_start", "window_end", "source_revision", "focus_version", "declared_rows", "file_digest", "mapping_digest", "received_at"},
		"quarantine": {"connection", "window_start", "window_end", "source_revision", "declared_rows", "focus_version", "file_digest", "received_at", "reason"},
		"coverage":   {"connection", "window_start", "window_end", "focus_version", "published"}}
	receiptAbsent = map[string][]string{
		"delivery":   {"reason", "root_receipt", "replaced_by", "attempts"},
		"quarantine": {"format", "file_bytes", "mapping_digest"},
		"coverage": {"source_revision", "format", "declared_rows", "file_bytes", "file_digest", "mapping_digest", "received_at", "reason", "root_receipt", "replaced_by",
			"attempts"}}
	receiptViewKind = map[string]string{"imports": "delivery", "quarantine": "quarantine", "completeness": "coverage"}
)

func receiptISO(v any) bool {
	s, ok := v.(string)
	if !ok {
		return false
	}
	m := receiptInstant.FindStringSubmatch(s)
	if m == nil || strings.HasPrefix(m[1], "0000") {
		return false
	}
	_, err := time.Parse("2006-01-02", m[1])
	h, _ := strconv.Atoi(m[2])
	mi, _ := strconv.Atoi(m[3])
	se, _ := strconv.Atoi(m[4])
	return err == nil && h < 24 && mi < 60 && se < 60
}

func receiptChronology(s string) string {
	frac := ""
	if len(s) > 19 && s[19] == '.' {
		end := 20
		for end < len(s) && s[end] >= '0' && s[end] <= '9' {
			end++
		}
		frac = s[20:end]
	}
	return s[:19] + "." + frac + strings.Repeat("0", 9-len(frac))
}

func receiptDecimalIn(v any, low, high *big.Int) bool {
	s, ok := v.(string)
	if !ok || !receiptDecimal.MatchString(s) {
		return false
	}
	n, _ := new(big.Int).SetString(s, 10)
	return n.Cmp(low) >= 0 && n.Cmp(high) <= 0
}

func exactKeys(v map[string]any, names []string) bool {
	if v == nil || len(v) != len(names) {
		return false
	}
	for _, k := range names {
		if _, ok := v[k]; !ok {
			return false
		}
	}
	return true
}

func (c *overviewCheck) receiptRecord(r map[string]any, view string) {
	c.need(exactKeys(r, receiptRecordKeys), "record keys %v", r)
	kind, _ := r["kind"].(string)
	stage, _ := r["stage"].(string)
	c.need(evidenceSha(r["id"]) && contains(receiptStages[kind], stage) && receiptViewKind[view] == kind, "record kind %s stage %s view %s", kind, stage, view)
	if conn, ok := r["connection"].(string); r["connection"] != nil {
		c.need(ok && receiptConnName.MatchString(conn), "connection")
	}
	for _, k := range []string{"file_digest", "mapping_digest", "root_receipt", "replaced_by"} {
		c.need(r[k] == nil || evidenceSha(r[k]), "%s", k)
	}
	for _, k := range []string{"window_start", "window_end", "received_at", "complete_through"} {
		c.need(r[k] == nil || receiptISO(r[k]), "%s %v", k, r[k])
	}
	start, _ := r["window_start"].(string)
	end, _ := r["window_end"].(string)
	c.need((r["window_start"] == nil) == (r["window_end"] == nil) && (r["window_start"] == nil || receiptChronology(start) < receiptChronology(end)), "window order")
	one, zero := big.NewInt(1), big.NewInt(0)
	c.need(r["source_revision"] == nil || receiptDecimalIn(r["source_revision"], one, new(big.Int).SetUint64(1<<63-1)), "source_revision")
	c.need(r["declared_rows"] == nil || receiptDecimalIn(r["declared_rows"], zero, big.NewInt(10000)), "declared_rows")
	c.need(r["file_bytes"] == nil || receiptDecimalIn(r["file_bytes"], zero, big.NewInt(16777216)), "file_bytes")
	c.need(r["attempts"] == nil || receiptDecimalIn(r["attempts"], zero, big.NewInt(10)), "attempts")
	version, _ := r["focus_version"].(string)
	c.need(r["focus_version"] == nil || len(version) <= 8 && receiptVersion.MatchString(version), "focus_version")
	c.need(r["format"] == nil || r["format"] == "csv" || r["format"] == "parquet", "format")
	reason, _ := r["reason"].(string)
	c.need(r["reason"] == nil || receiptReason.MatchString(reason), "reason")
	for _, k := range []string{"finalized", "known_zero", "published"} {
		_, isBool := r[k].(bool)
		c.need(r[k] == nil || isBool, "%s", k)
	}
	if kind != "coverage" {
		c.need(r["complete_through"] == nil && r["finalized"] == nil && r["known_zero"] == nil && r["published"] == nil, "coverage fields on %s", kind)
	}
	for _, k := range receiptRequired[kind] {
		c.need(r[k] != nil, "required %s", k)
	}
	for _, k := range receiptAbsent[kind] {
		c.need(r[k] == nil, "absent %s", k)
	}
	c.need(r["attempts"] == nil || r["root_receipt"] != nil, "attempts need a root")
	c.need(r["replaced_by"] != r["id"], "self replacement")
}

func validReceiptsBody(d map[string]any, q url.Values) []string {
	c := &overviewCheck{}
	c.need(exactKeys(d, []string{"schema", "profile", "read_only", "financial_authority", "commands", "view", "selection", "audience", "member_count", "auth_scope",
		"permission_revision", "snapshot", "observed_at", "total", "next_after", "capabilities", "records"}), "envelope keys")
	view := q.Get("view")
	after, _ := strconv.Atoi(q.Get("after"))
	schema, _ := jsonInt(d["schema"])
	c.need(schema == 1 && d["profile"] == receiptsProfile && d["read_only"] == true && d["financial_authority"] == false && d["commands"] == receiptsUnconnected && d["view"] == view, "literals")
	selection := jsonObject(d["selection"])
	echoed, _ := jsonInt(selection["after"])
	c.need(exactKeys(selection, []string{"q", "after"}) && selection["q"] == q.Get("q") && echoed == after, "selection")
	members, _ := jsonInt(d["member_count"])
	c.need((d["audience"] == "tenant" || d["audience"] == "company") && members >= 1 && members <= 10000, "audience")
	c.need(evidenceSha(d["auth_scope"]) && evidenceSha(d["permission_revision"]) && evidenceSha(d["snapshot"]) && receiptISO(d["observed_at"]), "digests and time")
	c.need(!q.Has("snapshot") || q.Get("snapshot") == d["snapshot"], "snapshot echo")
	c.need(!q.Has("permission_revision") || q.Get("permission_revision") == d["permission_revision"], "permission echo")
	capabilities := jsonObject(d["capabilities"])
	c.need(exactKeys(capabilities, []string{"receipts", "completeness", "extraction"}) && capabilities["receipts"] == "fully-authorized-metadata-only" &&
		(capabilities["completeness"] == "registered-expectations-only" || capabilities["completeness"] == "unavailable") && capabilities["extraction"] == receiptsUnconnected, "capabilities")
	records, ok := d["records"].([]any)
	c.need(ok && len(records) <= 25, "records")
	seen := map[string]bool{}
	for _, item := range records {
		r := jsonObject(item)
		id, _ := r["id"].(string)
		c.need(!seen[id], "duplicate record")
		seen[id] = true
		c.receiptRecord(r, view)
	}
	if view == "extraction" || view == "completeness" && capabilities["completeness"] == "unavailable" {
		c.need(d["total"] == nil && d["next_after"] == nil && len(records) == 0, "unsupported view")
		return c.problems
	}
	total, ok := jsonInt(d["total"])
	c.need(ok && total >= 0 && total <= 10000 && after <= total && len(records) == min(25, total-after), "total and page")
	var next any
	if after+len(records) < total {
		next = json.Number(strconv.Itoa(after + len(records)))
	}
	c.need(d["next_after"] == next && (next == nil || len(records) == 25), "next_after")
	return c.problems
}

func validStatusBody(d map[string]any, scope map[string]any) []string {
	c := &overviewCheck{}
	c.need(exactKeys(d, []string{"schema", "profile", "read_only", "financial_authority", "audience", "member_count", "auth_scope", "permission_revision", "snapshot",
		"observed_at", "row_count", "delivery_count", "versions", "provenance", "providers", "periods", "upstream_completeness", "source_classification",
		"original_availability"}), "keys")
	schema, _ := jsonInt(d["schema"])
	c.need(schema == 1 && d["profile"] == statusProfile && d["read_only"] == true && d["financial_authority"] == false && d["upstream_completeness"] == "unverified" &&
		d["source_classification"] == "exploratory-query-only" && d["original_availability"] == "not-checked", "literals")
	c.need(evidenceSha(d["auth_scope"]) && evidenceSha(d["permission_revision"]) && evidenceSha(d["snapshot"]) && receiptISO(d["observed_at"]), "digests")
	for _, k := range []string{"audience", "member_count", "auth_scope", "permission_revision"} {
		c.need(d[k] == scope[k], "scope %s differs from the receipts scope", k)
	}
	rows, _ := jsonInt(d["row_count"])
	deliveries, _ := jsonInt(d["delivery_count"])
	c.need(jsonCount(d["row_count"]) && jsonCount(d["delivery_count"]) && deliveries <= rows, "counts")
	versions := evidenceStrings(d["versions"])
	c.need(len(versions) <= 128 && len(versions) <= deliveries, "versions")
	for i, v := range versions {
		c.need(receiptVersion.MatchString(v) && (i == 0 || versions[i-1] < v), "version %s", v)
	}
	provenance, sum := jsonObject(d["provenance"]), 0
	c.need(exactKeys(provenance, focusProvenance), "provenance keys")
	for _, k := range focusProvenance {
		n, _ := jsonInt(provenance[k])
		sum += n
	}
	c.need(sum == rows, "provenance sum")
	providers, sum, last := jsonList(d["providers"]), 0, ""
	c.need(len(providers) <= 128, "providers")
	for i, item := range providers {
		p := jsonObject(item)
		name, _ := p["provider"].(string)
		n, _ := jsonInt(p["row_count"])
		c.need(exactKeys(p, []string{"provider", "row_count"}) && name != "" && len(name) <= 256 && n >= 1 && (i == 0 || last < name), "provider %v", p)
		sum, last = sum+n, name
	}
	c.need(sum == rows, "provider sum")
	periods, sum, last := jsonList(d["periods"]), 0, ""
	c.need(len(periods) <= 120 && len(periods) <= deliveries, "periods")
	for i, item := range periods {
		p := jsonObject(item)
		start, _ := p["window_start"].(string)
		end, _ := p["window_end"].(string)
		n, _ := jsonInt(p["row_count"])
		c.need(exactKeys(p, []string{"window_start", "window_end", "row_count"}) && receiptISO(start) && receiptISO(end) && receiptChronology(start) < receiptChronology(end) && n >= 1, "period %v", p)
		key := receiptChronology(start) + "|" + receiptChronology(end)
		c.need(i == 0 || last < key, "period order")
		sum, last = sum+n, key
	}
	c.need(sum == rows, "period sum")
	if rows == 0 {
		c.need(deliveries == 0 && len(versions) == 0 && len(providers) == 0 && len(periods) == 0, "empty")
	} else {
		c.need(deliveries > 0 && len(versions) > 0, "deliveries and versions")
	}
	return c.problems
}
