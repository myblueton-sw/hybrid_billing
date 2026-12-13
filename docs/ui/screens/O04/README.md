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
| O04:page:intro | One page description line: what the viewer can see here, and that each change opens on its own screen. The detail page has no intro and no "Add customer". |
| O04:action:add-customer | "Add customer" opens the O01 customer-setup flow (`#/organizations?view=customer-setup`). |
| O04:scope:period | The month picker. "Default ({month})" sends no `period`, so the server chooses. Months come from the bill-run list. A change applies at once and clears the selected row. |
| O04:scope:period-source | "Showing {month}: {reason}" from `period_source`, with the same reasons as U01. |
| O04:scope:search | A server search (`q`, name or ID) applied with Search or Enter. "Clear search" removes it. |
| O04:scope:type | "Default list ({types})", "All types", "External customer", "Group company" and "Internal unit" map to `type=` (none, `all`, `external_customer`, `group_entity`, `internal_unit`). |
| O04:scope:refresh | Reads the list again. |
| O04:list:name | The first, sticky column, at most 12rem with an ellipsis and the full name in the title. It links to the pane (1280 px and wider) or to the full page. |
| O04:list:type | Shown only when the list or its type filter mixes types (design section 3.4). |
| O04:list:accounts | "{charged} of {total} charged" on one line, plus "{n} unknown" and "more may exist" when they apply. With no accounts it reads "No accounts found". |
| O04:list:charge | The charge per currency at currency precision; "—" (with the reason for screen readers and as a tooltip) when the status badge already says the customer is not in the run or there is no run; with the exact decimal in the title. `charge_absent` is stated in words; "Not calculated yet" is marked "unknown, not zero". Waived amounts and `charge_partial` (not calculated, held) are stated in words. Withheld money and accounts read "Not shown", with the reason as a tooltip, for screen readers and in one note under the table. |
| O04:list:change | The signed change per currency, or the reason (`change_absent` per currency or for the whole row). |
| O04:list:status | The row status in the open run: the B08 row statuses plus "Not in the bill run" and "No bill run". |
| O04:list:inquiries-note | The Open inquiries column is hidden until step S7; one note above the table says inquiries are not connected in this build. Never 0. |
| O04:list:order | Column order: Name, (Type), Status, Next action (at least 12rem, not wrapped inside a phrase), Charge, Accounts, Change. From 768 to 1279 px and while the pane is open, Change is dropped. Rows that need action come first (release hold, calculate, decide approval, request approval, record closing approval, add to the bill run, start a contract), then by name. The order is client-side within the loaded rows because the read has no server sort; while more pages exist a note says so. |
| O04:list:next | A deep link per `next_action.code`; see the table below. With no action it reads "Nothing to do". |
| O04:list:paging | "{n} of {matched} shown" while `next` exists, otherwise "{n} shown; end of list". "Show more customers" appends the next page without duplicates. A stopped account scan is stated. |
| O04:list:split | At 1280 px and wider, `row=<id>` opens the customer summary pane. Its Close button returns focus to the row. |
| O04:list:stacked | At 767 px and narrower, a stacked list: name, status, charge and next action. The Accounts, Charges and Approvals tabs also render as stacked items. |
| O04:detail:back | The breadcrumb "Customers / {name}"; Customers keeps the month, search and type filter, and focus returns to the row. |
| O04:detail:header | The H1 is the customer name with this customer's run status badge and a type tag; the next action is a secondary button at the end of the header row. Below it, the legal entity (and the parent when present). Each billing profile reads issuer → buyer → payer, with the issuance path and currency. A missing payer reads "payer not set". The header also lists the customer's currencies. |
| O04:detail:tabs | Links for Summary, Accounts, Charges, Approvals, Invoices and Inquiries (`view=`), marked with `aria-current="page"`. When the strip overflows, the shared tab edge fade marks the hidden side and the selected tab is scrolled into view. |
| O04:summary:money | Per currency: Charge, Cost ({basis}), Margin and Margin %, each with the change from last month and the previous amount. A margin without a recorded conversion reads "—" with "Different currencies, no recorded conversion". Waived amounts, partial charges and a non-final previous month are stated. |
| O04:summary:next | In the pane only: the next action, linked, or "Nothing to do for this customer in this month." On the full page it is the header button. |
| O04:summary:run | The bill-run status and this customer's status, then a contract table (status and blockers in B08 wording) only when there is more than one contract or a blocker, and a link to the B08 month. The pane shows each contract as one line. The pane shows only the header facts, Money, Next action and Bill run. |
| O04:summary:contract | The contract panel (`view=contract`, full page only), one entry per contract: state, start, end, currency, billing cycle and terms (revision, components, seller-billed). Payment terms read "Not available yet" with the reason. "Open in Contracts" goes to `#/contracts?contract=<id>`. With no contract, a link starts one. |
| O04:summary:pricing | The pricing panel (`view=pricing`, full page only): the applied rule and version, rounding, cost basis, currency and layer order per calculated contract, and "Open in Rates and pricing" (B04). When `pricing` is in `omitted_sections` it reads "Pricing is not shown: it needs the cost-view right." |
| O04:accounts:table | Account (name and ID), provider (from the assignment when known, otherwise "Not recorded"), assignment intervals ("{from} to {until or now}, via {unit}") and data per month (Received, Not received or Unknown). Charged reads Yes, No or Unknown, with the reason in words. Unknown is kept distinct from No. Withheld data, truncation and a stopped scan are stated. |
| O04:charges:table | One row per month: closed tag, status, charge (or the absent reason), cost and margin. Each contract links to the B08 charge explanation `#/billing-runs/<YYYY-MM>/<contract>`. The table notes when only the 12 newest months are shown. |
| O04:approvals:table | Charge approvals of the customer's contracts: request ID, kind, "Approval status" as a badge, and amount. A pending request links to B09 `view=pending`; any other links to `view=decisions`, both with `approval-q=<id>`. |
| O04:invoices:interim, O04:inquiries:interim | The shared interim panel (`data-step` S7.1b and S7.3b), plus "Reason: {reason}" from the read. |
| O04:anchor:panel-keys | `view=contract` and `view=pricing` open Summary, scroll to the panel below the sticky top bar (`scroll-margin-block-start` of the top bar height plus 16 px) and focus it with a visible focus ring. |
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
| `npm test` | PASS: 2332 tests, 2327 pass, 5 skipped, 0 fail; includes `hub-model.test.ts` (10) and `hub-render.test.tsx` (15) |
| `npm run build` | PASS |
| Rendered against live data (hb-api and hb-demo-load from this branch), correction pass | 19 captures: the list at 1024 px and with the pane at 1440 px, and the detail header at 1440 and 390 px, in EN, KO and AR; Accounts at 390 px in EN and AR; the pricing anchor at 1440 px and the contract anchor at 390 px (panel top 64 px, below the 48 px top bar); a state fixture (list, Summary and Accounts) with waived, partial, a non-empty change, unknown accounts and withheld money. Name, Status and Next action are inside the table viewport in every list capture. No page errors, document overflow, clipped content, overlapping items or coloured borders. |
| Re-render, third correction pass | EN state fixture list at 1440 px: Name 12rem, Charge notes wrap at 12rem, Change wraps inside its column; the table equals the scroller width (1092 px), so Change fits and no scroll hint shows. KO list at 1024 px: the table overflows (a 784 px table in a 676 px scroller), and the shared scroll hint shows. The shared DataTable now also counts cell content that overflows the scroller, not only the table width. |
| Re-render, second correction pass | 6 captures: the list at 1024 px in KO and AR (all rows 40 px; the table keeps the sum of its column widths, 67rem, and scrolls), the EN state fixture list at 1440 px (Change fits inside the table viewport), the KO detail header at 390 px (tab fade on the overflowing end) and EN Approvals at 1440 px. Same checks, no findings. |

These are automated checks and implementer renders. They are not owner screen acceptance.

# Residuals

- **Mode labels.** MSP labels only; the mode labels come in S5.3.
- **Copy review.** KO and AR are AI drafts pending native-language and technical-writing review.
- **Design review.** No ui-designer composition review has been run for this screen yet.
- **Table at 1024 px.** Name, Status and Next action are visible without sideways scroll; Charge and Accounts scroll inside the table (the shared scroller with its edge fade).
- **KO `in_review` label.** B08 uses "승인 대기" for `in_review` (`runs-copy.ts`), so O04 keeps it for consistency instead of "검토 중". Changing it is a B08 and glossary decision.
- **Server `next_action` for ended contracts (not fixed here).** `customerNextOf` (`apps/api/server/customersmoney.go`) returns `add_to_bill_run` whenever the customer has any contract, including contracts that ended before the period. South Trading (both contracts ended in 2026) therefore reads "Add to the 2027-01 bill run", which cannot succeed; `start_contract` would be the useful action. The console maps the code as the server sends it. A server follow-up is needed.
- **Needs-action order with paging.** The read has no server sort, so the order applies to the loaded rows; a note says so while more pages exist.
- **Name lookups.** Provider and assignment-unit IDs are shown as IDs; no name lookup is wired.
- **Interim tabs.** The Invoices and Inquiries tab panels are local interim entries, not entries of the shared interim registry, because O04 has no registered shell tabs. Remove them when S7.1b and S7.3b land.
- **`request_approval` target.** This next action links to the B08 month, not a specific row, because its target is a candidate ID.
