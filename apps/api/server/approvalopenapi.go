package server

import "github.com/myblueton-sw/hybrid_billing/modules/commands"

const (
	approvalCustomerRule = "customer_name: for a billing_result row, the display name of target.customer in the session's workspace (the organization label, as the organizations read shows it); null when the row has no customer, the customer is not an organization record of the session's workspace or has no label; never the raw ID. target.customer is the customer of the referenced charge candidate's contract, as the bill-run read resolves it, falling back to the customer the candidate recorded; null when the candidate cannot be read or its digest differs from the requested one"
	approvalPeriodRule   = "target.period: for a billing_result row, the referenced charge candidate's binding period (YYYY-MM); null when the candidate cannot be read, its digest differs from the requested one or it records no month period. Other kinds keep target.customer and target.period null"
	approvalPreviousRule = "previous_approved: for a billing_result row, the approved billing_result request of the same financial target without its period (same customer, contract, provider and account, in the same workspace) whose candidate period is the immediately previous month; earlier months are never used. " +
		"A request whose sealed bundle a later approved correction supersedes does not count. Exactly one such request must remain; with none, or with more than one, previous_approved is null, and it is never 0. " +
		"previous_approved carries that request's currency and approved amount as exact decimal text; change is the row's amount minus it, exact, when both are in the same currency, and null otherwise; amounts are never converted or compared across currencies. null for every other kind"
	approvalOriginRule = "origin: sample for the records the server sample seed created (approvalseed.go), live for records created by commands. The origin query parameter keeps only rows of that origin; without it every row is returned as before"
)

func approvalReviewDocument() map[string]any {
	text := func(pattern string) map[string]any { return map[string]any{"type": "string", "pattern": pattern} }
	hex := text("^[0-9a-f]{64}$")
	params := []any{
		map[string]any{"name": "view", "in": "query", "required": true, "schema": map[string]any{"type": "string", "enum": []string{"pending", "decisions", "history", "recognition", "delegation"}}},
		map[string]any{"name": "kind", "in": "query", "required": false, "schema": map[string]any{"type": "string", "enum": []string{"billing_result", "final_erp_amount", "adjustment", "policy", "monthly_recognition"}}},
		map[string]any{"name": "q", "in": "query", "required": false, "schema": map[string]any{"type": "string", "maxLength": 128}},
		map[string]any{"name": "cursor", "in": "query", "required": false, "schema": map[string]any{"type": "string", "maxLength": 128}},
		map[string]any{"name": "snapshot", "in": "query", "required": false, "schema": hex},
		map[string]any{"name": "permission_revision", "in": "query", "required": false, "schema": hex},
		map[string]any{"name": "origin", "in": "query", "required": false, "schema": map[string]any{"type": "string", "enum": approvalOrigins}},
	}
	money := map[string]any{"type": "string", "x-format": "exact decimal text"}
	previous := map[string]any{"type": []string{"object", "null"}, "required": []string{"currency", "amount", "change"}, "properties": map[string]any{
		"currency": map[string]any{"type": "string"}, "amount": money, "change": map[string]any{"type": []string{"string", "null"}, "x-format": "exact decimal text"}}}
	additions := map[string]any{
		"charge_request":    map[string]any{"type": "string", "description": "Original approval request for a live final ERP amount with a matching charge and current adjustment."},
		"customer_name":     map[string]any{"type": []string{"string", "null"}},
		"previous_approved": previous,
		"origin":            map[string]any{"type": "string", "enum": approvalOrigins},
	}
	return map[string]any{"/api/approval-review": map[string]any{"get": map[string]any{"operationId": "approval_review.list", "x-session": true, "x-kind": approvalKind, "x-fields": []string{approvalField},
		"parameters":           params,
		"x-query":              "each parameter at most once; an unknown parameter, a repeat or a value outside its enum, including an unknown origin, is 422 invalid_request",
		"x-scope":              "the session's workspace only; customer names, periods and previous approved amounts are read from the session's workspace and never from another",
		"x-record-additions":   additions,
		"x-customer-name":      approvalCustomerRule,
		"x-period":             approvalPeriodRule,
		"x-previous-approved":  approvalPreviousRule,
		"x-origin":             approvalOriginRule,
		"x-numeric-format":     "decimal-strings-read-v1",
		"x-snapshot-selection": "the snapshot covers view, kind, q, origin (when given) and the filtered rows",
		"responses": map[string]any{"200": map[string]any{"description": "one page of at most 25 approval records"},
			"401": readCodes(readError(commands.Unauthenticated), string(commands.Unauthenticated)),
			"403": readCodes(readError(commands.PermissionDenied), string(commands.PermissionDenied)),
			"409": readCodes(readError(commands.RevisionConflict), string(commands.RevisionConflict)),
			"422": readCodes(readError(commands.InvalidRequest), string(commands.InvalidRequest)),
			"501": readCodes(readError(commands.UnsupportedCapability), string(commands.UnsupportedCapability)),
			"503": readCodes(readError(commands.DependencyUnavailable), string(commands.DependencyUnavailable))}}}}
}
