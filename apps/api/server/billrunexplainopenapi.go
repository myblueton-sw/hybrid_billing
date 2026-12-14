package server

import (
	"fmt"
	"sort"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

const (
	explainTopRule = "top repeats the bill-run month row of this contract exactly (contract, contract_name, customer, billing_profile, status, held, blockers, closing_items, candidates, charge, margin), " +
		"computed by the same row derivation, money rule and outage mapping as GET /bill-runs/{period}; approval_state is approved when every current candidate is approved, pending when any has a pending request, else none; as_of is the read time in UTC"
	explainLayerRule = "layers: one entry per listed current candidate (candidate, account, provider, currency, has_held_rule, traces, fx); currency is the rating currency; traces and their steps (name, basis, parameter, outcome) are in the order the candidate's rating trace recorded, never re-sorted. " +
		"fx is present only when the candidate recorded an FX conversion and follows every trace of the layer: the recorded snapshot, snapshot_digest, content_digest and use, source_currency and source_total (the rated total in the layer's rating currency), " +
		"currency (the billing currency of the conversion), amounts, amount_once, amount_difference, fees, fee_once, fee_difference and total as recorded exact decimal text, and rate when every converted line shares one applied rate; " +
		"amount_difference and fee_difference are the target-side rounding differences only; no current rate is read"
	explainLineRule = "lines.items: the listed candidates' input lines concatenated in account, provider and candidate order, each in recorded input order, with candidate, provider, id, class, sku, service, group, cost, quantity, currency and account (the candidate's normalization scope), " +
		"excluded_reason, not_sold_outcome, charges joined on the server by line ID (rule, kind, amount, currency) and sources (the recorded origin rows of the line: kind, document, key, chunk, position, digest, line). " +
		"Unit cost is not computed; the console derives it for display. Charges without a line, or naming a line the candidate does not hold, are unattached_charges. excluded groups excluded lines by reason, reasons in order. " +
		"lines.totals (count of input lines of the listed candidates, listed, excluded, not_sold, cost, line_charge and unattached_charge per currency as exact decimal text, complete) cover every listed line and never depend on the page"
	explainEvidenceRule = "evidence: per listed candidate the candidate digest, approval, normalization_run, source_version, target, mapping_revision, manifest_reference, profile, profile_revision, mapping_digest, target_digest, source (manifest, content_digest, attribution_digest), recorded_input and recorded_binding, as the candidate read records them; recorded evidence, not current validity"
)

func explainAccountRule() string {
	reasons := []string{}
	for reason, rule := range explainActions {
		reasons = append(reasons, fmt.Sprintf("%s: %s", reason, rule.command))
	}
	sort.Strings(reasons)
	return "accounts_not_charged lists, for the contract and billing profile of the row, each account without a current candidate: accounts of an approved or superseded charge binding in force in the month (source charge_binding; approved bindings are evaluated before superseded ones, and a charge link of any binding of the contract and billing profile counts), of a pending binding proposal (charge_binding_proposal), " +
		"of a non-current candidate of the period (stale_candidate) and members attributed to the customer by a payer relationship on any day of the period and named by no in-force charge binding of a contract of the same customer (payer_attribution). reason is one of " +
		strings.Join([]string{explainNoLink, explainLinkPending, explainNoData, explainDataUnusable, explainNotLinked, explainNoPricing, explainNotCalculated, explainChangedCalc, explainOtherCustomer, explainUnknown}, ", ") +
		"; no_link means no charge binding names the attributed member; bound_to_other_customer means an in-force charge binding of another customer's contract names it (the other customer and contract are not named, and action is null); no_data means no normalization run of the account and period exists, data_not_usable that runs exist but none is counted, not_linked that a counted run exists (its current usability is checked by charge_link.record, not by this read); unknown when the server cannot determine the reason. data is received, not_received or unknown. " +
		"action names the fixing command (" + strings.Join(reasons, "; ") + ") and, for link_pending and not_linked, the binding as target; it is null when the viewer does not hold the command's right, and charge_binding.approve is never offered to the proposal's author. action is a hint checked at workspace scope only; trust holds and narrower grants are enforced when the command runs"
}

func billRunExplainPath() map[string]any {
	rights := []string{}
	for _, right := range closingReadRights {
		rights = append(rights, string(right))
	}
	responses := map[string]any{"200": map[string]any{"description": "schema, read_only, amount_basis, cost_rule, period, cycle, top, layers, lines (items, next, totals), excluded, unattached_charges, accounts_not_charged, evidence and bounds; when the viewer lacks view_cost on charge_candidate with the charge_evidence field (the candidate read's rule), lines, excluded, unattached_charges and evidence are omitted and withheld is permission, while top and layers stay"},
		"401": readCodes(readError(commands.Unauthenticated), string(commands.Unauthenticated)),
		"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)),
		"404": readCodes(readError(commands.UnsupportedCommand), string(commands.UnsupportedCommand)),
		"422": readCodes(readError(commands.InvalidRequest), string(commands.InvalidRequest)),
		"503": readCodes(readError(commands.DependencyUnavailable), string(commands.DependencyUnavailable), string(commands.AuthorityUnavailable))}
	responses["503"].(map[string]any)["description"] = "dependency_unavailable while the closing journal or the pricing journal is absent or has failed, or a candidate, an approval or its evidence cannot be read; an outage is never shown as approval_stale; authority_unavailable when a right cannot be decided"
	text := map[string]any{"type": "string", "pattern": "^[A-Za-z0-9._:-]{1,128}$"}
	return map[string]any{"get": map[string]any{"operationId": "bill_runs.customer_explanation", "x-admission": rights, "x-admission-rule": "any one of the listed installation rights in the session's workspace, as the bill-run detail read", "x-kind": gate.InstallationKind,
		"parameters": []any{map[string]any{"name": "period", "in": "path", "required": true, "schema": map[string]any{"type": "string", "pattern": "^[0-9]{4}-(0[1-9]|1[0-2])$"}},
			map[string]any{"name": "id", "in": "path", "required": true, "description": "the bill-run row key: the target contract, as rows[].contract of the detail read; design section 4.4's customer is this row, and the organization customer is returned in top.customer", "schema": text},
			map[string]any{"name": closingReadAfter, "in": "query", "required": false, "description": "the opaque lines.next cursor of the previous page", "schema": map[string]any{"type": "string"}}},
		"x-session": true, "x-csrf": true, "x-query": "after at most once and not empty; any other parameter and a cursor that is malformed, issued for another workspace, customer or period, or for a different set of current candidates is 422 invalid_request",
		"x-scope":         "the session's workspace only; a malformed period or id, a period without a bill run, a contract that is not a target of the period's run and another workspace's contract answer the same 404 body, which differs only in request_id",
		"x-detail-bounds": fmt.Sprintf("at most %d current candidates are listed (bounds.truncated, candidates, candidates_listed) and at most %d input lines per candidate are scanned (bounds.lines_truncated); lines page at %d items; at most %d accounts_not_charged (bounds.accounts_truncated); above %d normalization runs in the workspace the run-dependent reasons are unknown; top always covers every current candidate", explainCandidateMax, explainLineMax, explainLinePage, explainAccountMax, explainRunMax),
		"x-top":           explainTopRule, "x-row-status": billRunRowRule, "x-money": billRunMoneyRule, "x-cost-rule": billRunCostText,
		"x-layers": explainLayerRule, "x-lines": explainLineRule, "x-accounts": explainAccountRule(), "x-evidence": explainEvidenceRule,
		"responses": responses}}
}
