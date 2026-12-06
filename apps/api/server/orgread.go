package server

import (
	"net/http"
	"strconv"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
)

const (
	orgPageMax     = 100
	orgPageDefault = 50
)

func orgPaging(r *http.Request) (string, int, bool) {
	q := r.URL.Query()
	for name := range q {
		if name != "after" && name != "limit" {
			return "", 0, false
		}
	}
	limit := orgPageDefault
	if raw := q.Get("limit"); q.Has("limit") {
		n, err := strconv.Atoi(raw)
		if err != nil || strconv.Itoa(n) != raw || n < 1 || n > orgPageMax {
			return "", 0, false
		}
		limit = n
	}
	after := q.Get("after")
	if q.Has("after") && !validWorkspace(after) {
		return "", 0, false
	}
	return after, limit, true
}

func orgPageOf[T any](rows []T, id func(T) string, after string, limit int) ([]T, string) {
	out := []T{}
	for _, row := range rows {
		if after != "" && id(row) <= after {
			continue
		}
		if len(out) == limit {
			return out, id(out[len(out)-1])
		}
		out = append(out, row)
	}
	return out, ""
}

func (s *Server) listOrgRows(w http.ResponseWriter, r *http.Request, profiles bool) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	_, answer, ok := s.admitted(w, r)
	if !ok {
		return
	}
	after, limit, valid := orgPaging(r)
	if !valid {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	ws := answer.Workspace()
	var page map[string]any
	if profiles {
		found, err := s.orgs.BillingProfiles(ws)
		if err != nil {
			failCode(w, commands.DependencyUnavailable, request)
			return
		}
		rows := []profileRow{}
		for _, p := range found {
			rows = append(rows, profileRow{ID: p.ID, Name: s.orgLabel(ws, p.ID), Issuer: p.IssuerID, Buyer: p.BuyerID, Payer: p.PayerID,
				Recipient: p.RecipientID, Path: string(p.Path), Currency: p.Currency, State: string(p.State)})
		}
		listed, next := orgPageOf(rows, func(row profileRow) string { return row.ID }, after, limit)
		page = map[string]any{"profiles": listed, "next": next}
	} else {
		found, err := s.orgs.Parties(ws)
		if err != nil {
			failCode(w, commands.DependencyUnavailable, request)
			return
		}
		rows := []partyRow{}
		for _, p := range found {
			rows = append(rows, partyRow{ID: p.ID, Name: s.orgLabel(ws, p.ID), Kind: string(p.Kind), Parent: p.ParentID, State: string(p.State)})
		}
		listed, next := orgPageOf(rows, func(row partyRow) string { return row.ID }, after, limit)
		page = map[string]any{"parties": listed, "next": next}
	}
	writeJSON(w, http.StatusOK, request, page)
}

func (s *Server) listParties(w http.ResponseWriter, r *http.Request) { s.listOrgRows(w, r, false) }

func (s *Server) listProfiles(w http.ResponseWriter, r *http.Request) { s.listOrgRows(w, r, true) }

func orgReadPaths() map[string]any {
	str := map[string]any{"type": "string"}
	object := func(names ...string) map[string]any {
		properties := map[string]any{}
		for _, name := range names {
			properties[name] = str
		}
		return map[string]any{"type": "object", "properties": properties, "required": names}
	}
	read := func(operation, rows string, row map[string]any) map[string]any {
		page := map[string]any{"type": "object", "properties": map[string]any{rows: map[string]any{"type": "array", "maxItems": orgPageMax, "items": row}, "next": str}}
		return map[string]any{"get": map[string]any{"operationId": operation, "x-additive": true, "x-admission": []string{"administer_installation"},
			"x-tenant": "the workspace comes from the session; only the session workspace's rows are listed", "x-order": "id; after is the last id of the previous page",
			"parameters": []any{map[string]any{"name": "after", "in": "query", "schema": str},
				map[string]any{"name": "limit", "in": "query", "schema": map[string]any{"type": "integer", "minimum": 1, "maximum": orgPageMax, "default": orgPageDefault}}},
			"responses": map[string]any{"200": map[string]any{"description": "a page of " + rows, "content": map[string]any{"application/json": map[string]any{"schema": page}}},
				"401": readError(commands.Unauthenticated), "403": readCodes(readError(commands.PermissionDenied), string(commands.PermissionDenied), CodeCSRF),
				"422": readError(commands.InvalidRequest), "503": readCodes(readError(commands.DependencyUnavailable), string(commands.DependencyUnavailable), string(commands.AuthorityUnavailable))}}}
	}
	return map[string]any{
		"/organizations/parties":          read("organization_parties.list", "parties", object("id", "name", "kind", "parent", "state")),
		"/organizations/billing-profiles": read("organization_billing_profiles.list", "profiles", object("id", "name", "issuer", "buyer", "payer", "recipient", "path", "currency", "state")),
	}
}
