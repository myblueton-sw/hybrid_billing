package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

func correctionDocument(paths, reads map[string]any) {
	for command, rule := range correctionSeparation {
		if item, ok := paths["/commands/"+command].(map[string]any); ok {
			item["post"].(map[string]any)["x-separation"] = rule
		}
	}
	for command, shape := range correctionBodies {
		if item, ok := paths["/commands/"+command].(map[string]any); ok {
			item["post"].(map[string]any)["x-body-json"] = shape
		}
	}
	for path, entry := range correctionReadPaths() {
		reads[path] = entry
	}
}

func correctionReadPaths() map[string]any {
	text := map[string]any{"type": "string", "pattern": "^[A-Za-z0-9._:-]{1,128}$"}
	rights := []string{}
	for _, right := range closingReadRights {
		rights = append(rights, string(right))
	}
	entry := func(operation, description, query string, params []any) map[string]any {
		responses := map[string]any{"200": map[string]any{"description": description},
			"401": readCodes(readError(commands.Unauthenticated), string(commands.Unauthenticated)),
			"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)),
			"404": readCodes(readError(commands.UnsupportedCommand), string(commands.UnsupportedCommand)),
			"422": readCodes(readError(commands.InvalidRequest), string(commands.InvalidRequest)),
			"503": readCodes(readError(commands.DependencyUnavailable), string(commands.DependencyUnavailable), string(commands.AuthorityUnavailable))}
		responses["503"].(map[string]any)["description"] = "dependency_unavailable while the corrections journal is absent, has failed or does not restore; authority_unavailable"
		return map[string]any{"get": map[string]any{"operationId": operation, "x-admission": rights, "x-admission-rule": "any one of the listed installation rights in the session's workspace", "x-kind": gate.InstallationKind,
			"parameters": params, "x-session": true, "x-csrf": true, "x-query": query,
			"x-scope": "the session's workspace only; another workspace's correction, a missing correction, a missing original and a period without a bill run or correction answer the same 404 body, which differs only in request_id",
			"x-money": "every amount is an exact decimal string in the document currency at the document scale; a document takes at most one credit, never above its total, and every further change is a reissue whose replacement may exceed the original; " +
				"totals per currency are over chains (root, then each reissue replacement): invoiced sums root totals, reissued sums every replacement total, credited sums every credit note, net sums each chain head's effective amount, and net = invoiced + reissued - credited; " +
				"a credit belongs to the original's bill-run period and credit_note.dated is its own date; credit notes are not applied to receivables until S7.3a",
			"responses": responses}}
	}
	return map[string]any{
		"/corrections": entry("corrections.list", "corrections: rows by request order (id, kind, state, original, contract, customer, period, currency, reason, evidence, difference, target, lines, credit_note, replacement, requester, requested_at, approver, approved_at, withdrawn_at, digest), "+
			"at most 100 per page; chains (root, head, currency, documents with draft, total, credited, effective, replaced_by, and open); totals per currency; suggested (contracts of the closed period whose current candidates differ from the close snapshot); "+
			"unlinked (approved documents of the closed period that are neither issue evidence nor under correction); partial is true when closing, pricing or issuance could not be read for suggested and unlinked, which are then empty; next",
			"exactly one of period (YYYY-MM) or original (a document identifier), each at most once; after at most once; any other parameter is 422 invalid_request",
			[]any{map[string]any{"name": correctionReadPeriod, "in": "query", "required": false, "schema": map[string]any{"type": "string", "pattern": "^[0-9]{4}-(0[1-9]|1[0-2])$"}},
				map[string]any{"name": correctionReadOriginal, "in": "query", "required": false, "schema": text}, map[string]any{"name": correctionReadAfter, "in": "query", "required": false, "schema": text}}),
		"/corrections/{id}": entry("corrections.detail", "correction: one correction row as in the list, including its credit note lines",
			"no query parameters; any parameter is 422 invalid_request",
			[]any{map[string]any{"name": "id", "in": "path", "required": true, "schema": text}}),
	}
}
