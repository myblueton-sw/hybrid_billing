package server

import (
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

const (
	settlementPeriodRule = "period=YYYY-MM at most once; any other parameter, a repeat, an empty or malformed period is 422 invalid_request. Without period the read uses the oldest bill-run period whose close is not recorded as closed (" + settlementFromOpenRun +
		"), else the newest bill-run period (" + settlementFromNewest + "), else the server clock's UTC month (" + settlementFromClock + "); period_source names which. A period without a bill run answers 200 with bill_run.status " + billRunNoRun + " and money.state " + settlementMoneyNoRun
	settlementMoneyText = "money uses charge_after_adjustments for both periods. adjustment_blocked in state, previous_state or change_absent_reason suppresses affected totals and comparisons. Otherwise money repeats the adjusted bill-run read for the period (x-money of /bill-runs/{period}): charge per currency and margin per currency and cost_basis from the same run totals, waived reported separately, held rows kept. " +
		"Each charge row adds previous_charge from the previous period's run and change = charge - previous_charge with change_percent = change / previous_charge x 100 rounded half-even to 2 decimals; " +
		"change_absent_reason is " + settlementNoPrevious + ", " + settlementNotInCurrent + " or " + settlementNotInPrevious + " when change is absent without a blocked adjustment; " +
		"change_percent_absent_reason is " + settlementPreviousZero + " when change is present but previous_charge is zero, so change_percent is absent. " +
		"Each margin row carries current and previous (the bill-run margin objects or null) and charge_change, cost_change and margin_change; margin changes are absent with " + settlementMarginNotBoth + " when either side has no margin. " +
		"customers, customers_not_calculated, customers_held and customers_waived are the run's counts next to the money; a customer that is not calculated contributes no charge and is never shown as a zero amount. " +
		"money.state is " + settlementMoneyNoRun + " with empty lists when the period has no bill run; previous_state says the same for the previous period. All amounts are exact decimal text and never summed across currencies"
	settlementRunText = "bill_run is the period's run status, counts per row status and ready (approved + waived + invoiced, for \"3 of 4 approved\"), approvals_pending, close_ready, close_refusal and blockers, all from the bill-run read; " +
		"previous gives the previous period's status, customers and counts (null counts without a run)"
	settlementActionsText = "actions lists, in this order, one entry per U01 actions-needed row: " + settlementApprovals + ", " + settlementAccountsNoCharge + ", " + settlementNotCalculated + ", " + settlementReconciliations + ", " +
		settlementInquiries + ", " + settlementNotIssued + ", " + settlementCloseDeadline + ", " + settlementDataNotReceived + ". Each has kind, state, count, target (screen and filters for the console deep link) and act (rights that can act, never a person). " +
		"state ok carries a count (0 is a real zero); state unavailable carries reason " + settlementNotWired + ", " + settlementDependency + ", " + settlementAuthority + ", " + settlementScanLimit + " or " + settlementNoCloseStage + " and no count; " +
		"state not_applicable carries reason " + settlementNoRun + " or " + settlementRunClosed + " and no count. An entry whose source the viewer may not read is omitted, never zero or unavailable. " +
		settlementApprovals + ": pending financial charge approvals of the workspace that the viewer may decide (approve on charge_approval, not the requester or author), shown with view on approval_review to a viewer who holds approve on charge_approval (the approval check against the viewer as author answers self_approval_denied); omitted for a viewer who can never approve; " +
		settlementNotCalculated + ": the run's not_calculated count; " + settlementReconciliations + ": open, not superseded reconciliation runs of the workspace, shown with any reconciliation right, at most 10000 runs scanned; " +
		settlementCloseDeadline + ": count is whole days from the server clock to the approve stage's current due (rounded up; 0 or less when due), with due_at and past_due; " +
		settlementAccountsNoCharge + ", " + settlementInquiries + " and " + settlementNotIssued + " and " + settlementDataNotReceived + " are " + settlementNotWired + " until their sources are wired; " +
		settlementNotIssued + " is shown with view_cost on the issuance draft evidence and " + settlementDataNotReceived + " with view on focus_data rows"
	settlementDuesText = "due_dates is the workspace's receivables aging at the read (not per period), per currency: not_due, due_today, overdue (the sum of overdue_buckets 1_30, 31_60, 61_90 and 91_plus), unknown (payment status unknown because the confirmation is stale) and replaced, " +
		"each with count, amount, stale_count and stale_amount, plus count and total. unknown is never added to not_due or overdue. due_dates is omitted without view_cost on the issuance terms evidence, and has state unavailable with a reason when the receivables source is absent or fails"
)

func settlementReadPaths() map[string]any {
	rights := []string{}
	for _, right := range closingReadRights {
		rights = append(rights, string(right))
	}
	period := map[string]any{"name": settlementPeriodParam, "in": "query", "required": false, "schema": map[string]any{"type": "string", "pattern": "^[0-9]{4}-(0[1-9]|1[0-2])$"}}
	responses := map[string]any{"200": map[string]any{"description": "schema, read_only, period, period_source, as_of, money, bill_run, actions and due_dates"},
		"401": readCodes(readError(commands.Unauthenticated), string(commands.Unauthenticated)),
		"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)),
		"422": readCodes(readError(commands.InvalidRequest), string(commands.InvalidRequest)),
		"503": readCodes(readError(commands.DependencyUnavailable), string(commands.DependencyUnavailable), string(commands.AuthorityUnavailable))}
	responses["503"].(map[string]any)["description"] = "dependency_unavailable only when the money cannot be computed: the closing journal is absent or has failed, or a candidate, an approval or its evidence of the period or the previous period cannot be read; authority_unavailable. A failing optional action or due-date source makes only that entry unavailable"
	return map[string]any{settlementSummaryDocPath: map[string]any{"get": map[string]any{"operationId": "settlement.summary", "x-admission": rights,
		"x-admission-rule": "any one of the listed installation rights in the session's workspace, as the bill-run read", "x-kind": gate.InstallationKind, "parameters": []any{period},
		"x-session": true, "x-csrf": true, "x-query": settlementPeriodRule,
		"x-scope":       "the session's workspace only; no parameter names a workspace, and another workspace's runs, approvals, reconciliations and receivables never contribute",
		"x-money":       settlementMoneyText,
		"x-bill-run":    settlementRunText,
		"x-actions":     settlementActionsText,
		"x-due-dates":   settlementDuesText,
		"x-amount-rule": strings.Join([]string{releasedChargeBasis, billRunCostRule}, ", "),
		"x-cost-rule":   billRunCostText,
		"x-bounds":      "two bill-run summaries (the period and the previous period) under the bill-run read's bounds; the default period scans the workspace's cycles once",
		"responses":     responses}}}
}
