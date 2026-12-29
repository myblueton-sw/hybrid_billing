---
type: Design
title: Offline calculation of invoice tax
description: Synthetic single-component price splitting and document rounding for HYB-546 step A.
status: draft
ticket: HYB-547
updated: 2026-12-29
---

# Offline calculation of invoice tax

[HYB-547](https://linear.app/myblueton/issue/HYB-547) implements [HYB-546](https://linear.app/myblueton/issue/HYB-546) step A from [HYB-545 lines 24–43](https://github.com/myblueton-sw/hybrid_billing/blob/5156deb22fca1cfc4c4f321f75d704013ea79b4f/docs/features/HYB-545/design.md#L24-L43). Base 7fd8054f. Root owns modules/invoicetax, this folder and the wiki module index and overview. Claude Fable independently reviews design and change. No connection to rating, approvals, storage, tenant data, APIs, providers or issuance. No user data or shared state. Production profile approval, eligibility, discounts, credit caps and corrections remain separate.

## Synthetic contract

One Calculate call covers a single synthetic document, jurisdiction and currency. Supply a profile with three uppercase currency letters, explicit scale 0–9 (pointer, nil refuses), a positive rate in parts per million up to 1,000,000, half-up and PerLine or PerBasisGroup rounding. Bounds are pilot limits only. One to 10,000 lines each have unique ASCII token ID, matching currency, nonnegative int64 minor units in the declared scale, inclusive or exclusive basis, treatment and reason token. Tokens are 1–64 letters, digits, hyphens or underscores. Reject missing or invalid input, unsupported modes, partial and compound requests, overflow or duplicates atomically. Never infer a profile.

Taxable lines use the one profile rate. Exempt and zero-rated lines have explicit zero tax and retain the quote as net and gross. Synthetic out-of-scope and reverse-charge have no tax amount pending policy, as do pending and unsupported treatments. Preserve all reasons and original quotes. If any amount is unresolved, return classification only for the whole document with no splits and no totals, preventing a misleading partial allocation. Separate zero and absent with optional splits. A successful classification alone is never a completed calculation.

## Exact arithmetic and validation

For exclusive lines allocate tax using quote × rate / 1,000,000. For inclusive lines allocate net using quote × 1,000,000 / (1,000,000 + rate). Use math/big.Int for products and division. Quotients fit the quote and each remainder is below 2,000,000 so even 10,000 summed remainders fit int64. Reject only unrepresentable final amounts for valid input. Test exclusive 92,233,720,368,548 minor units at 100,000 ppm for tax 9,223,372,036,855 and inclusive 9,223,372,036,855 for net 8,384,883,669,868 and tax 838,488,366,987. Round half up per line or sum remainders within each taxable basis and award the rounded residual count by descending remainder then ascending ID. Derive the complement and check all sums for int64 overflow. Return canonical ID order without modifying inputs. No shared residuals between calls. HYB-546 row C explicitly partitions by basis in addition to jurisdiction, rate and treatment. PerBasisGroup is a synthetic opt-in to that partition. At 10%, exclusive 0.05 plus inclusive 0.06 therefore yields 0.02 tax. Reject pooled mixed-basis rounding requests and any unspecified boundary.

Test 110 inclusive and exclusive at 10% for combined net 210, tax 21 and gross 231. Check the 11 inclusive credit magnitude and remaining 99 by subtraction only. Two 0.05 exclusive prices yield 0.02 line tax or 0.01 group tax. Verify treatment states, unresolved holds, malformed profiles, limits and overflow. Compare at least 1,000 deterministic cases to an independent rational oracle and permutations. Run source guards, package tests, race and vet, documentation checks and wiki review. These examples confer no statutory authority.
