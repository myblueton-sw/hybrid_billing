---
type: ScreenImplementation
title: R01 Reports on the margin report read
description: R01 reports built by HYB-535 (HYB-492 step S9.3) on GET /api/v1/reports/margin, with its items, states, copy status and residuals.
status: draft
ticket: HYB-535
updated: 2026-12-13
tags: [HYB-492, HYB-535, R01, reports, margin, fx]
sources:
  - resource: ../../../features/HYB-492/s9-3-design.md
  - resource: ../../../features/HYB-492/design.md
---

# Current implementation

The [S9.3 design](../../../features/HYB-492/s9-3-design.md) is the screen and data contract. Section 7 covers the screen and section 5 covers the read.

- **Source.** The screen lives in `apps/console/src/modules/analytics/pages/reports`, with `Live.tsx` as the live screen. The earlier `Screen.tsx` placeholder stays for audiences other than the administrator, because `app/screen-groups/finance.tsx` still imports it.
- **Reads.**
  - `GET /api/v1/reports/margin`, through `api.ts`. Up to 10 pages are followed.
  - `GET /api/v1/bill-runs`, for the default range.
  - `GET /api/v1/customers` (first page), for the customer options.
  - A `by=provider` read of the same range, for the provider options.
- **Wiring.**
  - `live-screens.ts` selects R01 for the administrator and keeps it out of the generic remaining screens.
  - `ScreenBody.tsx` renders the live screen.
  - The R01 interim entry was removed (`interim-panels.ts` and its test).
  - `purposes.ts` states the new purpose in each mode.

# Items

| Item | Behavior |
| --- | --- |
| R01:page:heading | "Cost, charge and margin". The menu label and title stay "Reports". |
| R01:scope:from, R01:scope:to | Month inputs.<br>- **Default:** the six months ending at the newest bill-run period, or at the current month when there is no bill run.<br>- **Long ranges:** a range over 12 months is shortened to end at To, with a status line saying so.<br>- **Changes** apply at once and clear the selected row. |
| R01:scope:customer | "All customers", or one customer from the customer list.<br>- When the list has more pages, a Customer ID field accepts a typed ID, with "{n} shown; more may exist".<br>- The noun follows the mode: Customer, Department or Group company. |
| R01:scope:provider | "All providers", the providers found in the range, and "Provider not recorded" (`~none`) when such rows exist. |
| R01:notice | "Final months come from the close record. Open months are provisional and shown apart. Currencies are never added together."<br>"About this data" holds the cost rule, the charge rule, the amount basis, the cost rule ID and the read time. |
| R01:tabs | In-screen tabs: By month, By customer and By provider (the noun follows the mode).<br>- `summary` and `rows` land on By month.<br>- `comparison`, `views` and `exports` land on By month with "Not part of this report yet".<br>- `payment-terms` lands on By month with a pointer to Home, "Due dates and overdue".<br>- `recognition` lands on By month with a pointer to Bill runs. |
| R01:totals:final, R01:totals:provisional | A totals strip with one container per basis, headed "Final" or "Provisional · can still change", with the number of calculations. A block with no calculations is not shown.<br>- **Lines:** one per currency, with Cost ({basis}), Charge (rated), Margin, Margin % and Billed total. Figures 20/28 strong tabular; labels 12/16 strong muted.<br>- **Waived (live):** provisional live waived amounts appear as one line in the Provisional container. |
| R01:table:margin | One container. Final and Provisional row groups, each opened by a full-width header row that replaces a Basis column.<br>- **Columns:** Name (link to the detail) · Currency · Cost (cost basis in the cell, "Basis not recorded" when unknown) · Charge (rated) · Margin · Margin %.<br>- **Chargeback rows** label the charge "Charged back (rated)".<br>- **Margin hidden:** when no group in scope has a margin, the margin columns and totals figures are hidden and the text begins "Margin: Not applicable." |
| R01:table:fx | One container with the same row groups. Columns follow the identity: Name · Currencies · Converted at quoted rate · Spread · FX fee · Billed total. One sub-row per currency pair, plus one per billing currency with unconverted charges.<br>- **Under the table:** "Cost FX: Not applicable. Cost is not converted." and a note that line rounding (included) and the FX equation are in the details of each row.<br>- **No converted charges:** "No converted charges in this scope." |
| R01:months | One ordered "Months" list for every month of the range, in words only: "YYYY-MM · state · n customers · n waived", or the state with its absent reason ("No bill run for {month}. Not calculated; this is not a zero.", "cannot be rebuilt", "does not match its digest"). |
| R01:detail:drill | The row name links the detail; the link carries screen-reader text "details, {basis}".<br>- **Layout:** a 24rem side pane at 1280 px and wider; below that the detail replaces the tables.<br>- **Close details** shows at every width. Opening moves focus to the detail heading; closing returns focus to the row link.<br>- **Links:** the other two dimensions, filtered to the row. |
| R01:detail:fx | Per currency pair, on the basis of the row: the equation "Converted at quoted rate + Spread + FX fee = Billed total", line rounding (included) with "Already inside the billed total; never added again.", the rated total in the source currency, "Cost FX: Not applicable. Cost is not converted.", and the snapshots in an "Evidence" disclosure. |
| R01:detail:run | A month row links its bill run (`#/billing-runs/<YYYY-MM>`) with "Contract-level detail is on the bill run for that month." A row with conversions links "FX records › Converted charges" (`#/exchange-rates?view=records&fx=charges`), noting that opening it needs the installation-administrator right. |
| R01:state:loading, failed, denied | **Loading:** a status line.<br>**Failure:** "Amounts are unknown, not zero." with Try again and the technical reference.<br>**Denied and signed out:** the shared states. |
| R01:state:empty | "No calculated charges match these filters." No zeros are drawn. |

Money cells use the shared `Amount` component.
- **Display:** currency precision, rounded half-even for display. "Show exact value" appears only when the display is rounded.
- **Recorded zeros** are marked as verified.
- **Meaning label:** the amount meaning is not shown anywhere in R01; the basis headings and column headers state it. Provisional amounts carry no "planned" meaning.
- **Narrow screens:** columns scroll horizontally inside their block, so the page itself does not scroll sideways at 1024 px.

# Copy status

EN, KO and AR live in `reports/copy.ts`.
- **Modes:** only the party nouns and the run noun change by mode.
- **Glossary:** the new terms are in the product glossary section "R01 reports (HYB-535)".
- **Review:** KO and AR are AI drafts pending TW and native-language review.
- **Arabic:** amounts and IDs are LTR-isolated.

# Residuals

- **Accepted alternative to design §7.1 item 6.** Months without figures are not table rows. One ordered "Months" list states every month in words, as accepted by the HYB-535 screen review (R6).
- **Screen acceptance.** The owner has not yet performed screen and browser acceptance.
- **Server residuals.** The design's residuals R1 to R12 (section 11) apply, for example closed months becoming unavailable after a restart (R1) and the B08 signed percent (R11).
