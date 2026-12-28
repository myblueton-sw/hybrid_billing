package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

const (
	customerTypeRule = "type is external_customer (a legal entity that buys on an active external_invoice billing profile), group_entity (any other legal entity) or internal_unit; it comes from the data, never from the operating profile. " +
		"Without type= the default follows the workspace profile: msp and an unset profile list external_customer, single_enterprise lists internal_unit, group lists all; type=external_customer, group_entity, internal_unit or all overrides it"
	customerPeriodRule = "period is the query's period (period_source query), else the oldest bill-run period whose close is not closed (oldest_open_run), else the newest bill-run period (newest_run), else the current UTC month (server_clock); the same rule and values as the settlement summary"
	customerMoneyRule  = "a customer's bill-run rows are the rows of the period's cycle whose contract names the customer (contract revision 1 customer, as the bill-run read). charge and margin are built as the bill-run run totals are: they cover every row except waived rows, whose charge is reported separately as waived per currency; held rows stay in the totals. " +
		"The amount_basis is charge_after_adjustments. charge_absent and change_absent may be adjustment_blocked when the adjusted amount is unavailable. Exact decimal text per currency and cost basis, identical to the bill-run row for a customer with one billed contract and to the run's adjusted charge, margin and waived when the run holds only this customer. charge_partial lists not_calculated when some of the customer's rows have no charge yet, and held when a held row's charge is included but not final; either way the sum is never read as the full, final charge; previous_partial does the same for the previous period. " +
		"previous and change appear per currency (and cost basis) present in both periods; otherwise the entry carries change_absent not_in_previous_period, or an entry with previous only carries not_in_current_period (margin bases only in the previous period are not listed); when every row of the customer in that period is waived the reason is waived instead; the top-level change_absent is no_previous_run, not_in_previous_run or previous_not_calculated when no comparison is possible. " +
		"charge_absent no_bill_run or not_in_run when the period has no row for the customer, not_calculated when its rows have no current candidate (never a zero charge), and waived when every row is waived (the amount is in waived). The Charges rows use the same rule. status is the bill-run row status of lowest rank (held before not_calculated), not_in_run or no_bill_run"
	customerAccountRule = "accounts are hierarchy members (not parties) whose target, or the target's hierarchy chain and legal entity at the interval start, is the customer, plus accounts of the customer's current or stale candidates and of its charge links in the period. " +
		"charged is yes when a current candidate of the customer's contracts carries the account; otherwise no or unknown with charged_reason not_attributed_in_period, candidate_account_not_recorded (unknown), changed_after_calculation, charge_links_unavailable (unknown), linked_not_calculated or no_charge_link. " +
		"data per period is received (a closed normalization run for the account and period standing counted or candidate), unknown (another live run, or the runs cannot be read) or not_received; it is omitted without a normalization right. The normalization effective view is never called"
)

func customerReadPath(detail bool) map[string]any {
	text := map[string]any{"type": "string", "maxLength": orgSearchBytes}
	period := map[string]any{"name": "period", "in": "query", "required": false, "schema": map[string]any{"type": "string", "pattern": "^[0-9]{4}-(0[1-9]|1[0-2])$"}}
	params := []any{period}
	operation, description, bounds := "customers.detail",
		"profile; period, period_source; customer (id, name, type, party_kind, parent, legal_entity, billing_profiles issuer, buyer, payer, path, currency, state; currencies); summary (run, status, contracts, charge, margin with change, waived, charge_partial, previous_partial, next_action); "+
			"contracts (state, start, end, currency, cycle, latest terms, payment_terms unavailable); pricing (per current candidate: policy, version, mode, pricing_record, template, layers in rating match order sku, service, contract, group, default); "+
			"accounts; charges (one row per bill-run period: status, run_closed, charge, margin, waived, charge_partial); approvals (id, kind, status, amount); invoices and inquiries state unavailable",
		"accounts at most 100 per customer from a hierarchy scan of at most 2000 timelines (accounts.truncated and account_scan.stopped report a cut); charges at most the 12 newest bill-run periods (charges.truncated)"
	if !detail {
		params = append(params, map[string]any{"name": "q", "in": "query", "required": false, "schema": text}, map[string]any{"name": "type", "in": "query", "required": false, "schema": map[string]any{"type": "string", "enum": []string{customerExternal, customerGroup, customerInternal, customerAll}}},
			map[string]any{"name": "after", "in": "query", "required": false, "schema": map[string]any{"type": "string"}})
		operation, description, bounds = "customers.list",
			"profile; period, period_source; run (cycle, status) or null; types, type_source; matched; customers (id, name, type, parent, legal_entity, accounts charged, total, unknown, truncated; charge with previous and change; waived; charge_partial; status; open_inquiries state unavailable; next_action code and target or null); next",
			"at most 50 customers per page ordered by name then id; next is an opaque cursor bound to the workspace, period, q and type; a cursor for another query is 422 invalid_request; parties above 500 answer 503"
	} else {
		params = append(params, map[string]any{"name": "id", "in": "path", "required": true, "schema": map[string]any{"type": "string"}})
	}
	responses := map[string]any{"200": map[string]any{"description": description},
		"401": readCodes(readError(commands.Unauthenticated), string(commands.Unauthenticated)),
		"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)),
		"404": readCodes(readError(commands.UnsupportedCommand), string(commands.UnsupportedCommand)),
		"422": readCodes(readError(commands.InvalidRequest), string(commands.InvalidRequest)),
		"503": readCodes(readError(commands.DependencyUnavailable), string(commands.DependencyUnavailable), string(commands.AuthorityUnavailable))}
	return map[string]any{"get": map[string]any{"operationId": operation, "x-admission": []string{string(gate.AdministerInstallation)}, "x-admission-rule": "the organizations read's admission", "x-kind": gate.InstallationKind,
		"parameters": params, "x-session": true, "x-csrf": true, "x-query": "each listed parameter at most once; any other parameter is 422 invalid_request", "x-detail-bounds": bounds,
		"x-scope":           "the session's workspace only; another workspace's customer and a missing customer answer the same 404 body, which differs only in request_id",
		"x-sections":        "omitted_sections lists money (closing read rights: summary, charge, status, next_action, accounts, charges), account_data (normalization rights), pricing (view_cost on pricing evidence) and approvals (approval view) when the viewer lacks the right; an omitted section is absent, never zero. Line-level cost is not part of this read",
		"x-session-profile": "GET /session carries workspace_profile (msp, single_enterprise, group, or null when the workspace profile is unset, unknown or unreadable), read from the organizations registry for the session workspace; the console uses MSP labels for null",
		"x-type":            customerTypeRule, "x-period": customerPeriodRule, "x-money": customerMoneyRule, "x-accounts": customerAccountRule, "x-row-status": billRunRowRule, "x-cost-rule": billRunCostText,
		"responses": responses}}
}
