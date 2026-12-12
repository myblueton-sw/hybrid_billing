---
type: Screen Specification
title: B08 Bill runs
description: The monthly bill-run list and month page on live reads, with per-customer status, blockers and next actions, run figures per currency and the four-eyes close.
status: draft
ticket: HYB-502
updated: 2026-12-12
tags: [HYB-492, HYB-502, B08, bill-run, closing, console]
sources:
  - resource: ../../../features/HYB-492/design.md
  - resource: ../../terminology/product-glossary.md
  - resource: ../../../design-system.md
---

# B08 Bill runs

## Purpose and roles

The billing operator settles one month for every customer of the workspace: sees which customers are ready, what blocks the others and what to do next, then closes the month with a second person. This implements HYB-492 step S2.3 (design sections 4.0, 4.1, 4.1.1 and 4.1.2).

Readers: anyone with the bill-run read. Proposing and withdrawing a close need the closing-operator right; approving it needs the close-approval right and a different person than the proposer. Recording a customer's approval in closing needs the closing-operator right.

## Routes and legacy keys

| Address | Lands on |
| --- | --- |
| `#/billing-runs`, `?view=runs` | List view |
| `#/billing-runs/<YYYY-MM>` | Month page for that period |
| `#/billing-runs/<YYYY-MM>?row=<contract>` | Month page with that customer selected |
| `#/billing-runs?view=<inputs, trace, comparison, validation, recognition>` | Newest month with "Month details" open at that section; the list with the disclosure when no month exists |
| `#/billing-runs/<other object>` (for example `RUN-0001`) | List with a notice; a section key still opens that section in the newest month |
| `?view=charges` | Charge capture (unchanged; not part of this screen) |

Language (`lang`) and service mode (`service`) carry over on every link. The month page has no tab strip.

## Data sources

- `GET /api/v1/bill-runs` (24 months per page, `?after=` continues) and `GET /api/v1/bill-runs/{period}` (100 customers per page). Envelope schema 1, `amount_basis` `rated_candidate_total`, `cost_rule` `candidate_input_cost`. The client refuses an envelope whose counts do not add up to the customer count, whose readiness and refusal disagree, whose closed status disagrees with the close record, or whose absent margin carries a cost.
- Customer display names: best effort from the organizations hierarchy read; the contract name and ID are shown when no name is available.
- Close commands through `POST /api/v1/commands/{id}` on target `bill-run-<YYYY-MM>`: `bill_run.close_propose`, `bill_run.close_approve` (fixed `digest` from the read), `bill_run.close_withdraw`, and `closing.item_complete` (fixed `contract`, `stage` `approve`, `approval`). Each uses the shared command panel: rationale, confirmation, step-up.

## Regions and reading order

### Screen header

Page title and purpose from the shell, then one rights line and the "Show exact amounts" switch. Amounts round half-even to the currency's digits on the exact decimal text; the switch shows the recorded value.

### List view

One row per month, newest first. Columns: Month (link), Status, Approved or waived ("n of total"; the list read has no per-row blockers, so it cannot count ready-to-close customers), Charge per currency, Margin with percent, Approvals pending, Approval due. "Invoiced n of total" appears only when a listed month is closed. The count line says "N shown; end of list" or "N shown; more may exist", with "Show older months". No month: "No bill runs yet", stating that this is not a zero amount, with a link to Closing, where bill runs are opened.

### Month page

1. **Header.** "All bill runs" link, "Bill run for <month>", run status badge, read time, and the stepper Open, Calculated, In review, Approved, Closed with the current step in bold and `aria-current="step"`.
2. **Month summary.** Charge per currency; cost and margin per currency and cost basis, with percent, or "Not available" and the reason; waived amounts kept apart from the charge; approvals pending with a link to Approvals; "Ready to close: n of total" (Approved with no blocker, Waived or Invoiced); customers by status with all seven counts always shown; month blockers (changed or late usage after close); the amount-basis note.
3. **Customers in this bill run.** Columns: Customer (name and contract), Status, Charge and margin (charge, then one line "Margin amount · percent"), Blockers. Blockers say what still stops the close for every row that is not ready to close (server blocker, hold, "Waiting for a decision", "Calculated: request approval", "Not calculated"); "None" appears only for ready rows. Contract, cost and approval details never become table columns. The table uses the full width until a customer is selected.
4. **Customer details.** Opens on selection, with "Hide details" (at 1280 px and wider) or the "Back to <month>" link (below). The selected customer: next step with one action, charge, contract, billing profile, customer ID, cost and margin table, calculations with approval state, closing steps, evidence disclosure.
5. **Close the month.** The four-eyes line, then by phase:
   - No proposal: "Propose close", blocked with the read's `close_refusal` in words. For a hold the held customers are named and linked to their rows; for not ready the customers that are not ready are named (first five, then a count).
   - Proposed: who proposed, when and for how many customers. The proposer sees "Approve close" blocked with the self-approval reason and may withdraw; anyone else may approve and sees "Withdraw" blocked with the not-requester reason.
   - Closed: who proposed and approved and when, then "Closed months cannot be reopened. Correct with a credit or reissue." with links to Invoices and Credits and inquiries. No action buttons.
6. **Month details.** Collapsed disclosure with the source panels (Inputs, Rule trace, Source comparison, Pre-billing checks, Recognition), mounted only when open.

## Row status, blockers and next action

| Read value | Shown as | Next action |
| --- | --- | --- |
| `held` | On hold at <step>. Reason: <reason> | Release or waive this customer in Closing |
| `closing_approval_not_recorded` | The charge is approved, but the approval is not yet recorded in closing. | Record approval in closing (`closing.item_complete` with the approved request) |
| `approval_stale` | The approval no longer matches the current charge or approval policy. | Request approval again (Approvals history) |
| `approval_rejected` | The approval request was rejected. | Review the rejection in Approvals |
| `changed_after_calculation` | Inputs changed after the charge was calculated. | Recalculate in Charge capture |
| `changed_after_close`, `late_usage_after_close` (month) | The charge changed, or usage arrived, after that month closed. | Correct with a credit or reissue |
| `in_review` without a blocker | Waiting for a decision | Decide the request in Approvals |
| `calculated` without a request | Calculated | Request approval |
| `not_calculated` | No current calculation for this month. | Calculate in Charge capture |

## States

Loading (skeleton), signed out, denied (with recheck), missing month ("No bill run for <month>"), read failure with the request ID and retry, empty list, empty month, load more with failure retry. Command refusals show the reason in words and keep the panel open; `evidence_stale` and `run_closed` end the panel and reload.

## Responsive rules

- 1280 px and wider: the table takes the full width; selecting a customer opens the detail pane beside it (3:2).
- Below 1280 px: one column; a selected customer opens a full-page detail with "Back to <month>", and focus returns to the row link.
- Below 640 px container width: table rows stack; amounts stay LTR and grouped.
- The page uses the full content width; containers use the standard surface, border and radius tokens. No coloured edge strips.

## External references adopted

AWS Billing and Cost Management bills page (month list with status, then per-service detail) and Azure Cost Management invoice view (month selector, per-subscription rows, details pane). Adopted: month list first, one-month page with summary tiles, side detail pane at desktop width, plain-language status.

## Verification record (HYB-502)

- `npx tsc --noEmit`, `npm test` and `npm run build` in `apps/console`; model, parser, redirect and render tests in `runs-model.test.ts` and `render.test.tsx`.
- Rendered EN, KO and AR at 1440, 1024 and 390 against a local API with the demo load, a calendar, two cycles and a hold; then approvals recorded, a waiver, a proposal by one administrator and the approval by a second through the screen. Checked: no horizontal overflow, no tab strip, no border of 3 px or more. This is not owner screen acceptance.

## Residuals and read-contract gaps

- Deferred: the Accounts and Change columns of design section 4.1 (until the read provides accounts charged and the previous month's approved charge); "Open full page" and the `#/billing-runs/<YYYY-MM>/<customer>` route (S4.7); "Open next month's run" (Closing opens runs today); "Calculate missing charges"; "Request approval for calculated customers"; a resizable pane.
- The read has no viewer rights (the rights line is generic), no revision for `expected_revision` (borrowed from the normalization read), no accounts-charged count and no previous-month change (hence the deferred columns), no per-row blockers in the list read (the list counts Approved or waived, not ready to close), no customer display name and no as-of time (the client read time is shown).
- KO and AR copy are drafts pending native review.
