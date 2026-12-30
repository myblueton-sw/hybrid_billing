---
type: Report
title: Connect, posting approval, scheduling and in-product guide verification
description: Observed Odoo, PostgreSQL, browser and Go results and operating limits.
status: draft
ticket: HYB-562
updated: 2026-12-30
---

# Connect, posting approval, scheduling and in-product guide verification

Root on mac_mini started from a13dfa19 and synchronized to 63329884. All accounts, transactions and documents were synthetic. No production accounts, ERP data, payment, tax filing, external delivery or deployment were used. See the [design](design.md), [administrator guide](../../wiki/install-and-build.md#erp-connect) and [monthly runbook](../../wiki/install-and-build.md#monthly-scheduling).

## ERP and independent posting

An isolated local Odoo 19.0-20261229 installation on PostgreSQL 19 with Accounting loaded the [companion](../../../integrations/odoo/hb_connect/__manifest__.py). Docker was unavailable. PostgreSQL used a private local socket. The compiled Go command reached the authenticated Odoo JSON-2 route through a local TLS test proxy. Check returned mapping_checked. Repeating submission with the same key and payload returned the same draft. Status returned draft before approval. In visible Chrome a separate finance user opened the customer invoice, reviewed USD 10.00 plus 1.00 tax and approved posting. Status returned posted and a document number. An earlier submission with an existing key under a different binding was refused.

Run [verify.py](../../../integrations/odoo/verify.py) through Odoo shell only in an isolated USD fixture with a default sales journal. The rollback-only checks cover a different workspace, wrong amount, changed payload, attempted direct posting, service user, elevated session, repeat approval, reset and a modified draft. They passed. The payment-term line description changes when Odoo assigns a number. The fingerprint now excludes that generated description while preserving the account, dates, financial amounts and sale labels. TLS tests also exercise provider selection, an unsupported operation, redirects and uncertain outcomes. The connection command does not automatically import submissions from the Hybrid Billing ledger.

Claude Fable reviewed the design and corrected implementation, including the receipt, independent approval and retry rules. The first render review found conflicting standard actions and an incorrect fixture tax group. After correcting both, the finance form showed one approval action and a matching 10 percent label. Render re-review passed. Odoo corrections remain separate. The ERP journey was tested on the USD fixture only.

## Monthly issuance

Calendar tests passed for Seoul leap day, UTC year rollover, Dubai February and Riyadh April. Twelve concurrent claims had one winner. Reopening the same directory refused a second original for the same contract period. In the authenticated scheduler journey, KRW, AED and SAR exercised calculated times and policy rechecks. USD exercised the existing explicit time. Closing twice after issuance preserved one claim. The 24 visible Chrome customer portal and CSV checks passed across the four currencies, three languages and two widths. These use the sample self-issuance server separately from Odoo. A fresh human authorization within five minutes is still required for each draft. There is no unattended production service principal.

## Administrator help

The [S01 guide](../../../apps/console/src/modules/onboarding/setup/ErpGuide.tsx) follows the [GOV.UK details pattern](https://design-system.service.gov.uk/components/details/). Terminology references include the [Korean customer invoice guide](https://www.odoo.com/documentation/19.0/ko/applications/finance/accounting/customer_invoices.html) and [Arabic accounting terminology](https://www.odoo.com/documentation/19.0/ar/applications/finance/expenses/reinvoice_expenses.html). Independent technical writing re-review passed after clarifying credential handling, the Odoo button and uncertain exchange recovery. The first Arabic mobile review identified wrapped role names. Each identifier now occupies its own isolated line.

Build the console, set HB_ERP_GUIDE_OUTPUT to a private directory and configure HB_PROJECTION_QA_PLAYWRIGHT and HB_PROJECTION_QA_CHROMIUM with local paths. Set HB_COUNTRY_QA_HEADED to 1 and run the following checks from the repository root.

```sh
go test ./apps/api/cmd/hb-erp-connect ./apps/api/internal/erpconnect ./apps/api/cmd/hb-api ./modules/erpadapters ./modules/erpledger
go test ./apps/api/server -run '^Test(ERPGuideBrowser|InvoiceCalendar|InvoiceClaimAcrossWorkers|ScheduledCountries|ScheduledInvoiceGuards|ScheduledInvoiceStop)$' -count=1
```

The [browser runner](../../../tools/erp-guide-qa.mjs) passed all six language and width combinations at 1440 and 390 pixels. It verified keyboard opening, closing, three working clipboard examples per page, LTR code in RTL text and no page overflow. All 59 onboarding setup tests passed. The production console build emitted a chunk size warning. Owner screen acceptance and native practitioner translation sign-off remain separate.
