---
type: Design
title: US monthly invoice verification in the administrator console
description: Exercise an independent Odoo posting for a synthetic Delaware seller and San Francisco service location.
status: draft
ticket: HYB-569
updated: 2026-12-30
---

# US monthly invoice verification in the administrator console

Start from main 8dcd59df. Root owns the server fixture, regional Odoo check, Playwright runners and evidence. Claude Fable independently reviews the financial boundary, negative cases and changes. Reuse the [settings flow](../HYB-567/design.md) and [country scenario](../HYB-556/design.md).

The seller is incorporated in Delaware. Its operating address and the synthetic service customer are in San Francisco, California. Bind the seller identity to a dedicated disposable Odoo US company, verify its address and customer, and require US-CA-SF evidence with USD, America/Los_Angeles, two decimals and per-line rounding. Reuse the synthetic 82500 ppm from TestInvoiceTaxCountryScenarios. This deliberately chosen arithmetic fixture makes no statement about applicable rates, nexus or taxability. No production defaults or external tax filings.

Open headed Chromium for two independent administrator sessions. Check the exact contract, currency, local time and month, default delivery off, wrong ID rejection, explicit draft delivery, mapping and confirmation. Advance the isolated clock and compare both line amounts, invoice date, tax, gross and the single document to the approved source. Deny service posting and ordinary posting. Have a separate finance user post in Odoo and verify the status and number by API. Reject duplicates. Preserve existing country checks. Limit changes to evidenced gaps. No live accounts, production changes or deployment.

## Review correction

USD schedules currently use UTC. Add one schedule time zone field for USD only inside the existing dialog, default UTC. A deliberate America/Los_Angeles selection records the operating clock independently of the approved tax jurisdiction and incorporation state. Keep original document configuration untouched. Only managed USD plans may opt into Pacific time. Reject other zones, non-USD overrides and overrides on legacy plans. Include the zone in the existing digest, preserve it on reload and reviewer checks, use it for period selection and Odoo invoice date, and validate every month for DST ambiguity or gaps within a bounded period. Add month-end and DST tests. No new menus.

Use only a disposable US chart, explicitly create the test tax and set California locations. Pin synthetic US automation evidence to the existing country example, assert line-level rounding and never select production rates. Preserve non-automatic fixtures. Require the review browser to show the same zone, month, mappings and delivery choice.

Change monthlyPlan.due to allow the explicit USD Pacific pair. Gate persisted legacy plans against their existing region zone before calling due. The manual scheduler still requires the original configuration zone. In attemptAutomatic load the approved m.Plan.Zone for local date, billing month and due-day decisions. Normalize the complete plan including zone into the mandate digest. Keep the existing activeMandate reload and digest comparison before issue and dispatch. Claim identity remains workspace, contract and billing period only. Validate DST gaps and repeated hours across the selected period before saving. Cover a mutated zone, a Pacific month-end crossing UTC midnight, gaps and repeats. No document currency, tax jurisdiction or entity is inferred from this field.
