package server

import (
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

const (
	billRunRowRule = "row status, first match wins: held (an item of any stage is held; held names the first held stage in stage order and its hold reason); waived (the approve item is waived through an approved waiver); " +
		"invoiced (the issue item is done); approved (every current candidate has an approved charge approval that passes the current-evidence check; the blocker closing_approval_not_recorded while the approve item is still open, so closing.item_complete is due); in_review (every current candidate is approved or has a pending request, at least one pending); " +
		"calculated (a current candidate without a pending or current approved request; a rejected request adds the blocker approval_rejected, and an approved request that no longer passes the current-evidence check, or that a new approval policy superseded after approval, adds approval_stale); not_calculated (no current candidate; a non-current candidate of the contract, billing profile and period adds the blocker changed_after_calculation)"
	billRunRunRule = "run status: closed when the close record is closed, whatever later facts say; open with the blocker no_customers_in_scope when the cycle has no target; otherwise the lowest rank over the rows " +
		"(0 not_calculated or held: open; 1 calculated; 2 in_review; 3 approved, waived or invoiced: approved). A pending close does not change the status. counts always lists every row status. " +
		"A closed run marks a row changed_after_close when its current candidates differ from the close snapshot, and the following period's run carries the blocker late_usage_after_close naming the closed period. " +
		"close_ready and close_refusal evaluate the bill_run.close_propose snapshot rule at the read (no_customers, customer_held, waiver_pending, not_ready; run_closed after close)"
	billRunMoneyRule = "a current candidate is a candidate of the target contract under the contract's billing profile whose binding period is the run period and that the live rule keeps (not on a retired FX snapshot, not under a revoked or ended policy). " +
		"charge sums the current candidates' rating_total per currency as exact decimal text. margin groups by currency and cost_basis: charge, cost, margin = charge - cost and margin_percent = margin / charge x 100 rounded half-even to 2 decimals (absent when charge is zero or margin is absent); " +
		"the run's charge and margin cover every row except waived rows, which are reported separately as waived (charge per currency); held rows stay in the totals because they are still to be billed; " +
		"when a candidate's input lines are not all in its rating currency the group has no cost or margin and absent_reason " + billRunMarginAbsent + ". Amounts are never summed across currencies, no current FX rate is used, " +
		"and converted_total, converted_currency and fx_snapshot repeat only a conversion the candidate recorded. Run totals come from the same snapshot as the rows, under one lock"
)

const billRunCostText = "cost_rule " + billRunCostRule + ": cost is the sum of every input line cost the candidate recorded, on the candidate's cost basis and in its rating currency, including lines the rating excluded or did not sell; it is the cost the charge was calculated from, not a live FOCUS read (provisional root decision, owner to confirm)"

func billRunReadPaths() map[string]any {
	text := map[string]any{"type": "string", "pattern": "^[A-Za-z0-9._:-]{1,128}$"}
	after := map[string]any{"name": closingReadAfter, "in": "query", "required": false, "schema": text}
	rights := []string{}
	for _, right := range closingReadRights {
		rights = append(rights, string(right))
	}
	entry := func(operation, description, bounds string, params []any) map[string]any {
		responses := map[string]any{"200": map[string]any{"description": description},
			"401": readCodes(readError(commands.Unauthenticated), string(commands.Unauthenticated)),
			"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)),
			"404": readCodes(readError(commands.UnsupportedCommand), string(commands.UnsupportedCommand)),
			"422": readCodes(readError(commands.InvalidRequest), string(commands.InvalidRequest)),
			"503": readCodes(readError(commands.DependencyUnavailable), string(commands.DependencyUnavailable), string(commands.AuthorityUnavailable))}
		responses["503"].(map[string]any)["description"] = "dependency_unavailable while the closing journal is absent or has failed, or a candidate, an approval or its evidence cannot be read (for example the pricing journal has failed); an outage is never shown as approval_stale; authority_unavailable"
		return map[string]any{"get": map[string]any{"operationId": operation, "x-admission": rights, "x-admission-rule": "any one of the listed installation rights in the session's workspace", "x-kind": gate.InstallationKind,
			"parameters": params, "x-session": true, "x-csrf": true, "x-query": "after at most once and not empty; any other parameter is 422 invalid_request", "x-detail-bounds": bounds,
			"x-scope":       "the session's workspace only; another workspace's period, a missing period and a malformed period answer the same 404 body as the closing cycle read, which differs only in request_id",
			"x-row-status":  billRunRowRule,
			"x-run-status":  billRunRunRule,
			"x-money":       billRunMoneyRule,
			"x-close":       "close is null without a close record, else the closing read's close (state pending or closed, proposer, proposed_at, approver, approved_at, digest, customers)",
			"x-amount-rule": strings.Join([]string{billRunAmountRule, billRunCostRule}, ", "),
			"x-cost-rule":   billRunCostText,
			"responses":     responses}}
	}
	summary := "period, cycle, status, customers, counts per row status, charge, charge_after_adjustments, adjustment_blocked, margin, waived, approvals_pending (current candidates with a pending request), blockers (code and, for late_usage_after_close, period), close_ready, close_refusal, close and stage_dues"
	return map[string]any{
		"/bill-runs": entry("bill_runs.list", "runs: one summary per bill-run cycle of the workspace, newest period first: "+summary,
			"pages of at most 24 runs; next names the last period of a page that has more, and after=next returns the following page; an after that names no period is 422 invalid_request",
			[]any{after}),
		"/bill-runs/{period}": entry("bill_runs.detail", "run: the period's summary; rows: one row per target contract with contract, contract_name, customer, billing_profile, status, held, blockers, closing_items (stage, state, waiver_pending), "+
			"candidates (id, digest, optional self_issue for the contract issuance configuration, optional adjustment_locked when the charge is reserved, optional rate_base with amount, scale, mode and bundle for a single non-fee posting, rating_total, currency, cost_basis, cost, approval_state approved, pending or none, approval, rejected_request, converted_total, converted_currency, fx_snapshot), adjustments, charge, charge_after_adjustments in billed currencies, adjustment_blocked and margin on adjusted charges where cost is comparable",
			"rows are paged by contract: at most 100 rows per page in contract order; the run summary always covers every row; next names the last contract of a page that has more, and after=next returns the following page; an after that names no contract is 422 invalid_request",
			[]any{map[string]any{"name": "period", "in": "path", "required": true, "schema": map[string]any{"type": "string", "pattern": "^[0-9]{4}-(0[1-9]|1[0-2])$"}}, after}),
	}
}
