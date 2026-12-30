package server

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/bulkrevoke"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/events"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

const description = "Command catalogue served on loopback by the pre-launch API service under /api/v1. State is in memory and resets on restart. No operation is anonymous: every command needs a session cookie and the CSRF header."

func (s *Server) Document() ([]byte, error) {
	raw, err := s.commands.OpenAPI("Hybrid Billing pre-launch API", "0.1.0")
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	_ = json.Unmarshal(raw, &doc)
	doc["servers"] = []any{map[string]any{"url": "/api/v1"}}
	info := doc["info"].(map[string]any)
	info["description"] = description
	listed := doc["x-errors"].([]any)
	props := doc["components"].(map[string]any)["schemas"].(map[string]any)["Error"].(map[string]any)["properties"].(map[string]any)
	enum, next := props["code"].(map[string]any), props["next_action"].(map[string]any)
	codes := enum["enum"].([]any)
	for _, b := range boundaryCodes {
		listed = append(listed, map[string]any{"code": b.code, "status": b.status, "retry": false, "next_action": string(b.next)})
		codes = append(codes, b.code)
	}
	doc["x-errors"], enum["enum"], next["enum"] = listed, codes, append(next["enum"].([]any), NextReauthenticate)
	for path, item := range doc["paths"].(map[string]any) {
		if command, ok := strings.CutPrefix(path, "/commands/"); ok && s.stepUp(command) {
			item.(map[string]any)["post"].(map[string]any)["x-step-up"] = true
		}
	}
	if item, ok := doc["paths"].(map[string]any)["/commands/financial_charge.request"].(map[string]any); ok {
		item["post"].(map[string]any)["x-correction"] = financialCorrectionDocument()
	}
	for command, rule := range closingSeparation {
		if item, ok := doc["paths"].(map[string]any)["/commands/"+command].(map[string]any); ok {
			item["post"].(map[string]any)["x-separation"] = rule
		}
	}
	if item, ok := doc["paths"].(map[string]any)["/commands/"+claimsCommand+claimsReversalCancel].(map[string]any); ok {
		item["post"].(map[string]any)["x-authorization"] = claimsCancelRule
	}
	reads := map[string]any{"/identity/users": usersReadPath(), "/identity/users/count": usersCountPath(), "/identity/bulk-revocations": bulkReadsPath(), "/integrations": integrationsReadPath(), "/charge-candidates": candidateReadPath(false), "/charge-candidates/{id}": candidateReadPath(true), "/input-reviews": inputReviewListPath(),
		"/collections/{id}": connectorReadPath(false), "/collection-subjects": connectorReadPath(true)}
	for path, entry := range intakeReadPaths(false) {
		reads[path] = entry
	}
	for path, entry := range pricingReadPaths() {
		reads[path] = entry
	}
	for path, entry := range claimsReadPaths() {
		reads[path] = entry
	}
	for path, entry := range closingReadPaths() {
		reads[path] = entry
	}
	reads["/bill-runs/automation/settings"] = invoiceSettingsPath()
	for path, entry := range billRunReadPaths() {
		reads[path] = entry
	}
	for path, entry := range reportReadPaths() {
		reads[path] = entry
	}
	for path, entry := range settlementReadPaths() {
		reads[path] = entry
	}
	costPoolDocument(doc["paths"].(map[string]any), reads)
	exportsDocument(doc["paths"].(map[string]any), reads)
	sharedPoolDocument(doc["paths"].(map[string]any), reads)
	adjustmentDocument(doc["paths"].(map[string]any), reads)
	correctionDocument(doc["paths"].(map[string]any), reads)
	for path, entry := range normalizeReadPaths() {
		reads[path] = entry
	}
	for path, entry := range setupReadPaths() {
		reads[path] = entry
	}
	for path, entry := range focusConnReadPaths() {
		reads[path] = entry
	}
	for path, entry := range reconcileReadPaths() {
		reads[path] = entry
	}
	for path, entry := range s.serviceQueryReadPaths() {
		reads[path] = entry
	}
	for path, entry := range permissionReadPaths() {
		reads[path] = entry
	}
	reads["/identity/access/subjects"] = subjectsReadPath()
	for path, entry := range accessListPaths() {
		reads[path] = entry
	}
	for path, entry := range trustChangePaths() {
		reads[path] = entry
	}
	for path, entry := range targetListReadPaths() {
		reads[path] = entry
	}
	for path, entry := range preservationReadPaths() {
		reads[path] = entry
	}
	for path, entry := range vmReadPaths() {
		reads[path] = entry
	}
	reads["/contracts"] = contractsReadPath()
	reads["/customers"], reads["/customers/{id}"] = customerReadPath(false), customerReadPath(true)
	reads["/history"] = auditReadPath()
	reads["/bill-runs/{period}/customers/{id}"] = billRunExplainPath()
	for path, entry := range orgReadPaths() {
		reads[path] = entry
	}
	reads["/financial-charges/{id}/preview"] = chargePreviewReadPath()
	reads["/normalization/targets/{target}/fields"] = targetFieldsReadPath()
	for path, entry := range fxReadPaths() {
		reads[path] = entry
	}
	for path, entry := range formulaReadPaths() {
		reads[path] = entry
	}
	for path, entry := range contractReadPaths() {
		reads[path] = entry
	}
	for command, entry := range contractProposalCommands() {
		if item, ok := doc["paths"].(map[string]any)["/commands/"+command].(map[string]any); ok {
			item["post"].(map[string]any)["x-proposal"] = entry
		}
	}
	reads["/jobs/{id}"] = s.jobReadPath()
	reads["/licenses"] = licensesReadPath()
	reads["/licenses/keys/{key}"] = licenseTrustReadPath("key")
	reads["/licenses/key-changes/{number}"] = licenseTrustReadPath("number")
	doc["x-reads"] = reads
	doc["x-contract-digests"] = contractDigestDefinitions()
	doc["x-uploads"] = intakeReadPaths(true)
	doc["x-preservation"] = preservationCommandDocument()
	doc["x-self"] = selfPaths()
	doc["x-inbound"] = inboundERPDocument()
	doc["x-approval-review"] = approvalReviewDocument()
	return json.MarshalIndent(doc, "", "  ")
}

func readCodes(entry map[string]any, codes ...string) map[string]any {
	sort.Strings(codes)
	entry["x-codes"] = codes
	return entry
}

func withCondition(entry map[string]any) map[string]any {
	entry["x-fields-when"] = "cursor"
	return entry
}

func readError(code commands.Code, fields ...string) map[string]any {
	next := readRules[code].next
	if rule, ok := moduleRules[code]; ok {
		next = rule.next
	}
	out := map[string]any{"description": string(code), "x-code": string(code), "x-next-action": string(next),
		"content": map[string]any{"application/json": map[string]any{"schema": map[string]any{"$ref": "#/components/schemas/Error"}}}}
	if len(fields) > 0 {
		out["x-fields"] = fields
	}
	return out
}

func usersReadPath() map[string]any {
	params := append(filterParameters()[:1], map[string]any{"name": "after", "in": "query", "schema": map[string]any{"type": "string", "pattern": `^[ad]:[A-Za-z0-9._:-]{1,128}$`}},
		map[string]any{"name": "limit", "in": "query", "schema": map[string]any{"type": "integer", "minimum": 1, "maximum": userPageMax, "default": userPageDefault}})
	params = append(params, filterParameters()[1:]...)
	return map[string]any{"get": map[string]any{"operationId": "identity.users", "parameters": params, "x-order": usersOrder,
		"x-refused-parameters": map[string]any{"method": string(commands.UnsupportedCapability), "workspace": string(commands.InvalidRequest)},
		"responses": map[string]any{"200": map[string]any{"description": "one page of people"},
			"401": readCodes(readError(commands.Unauthenticated), string(commands.Unauthenticated)),
			"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)),
			"409": readCodes(readError(commands.RevisionConflict, "after"), string(commands.RevisionConflict)),
			"422": readCodes(withCondition(readError(commands.InvalidRequest, "after")), string(commands.InvalidRequest)),
			"501": readCodes(readError(commands.UnsupportedCapability), string(commands.UnsupportedCapability)),
			"503": readCodes(readError(commands.DependencyUnavailable), string(commands.AuthorityUnavailable), string(commands.DependencyUnavailable))}}}
}

func filterParameters() []any {
	params := []any{map[string]any{"name": "q", "in": "query", "schema": map[string]any{"type": "string", "minLength": 1, "x-max-bytes": userSearchBytes}}}
	for _, name := range []string{"status", "membership", "role", "period", "signin", "invitation", "holder"} {
		params = append(params, map[string]any{"name": name, "in": "query", "schema": map[string]any{"type": "string", "enum": userFilterValues[name]}})
	}
	return params
}

func usersCountPath() map[string]any {
	return map[string]any{"get": map[string]any{"operationId": "identity.users.count", "parameters": filterParameters(),
		"x-refused-parameters": map[string]any{"method": string(commands.UnsupportedCapability), "workspace": string(commands.InvalidRequest), "after": string(commands.InvalidRequest),
			"limit": string(commands.InvalidRequest)},
		"x-stops": []string{"end_of_list", "user_count_scan", "bulk_revocation_max_matching_plus_one"},
		"responses": map[string]any{"200": map[string]any{"description": "count, complete, over_limit, limit, scan_budget, list_version, server_time; over_limit means limit + 1 matches were found and count is limit + 1"},
			"401": readCodes(readError(commands.Unauthenticated), string(commands.Unauthenticated)),
			"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)),
			"422": readCodes(readError(commands.InvalidRequest), string(commands.InvalidRequest)),
			"501": readCodes(readError(commands.UnsupportedCapability), string(commands.UnsupportedCapability)),
			"503": readCodes(readError(commands.DependencyUnavailable), string(commands.AuthorityUnavailable), string(commands.DependencyUnavailable))}}}
}

func integrationsReadPath() map[string]any {
	admission := []string{}
	for _, right := range append(gate.IntegrationRights(), gate.AdministerInstallation) {
		admission = append(admission, string(right))
	}
	areas := map[string]any{"clients": []string{string(gate.AdministerAPIClients)}}
	for name, rights := range map[string][]gate.Action{"modules": moduleRights, "channels": channelRights, "events": channelRights} {
		list := []string{}
		for _, right := range rights {
			list = append(list, string(right))
		}
		areas[name] = list
	}
	return map[string]any{"get": map[string]any{"operationId": "integrations.read", "x-admission": admission, "x-area-rights": areas,
		"x-withheld": "state not_permitted, no other field", "x-blocked-first": blockedNoRight,
		"x-changed": "before HYB-310 every integrations command and the whole read required administer_installation",
		"responses": map[string]any{"200": map[string]any{"description": "rights, own pending items and each area or its withheld state"},
			"401": readCodes(readError(commands.Unauthenticated), string(commands.Unauthenticated)),
			"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)),
			"503": readCodes(readError(commands.DependencyUnavailable), string(commands.AuthorityUnavailable), string(commands.DependencyUnavailable))}}}
}

func bulkReadsPath() map[string]any {
	return map[string]any{"get": map[string]any{"operationId": "identity.bulk_revocations",
		"x-selection":     []string{bulkrevoke.Explicit, bulkrevoke.Filter, bulkrevoke.NotRecorded},
		"x-changed":       "rows rebuilt from the decision ledger (origin ledger_replay) report selection not_recorded; before HYB-323 they reported explicit",
		"x-search-masked": "filter.q is empty and search_masked is true for every caller except the preparer; this is a display rule, the digest and the command journal still cover the search text"}}
}

func (s *Server) openapi(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	doc, err := s.Document()
	s.domain.RUnlock()
	if err != nil {
		failCode(w, commands.InternalError, request)
		return
	}
	headers(w, request)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(doc)
}

func licensesReadPath() map[string]any {
	return map[string]any{"get": map[string]any{"operationId": "licenses.read", "x-admission": []string{string(gate.AdministerInstallation)}, "x-state": []string{"not_configured", "uninitialized", "configured"}, "x-time-authority": "configured indicates an injected provider, not successful verification; status.reason reports uncertainty", "responses": map[string]any{"200": map[string]any{"description": "revision, observed_at, state; configured installation/product and time_authority; status only after durable read commit"}, "401": readError(commands.Unauthenticated), "403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)), "422": readError(commands.InvalidRequest), "503": readCodes(readError(commands.DependencyUnavailable), string(commands.AuthorityUnavailable), string(commands.DependencyUnavailable))}}}
}

func licenseTrustReadPath(parameter string) map[string]any {
	return map[string]any{"get": map[string]any{"operationId": "licenses.trust." + parameter, "x-admission": []string{string(gate.AdministerInstallation)}, "parameters": []any{map[string]any{"name": parameter, "in": "path", "required": true, "schema": map[string]any{"type": "string"}}}, "x-number": "canonical positive uint64 string; no leading zero", "x-boundary": "known-ID lookup only; fingerprint is SHA-256 of decoded Ed25519 public key; proof of possession does not establish legal issuer authority", "responses": map[string]any{"200": map[string]any{"description": "state not_configured/uninitialized/not_found, or configured with revision and explicit record; no private key or raw proof"}, "401": readError(commands.Unauthenticated), "403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)), "422": readError(commands.InvalidRequest), "503": readCodes(readError(commands.DependencyUnavailable), string(commands.AuthorityUnavailable), string(commands.DependencyUnavailable))}}}
}

func inboundERPDocument() map[string]any {
	return map[string]any{"erp_status": map[string]any{"x-endpoint": "not_connected", "type": typeERPStatus, "schema_version": schemaVersion,
		"x-fields": []string{"submission", "external", "state"}, "x-required": []string{"id", "source", "subject", "object_revision", "state"},
		"x-subject":      "equals submission when it is given, otherwise external",
		"x-tenant":       "the workspace and connection come from the approved source binding, never from the payload",
		"x-binding":      []string{integrationCommand + sourceBindKind, integrationCommand + sourceApproveKind, integrationCommand + sourceUnbindKind},
		"x-verification": map[string]any{"mode": inboundStandIn, "x-residual": "inbound signature verification is not implemented; a sample stand-in marks every event id as verified until AR-02 connection authentication exists"},
		"x-decisions":    []string{events.DecisionAccepted, events.DecisionDuplicate, events.DecisionConflict, events.DecisionInProgress, events.DecisionStale},
		"x-refusals": []string{inboundInvalid, events.ReasonUnverified, events.ReasonSourceNotBound, events.ReasonInboxCapacity, events.ReasonRevisionLimit, inboundConnectionMismatch,
			inboundObservationConflict, inboundObservationCapacity, inboundObservationRefused, inboundStageRefused, inboundStageFull, inboundUnavailable},
		"x-staged": map[string]any{"type": typeERPObserved, "source": erpEventSource, "x-fields": []string{"connection", "subject", "state", "outcome"}, "x-when": []string{"applied", "diverged"}, "x-inactive-type": "the observation is applied and no event is staged"}}}
}

func financialCorrectionDocument() map[string]any {
	return map[string]any{"field": "correction", "required": false,
		"enum":       []string{string(evidence.ConfirmedInError), string(evidence.Recalculated), string(evidence.WrongItems), string(evidence.WrongSubject)},
		"x-set-by":   "the requester only; the approver decides it with the request",
		"x-replay":   "a repeated request must carry the same value, otherwise evidence_stale",
		"x-effect":   "on approval the new evidence bundle supersedes the current bundle of the same financial target with this reason; without it a second approval for that target is refused with prerequisite_failed",
		"x-digest":   "not part of the approval subject digest",
		"x-recorded": "financial_charge.review shows correction and, after approval, supersedes"}
}
