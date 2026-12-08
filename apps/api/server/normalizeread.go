package server

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/onboarding"
)

func verdictBody(v *normalize.Verdict) any {
	if v == nil {
		return nil
	}
	reasons := v.Reasons
	if reasons == nil {
		reasons = []string{}
	}
	body := map[string]any{"result": v.Result, "reasons": reasons}
	if v.Subset != "" {
		body["subset"], body["subset_digest"] = v.Subset, v.SubsetDigest
	}
	return body
}

func (s *Server) readNormalizationRun(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, ok := s.intakeReader(w, r, gate.NormalizeRights())
	if !ok {
		return
	}
	normal := s.chargeProducer.normal
	id := r.PathValue("id")
	view, err := normal.Run(workspace, id)
	if errors.Is(err, normalize.ErrEvicted) {
		stone, err := normal.Tombstone(workspace, id)
		if err != nil {
			failCode(w, commands.UnsupportedCommand, request)
			return
		}
		writeJSON(w, http.StatusOK, request, map[string]any{"run": id, "evicted": true, "tombstone": map[string]any{"print": stone.Print, "content": stone.Content,
			"state": string(stone.State), "format": stone.Format, "billing": stone.Billing, "checked": stone.Checked, "normal": stone.Normal, "errors": stone.Errors,
			"quarantined": stone.Quarantined, "counted": stone.Counted, "superseded": stone.Superseded, "evicted_at": intakeTime(stone.Evicted)}})
		return
	}
	if err != nil {
		failCode(w, commands.UnsupportedCommand, request)
		return
	}
	standing, _ := normal.Standing(workspace, id)
	writeJSON(w, http.StatusOK, request, map[string]any{"run": id, "evicted": false, "state": string(view.State), "standing": string(standing), "model": string(view.Model),
		"provider": view.Spec.Mapping.Provider, "source_version": view.Spec.Mapping.SourceVersion, "target": view.Spec.Mapping.Target, "revision": view.Spec.Revision,
		"scope": view.Spec.Input.Scope, "period": view.Spec.Input.Period, "manifest": view.Spec.Input.Manifest, "rows": view.Spec.Rows, "checked": view.Checked,
		"normal": view.Normal, "errors": view.Errors, "quarantined": view.Quarantined, "sums": view.Sums, "format": verdictBody(view.Format), "billing": verdictBody(view.Billing),
		"findings_total": view.FindingsTotal, "opened": intakeTime(view.Opened), "changed": intakeTime(view.Changed), "evaluation": evaluationBody(view.Spec.Input.Evaluation)})
}

func readPage(r *http.Request, most int) (int, int, bool) {
	after, limit := 0, most
	var err error
	if text := r.URL.Query().Get("after"); text != "" {
		if after, err = strconv.Atoi(text); err != nil || after < 0 {
			return 0, 0, false
		}
	}
	if text := r.URL.Query().Get("limit"); text != "" {
		if limit, err = strconv.Atoi(text); err != nil || limit < 1 || limit > most {
			return 0, 0, false
		}
	}
	return after, limit, true
}

func (s *Server) readNormalizationRows(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, ok := s.intakeReader(w, r, gate.NormalizeRights(), "after", "limit")
	if !ok {
		return
	}
	after, limit, ok := readPage(r, min(s.chargeProducer.page, intakeReadPage))
	if !ok {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	page, err := s.chargeProducer.normal.Rows(workspace, r.PathValue("id"), after, limit)
	if errors.Is(err, normalize.ErrRejected) {
		failCode(w, commands.InvalidStage, request)
		return
	}
	if err != nil {
		failCode(w, commands.UnsupportedCommand, request)
		return
	}
	rows := []any{}
	for _, row := range page.Rows {
		cells := map[string]any{}
		for name, cell := range row.Cells {
			cells[name] = map[string]any{"state": string(cell.State), "text": safeCell(cell.Text)}
		}
		lacking := row.Lacking
		if lacking == nil {
			lacking = []string{}
		}
		rows = append(rows, map[string]any{"chunk": row.Chunk, "position": row.Position, "key": row.Key.Key, "document": row.Key.Document, "cells": cells, "lacking": lacking})
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"format": verdictBody(&page.Format), "billing": verdictBody(&page.Billing), "rows": rows, "after": after, "limit": limit})
}

func (s *Server) readNormalizationEffective(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, ok := s.intakeReader(w, r, gate.NormalizeRights(), "provider", "scope", "period")
	if !ok {
		return
	}
	q := r.URL.Query()
	key := normalize.CountKey{Provider: q.Get("provider"), Scope: q.Get("scope"), Period: q.Get("period"), Target: s.chargeProducer.target.ID}
	view, err := s.chargeProducer.normal.Effective(workspace, key)
	if err != nil {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	pending, proposer, waiting, _ := s.chargeProducer.normal.Replacement(workspace, key)
	body := map[string]any{"run": view.Run, "manifest": view.Manifest, "standing": string(view.Standing), "usable": view.Usable, "superseded": view.Superseded,
		"counted_conflict": view.Standing == normalize.CountedConflict, "replacement": nil}
	if waiting {
		body["replacement"] = map[string]any{"run": pending, "proposer": proposer}
	}
	writeJSON(w, http.StatusOK, request, body)
}

func (s *Server) readNormalizationAdoption(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, ok := s.intakeReader(w, r, gate.NormalizeRights(), "provider", "source_version")
	if !ok {
		return
	}
	q := r.URL.Query()
	key := normalize.MappingKey{Provider: q.Get("provider"), SourceVersion: q.Get("source_version"), Target: s.chargeProducer.targetFor(q.Get("source_version")).ID}
	adopted, pending, err := s.chargeProducer.normal.Adoption(workspace, key)
	if err != nil {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	latest := uint64(0)
	if view, err := s.chargeProducer.normal.Latest(key); err == nil {
		latest = view.Number
	}
	adoption := func(view *normalize.AdoptionView) any {
		if view == nil {
			return nil
		}
		ignored := []string{}
		if revision, err := s.chargeProducer.normal.Revision(key, view.Revision); err == nil {
			ignored = evaluationBody(revision.Ignored)
		}
		return map[string]any{"revision": view.Revision, "state": string(view.State), "proposer": view.Proposer, "approver": view.Approver,
			"proposed": intakeTime(view.Proposed), "adopted": intakeTime(view.Adopted), "ignored_columns": ignored}
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"target": key.Target, "declared": latest, "adopted": adoption(adopted), "pending": adoption(pending)})
}

func (s *Server) readSourceRoles(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, ok := s.intakeReader(w, r, gate.NormalizeRights(), "connection", "provider")
	if !ok {
		return
	}
	if s.roles == nil || s.roles.failed.Load() {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	q := r.URL.Query()
	roles := []any{}
	view, err := s.roles.registry.Readiness(workspace, q.Get("connection"))
	if err != nil && !errors.Is(err, onboarding.ErrNotFound) {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	for _, role := range view.Roles {
		roles = append(roles, map[string]any{"role": string(role.Role), "holder": role.Holder, "active": role.Active, "granted": intakeTime(role.At), "expiry": intakeTime(role.Expiry)})
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"connection": q.Get("connection"), "roles": roles, "reading": s.roles.reading(workspace, q.Get("connection")),
		"guidance": guidanceFor(q.Get("provider"))})
}

func normalizeReadPaths() map[string]any {
	rights := []string{}
	for _, right := range gate.NormalizeRights() {
		rights = append(rights, string(right))
	}
	query := func(names ...string) []any {
		out := []any{}
		for _, name := range names {
			out = append(out, map[string]any{"name": name, "in": "query", "required": name != "after" && name != "limit", "schema": map[string]any{"type": "string"}})
		}
		return out
	}
	path := map[string]any{"name": "id", "in": "path", "required": true, "schema": map[string]any{"type": "string"}}
	read := func(operation, description string, parameters []any) map[string]any {
		return map[string]any{"get": map[string]any{"operationId": operation, "x-additive": true, "x-admission": rights, "parameters": parameters,
			"x-tenant": "the workspace comes from the session; another workspace's record answers 404",
			"responses": map[string]any{"200": map[string]any{"description": description}, "401": readError(commands.Unauthenticated),
				"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)), "404": readError(commands.UnsupportedCommand),
				"422": readError(commands.InvalidRequest),
				"503": readCodes(readError(commands.DependencyUnavailable), string(commands.AuthorityUnavailable), string(commands.DependencyUnavailable))}}}
	}
	paths := normalizeListPath(read, query)
	for path, entry := range map[string]any{
		"/normalization/runs/{id}": read("normalization_runs.read",
			"one run with its state, standing, counts, sums, verdicts and evaluation markers copied from its manifest; an evicted run answers its tombstone", []any{path}),
		"/normalization/runs/{id}/rows": read("normalization_rows.read", "a bounded page of the normal rows of a closed run with both verdicts",
			append([]any{path}, query("after", "limit")...)),
		"/normalization/effective": read("normalization_effective.read", "the counted run of a subject with usable, standing, counted_conflict and a pending replacement",
			query("provider", "scope", "period")),
		"/normalization/adoptions": read("normalization_adoptions.read", "the declared, adopted and pending mapping revisions of this workspace with their ignored columns",
			query("provider", "source_version")),
		"/normalization/source-roles": read("source_roles.read", "QA-07 role holders of one connection and separate storage cost, query cost and expected period guidance",
			query("connection", "provider")),
	} {
		paths[path] = entry
	}
	return paths
}
