package server

import (
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

const (
	reportQueryRule = "from, to and by are required; each parameter at most once and never empty; from and to are YYYY-MM with to not before from and at most 12 months inclusive; by is month, customer or provider; " +
		"customer is an ID; provider is an ID or the flag ~none, which lies outside the ID pattern and selects candidates with no recorded provider; after is a row cursor for the same by; any other parameter, a duplicate or a malformed value is 422 invalid_request"
	reportBoundsRule = "rows are paged at most 100 per page in sort position (sort key, id, basis; final before provisional; month ascending, customer by name then id, provider by name with not recorded last); " +
		"next is the cursor of the last row of a page that has more; after resumes at the first row strictly after the cursor position whether or not that row still exists; totals cover every row of the filtered range and are recomputed on each request, so pages read while data changes may show different totals; at most 20 snapshots per currency pair, with snapshots_truncated"
	reportScopeRule = "the session's workspace only; a customer or provider filter that names another workspace's party, or a party that does not exist, gives the same body as any filter with no match (empty rows, months without customers), differing only in request_id and as_of"
	reportMoneyRule = "figures come from recorded charge candidates; exact decimal text, never binary fractions, never summed across currencies; no current FX rate is read and cost is never converted. " +
		"margin groups by currency (rating currency), cost_basis, kind (sale for an external_invoice, chargeback for an internal_chargeback, unknown when no path is recorded, from the candidate's recorded billing profile) and path (resale, direct or unknown, from the recorded policy path): charge, cost (absent when an input line is in another currency), margin = charge - cost only for kind sale and path resale; " +
		"absent_reason in order issuance_path_unknown, not_a_sale, not_resale, " + billRunMarginAbsent + "; margin_percent = margin / charge x 100 half-even to 2 decimals only when charge > 0, else percent_absent_reason charge_not_positive with margin kept. " +
		"billed is keyed by the recorded billing-profile currency: converted (recorded FX totals), not_converted (rated totals of unconverted candidates in that currency) and total; billed_record_inconsistent when an unconverted candidate's rating currency differs, billing_currency_not_recorded when no profile currency is recorded. " +
		"One inconsistent FX candidate omits the amounts of that billing currency's whole billed entry (absent_reason fx_record_inconsistent) and of the whole currency pair entry; nothing is partly summed. " +
		"The FX group's source, exact and exact_fee values are fractions that may read num/den: they are compared through big.Rat only and never summed or returned; source_total sums the candidates' rated totals"
	reportFXRule = "fx is keyed by source_currency and billing currency for converted candidates: billed = at_quoted + spread + fee exactly, where spread sums round(amount x sales rate) - round(amount x quoted rate) per line; rounding_amount and rounding_fee are the line rounding differences, already included in billed, never added again. " +
		"A candidate counts only when its FX binding and result are both present, there is exactly one group in the recorded billing currency that differs from the rating currency, the line count matches the rated charges, every line is converted with total = amount + fee, the line sums equal the group amounts and fees, group total = amounts + fees = the recorded total, and the group source equals the rated total; else fx_record_inconsistent. A line without a quoted-rate amount gives spread_not_recorded"
	reportMonthsRule = "months lists every month of the range in ascending order: final (a closed run whose close record matches its digest; counts exactly the candidates the close record approved, by id and digest), provisional (an open run or a pending close; the current candidates of every row except waived rows, as in bill-run totals), " +
		"no_bill_run (no cycle; never a zero) and unavailable with reason candidates_not_retained (a closed run whose recorded candidates are not all held with the same digest; the month is never partly summed) or close_record_inconsistent. " +
		"customers counts distinct customers with counted candidates under the filters and is omitted at zero; waived_customers counts waived customers (from the close record for final months, live for provisional months); waived_live is the live waived charge per currency for provisional months only; final months carry no waived amounts; both are omitted under a provider filter. Final and provisional figures are never summed"
)

func reportReadPaths() map[string]any {
	rights := []string{}
	for _, right := range closingReadRights {
		rights = append(rights, string(right))
	}
	id := map[string]any{"type": "string", "pattern": "^[A-Za-z0-9._:-]{1,128}$"}
	month := map[string]any{"type": "string", "pattern": "^[0-9]{4}-(0[1-9]|1[0-2])$"}
	params := []any{
		map[string]any{"name": reportParamFrom, "in": "query", "required": true, "schema": month},
		map[string]any{"name": reportParamTo, "in": "query", "required": true, "schema": month},
		map[string]any{"name": reportParamBy, "in": "query", "required": true, "schema": map[string]any{"type": "string", "enum": []string{reportByMonth, reportByCustomer, reportByProvider}}},
		map[string]any{"name": reportParamCustomer, "in": "query", "required": false, "schema": id},
		map[string]any{"name": reportParamProvider, "in": "query", "required": false, "schema": map[string]any{"type": "string", "pattern": "^([A-Za-z0-9._:-]{1,128}|~none)$"}},
		map[string]any{"name": reportParamAfter, "in": "query", "required": false, "schema": map[string]any{"type": "string", "pattern": reportCursorForm.String()}},
	}
	responses := map[string]any{"200": map[string]any{"description": "schema, read_only, amount_basis, cost_rule, by, from, to, as_of, months (period, state, reason, customers, waived_customers, waived_live), rows (cursor, basis, month or customer and customer_name or provider and provider_recorded, figures), totals (final, provisional) and next; figures hold candidates, margin, billed and fx"},
		"401": readCodes(readError(commands.Unauthenticated), string(commands.Unauthenticated)),
		"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)),
		"422": readCodes(readError(commands.InvalidRequest), string(commands.InvalidRequest)),
		"503": readCodes(readError(commands.DependencyUnavailable), string(commands.DependencyUnavailable), string(commands.AuthorityUnavailable))}
	responses["503"].(map[string]any)["description"] = "dependency_unavailable while the closing journal is absent or has failed, or a cycle, close record or candidate cannot be read; authority_unavailable"
	return map[string]any{reportPath: map[string]any{"get": map[string]any{"operationId": "reports.margin", "x-admission": rights, "x-admission-rule": "any one of the listed installation rights in the session's workspace", "x-kind": gate.InstallationKind,
		"parameters": params, "x-session": true, "x-csrf": true, "x-query": reportQueryRule, "x-detail-bounds": reportBoundsRule, "x-scope": reportScopeRule,
		"x-money": reportMoneyRule, "x-fx": reportFXRule, "x-months": reportMonthsRule,
		"x-amount-rule": strings.Join([]string{billRunAmountRule, billRunCostRule}, ", "), "x-cost-rule": billRunCostText, "responses": responses}}}
}
