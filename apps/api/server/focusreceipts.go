package server

import (
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/intake"
)

const (
	focusReceiptsPath    = "/api/focus-receipts"
	focusStatusPath      = "/api/focus-collection-status"
	receiptsProfile      = "retained-focus-receipts-v1"
	statusProfile        = "retained-focus-collection-status-v1"
	receiptsSource       = "hb-api"
	receiptsAudience     = "tenant"
	receiptsQueryFields  = 5
	receiptRowsCap       = 10000
	receiptBytesCap      = 16 << 20
	receiptStageSealed   = "sealed"
	receiptStageReceived = "registered"
	receiptsUnconnected  = "unconnected"
	focusWindowLayout    = "2006-01-02T15:04:05Z"
)

var (
	receiptKeys       = map[string]bool{"view": true, "q": true, "after": true, "snapshot": true, "permission_revision": true}
	receiptViews      = map[string]bool{"imports": true, "quarantine": true, "completeness": true, "extraction": true}
	receiptQuery      = regexp.MustCompile(`^[a-z0-9:_-]{0,128}$`)
	receiptAfter      = regexp.MustCompile(`^(0|[1-9][0-9]{0,4})$`)
	focusProvenance   = []string{"official-public", "official-public-subset", "synthetic-contract-fixture", focusUnclassified}
	receiptRecordKeys = []string{"id", "kind", "connection", "stage", "window_start", "window_end", "source_revision", "focus_version", "format", "declared_rows",
		"file_bytes", "file_digest", "mapping_digest", "received_at", "complete_through", "finalized", "reason", "root_receipt", "replaced_by", "attempts", "known_zero",
		"published"}
)

func focusMonthWindow(period string) (string, string, bool) {
	if !focusMonth.MatchString(period) {
		return "", "", false
	}
	start, err := time.Parse("2006-01", period)
	if err != nil {
		return "", "", false
	}
	return start.Format(focusWindowLayout), start.AddDate(0, 1, 0).Format(focusWindowLayout), true
}

func (scope readerScope) receiptScope() map[string]any {
	auth := pyDigest(map[string]any{"profile": receiptsProfile, "source": receiptsSource, "actor": scope.user, "audience": receiptsAudience, "members": []any{scope.workspace}})
	revision := pyDigest(map[string]any{"auth_scope": auth, "role": scope.role, "epoch": strconv.FormatUint(scope.epoch, 10),
		"membership_version": strconv.FormatUint(scope.membership, 10), "grant": []any{ReaderKind, ReaderField, "view"}})
	return map[string]any{"audience": receiptsAudience, "member_count": 1, "auth_scope": auth, "permission_revision": revision}
}

func (s *Server) readFocusReceipts(scope readerScope, target *url.URL) (map[string]any, error) {
	values, err := focusQueryValues(target.RawQuery, receiptKeys, receiptsQueryFields)
	if err != nil {
		return nil, err
	}
	invalid := focusRefusal{status: http.StatusBadRequest, code: focusRequestBad}
	view, query, afterText := values["view"], values["q"], values["after"]
	if _, given := values["view"]; !given {
		view = "imports"
	}
	if afterText == "" {
		afterText = "0"
	}
	if !receiptViews[view] || !receiptQuery.MatchString(query) || !receiptAfter.MatchString(afterText) {
		return nil, invalid
	}
	after, _ := strconv.Atoi(afterText)
	if after > receiptRowsCap {
		return nil, invalid
	}
	snapshot, pinned := values["snapshot"]
	revision, revised := values["permission_revision"]
	if pinned && !focusHex.MatchString(snapshot) || revised && !focusHex.MatchString(revision) {
		return nil, invalid
	}
	if pinned != revised || after > 0 && !pinned {
		return nil, focusRefusal{status: http.StatusConflict, code: focusSnapshotNeed}
	}
	if s.chargeProducer == nil {
		return nil, errFocusSource
	}
	deliveries, err := s.focusDeliveries(scope.workspace)
	if err != nil {
		return nil, err
	}
	return focusReceiptsBody(scope, view, query, after, values, deliveries, s.clock())
}

func focusReceiptsBody(scope readerScope, view, query string, after int, values map[string]string, deliveries []map[string]any, now time.Time) (map[string]any, error) {
	body := scope.receiptScope()
	capabilities := map[string]any{"receipts": "fully-authorized-metadata-only", "completeness": "unavailable", "extraction": receiptsUnconnected}
	supported := view == "imports" || view == "quarantine"
	records := []map[string]any{}
	if view == "imports" {
		for _, record := range deliveries {
			id, _ := record["id"].(string)
			if len(query) <= len(id) && id[:len(query)] == query {
				records = append(records, record)
			}
		}
	}
	if len(records) > receiptRowsCap {
		return nil, focusRefusal{status: http.StatusBadRequest, code: focusUnselectable}
	}
	var total any
	listed := []any{}
	for _, record := range records {
		listed = append(listed, record)
	}
	if supported {
		total = len(records)
	}
	snapshot := pyDigest(map[string]any{"profile": receiptsProfile, "permission_revision": body["permission_revision"], "view": view, "q": query,
		"capabilities": capabilities, "total": total, "records": listed})
	if pinned, ok := values["snapshot"]; ok && (pinned != snapshot || values["permission_revision"] != body["permission_revision"]) {
		return nil, focusRefusal{status: http.StatusConflict, code: focusSnapshotMoved}
	}
	if after > len(records) || !supported && after > 0 {
		return nil, focusRefusal{status: http.StatusBadRequest, code: focusPageBad}
	}
	page := listed[after:min(len(listed), after+focusPage)]
	var next any
	if len(page) == focusPage && after+focusPage < len(records) {
		next = after + focusPage
	}
	for k, v := range map[string]any{"schema": 1, "profile": receiptsProfile, "read_only": true, "financial_authority": false, "commands": receiptsUnconnected,
		"view": view, "selection": map[string]any{"q": query, "after": after}, "snapshot": snapshot, "observed_at": now.UTC().Format(time.RFC3339Nano),
		"total": total, "next_after": next, "capabilities": capabilities, "records": page} {
		body[k] = v
	}
	return body, nil
}

func (s *Server) focusDeliveries(workspace string) ([]map[string]any, error) {
	p := s.chargeProducer
	legacy := focus12Mapping()
	out := []map[string]any{}
	for _, view := range s.workspaceArtifacts(workspace, nil) {
		spec := view.Spec
		mapping, source := legacy, p.focus
		if spec.Profile == usageProfile15 {
			mapping, source = usage15Mapping(), p.usage15
		}
		if spec.Profile != source.profile.ID() || spec.Role != intake.Original {
			continue
		}
		stage := map[intake.State]string{intake.Sealed: receiptStageSealed, intake.Staging: receiptStageReceived}[view.State]
		if stage == "" {
			continue
		}
		start, end, ok := focusMonthWindow(spec.Subject.Period)
		if !ok || !focusHex.MatchString(spec.Bytes) || spec.Revision < 1 || spec.Revision > 1<<63-1 || spec.Rows < 0 || spec.Rows > receiptRowsCap ||
			spec.Size < 0 || spec.Size > receiptBytesCap || view.Registered.IsZero() || source.target.Subset == nil {
			return nil, errFocusSource
		}
		record := map[string]any{}
		for _, k := range receiptRecordKeys {
			record[k] = nil
		}
		for k, v := range map[string]any{"id": pyDigest(map[string]any{"profile": receiptsProfile, "source": receiptsSource, "workspace": workspace, "artifact": spec.ID}),
			"kind": "delivery", "stage": stage, "window_start": start, "window_end": end, "source_revision": strconv.FormatUint(spec.Revision, 10),
			"focus_version": source.target.Subset.Version, "declared_rows": strconv.Itoa(spec.Rows), "file_bytes": strconv.FormatInt(spec.Size, 10),
			"file_digest": spec.Bytes, "mapping_digest": mapping, "received_at": view.Registered.UTC().Format(time.RFC3339Nano)} {
			record[k] = v
		}
		if connection := s.receiptConnection(workspace, spec); connection != "" {
			record["connection"] = connection
		}
		out = append(out, record)
	}
	sort.SliceStable(out, func(i, j int) bool {
		x, y := out[i], out[j]
		if x["window_start"] != y["window_start"] {
			return x["window_start"].(string) > y["window_start"].(string)
		}
		rx, _ := strconv.ParseUint(x["source_revision"].(string), 10, 64)
		ry, _ := strconv.ParseUint(y["source_revision"].(string), 10, 64)
		if rx != ry {
			return rx > ry
		}
		return x["id"].(string) > y["id"].(string)
	})
	return out, nil
}

func (s *Server) receiptConnection(workspace string, spec intake.Spec) string {
	if spec.Uploader.Kind != intake.Connection || spec.StatedRows <= 0 || !slices.Contains(spec.Evaluation, intake.EvaluationComputedTotals) ||
		s.focusConns == nil || !s.focusConns.store.Has(workspace, spec.Uploader.ID) {
		return ""
	}
	return spec.Uploader.ID
}

func focus12Mapping() string {
	return pyDigest(map[string]any{"source": focusEvidenceSource, "contract": focusContractDigest(), "target": focusTarget})
}

func (s *Server) readFocusStatus(scope readerScope, target *url.URL) (map[string]any, error) {
	if target.RawQuery != "" {
		return nil, focusRefusal{status: http.StatusBadRequest, code: focusRequestBad}
	}
	source, err := s.focusEvidenceSource(scope.workspace)
	if err != nil {
		return nil, err
	}
	return focusStatusBody(scope, source, s.clock())
}

func focusStatusBody(scope readerScope, source focusCollected, now time.Time) (map[string]any, error) {
	providers, periods, runs := map[string]int{}, map[[2]string]int{}, map[string]bool{}
	byRun := map[string]focusRun{}
	for _, run := range source.runs {
		byRun[run.id] = run
	}
	for _, fact := range source.facts {
		run, ok := byRun[fact.run]
		start, end, monthly := focusMonthWindow(run.period)
		if !ok || !monthly {
			return nil, errFocusSource
		}
		providers[fact.provider]++
		periods[[2]string{start, end}]++
		runs[fact.run] = true
	}
	if len(providers) > focusProviderCap || len(periods) > focusPeriodCap {
		return nil, errFocusBound
	}
	versions := []any{}
	for _, version := range source.versions {
		versions = append(versions, version)
	}
	provenance := map[string]any{}
	for _, key := range focusProvenance {
		provenance[key] = 0
	}
	provenance[focusUnclassified] = len(source.facts)
	providerList := []any{}
	for _, name := range sortedCountKeys(providers) {
		providerList = append(providerList, map[string]any{"provider": name, "row_count": providers[name]})
	}
	windows := make([][2]string, 0, len(periods))
	for window := range periods {
		windows = append(windows, window)
	}
	sort.Slice(windows, func(i, j int) bool {
		if windows[i][0] != windows[j][0] {
			return windows[i][0] < windows[j][0]
		}
		return windows[i][1] < windows[j][1]
	})
	periodList := []any{}
	for _, window := range windows {
		periodList = append(periodList, map[string]any{"window_start": window[0], "window_end": window[1], "row_count": periods[window]})
	}
	body := scope.receiptScope()
	for k, v := range map[string]any{"schema": 1, "profile": statusProfile, "read_only": true, "financial_authority": false, "row_count": len(source.facts),
		"delivery_count": len(runs), "versions": versions, "provenance": provenance, "providers": providerList, "periods": periodList,
		"upstream_completeness": "unverified", "source_classification": "exploratory-query-only", "original_availability": "not-checked"} {
		body[k] = v
	}
	body["snapshot"] = pyDigest(body)
	body["observed_at"] = now.UTC().Format(time.RFC3339Nano)
	return body, nil
}

func sortedCountKeys(counts map[string]int) []string {
	set := map[string]bool{}
	for k := range counts {
		set[k] = true
	}
	return sortedKeys(set)
}
