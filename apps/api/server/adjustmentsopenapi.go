package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

func adjustmentDocument(paths, reads map[string]any) {
	for _, command := range []string{"document_evidence.inspect", "result_evidence.inspect", "erp_result.inspect"} {
		if item, ok := paths["/commands/"+command].(map[string]any); ok {
			item["post"].(map[string]any)["x-adjusted-document"] = "Only adjusted basis/document objects include adjustment {ID, Subject, Total, Difference}. Lines are ten strings [Line, Rule, Product, Quantity, Unit, TaxCode, Tax, Evidence, Source, Adjusted]. Kind is rated. Run, Digest and Currency equal Candidate, CandidateDigest and Document.Currency. Digests bind the retained full record, not this projection. Fields over 4096 bytes are refused."
		}
	}
	for command, rule := range adjustmentSeparation {
		if item, ok := paths["/commands/"+command].(map[string]any); ok {
			item["post"].(map[string]any)["x-separation"] = rule
		}
	}
	for command, shape := range adjustmentBodies {
		if item, ok := paths["/commands/"+command].(map[string]any); ok {
			item["post"].(map[string]any)["x-body-json"] = shape
		}
	}
	for path, entry := range adjustmentReadPaths() {
		reads[path] = entry
	}
}

func adjustmentReadPaths() map[string]any {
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
		responses["503"].(map[string]any)["description"] = "dependency_unavailable while the adjustments journal is absent, has failed or does not restore; authority_unavailable"
		return map[string]any{"get": map[string]any{"operationId": operation, "x-admission": rights, "x-admission-rule": "any one of the listed installation rights in the session's workspace", "x-kind": gate.InstallationKind,
			"parameters": params, "x-session": true, "x-csrf": true, "x-query": query,
			"x-scope":   "Session workspace only. Unknown and foreign IDs have identical 404 responses.",
			"x-money":   "Exact billed currency amounts. Totals omit drafts and are absent on partial reads. Released amounts are included only for current or frozen binding evidence.",
			"responses": responses}}
	}
	return map[string]any{
		"/adjustments": entry("adjustments.list", "adjustments by open time and ID, up to 100, next, partial, no_bill_run and optional totals per currency", "period required. Optional contract and after. No duplicate parameters.", []any{
			map[string]any{"name": "period", "in": "query", "required": true, "schema": map[string]any{"type": "string", "pattern": "^[0-9]{4}-(0[1-9]|1[0-2])$"}},
			map[string]any{"name": "contract", "in": "query", "required": false, "schema": text}, map[string]any{"name": "after", "in": "query", "required": false, "schema": text}}),
		"/adjustments/{id}": entry("adjustments.detail", "adjustment with state, candidate, candidate_digest, revision, digest, subject, source, adjustment, total, gross, currency, flags, lines, entries, differences, check and outcome. rate_mode and rate_scale identify the pinned rounding policy. Optional operator-only entries[].alias, input_rate and input_basis retain manual entry preferences. Optional entries[].description is the operator-only rationale for adding that entry. Partial means live flags are unknown.", "No query parameters", []any{map[string]any{"name": "id", "in": "path", "required": true, "schema": text}}),
	}
}

var adjustmentSeparation = map[string]string{"adjustment.retire_approve": "The approver must differ from the retirement requester.", "adjustment.retire_cancel": "Requester only.", "adjustment.withdraw": "Opener only", "adjustment.decline": "Independent closing approver, excluding all participants", "adjustment.release": "Independent closing approver, excluding all participants including past submitters. Requires a verified document path."}
var adjustmentBodies = map[string]string{"adjustment.add": "Optional operator alias up to 48 printable characters. Paired input_rate and input_basis use immutable pre-adjustment amounts for base_line or base_scope (a single non-fee posting). Apply the draft scale and mode once per signed change. Legacy percent and scope are metadata only. The posted value is the amount or target. Line required. Quantity is refused with no_unit_price. Specify amount for fixed or target for target_total. Evidence contains 1 to 8 comma-separated IDs. Source errors require finding."}
