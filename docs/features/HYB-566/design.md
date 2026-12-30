---
type: Design
title: Regional delivery and posting verification
description: Test automatic delivery to isolated Odoo 19 companies and independent approval.
status: draft
ticket: HYB-566
updated: 2026-12-30
---

# Regional delivery and posting verification

Root owns server test fixtures, the Odoo integration harness, wiki and evidence on mac_mini. Claude Fable reviews the financial boundaries and final change. Base 2910e7e8. The current automatic browser fixture pins USD and inherits a synthetic 10 percent rate for every currency. Reuse the existing country scenario rates for KRW, AED and SAR as test inputs. Keep production tax selection evidence-driven. No tax filing, customer data or external delivery.

Use a disposable local database and one isolated company context per run. Require the approved issuer, customer, company, exact currency precision, tax and gross. Issue from the controlled monthly clock after logout, map a single aggregate line, recover the draft via status and prove no duplicate or premature posting. Exercise a separate finance login in visible Chromium. Verify posted amounts, identity and number against the API and database. Reject incorrect binding, unauthorized or repeat approval. Preserve mismatches for reconciliation without editing approved amounts. Commit only synthetic fixtures and checks. Keep credentials ephemeral.

## Review corrections

Reject unknown regions and non-loopback targets. Limit the opt-in journey to isolated test databases named hyb566kr, hyb566ae or hyb566sa on a private Unix socket with the corresponding chart and currency. Use the test process's private TLS bridge to the local Odoo HTTP listener, temporary service credential and separate browser reviewer. Do not store secrets. Assert exact net, tax, gross and scale for every automatic fixture, plus the country-specific journal, customer, company, invoice key, move identity, reviewer, number and state on readback. Exercise mismatched customer and company, changed journal and denied receipt access with unprivileged users. The receipt has no direct access grant. Use the existing private exchange and approval path. No production rate or access changes.

## Localized chart compatibility

Odoo 19 local chart inspection found KRW sales tax 10% TI is price-inclusive, while the Dubai and Saudi sales taxes are price-exclusive. Add an explicit boolean PriceIncluded binding defaulting to false for legacy configurations. Require it to match the actual Odoo percentage tax on every operation. With a true binding, supply the approved gross as unit price. Otherwise use net. Refuse all tax, currency, precision and total differences. Keep single-line aggregation, manual posting and EDI restriction. Reject unknown or empty zones. Compare posted currency and precision again. Update the existing guide copy without adding menus.

## Rounding review correction

Read PriceIncluded as an exact JSON boolean, with a false default applied only during lookup. Never modify legacy stored parameters or hash inputs. Plan.Zone comes from the private monthly plan and must equal the currency region zone (Asia/Seoul, Asia/Dubai, Asia/Riyadh or UTC for the USD sample). KRW test uses half-up rounding to whole won on each tax-inclusive source line. Never round or rebalance approved values at dispatch.

The AED fixture produced 14.28 net plus 0.72 tax. Aggregating yields a 0.71 tax calculation. Introduce explicit PerLine true with Aggregate false in the approved route and PerLine true in the Odoo server parameter. Reject both true or both false in the route. Preserve legacy single-line defaults and encoded hashes via omitted optional fields. For per-line delivery, carry at most 100 approved net, tax and gross triples in source order using the same mapped product and tax. Verify precision, sums, Odoo line subtotals and totals, document totals and the configured per-line rounding. Deny mismatches without edits, fallback or a second key. Never include customer descriptions. Keep status bound to the same payload. Test denied mixed modes and tampering. Guide copy will explain this in all three languages.

The existing canonical route always contains Aggregate and requires it to be true. Only PerLine is new and omitted when false. Both omitted was never valid. Require per-line mode for multi-row KRW. Reject global rounding in per-line mode. Read both server options with strict boolean checks and preserve the original configuration bytes. Refuse more than 100 lines before creating any move. Never truncate. Verify posted currency, precision and every amount.
