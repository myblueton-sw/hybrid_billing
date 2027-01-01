---
type: ImplementationPlan
title: Invoice tax determination and tax-inclusive pricing
description: Handoff for the billing team to distinguish supplier cost, quoted price, tax authority and customer invoice totals.
status: draft
ticket: HYB-545
updated: 2026-12-29
---

# Invoice tax determination

[HYB-545](https://linear.app/myblueton/issue/HYB-545/plan-invoice-tax-determination-for-inclusive-and-exclusive-prices) records the owner's 2026-12-29 KST direction to leave a plan and a ticket for implementation elsewhere. This draft is the only repository deliverable. Keep February open. No rate, dependency, jurisdiction, software change, external connection or deployment is approved.

## Where tax belongs

At `2d28d7331cb9120999a7fd2a12d9ba40bd0b14fa` the [planning record](../../planning/v1.16/planning-reconciliation.json#L651) assigns final tax and numbering to the ERP when it issues the document. [Self-issuance policy](../../planning/v1.16/planning-reconciliation.json#L770) remains a separate decision.

| Current evidence | Proposed responsibility |
| --- | --- |
| [MSP charges](../../../apps/api/server/demo_portfolio_billing.go#L104) sum rated lines. [Demo portal](../../../apps/api/server/demo_portfolio_portal.go#L45) supplies a literal zero tax. | Keep supplier FOCUS costs and their tax evidence intact. Track separately whether procurement tax is embedded, a distinct charge, excluded or unknown. Reconcile to the supplier document before using a tax-sensitive cost basis. Never add the same supplier tax twice or copy it as customer sales tax. |
| [ERP submission](../../../apps/api/server/financialdocument.go#L128) binds charge to net and checks expected tax. [Receipt](../../../apps/api/server/financialissuancesource.go#L50) binds confirmed amounts. | For ERP issuance, carry the quote basis and reconcile expected amounts with accepted net, tax and gross. An inclusive quote needs a validated split before a net-only submission. If unavailable, hold the submission. A mismatch requires review and renewed approval. Never tax an accepted ERP gross again. |
| [Draft sums](../../../modules/issuance/drafts.go#L89) count all lines in total and exclude tax lines from the plain amount. [Issue checks](../../../modules/issuance/issue.go) include statutory review. | For self-issuance, resolve tax after allocation, rating and applicable adjustments, before approval and freeze. Write net and tax components once. Preserve existing statutory checks. Internal Showback has no automatic sale or tax event. Route an actual intercompany sale through its own issuer policy. |

## Proposed decision and calculation

1. Bind each charge to the authenticated workspace, selling entity, buyer, issuer, transaction location evidence, effective contract revision, service tax category, currency and tax point. Payer identity alone cannot determine the buyer. Resolve an explicit inclusive or exclusive price basis per effective line, inherited from the approved contract when unambiguous. Keep the original amount and its basis. Conflicts and missing basis block affected finalization.
2. Select one authority per issuance route. For self-issuance use a reviewed local rule set or an approved external determination. For ERP issuance the accepted ERP document governs. A complete authoritative split must reconcile to the declared basis and currency. Never silently switch authorities after failure. Keep pending, unsupported, exempt, zero-rated, out-of-scope and reverse-charge results distinct with reasons. Unknown tax must never appear as zero.
3. Record adjustments in their own price basis. Allocate document discounts to eligible lines using the approved rule before calculating affected bases. An unrelated credit or payment cannot silently lower taxable value. Apply exact decimal or rational arithmetic and an approved currency scale, rounding mode and rounding level. Keep tax components separate by jurisdiction, rate and treatment. Reconcile residual minor units within each eligible group using a recorded stable line order. Preserve each inclusive gross and each exclusive net. Block unrepresentable splits and unsupported partial or compounded taxes.
4. Freeze the inputs, authority receipt or rule version, tax point, basis, adjustments, rounding evidence, line components and totals with the approval. Recheck actor and tenant access on every use. Resolve protected evidence by scoped reference. Expose only authorized customer details. Changes before issue invalidate affected approvals. Issued documents stay immutable. Corrections reference the original and record the applicable correction rule and tax point. Bound reversals by the remaining original components. Reuse the same operation identity on retries and reconcile ambiguous provider responses before resubmission.

### Synthetic acceptance examples

The following examples assume one fully taxable component at an illustrative 10% and two decimal places. They establish arithmetic only. For exclusive pricing calculate tax on net and add it. For inclusive pricing divide gross by 1.10, round net under the example policy and take tax as the remainder.

| Quoted amount or event | Net | Tax | Gross |
| --- | ---: | ---: | ---: |
| 110.00 inclusive | 100.00 | 10.00 | 110.00 |
| 110.00 exclusive | 110.00 | 11.00 | 121.00 |
| Both lines on one supported document | 210.00 | 21.00 | 231.00 |
| Credit 11.00 inclusive against the first line | −10.00 | −1.00 | −11.00 |
| Remaining first line after that credit | 90.00 | 9.00 | 99.00 |

For two exclusive lines of 0.05 each, half-up per line yields 0.02 total tax. Half-up on the combined base yields 0.01. Require explicit policy and prove that the posted lines match the chosen result. Split documents use their approved rounding boundaries. Gross equals net plus indirect tax. Track any withholding, payments and balance due separately.

## Decisions for the receiving team

- Review South Korea, each supported US state and local jurisdiction, the UAE and Saudi Arabia separately. Confirm registration, sourcing, customer status, service classification, exemptions, effective dates and correction rules with a qualified reviewer for each transaction type. Require dated sources and approved examples before enabling any profile. Language, currency and a regional label cannot select a rule.
- Evaluate the open-source Go [GOBL SDK](https://docs.gobl.org/introduction), [price inclusion and rounding](https://docs.gobl.org/draft-0/bill/tax) and [totals](https://docs.gobl.org/draft-0/bill/totals) as calculation references, accessed 2026-12-29 KST. Its document-level inclusion category needs a mixed-basis test. Compare against existing exact arithmetic and an ERP or specialist adapter. Check release, license, offline operation, jurisdiction gaps, update ownership and evidence replay before selection. No provider or legal coverage is assumed.
- Confirm [open decisions](../../handoff/2026-12-02-build-out-handoff.md#L80) on precision, source authority, retention and live providers. Resolve supplier tax recoverability and contractual pass-through independently. Keep historical drafts and issued evidence readable without reinterpreting old zero values.

## Implementation sequence for separate authorization

Each row is future work. Scope implementation tickets and branches separately. Use synthetic fixtures, including an isolated copy for any close or issuance. No real data or tax calls.

| Order and dependency | Scope and acceptance | Verification and independent review |
| --- | --- | --- |
| 1. Approved profile and authority | Billing inputs and exact calculation. Test the table, mixed treatments, absent evidence and boundary dates. | Focused numeric fixtures and invariant checks of line and total conservation. Finance and data accuracy. |
| 2. After 1 | MSP freeze, issuance and ERP reconciliation. Refuse stale approval, cross-tenant references, duplicate effects and mismatched receipts. | Focused issue, restart, concurrent retry and correction tests. Finance, storage, permissions and contract review. |
| 3. After 2 | Invoice preview, customer portal and downloads. Show price basis, net, tax by treatment, gross and balance consistently. Preserve original and replacement. | Compare the same issued snapshot across UI, export and ERP. Check ownership, corrected history and unknown-tax display. Finance, access, screen and owner review. |

Implementation, jurisdiction approval and runtime verification remain pending.

## Planning review

2026-12-29 KST, mac_mini, HYB-545 proposal on base `2d28d733`. Independent billing and numeric review of the plan against the cited ERP, issuance and planning sources passed without blockers. Jurisdictional compliance and working software were outside this review.
