---
type: Screen Specification
title: B05 Exchange rates and rounding on live FX
description: The converted-charges view of B05 FX records for FOCUS v10 charges converted by pricing_policy.capture, with the rated and billed totals as separate figures, spread, fee and rounding shown separately, the FX refusal reasons including source_currency_mixed, and the reads it uses.
status: draft
ticket: HYB-533
updated: 2026-12-13
tags: [HYB-492, HYB-533, B05, fx, conversion, console]
sources:
  - resource: ../../../features/HYB-492/design.md
  - resource: ../../../features/HYB-492/s6-4a-design.md
  - resource: ../../terminology/product-glossary.md
  - resource: ../../../design-system.md
  - resource: ../../../../apps/api/server/candidateread.go
  - resource: ../../../../apps/api/server/billrunexplain.go
  - resource: ../../../../apps/api/server/fxdocument.go
  - resource: ../../../../apps/api/server/candidatecapture.go
---

# B05 Exchange rates and rounding on live FX

## Purpose and roles

The MSP's billing or pricing owner checks how charges in another currency were converted for billing: which charges converted, the rated and billed totals, the rate that applied, and the spread, fee and rounding of each conversion. When a charge did not convert, the reader learns why and what to do next.

Enterprise (chargeback) and group workspaces use the same screen. Only the nouns change: "Customer" becomes "Department" or "Group company", "Billed" becomes "Charged back" in an enterprise workspace, and the bill-run link names "Chargeback runs" there.

Reads need the installation administrator rights the FX records already require, the charge-candidate read (`view_cost`) and the bill-run read. The view changes nothing; calculation happens in Bill runs, Charges, and rates, policies and snapshots are changed in the other FX records views, each under four-eyes.

## Owner decisions applied

| Decision | Source | On this screen |
| --- | --- | --- |
| Q1 spread, fee and rounding are separate | `s6-4a-design.md:390`, `:413` | Three parts, each with its own heading and figures; nothing is netted |
| Q2 prices stay in the source currency and are converted at billing | `s6-4a-design.md:391`, `:414` | The view's lead sentence; step 1 says to link cost data before proposing the policy |
| Q8 rated and billed totals are separate labelled figures | `s6-4a-design.md:397`, `:415` | List columns "Rated (source currency)" and "Billed (billing currency)"; detail figures "Rated USD" and "Billed KRW", each with its currency and meaning; never summed |

## Routes

| Address | Lands on |
| --- | --- |
| `#/exchange-rates?view=records&fx=charges` | Converted charges |
| `#/exchange-rates?view=records&fx=policies` and `fx=snapshots` | Rate policies and Rate snapshots, linked from the steps and from the approval-history tab |
| `#/exchange-rates?view=approvals` | Browser review tab; links to the live approvals |

## Data sources

| Read | Fields used | Server evidence |
| --- | --- | --- |
| `GET /api/v1/charge-candidates` | `records[].id`, `customer`, `from`, `to`, `rating_total`, `currency`, `converted_total`, `converted_currency`, `fx_snapshot` | `apps/api/server/candidateread.go:16-31`, `:344-346`; route `boundary.go:112` |
| `GET /api/v1/fx/snapshots/{id}` | `state`, `entries[]` (need, policy, version, date used, quoted rate, spread, sales rate, fee, quantum, amount mode) | existing FX records read |
| `GET /api/v1/bill-runs/{period}/customers/{contract}` | `layers[].candidate`, `layers[].fx` (`source_currency`, `source_total`, `currency`, `amounts`, `amount_difference`, `fees`, `fee_difference`, `total`, `rate`) | `apps/api/server/billrunexplain.go:45-51`, `:156`; `fxdocument.go:69-96` |

- A candidate is listed as converted only when `converted_total` is a decimal string and `converted_currency` and `fx_snapshot` are present. Others are counted as "billed in the currency they were rated in".
- The period and contract of the bill-run read come from the applied snapshot entry's conversion request (`need.date`, `need.contract`); the entry is the single billing rate for the candidate's customer and currency pair.
- The bill-run read answers `unsupported_command` when no bill run of that month includes the contract. The screen then says the fee and rounding amounts appear once the month's bill run lists the charge.
- No current rate is read or applied. Every figure is the recorded one.

The screen issues no command. The capture command it explains is `pricing_policy.capture`; its refusal reasons come from `captureReasons` (`apps/api/server/candidatecapture.go:29-32`) and the mixed-currency mapping in `pricingpolicycommands.go`.

## Regions and reading order

1. **Lead.** Prices stay in the source currency; the rated and billed totals are two figures, never added.
2. **How a charge is converted.** Four steps: link the cost data before proposing the pricing policy (Pricing rules, Billing setup); record and approve a rate policy (Rate policies); prepare and release a snapshot (Rate snapshots); calculate the charge (Bill runs, Charges).
3. **When a charge is not converted.** One entry per reason, with its title, its reason code (LTR) and the next step:
   - `source_currency_mixed`: the cost data linked to the pricing scope for the period is in more than one currency; give each currency its own pricing scope, link its cost data and propose a policy there.
   - No released snapshot holds the conversion. The server's reason `fx_snapshot_not_released` travels with `evidence_stale`, which keeps no reason field (`modules/commands/execute.go:407-421`), so the screen shows the code `evidence_stale`.
   - `fx_snapshot_ambiguous`, `fx_line_held` and `unapproved_feed_rate`, each `prerequisite_failed` with its declared reason (`apps/api/server/fxcapture.go:142`, `:155`, `:209`).
4. **Charges converted with a released snapshot.** Table, seven columns: Charge candidate, Customer, Charge period, Rated (source currency), Billed (billing currency), Snapshot, Details. Pages of 50.
5. **Detail** of the opened charge:
   - Two totals, kept apart: Rated with the source currency and its meaning; Billed with the billing currency and its meaning.
   - Applied rate: snapshot state, policy and version, rate date used, conversion request.
   - Spread, fee and rounding: three parts. Spread: quoted rate, spread as recorded in the policy, sales rate, and a note that the spread amount is not recorded on its own. FX fee: fee rate and fees as the sum of lines. Rounding: amount rounding mode and increment, and the line rounding differences of converted amounts and of fees.

## States

| State | Shown |
| --- | --- |
| Loading | "Loading…" |
| No converted charge | Empty sentence pointing to the steps; the unconverted count when there are unconverted candidates |
| Read refused or failed | The FX records problem text, the code, and Try again; a denial switches the screen to its denied state |
| Snapshot unreadable | The problem text in the rate area; the two totals are still shown |
| Several or no matching rate in the snapshot | A status or alert sentence to open the snapshot; fee and rounding amounts read "Not shown" |
| No bill run, charge not listed, or no recorded conversion | A sentence saying why the fee and rounding amounts are missing; no recorded conversion is an alert telling the reader not to rely on the billed total |

## Money

Decimal strings only, shown through the shared `Amount` of the bill-run screens (`apps/console/src/modules/calculation/pages/billing-runs/RunParts.tsx:21`) with `exact`, so the recorded value is shown in full with grouping and its currency. No sum, difference or conversion is computed in the console.

## Responsive rules

- Full content width, neutral dividers, no coloured borders or edge strips.
- The list has two amount columns sized by the colgroup; at 1024 px the seven columns fit, and the table scrolls inside its wrapper when narrower.
- The two totals and the three parts sit in auto-fit columns and stack on narrow screens.
- Arabic is RTL; identifiers, codes, rates and amounts are isolated LTR.

## External references

The reference pattern is the separation of pricing currency and billing currency in public cloud billing:

- the FinOps Open Cost and Usage Specification (FOCUS), which carries `BillingCurrency` and `PricingCurrency` as separate columns;
- Microsoft Azure Cost Management exports, which carry cost in the pricing currency and in the billing currency with the exchange rate used;
- AWS billing in a payment currency other than USD, where the invoice shows the USD amount and the converted amount with the rate.

Adopted: the source (pricing) amount and the billed amount are shown side by side with their own currencies, and the rate that linked them is shown. Rejected: a single merged total. These sources were not re-fetched in this session; they are cited from the published documentation known to the author and need a fresh read before owner screen review.

## Verification record (HYB-533)

**Logic tests** (`npx tsc --noEmit`, `npm test` and `npm run build` in `apps/console`):

- `fx-records/api.test.ts`: the candidate list and bill-run reads, a converted v10 candidate listed rather than refused, the recorded conversion members, malformed members dropped;
- `fx-records/model.test.ts`: rated and billed as two figures, spread, fee and rounding as three parts, every FX refusal reason with its own explanation, pages of 50;
- `fx-records/render.test.tsx`: rated and billed labels with their currencies in EN, KO and AR, the three parts with recorded amounts, missing amounts explained rather than zero, the mixed-currency explanation and no v10 refusal wording, seven list columns, mode nouns, and the detail loader.

**Rendered check.** Not run. No browser rendering at 1440, 1024 or 390 px was performed in this step. This is not owner screen acceptance.

## Residuals

- **R1 capture-panel reason text.** `source_currency_mixed` has no entry in the Charges capture panel's reason texts (`apps/console/src/modules/calculation/pages/charge-capture/reasons.ts`), so that panel shows its generic unknown-reason line. The billing-setup propose and approve panels are in the same position. Both are outside this step's allowed files.
- **R2 spread amount.** The server records no spread amount per charge (`s6-4a-design.md:222`); the screen shows the spread as rates. The amount belongs to the R01 report (S9.3).
- **R3 walkthrough.** `docs/features/HYB-481/demo-walkthrough.md` row 3g still says FX capture with FOCUS (v10) charges is refused.
- **R4 browser review tabs.** The Conversion rules, Exchange-rate evidence and Conversion comparison tabs remain the browser-only manual review from earlier steps. Whether to retire them, as B03 did, is open.
- **R5 bill-run bound.** The bill-run explanation lists at most its candidate bound; a charge beyond it reads as not listed.
- KO and AR copy are drafts pending native-language and TW review.
