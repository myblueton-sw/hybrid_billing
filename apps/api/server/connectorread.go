package server

import (
	"net/http"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

func (s *Server) connectorReader(w http.ResponseWriter, r *http.Request) (string, bool) {
	request := r.Header.Get("X-Request-Id")
	_, answer, ok := s.admitted(w, r)
	if !ok {
		return "", false
	}
	workspace := answer.Workspace()
	unavailable := false
	for _, right := range gate.ConnectorRights() {
		decision := s.gate.Decide(gate.Answer(answer), ConsoleClient, gate.Request{Action: right, Kind: gate.InstallationKind, Resource: gate.Resource{WorkspaceID: workspace}})
		if decision.Allowed {
			return workspace, true
		}
		unavailable = unavailable || decision.Code == gate.AuthorityUnavailable
	}
	code := commands.PermissionDenied
	if unavailable {
		code = commands.AuthorityUnavailable
	}
	failCode(w, code, request)
	return "", false
}

func connectorTime(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return at.UTC().Format(time.RFC3339Nano)
}

func subjectBody(about connectors.Subject) map[string]any {
	return map[string]any{"provider": about.Provider, "mode": string(about.Mode), "source_account": about.SourceAccount, "scope": about.ScopeID,
		"operation": string(about.Operation), "kind": string(about.Kind), "period_start": connectorTime(about.PeriodStart), "period_end": connectorTime(about.PeriodEnd),
		"connection": about.Connection}
}

func collectionBody(view connectors.CollectionView, countable bool) map[string]any {
	return map[string]any{"id": view.Spec.ID, "state": string(view.State), "mode": string(view.Mode), "countable": countable, "provider": view.Provider,
		"connection": view.Spec.Connection, "subject": subjectBody(view.Subject), "revision": view.Spec.Revision, "shape": string(view.Spec.Shape),
		"capability": view.Capability, "origin": string(view.Origin), "declared": view.Declared, "parts": len(view.Parts), "pages": view.Pages,
		"totals": map[string]any{"units": view.Totals.Units, "bytes": view.Totals.Bytes, "rows": view.Totals.Rows}, "digest": view.Digest, "empty": view.Empty,
		"completion": view.Completion, "interruption": view.Interruption, "loss_reason": string(view.LossReason), "abandon_reason": string(view.AbandonReason),
		"retire_reason": string(view.RetireReason), "throttles": view.Throttles, "contradiction": view.Contradiction, "started": connectorTime(view.Started),
		"changed": connectorTime(view.Changed)}
}

func (s *Server) readCollection(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, ok := s.connectorReader(w, r)
	if !ok {
		return
	}
	view, err := s.connectors.Collection(workspace, r.PathValue("id"))
	if err != nil {
		failCode(w, commands.UnsupportedCommand, request)
		return
	}
	effective, err := s.connectors.Effective(view.Subject)
	counts := err == nil && effective.Countable && effective.Collection != nil && effective.Collection.Spec.ID == view.Spec.ID
	writeJSON(w, http.StatusOK, request, collectionBody(view, counts))
}

func (s *Server) readCollectionSubject(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, ok := s.connectorReader(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	start, startErr := time.Parse(time.RFC3339Nano, q.Get("period_start"))
	end, endErr := time.Parse(time.RFC3339Nano, q.Get("period_end"))
	probe := connectors.Spec{ID: "probe", WorkspaceID: workspace, Connection: q.Get("connection"), Operation: connectors.Operation(q.Get("operation")),
		Kind: connectors.Kind(q.Get("kind")), ScopeID: q.Get("scope"), PeriodStart: start, PeriodEnd: end, Version: "probe", Revision: 1, Shape: connectors.Files}
	if startErr != nil || endErr != nil {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	about, err := s.connectors.SubjectOf(probe)
	if err != nil {
		code := commands.UnsupportedCommand
		if err == connectors.ErrInvalid {
			code = commands.InvalidRequest
		}
		failCode(w, code, request)
		return
	}
	view, err := s.connectors.Effective(about)
	if err != nil {
		failCode(w, commands.UnsupportedCommand, request)
		return
	}
	body := map[string]any{"subject": subjectBody(about), "mode": string(view.Mode), "countable": view.Countable, "known": view.Known, "pointer": view.Pointer,
		"covered": view.Covered, "covered_by": view.CoveredBy, "overlapping": view.Overlapping,
		"moved": connectorTime(view.Moved), "stale": view.Stale, "present": map[string]any{"answer": string(view.Present.Answer), "revision": view.Present.Revision},
		"effective": nil, "others": []any{}, "corrections": []any{}}
	if view.Collection != nil {
		body["effective"] = collectionBody(*view.Collection, view.Countable)
	}
	others := []any{}
	for _, other := range view.Others {
		others = append(others, map[string]any{"id": other.ID, "standing": string(other.Standing), "revision": other.Revision, "digest": other.Digest, "empty": other.Empty,
			"origin": string(other.Origin), "retire_reason": string(other.RetireReason)})
	}
	corrections := []any{}
	for _, c := range view.Corrections {
		corrections = append(corrections, map[string]any{"proposal": c.Proposal, "from": c.From, "to": c.To, "proposer": c.Proposer, "approver": c.Approver,
			"state": c.State, "reason": c.Reason, "proposed_at": connectorTime(c.ProposedAt), "decided_at": connectorTime(c.DecidedAt)})
	}
	body["others"], body["corrections"] = others, corrections
	writeJSON(w, http.StatusOK, request, body)
}

func connectorReadPath(subject bool) map[string]any {
	operation, description := "collections.read", "one collection of the caller's workspace; countable is true only for the effective collection of a provider-mode subject that is neither covered, overlapping, conflicting, stale nor withdrawn (unless the settings allow); with verification disabled it is always false"
	parameters := []any{map[string]any{"name": "id", "in": "path", "required": true, "schema": map[string]any{"type": "string"}}}
	if subject {
		operation, description = "collection_subjects.read", "the effective collection, the others, the corrections, coverage by a parent original and overlapping collections of one subject of the caller's workspace; countable follows the same predicate"
		parameters = []any{}
		for _, name := range []string{"connection", "scope", "operation", "kind", "period_start", "period_end"} {
			parameters = append(parameters, map[string]any{"name": name, "in": "query", "required": true, "schema": map[string]any{"type": "string"}})
		}
	}
	rights := []string{}
	for _, right := range gate.ConnectorRights() {
		rights = append(rights, string(right))
	}
	return map[string]any{"get": map[string]any{"operationId": operation, "x-additive": true, "x-admission": rights, "parameters": parameters,
		"x-tenant": "the workspace comes from the session; another workspace's collection answers 404",
		"responses": map[string]any{"200": map[string]any{"description": description}, "401": readError(commands.Unauthenticated),
			"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)), "404": readError(commands.UnsupportedCommand),
			"422": readError(commands.InvalidRequest), "503": readCodes(readError(commands.DependencyUnavailable), string(commands.AuthorityUnavailable), string(commands.DependencyUnavailable))}}}
}
