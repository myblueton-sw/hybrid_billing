---
type: ScreenImplementation
title: O04 Customer hub on the customer read
description: O04 customer hub built by HYB-516 (HYB-492 step S5.2) on the S5.1 customer read, with its items, deep links, states, copy status and residuals.
status: draft
ticket: HYB-516
updated: 2026-12-13
tags: [HYB-492, HYB-516, O04, customers]
sources:
  - resource: spec.md
  - resource: ../../../features/HYB-492/design.md
  - resource: ../../../features/HYB-492/s5-1.md
---

# Current implementation

The [O04 specification](spec.md) is the screen contract. [HYB-492 design](../../../features/HYB-492/design.md) sections 4.0 and 4.3 are the layout contract, and [S5.1](../../../features/HYB-492/s5-1.md) is the data contract.

- **Source.** `apps/console/src/modules/organizations/pages/customer-hub`. The existing `customers` folder is the O01 customer-setup flow and is unchanged.
- **Navigation.** The Customers section already listed O04 (`service-ia.ts`), so navigation needed no change.
- **Wiring.** Three shell files changed:
  - `live-screens.ts` selects O04 as a live service screen;
  - `ScreenBody.tsx` renders it;
  - the O04 entry of the interim registry was removed (`interim-panels.ts`, its test), and S5.2 was added to `mergedSteps`.

# Items

| Item | Behavior |
| --- | --- |
| O04:page:rights | One line under the title: what the viewer can see here, and that changes are made on the linked screens. |
| O04:action:add-customer | "Add customer" opens the O01 customer-setup flow (`#/organizations?view=customer-setup`). |
| O04:scope:period | The month picker. "Default ({month})" sends no `period`, so the server chooses. Months come from the bill-run list. A change applies at once and clears the selected row. |
| O04:scope:period-source | "Showing {month}: {reason}" from `period_source`, with the same reasons as U01. |
| O04:scope:search | A server search (`q`, name or ID) applied with Search or Enter. "Clear search" removes it. |
| O04:scope:type | "Default list ({types})", "All types", "External customer", "Group company" and "Internal unit" map to `type=` (none, `all`, `external_customer`, `group_entity`, `internal_unit`). |
| O04:scope:refresh | Reads the list again. |
| O04:list:name | The name links to the pane (1280 px and wider) or to the full page. |
| O04:list:type | Shown only when the list or its type filter mixes types (design section 3.4). |
| O04:list:accounts | "{charged} of {total} charged", plus "{n} unknown" and "more may exist" when they apply. With no accounts it reads "No accounts found". |
| O04:list:charge | The charge per currency at currency precision, with the exact decimal in the title. `charge_absent` is stated in words; "Not calculated yet" is marked "unknown, not zero". Waived amounts, `charge_partial` (not calculated, held) and withheld money are stated in words. |
| O04:list:change | The signed change per currency, or the reason (`change_absent` per currency or for the whole row). |
| O04:list:status | The row status in the open run: the B08 row statuses plus "Not in the bill run" and "No bill run". |
| O04:list:inquiries | Always "Not available yet" while `open_inquiries` is unavailable, with the reason as a tooltip. Never 0. |
| O04:list:next | A deep link per `next_action.code`; see the table below. With no action it reads "Nothing to do". |
| O04:list:paging | "{n} of {matched} shown" while `next` exists, otherwise "{n} shown; end of list". "Show more customers" appends the next page without duplicates. A stopped account scan is stated. |
| O04:list:split | At 1280 px and wider, `row=<id>` opens the customer summary pane. Its Close button returns focus to the row. |
| O04:list:stacked | At 767 px and narrower, a stacked list: name, status, charge and next action. |
| O04:detail:back | "Back to customers" keeps the month, search and type filter, and restores focus to the row. |
| O04:detail:header | The name, type and legal entity (and the parent when present). Each billing profile reads issuer → buyer → payer, with the issuance path and currency. A missing payer reads "payer not set". The header also lists the customer's currencies. |
| O04:detail:tabs | Links for Summary, Accounts, Charges, Approvals, Invoices and Inquiries (`view=`), marked with `aria-current="page"`. |
| O04:summary:money | Per currency: Charge, Cost ({basis}), Margin and Margin %, each with the change from last month and the previous amount. A margin without a recorded conversion reads "—" with "Different currencies, no recorded conversion". Waived amounts, partial charges and a non-final previous month are stated. |
| O04:summary:next | The next action, linked, or "Nothing to do for this customer in this month." |
| O04:summary:run | The bill-run status and this customer's status, then each contract's status and blockers in B08 wording, and a link to the B08 month. |
| O04:summary:contract | The contract panel (`view=contract`), one entry per contract: state, start, end, currency, billing cycle and terms (revision, components, seller-billed). Payment terms read "Not available yet" with the reason. "Open in Contracts" goes to `#/contracts?contract=<id>`. With no contract, a link starts one. |
| O04:summary:pricing | The pricing panel (`view=pricing`): the applied rule and version, rounding, cost basis, currency and layer order per calculated contract, and "Open in Rates and pricing" (B04). When `pricing` is in `omitted_sections` it reads "Pricing is not shown: it needs the cost-view right." |
| O04:accounts:table | Provider, account (name and ID), assignment intervals ("{from} to {until or now}, via {unit}") and data per month (Received, Not received or Unknown). Charged reads Yes, No or Unknown, with the reason in words. Unknown is kept distinct from No. Withheld data, truncation and a stopped scan are stated. |
| O04:charges:table | One row per month: closed tag, status, charge (or the absent reason), cost and margin. Each contract links to the B08 charge explanation `#/billing-runs/<YYYY-MM>/<contract>`. The table notes when only the 12 newest months are shown. |
| O04:approvals:table | Charge approvals of the customer's contracts: request ID, kind, status and amount. A pending request links to B09 `view=pending`; any other links to `view=decisions`, both with `approval-q=<id>`. |
| O04:invoices:interim, O04:inquiries:interim | The shared interim panel (`data-step` S7.1b and S7.3b), plus "Reason: {reason}" from the read. |
| O04:anchor:panel-keys | `view=contract` and `view=pricing` open Summary, scroll to the panel and focus it. |
| O04:state:loading, O04:state:empty, O04:state:missing, O04:state:failed, O04:state:denied, O04:state:withheld | Each state has its own sentence: loading; an empty list or no match for the search; a missing customer (another workspace's customer, a missing one and a malformed ID read the same); a failure with "unknown, not zero", retry and a technical reference; denial with a recheck; and per-section withheld sentences. |

## Next-action deep links

| Code | Link |
| --- | --- |
| `start_contract` | `#/contracts?buyer=<customer>` |
| `add_to_bill_run` | `#/closing` (U02) |
| `release_hold`, `calculate_charge`, `record_closing_approval` | `#/billing-runs/<period>?row=<contract>` |
| `request_approval` | `#/billing-runs/<period>` |
| `decide_approval` | `#/approvals?view=pending&approval-q=<approval>` |

`lang`, `service` and `review` are carried on every link.

# Verification (HYB-516)

| Check | Result |
| --- | --- |
| `npx tsc --noEmit` | PASS |
| `npm test` | PASS: 2328 tests, 2323 pass, 5 skipped, 0 fail; includes `hub-model.test.ts` (9) and `hub-render.test.tsx` (12) |
| `npm run build` | PASS |
| Rendered against live data (hb-api and hb-demo-load from this branch) | 29 captures: the list at 1440, 1024 and 390 px; the pane at 1440 px; Summary and Accounts at 1440 and 390 px, each in EN, KO and AR; EN Charges, Approvals, Invoices, `view=pricing` and a customer not in the run. No page errors, document overflow, clipped content, overlapping tiles or coloured borders. |

These are automated checks and implementer renders. They are not owner screen acceptance.

# Residuals

- **Mode labels.** MSP labels only; the mode labels come in S5.3.
- **Copy review.** KO and AR are AI drafts pending native-language and technical-writing review.
- **Design review.** No ui-designer composition review has been run for this screen yet.
- **Table at 1024 px.** The eight list columns scroll horizontally inside the table (the shared scroller with its edge fade).
- **Name lookups.** Provider and assignment-unit IDs are shown as IDs; no name lookup is wired.
- **Interim tabs.** The Invoices and Inquiries tab panels are local interim entries, not entries of the shared interim registry, because O04 has no registered shell tabs. Remove them when S7.1b and S7.3b land.
- **`request_approval` target.** This next action links to the B08 month, not a specific row, because its target is a candidate ID.
