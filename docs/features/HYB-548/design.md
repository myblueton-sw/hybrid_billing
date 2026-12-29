---
type: Design
title: Bind synthetic tax inputs to current charge evidence
description: Step B checks contract pricing and supplier evidence before an offline customer tax calculation.
status: draft
ticket: HYB-548
updated: 2026-12-29
---

# Bind synthetic tax inputs to current charge evidence

[HYB-548](https://linear.app/myblueton/issue/HYB-548) implements [HYB-546](https://linear.app/myblueton/issue/HYB-546) step B from [HYB-545 lines 18–29](https://github.com/myblueton-sw/hybrid_billing/blob/5156deb22fca1cfc4c4f321f75d704013ea79b4f/docs/features/HYB-545/design.md#L18-L29). Root owns apps/api/server/invoicetax*.go, this folder and wiki overview and module index on 7fd8054f. Claude Fable reviews finance, access and interface design and code independently. Use the unchanged local HYB-547 calculator as a build dependency pending its integration. No HTTP, storage, journal, approval, rating mutation, live tax policy, demo change or release.

## Internal boundary

A private SeedSample-only method under the server domain lock accepts a current authenticated gate answer. Require the [charge review gate](../../../apps/api/server/financialchargecommands.go#L103) with the console client and also require [candidate cost access](../../../apps/api/server/financialpreview.go#L132) and a current identity recheck before lookup. Refuse stale identities. Derive workspace only from that answer. Call [financialEvidenceLocked](../../../apps/api/server/financialsubject.go#L154) to revalidate the candidate, digest, contract, lifecycle, pricing, rating and attribution at use. Missing, stale and foreign evidence all return the same empty refusal. Only trusted server fixtures can supply the supplemental evidence bundle. No request fields supply evidence. Do not expose supplier amounts, references or internal reasons to users.

Bind one external invoice candidate to one scoped bundle keyed by workspace, customer, candidate ID and digest, contract and revision, seller, issuer, actual buyer, currency and synthetic profile version. Match the normalized contract, billing profile and document. Never substitute payer. Bind scale and calculation parameters by value to the version in this fixture. Production registry, authenticity, approved eligibility and policy version immutability remain prerequisites to external use.

Require exactly one rating input, normalized row digest, rated charge and scoped evidence per stable line ID. Reject FX, monthly extras, missing, duplicate or orphan lines. Retain service and tax category, location reference, point, treatment, reason, input cost and quote. Use the explicit tax point (YYYY-MM-DD), independent of usage date. Refuse out-of-period points in this pilot. Require the tax point in the candidate period (inclusive From and To) and active lifecycle revision. Select exactly one effective contract term at that date using half-open intervals for this revision, even for explicit line prices. Reject overlapping matches and missing or conflicting basis. Allow explicit basis with empty contract default. Match service and row digest to the current input. Limit to 10,000 lines and 128 terms. Bound references. Convert canonical nonnegative amounts exactly at the supplied scale using [correctionParse](../../../apps/api/server/correctionshost.go#L240). Refuse excess nonzero fractional digits. No rounding or implicit currency conversion.

## Supplier control and output

All pilot lines require a unique supplier document line reference with explicit net, tax and gross amounts and currency. Require net plus tax equal gross. Embedded source equals gross. Separate supplier source equals net with a separate tax row in supplier evidence only, never a rating input or customer quote. For example supplier net 100 and separate tax 10 require a single precomposed rated cost of 110 for nonrecoverable pass-through, otherwise 100. Compare source and rated costs independently. Require supplier and separate tax row to share the document currency and scale by construction, matching the rating line, profile and quote currency and declared profile scale. Excluded source equals net without a separate tax row. Unknown placement, duplicate supplier rows or missing decisions hold the whole calculation. Require explicit recoverability and pass-through. For this synthetic fixture allow tax in the pricing cost only for nonrecoverable tax explicitly passed through. Reject recoverable pass-through. Compare the resulting cost with the actual rated input cost and refuse mismatches, never rewrite cost or quote. This verifies existing pricing before using its result. Production pre-rating ingestion stays disabled.

Pass only rated quotes and customer classifications into HYB-547. Unresolved treatment yields no totals. Return the sorted calculation with a detached copy of the contributing evidence linked by line ID. Test real sample candidate revalidation, access failures, date boundaries, payer differences, line swaps, decision combinations, exact scales and tax independence. Run focused server tests, source guards, race, vet, document checks and the full API suite separately. No jurisdiction approval is inferred.
