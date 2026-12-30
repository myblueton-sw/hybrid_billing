---
type: Report
title: System issuance and headed customer portal checks
description: Country issuance results, release controls and reproducible browser checks on synthetic data.
status: draft
ticket: HYB-560
updated: 2026-12-30
---

# System issuance and headed customer portal checks

The baseline at ce73d197 hand-built portal invoices. The [country journey](../../../apps/api/server/country_issue_test.go) now feeds calculated evidence to the self draft builder, submits the draft, confirms approval with a separate simulated human and invokes system issuance. The registry assigns the number. Only a matching stored snapshot and an explicit release permit can produce the published data. Expected invoice rows are separate from the publication file.

## Country matrix

Each series covers taxable, exempt and zero-rated amounts. The table shows the first numbered taxable example from each series. The input includes one inclusive and one exclusive line. Rates and jurisdictions are test assumptions.

| Scenario | First number | Currency | Net | Tax | Gross |
| --- | --- | --- | ---: | ---: | ---: |
| Seoul | KR-000001 | KRW | 19091 | 1909 | 21000 |
| Delaware entity with San Francisco operations | US-DE-CA-SF-000001 | USD | 19237.88 | 1587.12 | 20825.00 |
| Dubai | AE-000001 | AED | 19523.81 | 976.19 | 20500.00 |
| Riyadh | SA-000001 | SAR | 18695.65 | 2804.35 | 21500.00 |

The US scenario uses US-CA-SF as the jurisdiction. A Delaware label does not select a rate. Each currency retains its own scale. Each series rejects four unresolved treatments and six invalid evidence inputs. The portal and CSV key lists contain only the twelve issued documents.

## Checks and review

- Check the expected draft digest while holding the issuance lock, including retries. Reject premature requests and changed digests without consuming another number. A concurrent retry test checks eight callers and the reservation test preserves the manual path.
- Refuse mismatched user, membership, snapshot, workspace, customer, issuer, issuer name, contract and period. A read-only permit cannot generate a CSV key. The portal validates that service lines plus tax equal the total, rechecks grants on download and rejects stale revisions.
- Run Chrome for Testing with a visible window, an isolated profile and a loopback Go server. English, Korean and Arabic at 1440 × 900 and 390 × 900 cover login, keyboard selection, history, locale change, filters, download retry, recovery and logout. Compare all twelve API documents and each CSV with the expected invoice. Check identity, issue date, service descriptions, currency, amounts and total. Each profile visits forty blocked identifiers and two malformed links.
- Claude Fable 5.2 reviewed the design and implementation. Its UI review found an internal issuer ID and duplicate service descriptions. Bind the synthetic display name through the detail artifact and the two service descriptions through the approved draft. Fable passed the corrected renders in all four currency contexts. Computed styles confirmed that the focus outline moves off the article on Tab.

The scoped API regression passed all 79 top-level tests. The issuance module passed under the Go race detector. The visible run passed all six profiles with 72 CSV comparisons, 240 blocked link visits and 12 malformed link visits. A direct system request for each of the forty blocked identifiers found no draft and left the series count unchanged. The console build passed with a bundle size warning. The original download revision is restored before the browser phase and the temporary replacement key is rejected.

## Reproduction and limits

Build apps/console with npm ci and npm run build. Set HB_PROJECTION_QA_PLAYWRIGHT to the Playwright module path and HB_PROJECTION_QA_CHROMIUM to a full browser executable. Set HB_COUNTRY_QA_HEADED=1 and HB_COUNTRY_QA_OUTPUT to a private temporary output directory. Run `go test -count=1 -timeout 7m -run '^TestCountryPortalBrowser$' ./apps/api/server` and `go test -race -count=1 ./modules/issuance`. Without an output directory only the Chromium subtest skips.

The test supplies the tax evidence, approvals, job trigger, registry and publication permit locally. It writes the derived releases to a private temporary file consumed by the portal. No production scheduler or operational four-country configuration was enabled. The existing setup remains US-only. The legacy Issue API is unchanged. This does not establish tax compliance, statutory filing, Odoo posting, native mobile behavior or owner acceptance.
