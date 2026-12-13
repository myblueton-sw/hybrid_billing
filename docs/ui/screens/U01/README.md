---
type: ScreenImplementation
title: U01 Home on the settlement summary
description: U01 Home rebuilt by HYB-512 (HYB-492 step S3.2) as one scrolling page over the settlement summary read, with its items, deep links, legacy keys, removed FOCUS blocks, copy status and residuals.
status: draft
ticket: HYB-512
updated: 2026-12-13
tags: [HYB-492, HYB-512, U01, home, settlement]
sources:
  - resource: spec.md
  - resource: ../../../features/HYB-492/design.md
  - resource: ../../../features/HYB-492/s3-1.md
  - resource: ../S04/README.md
---

# Current implementation

The [U01 specification](spec.md) remains the planning contract. [HYB-492 design](../../../features/HYB-492/design.md) section 4.2 is the layout contract, and [S3.1](../../../features/HYB-492/s3-1.md) is the data contract. Route `/home`; source `apps/console/src/modules/operations/pages/overview`.

U01 is one scrolling page with in-page anchors and no tab strip. It reads three things, all session-bound:

- `GET /api/v1/settlement/summary[?period=]` for the scope, money, bill run, actions and due dates;
- `GET /api/v1/history?limit=5` for recent changes;
- `GET /api/v1/bill-runs` (first page) only to list months in the month picker.

The summary read decides the default month. A refused summary read is a whole-page denial. A refused history read only replaces the Recent changes list with a sentence, and a failed bill-run list leaves the picker with the summary's month.

# Items

| Item | Behavior |
| --- | --- |
| U01:scope:period | Month picker. "Default: {month}" sends no `period`, so the server chooses; another month sets `period=YYYY-MM` and drops `view`. A change applies at once. |
| U01:scope:period-source | "Showing {month}: {reason}" from `period_source`: Oldest open month, Newest bill run (every month is closed), Current month (no bill run yet) or Chosen month. One muted sentence states the scope: all customers, and currencies are never added together. Month picker, "Showing …", the note and Refresh (at the inline end) share one row when the width allows. |
| U01:heading:settlement | "Settlement for {month}" with "As of {time}" from `as_of`. Months and times are isolated left to right and use a non-breaking hyphen, so a date never wraps. |
| U01:nav:anchors | Links to each shown section, on the heading's line when the width allows. Each link's address is a routable `view` key; activating it scrolls, focuses the section heading and replaces the address without a reload. |
| U01:money:figures | Per currency: Charge, Cost ({basis}), Margin and Margin %. Amounts at currency precision, with the exact decimal in the title. A margin row without a recorded conversion reads "Not available" with "Different currencies, no recorded conversion". A currency not charged this month reads "Not charged this month", never zero. |
| U01:money:change | Change against the previous month from `change`, `change_percent`, `cost_change` and `margin_change`, signed. Margin % shows the previous month's percentage. An absent change states its reason (`no_previous_bill_run`, `not_in_current_period`, `not_in_previous_period`, `margin_absent`, `previous_charge_zero`); when every figure of a currency has the same reason, it is stated once under the currency. The console does no money arithmetic. |
| U01:money:tiles | Four tiles in a row when the currency block is at least 52rem wide, otherwise two. Tile figures are start-aligned, an accepted exception to right-aligned numbers: each tile holds one figure, not a column to compare. |
| U01:money:counts | Customers in the bill run, and the not calculated, on hold and waived counts when non-zero; waived amounts are listed apart. Not calculated carries "unknown, not zero". |
| U01:bill-run:stepper | Run status, "{n} of {total} approved or waived" (`ready`), approvals pending, the B08 stepper, close readiness or refusal, and blockers. |
| U01:bill-run:previous | Previous month's status, with "Invoiced {n} of {total}" when closed. |
| U01:bill-run:link | "Open the {month} bill run" to B08 month; with no bill run, a link to U02 Closing. |
| U01:actions:list | Items with a count above zero first, then the close deadline, then items with nothing to do and those that do not apply, each group in served order. Every row links to its target: a count, the deadline with days left and its due time (or "passed on {date}"), a "nothing to do" sentence, or "Does not apply: …". Items the server omits are absent. |
| U01:actions:unavailable | `unavailable` items close the list in a muted group headed "Not counted yet": one compact row each, the item name linking to its target and the reason in words, never a count. |
| U01:actions:who | A meta line "Who can act: …" from `act`, or "Who can act: not defined yet". Not shown for approvals waiting for the viewer, which are already assigned to them. |
| U01:actions:see-all | "See all actions needed" to U04 (`/billing-findings`). |
| U01:due-dates:buckets | Shown only when `due_dates` is present. Per currency: Not yet due, Due today, Overdue (with 1–30, 31–60, 61–90 and 91+ day buckets) and Payment unknown, each with amount and document count. Payment unknown is kept apart from overdue. `unavailable` states its reason; no currencies states that nothing is recorded, not a zero balance. |
| U01:changes:recent | The five newest history entries: action, object group and name, time and person, each linking to R02 entry detail; "See all history" to R02. An action without an R02 label reads "Change in {group}"; the command ID stays in R02 entry detail. |
| U01:link:cost-explorer | One sentence linking S04 `view=overview` (Cost explorer). |
| U01:anchor:legacy-keys | `view=settlement` → Money, `tasks` → Actions needed, `payment-terms` → Due dates and overdue, `changes` → Recent changes, `bill-run` → Bill run. The page scrolls to the anchor after the read and focuses its heading. If the section is not shown (due dates omitted), the page stays at the top. |
| U01:layout:mobile-order | Below 768 px the sections are in the order Actions needed, Money, Bill run, then Due dates and Recent changes. The DOM order changes too, so the focus order matches. From 1280 px a 12-column grid puts Actions needed in columns 1–7 and Bill run in 8–12, with Due dates under Bill run; the DOM order stays Money, Bill run, Actions needed. The shell's tab strip is hidden for U01. |
| U01:state:loading, U01:state:failed, U01:state:denied, U01:state:no-bill-run | Loading sentence; failure with "unknown, not zero", retry and technical reference; whole-page denial with recheck; a month without a bill run says so instead of zero amounts. |

## Deep links

`target.screen` and `target.filters` become console addresses (`home-model.ts`, `targetHref`). `lang`, `service` and `review` are carried.

| Screen | Address | Filters |
| --- | --- | --- |
| B09 | `#/approvals` | `view`; `kind` becomes `approval-kind`; `assignee=me` is dropped because B09 has no assignee filter (S3.1 residual) |
| B08 | `#/billing-runs/{period}` | `status` and `blocker` are passed on; B08 does not filter by them yet |
| S06 | `#/reconciliation` | `state=open` is passed on; S06 does not read it yet |
| B11 | `#/credits-cases` | `view=cases`; `state` is passed on and not read yet |
| I01, S03 | `#/invoices`, `#/imports` | passed as served |
| U02 | `#/closing` | `cycle`, which U02 reads |

# Removed

- The remaining FOCUS blocks named in the [S04 handoff](../S04/README.md): the FOCUS scope bar, the cost summary, the selected scope facts and the collected source details. S04 Cost explorer owns that data; U01 keeps one link to it.
- `focus.css` keeps only `.focus-exact` and `.focus-sum-none`, which S04's `Sum` still uses; every other rule, including the `focus-table` and `focus-accounts` rules, is removed.
- The fixture-based legacy U01 components that `Screen.tsx` no longer imported (`Lifecycle.tsx`, `WorkSummary.tsx`, `ScopeFilters.tsx`, `OrgPicker.tsx`, `Paging.tsx`, `model.ts`, `closing-filter.ts`, `organization-scope.ts`, `copy.ts`), their test `model.test.ts` and `overview.css`. They used generated A/B/C organizations. Git history keeps them.
- The U01 tab strip is hidden from `home.css` (`.planning-app:has(.u01-home) .planning-tabs`), because the shell (`App.tsx`) was outside this step's files.

# Copy

English follows the glossary section "U01 Home (HYB-492 step S3.2)". Korean and Arabic are AI drafts pending technical-writing and native-language review. Months, times and amounts are isolated left to right in Arabic.

# Verification

- `npx tsc --noEmit`, `npm test` and `npm run build` in `apps/console`. New tests: `home-model.test.ts` (parser, deep links, legacy keys, month links, action lines) and `home-render.test.tsx` (money, bill run, actions, due dates, recent changes, no bill run, mobile order, scope bar, three locales).
- Rendered against a live `hb-api` built from this branch with `hb-demo-load`, signed in as admin, in EN, KO and AR at 390, 1024 and 1440 px. No page error, no horizontal document overflow, no element overflow and no coloured border were measured; the tab strip is hidden. Legacy keys `tasks` and `changes` scrolled to and focused their headings. The demo admin is not shown due dates, so that section and `payment-terms` were checked only in the render tests.
- Correction pass after the independent screen review: re-rendered in EN, KO and AR at 390, 1024 and 1440 px, and R02 at 1440 px in EN showing the closing labels. No page error, document overflow, section clipping or coloured border was measured, and the tab strip is hidden.
- This is not owner screen acceptance. Per-screen review remains pending.

# Residuals

- The shell's FOCUS data-source wording for U01 in `App.tsx` is outside this step.
- B08 `status`/`blocker`, S06 `state` and B11 `state` filters are forward contracts; the destinations open unfiltered. B09 `assignee=me` is dropped until B09 accepts it. The S06 count-to-list parity check from S3.1 is open.
- The demo principals (admin, admin2, admin3) are not shown due dates, so the due-date table was not rendered live; it is covered by render tests only.
- Mode-specific labels (Charged back, Departments) are S5.3; U01 uses the MSP labels of design section 3.2.
