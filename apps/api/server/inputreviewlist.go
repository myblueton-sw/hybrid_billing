package server

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/inputauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/inputreview"
)

const inputReviewListMax = 100

var inputReviewStates = []string{inputreview.Awaiting, inputreview.Blocked, inputreview.Eligible, inputreview.Rejected}

type inputReviewRow struct {
	Review           string `json:"review"`
	Mode             string `json:"mode"`
	State            string `json:"recorded_state"`
	Digest           string `json:"digest"`
	Provider         string `json:"provider"`
	Account          string `json:"account"`
	Period           string `json:"period"`
	Run              string `json:"run"`
	Document         string `json:"document"`
	DocumentRevision int    `json:"document_revision"`
	PreparedBy       string `json:"prepared_by"`
	ComparedAt       string `json:"compared_at"`
	DecidedBy        string `json:"decided_by,omitempty"`
	DecidedAt        string `json:"decided_at,omitempty"`
	ScopeRevision    string `json:"recorded_scope_revision,omitempty"`
}

type inputReviewList struct {
	Schema    int              `json:"schema"`
	ReadOnly  bool             `json:"read_only"`
	State     string           `json:"state"`
	Limit     int              `json:"limit"`
	Total     int              `json:"total"`
	Count     int              `json:"count"`
	Truncated bool             `json:"truncated"`
	Records   []inputReviewRow `json:"records"`
}

func inputReviewListQuery(raw string) (string, int, bool) {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return "", 0, false
	}
	state, limit := "", inputReviewListMax
	for name, given := range values {
		if len(given) != 1 {
			return "", 0, false
		}
		switch name {
		case "state":
			if !slices.Contains(inputReviewStates, given[0]) {
				return "", 0, false
			}
			state = given[0]
		case "limit":
			n, err := strconv.Atoi(given[0])
			if err != nil || strconv.Itoa(n) != given[0] || n < 1 || n > inputReviewListMax {
				return "", 0, false
			}
			limit = n
		default:
			return "", 0, false
		}
	}
	return state, limit, true
}

func (r *candidateInputReviews) listLocked(workspace, state string) ([]inputReviewRow, error) {
	type entry struct {
		row      inputReviewRow
		compared time.Time
	}
	var found []entry
	for key, held := range r.bindings {
		if key[0] != workspace {
			continue
		}
		record, err := r.registry.Record(workspace, key[1])
		if errors.Is(err, inputreview.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if record.ID != key[1] || record.Evidence.Scope.Workspace != workspace || state != "" && record.State != state {
			continue
		}
		e, fields := record.Evidence, inputReviewFields(record)
		row := inputReviewRow{Review: record.ID, Mode: fields["mode"], State: record.State, Digest: e.Digest, Provider: e.Scope.Provider, Account: e.Scope.Account, Period: e.Scope.Period,
			Run: held.SourceRun, Document: held.Document.ID, DocumentRevision: held.Document.Revision, PreparedBy: held.Preparer, ComparedAt: fields["compared_at"],
			DecidedBy: fields["decided_by"], DecidedAt: fields["decided_at"], ScopeRevision: fields["recorded_scope_revision"]}
		found = append(found, entry{row, record.Compared})
	}
	sort.Slice(found, func(i, j int) bool {
		if !found[i].compared.Equal(found[j].compared) {
			return found[i].compared.After(found[j].compared)
		}
		return found[i].row.Review < found[j].row.Review
	})
	out := make([]inputReviewRow, 0, len(found))
	for _, e := range found {
		out = append(out, e.row)
	}
	return out, nil
}

func (s *Server) readInputReviews(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	found, ok := s.lookup(r)
	if !ok {
		failCode(w, commands.Unauthenticated, request)
		return
	}
	if !sameToken(r.Header.Get(csrfHeader), found.csrf) {
		fail(w, http.StatusForbidden, CodeCSRF, request)
		return
	}
	answer, code := s.access(found)
	if code != "" {
		failCode(w, code, request)
		return
	}
	decision := s.gate.Decide(answer, ConsoleClient, gate.Request{Action: gate.ViewCost, Kind: inputauthority.ResourceKind, Fields: []string{inputauthority.EvidenceField}, Resource: gate.Resource{WorkspaceID: answer.Workspace()}})
	if !decision.Allowed {
		code := commands.PermissionDenied
		if decision.Code == gate.AuthorityUnavailable {
			code = commands.AuthorityUnavailable
		}
		failCode(w, code, request)
		return
	}
	state, limit, valid := inputReviewListQuery(r.URL.RawQuery)
	if !valid {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	if s.inputReviews == nil {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	rows, err := s.inputReviews.listLocked(answer.Workspace(), state)
	if err != nil {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	out := inputReviewList{Schema: 1, ReadOnly: true, State: state, Limit: limit, Total: len(rows), Records: rows}
	if len(rows) > limit {
		out.Records, out.Truncated = rows[:limit], true
	}
	out.Count = len(out.Records)
	writeJSON(w, http.StatusOK, request, out)
}

func inputReviewListPath() map[string]any {
	str, count := map[string]any{"type": "string"}, map[string]any{"type": "integer", "minimum": 0}
	states := map[string]any{"type": "string", "enum": inputReviewStates}
	row := map[string]any{"type": "object", "required": []string{"review", "mode", "recorded_state", "digest", "provider", "account", "period", "run", "document", "document_revision", "prepared_by", "compared_at"},
		"properties": map[string]any{"review": str, "mode": map[string]any{"type": "string", "enum": []string{"synthetic", enteredDocument}}, "recorded_state": states, "digest": str, "provider": str, "account": str, "period": str,
			"run": str, "document": str, "document_revision": count, "prepared_by": str, "compared_at": str, "decided_by": str, "decided_at": str, "recorded_scope_revision": str}}
	body := map[string]any{"type": "object", "required": []string{"schema", "read_only", "state", "limit", "total", "count", "truncated", "records"}, "properties": map[string]any{"schema": map[string]any{"type": "integer", "enum": []int{1}}, "read_only": map[string]any{"type": "boolean", "enum": []bool{true}},
		"state": str, "limit": count, "total": count, "count": count, "truncated": map[string]any{"type": "boolean"}, "records": map[string]any{"type": "array", "maxItems": inputReviewListMax, "items": row}}}
	parameters := []any{map[string]any{"name": "state", "in": "query", "required": false, "schema": states},
		map[string]any{"name": "limit", "in": "query", "required": false, "schema": map[string]any{"type": "integer", "minimum": 1, "maximum": inputReviewListMax, "default": inputReviewListMax}}}
	return map[string]any{"get": map[string]any{"operationId": "input.reviews.list", "x-action": string(gate.ViewCost), "x-kind": inputauthority.ResourceKind, "x-field": inputauthority.EvidenceField, "parameters": parameters,
		"x-session": true, "x-csrf": true, "x-scope": "whole authenticated workspace", "x-query": "only state and limit, each at most once; any other parameter refused",
		"x-order": "compared_at descending, then review ascending", "x-list-bound": inputReviewListMax,
		"x-list-bound-rule": "at most the newest 100 matching reviews per filter; no cursor; an older review stays readable by ID through input.inspect",
		"responses": map[string]any{
			"200": map[string]any{"description": "The workspace's input reviews as recorded, newest first, optionally filtered by recorded_state and cut at limit. total counts the matching reviews before the cut; truncated is true when total exceeds limit. Capture accepts only recorded_state eligible (a confirmed review). Rows state recorded facts: prepared_by is empty when the preparer was not recorded; decided_by, decided_at and recorded_scope_revision appear only for decided reviews. The list does not assert current eligibility; input.inspect checks it.",
				"content": map[string]any{"application/json": map[string]any{"schema": body}}},
			"401": readCodes(readError(commands.Unauthenticated), string(commands.Unauthenticated)),
			"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)),
			"422": readCodes(readError(commands.InvalidRequest), string(commands.InvalidRequest)),
			"503": readCodes(readError(commands.DependencyUnavailable), string(commands.DependencyUnavailable), string(commands.AuthorityUnavailable)),
		}}}
}
