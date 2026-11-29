package server

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
)

const (
	contractListOrder   = "id"
	contractPageMax     = 100
	contractPageDefault = 50
)

var (
	contractStates      = []string{"not_started", "active", "suspended", "ended"}
	contractSettlements = []string{"none", "pending_final", "settled"}
	contractPaths       = []string{"external_invoice", "internal_chargeback"}
	contractListParams  = []string{"on", "state", "settlement", "path", "buyer", "after", "limit"}
)

type contractCount struct {
	Value     int    `json:"value"`
	Certainty string `json:"certainty"`
}

type contractFilters struct {
	State      string `json:"state"`
	Settlement string `json:"settlement"`
	Path       string `json:"path"`
	Buyer      string `json:"buyer"`
}

func (f contractFilters) matches(row contractRow) bool {
	return (f.State == "" || row.State == f.State) && (f.Settlement == "" || row.Settlement == f.Settlement) && (f.Path == "" || row.Path == f.Path) &&
		(f.Buyer == "" || row.Buyer == f.Buyer)
}

type contractQuery struct {
	on      string
	given   bool
	filters contractFilters
	after   string
	mark    string
	limit   int
}

func parseContractQuery(r *http.Request) (contractQuery, bool) {
	q := contractQuery{limit: contractPageDefault}
	values := r.URL.Query()
	for name, given := range values {
		if !slices.Contains(contractListParams, name) || len(given) != 1 || given[0] == "" {
			return q, false
		}
	}
	pick := func(name string, allowed []string) (string, bool) {
		v := values.Get(name)
		return v, v == "" || slices.Contains(allowed, v)
	}
	var ok [3]bool
	q.filters.State, ok[0] = pick("state", contractStates)
	q.filters.Settlement, ok[1] = pick("settlement", contractSettlements)
	q.filters.Path, ok[2] = pick("path", contractPaths)
	if !ok[0] || !ok[1] || !ok[2] {
		return q, false
	}
	if q.filters.Buyer = values.Get("buyer"); q.filters.Buyer != "" && !validWorkspace(q.filters.Buyer) {
		return q, false
	}
	if raw := values.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > contractPageMax || strconv.Itoa(n) != raw {
			return q, false
		}
		q.limit = n
	}
	if raw := values.Get("after"); raw != "" {
		mark, id, found := strings.Cut(raw, ".")
		if !found || len(mark) != 16 || !validWorkspace(id) {
			return q, false
		}
		q.mark, q.after = mark, id
	}
	q.on, q.given = values.Get("on"), values.Has("on")
	return q, true
}

func contractFingerprint(on string, f contractFilters, revision string) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{"contracts-1", on, f.State, f.Settlement, f.Path, f.Buyer, revision}, "\n")))
	return hex.EncodeToString(sum[:])[:16]
}

func (s *Server) listContracts(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	q, valid := parseContractQuery(r)
	if !valid {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	s.domain.RLock()
	defer s.domain.RUnlock()
	_, answer, ok := s.admitted(w, r)
	if !ok {
		return
	}
	today := contractToday(s.clock())
	on := today
	if q.given {
		day, valid := parseContractDay(q.on)
		if !valid {
			failCode(w, commands.InvalidRequest, request)
			return
		}
		on = day
	}
	revision := s.Revision()
	mark := contractFingerprint(on.String(), q.filters, revision)
	if q.after != "" && q.mark != mark {
		failRead(w, commands.RevisionConflict, request, "after")
		return
	}
	budget := s.cfg.Org.ContractScan
	page := contractsPage{Revision: revision, On: on.String(), Today: today.String(), Impact: contractImpact, Contracts: []contractRow{}, ScanBudget: budget,
		Order: contractListOrder, Filters: q.filters}
	mine := s.workspaceContracts(answer.Workspace())
	start := sort.Search(len(mine), func(i int) bool { return mine[i].id > q.after })
	first := q.after == ""
	matched, examined, lastExamined := 0, 0, ""
	buyers := map[string]bool{}
	i := start
	for ; i < len(mine); i++ {
		if examined == budget || !first && len(page.Contracts) == q.limit {
			break
		}
		row, _, err := s.contractRow(mine[i], on)
		if err != nil {
			failCode(w, commands.DependencyUnavailable, request)
			return
		}
		examined++
		lastExamined = row.ID
		if row.Buyer != "" {
			buyers[row.Buyer] = true
		}
		if !q.filters.matches(row) {
			continue
		}
		matched++
		if len(page.Contracts) < q.limit {
			page.Contracts = append(page.Contracts, row)
		}
	}
	remaining := i < len(mine)
	page.ScanStopped = remaining && examined == budget
	switch {
	case len(page.Contracts) == q.limit && (remaining || matched > q.limit):
		page.Next = mark + "." + page.Contracts[len(page.Contracts)-1].ID
	case page.ScanStopped:
		page.Next = mark + "." + lastExamined
	}
	if first {
		certainty := "exact"
		if page.ScanStopped {
			certainty = "lower_bound"
		}
		page.Count = &contractCount{Value: matched, Certainty: certainty}
		list := make([]string, 0, len(buyers))
		for id := range buyers {
			list = append(list, id)
		}
		sort.Strings(list)
		page.Buyers = &list
	}
	writeJSON(w, http.StatusOK, request, page)
}

func contractsReadPath() map[string]any {
	str, count := map[string]any{"type": "string"}, map[string]any{"type": "integer", "minimum": 0}
	param := func(name string, schema map[string]any) map[string]any {
		return map[string]any{"name": name, "in": "query", "schema": schema}
	}
	enum := func(values []string) map[string]any { return map[string]any{"type": "string", "enum": values} }
	nullable := func(schema map[string]any) map[string]any {
		return map[string]any{"oneOf": []any{schema, map[string]any{"type": "null"}}}
	}
	row := map[string]any{"type": "object", "properties": map[string]any{"id": str, "state": str, "settlement": str, "path": str, "buyer": str}}
	page := map[string]any{"type": "object", "properties": map[string]any{
		"contracts": map[string]any{"type": "array", "maxItems": contractPageMax, "items": row}, "next": str, "order": enum([]string{contractListOrder}),
		"count":        nullable(map[string]any{"type": "object", "properties": map[string]any{"value": count, "certainty": enum([]string{"exact", "lower_bound"})}}),
		"buyers":       nullable(map[string]any{"type": "array", "items": str}),
		"scan_stopped": map[string]any{"type": "boolean"}, "scan_budget": count, "filters": map[string]any{"type": "object"}}}
	return map[string]any{"get": map[string]any{"operationId": "contracts.list",
		"parameters": []any{param("on", str), param("state", enum(contractStates)), param("settlement", enum(contractSettlements)), param("path", enum(contractPaths)),
			param("buyer", str), param("after", str), param("limit", map[string]any{"type": "integer", "minimum": 1, "maximum": contractPageMax, "default": contractPageDefault})},
		"responses": serviceReadResponses(page, true),
		"x-order":   "contract ID; after is <fingerprint>.<last ID>",
		"x-cursor":  "the fingerprint binds the resolved on day, the four filters and the server revision; a different one answers 409 revision_conflict on after",
		"x-count":   "count and buyers are given on the first page only (null when after is given); count is exact unless the scan stopped, then lower_bound; buyers ignore the filters",
		"x-scan":    "contract_list_scan bounds the contracts examined per read; scan_stopped with next resumes after the last examined contract"}}
}
