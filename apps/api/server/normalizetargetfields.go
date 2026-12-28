package server

import (
	"net/http"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingauthority"
)

var bindingSourceVersions = []string{focusExport, focusUsage15, syntheticCloud, syntheticSources}

type targetFieldRead struct {
	Name  string   `json:"name"`
	Kind  string   `json:"kind"`
	Cost  string   `json:"cost,omitempty"`
	Roles []string `json:"roles"`
}

type targetFieldsBody struct {
	Schema         int               `json:"schema"`
	ReadOnly       bool              `json:"read_only"`
	Target         string            `json:"target"`
	SourceVersions []string          `json:"source_versions"`
	Currency       string            `json:"currency"`
	Fields         []targetFieldRead `json:"fields"`
}

func (p *normalizedCharges) targetFields(id string) (targetFieldsBody, bool) {
	body := targetFieldsBody{Schema: 1, ReadOnly: true, Target: id, SourceVersions: []string{}, Fields: []targetFieldRead{}}
	var target normalize.Target
	for _, version := range bindingSourceVersions {
		if candidate := p.targetFor(version); candidate.ID == id {
			target = candidate
			body.SourceVersions = append(body.SourceVersions, version)
		}
	}
	if id == "" || len(body.SourceVersions) == 0 {
		return targetFieldsBody{}, false
	}
	body.Currency = target.CostCurrency
	for _, field := range target.Fields {
		body.Fields = append(body.Fields, targetFieldRead{Name: field.Name, Kind: string(field.Kind), Cost: string(field.Cost), Roles: rolesOf(target, field.Name)})
	}
	return body, true
}

func (s *Server) readTargetFields(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	if _, ok := s.pricingEvidenceReader(w, r); !ok {
		return
	}
	if len(r.URL.Query()) != 0 {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	if s.chargeProducer == nil {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	body, found := s.chargeProducer.targetFields(r.PathValue("target"))
	if !found {
		failCode(w, commands.UnsupportedCommand, request)
		return
	}
	writeJSON(w, http.StatusOK, request, body)
}

func targetFieldsReadPath() map[string]any {
	responses := map[string]any{"200": map[string]any{"description": "the target, the source versions that select it, its cost currency field and, in declaration order, each field's name, kind, " +
		"cost kind for a cost field and the binding roles it can fill (class, sku, service, group, usage, outcome, quantity, cost_basis, currency) as the capture field check decides them"},
		"401": readCodes(readError(commands.Unauthenticated), string(commands.Unauthenticated)),
		"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)),
		"404": readCodes(readError(commands.UnsupportedCommand), string(commands.UnsupportedCommand)),
		"422": readCodes(readError(commands.InvalidRequest), string(commands.InvalidRequest)),
		"503": readCodes(readError(commands.DependencyUnavailable), string(commands.AuthorityUnavailable), string(commands.DependencyUnavailable))}
	target := []any{map[string]any{"name": "target", "in": "path", "required": true, "schema": map[string]any{"type": "string"}}}
	return map[string]any{"get": map[string]any{"operationId": "normalization_target_fields.read", "x-additive": true, "x-action": string(gate.ViewCost), "x-kind": pricingauthority.ResourceKind,
		"x-field": pricingauthority.EvidenceField, "parameters": target, "x-session": true, "x-csrf": true, "x-query": "all query parameters refused",
		"x-scope":   "static target contract data, identical for every workspace; an unknown target is 404 unsupported_command",
		"responses": responses}}
}
