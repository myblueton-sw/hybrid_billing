package server

import (
	"errors"
	"net/http"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/targetlists"
)

const targetListScan = 500

type targetListSummary struct {
	Revision        string             `json:"revision"`
	ServerTime      string             `json:"server_time"`
	ID              string             `json:"target_list"`
	Area            string             `json:"area"`
	Filter          []targetFilterTerm `json:"filter"`
	Digest          string             `json:"digest"`
	Basis           string             `json:"basis"`
	CurrentBasis    string             `json:"current_basis"`
	BasisChanged    bool               `json:"basis_changed"`
	FixedRevision   string             `json:"fixed_revision"`
	MatchedAtFix    int                `json:"matched_at_fix"`
	VisibleNow      int                `json:"visible_now"`
	ExcludedVisible int                `json:"excluded_visible"`
	State           string             `json:"state"`
	FixedAt         string             `json:"fixed_at"`
	ExpiresAt       string             `json:"expires_at"`
}

type targetFilterTerm struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type targetListPage struct {
	Revision string         `json:"revision"`
	ID       string         `json:"target_list"`
	Order    string         `json:"order"`
	Rows     []listedTarget `json:"rows"`
	Next     string         `json:"next"`
}

func (s *Server) targetListReader(w http.ResponseWriter, r *http.Request) (targetArea, identity.Verifier, string, string, bool) {
	request := r.Header.Get("X-Request-Id")
	found, answer, ok := s.admitted(w, r)
	if !ok {
		return targetArea{}, identity.Verifier{}, "", "", false
	}
	area, known := s.targetAreas()[r.URL.Query().Get("area")]
	if !known {
		failCode(w, commands.InvalidRequest, request)
		return targetArea{}, identity.Verifier{}, "", "", false
	}
	if !area.allowed(s, gate.Answer(answer), answer.Workspace()) {
		failCode(w, commands.UnsupportedCommand, request)
		return targetArea{}, identity.Verifier{}, "", "", false
	}
	return area, found.verifier, answer.Workspace(), answer.User(), true
}

func (s *Server) visibleTargets(area targetArea, actor identity.Verifier, workspace, owner, id, after string, want int, keep func(targetlists.Target, listedTarget)) (string, error) {
	for {
		page, err := s.targets.Page(area.name, workspace, owner, id, after, targetListScan)
		if err != nil || len(page) == 0 {
			return "", err
		}
		ids := make([]string, len(page))
		for i, t := range page {
			ids[i] = t.ID
		}
		seen, err := area.visible(s, actor, ids)
		if err != nil {
			return "", err
		}
		for _, t := range page {
			after = t.ID
			if row, ok := seen[t.ID]; ok {
				keep(t, row)
				if want--; want == 0 {
					return after, nil
				}
			}
		}
	}
}

func (s *Server) readTargetList(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	for name := range r.URL.Query() {
		if name != "area" {
			failCode(w, commands.InvalidRequest, request)
			return
		}
	}
	s.domain.RLock()
	defer s.domain.RUnlock()
	area, actor, workspace, owner, ok := s.targetListReader(w, r)
	if !ok {
		return
	}
	v, err := s.targets.View(area.name, workspace, owner, r.PathValue("id"))
	if err != nil {
		failCode(w, commands.UnsupportedCommand, request)
		return
	}
	out, err := s.summaryOf(area, actor, workspace, owner, v)
	if err != nil {
		failCode(w, readFailure(err), request)
		return
	}
	writeJSON(w, http.StatusOK, request, out)
}

func (s *Server) summaryOf(area targetArea, actor identity.Verifier, workspace, owner string, v targetlists.View) (targetListSummary, error) {
	out := targetListSummary{Revision: s.Revision(), ServerTime: stamp(s.clock()), ID: v.ID, Area: v.Area, Filter: []targetFilterTerm{}, Digest: v.Digest, Basis: v.Basis,
		CurrentBasis: area.basis(s), FixedRevision: v.Revision, MatchedAtFix: v.Matched, State: v.State, FixedAt: stamp(v.FixedAt), ExpiresAt: stamp(v.ExpiresAt)}
	out.BasisChanged = out.CurrentBasis != v.Basis
	for _, t := range v.Filter {
		out.Filter = append(out.Filter, targetFilterTerm{Key: t.Key, Value: t.Value})
	}
	_, err := s.visibleTargets(area, actor, workspace, owner, v.ID, "", -1, func(t targetlists.Target, _ listedTarget) {
		out.VisibleNow++
		if t.Reason != "" {
			out.ExcludedVisible++
		}
	})
	return out, err
}

type ownListsPage struct {
	Revision string              `json:"revision"`
	Area     string              `json:"area"`
	Lists    []targetListSummary `json:"lists"`
}

func (s *Server) listOwnTargetLists(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	for name, given := range r.URL.Query() {
		if name != "area" || len(given) != 1 {
			failCode(w, commands.InvalidRequest, request)
			return
		}
	}
	s.domain.RLock()
	defer s.domain.RUnlock()
	area, actor, workspace, owner, ok := s.targetListReader(w, r)
	if !ok {
		return
	}
	page := ownListsPage{Revision: s.Revision(), Area: area.name, Lists: []targetListSummary{}}
	for _, v := range s.targets.Open(area.name, workspace, owner) {
		out, err := s.summaryOf(area, actor, workspace, owner, v)
		if errors.Is(err, targetlists.ErrNotFound) {
			continue
		}
		if err != nil {
			failCode(w, readFailure(err), request)
			return
		}
		page.Lists = append(page.Lists, out)
	}
	writeJSON(w, http.StatusOK, request, page)
}

func (s *Server) readTargetListTargets(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	after, limit, ok := pageLimit(r)
	for name := range r.URL.Query() {
		ok = ok && (name == "area" || name == "after" || name == "limit")
	}
	if !ok {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	s.domain.RLock()
	defer s.domain.RUnlock()
	area, actor, workspace, owner, ok := s.targetListReader(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	page := targetListPage{Revision: s.Revision(), ID: id, Order: "id", Rows: []listedTarget{}}
	_, err := s.visibleTargets(area, actor, workspace, owner, id, after, limit+1, func(t targetlists.Target, row listedTarget) {
		row.Exclude, row.Reason = t.Reason != "", t.Reason
		page.Rows = append(page.Rows, row)
	})
	switch {
	case errors.Is(err, targetlists.ErrNotFound):
		failCode(w, commands.UnsupportedCommand, request)
		return
	case err != nil:
		failCode(w, readFailure(err), request)
		return
	}
	if len(page.Rows) > limit {
		page.Rows = page.Rows[:limit]
		page.Next = page.Rows[limit-1].ID
	}
	writeJSON(w, http.StatusOK, request, page)
}

func readFailure(err error) commands.Code {
	if errors.Is(err, targetlists.ErrNotFound) {
		return commands.UnsupportedCommand
	}
	return commands.DependencyUnavailable
}

func targetListReadPaths() map[string]any {
	str, count := map[string]any{"type": "string"}, map[string]any{"type": "integer", "minimum": 0}
	row := map[string]any{"type": "object", "properties": map[string]any{"id": str, "login": str, "state": str, "excluded": map[string]any{"type": "boolean"}, "excluded_reason": str}}
	params := []any{map[string]any{"name": "area", "in": "query", "required": true, "schema": map[string]any{"type": "string", "enum": []string{areaUsers}}}}
	return map[string]any{
		"/target-lists": map[string]any{"get": map[string]any{"operationId": "target_lists.own", "parameters": params,
			"responses": serviceReadResponses(map[string]any{"type": "object", "properties": map[string]any{"revision": str, "area": str,
				"lists": map[string]any{"type": "array", "items": map[string]any{"type": "object", "properties": map[string]any{"revision": str, "server_time": str,
					"target_list": str, "area": str, "filter": map[string]any{"type": "array", "items": map[string]any{"type": "object", "properties": map[string]any{"key": str, "value": str}}},
					"digest": str, "basis": str, "current_basis": str, "basis_changed": map[string]any{"type": "boolean"}, "fixed_revision": str, "matched_at_fix": count,
					"visible_now": count, "excluded_visible": count, "state": map[string]any{"type": "string", "enum": []string{"open"}}, "fixed_at": str, "expires_at": str}}}}}, false),
			"x-visibility": "the caller's own open lists for the area in its workspace, oldest first; counts cover only targets the caller can see now; another caller's lists are never listed; a list that closes during the read is left out"}},
		"/target-lists/{id}": map[string]any{"get": map[string]any{"operationId": "target_lists.read", "parameters": params,
			"responses": serviceReadResponses(map[string]any{"type": "object", "properties": map[string]any{"revision": str, "server_time": str, "target_list": str, "area": str,
				"filter": map[string]any{"type": "array", "items": map[string]any{"type": "object", "properties": map[string]any{"key": str, "value": str}}}, "digest": str, "basis": str,
				"current_basis": str, "basis_changed": map[string]any{"type": "boolean"}, "fixed_revision": str, "matched_at_fix": count, "visible_now": count, "excluded_visible": count,
				"state": map[string]any{"type": "string", "enum": []string{"open"}}, "fixed_at": str, "expires_at": str}}, false),
			"x-visibility": "owner, workspace and area only; any other caller, an expired, used or discarded list and an unknown ID all answer unsupported_command (404)",
			"x-counts":     "matched_at_fix is the count when the list was fixed; visible_now and excluded_visible count only targets the caller can see now"}},
		"/target-lists/{id}/targets": map[string]any{"get": map[string]any{"operationId": "target_lists.targets",
			"responses": serviceReadResponses(map[string]any{"type": "object", "properties": map[string]any{"revision": str, "target_list": str, "order": map[string]any{"type": "string", "enum": []string{"id"}},
				"rows": map[string]any{"type": "array", "maxItems": 100, "items": row}, "next": str}}, false),
			"parameters": append(params, map[string]any{"name": "after", "in": "query", "schema": map[string]any{"type": "string"}},
				map[string]any{"name": "limit", "in": "query", "schema": map[string]any{"type": "integer", "minimum": 1, "maximum": 100}}),
			"x-order":      "target ID; after is the last listed ID",
			"x-visibility": "targets the caller can no longer see are left out, with no ID or placeholder"}},
	}
}
