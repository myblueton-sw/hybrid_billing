---
type: Review Report
title: HYB-490 independent whole-console review of meaning and usefulness
description: Independent review of all 50 console screens on main 41c46dfe with the HYB-489 multi-cloud demo data, answering whether the console is meaningfully improved as a billing product or only restyled, with per-screen verdicts, persona task results, a scorecard against twelve external billing product patterns and a ranked change list.
status: stable
tags: [HYB-490, console, review, usability, billing, information-architecture]
---

# Scope

[HYB-490](https://linear.app/myblueton/issue/HYB-490) records the owner's request of 2026-12-11 for an external review of every screen: has the console become meaningful, or only restyled? The review is read-only and is not owner screen acceptance.

- Target: main 41c46dfe after HYB-488 steps 1 to 7 and HYB-489, with the synthetic multi-cloud demo data loaded (AWS, Microsoft Azure, Google Cloud, VMware vSphere; 4 customers, 9 accounts, 2026-10 to 2027-01, 3,169 rows, 4 pending charges).
- Evidence: 537 full-page captures of 50 screens and 227 tab views (EN and KO at 1440, EN at 390, AR for 5 screens), taken read-only with mutating requests blocked.
- Reviewers, none of whom wrote HYB-488 or HYB-489:
  - a visual and information-design review by the ui-designer role;
  - persona task walkthroughs with click counts, including a live read-only click-through;
  - external product research on AWS Billing Conductor, Azure and Google partner billing, CloudHealth, Vantage, Stripe Billing, Chargebee, Zuora, m3ter, Metronome, Orb and Lago, using vendor documentation only.
- Limits:
  - Administrator role only. The demo has no member account.
  - No write actions, so nothing after an approval was checked.
  - 13 screens were judged from capture notes only.
  - No earlier renders were compared, so regressions were not assessed.

# Verdict

The console is restyled consistently, and meaningful for cost and data collection. It is not yet meaningful as a billing product.

- **The visual system holds:** neutral borders, no accent strips, consistent tabs and type.
- **Real data now reaches** the overview, the cost screens and the ingest screens. Real charge candidates and approval requests exist.
- **None of the money-out screens is meaningful:**
  - Invoices, the billing run list, balances and credits, billing application history, reports, billing findings, My work and the customer portal are all empty, not connected or denied.
- **Coverage of tab views:** 149 of 227 (66%) show not connected, denied, error or empty. Only 34 show data with no warning.
- **Persona jobs:** none of the four can be completed end to end.
- **External scorecard:** 0 pass, 5 partial and 7 fail.

The owner's original observation, that nobody can tell where billing happens, is still true of the rendered product.

# Per-screen verdicts

Verdicts from the visual review, at EN 1440. Screen IDs follow `apps/console/src/modules/*/screens.json`.

| Verdict | Screens |
|---|---|
| Meaningful | SIGNIN, M01, M03 (dense), O01, O03 (no money shown), P01 to P04, S01 (2 connections against 4 providers), S03 (clipped column), S06 (separate fixture), U01 (as a cost view only) |
| Cosmetic: restyled, but purpose or information unclear | B01, B03, B04, B05, B06, B08, B09, O02, P05, S02, S04, U02 |
| Empty, not connected or denied | A01, B02, B07, B10, B11, C01 to C03, I01 to I04, L01 to L03, M04, P06, P07, R01, U03, U04 |
| Broken rendering | S05, plus text collisions in S04 and P05 |
| Partial | M02, M05, R02 |

Notable details:
- **B08, Billing runs.** The runs tab is not connected. The four real demo charges sit on the seventh tab, beneath a 403 panel, with unformatted amounts.
- **B09, Approvals.** The queue counts 33, but only 4 are actually pending. Rows lead with 64-character hash IDs and show no customer or amount; the period reads "Not provided by source".
- **U01, Billing overview.** A good cost overview, but it shows no charges, no margin, no bill-run status and no actions needed.
- **U02, Closing.** Shows 1,200 placeholder contracts, only for 2026-09 and 2026-10, unrelated to the demo customers.
- **B02, VM history.** Says there is no VM history source, while vSphere data is loaded.

# Persona tasks

| Job | Result | Main blockers |
|---|---|---|
| Billing operator closes 2027-01 | Not completable | Completeness only from file names. Charges are per account, and only 4 of 9 accounts are charged. Cost, charge and margin never appear together. Closing offers only other periods. |
| Finance approver decides | Decision possible, not informed | The list mixes 29 non-pending sample items. No amount, customer, period or month-over-month change. No link to the charge. About 9 clicks. |
| Customer inquiry explains a charge | Not completable | 30 "markup" lines and 117 inputs, joinable only by hash. Rule and rate are hidden. Pricing setup returns 403 to the administrator. Inquiries, credits and portal are not connected. |
| Administrator onboards a cloud account | Partly completable | Connect a cloud is clear. A second, mock onboarding flow competes with it. There is no on-premises or AI source type. The account-to-customer map shows 6 sample accounts, not the 9 real ones. |

# External pattern scorecard

| # | Pattern, as seen in the external products | Result |
|---|---|---|
| 1 | Home shows this period's money and what needs action | Fail |
| 2 | Billing nouns form the top navigation | Partial |
| 3 | One bill run per period, with named statuses | Fail |
| 4 | A review state before commit, with bulk approval | Partial |
| 5 | Locked after approval; corrections by credit or reissue | Fail (not connected) |
| 6 | A grace window for late usage | Fail |
| 7 | Cost, charge and margin as three named figures | Fail |
| 8 | Customer-facing view kept apart from provider-billable view | Partial |
| 9 | The customer page is the hub | Fail |
| 10 | Every invoice line traces to usage and rule | Partial (by hash only) |
| 11 | The pricing layer order is stated | Fail |
| 12 | Idle and shared cost are explicit | Partial |

# Structural problems

1. **No period or customer backbone.** Screens follow pipeline stage and evidence type, not "January 2027 for customer X".
2. **Real data and placeholders mixed.** Sample fixtures (1,200 closing targets, 29 approvals, 6 accounts, other periods) sit beside the demo data with no visual difference.
3. **Unconnected screens.** Two-thirds of tab views are unconnected, and they appear in the navigation at the same level as working ones.
4. **IDs instead of meaning.** Hash IDs lead rows, "Not provided by source" fills fields, and amounts show six decimals in KPIs.
5. **Inconsistent chrome and permissions.**
   - The demo banner permanently says "Reload the screen to see it".
   - The header badge alternates between "Sample data" and "Not connected".
   - The administrator gets 403 on pricing setup and charge capture.
   - Menu labels differ from page titles, and "Billing inquiries" duplicates the "Balances and credits" route.

# Ranked changes

1. **A billing-month page as the bill run.**
   - A status flow from Open to Calculated, In review, Approved and Closed.
   - One row per customer with accounts covered against expected, cost, charge, margin, blockers and approval state.
   - It replaces the B08 placeholder and the Charges tab.
2. **A home page that shows this month's money and actions needed,** such as "4 approvals waiting" and "5 accounts with usage but no charge". The cost explorer moves under Costs.
3. **A customer page** with accounts, contract, pricing rule, monthly charges with change, approvals, invoices and inquiries.
4. **A charge explanation table** with account, service, quantity, unit cost, cost, rule and rate, charge, and a link to the source row. Cost, charge and margin sit at the top.
5. **An approval inbox fit for deciding.**
   - Only real pending items.
   - Customer, period, amount and change columns.
   - A link to the charge.
   - Bulk approval within the four-eyes rule.
6. **The applied pricing rule and its order** (base, markup or discount, FX, rounding) shown on the charge. Resolve the administrator's 403s. Move the browser-draft calculators out of the main navigation.
7. **A completeness grid** of accounts by month, with on-premises and AI source types and one onboarding flow.
8. **Unconnected screens behind one "not available in this build" page.** Navigation grouped around billing objects: Overview, Customers, Pricing, Billing, Costs, Data collection, Reports, Administration.
9. **Coherent demo data:**
   - closing cycles for the demo months;
   - accounts assigned to demo customers;
   - charges for all nine accounts;
   - fixtures separated from the demo data or visibly labelled;
   - the banner and badge corrected.
10. **People-readable formatting.** Money at currency precision, with exact source precision on request; names first and IDs second. Fix the overlapping and clipped tables in S03, S04, S05 and P05.

# Owner decisions needed

- **Primary persona:** confirm whether the MSP billing operator is the primary persona, with enterprise chargeback as a mode. Changes 1 to 3 and 8 depend on it.
- **Navigation:** confirm the billing-centred navigation restructure, keeping screen IDs and routes.
- **Unconnected screens:** decide whether they are hidden or kept visible in demo builds.
