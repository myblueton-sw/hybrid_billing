package server

import (
	"errors"
	"net/http"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
)

func emptied(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

func (s *Server) reconcileReader(w http.ResponseWriter, r *http.Request, params ...string) (string, *reconcile.Registry, bool) {
	workspace, ok := s.intakeReader(w, r, gate.ReconcileRights(), params...)
	if !ok {
		return "", nil, false
	}
	if s.reconciliation == nil || s.reconciliation.Failed() {
		failCode(w, commands.DependencyUnavailable, r.Header.Get("X-Request-Id"))
		return "", nil, false
	}
	return workspace, s.reconciliation, true
}

func (s *Server) readReconciliationRuns(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, registry, ok := s.reconcileReader(w, r, "after", "limit")
	if !ok {
		return
	}
	after, limit, ok := readPage(r, intakeReadPage)
	if !ok {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	ids, err := registry.RunIDs(workspace)
	if err != nil {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	rows := []any{}
	end := min(after+limit, len(ids))
	for index := min(after, len(ids)); index < end; index++ {
		id := ids[index]
		if id.Evicted {
			stone, err := registry.Tombstone(workspace, id.ID)
			if err != nil {
				failCode(w, commands.DependencyUnavailable, request)
				return
			}
			rows = append(rows, map[string]any{"run": id.ID, "evicted": true, "basis": string(stone.Subject.Basis), "issuer": stone.Subject.Issuer,
				"account": stone.Subject.Account, "document": stone.Subject.Document, "revision": stone.Subject.Revision, "currency": stone.Subject.Currency,
				"state": string(stone.State), "verdict_as_recorded": stone.Verdict, "superseded": stone.Superseded, "opened": intakeTime(stone.Opened),
				"changed": intakeTime(stone.Changed)})
			continue
		}
		view, err := registry.Run(workspace, id.ID)
		if err != nil {
			failCode(w, commands.DependencyUnavailable, request)
			return
		}
		rows = append(rows, map[string]any{"run": id.ID, "evicted": false, "basis": string(view.Spec.Basis), "issuer": view.Spec.Issuer, "account": view.Spec.Account,
			"document": view.Spec.Document, "revision": view.Spec.Revision, "currency": view.Spec.Currency, "state": string(view.State),
			"verdict_as_recorded": view.Verdict, "superseded": view.Superseded, "opened": intakeTime(view.Opened), "changed": intakeTime(view.Changed)})
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"runs": rows, "total": len(ids), "after": after, "limit": limit})
}

func tombstoneBody(stone reconcile.Tombstone) map[string]any {
	return map[string]any{"print": stone.Print, "basis": string(stone.Subject.Basis), "issuer": stone.Subject.Issuer, "account": stone.Subject.Account,
		"document": stone.Subject.Document, "revision": stone.Subject.Revision, "currency": stone.Subject.Currency, "customer": stone.Subject.Customer,
		"period": stone.Subject.Period, "profile": stone.Version, "state": string(stone.State), "was_closed": stone.WasClosed, "verdict_as_recorded": stone.Verdict,
		"void_reason": string(stone.VoidReason), "corrected": stone.Corrected, "superseded": stone.Superseded, "total": stone.Total, "internal": stone.Internal,
		"explained": stone.Explained, "residual": stone.Residual, "parts": stone.Parts, "lines": stone.Lines, "unchecked_as_recorded": stone.Unchecked,
		"closes": stone.Closes, "reconciled_as_recorded": stone.Reconciled, "counted": stone.Counted, "rows": stone.Rows, "digest": stone.Digest,
		"artifact": stone.Artifact, "content": stone.Content, "sealed": stone.Sealed, "opened": intakeTime(stone.Opened), "changed": intakeTime(stone.Changed),
		"evicted_at": intakeTime(stone.Evicted)}
}

func (s *Server) readReconciliationRun(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, registry, ok := s.reconcileReader(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	view, err := registry.Run(workspace, id)
	if errors.Is(err, reconcile.ErrEvicted) {
		stone, err := registry.Tombstone(workspace, id)
		if err != nil {
			failCode(w, commands.UnsupportedCommand, request)
			return
		}
		writeJSON(w, http.StatusOK, request, map[string]any{"run": id, "evicted": true, "tombstone": tombstoneBody(stone)})
		return
	}
	if err != nil {
		failCode(w, commands.UnsupportedCommand, request)
		return
	}
	ready, err := registry.Readiness(workspace, id)
	if err != nil {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	standing, err := registry.LineStanding(workspace, id)
	if err != nil {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	profile, err := registry.RunProfile(workspace, id)
	if err != nil {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	body := map[string]any{"run": id, "evicted": false, "basis": string(view.Spec.Basis), "issuer": view.Spec.Issuer, "account": view.Spec.Account,
		"document": view.Spec.Document, "revision": view.Spec.Revision, "currency": view.Spec.Currency, "total": view.Spec.Total, "state": string(view.State),
		"superseded": view.Superseded, "internal": view.Internal, "internal_posted": view.Posted == view.Spec.Parts, "explained": view.Explained,
		"residual": view.Residual, "void_reason": string(view.VoidReason), "profile": profile, "lines": view.Lines, "opened": intakeTime(view.Opened),
		"changed": intakeTime(view.Changed), "line_standing": standing,
		"readiness": map[string]any{"verdict": ready.Verdict, "reasons": emptied(ready.Reasons), "cost": ready.Cost, "notes": emptied(ready.Notes)},
		"recorded":  map[string]any{"verdict": view.Verdict, "reconciled": view.Reconciled, "unchecked": view.Unchecked}}
	categories := []any{}
	for _, category := range view.Categories {
		categories = append(categories, map[string]any{"category": string(category.Category), "amount": category.Sum, "lines": category.Lines})
	}
	body["categories"] = categories
	if link, err := registry.RunDocument(workspace, id); err == nil && link != nil {
		body["document_link"] = map[string]any{"period": link.Period, "manifest": link.Manifest, "artifact": link.Artifact, "content": link.Content,
			"extracted": link.Extracted, "lines": link.Lines}
	}
	if counted, err := registry.RunCounted(workspace, id); err == nil && counted != nil {
		body["counted_link"] = map[string]any{"runs": emptied(counted.Runs), "rows": counted.Rows, "digest": counted.Digest}
	}
	writeJSON(w, http.StatusOK, request, body)
}

func reconcileReadPaths() map[string]any {
	rights := []string{}
	for _, right := range gate.ReconcileRights() {
		rights = append(rights, string(right))
	}
	page := []any{}
	for _, name := range []string{"after", "limit"} {
		page = append(page, map[string]any{"name": name, "in": "query", "required": false, "schema": map[string]any{"type": "string"}})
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
	return map[string]any{
		"/reconciliation/runs": read("reconciliation_runs.list", "live and evicted runs of the caller's workspace in one id order, each with an evicted flag and the verdict as recorded; no readiness", page),
		"/reconciliation/runs/{id}": read("reconciliation_runs.read",
			"one run with live readiness, live line standing and the recorded verdict, reconciled flag and unchecked count labelled as recorded; an evicted run answers its tombstone",
			[]any{path}),
	}
}
