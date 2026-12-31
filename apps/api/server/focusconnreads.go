package server

import (
	"net/http"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/focusconn"
	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

func optionalTime(at time.Time) any {
	if at.IsZero() {
		return nil
	}
	return intakeTime(at)
}

func focusFilesBody(files []focusconn.File) []any {
	out := []any{}
	for _, f := range files {
		row := map[string]any{"name": f.Name, "sha256": f.SHA256, "bytes": f.Bytes, "rows": f.Rows, "artifact": nil}
		if f.Artifact != "" {
			row["artifact"] = f.Artifact
		}
		out = append(out, row)
	}
	return out
}

func focusCheckBody(c focusconn.Check) map[string]any {
	body := map[string]any{"at": intakeTime(c.At), "trigger": c.Trigger, "period": c.Period, "document": c.Document, "state": c.State, "outcome": c.Outcome,
		"reason": c.Reason, "revision": c.Revision, "execution_id": c.ExecutionID, "manifest_sha256": c.Manifest, "files": focusFilesBody(c.Files),
		"file_count": c.FileCount, "rows": c.Rows, "expected_rows": c.ExpectedRows, "late": c.Late}
	if c.AssembledSHA256 != "" {
		body["assembled_sha256"] = c.AssembledSHA256
	}
	return body
}

func (s *Server) focusConnBody(v focusconn.View) map[string]any {
	c := v.Connection
	var lastCheck any
	if !v.Observation.At.IsZero() {
		lastCheck = focusCheckBody(v.Observation)
	}
	var latest any
	if n := len(v.Revisions); n > 0 {
		r := v.Revisions[n-1]
		latest = map[string]any{"document": r.Document, "period": r.Period, "revision": r.Revision, "execution_id": r.ExecutionID, "sha256": r.SHA256,
			"file_count": r.FileCount, "rows": r.Rows, "artifact": r.Artifact, "at": intakeTime(r.At), "late": r.Late}
	}
	held := []any{}
	for _, h := range v.Held {
		var active any
		if h.Active > 0 {
			active = h.Active
		}
		held = append(held, map[string]any{"document": h.Document, "period": h.Period, "active_revision": active, "held_revision": h.Revision,
			"execution_id": h.ExecutionID, "outcome": h.Outcome, "reason": h.Reason, "at": intakeTime(h.At)})
	}
	var next any
	if !v.Stopped && s.cfg.Focus.configured() {
		next = intakeTime(v.NextCheck)
	}
	return map[string]any{"id": c.ID, "setup": c.Setup, "cloud": c.Cloud, "label": c.Label, "scope": c.Scope, "account_last4": listAccount(c.Account),
		"provider": c.Provider, "source_version": c.SourceVersion, "target": c.Target, "grain": c.Grain, "window": map[string]any{"start": c.WindowStart, "end": nil},
		"domain_count": len(c.Domains), "lateness_seconds": c.Lateness, "replacement_limit": c.Replacements, "state": c.State, "status": v.Status, "stopped": v.Stopped,
		"seq": v.Seq, "registered_at": intakeTime(c.RegisteredAt), "registered_by": c.RegisteredBy, "credential": focusread.CredentialRef(c.Workspace, c.ID),
		"last_checked_at": optionalTime(v.LastChecked), "next_check_at": next, "resumed_at": optionalTime(v.ResumedAt), "last_delivery_at": optionalTime(v.LastDelivery),
		"last_check": lastCheck, "latest_delivery": latest, "held_revisions": held, "reader_configured": s.cfg.Focus.configured()}
}

func (s *Server) focusConnReady(w http.ResponseWriter, r *http.Request, params ...string) (string, bool) {
	workspace, _, ok := s.setupReader(w, r, params...)
	if !ok {
		return "", false
	}
	if s.focusConns == nil || s.focusConns.failed.Load() {
		failCode(w, commands.DependencyUnavailable, r.Header.Get("X-Request-Id"))
		return "", false
	}
	return workspace, true
}

func (s *Server) readFocusConns(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, ok := s.focusConnReady(w, r, "after", "limit")
	if !ok {
		return
	}
	after, limit, ok := readPage(r, setupPageMost)
	if !ok {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	if r.URL.Query().Get("limit") == "" {
		limit = setupPageDefault
	}
	all := s.focusConns.store.List(workspace, s.clock())
	rows := []any{}
	for index := after; index < len(all) && index < after+limit; index++ {
		rows = append(rows, s.focusConnBody(all[index]))
	}
	page := map[string]any{"total": len(all), "after": after, "limit": limit}
	if after+limit < len(all) {
		page["next"] = after + limit
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"revision": s.Revision(), "page": page, "connections": rows})
}

func (s *Server) readFocusConn(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, ok := s.focusConnReady(w, r)
	if !ok {
		return
	}
	view, found := s.focusConns.store.Get(workspace, r.PathValue("id"), s.clock())
	if !found {
		failCode(w, commands.UnsupportedCommand, request)
		return
	}
	body := s.focusConnBody(view)
	checks := []any{}
	for _, c := range view.Checks {
		checks = append(checks, focusCheckBody(c))
	}
	deliveries := []any{}
	for _, d := range view.Revisions {
		deliveries = append(deliveries, map[string]any{"document": d.Document, "period": d.Period, "revision": d.Revision, "execution_id": d.ExecutionID,
			"sha256": d.SHA256, "file_count": d.FileCount, "rows": d.Rows, "artifact": d.Artifact, "at": intakeTime(d.At), "late": d.Late})
	}
	body["revision"], body["checks"], body["deliveries"] = s.Revision(), checks, deliveries
	writeJSON(w, http.StatusOK, request, body)
}

func focusConnReadPaths() map[string]any {
	rights := []string{}
	for _, right := range setupReadRights {
		rights = append(rights, string(right))
	}
	read := func(operation, description string, parameters []any) map[string]any {
		return map[string]any{"get": map[string]any{"operationId": operation, "x-additive": true, "x-admission": rights, "x-role": string(identity.Administrator),
			"parameters": parameters, "x-tenant": "the workspace comes from the session; another workspace's connection answers 404",
			"x-masking": "the account is returned only as account_last4; credential is an opaque reference cred-<16 hex>; no secret, role, bucket or external ID is returned",
			"responses": map[string]any{"200": map[string]any{"description": description}, "401": readError(commands.Unauthenticated),
				"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)), "404": readError(commands.UnsupportedCommand),
				"422": readError(commands.InvalidRequest),
				"503": readCodes(readError(commands.DependencyUnavailable), string(commands.AuthorityUnavailable), string(commands.DependencyUnavailable))}}}
	}
	page := []any{map[string]any{"name": "after", "in": "query", "schema": map[string]any{"type": "integer", "minimum": 0}},
		map[string]any{"name": "limit", "in": "query", "schema": map[string]any{"type": "integer", "minimum": 1, "maximum": setupPageMost, "default": setupPageDefault}}}
	path := []any{map[string]any{"name": "id", "in": "path", "required": true, "schema": map[string]any{"type": "string"}}}
	return map[string]any{
		"/onboarding/connections": read("onboarding_connections.list",
			"registered FOCUS export connections of this workspace ordered by ID: derived grain, open window, domain count, lateness and replacement limit, status, schedule, the last check and delivery, and held_revisions: a newer revision that was held or refused while the earlier active_revision stays counted", page),
		"/onboarding/connections/{id}": read("onboarding_connections.read",
			"one connection with its recent checks (at most 50) and every registered delivery revision; a revision supersedes the earlier ones of its document and is never added to them", path),
	}
}
