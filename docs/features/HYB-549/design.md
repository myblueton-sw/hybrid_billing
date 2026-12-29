---
type: Design
title: Allocate invoice discounts before tax
description: Synthetic quote allocation with scoped eligibility and deterministic residuals.
status: draft
ticket: HYB-549
updated: 2026-12-29
---

# Allocate invoice discounts before tax

[HYB-549](https://linear.app/myblueton/issue/HYB-549) implements [HYB-546](https://linear.app/myblueton/issue/HYB-546) step C following [HYB-545 line 28](https://github.com/myblueton-sw/hybrid_billing/blob/5156deb22fca1cfc4c4f321f75d704013ea79b4f/docs/features/HYB-545/design.md#L28). Root owns modules/invoicetax/discount*.go, the private apps/api/server/invoicetax.go adapter and its discount tests, this folder and the wiki. Base 7fd8054f plus uncommitted HYB-547 tax.go blob 4b300bfc and HYB-548 invoicetax.go blob f0437e8e. Claude Fable reviews financial accuracy, boundaries and contract. Synthetic fixtures only. No public route, persistence, freeze, real approvals, tax policy, provider or issuance changes.

## Scope

One calculation covers one document (the validated candidate digest), one explicitly supplied jurisdiction and one synthetic profile version. In the private HYB-548 server path retain its current authorization and evidence checks. The existing answer workspace, scoped candidate digest and cost checks also cover discount evidence. Only trusted supplemental fixtures assign an optional discount ID to each line. Require every line of a discounted document to attest the same jurisdiction. Require each discount to declare the matching document, jurisdiction, version, currency, scale, rate, rounding boundary, treatment and basis. This pilot accepts only half-up profiles and the explicit proportional largest-remainder rule. No mixed jurisdictions or rates in one call. Production eligibility authority remains deferred.

Only positive minor-unit discounts of kind discount enter allocation. Payments, withholding and unrelated credits have no effect on the taxable base and are refused as discounts. No double application to an already adjusted price is authorized. Each line may belong to at most one discount, each discount must have a unique ID and a nonempty eligible set. Require exact membership by line ID. Split a multi-group discount upstream into explicit disjoint amounts. Refuse missing, duplicate or orphan IDs, conflicting basis or treatment, unresolved target treatment, excess and zero eligible weight atomically. Eligible treatments are taxable, exempt and zero-rated. Other unresolved lines keep the whole document unpriced under step A. Preserve existing behavior when no discount or assignment is present.

## Arithmetic and checks

Group within the document by discount ID under the declared constraints. For discount D, weight each eligible line by its original quote q in its own basis. Use exact big integers for W = sum(q) and D × q. Refuse D > W. Assign floor(D × q / W), then distribute remaining units in descending remainder order, breaking ties by ascending immutable ID. Zero weights receive nothing. Retain OriginalMinor, DiscountID, ShareMinor and AdjustedMinor by stable line ID. Calculation lines carry adjusted QuoteMinor. ErrDiscount rejects invalid adjustments before any hold return. Valid shares remain visible with unresolved non-target lines but no splits or total. Keep raw rated amounts reconciled before adjustment. Compute tax once through HYB-547 on the adjusted quotes, retaining inclusive gross and exclusive net. Tax rounding remains per profile across the applicable taxable basis, independent of discount membership. Never mix document residuals or rewrite supplier costs. Bound lines and discounts by the existing 10,000 line limit. Return no partial result on validation or calculation errors.

At scale two use 11000 and 1100 minor units. Check 110 inclusive less 11 gives net 90, tax 9 and gross 99 at synthetic 10%. Exclusive 110 less 11 gives net 99, tax 9.90 and gross 108.90. Check ties, full discounts, extreme products, split documents and cross-group refusals. Run at least 1,000 seeded rational oracle and permutation comparisons, sample server tests including permission checks, package source guards, race, vet, docs and a separate fail-fast API suite. Actual results belong in the verification record.
