---
type: Report
title: Regional Odoo delivery and independent posting
description: Browser, ledger and API observations for isolated KRW, AED and SAR invoices.
status: draft
ticket: HYB-566
updated: 2026-12-30
---

# Regional Odoo delivery and independent posting

Root on mac_mini started from 2910e7e8 and integrated b7fa8ec4. The [design](design.md) describes the approved scope. Tests used Odoo 19.0-20261229 with PostgreSQL 19, three disposable databases, native local charts and visible Chromium. All entities, periods, amounts and tax mappings were test fixtures. No live ERP, filing, payment or customer delivery was used.

## Observations

| Chart | Unit price basis | Net | Tax | Gross | Draft and independent posting |
| --- | --- | ---: | ---: | ---: | --- |
| KRW | Two gross lines, 10% TI | 14 | 1 | 15 | PASS |
| AED | Two net lines, 5% DU | 14.28 | 0.72 | 15.00 | PASS |
| SAR | One approved net aggregate, 15% | 13.04 | 1.96 | 15.00 | PASS |

After human sessions ended, a controlled clock reached the approved issue minute. The real worker used ERP Connect through the local TLS bridge and JSON-2. Removing the draft receipt and reloading pending work tested status-only recovery. The database showed exactly one move and one receipt before and after posting. A separate reviewer opened the bound invoice reference in the browser and confirmed **Approve and post**. The API returned the same ID, key and posted number. Fresh accounting reads checked the company, journal, customer, local issue date, currency precision, amounts, reviewer and state. These were separate installations, not one multi-company database.

The first test used a fixed date that ignored elapsed fixture time. The corrected assertion uses the scheduled local day. A stale transaction after browser approval also obscured repeat-approval refusal. The final check starts a new transaction before attempting a second approval. Denials covered wrong mappings, invalid boolean settings, direct receipt access, submission-user approval, ordinary posting, global rounding with PerLine enabled and repeated approval. USD legacy adapter verification also passed.

## Review and regression

Claude Fable reviewed scope, design changes, implementation and corrections. Root verified that the shared observation function counts moves on both reads. The server checks reject mixed or absent modes, aggregate multi-row KRW, non-positive net, precision loss and over 100 lines. The boundary test uses valid rows. The [runbook](../../wiki/install-and-build.md#regional-odoo-setup) records the configuration change. Existing policies that aggregate multiple KRW rows need reapproval with PerLine before issuance.

The targeted Go suite covered automatic country fixtures, tax approval, recovery, delivery modes, scheduling, claim guards, the adapter and CLI. The console build, 71 console tests and six guide browser cases passed. Browser coverage also includes portal reads and CSV in English, Korean and Arabic at 390 and 1440 pixels across four currencies. Owner visual acceptance remains separate.

## Reproduction

Use empty disposable Odoo 19 databases named hyb566kr, hyb566ae and hyb566sa with Accounting and the companion installed. Load the matching native chart, set the country and currency and name the company HB Regional Test followed by a space and the uppercase two-letter country code. Disable external delivery, mail and cron. Use a private local PostgreSQL socket. Each run creates synthetic records and must start from a clean fixture.

Build the server test binary with `go test -c -o <private-path> ./apps/api/server`. Set HB_QA_BINARY to its absolute path, HB_QA_ROOT to the repository, HB_QA_OUTPUT to a private screenshot directory, HB_PROJECTION_QA_PLAYWRIGHT to the Playwright package and HB_PROJECTION_QA_CHROMIUM to the browser executable. In a separate Odoo shell per database with HTTP and cron disabled, supply [the fixture](../../../integrations/odoo/regional_check.py) on standard input. It starts a temporary loopback server and [the browser check](../../../tools/odoo-regional-qa.mjs). Require the final currency-specific PASS record. Dispose of the databases after testing.
