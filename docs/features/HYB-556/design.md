---
type: ImplementationPlan
title: Integrate invoice tax phases A through H
description: Integration scope, simulated jurisdiction cases and a proposed Odoo boundary.
status: draft
ticket: HYB-556
updated: 2026-12-30
---

# Integrate invoice tax phases A through H

On 2026-12-30 the owner requested resolution of outstanding checks and PR integration of the first eight [HYB-546 phases](../HYB-546/design.md) into main. The owner added country scenarios and usability and limited Odoo work to an interface assessment. This permits no deployment, live billing or customer data. Root owns integration and QA on mac_mini. Claude Fable reviews the deltas. HYB-555 covers the publication baseline and HYB-557 covers the portal search.

At bf56aab7 the eight local deliveries were cumulative. Consolidate their source and verification records, retain earlier review boundaries and separately check integration changes. Preserve existing authorization, claim handling, immutable approval evidence, case and workspace isolation. Keep operational schedule timeouts separate from billing time. Update stale source guards narrowly for the existing checkpoint codecs, login backdating and adjustment refusals. Preserve the denial when installation context changes.

## Country scenarios

The [server scenarios](../../../apps/api/server/invoicetax_country_test.go) exercise the evidence binder and calculator using re-denominated synthetic charge envelopes. Each case combines one inclusive and one exclusive quote. The explicit fixture rates are arithmetic inputs only. Nothing here determines tax liability or approves rates.

| Scenario | Currency and minor scale | Evidence boundary |
| --- | --- | --- |
| South Korea | KRW 0 | Integer-unit rounding and separate supplier cost evidence |
| United States | USD 2 | Delaware seller incorporation, San Francisco operating location, explicit sample customer service location in San Francisco |
| United Arab Emirates | AED 2 | Dubai service location and a supplied test treatment |
| Saudi Arabia | SAR 2 | Riyadh service location and a supplied test treatment |

Each case checks taxable, exempt, zero-rated, pending, unsupported, out-of-scope and reverse-charge input. Unresolved outcomes have no amount. The rejection cases remove the location, category, buyer or rate or conflict with currency or scale. The US case name records the owner context. The binder consumes approved evidence and does not infer jurisdiction from incorporation, an office or a language. No other state or local rule is implied. Before live use, review the [Delaware revenue guidance](https://revenue.delaware.gov/business-tax-forms/doing-business-in-delaware/step-4-gross-receipts-taxes/) and [California district guidance](https://cdtfa.ca.gov/industry/local-and-district-retailer-taxes/district-tax.htm) with the applicable service, customer, sourcing, registration and effective-date evidence.

## Proposed Odoo interface

Use [Odoo 19 JSON-2](https://www.odoo.com/documentation/19.0/developer/reference/external_api.html) as the reference version pending selection. Confirm the installed version, external API entitlement, company permissions, available models, exact methods and fields in the instance documentation before connection. Send named JSON arguments by POST to /json/2/{model}/{method} over HTTPS with bearer authentication and the database header when needed. Keep credentials outside the project.

| Boundary | Proposed mapping and acceptance |
| --- | --- |
| Identity | Bind workspace, legal entity, company, buyer and currency explicitly. Use a dedicated least-privilege integration identity and approved mapping revisions. |
| Preparation | Map the approved candidate and line IDs to a customer invoice and invoice lines. Bind quantity, unit, product, discount, [tax inclusion](https://www.odoo.com/documentation/19.0/applications/finance/accounting/taxes/tax_computation.html) and tax codes. Never apply the same discount or tax twice. |
| Result | Retrieve posted status, immutable external reference, company, customer, currency and net, tax and total per document and line. Preserve exact decimal text at the adapter boundary. Hold missing, stale or conflicting evidence for investigation. |
| Correction | Bind an approved [credit note](https://www.odoo.com/documentation/19.0/applications/finance/accounting/customer_invoices/credit_notes.html) to original, correction case, allocated lines and any replacement. Require a unique scoped proof and recheck at approval. |
| Retry | Each JSON-2 call has its own transaction. Require a server-side unique operation key and one atomic method for dependent writes. Resolve an uncertain reply by reading that key before any retry. |

Reference pages were consulted on 2026-12-30. No Odoo calls were made. Only sample USD scale-two issuance and ERP adapters currently accept the integrated path. The country scenarios do not establish end-to-end issuance in other currencies. The tax journal is opt-in via internal setup. The standalone issuance registry refuses direct credit when the detail artifact is digest-shaped, including legacy artifacts of that form. ERP credit proof lookup is fail-closed until an adapter is provided.

## API regression scope

The full API run exposed incomplete route inventories and outdated security test scenarios after HYB-538. Keep the console cookie boundary intact. Exercise resource checks after authentication in isolated fixtures. Classify all 22 POST routes with separate checks for step-up and trust holds. Deny new FOCUS schedule POSTs, including queries, and demo collection and cycle POSTs during a hold under the existing domain read lock. This checks admission only. It does not cancel an external process already started.

Verify the legacy pricing journal independently of the monthly fee default. Keep rated charges in rating currency, report adjusted charges in billing currency and omit margin when supplier cost has no matching conversion. Keep the browser checks tied to visible controls, including expanded console grants and selected detail on narrower screens. Only the two optional startup GET responses with known paths, status and codes are excluded from the ERP refusal assertions.
