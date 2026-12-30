---
type: Report
title: Country portal browser verification
description: Controlled invoice publication, browser checks and remaining acceptance boundaries.
status: draft
ticket: HYB-559
updated: 2026-12-30
---

# Country portal browser verification

The c99b6fb6 baseline showed a different downloadable document for an unpublished AE invoice in all six profiles. Claude Fable reviewed the baseline and the [design](design.md). The change was synchronized with main at 73346427 before the final checks.

## Automated checks

Chromium ran the built console with a loopback Go server. Each profile signed in as a synthetic member, selected an invoice by keyboard, moved from overview to history, switched language and back, filtered by month and number, cleared an empty search, retried a download after losing connectivity, recovered from an unavailable link and signed out. The checks covered heading focus, detail focus, search reset focus, page width and RTL direction.

| Context | Currency | Issued fixtures | Blocked cases | CSV comparisons across six profiles |
| --- | --- | ---: | ---: | ---: |
| Seoul | KRW | 3 | 10 | 18 |
| Delaware entity, San Francisco operation | USD | 3 | 10 | 18 |
| Dubai | AED | 3 | 10 | 18 |
| Riyadh | SAR | 3 | 10 | 18 |

Korean, English and Arabic each passed at 1440 × 900 and 390 × 900. The 72 CSV checks covered document number, line amounts, tax, total and currency. All 240 blocked link visits and 12 empty or duplicate parameter visits showed no invoice detail or CSV action. The API returned exactly the expected 12 invoices and download entries. The isolated grant also rejected a foreign workspace and an obsolete download key. The portal and country Go tests, invoice search test and console build passed. Vite reported a large bundle warning.

## Repeat and interpret

Build apps/console with npm run build. Set HB_PROJECTION_QA_PLAYWRIGHT to the installed Playwright module path, HB_PROJECTION_QA_CHROMIUM to the Chromium executable and HB_COUNTRY_QA_OUTPUT to a private temporary screenshot directory. Run `go test -count=1 -timeout 7m -run '^TestCountryPortalBrowser$' ./apps/api/server` from the repository root. The runner pauses after ten downloads to avoid a browser burst limit.

The test adapter writes resolved taxable, exempt and zero-rated examples to a temporary publication file. It excludes unresolved and invalid cases before the portal reads them. This checks a controlled handoff. Automatic issuance, jurisdiction coverage, tax rates, external filing, Odoo posting, native mobile devices and owner screen acceptance remain unverified.

## Independent review

Claude Fable 5.2 reviewed the HYB-559 changes on 73346427. Its UI designer flagged a premature history capture. The runner now waits for the active history route and checks a single active tab against the heading. The reviewer passed the corrected Korean history and English zero-result renders after reviewing the multilingual unavailable state. The list heading retains the overall invoice count during filtering.

The implementation reviewer requested stronger download controls and signed formatting. HTTP checks now run without Chromium configuration. They confirm a working key, denial for admin, unknown invoice and foreign publication, restoration, revision invalidation and success with the replacement key. The bounded re-review passed. A separate assertion covers negative minor units. Owner acceptance remains pending.
