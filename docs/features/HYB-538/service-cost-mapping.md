---
type: Design
title: Service cost attribution, showback and chargeback
description: Product requirements and proposed design for connecting provider scopes to services, responsible organizations, contracts and consolidated statements.
status: draft
ticket: HYB-538
updated: 2026-12-30
sources:
  - resource: assessment.md
  - resource: ../../planning/v1.16/requirements.md
  - resource: ../../planning/v1.16/domain-contracts.md
  - resource: ../../handoff/2026-12-02-build-out-handoff.md
  - resource: ../../../modules/organizations/types.go
  - resource: ../../../modules/relationships/types.go
  - resource: ../../../modules/sharedpool/types.go
  - resource: ../../../apps/api/server/sharedpoolcommands.go
  - resource: ../../../apps/api/cmd/hb-aws-connect/workspace_sources.go
  - resource: ../../../apps/api/cmd/hb-aws-connect/workspace_store.go
---

# Who used a service, who bears its cost and who may be billed?

On 2026-12-28 the owner identified service mapping across organizations and query scopes as a core requirement for Showback and Chargeback, requested automatic and manual mapping, and asked for a product plan before implementation. This draft extends [HYB-538](assessment.md). The owner has not approved posting, external issue, or any commercial policy. All amounts and identities below are synthetic.

## 1. Product decision

A service is a named business capability, for example Checkout. One service may use multiple providers. One provider account may support several services. A customer may buy several services on different terms. The connection proves what an operator can read. A dated service assignment explains consumption. An approved contract component or internal policy determines what may be charged.

Introduce a shared mapping function between normalized cost evidence and existing allocation and rating. Do not create a second invoicing engine. An administrator should configure a recurring rule once, preview its impact, then resolve only changed or ambiguous costs in subsequent months. A recipient can trace their own total to the service, scope, period and calculation without seeing other customers.

| Outcome | Reader and question | Permitted effect |
|---|---|---|
| Simulation | Analyst testing a rule or changed denominator | Isolated delta against a pinned baseline, no published facts |
| Showback | Service owner reviewing actual or provisional consumption | Read-only cost statement, no claim, balance, journal entry or invoice |
| Chargeback | Finance assigning approved responsibility inside a legal entity | Separate approved allocation and balanced internal posting with reversal reference |
| Customer billing | Seller billing an eligible contracted buyer | Independently rated and approved draft, then existing issuance controls |

A service may appear in Showback and a financial path. Showing a cost never consumes the right to allocate it. Do not convert a published Showback report into a posted charge by toggling a mode. Reuse its evidence for a separately authorized run.

## 2. Starting point and missing integration

Evidence is the HYB-538 working tree at base `17ab0824` including local changes on 2026-12-28. Recheck local files before implementation. [HB-14](../../planning/v1.16/requirements.md#hb-14-조직-배분과-공유-풀) requires full-pool conservation and explicit residuals. [Domain ownership](../../planning/v1.16/domain-contracts.md) and the existing modules constrain the design.

| Existing capability | Reuse and gap |
|---|---|
| [Private collector](../../../apps/api/cmd/hb-aws-connect/workspace_sources.go) and [cloud queries](../../../apps/api/cmd/hb-aws-connect/providers.go) | Results group costs by account, subaccount, service, currency and month. A grouped total cannot recover missing project tags, charges, usage intervals, credits or supplier lines. Capture normalized evidence before aggregation. |
| [Private records](../../../apps/api/cmd/hb-aws-connect/workspace_store.go) | Customer, fixed monthly contract and unissued draft IDs are local. They need an explicit validated crosswalk to authoritative parties, revisions and billing profiles. No promotion by matching names. |
| [Organization](../../../modules/organizations/types.go) and [relationship](../../../modules/relationships/types.go) | Reuse legal entities, internal units, payer, direct/resale and effective groups. A view group can overlap. Multiple cost recipients require a split within an allocation pool, never overlapping exclusive membership. |
| [Pool model](../../../modules/sharedpool/types.go), [commands](../../../apps/api/server/sharedpoolcommands.go) and [residual arithmetic](../../../modules/allocation/residual.go) | Reuse run purposes, staged chunks and approval checks. Model service ownership and authorized input membership upstream. Check precision and negative amount support before adapting. |
| [Claims](../../../modules/claims/types.go), [pricing](../../../modules/pricingpolicy/binding.go) and [closing](../../../modules/closing/types.go) | Preserve consumption, rate revisions, close and correction ownership. The private UI has no proven end-to-end integration here. |

## 3. Walkthrough and first-use experience

1. **Connect a source.** Show authenticated organization, selected read scope, report version, coverage, invoice availability, last success and missing dimensions. Display a count of discovered children separately from the count included. Opening a local CSV enables a preview only.
2. **Map services.** Within Costs → Allocation, show the month, currency, unresolved amount, affected rows and next action. Group identical unresolved scope signatures. Select an existing service or create one with an owner, effective dates and cost center. With no source, link to connection setup. With no contract, allow Showback.
3. **Preview changes.** Show the matching evidence and before/after amounts for every affected period and owner. The operator can assign just this item, create a dated rule or split a shared service. Require a reason for overrides. Saving a single exception never trains a recurring rule.
4. **Review Showback.** Drill from organization → service → source → cost component → explanation. Show provisional, incomplete, unassigned and excluded amounts explicitly. Offer a recipient-safe export. Suppress unauthorized parent totals and unrelated split recipients.
5. **Prepare Chargeback or customer billing.** Show a readiness checklist per complete pool. Link each failure to its resolution. An independent reviewer approves the exact result and document grouping. Require a separate authorized action for posting or issue.
6. **Close and correct.** Keep a read-only original and a linked difference view. A dispute identifies the original charge, affected rule revision and settlement route. Show pending, reversed, replaced and acknowledged states.

The home worklist shows periods with changed sources, unassigned costs, conflicting rules and outstanding approvals. A user with one scope lands on its latest available month. An empty month explicitly shows missing coverage, never a zero bill. Personal view hides customer actions until the user chooses customer billing with sufficient rights.

## 4. Proposed records and identities

All keys include the authenticated workspace. IDs use provider namespaces and immutable internal identifiers. Masked labels, display names, emails and truncated account numbers cannot be join keys. Time ranges are half-open. Retain effective time separately from recorded time.

| Record | Identity and essential fields |
|---|---|
| Source scope revision | Provider, native organization, billing account, child kind and ID, parent revision, selected coverage, authorized principal reference, export identity, schema version and availability of each dimension |
| Source cost revision | Provider charge identity or approved stable partition and row identity, delivery revision, raw evidence pointer, billing and charge periods, original units, signed amounts, currency, type and provenance of dimensions |
| Service revision | Service ID, accountable unit, optional product reference, owner, active interval and retirement reason. A product can price multiple services. |
| Assignment rule revision | Predicates, service or pool target, effective range, reason, author, reviewer, approval state and expected previous revision |
| Responsibility revision | Service, consuming organization or customer, cost center, allocation basis, internal route or eligible contract component and billing profile, effective interval |
| Attribution decision | Source revision and slice, candidates, rule path, result or hold reason, service, policy revision and exact weight. Preserve discarded candidates for authorized explanation. |
| Run and shares | Purpose, periods, manifest, mapping and hierarchy snapshots, pool, denominator, basis, currency, algorithm, shares, residuals, approval digest and publication revision |
| Statement lineage | Share or rating entitlement → statement line → internal posting or draft group → issued reference → correction chain. Retain links across aggregation. |

A credential rotation need not change cost identity. Multiple connections to one provider charge are alternate evidence, never extra spend. Select authority by approved coverage and revision policy. An organization export and project export with uncertain overlap stay on hold. Repeating identical rows within a file may represent real consumption. A content hash alone cannot decide duplication. Replacement cumulative deliveries supersede the same covered partition atomically. Append only certified incremental partitions. Retain displaced evidence.

## 5. Matching rules and manual decisions

Build the authorized scope inventory first. Examples include AWS payer and linked account, Azure subscription and resource group, Google billing account and project, OCI tenancy and compartment, and SaaS organization and team. A destination storage project is not necessarily the consuming project. Each adapter must declare which fields were actually received. Absent fields never behave as wildcards.

| Order proposed for ownership | Behavior |
|---|---|
| Eligibility gate | Reject foreign workspace, revoked authority, outside dates or uncertain coverage before evaluating rules. Overrides cannot bypass this gate. |
| Approved exception | Exact source occurrence and interval. On source replacement require revalidation. |
| Direct assignment | Match immutable resource ID, then leaf scope, then an explicitly inheritable ancestor. A new child is held unless approved inheritance covers new children. |
| Approved tag rule | Require the configured key, namespace and value. Preserve original case and any approved normalization. A name similarity is a suggestion only. |
| Explicit shared target | Send the remainder to an approved pool only when its coverage predicate matches. Otherwise retain as unassigned. |

Within the winning rank, collapse identical outcomes but store every reason. Incompatible outcomes create a conflict. Record shadowed lower rules. Make broad direct rules that shadow tag assignments visible before approval. Never choose by creation order. Run a second, independent lookup for the dated responsibility and contract. Multiple eligible contracts need a component selector or a reviewed split. No eligible contract holds customer billing but leaves cost attribution available.

For each source slice, resolve the responsible party using consumption time. For example, a project moves on the 16th. Costs through the 15th use the old owner and later usage the new one. A monthly aggregate spanning both requires finer data or an approved proration rule. A fixed fee follows its own contract term. A linked refund follows its original allocation. An unlinked credit requires review. Historical edits produce a new revision and impact preview.

## 6. Allocation, reconciliation and settlement

Use separate views of BilledCost for supplier reconciliation and EffectiveCost for economic explanation. Select one approved basis per pool. Do not sum the two or count commitment purchases and covered consumption twice. Keep supplier tax, credits, fees, discounts and rounding as separate components. Supplier invoice detail substantiates the invoice and never adds a second copy of usage.

For every workspace, authoritative scope partition, period, basis and currency, require the following equality before publication.

```text
signed source total = excluded with reason + eligible amount
eligible amount = assigned shares + operator absorption + explicit unassigned balance
weighted share = distributable amount × target weight / complete pool denominator
```

- Partition input once. Preserve the existing direct, tag, ratio, usage, reservation and common-cost step order. Steps divide a finite amount. Each consumes only its designated portion. Freeze membership and the full denominator before processing any chunk.
- For percentage splits under 100%, retain the remainder. Above 100%, refuse. Do not normalize incomplete percentages. Relative weights may normalize against the full positive sum. Missing usage, zero denominator, negative weights or cyclic shared dependencies hold the pool. Never default to equal shares.
- Compute in exact decimal or rational units. Pin the allowed quantum, signed rounding mode, tie policy, rounding stage and residual beneficiary. Refuse financial use if any is undefined. Round once at the approved stage and post the difference explicitly. Use stable target IDs for ties. Carry precision unsuitable for an existing interface as a blocker. No implicit FX conversion or summing unlike currencies.
- Reconcile each supplier invoice by issuer, billing account, invoice ID, billing interval and currency. Preserve multiple invoices per account, provisional IDs and explanatory adjustments. Unexplained differences block affected finalization. An approved internal basis differing from invoice cost needs an explicit bridge.
- For internal settlement, pair each receiving debit with an equal clearing credit per posting currency. Reverse the signs for a credit. Require approved accounting destinations. A cross-entity transfer has no automatic internal route.
- For customer billing, evaluate seller responsibility, contract version, eligible components, pass-through, markup, allowances, FX, tax and rounding independently. A directly paid provider cost is visible but excluded from resale. Separately contracted services may still be eligible. Record a zero-priced entitlement with its reason.

## 7. Invoice grouping and controls

Resolve the legal document key before consolidation. Match workspace, issuer, buyer, payer, currency and path, then check recipient, authorized billing profile, period, terms, tax treatment and required purchase order. Split incompatible groups and show why. Different providers may share one draft only if authorized. Different contracts require explicit consolidation policy. Preserve breakdowns by service, source, contract and original supplier invoice. Supplier invoice grouping remains independent from customer document grouping.

Freeze source, mapping, responsibility, denominator, FX, rates, permissions required for action and reconciliation evidence in a run digest. Refresh checks current permissions again. A changed dependency invalidates pending review. Reject self-approval and stale revisions. Stage a full pool, validate counts, conservation and completeness, then publish once. Do not expose a subset of a failed pool. Unresolved inputs can appear in provisional Showback with a residual but cannot silently disappear at posting.

Use durable uniqueness for the economic entitlement across retries, revisions, overlapping scopes and alternate financial routes. The identity includes workspace, authoritative economic occurrence, covered share interval and component obligation. For every authoritative occurrence and obligation, serialize reservations on a common base revision and enforce atomic exclusion of intersecting covered units across internal and external routes. Use canonical half-open intervals in original quantity or exact allocation units, with a single indivisible unit for a non-splittable entitlement. Preserve the coverage index across source replacements and rule changes. Concurrent reservations [0,60) and [40,100) cannot both commit. Adjacent [0,60) and [60,100) may commit if eligible. Only approved linked corrections can adjust prior consumption. Different run IDs or new rule IDs never authorize a second consumption. Reserve the eligible share and commit the decision, postings or draft link, audit event and outbox atomically within the owning boundary. For separate stores use a durable reservation with idempotent acknowledgement and compensation. Block reuse on unknown outcome. Query by external reference before any retry.

Correction before finalization replaces a draft with audit history. After posting or issue, create a linked reversal or delta and obtain fresh approval. A full reversal negates the exact posted shares, operator amounts, FX entries and residuals without recalculation. A partial correction compares the approved new result with the net posted history. A change after close cannot rewrite a sealed month. Route through the approved reopen or next-period adjustment policy. Show the impact on all related shares, statements and supplier differences.

## 8. Worked acceptance example

Assume one legal entity, USD, one monthly period, no FX or tax, and a policy allocating support 60/40 by approved usage. These are test inputs.

| Evidence | Checkout | Analytics | Pending | Source |
|---|---:|---:|---:|---:|
| AWS linked account usage | 100 | 0 | 0 | 100 |
| AWS linked credit | −10 | 0 | 0 | −10 |
| Google project usage | 0 | 40 | 0 | 40 |
| Shared support | 18 | 12 | 0 | 30 |
| SaaS team with no rule | 0 | 0 | 5 | 5 |
| Total | 108 | 52 | 5 | 165 |

The first Showback explains USD 165 and creates no posting. A manual exception assigns the SaaS team to Analytics for this month only. After review, Checkout owes 108 and Analytics 57 internally. The approved Chargeback debits 108 and 57 and credits clearing 165. A retry posts zero additional entries. A revised support amount of 25 changes shares to 15 and 10. After close the approved correction credits Checkout 3 and Analytics 2 and debits clearing 5. The original 165 remains visible and net cost becomes 160.

In a separate resale scenario from [the original acceptance case](assessment.md#a-synthetic-acceptance-case), AWS net 90 at an agreed 10% markup yields 99. The customer's directly paid 40 remains visible with zero provider resale. A separate eligible seller service of 6 gives a pre-tax draft of 105 if grouping permits. Otherwise show drafts of 99 and 6. This is an alternative route, not an additional charge on the internal example.

## 9. Roles, operation and data protection

The server derives workspace and actor from the session. Source operators manage connections. Mapping editors propose changes within authorized scopes. Reviewers see all affected pool members or escalate to a reviewer with that scope. Finance approves and posts under separate permissions. A service owner sees only authorized receiving shares. Customer exports exclude other parties, supplier margin, credentials and raw tag dictionaries. Enforce the same filters on list counts, search, detail, exports, history and background work. Deny inaccessible and missing IDs indistinguishably.

Keep evidence references, versioned inputs, author, reason, decision time and audit events. Never copy access tokens into mapping records. Recheck at execution, approval, publication and download. A revoked viewer cannot fetch a historical statement. A change to availability of required evidence places dependent decisions on hold under retention policy.

Index source scope and validity, rule target and interval, and reverse dependencies by revision. Reject overlapping exclusive assignments in the committing transaction. Evaluate distinct scope signatures in batches, then join to charge slices. Use stable pagination and resumable staging with fenced workers. A retry cannot publish an incomplete denominator. Display unmatched signed and absolute amounts, conflict counts, stale approvals and reconciliation gaps per currency. Never let positive and negative exceptions cancel the worklist.

## 10. Delivery and acceptance

Each proposed increment needs its own authorized ticket and branch. Dependencies HB-02, HB-09 and HB-12 from HB-14 must be traced before delivery. Sizes describe risk and scope, not elapsed time.

| Increment | Boundary and prerequisite | Acceptance and review |
|---|---|---|
| A. Source inventory (M) | Normalization and collector evidence before service aggregation | Parent/child overlap held, replacement replay stable, unknown dimensions visible. CMP, data and tenant review. |
| B. Service assignments (M) | A, organizations and relationships | Effective moves, same-rank conflicts and single-item exceptions produce explainable results. Tenant and contract review. |
| C. Showback (M) | B, authorized projections and allocation screen | Synthetic example shows 108, 52 and 5 pending, zero writes to financial ledgers. Verify desktop, mobile and recipient isolation. |
| D. Shared pool settlement (L) | C, sharedpool and allocation modules. Higher risk from full denominator and signed precision. | Shuffle order and vary worker count with identical shares. Zero denominator holds. Interrupt staging and restore without partial publication. Financial and DBA review. |
| E. Internal Chargeback (M) | D, approved posting destination and claims | Balanced 165 posting, concurrent retry consumes once, permission revocation before commit blocks. Financial and tenant review. |
| F. Customer drafts (M) | D, organizations, pricing and draft authority | Direct 40 excluded. Compatible 105 consolidates, changed payer splits, no issue. Billing and contract review. |
| G. Close and correction (M) | E or F for the enabled route, closing and corrections | Preserve original, apply −5 once, stale approval fails and unknown delivery is reconciled. Financial, tenant and operational review. |

For a signed half-even test fixture, split +0.01 and −0.01 equally. With a cent quantum, both half-cent shares independently round to zero. Assign the signed residual to the approved operator target. Reverse each recorded result and verify zero by target and currency. This fixture does not select a production rounding policy.

Additional release cases include negative credits larger than current consumption, zero usage, missing currency, mixed time zones, inaccessible foreign target, expired contract, repeated manual save and competing reviewers. For every case verify the source-to-statement explanation, effect count, reason and recovery action.

## 11. Decisions and evidence still needed

Confirm with product and finance before enabling the affected step. The [earlier handoff](../../handoff/2026-12-02-build-out-handoff.md) lists D03 precision, D05 export authority, D06 retention and D07 provider evidence. Check their latest disposition before relying on any provisional value.

- Which source wins an overlap, when is a month complete and which vendor dimensions are reliable?
- Which services may inherit new children, who can authorize a split, and which denominator and residual beneficiary apply?
- Which internal basis, posting destination, FX date and precision apply? Which entities require an external invoice?
- Which contracts may consolidate, and when does a late adjustment reopen a month?

Start with Showback for one complete period and a replayable evidence trail. Enable either financial route only after its own prerequisites are approved. No customer invoice or ERP transaction is authorized by this document.

**Verification.** UNVERIFIED for runtime implementation. This document defines proposed behavior and expected results, not an implemented feature.

Design review PASS for workspace isolation and recipient visibility. Financial and DBA design review passed after clarifying signed residuals, exact reversals and exclusion of overlapping claims. These results cover the proposal only.

## Portfolio demo integration for HYB-538

Scope is the local synthetic portfolio, with no external delivery. Root owns the change on fix/HYB-538-portfolio-mobile-context. Reviewers cover money, visibility, API and interaction. Reuse the existing authenticated sample actors and shared pool engine. Do not change the MSP close, production grants or historical source exports.

- B08 explains Showback by team or affiliate. I01 identifies internal Chargeback separately from the unapproved cost preview. Keep the provider, account, service and eligible organization filters into internal details. Support named combinations of permitted teams or affiliates and services through the existing filters. These are views, never grants or posting batches.
- One review unit per primary demo tenant, profile and historical month across all providers. The enterprise basis is assigned billed cost. For the group use only the existing included share, rounded per account, for internal cost reporting within each affiliate. Keep remaining cost explicit. No intercompany sale, second markup, ERP, payment or posting to accounting. Leave February preview-only. Personal costs remain read-only and MSP retains its separate commercial route.
- In the primary training workspace only, the full administrator can submit the complete unfiltered month. Only the existing independent demo reviewer can approve the exact reviewed digest in a separate step after viewing the per-beneficiary amounts and provider breakdown. Reject unknown/altered identifiers, restricted actors, alternate tenant and stale scopes. Never trust input amounts. Persist the source references, unit, account, service, provider, cents, reviewer, timestamps and digest under the authenticated ledger path using the existing lock and atomic file writer. Verify on load and reject inconsistent state. Use the shared pool chargeback workflow on approval, require each target and sum to match. Replays cannot create another statement. Do not auto-approve any month.
- Validate on synthetic current data with all-provider and provider cuts, restricted scope, excluded feeds, exact totals and independent review. Verify mobile layout in Korean, English and Arabic. No close in February.

## Managed allocation targets and dated policies

2026-12-30 · HYB-538 · mac_mini · 73346427. The owner authorized merging #969 (verified at this base) and requested real creation and management of organizations, affiliates and service groups in the four-month demo, period-specific policies, an unambiguous detail view, browser checks and Claude Fable review. Keep February open. Root owns server, portfolio UI, copy, test and wiki integration. Independent review covers money, data, permissions and the demo API. Claude leads visual design. This work does not authorize another merge.

- Bind a revisioned directory to the authenticated sample ledger and enterprise or group profile. Only the direct full training administrator manages it under the existing lock and atomic ledger writer. Validate server-generated IDs, names, divisions, selected receipt accounts and profile membership. Support create, rename or edit, and retire unused custom targets. Existing fixture units stay addressable. Do not grant access through assignment. Preserve the original restricted scopes and show no management data to scoped users.
- A service group contains explicit account lines selected by service and provider. A dated group policy assigns those lines once to a team or affiliate and sets the included internal percentage. A unit-wide policy applies to the remaining lines of that unit. Reject overlapping policies at the same level, including intersecting groups. Months are inclusive. Use positive integer percentages up to 100, cents rounded per account. Defaults remain enterprise 100% and group 15%. Supplier totals stay constant. The remainder stays with the source budget. Keep the original business service dimension.
- Apply the same decision to each period of trend, Showback, Chargeback, CSV, review and approved basis. Bind applied rule and custom unit data to the decision digest. Reject changes that affect requested or approved periods, including indirect changes. Keep existing unmodified approval hashes readable. No MSP close, production organization provisioning, intercompany invoice, ERP or posting. February is always preview-only.
- The supplied detail showed two selected affiliates but only one amount. Identify the open unit beside its cost, show the selected result total separately and explain the included share and remaining amount with policy dates in one responsive breakdown. Adopt the labelled facts of the [GOV.UK summary list](https://design-system.service.gov.uk/components/summary-list/) and toolbar and numeric alignment of the [Carbon table](https://carbondesignsystem.com/components/data-table/usage/) consulted 2026-12-30. Avoid repeated single-record panels, decorative borders and unrelated budget status in billing details.
- Check dated assignment and conservation, cross-profile and stale rejection, approval locks and replay, responsive detail and management flows. Browser verification uses an isolated copy of the training workspace.

### Verification and interpretation

The independent financial and scope review found an out-of-scope recipient in the previous-period workload key. The corrected projection uses the authorized owner in each period. The restricted history test and the independent recheck passed. Claude Fable 5.2 confirmed the corrected policy terminology, source-grant limit and scoped metadata handling. Scoped Go tests covered directory persistence, overlap, locked basis, conservation and restricted history. TypeScript and portfolio result checks passed. The shared style test still reports an existing duplicate in customer-invoices.css outside this work.

Browser checks used synthetic November 2025 through February 2026 data in an isolated primary training copy. The administrator created a team, an affiliate, account groups and dated policies. For each month the two columns per profile below are Showback cost and included Chargeback share in USD. These are example totals after editing the sample, not posted charges.

| Month | Enterprise cost | Enterprise share | Group cost | Group share |
| --- | ---: | ---: | ---: | ---: |
| 2025-11 | 32,837,803.42 | 32,469,185.59 | 11,424,419.85 | 1,729,797.61 |
| 2025-12 | 38,934,858.09 | 38,487,937.12 | 13,248,368.14 | 2,008,735.43 |
| 2026-01 | 45,826,134.01 | 45,826,134.01 | 14,531,113.35 | 2,179,667.06 |
| 2026-02 | 51,580,958.76 | 51,542,335.72 | 16,038,551.31 | 2,459,652.78 |

In the browser the administrator submitted December Group and a separate reviewer inspected both AWS accounts and approved the month. CB-2025-12-D0001 showed 53,700.47 on 214,801.87 at 25%. January retained its approved basis. Both February previews remained open. Platform FinOps showed 71,728.51 on 110,351.55 at 65%. Mirae Cloud Labs showed 107,740.15 on 359,133.81 at 30%. The test did not modify the original workspace.

The January AWS example separates the two-affiliate cost of 274,311.53 from Mirae Retail at 183,183.09, including 27,477.46 of internal share. The December accounts were assigned elsewhere. A zero December value for Retail reflects ownership, not necessarily zero usage. The current trend does not separate reassignment from usage changes. SKU detail is available in analysis. Policy justification, the accountable owner of the remaining amount and an external accounting trail are not established by this demo.

Fable verified the rendered selection totals, rates, periods and approval states. Its mobile Arabic amount alignment finding passed after isolating each number inside its direction-aware container. English and Arabic details fit the 390 px browser viewport. The Arabic names for Showback and Chargeback still need glossary validation. Owner acceptance is pending.

### Enterprise cost trace design

HYB-538 · 63329884 · mac_mini. The owner requested the #972 merge, then traceable Showback and Chargeback detail with usage versus allocation changes and four months of browser validation. Root owns demo_portfolio projection, trace tests, portfolio detail, analysis UI and wiki. Independent financial, data and permission review and Fable design and rendered checks apply. No writes to allocation, approval, MSP, supplier or ERP data.

- Use the existing tenant and source grant, resolved per month. In internal profile detail show the original source budget (receipt owner), resolved beneficiary, account, policy dates and rate. The beneficiary bears the included share, rounded once per account. The original budget retains the difference under the existing demo rule. Consolidate both when identical. Identify provisional versus approved, with document ID. This is internal responsibility only. No external payment or posting. Reuse the selected account facts, tags, units, resources and reference for drill-down.
- Compare adjacent months at constant selection. An account entering or leaving contributes its full current or negative previous assigned cost as allocation change. For continuing accounts compare matching service, SKU, unit and resource using previous average billed cost per measured unit, rounded to cents per matched line. Show usage as an estimate, residual as rate, mix or unmeasured changes. Unknown units, ambiguous keys, missing previous usage and new or retired items stay in the residual. Include rate-only changes separately as a change to internal share at current cost, never add them to supplier cost. First month has no comparison. Reconcile to displayed cost deltas. Track ownership changes even inside the selected set. Show an aggregate bridge in trend and comparison, and per-account history in detail including departures.
- Full administrators may see the adjacent owner and source information. For restricted readers require the existing source grant, retain only authorized current facts, redact cost-center and policy names, omit previous evidence for hidden owners and label movement as scope change without revealing the counterparty. Preserve account, provider and service selection and historical zero-result details. Sums in integer cents. Keep non-internal views unchanged.
- Use labelled horizontal summaries, a compact account selector and expandable usage evidence following the existing Carbon and GOV.UK references. Keep readable at 390px, keyboard operable in Korean, English and Arabic. Verify with synthetic four-month data including ownership transfers, policy-only changes, conservation, authorization and first period. Leave February preview-only.

The independent design review passed with exact signed rounding and preservation of departed rows required. Fable identified gaps in the prior screenshots. Adopt its four labelled summary facts, five-row cost reconciliation, account table even for one result, inline expandable usage evidence and labelled mobile rows with isolated numbers. Show the selected scope total independently. Keep the rule percentage impact separate from the cost bridge.

Fable passed the revised design. The summary shows assigned cost, included internal share, remainder and approval status. Compare prior cost, allocation movement, estimated usage, residual and current cost. Rate impact equals the difference of separately rounded shares at current cost. Rechecked [Carbon expandable rows](https://carbondesignsystem.com/components/data-table/usage/) for the keyboard disclosure.

### Enterprise trace verification

2026-12-30 · HYB-538 · mac_mini · feat/HYB-538-cost-trace on 63329884. The authorized merge of #972 matched its expected tree on main. The following results apply to the new trace branch and an isolated synthetic ledger. Amounts are USD. No external posting or February approval was performed.

| Period | Mirae Cloud Labs assigned | Internal share | Commerce assigned | Internal share |
| --- | ---: | ---: | ---: | ---: |
| 2025-11 | 161,346.21 | 40,336.56 | 1,228,726.12 | 860,108.29 |
| 2025-12 | 214,801.87 | 53,700.47 | 1,489,736.60 | 1,042,815.63 |
| 2026-01 | 0.00 | 0.00 | 1,689,626.94 | 1,689,626.94 |
| 2026-02 | 359,133.81 | 107,740.15 | 1,942,781.02 | 1,942,781.02 |

Browser PASS for monthly selection, Showback and Chargeback in both profiles. December Labs increased by 53,455.66 including estimated usage of 45,084.05 and other changes of 8,371.61. Both accounts left in January. In February the Labs share plus the Retail and Logistics remainders of 170,470.31 and 80,923.35 balanced to assigned cost. The January G01-aws round trip to Cost Explorer returned 183,183.09. Its assignment changed while metered GPU hours rose from 2,884 to 3,289.

January Commerce showed the rate effect of 506,888.09 at current cost. February Commerce increased by 253,154.08 after departures of 102,036.43 to Platform FinOps, usage of 105,264.15 and other changes of 249,926.36. Browser checks included trend, comparison, single-account navigation, expandable evidence and Korean, English and Arabic layouts. The February statements remained unapproved.

PASS for the scoped Go trace, directory history, internal statement, filter and boundary tests, API build, TypeScript check and 13 style and portfolio result tests. Independent design and source review passed including the prior-rate visibility correction in demo_portfolio_trace.go and TestCostTraceScope. Fable reviewed the design, financial presentation, wording and rendered desktop and 624 px layouts. Owner acceptance remains pending.

Fable confirmed no clipping in the six separate 390 × 844 English and Arabic viewports. The full-page image repeated a pinned header during stitching. Remaining presentation issues are the Arabic placement of a separator beside the prior percentage and organization name, a rightward recipient arrow in RTL and a separator before wrapped quantity differences. These are not a native-language sign-off.

### Organization and product mapping review

2026-12-30 · HYB-538 · 63329884 plus the trace branch. The owner asked whether per-affiliate organization trees and product and service assignments are needed and requested cross-review. Claude Fable and an independent financial and permissions reviewer agreed that the existing demo cannot express this. This is a design assessment, not implemented functionality.

- The directory in apps/api/server/demo_portfolio_directory.go lines 113–171 and 222–248 accepts affiliates under one group, teams under predefined divisions, groups of billing accounts and one recipient per account per month. A single internal percentage determines the amount shared with that recipient. It cannot split a product consumed by several teams on one account.
- Keep the legal entity and its dated organization tree separate from the product and business service catalog. Each organization needs a stable tenant-scoped ID, a valid parent in the same legal entity and cycle checks. End-date a moved team or relationship and preserve its predecessor. Distinguish the owner of the service, its consuming teams and the budgets that pay.
- Map each charge revision once to a service, a shared pool or an unresolved queue. Flag ambiguous matches. Preview dated consumer weights and the retained budget before independent approval. For example, on USD 100 with 80% recovery and 60/40 usage, teams bear USD 48 and 32 and the source retains USD 20. Assign any rounding remainder deterministically. Sum only final shares at leaf level. Never add parent rollups or Showback to Chargeback.
- Freeze the hierarchy, service mappings, policy and basis for approved periods. Recheck source and recipient grants for each period. An assignment cannot grant access to a sibling, historical owner or parent total. Separate reporting across legal entities from intercompany postings. No such postings were verified.

### Phase one · common scheduled cost basis

HYB-538 · 2026-12-30 · mac_mini · main 5589aa3d after the owner-authorized #976 and #977 merges. Scope is the scheduled primary training tenant's portfolio, all four months and operating profiles. See [service-wide review](assessment.md#organization-allocation-impact-across-the-service). Root owns demo_portfolio server, focused tests, affected portfolio components and wiki. Independent review covers financial conservation, data, tenant, permissions and read contracts. Fable reviews interpretation and browser evidence. No production provider, manual preview promotion, organization hierarchy, new charging policy, ERP or approval action.

- Use one verified scheduledExport input set per refresh. Preserve its origin digest and existing serialized MSP receipts, historical corrections, versions and approval records. For primary non-MSP reads and internal actions derive a companion view from those same validated source rows, never from live customer sales or separate generated costs. Fail closed if the shared input is missing, invalid or differs from the stored snapshot. Keep independent offline demos and alternate tenant isolated.
- Each USD account-month has exactly one provider and source revision. Preserve the two accounts per provider. Keep 19 billed providers separate from CoreWeave quantities and Databricks estimates. Derive deterministic demo attribution by existing enterprise workload and affiliate membership, stable weights and exact largest-remainder distribution of cents and quantities. Ensure every billed parent has coverage including personal. Do not multiply evidence across profiles or present demo quantities as measured team usage. Carry service, SKU, tag, unit and original evidence into the allocated receipt. Separate source account ID from allocation ID in filters, counts and exports. Preserve restricted grants before exposing parent identifiers. New source totals and receipt IDs are not permission grants.
- Preserve legacy directory and saved views as validated defaults, with new writes and approvals in a distinct namespace. Leave prior fixture approvals on disk, never confer them on changed costs. Keep tenant switching, internal submission and review on the same basis. No writes to historical bills. Only unfiltered, eligible months may be submitted. February stays open.
- Reconcile whole-profile totals per parent and period to the scheduled source before projection. Keep filtered scope and detail totals distinct. Expose the scheduled basis, distinct billing account count and selected assigned cost in the common header, with a compact explanation of exclusions, simulated assignment and approval separation. No unrelated redesign. Reuse the existing labelled summary and controls. Test source integrity, changed input, restrictions, full denominator, trends, allocation and approval isolation. Browser-check portfolio menus, representative filters and source-to-statement handoffs. Use a copy for testing.

Design correction after independent review. Both submission and approval must re-read the scheduler, reject invalid or changed MSP snapshots and bind the companion origin and algorithm version into approval evidence. Preserve complete-month coverage by unique allocation identity, references and costs before review. Retain AccountCount as allocation line count. Return parent IDs only after source and recipient grants. Never send unrestricted totals or hidden parent IDs to restricted readers. Fable requested a distinct visible account count, scoped assigned amount and whole source cost with a short disclosure. Label repeated rows as allocations, including the summary that sums Services. Preserve existing API fields, adding optional reconciliation metadata. Restricted readers see only authorized counts and costs.

Both bounded design corrections passed before implementation. The common amount row uses the existing portfolio style. It shows distinct authorized billing accounts separately from allocation counts. The source total is available to full readers only.

#### Phase one implementation and validation

The primary scheduled ledger now derives the three additional profiles from the same verified input as the MSP ledger. The scheduler checks daily coverage and pins the delivered revision. The account and month are the attribution boundary. The existing demo workload topology determines eligible recipients. Within each account, stable positive demo weights split cost and quantity separately by largest remainder. Allocation references bind source evidence and recipient. The service rejects missing, duplicate, negative, stale or nonconserving input rather than posting a correction automatically. Legitimate credits and replaced periods still require a separate revision policy. There is no production migration. Approved MSP commercial documents remain on their existing basis.

The independent finance and access reviewer passed the implementation against 5589aa3d. The separate namespace covers internal approvals, directory and saved views. February workload reassignment still uses the existing organization mapping. Claude Fable 5.2 inspected six desktop and mobile screenshots and identified an ambiguous Korean label for assigned cost. The Korean and Arabic labels now use the detail view's assigned-cost terms. Fable confirmed the correction in source. The implementer checked the updated labels in Chromium. This is not human language or owner acceptance.

Chromium used an isolated copy of the primary demo. The 168 account-month inputs include 38 billed accounts each month plus two usage-only and two estimate accounts. The independent check summed SQLite cost inputs of kind input, compared them to the MSP receipt snapshot, and checked the account amounts in all 16 downloaded Cost explorer CSVs. No variance was observed.

| Period | Source and each unfiltered profile in USD |
| --- | ---: |
| 2025-11 | 335,665.00 |
| 2025-12 | 477,829.00 |
| 2026-01 | 596,299.00 |
| 2026-02 | 647,636.00 |

The browser opened every portfolio navigation entry for each month and profile. It compared the rendered common row and the API costs to the source and checked native trends and account breakdowns. It did not audit every table cell, operator tool or separate portal. Three AI tab checks initially read the prior panel. Waiting for the active tab resolved all three. A browser download timeout was resolved by continuing the remaining downloads in a fresh session. In February AWS had 23,433.96 USD across both accounts and 710.12 USD on the first. Group G01 showed 30,340.44 USD assigned and 4,551.08 USD internal share in both views. Enterprise T01 showed 20,343.29 USD assigned and fully shared. MSP calculated customer charges were 716,848.17 USD. No February close, approval or issue was performed.

The same source need not give the same AI attribution. February MSP includes 173,166.59 USD assigned to AI business services. The other profiles have no explicit AI evidence in this input. GPU and vector usage without a confirmed purpose is excluded from confirmed AI cost. Mobile header checks at 390 pixels covered Korean, Arabic and English. Scoped Go tests, TypeScript and portfolio results tests passed. A shared style test failed on an unchanged numeric font weight in modules/onboarding/setup/erp-guide.css at line 8.

#### Navigation terminology review

The [profile labels](../../../apps/console/src/app/portfolio-model.ts) mix an attribution method with a navigation destination. The [internal view](../../../apps/console/src/app/PortfolioInternal.tsx) presents assigned cost separately from the internal share. The [MSP allocation view](../../../apps/console/src/app/PortfolioSources.tsx) compares pre-markup costs by service and customer. This review recommends naming the task or cost owner in navigation and keeping Showback and Chargeback discoverable in search and help.

[IBM Cloudability](https://www.ibm.com/docs/en/cloudability-commercial/cloudability-premium/saas?topic=setup-cloudability-cost-sharing-in-cloudability) directs operators to Cost Sharing for rules and Explorer for results. [Microsoft Cost Management](https://learn.microsoft.com/azure/cost-management-billing/costs/allocate-costs) separates Cost allocation from Cost analysis. [AWS Billing](https://docs.aws.amazon.com/ko_kr/awsaccountbilling/latest/aboutv2/view-cost-categories.html) uses Cost Categories for classification. [Google Cloud Billing](https://docs.cloud.google.com/billing/docs/reports?hl=ko) distinguishes usage reports from invoice detail in the cost table. These are examples of specific tasks, not exact equivalents of internal accounting.

| View | Proposed destination | Amount to emphasize |
| --- | --- | --- |
| MSP B03 | Cost allocation | Allocated cost before markup, with customer and service tabs |
| Enterprise B08 | Costs by team | Assigned cost |
| Group B08 | Costs by affiliate | Assigned cost |
| Enterprise and group I01 | Internal cost statements | Estimated share before approval, approved share afterwards |
| MSP B08 and I01 | Monthly settlement and Invoices | Customer charges and issued documents |

The independent terminology reviewer agreed with these distinctions. Approval covers the full month and does not post an ERP journal. This naming recommendation changes no navigation labels or routes.

#### Navigation label implementation

2026-12-30 · HYB-538 · mac_mini. The owner authorized merging #980 and applying the reviewed terminology across menus and details, fixing the ERP type token and checking Korean, English and Arabic in the browser with Fable review. Main c33790f1 contains the expected merge tree and wiki. No financial action or additional merge is authorized.

Use cost allocation for the MSP workflow and allocation policies for the group editor. Show team or affiliate costs for internal reporting. Separate estimated and approved internal shares from external customer invoices. Keep the operator processing run distinct from the read view. Keep screen IDs, links, contracts and calculations stable. Preserve discovery through specialist search aliases. Reuse the existing navigation layout and the references above. Root owns console copy, related tests, ERP token, glossary and wiki. Independent technical writing and Fable review cover meaning and fit. Check desktop and mobile in three languages against an isolated demo. February must stay open.

#### Navigation verification

The group policy entry now opens the existing policy directory for authorized administrators. It omits cost-list filters and shows a route to affiliate costs when administration is unavailable. The internal cost breakdown uses assigned cost consistently. The statement detail shows the approval state beside its month or document. The reviewer action identifies the complete month and all units and providers. The [glossary](../../ui/terminology/product-glossary.md#portfolio-cost-labels-hyb-538) records the terms. The ERP guide uses shared typography tokens.

Root verified the demo in Chromium in Korean, English and Arabic. The four portfolio profiles covered 90 menu and language combinations. The operator workspace covered 26 menu destinations per language, including the service cost view under allocation. The sample contract name containing “chargeback” is stored data. Search aliases, policy navigation, scoped detail links and the ERP guide were exercised. February G01 displayed 30,340.44 USD assigned and 4,551.08 USD internal share. T01 displayed 20,343.29 USD for both. No approval, close or invoice action was performed.

Claude Fable 5.2 reviewed rendered screens. Its blocking findings on policy navigation, the cost column and the approval fact passed targeted review after correction. The policy detail exceeded its 342 px content area by 25 px at a 390 px viewport. Wrapping brought all three languages within bounds. Fable confirmed the English and Arabic first row and actions fit. The independent terminology reviewer passed the corrected approval scope and glossary. Type checking and 88 scoped tests passed. The affected 27 tests and nine style checks passed after the respective corrections. These checks cover navigation and selected details, not every conditional action. Native-language and owner acceptance remain separate.

### Phase 2 · affiliate organizations and shared products

HYB-538 · mac_mini · eaccf6c4. Root owns the demo portfolio server, console, focused tests and wiki. Independent review covers money, access and snapshot consistency. Claude Fable leads the screen review. No MSP invoice changes, posting or February close.

Use the primary training group's existing administrator-only revisioned directory with dated organization nodes under an affiliate. A node has one immutable parent in the same entity. Limit validity to the parent interval and reject loops. A transfer requires a successor. Match an existing source allocation ID (provider account and workload), product and business service to a service owner and weighted consumers within that affiliate. Keep source budget distinct. Reject overlapping account rules, repeated targets, missing references, invalid dates and shares other than 100%. Use monthly boundaries only. The source owner keeps the balance.

For each month before any filtering, split cost and quantity by deterministic largest remainder in stable target order. Allocate the rounded whole recoverable amount across attributed costs. Report allocated quantities as estimates. Keep unique recipient line IDs and original source references. Reuse the same lines for the assigned totals, history, cost explorer, analysis, unit detail, CSV and approval. Select descendants as a union. Never create a second source bill. Bind the organization paths, product, service owner, weights, basis and terms to the existing approval digest. Refuse changes affecting submitted months. Keep restricted enterprise and other tenants outside this group directory.

Expose the organization tree and dated product allocations from group management. Offer a cost and recovery preview, retained balance and per-recipient shares. Check four periods with two consumers, parent plus child selection, overlapping periods and existing policies. Exercise multilingual desktop, mobile and RTL. Compare full totals and selected lines. Keep February unapproved.

#### Phase 2 verification

In an isolated copy of the primary training tenant, the administrator created a three-level hierarchy under G01. Rule D0009 links the G01-vercel source to a shared service owned by D0006 and two recipient products in D0007 and D0008. The recipients take 60% and 40% of cost at an 80% recovery rate. Both the service owner and the recipients belong to the selected affiliate. The original budget holds the remaining cost. A product is a label on a rule. The demo supports whole percentage weights, up to 16 distinct recipients and inclusive monthly terms.

| Month | Assigned USD | Internal share USD | Remaining USD |
| --- | ---: | ---: | ---: |
| 2025-11 | 4,845.00 | 3,876.00 | 969.00 |
| 2025-12 | 6,897.00 | 5,517.60 | 1,379.40 |
| 2026-01 | 8,607.00 | 6,885.60 | 1,721.40 |
| 2026-02 | 9,348.00 | 7,478.40 | 1,869.60 |

Root checked the parent and child union in Chromium across home, affiliates, explorer, analysis, affiliate costs and statements for each month. February statements showed 4,487.04 and 2,991.36 USD. A product filter returned 5,608.80 USD assigned. The first recipient CSV included the product, 60% weight and 4,487.04 USD. The browser performed no approval, posting or close. February remained open. Korean, English and Arabic checks covered the organization and allocation screens at 390 px. Statement checks covered Korean desktop and English and Arabic mobile.

The independent reviewer checked financial conservation, scope and approval integrity. After correction the review passed large recipient lists, history keys, frozen review details and bounded nested requests. Focused Go tests exercised those paths and existing directory and cost projections. The approval test used a temporary fixture. Type checking, portfolio result tests and shared style checks passed. Claude Fable 5.2 reviewed the design and seven renders, flagged inconsistent remaining cost terminology, then passed the four corrected renders including the rule ID and recovery rate. Owner acceptance and review of live data remain outside this demo verification.

### Independent catalog and metered organizational allocation

HYB-538 · mac_mini · b7fa8ec4. Root owns the demo portfolio directory, allocation, trace, console, tests and menu guide. Independent design and implementation review covers amounts, access, persistence and contract changes. Claude Fable leads UI review.

Keep the primary Group training tenant administrator boundary and revision lock. Maintain independent named products and services with stable IDs. Services define a usage unit. Record nonnegative whole monthly readings independently for each service, product and organization, including explicit zero. A blank month is missing. The demo FOCUS account rows lack suborganization measurements, so these are separate operator-entered meter readings. Keep allocated FOCUS quantity distinct. Reject deletion of referenced entries, duplicate readings and unit reinterpretation.

Link rules to catalog IDs while retaining legacy rules. Fixed rules use percentages. Metered rules use the month reading over selected recipient total. Reject missing data and zero totals, omit zero recipients, round cost and estimated usage by stable largest remainders, then prorate the rounded internal share. Reject positive shares below one cent. Bind all readings including zeros and labels to each monthly approval. Recalculate open periods on edits without changing closed periods. Check four months in a demo copy, the assigned and internal views, changes, CSV and invalid cases. Leave February open.

#### Metered example

The primary Group demo copy uses two product records and one service measured in requests. An administrator recorded monthly usage for Search and Checkout in Chromium and linked the existing Vercel source to the catalog. The recovery rate is 80%. The table shows directly assigned cost and internal share in USD, excluding the portion retained by the source from the internal share.

| Month | Search / checkout requests | Source cost | Search cost | Checkout cost | Search share | Checkout share |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| 2025-11 | 300 / 700 | 4,845.00 | 1,453.50 | 3,391.50 | 1,162.80 | 2,713.20 |
| 2025-12 | 500 / 500 | 6,897.00 | 3,448.50 | 3,448.50 | 2,758.80 | 2,758.80 |
| 2026-01 | 750 / 250 | 8,607.00 | 6,455.25 | 2,151.75 | 5,164.20 | 1,721.40 |
| 2026-02 | 800 / 200 | 9,348.00 | 7,478.40 | 1,869.60 | 5,982.72 | 1,495.68 |

Root compared the parent and child union, each recipient detail and linked internal statement in all four periods. The February CSV included 800 of 1,000 requests and the 5,982.72 USD internal share. Changing Search alone to 400 requests produced 4,985.60 USD for Search and 2,492.80 USD for Checkout. Restoring 800 restored the original share. The browser issued no approval or close. February remains open.

Readings are operator-entered whole numbers up to one trillion per month. A service unit is immutable while referenced. The existing directory limit is 128 entries, including the master records and usage series. The existing 16-recipient limit applies to both allocation methods. A billable line must receive at least one cent. The estimated allocation of a provider quantity is distinct from the usage driving the calculation.

Claude Fable 5.2 passed the design direction and separately reconciled six rendered Korean screenshots, including the estimated FOCUS quantity and the operator readings. The independent change reviewer flagged the first positive reading after a zero month. The correction attributes the prior source cost at the new weight to the allocation change and the residual to the source change. The reviewer passed the bounded correction. A temporary test fixture verified that submitted monthly readings, including zero-consumer identities, cannot be rewritten.

The scoped Go tests passed. The trace correction used a reduced test build with only catalog, trace and schedule test files compiled after the larger compilation stalled under local memory pressure. The console passed 13 result and shared-style tests. TypeScript reported no diagnostics for the seven affected screen files. The full console type check was interrupted under memory pressure. The three management screens fit a 390 px browser viewport in Korean, English and Arabic. Native language and owner acceptance remain separate.

### Meter collection from FOCUS

HYB-538 · mac_mini · 17251627. Root owns the training schedule reader, common group ledger, catalog UI, tests and menu guide. Independent review covers finance, tenant, data and contract risks. Claude Fable reviews the operator flow.

While verifying the existing primary demo archives, group consumed quantities by billing account, subaccount, resource and normalized tags before any synthetic allocation. Keep the month, unit and receipt digest. Reconcile each account to its verified total. Preserve the existing cost snapshot and its digest. No live tenant ingestion changes. A changed frozen source still fails the existing revision check.

Administrators can replace a manual reading with a saved FOCUS selector for that service, product and organization. Require a billing account and exact service unit. Optional subaccount, tag key and value, and resource conditions intersect. Derive whole monthly usage on the server from verified sources inside the organization term. Reject duplicate ownership of a source group across automatic readings and forged values. Missing months are distinct from explicit zero. Reuse approval locks and bind rule, receipt and quantity evidence. Never re-add the meter source cost. Keep manual meters and existing approvals compatible. Verify four months of assigned cost, internal statements, changes and negative cases. Leave February open.

The primary group administrator sees the available source groups in the existing monthly usage editor. The server accepts a selector without client quantities, then rebuilds monthly inputs on directory load. Metered approvals bind the selector, source digest and matched row count, including zero-quantity readings. The whole-unit service constraint still applies. Verified inputs are from the training scheduler. Live credentials, fractional meters, cross-unit conversions and retroactive replacement of locked sources are outside this increment.

The independent design and change reviewer passed the finance, scope and evidence checks. Scoped Python schedule tests passed without the database fixture, and the scoped Go run passed with unrelated test files excluded using a local overlay. Eight UI files had no TypeScript diagnostics. The console results and token tests passed. Chromium verified duplicate-source rejection, a four-month mapping from two AWS accounts to shared Redis costs, both recipients and parent rollups on the cost and statement pages, and the CSV evidence. The existing AWS policy blocked another split on the same cost. The February recovery rate in this scenario is 80%.

| Month | Measured hours, search and payments | Assigned USD | Internal USD | Retained USD |
| --- | --- | ---: | ---: | ---: |
| 2025-11 | 85 and 5,440 | 1,659.97 | 1,327.98 | 331.99 |
| 2025-12 | 121 and 7,744 | 2,363.02 | 1,890.42 | 472.60 |
| 2026-01 | 151 and 9,664 | 2,948.89 | 2,359.11 | 589.78 |
| 2026-02 | 164 and 10,496 | 3,202.77 | 2,562.22 | 640.55 |

Removing the search resource condition changed February search usage to 328 hours and its charge to 77.64 USD. Restoring it returned the charge to 39.42 USD. Both pages agreed. Group statements stayed unsubmitted and MSP February remained open. This scenario ran in an isolated copy of the demo.

Claude Fable 5.2 passed the design and reviewed five rendered screens, including Arabic, reconciling the February allocation and identifying a potential mix-up between measured and estimated usage. The statement now labels the ratio input and the estimated output separately. Chromium checked that distinction, the CSV account and the corrected Arabic heading. The meter editor fit a 390-pixel viewport in Korean, English and Arabic. The source unit stays literal. This is not owner screen acceptance.

### Portfolio cost reading order

HYB-538 · mac_mini · 5f1c7bc1. Root owns console portfolio results, styling, focused tests, the menu guide and Chromium checks. No ledger, rate, authorization or approval changes. The independent billing reviewer validated using current and previous trace totals including departed accounts, server-selected split rows and actual prior costs only. Use exact cent differences. Never add rate effects twice or infer a prior charge.

Claude Fable 5.2 reviewed the four initial renders and specified a full-width summary, recipient, period comparison, nonzero effects and collapsed methods. [Microsoft Cost Management](https://learn.microsoft.com/en-us/azure/cost-management-billing/costs/cost-analysis-common-uses) groups by service and resource. [Google Cloud Billing reports](https://docs.cloud.google.com/billing/docs/reports) compare filtered periods. Keep the existing drill-down and signed changes, without extra charts competing with the amount. Preserve genuine zero balances, approval status and restricted-scope notices. Hide unavailable comparisons and empty movement categories. Acceptance covers the same four scheduler months, a split source, customer settlement and both internal views, including narrow and RTL layouts. February must stay open.

The explorer now keeps the server selection for split sources. Its previous second filter omitted rows whose allocation ID differed from the source. In the isolated demo, the February search allocation under G01-redis showed 0.00 USD in the old result and 49.27 USD in the scope total. The new detail agrees with the total. Product allocation links carry the recipient, month and source. Settlement retains approval status and separate whole-month controls.

Chromium checked November 2025 through February 2026 in the same demo without writes. The search allocation reconciled across the explorer, product split, affiliate cost and internal statement. The customer view reconciled across explorer, allocation and settlement.

| Month | Search assigned USD | Search internal USD | Search retained USD | C0001 allocated USD | C0001 charges USD |
| --- | ---: | ---: | ---: | ---: | ---: |
| 2025-11 | 25.54 | 20.43 | 5.11 | 247.90 | 267.45 |
| 2025-12 | 36.35 | 29.08 | 7.27 | 351.16 | 378.76 |
| 2026-01 | 45.37 | 36.30 | 9.07 | 465.79 | 502.48 |
| 2026-02 | 49.27 | 39.42 | 9.85 | 534.06 | 576.12 |

February remains open. The earlier three MSP months are issued. The browser checked the empty result reset, account calculation, source evidence and 390px layouts in Korean, English and Arabic. Independent financial review passed. Claude Fable 5.2 passed eight rendered examples, including the narrow RTL explorer and the Korean internal statement. The explorer's redundant ID row was then consolidated into its heading and existing disclosure and checked in Chromium. The four views use the available width and show period comparisons only with evidence. The eight touched TypeScript components passed targeted diagnostics. Result, amount, evidence and style token checks passed after replacing a literal weight with a type token. These checks cover the demo portfolio, with owner acceptance pending.

### Remaining portfolio views · HYB-538

Starting from #989 (ce418688, mac_mini), use one monetary summary per scope. Keep full-customer totals distinct from contract subtotals and selected invoices. Show only identified cost effects and non-zero adjustments, with raw evidence and method available on demand. Preserve filters, permissions, source limits and all processing states. Test November through February in the isolated portfolio without closing February.

Claude Fable 5.2 reviewed six baseline views against the internal statement. It identified competing totals, unlabeled contract rates and distant amounts. The [Google Cloud cost table](https://docs.cloud.google.com/billing/docs/how-to/cost-table) informs the period and invoice drill-down. [Azure cost analysis](https://learn.microsoft.com/en-us/azure/cost-management-billing/costs/cost-analysis-common-uses) informs grouping by service. Use neutral full-width layouts with compact controls. Independent financial design review requires filtered list totals, matched document identity and prior cost only when available.

Chromium verification used the isolated four-month demo. The unfiltered home and cost trend agreed in MSP, enterprise, group and personal views. November, December, January and February were USD 335,665.00, 477,829.00, 596,299.00 and 647,636.00 respectively. For each month we checked all six analysis tabs, GPU filters, tag totals, AWS collection detail, combined AWS and Vercel scope, reset, MSP review queues, customer and contract totals, organization and affiliate screens, personal accounts and statements. The three issued months each matched the sum of five C0001 invoices across two contracts. February was not settled. The two February contracts accounted for USD 404.80 and 171.32 in calculated charges. February GPU and vector records without verified AI use remain separate from confirmed AI costs.

The independent reviewer caught a missing invoice summary import and confirmed its restoration. Nine component diagnostics, twelve scoped rendering tests and nine style checks passed after tokenizing invoice automation settings. The previous local API lacked the settings route. A current binary using an isolated copy showed the disabled settings state. No automated issuance, ERP write or month close was performed. Claude Fable 5.2 passed desktop and representative narrow Korean and English views. A full-page capture of a fixed Arabic modal was misleading. Fable passed the bounded recheck with native 390 × 844 viewport captures and the computed RTL disclosure direction. Document DEMO-340001 matched the selected USD 173.37 row. The review covered readability and document identity, with full totals checked separately in Chromium. Owner acceptance remains pending.
