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

Enterprise (chargeback) and group workspaces use the same screen. Only the nouns change: "Customer" becomes "Department" or "Group company"; in an enterprise workspace "Billed total" becomes "Chargeback total" and every bill-run sentence and link says "chargeback run", with no customer noun.

Reads need the installation administrator rights the FX records already require, the charge-candidate read (`view_cost`) and the bill-run read. The view changes nothing; calculation happens in Bill runs › Charges, and rates, policies and snapshots are changed in the other FX records views, each under four-eyes.

**Permission gap.** The whole B05 live tab is mounted only for the administrator audience (`apps/console/src/app/live-screens.ts:58`), and the FX reads refuse anyone who is not an installation administrator (the FX records denied text). A billing owner who may read charge candidates and bill runs, but is not an installation administrator, therefore cannot see converted charges here, although the same figures are visible to them on the bill run. Narrowing the gate to the charge and bill-run reads is a server and shell decision outside this step (residual R6).

## Owner decisions applied

| Decision | Source | On this screen |
| --- | --- | --- |
| Q1 spread, fee and rounding are separate | `s6-4a-design.md:390`, `:413` | Three parts, each with its own heading and figures; nothing is netted |
| Q2 prices stay in the source currency and are converted at billing | `s6-4a-design.md:391`, `:414` | The view's lead sentence; step 1 says to link cost data before proposing the policy |
| Q8 rated and billed totals are separate labelled figures | `s6-4a-design.md:397`, `:415` | List columns "Rated total (source currency)" and "Billed total (billing currency)"; detail figures "Rated total USD" and "Billed total KRW" under "Rated and billed totals", each with its currency and meaning; never summed |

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

1. **Lead.** One sentence: prices stay in the source currency and are converted at billing, so the rated and billed totals are two figures, never added.
2. **List heading and meta line.** "Charge candidates converted with a released snapshot", then "N shown; end of list" or "N shown; more below", followed by the unconverted count when there is one (singular and plural forms).
3. **Table.** Five columns: Charge candidate, Customer (mode noun), Charge period, Rated total (source currency), Billed total (billing currency). The candidate ID is the open control: a link-style ghost button, underlined, with the shared focus ring and an sr-only "Open details". A Snapshot column appears only when the view's container is at least 1100 px wide; otherwise the snapshot is in the detail. Pages of 50.
4. **Detail**, directly after the table and scrolled into view on open. It is keyed by the candidate, so opening another candidate remounts it and focus moves to its heading.
   - Rated and billed totals: two side-by-side cells with a neutral divider, stacking below a 600 px container. A missing or malformed rated total reads "Not recorded", never a bare currency code.
   - Applied rate: snapshot ID, snapshot state, policy and version, rate date used, conversion request.
   - Spread, FX fee and rounding: three equal columns at a container of 46rem or more, one column below. Spread: quoted rate, spread as recorded in the policy, sales rate, and a note that the spread amount is not recorded on its own. FX fee: fee rate and fees as the sum of lines. Rounding: amount rounding mode and increment, and the line rounding differences of converted amounts and of fees. The source of the fee and rounding amounts is a link to the bill run for that period and contract (`#/billing-runs/<YYYY-MM>/<contract>`, built by `chargeHref` in `billing-runs/explain-model.ts` and parsed by `planning/routing.ts:138`).
5. **How a charge is converted** (closed `<details>`; open in place of the empty state when no candidate is converted). Four steps: link the cost data before proposing the pricing policy (Pricing rules › Billing setup); record and approve a rate policy (Rate policies); prepare and release a snapshot (Rate snapshots); calculate the charge (Bill runs › Charges).
6. **When a charge is not converted** (closed `<details>`). One entry per reason, with its title, its reason code (LTR) and the next step:
   - `source_currency_mixed`: the cost data linked to the pricing scope for the period is in more than one currency; give each currency its own pricing scope, link its cost data and propose a policy there. The same text now appears where the refusal happens: the Charges capture panel (`charge-capture/reasons.ts`) and the billing-setup propose and approve panels (`billing-setup/model.ts` `refusalOf` → `mixed`, `billing-setup/copy.ts`).
   - No released snapshot holds the conversion. The server's reason `fx_snapshot_not_released` travels with `evidence_stale`, which keeps no reason field (`modules/commands/execute.go:407-421`), so the screen shows the code `evidence_stale`.
   - `fx_snapshot_ambiguous`, `fx_line_held` and `unapproved_feed_rate`, each `prerequisite_failed` with its declared reason (`apps/api/server/fxcapture.go:142`, `:155`, `:209`).

## States

| State | Shown |
| --- | --- |
| Loading | "Loading…" |
| No converted charge | Empty sentence pointing to the steps below, which are shown open; the unconverted count when there are unconverted candidates |
| Read refused or failed | The FX records problem text, the code, and Try again; a denial switches the screen to its denied state |
| Snapshot unreadable | The problem text in the rate area; the two totals are still shown |
| Several or no matching rate in the snapshot | A status or alert sentence to open the snapshot; fee and rounding amounts read "Not recorded" |
| No bill run, charge not listed, or no recorded conversion | A sentence saying why the fee and rounding amounts are missing; no recorded conversion is an alert telling the reader not to rely on the billed total |

## Money

Decimal strings only, shown through the shared `Amount` of the bill-run screens (`apps/console/src/modules/calculation/pages/billing-runs/RunParts.tsx:21`) with `exact`, so the recorded value is shown in full with grouping and its currency. No sum, difference or conversion is computed in the console.

## Responsive rules

- Full content width, neutral dividers, no coloured borders or edge strips. Amounts do not wrap and use tabular figures (`.fx-screen .b08r-amount`).
- **1024 px fit, by arithmetic, not a rendered check.** The fixed columns are Charge period 12ch and two amount columns of 18ch each, 48ch in all. At the 14 px body size, IBM Plex Sans digits are about 0.6 em, so 1ch is about 8.4 px and 48ch is about 403 px. Five cells with 24 px of horizontal padding add 120 px, so the fixed part needs about 523 px. If the shell navigation and section padding leave a content width of about 760 px at a 1024 px viewport, about 237 px remain for the candidate ID and the customer, which wrap. The Snapshot column is hidden below an 1100 px container. Narrower than that, the table scrolls inside its wrapper. These numbers are an estimate and need the rendered check.
- The two totals stack below a 600 px container; the three parts are one column below 46rem.
- Arabic is RTL; identifiers, codes, rates and amounts are isolated LTR.

## External references

Fetched on 2026-12-13:

- FOCUS v1.2, Billing Currency, <https://focus.finops.org/docs/specification/v1-2/columns/cost-and-usage/billing-currency/>: "Billing currency is an identifier that represents the currency that a charge for resources or services was billed in."
- FOCUS v1.2, Pricing Currency, <https://focus.finops.org/docs/specification/v1-2/columns/cost-and-usage/pricing-currency/>: "Pricing Currency is the national or virtual currency denomination that a resource or service was priced in", "commonly used in scenarios where different currencies are used for pricing and billing".
- Microsoft Cost Management, Understand usage details fields, <https://learn.microsoft.com/en-us/azure/cost-management-billing/automate/understand-usage-details-fields>: separate `CostInBillingCurrency` and `CostInPricingCurrency`, with `ExchangeRatePricingToBilling` and `ExchangeRateDate`; a separate rounding adjustment record.
- AWS payment currency: the pages fetched (`docs.aws.amazon.com/awsaccountbilling/latest/aboutv2/manage-account-payment.html` and `manage-payment-currency.html`) did not return the payment-currency text. The AWS reference stays unverified (residual R7).

Adopted: the pricing (source) amount and the billed amount side by side with their own currencies, the rate that linked them and its date, and rounding shown as its own figure. Rejected: a single merged total.

## Verification record (HYB-533)

**Logic tests** (`npx tsc --noEmit`, `npm test` and `npm run build` in `apps/console`):

- `fx-records/api.test.ts`: the candidate list and bill-run reads, a converted v10 candidate listed rather than refused, the recorded conversion members, malformed members dropped;
- `fx-records/model.test.ts`: rated and billed as two figures, spread, fee and rounding as three parts, every FX refusal reason with its own explanation, pages of 50;
- `fx-records/render.test.tsx`: rated and billed labels with their currencies in EN, KO and AR; a missing or malformed rated total as "Not recorded"; the three parts with recorded amounts and the bill-run link; missing amounts explained rather than zero; mode wording (chargeback run, department, group company); snapshot ID without a snapshot read; two closed guidance sections, open when empty; five columns with a wide-only snapshot column and the ID as open control; the detail keyed by candidate; the detail loader;
- `charge-capture/model.test.ts` and `billing-setup/model.test.ts`: the `source_currency_mixed` text and mapping.

**Rendered check.** Not run. No browser rendering at 1440, 1024 or 390 px was performed. This is not owner screen acceptance.

## Residuals

- **R1 Bill runs to B05.** The bill run does not link to the converted charge in B05.
- **R2 spread amount.** The server records no spread amount per charge (`s6-4a-design.md:222`); the screen shows the spread as rates. The amount belongs to the R01 report (S9.3).
- **R3 walkthrough.** `docs/features/HYB-481/demo-walkthrough.md` row 3g still says FX capture with FOCUS (v10) charges is refused.
- **R4 browser review tabs.** The Conversion rules, Exchange-rate evidence and Conversion comparison tabs remain the browser-only manual review from earlier steps. Retiring them is out of scope.
- **R5 bill-run bound.** The bill-run explanation lists at most its candidate bound; a charge beyond it reads as not listed.
- **R6 permission gap.** See Purpose and roles.
- **R7 AWS reference** not verified by fetch.
- **R8 customer names.** The reads give only the customer ID, so the Customer column shows IDs.
- **R9 terminology.** KO "행 반올림 차이" remains in B05 postings and B09; the new view uses "청구 항목 금액 처리 차이". KO and AR copy are drafts pending TW and native-language review.
