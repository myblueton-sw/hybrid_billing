---
type: Design
title: Country invoice journeys in the customer portal
description: Verify controlled publication and document selection across four currency contexts.
status: draft
ticket: HYB-559
updated: 2026-12-30
---

# Country invoice journeys in the customer portal

Root on mac_mini owns the test adapter, browser runner and C01 and C02 invoice workspace. Start at c99b6fb6. Claude Fable independently reviews monetary and access boundaries and leads visual review. Owner acceptance remains separate.

Run the existing country assertions unchanged and collect only successfully resolved fixture amounts for an isolated publication file. Preserve integer minor units. Use one synthetic member with multiple invoices and no real customers. Keep the real login, HTTP handlers, console, navigation and CSV response. Require three resolved invoices per region and no publication for the ten blocked scenarios per region. No production route or independent jurisdiction rules are added. This test adapter bridges the internal calculator and publication file. It cannot prove automatic issuance, tax filing or external ERP posting.

Compare C01 and C02 across Korean, English and Arabic on desktop and mobile. Check whether a search for a missing invoice or a link to a missing invoice can lead to downloading a different invoice. Preserve the authorized document when moving to history and respect explicit navigation to an unavailable document.

The test-only adapter uses scale zero for KRW and two for USD, AED and SAR without currency aggregation. Check a foreign workspace, another role, changed download revision and unknown document separately. Keep evidence of a failed lookup distinct from issued invoices.

## Rendered design review

Claude Fable reviewed the baseline. Follow the [GOV.UK notification banner](https://design-system.service.gov.uk/components/notification-banner/) guidance on contextual feedback. Keep a neutral full-width inline alert with a focused heading instead of a global banner or accent strip. Use an explicit destination from the [back link](https://design-system.service.gov.uk/components/back-link/) guidance because a direct visit may have no previous page. Keep the existing mobile selector and 44px search reset for available invoices. Preserve details during filtering and withhold actions when the selection is outside the results.
