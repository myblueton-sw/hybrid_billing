---
type: Report
title: Regional self issuance and scheduled portal verification
description: Evidence and boundaries for four synthetic jurisdictions and the visible Chrome runs.
status: draft
ticket: HYB-561
updated: 2026-12-30
---

# Regional self issuance and scheduled portal verification

Root verified the [design](design.md) on mac_mini after bringing dcbc42a3 forward to cdb4bc0c. No customer accounts, filings, external tax engines, ERP submissions or deployment were involved. Each run used a fresh sample contract, seeded authorities and a controlled server clock. Scheduling uses a real timer. Operators prepare and confirm evidence, approve the invoice and schedule through authenticated handlers. The test provisions grants and relationships locally. The publication administrator is simulated by writing a private grant after issuance. A browser never acquires permission from the receipt.

## Results

The [scheduled journey](../../../apps/api/server/invoice_scheduler_test.go) exercised four independent server instances. The fixture uses inclusive synthetic tax. Values are examples for arithmetic and binding tests only.

| Region | Profile | Zone | Service rows | Tax | Gross |
| --- | --- | --- | --- | --- | --- |
| US | USD | UTC | 9.32 and 4.32 | 1.36 | 15.00 |
| KR | KRW | Asia/Seoul | 9 and 5 | 1 | 15 |
| AE | AED | Asia/Dubai | 9.32 and 4.32 | 1.36 | 15.00 |
| SA | SAR | Asia/Riyadh | 9.32 and 4.32 | 1.36 | 15.00 |

All 24 [visible Chrome checks](../../../tools/scheduled-portal-qa.mjs) passed. Each country used Korean, English and Arabic at widths 1440 and 390. Chrome logged in as the customer on the issuing server, opened Documents, compared the displayed amounts with the issued projection, downloaded the CSV, verified identifiers, row labels, tax, totals and currency, and signed out. The separate [country matrix](../../../apps/api/server/country_portal_browser_test.go) also passed all six browser variants, each with 12 downloads, 40 blocked cases, two malformed responses, retry and logout. Browser checks start at customer sign-in. The configuration and issue commands use API tests. Owner screen acceptance is pending.

Negative tests include attempts to schedule in the past or beyond five minutes, duplicate reservations, early and late dispatch, missing session, changed evidence, wrong draft digest, wrong customer, period, currency or release digest, read-only grants and duplicate receipt creation. Completing the stage twice kept the issued snapshot. The [runbook](../../wiki/install-and-build.md#scheduled-invoices) explains the ephemeral queue and required human actions. This scope has no recurring unattended monthly execution.

## Review and reproduction

Claude Fable reviewed the design and authority revisions. The corrected design separates system issuance from closing and explicit publication. Implementation review required restricting startup to evidence mode, entering a trust hold on unexpected worker failure, and documenting recovery. Re-review passed including exclusive receipt creation. Server construction already rejects an empty data directory and evidence mode rejects persistence. The portal and CSV handlers each take a domain read lock. Both commands are sensitive mutations. The route catalogue check exposed two missing scenario entries from the updated baseline. Their existing POST authorization refuses holds. Both entries now reflect that rule.

Claude Fable 5.2 reviewed four corrected renders after finding duplicate service descriptions. Numbered rows distinguish the service amounts. The bounded re-review passed with minor Arabic customer name alignment observations. Keyboard focus and owner acceptance were outside that render review.

The console production build passed with a chunk size warning. All 125 contract setup tests passed. The command package, issuance and invoice tax modules passed. The compiled API reached listening state and shut down cleanly for each currency. An earlier KRW startup exposed a USD-only reconciliation fixture. Evidence mode now excludes that fixture. This startup check did not exercise billing on the standalone binary.

To reproduce, build the console, supply local Playwright and Chrome paths in HB_PROJECTION_QA_PLAYWRIGHT and HB_PROJECTION_QA_CHROMIUM, set HB_COUNTRY_QA_HEADED to 1 and HB_COUNTRY_QA_OUTPUT to a private directory outside Git. Run the following command from the repository root.

```sh
go test ./apps/api/server -run '^Test(ScheduledCountries|ScheduledInvoiceGuards|ScheduledInvoiceStop|CountryPortalBrowser)$' -count=1 -v
```
