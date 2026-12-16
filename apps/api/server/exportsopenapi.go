package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

var exportsSeparation = map[string]string{
	exportCommandConfirm: "confirms a generated export; the confirmer must not be its generator (self_approval_denied); only a confirmed export can be downloaded",
}

var exportsOutcomes = map[string]string{
	exportCommandGenerate: "the target is an issued document (draft) of the session's workspace; generates the settlement XLSX, the detail CSV and the machine CSV from the issued document's recorded rows; outcome generated or existing; fields export, outcome, state=awaiting_confirmation, document, currency, net, tax, total, rows, data_digest, xlsx_digest, detail_digest, machine_digest; every amount is an exact decimal string",
	exportCommandConfirm:  "the target is an export identifier; data_digest must equal the export's data digest (evidence_stale); fields export, state=confirmed, confirmed_by, confirmed_at, data_digest; export_confirmed when another user already confirmed it; document_not_current or document_unavailable when the source document no longer stands",
}

func exportsDocument(paths, reads map[string]any) {
	for command, rule := range exportsSeparation {
		if item, ok := paths["/commands/"+command].(map[string]any); ok {
			item["post"].(map[string]any)["x-separation"] = rule
		}
	}
	for command, text := range exportsOutcomes {
		if item, ok := paths["/commands/"+command].(map[string]any); ok {
			item["post"].(map[string]any)["x-outcome"] = text
		}
	}
	for path, entry := range exportsReadPaths() {
		reads[path] = entry
	}
}

func exportsReadPaths() map[string]any {
	text := map[string]any{"type": "string", "pattern": "^[A-Za-z0-9._:-]{1,128}$"}
	rights := []string{}
	for _, right := range closingReadRights {
		rights = append(rights, string(right))
	}
	entry := func(operation, description, query string, params []any, download bool) map[string]any {
		responses := map[string]any{"200": map[string]any{"description": description},
			"401": readCodes(readError(commands.Unauthenticated), string(commands.Unauthenticated)),
			"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)),
			"404": readCodes(readError(commands.UnsupportedCommand), string(commands.UnsupportedCommand)),
			"422": readCodes(readError(commands.InvalidRequest), string(commands.InvalidRequest)),
			"503": readCodes(readError(commands.DependencyUnavailable), string(commands.DependencyUnavailable), string(commands.AuthorityUnavailable))}
		responses["503"].(map[string]any)["description"] = "dependency_unavailable while the exports journal is absent or has failed; authority_unavailable"
		if download {
			responses["422"] = readCodes(readError(commands.PrerequisiteFailed, exportsNotConfirmed), string(commands.InvalidRequest), string(commands.PrerequisiteFailed))
			responses["503"].(map[string]any)["description"] = "dependency_unavailable while the exports journal is absent or has failed, during a trust hold, or when the file no longer matches its recorded digest and size; authority_unavailable"
		}
		get := map[string]any{"operationId": operation, "x-admission": rights, "x-admission-rule": "a human session with any one of the listed installation rights in the session's workspace", "x-kind": gate.InstallationKind,
			"parameters": params, "x-session": true, "x-csrf": true, "x-query": query,
			"x-scope":   "the session's workspace only; another workspace's export and a missing export answer the same 404 body, which differs only in request_id",
			"x-money":   "every amount is an exact decimal string with the currency's scale",
			"responses": responses}
		if download {
			get["x-hold"] = "refused with 503 dependency_unavailable while a trust hold is in force"
		}
		return map[string]any{"get": get}
	}
	id := map[string]any{"name": "id", "in": "path", "required": true, "schema": text}
	return map[string]any{
		"/exports": entry("exports", "the period's exports, newest first, each with export, document, document_digest, customer, contract, period, currency, scale, net, tax, total, rows, kind, state (awaiting_confirmation or confirmed), generated_by, generated_at, confirmed_by, confirmed_at, data_digest, files (name, media, bytes, sha256), document_state (issued, not_current or unavailable) and orphaned (awaiting confirmation while its document is no longer issued); next; ready_state (available, not_permitted or unavailable) and ready, the issued documents of the period without an export",
			"period once (YYYY-MM), required; customer and after at most once and not empty; any other parameter is 422 invalid_request; pages of at most 50 exports, after=next returns the following page",
			[]any{map[string]any{"name": exportsReadPeriod, "in": "query", "required": true, "schema": map[string]any{"type": "string", "pattern": "^[0-9]{4}-(0[1-9]|1[0-2])$"}},
				map[string]any{"name": exportsReadCustomer, "in": "query", "required": false, "schema": text}, map[string]any{"name": exportsReadAfter, "in": "query", "required": false, "schema": text}}, false),
		"/exports/{id}": entry("exports.detail", "export: the list row plus lines (row, source, product, tax_code, quantity, net, tax) in row order, tax_totals by tax code, format, generator, schema, profile, profile_revision and inputs_digest",
			"no parameters; any parameter is 422 invalid_request", []any{id}, false),
		"/exports/{id}/files/{name}": entry("exports.download", "the file bytes with Content-Type, Content-Disposition attachment and X-Content-SHA256; refused while the export is not confirmed (422 prerequisite_failed with fields [not_confirmed])",
			"no parameters; any parameter is 422 invalid_request", []any{id, map[string]any{"name": "name", "in": "path", "required": true, "schema": text}}, true),
	}
}
