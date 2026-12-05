---
type: Design
title: Commitment completeness, provider reconciliation, prepaid and recovered balances, commitment versions, more provider events and billing use for W-19
description: Records what of W-19 exists after HB-210 and designs source completeness against a counted manifest, reconciliation with the provider invoice, linkage of usage to commitments, exclusive treatment of a commitment benefit and another discount, provider prepaid balances and per-customer recovery, commitment versions, credits, refunds, exchanges and shared usage as facts, a payer-month snapshot across commitments, approved inputs, a per-workspace lock and index, a journal, rights, commands, reads, screens and billing use, as fifteen steps with conservative root defaults and owner questions.
status: draft
ticket: HYB-211
updated: 2026-12-05
tags: [HYB-211, W-19, commitment]
sources:
  - resource: ../HB-210/plan.md
  - resource: ../HB-210/verification.md
  - resource: ../HYB-209/design.md
  - resource: ../HYB-205/design.md
  - resource: ../HYB-215/design.md
  - resource: ../HYB-199/design.md
  - resource: ../HYB-203/design.md
  - resource: ../HB-159/plan.md
  - resource: ../../contracts/billing/source-pricing-and-cost-obligations.md
  - resource: ../../architecture/data-ownership/source-relationship-bindings.md
  - resource: ../../planning/v1.16/planning-reconciliation.json
  - resource: ../../handoff/2026-12-02-build-out-handoff.md
  - resource: ../../ui/terminology/product-glossary.md
  - resource: ../../ui/design-system/terminology.md
---

# HYB-211 design

Written on 2026-12-05 in `/private/tmp/hyb211d` (branch `feat/HYB-211-design`; written at main `44c32515`, revised after design review round 1 at main `5b2ed0f5`). Design and step plan only; no product code. Marks: **F** fact read in code or records at that revision, **A** assumption, **U** unknown, **D** decision proposed here, **R** root default under the owner's delegation (section 3). Every **R** is "root default, changeable", is repeated as an owner question in section 11, and is provisional for the register HYB-453 (`docs/handoff/2026-12-02-build-out-handoff.md:14`). Structure, step format and review classes follow [the HYB-215 design](../HYB-215/design.md) and [the HYB-209 design](../HYB-209/design.md). The [HYB-203 design](../HYB-203/design.md) is cited at main `5b2ed0f5`.

# 1. Goal and acceptance

**Goal.** Make provider commitment results usable from billing without inventing, dropping or double counting money:

- a customer charge from a commitment exists only when every provider fact for its payer account and month is complete, sealed, reconciled with the provider invoice and linked to the usage it covers;
- a usage row covered by a commitment is billed once, through the commitment, and never discounted again by another rule;
- prepaid purchases are tracked as balances stated by the provider and recovered per customer, never recovered twice;
- scope changes, moves, exchanges, cancellations, credits, refunds and shared usage are kept as facts and corrected only by new revisions;
- every input that moves money is approved by two people, and every unresolved input holds instead of billing a guess.

**Acceptance criteria (ticket level).**

1. **COM01 completeness.** A period revision is derived only from a counted normalize run and records its count key, run and manifest. It seals only while that run is still counted and usable; a run with partial CSV errors is never counted, so nothing is derived from it, and the refusal names the error count.
2. **COM02 reconciliation.** A payer-month snapshot is complete only when the provider-document reconciliation run of that payer account and month is ready, and in the purchase month the upfront fee is explained by a `commitment_purchase` line equal to the purchase amount.
3. **COM03 linkage and stacking.** Usage that names a commitment the facts do not cover, a used line whose usage does not exist, and usage naming an unknown commitment each hold the snapshot until corrected or dismissed by two people. A covered usage row is excluded from rating and claimed under the commitment, so no other rule can discount or bill it again.
4. **COM05 balances.** A provider-stated prepaid balance that differs from the recorded purchase, transfers, refunds and amortized parts holds the period. At the end of the term the balance must reach zero. Recovered amounts per customer are recorded by two people across periods and never exceed the purchase.
5. **COM07 stepwise computation.** Facts, snapshot, allocation, sale, conversion and rounding run in one fixed order. Each result names the digests of its inputs, and a change to any input makes later results stale instead of changing them.
6. **COM08 rounding and FX.** Each charge is rounded once; the difference between the sum of rounded charges and the rounded exact total is recorded and bounded. Conversion uses only a released HYB-209 snapshot, and a prepaid recovery line never uses the monthly rate.
7. **COM09 approved inputs and exposure.** Attribution, allocation policy and sale policy are two-person approved versions. A customer charge is claimed once, so no second issuance is possible. A customer sees only its own charges.
8. **Commitment versions and events.** Scope changes, moves, exchanges, start and end within a month, cancellation and correction after cancellation are covered. So are excess usage, concurrent commitments sharing usage, credits and refunds. Each is shown in the AUD-DB-09 event matrix under all, partial and no upfront payment.
9. **Persistence, rights and screens.** Every write survives restart through one journal whose replay re-judges every invariant. Another workspace's commitment, snapshot or policy is indistinguishable from a missing one. Screens show what can be done first and never show unknown as zero.
10. **Independent verification.** A DBA and QA, separate from the author, verify the above at system level.

# 2. Facts

## 2.1 The ticket text (F)

The ticket was read on 2026-12-05 with `scripts/linear_workspace.py show HYB-211`. It says that HB-210 left `modules/commitment` uncalled, lists the scope of this design, and says it is "Blocked on owner decisions listed in docs/features/HB-210/verification.md: real commitment samples, who bears unused cost, the benefit rate passed on, the policy for negative savings, recovery from some customers. Not started; no machine claimed."

**What is still true.** Nothing imports `modules/commitment` (a search for its import path over `*.go` finds nothing).

**What has changed.**

- **State.** The ticket is In Progress with label `machine:macbook_pro`. Under the owner's delegation (`docs/handoff/2026-12-02-build-out-handoff.md:14`; HYB-209 design section 3), the five owner decisions become root defaults (section 3) and no longer block design or module work. Billing use stays synthetic-only until the owner decides (R2).
- **FX ticket name.** The ticket names "HB-208" for FX versions. HB-208 delivered `modules/fx`; its follow-up is HYB-209, which owns conversion for billing and the COM08 groups ([HYB-209 design](../HYB-209/design.md) 4.5).
- **Ticket scope beyond the brief.** The ticket also names the pool and payer-account snapshot across commitments, cost-linked against independent price readiness, a lock and an index per workspace, independent DBA and QA, and AUD-DB-09. All are designed here (4.1, 4.6, 4.11, 7.12).

## 2.2 Requirement sources (F unless marked)

| ID | Meaning used here | Evidence |
| --- | --- | --- |
| HB-19 / W-19 | Consume provider commitment results (benefit, used and unused, offsets); no purchase optimisation, no recomputed amortisation; unit of computation is installation, payer account, shared pool and period; customer results final only after the pool's snapshot is complete; no hourly facts from monthly totals | `docs/planning/v1.16/planning-reconciliation.json:514-541`; `docs/features/HB-210/plan.md:16` |
| COM01–COM09 | The case texts are not in the repository (**U**). Their meaning is taken from the HB-210 restatement of what was not delivered | `docs/features/HB-210/plan.md:30`; `planning-reconciliation.json:534` |
| DB-09 / AUD-DB-09 | Event matrix per payment option: full, partial, no upfront; utilisation 0 and 100%; excess; concurrent commitments; start, end and move within a month; scope change; late credit; refund or exchange; correction after cancellation; negative savings; FX change; partial CSV errors. Unsupported events are recorded with a reason | `docs/features/HB-210/plan.md:19`; `docs/features/HB-210/verification.md:32-53`; `docs/architecture/data-ownership/source-relationship-bindings.md:193` |
| FA-11 | `Commitment`, `CommitmentVersion` (effective time, sharing scope, state), `CommitmentSourceCharge` (purchase, usage, offset, correction), `CommitmentPeriodCost`, `BenefitAttribution` | `source-relationship-bindings.md:179-193` |
| SP-01 | Selling methods; savings from provider values; a loss never raises a rate and needs acknowledgement (PC-02); fee on unused is its own setting; a recovered prepay is not billed again; unattributed amounts are never billed automatically; stacking groups prevent a second discount on discounted cost | `docs/contracts/billing/source-pricing-and-cost-obligations.md:17-37` |
| SP-02 | Provider guards: never add usage effective cost and commitment fee again; never sum Azure actual and amortized; never double-deduct credits; missing values stay null with a reason; extension values never overwrite provider amounts | `source-pricing-and-cost-obligations.md:39-56` |
| SR-02, H23-S41/S42 | Provider invoice reconciliation by issuer, account, invoice, period and currency, with differences explained by tax, credit, commitment purchase and late items; unexplained remainder 0 | `source-relationship-bindings.md:289-306` |
| H22-P02..P08, H23-S11 | Source examples: 81 / 27.50 / 108.50; KRW savings share; prepay 1,200 not re-billed; negative savings needs approval; provider guards; purchase-date and monthly FX are two versions; an invalid purchase-date snapshot holds the recovery line and the monthly rate is not substituted | `source-pricing-and-cost-obligations.md:156-171` |
| B06 | Admin screen "Observed commitment ID groups", a read-only evidence view of FOCUS commitment rows | `apps/console/src/app/live-screens.ts:56`; `docs/features/HB-159/plan.md:10-20`; glossary rows 54-57 (`docs/ui/terminology/product-glossary.md:54-57`) |
| B06 binding gap | "Prepay already recovered is not billed again monthly; no amortization recalculation" is not on B06 | `docs/ui/screen-binding-register.md:55` |

## 2.3 The module at `44c32515` (F)

`modules/commitment` (HB-210; 2,658 lines with tests):

- **Errors and labels.** Six fixed errors and the labels `commitment_period_v1`, `commitment_allocation_v1` and `commitment_sale_v1` (`modules/commitment/types.go:8-26`).
- **Commitments.** Identifier, provider, payer account, kind, currency, first and last month, payment option, prepaid, quantum and recovery, written once; there are no versions (`types.go:81-93`; `registry.go:101-123`).
- **Lines.** Kinds `used` and `unused` only, with recurring, amortized and list parts; there is no usage key, credit, refund or exchange (`types.go:95-109`).
- **Revisions.** `RecordPeriod` writes revisions 1..n without gaps and supersedes unjudged lower ones (`registry.go:175-230`). `Seal` judges only the highest, with reasons `foreign_commitment`, `duplicate_source`, `cost_not_preserved` and `prepaid_exceeded` (`registry.go:260-317`). `Current` returns `sealed`, `correction_held` or `not_judged` (`registry.go:347-370`).
- **Locking and duplicate scan.** One mutex for the whole registry (`registry.go:46-53`, `:62-71`). The duplicate check scans every period of every commitment of the workspace with the same provider and payer (`registry.go:319-345`).
- **Digest.** The period digest prints every commitment field and line field, length-prefixed (`period.go:63-79`).
- **Allocation.** `Allocate` takes a sealed revision, an attribution and a policy as caller inputs (unapproved) (`allocate.go:126-160`). Pro rata splits use `allocation.LargestRemainderV1` (`allocate.go:287-301`).
- **Sale.** `Sell` rounds each charge once, holds `no_sale_policy`, `negative_savings` and `recovered_with_savings_share`, and gives the MSP result only when every customer is priced (`sell.go:86-190`). Recovery is per commitment for all its customers (`allocate.go:148`).
- **Persistence and limits.** No journal, `Op` or `Restore`. Limits are 100,000 commitments, 1,000 revisions, 100,000 lines, 10,000 customers and 10,000 digits (`types.go:218-229`).
- **Recorded provisional choices.** These await the owner (`docs/features/HB-210/verification.md:675-677`).

## 2.4 Neighbours (F)

- **normalize (COM01, partial CSV).**
  - A counted run per `CountKey{Provider, Scope, Period, Target}` is read by `Effective`, which returns run, manifest, standing and `Usable` and supersedes a run whose manifest is no longer the latest (`modules/normalize/counted.go:26-31`, `:136-180`).
  - A closed run with a partial format result reads `partial` and is never counted (`counted.go:200-201`).
  - Missing values carry `not_provided_by_source`, `not_supported` or `not_applicable` (`modules/normalize/types.go:97-99`).
- **reconcile (COM02).**
  - Bases `provider_document`, `independent_price` and `internal_cost` (`modules/reconcile/types.go:40-44`); explained categories include `commitment_purchase` and `credit` (`types.go:107-118`).
  - `Current(workspace, issuer, account, document)` and `Readiness(workspace, id)` give the current run and its verdict (`modules/reconcile/read.go:23`, `:239`); line checks compare a stated line with the document line (`lines.go:58-146`).
  - Server commands exist from HYB-193 (`apps/api/server/reconcilecmds.go`). An independent price is never ready in production (`docs/handoff/2026-12-02-build-out-handoff.md:57`).
- **fx (COM08).**
  - `ConvertCharges(workspace, snapshot, use, lines)` converts from a stored snapshot and bounds the line-versus-total difference by the line count (`modules/fx/convert.go:27`, `:178-193`).
  - Billing use, candidate v9 and recheck are HYB-209 steps 8 and 9, not merged ([HYB-209 design](../HYB-209/design.md) 4.5, 4.8, section 7).
- **claims (COM09, COM03).**
  - Source-mode applications with fingerprints; `source_in_other_scope` and `already_claimed` refuse a second claim of a source or scope (`modules/claims/types.go:76-78`, `:130-151`).
  - Journal and restore exist (`modules/claims/journal.go:17-35`, `:110`). Server use is HYB-215 steps 4 to 6c, not merged.
- **rating.** Classes are `csp_usage`, `service_fee`, `licence`, `other` and `pool_share` (`modules/rating/types.go:53-61`). `Line.Usage` carries the usage key (`types.go:179-191`).
- **costpool and sharedpool.** Pool shares, share uses and the reconcile pool adapter (HYB-199 4.5, 4.7; HYB-203 4.6, 4.9). They are W-12 and W-14 pools of internal cost, not provider commitments. The only seam is the candidate version order: HYB-199 step 11 defines v11 (`docs/features/HYB-199/design.md:435`).
- **relationships.** Kinds `payer` and `hierarchy` map accounts to payers and organisations per revision and day (`modules/relationships/types.go:23-27`; `registry.go:134`).
- **balances.** `modules/balances` is the customer's cash and credit balance (W-22), not a provider prepaid purchase (`modules/balances/types.go:16-35`). It is not used here.
- **Server patterns.**
  - The financial chain runs only in the sample boot workspace for a human session (`apps/api/server/financialcurrent.go:12-15`).
  - Refusal codes come from `modules/commands/types.go:19-40`.
  - FX rights are declared at `modules/auth/types.go:140-150`.
  - Candidate schemas v5 to v8 and v10 appear in server code (`apps/api/server/approvalproducer.go:191`, `:204`).
- **B06.** It reads `/api/focus-commitments` through a reader (`apps/api/server/readers.go:28`) and shows commitment ID groups and their charge rows with B06's own field states (`apps/console/src/modules/pricing/pages/commitment-benefits/copy.ts:1-40`).

## 2.5 Assumptions and unknowns

- **A1.** Commitment facts arrive as normalize rows of a dedicated commitment target mapping. Each row gives the source identifier, kind, commitment reference, account, usage key, recurring, amortized and list parts, and for adjustments their kind and part. Step 8 confirms this against the synthetic source; refuted if no mapping can carry the recurring and amortized split.
- **A2.** A usage row's `Usage` key in normalize equals the `Usage` member of the used line that covers it. When a provider gives no shared key, linkage cannot be judged and the snapshot holds `usage_unlinked` (fail toward holding).
- **A3.** The provider invoice of a payer month is one `provider_document` subject per currency. Several documents of a month are all required to be ready.
- **A4.** `relationships` hierarchy members are provider account identifiers, as HYB-203 A1 assumes for allocation pools.
- **A5.** Schema `hb_charge_candidate_v12` is the next free version after HYB-199's v11. It accumulates: v11 (HYB-199 `Pool`, with HYB-203's `Pool.Kind` and `Pool.Run`) plus `Commitment`. If versions land in another order, step 10a takes the next unused number and the pins say so.
- **U1.** Real provider samples (HB-19 open decision): which fields carry the recurring and amortized split, a prepaid balance statement, exchange links and credit references per provider.
- **U2.** Whether HYB-209 can prepare a snapshot need dated at a purchase date rather than the billing period (H22-P08, H23-S11).
- **U3.** The product's durable store; every server registry persists through `modules/appendjournal` (HYB-215 U2).
- **U4.** Real contention; no measurement exists.

# 3. Root defaults

Each default is changeable and listed as an owner question in section 11.

| No. | Decision | Root default | Evidence | Changes when |
| --- | --- | --- | --- | --- |
| R1 | HB-210 provisional choices and the four open HB-19 decisions | **Keep every HB-210 provisional choice** (`HB-210/verification.md:677`). **Unused cost:** no product-wide bearer. An allocation policy must name one, and the sample seed names `msp`. **Benefit rate passed on:** no default. A `savings_share` policy must state its share. **Negative savings:** `savings_share` keeps holding; `cost_plus` with a loss is released only with a loss acknowledgement (R20) | SP-01 rules 2 and 3 (`source-pricing-and-cost-obligations.md:33-34`); pass-through needs an unused-burden contract term (`:25`) | Owner decides HB-19 |
| R2 | Real samples | **Synthetic only.** `commitment.snapshot_release` and billing use refuse `unsupported_capability` unless the setting `commitment_source` is `synthetic` or `commitment_owner_decisions` is `named`. Nothing in this ticket sets `named` | U1; as HYB-209 R26 | Owner supplies samples and names R1 |
| R3 | Source of facts and partial CSV errors | Periods are **derived only from a counted normalize run** of a commitment target (`commitment.period_derive`). The revision records the count key, run and manifest. Manual `commitment.period_record` exists only when `commitment_source` is `synthetic`. A run that is not counted, including one with a `partial` result, refuses `prerequisite_failed` with finding `source_partial` or `source_not_counted` and the run's error count. **No partial revision is ever written** | `counted.go:136-201`; COM01 | Owner allows a partial month with an explicit residue |
| R4 | Completeness (COM01) | New seal reason `source_incomplete`: the cited count key's `Effective` view is not counted and usable, or names another run or manifest. It is rechecked at snapshot preparation and at every use | Recorded flags are rechecked at use (handoff section 6) | — |
| R5 | Commitment versions | Identity is fixed: provider, source commitment identifier, kind, currency, payment option and purchase amount. Versioned and two-person: payer account (a **move**), scope (`payer_shared`, or `accounts` with a list), start and end day (UTC), state (`active`, `cancelled`, `exchanged`), recovered customers (R12) and purchase reference (R13). A version takes effect on its day. **Scope change within one payer:** the month is judged against the **union** of the scopes in force, and the read marks it `version_changed_in_month`. **Payer moved within the month:** the month holds `payer_moved_in_month` in both payers' snapshots; only a two-person dismissal that assigns that month's revision to exactly one payer clears it. Exchange counterparts and move payers must be in the same workspace, otherwise `not_found`. The platform never prorates | FA-11 `CommitmentVersion` (`source-relationship-bindings.md:188`); HB-19 no hourly synthesis; review round 1 C1 | Owner wants a hold on mid-month scope changes too |
| R6 | Start, end and cancellation within a month | The term runs from the month of the start day to the month of the end day. Facts are kept as given. After cancellation, months after the end month refuse `outside_term`. **Corrections of months up to the end month stay accepted** as new revisions; they make released snapshots stale | DB-09 events | — |
| R7 | Concurrent commitments sharing usage | `Line.Usage` (the usage key) is added. One usage key may appear in used lines of several commitments under distinct source identifiers. The snapshot holds `over_covered` when their list costs exceed the usage row's list cost. The same source identifier twice stays `duplicate_source` | AWS RI and SP on one row; SP-02 "cost counted once" | — |
| R8 | Excess usage | Usage without a commitment reference, and rows not covered by a used line, are not commitment facts; rating bills them. A **partially covered row** (covered list below the row's list) holds `partial_coverage` | HB-19 no recomputation; fail toward holding | Owner defines remainder billing |
| R9 | Credits, refunds and exchanges as facts | `Facts.Adjustments[]` with `Source`, kind (`credit`, `refund`, `exchange_out`, `exchange_in`), part (`recurring`, `amortized`, `prepaid`), amount (zero or above; the kind gives the sign), an optional `Line` (a used line's source) and `Counterpart` (the other commitment of an exchange). A credit reduces the period cost. A refund or `exchange_out` reduces the prepaid balance; `exchange_in` increases the receiving commitment's basis. Adjustment sources share the workspace source index (`duplicate_source`, so a credit is never deducted twice). An exchange pair must match in source and amount (`exchange_unpaired`) | SP-02 GCP guard (`:50`); FA-11 offset and correction relations | — |
| R10 | Credit attribution | A credit naming a used line goes to that line's customer. **A credit without a line is `unattributed`:** shown, never passed to or kept from a customer automatically, and settled only by a two-person allocation policy that names a bearer for credits | SP-01 rule 6 | Owner picks a credit bearer |
| R11 | Provider prepaid balance (COM05) | `Facts.Remaining` is optional and absent means `not_provided_by_source`; it is never 0. Seal reason `prepaid_balance_differs` when it differs from purchase + `exchange_in` − refunds − `exchange_out` − Σ amortized of current revisions up to this month. Snapshot hold `amortization_incomplete` for the last term month when that computed balance is not 0 | HB-210 gap (`plan.md:30`); `prepaid_exceeded` kept | Provider samples (U1) |
| R12 | Recovery from some customers | A version lists `RecoveredCustomers`. Only those customers have amortized parts left out; others are charged them. The HB-210 per-commitment `Recovery` remains as "all customers" for v1 data. A **recovery ledger** of two-person entries (customer, amount, evidence: issued document or external reference) keeps per-customer recovered balances across periods. The total never exceeds purchase + `exchange_in` (`recovery_exceeds_purchase`) | SP-01 rule 5; "recovered-cost ledger preventing repeat recovery" (`:28`) | Owner decides partial recovery |
| R13 | Provider invoice reconciliation (COM02) | Setting `commitment_reconcile` is `required` by default. A snapshot is complete only when every current `provider_document` run for (provider, payer account, month) is `ready`. In the purchase month, a line check of category `commitment_purchase` must equal the purchase amount in the commitment currency (`purchase_unreconciled`). `not_required` changes readiness only and is shown | SR-02, H23-S41; `reconcile/types.go:113` | Owner names contracts without supplier documents |
| R14 | Usage linkage (COM03) | A usage port lists the payer-month usage rows that name a commitment. Snapshot holds: `usage_unlinked` (a row names commitment X and no used line of X has its key); `benefit_without_usage` (a used line's key has no counted row); `unknown_commitment` (a row names a commitment not recorded). Each is dismissed only by two people per key, with a reason code | FA-11 `BenefitAttribution` | Owner trusts provider attribution |
| R15 | A benefit combined with another discount (COM03) | **Exclusive.** At capture, usage rows covered by a released snapshot are left out of rating and claimed under the commitment component's scope (R19), so no rating rule, usage claim or rule-level discount can reach them again. Stacking a contract discount over a commitment charge is not built (`commitment_stacking_not_supported`). Capture also refuses `commitment_stacking_not_supported` when a rating rule that would have matched a covered row carries a minimum, a maximum, a flat fee with inclusions or a `basis_fee`, because excluding the row would change that rule's result | SP-01 rule 2; HYB-215 one-scope-per-source; review round 1 C7 | Owner defines stacking groups (Q9, Q9a) |
| R16 | Stepwise computation (COM07) | Fixed order: facts → seal → snapshot → allocation → sale → conversion → rounding. Each result names its input digests. A change to an input marks the released snapshot `stale` in the same write; nothing downstream is recomputed in place. A trace read shows each step | HYB-205 composition at approval; HYB-209 R15 | — |
| R17 | Rounding and FX (COM08) | The sale records the exact total, the sum of charges rounded once each, and their difference, bounded by customers × quantum. Conversion uses only HYB-209 `ConvertCharges` with the candidate's released snapshot. Billing use issues **no prepaid recovery** (root decision after review round 1, C9; Q15); if a later ticket issues recovery charges, lines in another currency hold `fx_purchase_rate_unavailable` until a purchase-dated snapshot exists (U2), and the monthly rate is never substituted | H22-P08, H23-S11; `convert.go:178-193` | HYB-209 dated needs |
| R18 | Approved inputs (COM09) | Attribution, allocation policy and sale policy are versions written by one person and approved by another, under the commitment rights. At approval the server checks each mapped account against the `relationships` hierarchy for the customer on the first and last day of every month in the version's interval (`attribution_mismatch`). `Allocate` and `Sell` are called only with approved versions in force for the month | HB-210 left them as caller inputs (`allocate.go:126`) | — |
| R19 | No duplicate issuance | Each customer charge becomes one claims source-mode application `cmc-` + 40 hex of (workspace, commitment, month, customer) under the commitment component scope. Each covered usage row is claimed as a source of that scope under the rating line ID that `approvalnormalized` assigns before exclusion, the same identifier an uncovered capture would claim, so `source_in_other_scope` catches a second use. Its fingerprint follows HYB-215 R8, and HYB-215 must compare fingerprints across the commitment scope and the usage scopes of the same contract. A second candidate is refused `already_claimed` or `source_in_other_scope` | `claims/types.go:76-78`; HYB-215 R8; review round 1 C6 | — |
| R20 | Payer-month snapshot | `Snapshot(workspace, provider, payer, month)` fixes the current sealed revision of every commitment of the payer active in the month, the approved inputs, allocations and sales. Only `operate_commitments` prepares it. A holder of `approve_commitment_changes` releases it who is neither the preparer nor the author or approver of any version, input, recovery entry or dismissal the snapshot cites. At most one released, non-stale snapshot exists per payer-month. A sale with `below_cost` or negative savings needs `acknowledge_loss` on release. Triggering writes mark released snapshots `stale` under the same lock and in the same journal record. Use is refused `evidence_stale` | HB-19 "final only after the pool's snapshot is complete"; HYB-209 R13, R15 | — |
| R21 | Cost-linked against independent price | A charge under `cost_plus` or `savings_share` is ready only from a released, non-stale snapshot. A contract component priced independently (a rating unit price) does not wait for the snapshot and rates every row: no exclusion, no commitment charge for that component's customer, and cost of sale `undetermined` (root decision after review round 1, C8) | SP-01 methods; handoff "independent price never ready" | Owner wants commitment cost linked to independent prices |
| R22 | Lock and index per workspace | Replace the registry mutex with one lock per workspace under a short top lock for the workspace map. Seals, snapshots and approvals of a workspace stay serialised, so the prepaid concurrency invariant holds. Indexes per workspace: source → (commitment, month, revision role), usage key → used lines, (provider, payer, month) → commitments. They replace the scan at `registry.go:319-345` | Ticket text; U4 | Measured contention |
| R23 | Persistence | `<data>/commitment/journal.jsonl` through `modules/appendjournal`: a `settings` record first, then one `command` record per write `{actor, reason, op}`. Replay re-judges every invariant of 4.8 and refuses start-up (`ErrConfig`) on a violation | HYB-215 R13; claims `journal.go` | Owner names a database |
| R24 | Installation gate | Billing use follows the financial chain: sample installation, boot workspace, human session (`financialcurrent.go:12-15`). Commitment commands and reads are workspace-bound and not limited to the boot workspace | Fact of the chain | Chain opens beyond the sample |
| R25 | Rights | `author_commitments`, `approve_commitment_changes`, `operate_commitments` (seal, prepare, derive) and `view_commitments`. Seed grants follow the FX seed. Assistants and API clients are refused on every write | FX pattern (`auth/types.go:140-150`) | Owner names roles |
| R26 | Customer view | Customer-facing reads give only the session customer's own charges, the commitment identifiers that produced them and the step trace with other customers removed. They never show other customers, counts of customers, the MSP result, `below_cost` or unattributed parts | COM09; HB-210 "filtered before shown" (`plan.md:80`) | — |

# 4. Model

## 4.1 Lock and index per workspace (D, step 1)

- **Locks.** `Registry` keeps a top `sync.Mutex` that guards only the map of workspaces. Each `space` gets its own mutex. Every operation takes the top lock, finds or creates its space, takes the space lock, then releases the top lock. Nothing holds two space locks.
- **Clock.** The highest clock reading stays registry-wide (an atomic maximum), so write times are monotone across workspaces.
- **Indexes.** `sources` maps a source identifier to its owners: commitment, month, revision and role (`highest` or `last_sealed`). `usages` maps a usage key to used lines. `payerMonths` maps (provider, payer, month) to commitments. Each index is updated in the same critical section as the write it reflects. The duplicate check becomes a lookup with the same outcome as `registry.go:319-345`; a property test compares both on random histories.
- **Limits.** These stay as they are. A new `Workspaces` limit (default 1,000) bounds the spaces held.

## 4.2 Commitment versions (D, step 2)

- **Identity.** `Commitment` keeps its fields (`types.go:81-93`). `First` and `Last` become the months of the first version's start and end. `RecordCommitment` writes version 1 implicitly from the existing fields, so v1 data and digests are unchanged.
- **Versions.** `Version{Number, From (day), Payer, Scope, Accounts, Start, End, State, RecoveredCustomers, Purchase, Exchange, Author}`. `ProposeVersion(workspace, id, version, author)` and `ApproveVersion(workspace, id, number, approver)` make it effective, with an approver other than the author. Number n + 1 needs an `effective` n. `From` lies in the term and after the previous version's `From`.
- **Moves.** A move to another payer is a version with a new `Payer` in the same workspace (`not_found` otherwise). The payer-month index lists the commitment under each payer for the months the versions cover. A month in which the payer changes is in both payers' snapshots and holds `payer_moved_in_month` in both until a two-person dismissal assigns that month's revision to exactly one payer (4.6). The union scope (R5) applies only to scope changes within one payer.
- **Exchanges.** An exchange is a version with `State: exchanged` and `End` on the exchange day, plus a new commitment of the same workspace (`not_found` otherwise) whose version 1 names the old one in `Exchange.From`. The transferred value is a pair of adjustments `exchange_out` and `exchange_in` (R9).
- **Cancellation.** A cancellation is a version with `State: cancelled` and `End` on the day. Months after the end month refuse `outside_term` at record. Earlier months accept corrections (R6).
- **Seal reasons added** after the existing four, in this order: `outside_term` (the month lies outside the version terms); `scope_mismatch` (a used line's account is outside every scope in force in the month); `source_incomplete` (R4); `prepaid_balance_differs` (R11).
- **Digest.** Label `commitment_period_v2` is used only when a revision has a usage key, adjustments, `Remaining`, a source reference or a version number above 1. It prints the v1 fields, then the version number and digest, the source reference, the usage keys, the adjustments in byte order of source and `Remaining`. v1 revisions keep `commitment_period_v1` bytes, pinned by test.

## 4.3 Facts (D, step 3)

- **`Line.Usage`.** Required on `used` lines in v2 revisions and empty on `unused` lines.
- **`Facts.Adjustments`.** As R9. Preservation becomes: Σ line recurring = cost recurring and Σ line amortized = cost amortized, exactly as today. Credits are kept apart and never mixed into the lines, so `cost_not_preserved` keeps its meaning.
- **`Facts.Remaining`** is optional (R11). **`Facts.Source`** records `{CountKey, Run, Manifest}` (R3, R4); it is empty only in synthetic manual revisions.
- **Prepaid check (existing `prepaid_exceeded`).** It becomes Σ amortized ≤ purchase + Σ `exchange_in` − Σ refunds − Σ `exchange_out`. The terms are taken over current revisions, using the larger of highest and last sealed as today (`registry.go:298-311`).

## 4.4 Prepaid statements and recovery ledger (D, steps 3 and 4)

- **Computed balance per month m.** Purchase + `exchange_in` − refunds − `exchange_out` − Σ amortized for months ≤ m over current sealed revisions. `PrepaidBalance(workspace, id)` returns per month the computed balance, the provider's `Remaining` or `not_provided_by_source`, and their difference.
- **Recovery ledger.**
  - `RecordRecovery(workspace, id, entry, author)` and `ApproveRecovery(..., approver)` take an entry `{ID, Customer, Amount, Currency, Evidence{Kind issued_document|external, Reference}}`. The currency must be the commitment's.
  - Approval refuses `recovery_exceeds_purchase` when approved entries would exceed purchase + `exchange_in`, and `customer_not_recovered` when the customer is not in `RecoveredCustomers` of a version in force.
  - `Recovery(workspace, id)` lists per customer the recovered total, and returns the unrecovered balance overall.
  - An entry is reversed only by a two-person `ReverseRecovery`.

## 4.5 Approved inputs (D, step 5)

- **Versioned inputs.** `Attribution`, `AllocationPolicy` and `SalePolicy` (`types.go:126-153`) become versioned records keyed by (workspace, provider, payer). Each carries `From` and `To` months, an author and an approver. A policy may also name credit bearing (R10).
- **Approval.** Approval rechecks the approver's right at the time of approval and refuses self-approval. Two approved versions of the same kind may not overlap in months (`input_overlap`).
- **Account check.** Attribution approval calls the server's account check through the port `Accounts.Customer(workspace, account, day) (customer string, ok bool, err)`, backed by `relationships` (R18).

## 4.6 Payer-month snapshot (D, step 5)

**Prepare.** `PrepareSnapshot(workspace, provider, payer, month, author)` collects, under the space lock:

- every commitment with a version in force in the month and that payer;
- the current revision of each, which must be sealed (`commitment_not_sealed` otherwise);
- the approved attribution, allocation policy and sale policy for the month (`no_approved_input` otherwise).

**Ports.** Prepare then asks three ports, outside the lock and through the server:

- `Completeness.Effective(workspace, countKey)`, for R4;
- `Reconciliation.Ready(workspace, provider, payer, month, currency)` returning `{Ready, Runs, PurchaseLines}`, for R13;
- `Usage.Rows(workspace, provider, payer, month)` returning usage keys with list cost and commitment reference, bounded by `commitment_usage_rows`, for R14 and R7.

Prepare re-enters the lock and refuses `evidence_stale` if any revision moved meanwhile. The usage port reads one counted usage run; its count key, run and manifest are part of the answer.

**Holds,** in this order:

1. `commitment_not_sealed`
2. `source_incomplete`
3. `no_approved_input`
4. `reconcile_not_ready`
5. `purchase_unreconciled`
6. `unknown_commitment`
7. `usage_unlinked`
8. `benefit_without_usage`
9. `over_covered`
10. `partial_coverage`
11. `exchange_unpaired`
12. `amortization_incomplete`
13. `credit_unattributed`
14. `payer_moved_in_month`

A held snapshot is stored with every reason, so the screen lists all blockers at once. A complete snapshot runs `Allocate` and `Sell` per commitment and stores their views.

**Content digest.** `commitment_snapshot_v1` prints the key, every revision digest, the input version digests, the port answers (completeness run and manifest per cited count key, reconcile run identifiers and verdicts, the usage count key, run and manifest, and every usage row's key, list cost and commitment reference) and every allocation and sale digest.

**States.**

- `prepared` (held or complete) → `released` (a second person; complete only; `acknowledge_loss` when any sale has `below_cost` or any customer is held `negative_savings`) → `stale` or `withdrawn`.
- A prepared snapshot that is not released is replaced by a newer prepare.
- **Preparer and releaser.** Only `operate_commitments` prepares. The releaser holds `approve_commitment_changes` and is neither the preparer nor the author or approver of any version, input, recovery entry or dismissal the snapshot cites.
- **Release check.** Release re-enters the space lock and compares every cited revision, version, input, recovery entry and dismissal with the current state; any difference refuses `evidence_stale`.
- **Uniqueness.** At most one released, non-stale snapshot exists per (workspace, provider, payer, month). Releasing a newer one marks the older one `stale` in the same op.

**Stale marks.** These writes mark every released snapshot of the payer and month that cites them `stale`, in the same call and journal record: a new revision or seal of a cited commitment, an approved version, input or dismissal, a recovery entry or reversal of a cited commitment, and a `Restale(workspace, key, reason)` that the server calls when a port answer changes (normalize supersession, reconcile run change). A stale snapshot stays readable.

**Dismissals.** `DismissFinding(workspace, provider, payer, month, reason, key, author)` and `ApproveDismissal(..., approver)` apply to `usage_unlinked`, `benefit_without_usage` and `unknown_commitment` per key, with a closed reason code (`provider_attribution_known_gap`, `usage_outside_platform`), and to `payer_moved_in_month` per commitment-month, with the reason code `assign_to_payer` naming exactly one of the two payers; the other payer's snapshot then leaves that commitment-month out. Dismissed keys are printed in the snapshot digest.

## 4.7 Allocation and sale extensions (D, step 4)

- **Credits.**
  - A credit with a `Line` reduces that line's customer's used part, recurring or amortized as its part says.
  - A credit larger than the customer's used part of that part holds `credit_exceeds_use`.
  - A credit without a line is `unattributed` unless the policy names a credit bearer (R10).
  - A credit with part `prepaid` is refused `ErrInvalid` (refunds and exchanges carry `prepaid`; credits do not).
  - **Unattributed cost** is a used line whose account has no approved attribution; such a line holds the allocation `account_not_attributed` (HB-210), so a released snapshot carries none.
  - Conservation is P1a and P1b (4.8).
- **Recovery per customer.** `Allocation.recovered` becomes a set of customers from the version in force. `Sell` leaves amortized parts out only for those customers. The cost compared with is the period cost less the amortized parts of recovered customers' used lines and of unused cost they bear. The recovered term lists them.
- **Rounding difference (COM08).** `Sale` gains `ExactTotal` (the exact sum of exact charges), `RoundedTotal` (= `Total`) and `RoundingDifference`. The self-check refuses `ErrSelfCheck` when |difference| > priced customers × quantum.
- **Trace (COM07).** `Trace{Steps[{Name, InputDigests, OutputDigest}]}` is built by the snapshot, with names `facts`, `seal`, `snapshot`, `allocation`, `sale`. Billing appends `conversion` and `rounding`.
- **Labels.** `commitment_allocation_v2` and `commitment_sale_v2` apply only when credits, recovered customers or the new members are present. v1 bytes are unchanged.

## 4.8 Money rules and invariants (D, every module step)

**Money rules.**

- Amounts are texts in the decimal primitive's canonical print, read under the registry's profile. Arithmetic is `packages/primitives/exact` fractions. There is no floating point anywhere, checked by the existing word scan.
- Provider amounts are never rounded. Rounding happens only in pro-rata splits at the commitment quantum (`LargestRemainderV1`, `allocate.go:287`) and once per charge under the sale policy's mode (`sell.go:124-187`).
- Amounts are zero or above. The kind gives the sign (adjustments, credits); a negative text is invalid.
- A loss never changes a rate (SP-01 rule 3). `below_cost` marks the result and needs `acknowledge_loss` on release.
- Unknown is never zero. A missing `Remaining`, a held customer and an unattributed credit are distinct states in every view.

**Property-test invariants.** Each module step extends the HB-210 property test and its `math/big.Rat` reference.

| No. | Invariant |
| --- | --- |
| P1a | Allocation conservation, each side computed independently from the facts: Σ_customers (used − applied credits) + Σ unused borne by customers + unused borne by the MSP (including the split's rounding part) + unused under bearer `unattributed` + unattributed cost = period cost − Σ applied credits, exactly, for every policy |
| P1b | Credit conservation: Σ unattributed credits + Σ applied credits = Σ credit adjustments of the revision, exactly. Sale rounding is not part of P1a or P1b; it is P6 |
| P2 | Prepaid: for every commitment, Σ amortized over current revisions ≤ purchase + `exchange_in` − refunds − `exchange_out`; equality at the last term month, or at the end month of a cancellation, when the snapshot is complete |
| P3 | Recovery: Σ approved recovery ≤ purchase + `exchange_in` − refunds − `exchange_out` over current in-term revisions; no customer in `RecoveredCustomers` is charged an amortized part; customers outside it are |
| P4 | Coverage: in a complete snapshot, for every usage key, Σ covered list ≤ the row's list; each source identifier and each adjustment source is current in at most one period of the workspace per (provider, identity payer account); each used line and each unused line of a commitment-month is allocated in at most one released snapshot of the workspace |
| P5 | Exchange: Σ `exchange_out` of a commitment = Σ `exchange_in` of its counterparts, per source |
| P6 | Rounding: each charge is within one quantum of its exact value; |RoundingDifference| ≤ priced customers × quantum |
| P7 | Order independence: allocation, sale, snapshot digest and indexes are independent of input order |
| P8 | Index equivalence: the indexed duplicate check equals the HB-210 scan on random histories |
| P9 | Tenant isolation: any operation sequence on workspace A leaves every read of workspace B byte-identical |
| P10 | Stale marking: every write that changes a cited input marks the citing released snapshot `stale` in the same operation; no released snapshot cites a non-current input |
| P11 | Repeat: an identical repeat of any write changes nothing and returns the stored result |
| P12 | Replay: restoring the journal of a random history gives equal reads and digests |

## 4.9 Journal and restore (D, step 6)

- **Ops.** `Op{Kind, Workspace, Actor, At, ...}` per successful write, with these kinds:
  - `commitment`, `version`, `version_approval`;
  - `period`, `seal`;
  - `input`, `input_approval`;
  - `recovery`, `recovery_approval`, `recovery_reversal`;
  - `dismissal`, `dismissal_approval`;
  - `snapshot_prepare`, `snapshot_release`, `snapshot_withdraw`, `restale`.
- **Port answers on replay.** The `snapshot_prepare` op records every port answer: completeness run and manifest per count key, reconcile runs and verdicts, and the full usage answer (each key, list cost and commitment reference, written in op parts of at most 250 rows) with the usage count key, run and manifest. Replay does not call ports; it re-judges the holds from the recorded answers, recomputes allocations and sales, and refuses `ErrConfig` when a hold set or digest differs.
- **Restore.** `Restore(ops, recorder)` replays through the same judgement, then re-checks P2, P3, P4 and P5 over every workspace and rebuilds the indexes. Large ops are a header plus parts of at most 250 lines. Encodings are pinned in `modules/commitment/format_test.go`; new members are `omitzero`.

## 4.10 Server (D, steps 7 to 9)

**Settings.** These are bounded, and 0 means the default:

- `commitment_workspaces`, `commitment_commitments`, `commitment_revisions`, `commitment_lines`, `commitment_customers`, `commitment_usage_rows` (default 100,000), `commitment_snapshots` (default 10,000);
- `commitment_journal_mib` (256) and `commitment_journal_reserve_mib` (8);
- `commitment_source` (`off` default, `synthetic`, `normalize`), `commitment_reconcile` (`required` default) and `commitment_owner_decisions` (`unnamed` default).

**Ports.**

- `Completeness` wraps `normalize.Effective`.
- `Reconciliation` wraps `reconcile.Current`, `Readiness` and `LineChecks`.
- `Usage` pages normalize rows of the usage target for the payer and month.
- `Accounts` wraps `relationships.TargetOn` for `hierarchy`.

Every port call is bounded and runs outside the commitment lock.

**Derivation.** `commitment.period_derive(commitment, month, count_key)` reads the counted run's rows through the commitment mapping (A1). It builds `Facts` with `Source` and records the next revision. A row it cannot read refuses the whole derivation with findings `source_row_invalid` and the first 20 row keys. A row naming another commitment is kept, and the seal then holds it `foreign_commitment`.

**Restale hooks.** Normalize supersession of a cited count key and a change of a cited reconcile run call `Restale` for the payer-months that cite them, found through the snapshot index. The hooks are an optimisation that shows staleness early; **the guarantee is the check at use** (4.11), which re-asks the ports.

## 4.11 Billing use (D, steps 10a and 10b)

**Capture (10a).** For a contract whose commitment binding names a payer account and commitment component, capture for the month:

- requires `commitment_source` synthetic or decisions named (R2);
- resolves the released snapshot of (provider, payer, month) and refuses `evidence_stale` if it is not released or is stale;
- re-asks `Completeness.Effective` for every cited count key and `Reconciliation.Ready` for the cited runs, and refuses `evidence_stale` on any difference; also refuses `evidence_stale` when the capture's own usage run differs from the snapshot's cited usage run;
- takes the charges of the contract's customer, with holds refusing `prerequisite_failed` and finding `commitment_<hold>`;
- decides exclusion per usage key **before netting**: rows whose key is covered in the snapshot are left out of rating lines and recorded in `Result.CommitmentCovered` with the rating line ID that `approvalnormalized` assigned before exclusion; a netted group that mixes covered and uncovered rows holds `partial_coverage`. HYB-215 4.2's "covered lines are not claimed" (flat-fee inclusions) does not apply to `CommitmentCovered`;
- refuses `commitment_stacking_not_supported` when a rating rule that would have matched a covered row carries a minimum, a maximum, a flat fee with inclusions or a `basis_fee` (R15);
- writes `Commitment{Snapshot, ContentDigest, Charges[{Commitment, Month, Customer, Amount, Exact, Currency, PolicyDigest}], Trace}` into the candidate. The schema is `hb_charge_candidate_v12` (A5): v11 plus `Commitment`, members `omitzero`, so v5 to v11 bytes are unchanged. `candidateSchema` tests v12 first, and every schema branch keeps the v8 (formula), v9 (FX), v10 (pricing) and v11 (pool) bindings;
- derives HYB-209 needs for commitment charges in another currency, so the capture's FX snapshot must hold them, and converts them through `ConvertCharges`, so the COM08 groups include them;
- bills **no prepaid recovery**: recovery stays external evidence in the ledger (4.4; Q15);
- adds the claimable rows of R19 (`claimable[]` members as HYB-215 4.2, with `mode source`, `source cmc-…` for charges and, for covered rows, the rating line ID assigned before exclusion with the HYB-215 R8 fingerprint).

The charge subject's amount includes the converted commitment charges. Until 10b lands, charge approval refuses a candidate that has a commitment binding with `unsupported_capability`.

**Independently priced components (R21).** A contract component priced independently rates every row: no exclusion, no commitment charge for that component's customer, and cost of sale `undetermined`.

**Execution checks (10b).**

- Charge approval, ERP preparation, ERP final, issue and deliver refuse `evidence_stale` when the candidate's snapshot is no longer released and current, and re-ask `Completeness.Effective` for each cited count key and `Reconciliation.Ready` for the cited runs; any difference refuses `evidence_stale`.
- A late credit arrives as a correction revision of the original month: the snapshot goes stale, issued documents read `would_differ`, and the correction follows the next item.
- Re-rating re-reads the recorded snapshot only.
- A correction of an issued document whose snapshot went stale needs a new snapshot, a new candidate and a claims reversal (`corrects`, HYB-215 4.2 item 7). Issued documents are listed `would_differ` and never changed.

**Customer read (10b).** `GET /api/v1/customer/commitment-charges?month` through the existing customer access binding, filtered as R26.

# 5. Tenant boundaries and permissions (D)

**Tenant boundaries.**

- The workspace comes only from the session. Every module record is keyed by workspace, and every index is per workspace (R22).
- Another workspace's commitment, version, period, snapshot, input, recovery entry or dismissal answers the same `not_found` body as a missing one, on every command and read.
- Port calls pass the session workspace. A count key, reconcile run or account of another workspace is `not_found` with no detail.

**Two-person rules.** These apply wherever money moves or who pays changes.

| Act | Author right | Approver | Why money moves |
| --- | --- | --- | --- |
| Commitment version (scope, move, exchange, cancellation, recovered customers, purchase reference) | `author_commitments` | `approve_commitment_changes`, not the author | Changes who may bear cost and what is recovered |
| Attribution, allocation policy, sale policy | `author_commitments` | `approve_commitment_changes`, not the author | Decides customer amounts |
| Recovery entry and its reversal | `author_commitments` | `approve_commitment_changes`, not the author | Stops or restarts amortized charges |
| Finding dismissal | `author_commitments` | `approve_commitment_changes`, not the author | Lets a held month bill |
| Snapshot release | Preparer holds `operate_commitments` (the only preparer right) | `approve_commitment_changes`, not the preparer, and not the author or approver of any version, input, recovery entry or dismissal the snapshot cites | Makes charges billable |

- Approvers are rechecked for their right at approval time, not by a recorded flag.
- Exchange counterparts and move payers must be in the same workspace; otherwise `not_found`.
- Single-person acts that move no money:
  - recording a commitment (identity only), deriving or recording a period, and sealing (a judgement);
  - preparing a snapshot;
  - withdrawing a snapshot or a pending proposal (reduces).
- Assistants and API clients are refused on every write. Billing-use writes are recorded with the session's human actor (R24).

# 6. Public contract (D)

**`modules/commitment` API.**

- New types and members: `Version`, `Adjustment`, `Line.Usage`, `Facts.Adjustments`, `Facts.Remaining`, `Facts.Source`, `RecoveryEntry`, versioned inputs, `Snapshot`, `Trace`, the port interfaces, `Op`, `Restore` and the `Workspaces` limit.
- New functions: `ProposeVersion`, `ApproveVersion`, `PrepaidBalance`, `RecordRecovery`, `ApproveRecovery`, `ReverseRecovery`, `Recovery`, `ProposeInput`, `ApproveInput`, `PrepareSnapshot`, `ReleaseSnapshot`, `WithdrawSnapshot`, `Restale`, `DismissFinding`, `ApproveDismissal`, `Snapshot`, `Snapshots`.
- New seal reasons: `outside_term`, `scope_mismatch`, `source_incomplete`, `prepaid_balance_differs`.
- New snapshot holds: the fourteen of 4.6. New allocation holds: `credit_exceeds_use`.
- Labels v2 for period, allocation and sale apply only with new members; v1 digests are unchanged and pinned.
- Error kinds stay the six of `types.go:8-15`.

**Commands.** All are mutating, with an idempotency key, a rationale and step-up. Targets are the commitment, payer-month or input.

| Command | Right | Refusal codes (findings) |
| --- | --- | --- |
| `commitment.record` | `author_commitments` | `invalid_request`, `revision_conflict`, `limit_exceeded` |
| `commitment.version_propose`, `.version_approve`, `.version_withdraw` | `author_commitments`; `approve_commitment_changes` | `invalid_request`, `not_found`, `self_approval_denied`, `invalid_stage` (`version_not_next`, `outside_term`) |
| `commitment.period_derive` | `operate_commitments` | `prerequisite_failed` (`source_not_counted`, `source_partial`, `source_row_invalid`), `unsupported_capability` (source `off`), `not_found` |
| `commitment.period_record` (synthetic only) | `operate_commitments` | `unsupported_capability`, `invalid_request`, `revision_conflict` |
| `commitment.period_seal` | `operate_commitments` | `not_found`, `invalid_stage` (not highest) |
| `commitment.input_propose`, `.input_approve`, `.input_withdraw` | `author_commitments`; `approve_commitment_changes` | `self_approval_denied`, `invalid_stage` (`input_overlap`), `prerequisite_failed` (`attribution_mismatch`) |
| `commitment.recovery_record`, `.recovery_approve`, `.recovery_reverse`, `.recovery_reverse_approve` | `author_commitments`; `approve_commitment_changes` | `prerequisite_failed` (`recovery_exceeds_purchase`, `customer_not_recovered`), `self_approval_denied` |
| `commitment.finding_dismiss`, `.dismiss_approve` | `author_commitments`; `approve_commitment_changes` | `invalid_request` (reason not dismissible), `self_approval_denied` |
| `commitment.snapshot_prepare` | `operate_commitments` | `evidence_stale`, `dependency_unavailable` (port), `limit_exceeded` |
| `commitment.snapshot_release` | `approve_commitment_changes` | `self_approval_denied`, `invalid_stage` (held, stale), `prerequisite_failed` (`acknowledge_loss` missing), `unsupported_capability` (R2) |
| `commitment.snapshot_withdraw` | `operate_commitments` | `invalid_stage` (in use by an unissued candidate shows `snapshot_in_use`) |

- Every command can also answer `not_found` (another workspace, byte-identical), `permission_denied`, and `dependency_unavailable` on a journal failure (503).
- The trust-hold table gains one row per command. Approvals, withdrawals and reversals are allowed during a hold. The total is recomputed at merge.

**Reads.** All take `view_commitments`, are workspace-bound, and are pinned in OpenAPI `x-reads`.

- `GET /api/v1/commitments` (paged) and `/{id}` with versions, term, state and prepaid balance;
- `/{id}/periods/{month}` and `/revisions/{n}`;
- `/{id}/recovery`;
- `/commitment-inputs?provider&payer`;
- `/commitment-snapshots?provider&payer&month` and `/{snapshot}` with holds, customers, charges, trace and stale cause;
- `/commitment-snapshots/{snapshot}/usage?after` for linkage findings.

**Server findings.**

- Capture refuses `prerequisite_failed` with `commitment_<hold>` or `commitment_stacking_not_supported`, and `evidence_stale`.
- Executions refuse `evidence_stale`.
- The finding `commitment_stacking_not_supported` covers stacking (R15); `fx_purchase_rate_unavailable` is reserved for the recovery follow-up (Q15).
- `Result.CommitmentCovered` is a new rating result member (`omitzero`).

**Unchanged.** Candidate envelopes v5 to v11 and their digests, claims reasons, reconcile and normalize APIs, and the HB-210 digests of v1 data.

# 7. Screens (D, steps 11a and 11b)

**Where they live.** Screens extend B06 under S04 (`apps/console/src/app/service-ia.ts:55`).

- The existing evidence tab "Observed commitment ID groups" stays as it is.
- New tabs are "Commitments", "Monthly results" and "Approvals".
- The customer portal gains one panel.

**Rules.**

- The `ui-designer` role leads the visual design under `.agents/rules/service-screen-style.md`, using the full viewport width and no accent strips.
- Copy follows the glossary and the terminology guide. New terms (commitment version, payer month, monthly result, recovered amount, provider-stated balance) are proposed as glossary rows in step 11a, with English, Korean and Arabic reviewed, not machine-final.

The owner's criterion is applied per screen: convenient, self-explaining, intuitive.

| Screen | What the user sees first | Convenient | Self-explaining | Intuitive |
| --- | --- | --- | --- | --- |
| **Commitments** (list) | One line stating the viewer's rights and what they can do here, then a table: commitment, provider, payer, kind, term, state, provider-stated balance against computed balance, and this month's result state | Filters only for provider, payer and state, each changing the result; sorting by term end shows expiring ones; "{n} shown; more may exist" | Balance columns say "Not provided by source" instead of 0; a difference is shown as an amount with the reason name | A row opens the commitment; state words with weight, never colour alone |
| **Commitment detail** | Actions available to this viewer: propose a version, record a recovery; unavailable ones state why in place (`aria-disabled` with a described reason) | A version timeline and a month table in one page: period state, cost, used, unused, credits, refunds, provider-stated and computed balance; correction revisions expand in place | Each held month lists its reasons in words ("Cost lines do not add up to the provider's cost"); "Corrected after cancellation" is labelled | A month row links to its monthly result; the timeline reads left to right by day |
| **Monthly result** (payer month) | A blocker checklist (every hold of 4.6 with what fixes it and who may do it), then the release action, or the reason it is not available | One page shows all blockers at once, not one per attempt; dismissals start from the finding row | Customer table: used cost, unused borne, credits, charge, method and policy version; the MSP result and "below cost" with the acknowledgement it needs; a step trace from facts to rounding; "Unattributed" and "held" are never blank or 0 | Release is the single primary action at the top when complete; a stale result says what changed and offers "Prepare again" |
| **Approvals** | Pending proposals the viewer may approve, with their own proposals listed separately as "Waiting for another approver" | Approve or reject from the list, with a diff of the proposed version against the version in force | Each item says what money effect it has ("Customer B stops being charged amortized cost from 2027-01") | Self-approval is never offered; the reason is shown instead |
| **Customer portal panel** | The customer's own commitment charges for the month, with "Provided by your provider's commitment" | One row per commitment charge, with a link to the invoice line | The explanation shows its own used cost, its share of unused cost if any, and the fee or share, without other customers or MSP figures | It sits beside the invoice lines it explains |

The owner performs screen and browser verification. Design review and source inspection are not acceptance (`.agents/rules/usability.md`).

# 8. Steps

Each step is one branch (`feat/HYB-211-step<N>`) and one PR from `origin/main`. Every step:

- keeps `gofmt -l`, `go vet ./...` and `go test -race -count=1 ./...` green, with the server suite run alone under `-timeout 40m`;
- keeps every file under 1,500 lines;
- records its review in `docs/features/HYB-211/review.md`;
- is merged only after its review passes and blocking findings are re-reviewed.

Module steps extend the property test and the `math/big.Rat` reference and run a hand-mutation pass summarised in `review.md`. Sizes include tests.

| Step | Content | Size | Review class | Depends on |
| --- | --- | --- | --- | --- |
| 1 | Per-workspace lock, top map lock, indexes, `Workspaces` limit (4.1); P8, P9 | ~800 | financial, DBA | — |
| 2 | Commitment versions, moves, exchanges links, cancellation, `outside_term`, `scope_mismatch`, v2 period print (4.2) | ~1,400 | financial, public contract | 1 |
| 3 | `Line.Usage`, adjustments, `Remaining`, `Source`, `prepaid_balance_differs`, extended `prepaid_exceeded`, `PrepaidBalance` (4.3, 4.4 first part); P2, P5 | ~1,300 | financial, public contract | 2 |
| 4 | Credits in allocation, recovered customers, recovery ledger, rounding difference, v2 allocation and sale (4.4, 4.7); P1, P3, P6 | ~1,400 | financial, public contract | 3 |
| 5a | Versioned approved inputs, port interfaces (4.5, 4.6 ports) | ~800 | financial, tenant, public contract | 4 |
| 5b | Payer-month snapshot, holds including `payer_moved_in_month`, dismissals, release check and uniqueness, stale marks, trace (4.6); P4, P7, P10 | ~1,200 | financial, tenant, public contract | 5a |
| 6 | `Op`, `Restore` with recorded port answers, invariant re-check, format pins (4.9); P11, P12 | ~1,100 | DBA | 5b |
| 7 | Server registry, settings, journal and replay, rights, seed grants, workspace bound, reads, trust-hold rows (4.10) | ~1,400 | tenant, DBA, public contract, security | 6; HYB-215 step 4, HYB-205 step 7b and HYB-199 step 8a merged |
| 8 | Ports (normalize, reconcile, usage, accounts), `period_derive` and synthetic `period_record`, restale hooks, commitment and version commands, seal command | ~1,400 | financial, tenant, public contract | 7 |
| 9 | Input, recovery, dismissal and snapshot commands; `acknowledge_loss`; R2 gate | ~1,300 | financial, tenant, public contract | 8; HYB-215 step 5 merged |
| 10a | Capture: snapshot binding, port re-check, covered-row exclusion before netting, stacking refusal, charges, v12, FX needs and conversion of charges, claimable rows; charge approval refuses commitment-bound candidates until 10b (4.11) | ~1,400 | financial, tenant, public contract, DBA | 9; HYB-199 step 11, HYB-205 step 8b, HYB-209 step 8 and HYB-215 step 6a merged; HYB-215 fingerprint comparison across commitment and usage scopes (C6) |
| 10b | Execution checks, re-rating, corrections with claims reversal, customer read | ~1,000 | financial, tenant, public contract | 10a; HYB-209 step 9 and HYB-215 steps 6b and 6c merged |
| 11a | B06 tabs Commitments and Commitment detail; glossary rows | ~1,400 | `ui-designer` design review, tenant; tech-writer for copy; owner screen verification | 9 |
| 11b | B06 tabs Monthly result and Approvals; customer portal panel | ~1,400 | `ui-designer` design review, tenant; tech-writer for copy; owner screen verification | 11a, 10b |
| 12 | Independent QA and DBA verification; COM01–COM09 and AUD-DB-09 at system level; source examples H22-P02..P05 and H22-P08 | ~500 of records | QA, DBA (read-only, separate from author) | 10b, 11b |

## 8.1 Step acceptance and allowed files

**Step 1.**

- **Allowed files.** `modules/commitment/{registry.go, types.go}`, new `index.go`, tests `index_test.go`, `concurrency_test.go`, `property_test.go`, `helpers_test.go`, and `review.md`.
- **Acceptance.**
  - Every existing test and digest pin passes unchanged.
  - Seals of two workspaces run concurrently under `-race` with gates.
  - Two periods of one commitment against its prepaid amount still let at most one pass.
  - The indexed duplicate check equals the scan on 1,500 random histories.
  - A workspace beyond the limit gives `ErrLimit`.

**Step 2.**

- **Allowed files.** `modules/commitment/{types.go, registry.go, period.go}`, new `version.go`, tests, and `review.md`.
- **Acceptance.**
  - A version is refused by its author's approval, by a gap in numbers, and by a `From` before the previous version.
  - A move puts the month into both payers' indexes.
  - A cancellation on 2027-03-14 refuses April and accepts a correction of March.
  - An exchange links both commitments.
  - Each new reason is tested alone and in order with the old four.
  - v1 digests are byte-identical, and a v2 digest changes with every new field.

**Step 3.**

- **Allowed files.** `modules/commitment/*` (new `facts.go`, `prepaid.go`) and `review.md`.
- **Acceptance.**
  - Prepaid 1,200 with 100 amortized per month and `Remaining` 1,100, 1,000, … seals. `Remaining` 1,050 holds `prepaid_balance_differs`. A missing `Remaining` reads `not_provided_by_source`.
  - A refund of 300 after month 3 lowers the allowed amortized total.
  - A credit source repeated in another period holds `duplicate_source`.
  - One usage key in two commitments' used lines is accepted at seal.

**Step 4.**

- **Allowed files.** `modules/commitment/{allocate.go, sell.go, types.go}`, new `recovery.go`, tests, and `review.md`.
- **Acceptance.**
  - The HB-210 source example and its variants keep their values (66, 27.50, 93.50, −6.50; 81, 27.50, 108.50; 80, 37.50, 117.50).
  - A credit of 5 on A's line gives A 55 before fee and preserves P1.
  - An unlined credit is `unattributed`.
  - With recovered customers {A}, A's amortized part is left out and B's is charged.
  - A recovery entry beyond the purchase is refused, and self-approval is refused.
  - A rounding difference of three customers at 0.01 is recorded and bounded.

**Step 5a.**

- **Allowed files.** `modules/commitment/*` (new `inputs.go`, `ports.go`) and `review.md`.
- **Acceptance.**
  - Input versions: self-approval refused, overlap refused `input_overlap`, a right revoked before approval refused.
  - Port interfaces with fakes; no snapshot yet.

**Step 5b.**

- **Allowed files.** `modules/commitment/*` (new `snapshot.go`) and `review.md`.
- **Acceptance.**
  - Every hold of 4.6 alone and all together, in order.
  - A payer moved within a month holds `payer_moved_in_month` in both payers; a two-person dismissal assigns it to one payer, and the line is allocated in one released snapshot only (P4).
  - Release by the preparer, or by an author or approver of a cited version, input, recovery entry or dismissal, is refused; a cited revision changed between prepare and release refuses `evidence_stale`; releasing a newer snapshot marks the older one `stale`.
  - A dismissal by one person is refused.
  - Release by the preparer is refused; release of a `below_cost` result without `acknowledge_loss` is refused.
  - A new revision, input approval or recovery marks a released snapshot `stale` in the same call.
  - Fake ports cover changed runs, manifests, reconcile verdicts and usage rows.
  - The trace names every digest.

**Step 6.**

- **Allowed files.** New `modules/commitment/{journal.go, format_test.go, restore_test.go}`, the `registry.go` note hook, and `review.md`.
- **Acceptance.**
  - Every `Op` kind restores to equal reads.
  - A sequence that would exceed the prepaid amount, over-recover or unpair an exchange fails with `ErrConfig`.
  - A recomputed allocation digest that differs fails.
  - Encodings are pinned. P12 holds on random histories.

**Step 7.**

- **Allowed files.** New `apps/api/server/{commitmentjournal.go, commitmentsettings.go, commitmentauthority.go, commitmentreads.go}` and tests; `apps/api/server/{server.go, settings.go, trusthold.go, trust_hold_test.go, approvalseed.go}`; `modules/auth/types.go`, `modules/gate/types.go` and tests; `review.md`.
- **Acceptance.**
  - Settings at bounds, out of range and 0.
  - Restart with every record kind; an over-maximum record is refused before append; the reserve admits a withdrawal and refuses a proposal.
  - Another workspace gets a byte-identical `not_found` on every read.
  - Non-grantees, assistants and API clients are refused.
  - OpenAPI `x-reads` are pinned.

**Step 8.**

- **Allowed files.** New `apps/api/server/{commitmentports.go, commitmentderive.go, commitmentcommands.go}` and tests; `commitmentauthority.go`, `trusthold.go`, `trust_hold_test.go`; `review.md`.
- **Acceptance.**
  - A counted synthetic run derives revision 1. A partial run refuses `source_partial` with its error count and writes nothing.
  - A superseded manifest makes the seal hold `source_incomplete` and a released snapshot `stale`.
  - Another workspace's count key is `not_found`.
  - `period_record` is refused unless the source is synthetic.

**Step 9.**

- **Allowed files.** `apps/api/server/commitmentcommands.go`, new `commitmentsnapshot.go` and tests, trust-hold files, and `review.md`.
- **Acceptance.**
  - COM02: a reconcile run that is not ready holds; with a `commitment_purchase` line of 1,199.99 against 1,200 it holds `purchase_unreconciled`; ready and equal completes.
  - COM03: an orphan usage row holds, and a two-person dismissal clears it.
  - The attribution of an account outside the customer's hierarchy is refused `attribution_mismatch`.
  - Release is refused `unsupported_capability` when the source is `normalize` and decisions are `unnamed`.
  - Concurrent prepare and approval run under `-race`.

**Step 10a.**

- **Allowed files.** `apps/api/server/{approvalproducer.go, candidateread.go, financialsubject.go, evidencerestrict.go, formulaimpactrun.go, preservationseal.go, candidatecapture.go}`, `modules/rating/types.go` (`Result.CommitmentCovered`), new `commitmentbilling.go` and tests, `review.md`.
- **Acceptance.**
  - Covered rows are absent from rating and present as claimable sources.
  - Excess rows are rated once.
  - A second candidate for the same payer-month and customer is refused `claim_already_claimed`.
  - A contract rule discount does not reach covered rows; a rule with a minimum, maximum, flat inclusion or `basis_fee` that would have matched a covered row refuses `commitment_stacking_not_supported`.
  - A netted group mixing covered and uncovered rows holds `partial_coverage`; a covered row's claim source equals the rating line ID an uncovered capture would claim.
  - A changed count key, reconcile run or usage run after release refuses `evidence_stale` at capture.
  - H22-P03 converts to 108,000 / 50,625 / 158,625 KRW with a released snapshot, and the commitment charges appear as derived FX needs.
  - No prepaid recovery line is produced.
  - v5 to v11 pins are unchanged; `candidateSchema` reads v12 first and keeps the v8 to v11 bindings.
  - An independently priced component rates every row, has no commitment charge for its customer, and its cost of sale reads `undetermined`.
  - Charge approval refuses a commitment-bound candidate `unsupported_capability`.

**Step 10b.**

- **Allowed files.** `apps/api/server/{financialcharge.go, financialerpprepare.go, financialissuancesource.go, commitmentbilling.go}`, a new customer read file, tests, and `review.md`.
- **Acceptance.**
  - Every execution refuses a stale snapshot and re-asks the completeness and reconciliation ports.
  - Charge approval accepts commitment-bound candidates.
  - A late credit as a correction revision makes the snapshot stale, the issued document `would_differ`, and the correction passes through a reversal and a new snapshot.
  - Re-rating uses the recorded snapshot.
  - A correction after issuance needs a reversal and a new snapshot, and the issued document reads `would_differ`.
  - The customer read shows only its own charges; another customer's charge is `not_found`.

**Steps 11a and 11b.**

- **Allowed files.** `apps/console/src/modules/pricing/pages/commitment-benefits/*`, new sibling folders for the new tabs, the customer portal panel, `docs/ui/terminology/product-glossary.md` rows, and `review.md`.
- **Acceptance.**
  - The rendered check (`hb-screen-regression`) covers empty, held, complete, released, stale and refused states in English, Korean and Arabic.
  - Unknown values are never shown as 0.
  - Every unavailable action states why.
  - The `ui-designer` review passes. Owner verification is recorded as pending, not done.

**Step 12.** QA runs section 1 through commands and fills the AUD-DB-09 matrix under all, partial and no upfront payment, with explicit cells for 0% utilisation, a late credit as a correction revision of the original month (stale snapshot, `would_differ`, correction through 10b) and a refund after cancellation checked against P2 equality at the cancellation end month. Each cell is one of: covered by a named system test; not supported by the synthetic source, with evidence; or a residual with a ticket. The DBA reviews the journal, restore invariants, indexes, limits and capacity arithmetic. Both are separate from the author.

## 8.2 Sequencing

| HYB-211 steps | Shared files or prerequisites | Rule |
| --- | --- | --- |
| 1 to 6 (with 5a and 5b) | None: `modules/commitment/*` only | May start now, in parallel with every open step of HYB-205, HYB-209, HYB-215, HYB-199 and HYB-203 |
| 7 | `settings.go`, `trusthold.go`, `trust_hold_test.go`, `server.go`, `approvalseed.go`, `modules/auth/types.go` with HYB-215 4, HYB-205 7b, HYB-199 8a and 9a, and HYB-203 9 and 10a | After HYB-215 4, HYB-205 7b and HYB-199 8a merge. A later PR rebases, keeps both rows and recomputes the trust-hold total |
| 8, 9 | Trust-hold files; reconcile and normalize are read only | 9 after HYB-215 5 (rights and trust-hold pattern for claims) |
| 10a | Candidate producer, capture, subject, seal, restriction and impact-run files with HYB-207 9b (merged), HYB-209 8, HYB-205 8a and 8b, HYB-199 11, HYB-203 12 and HYB-215 6a | **Server billing gate:** after HYB-199 11 (v11), HYB-205 8b, HYB-209 8 and HYB-215 6a, unconditionally, and after HYB-215 compares fingerprints across the commitment scope and the usage scopes of the same contract |
| 10b | ERP preparation, issuance source, charge approval with HYB-209 9 and HYB-215 6b and 6c | After HYB-209 9 and HYB-215 6c, unconditionally |
| 11a, 11b | Console B06 folder; glossary | 11a after 9; 11b after 10b |
| 12 | — | After 10b and 11b; may share QA sessions with HYB-215 7, HYB-209 11 and HYB-199 13 |

At most four active agents including root. Module steps 1 to 6 are sequential (one writer per file).

# 9. Covered elsewhere and deferred

| Item | Where | Status |
| --- | --- | --- |
| Hourly facts | HB-19 excludes synthesis from monthly totals | Not built |
| Purchase recommendation, optimisation, recomputed amortisation | HB-19 exclusion | Not built |
| Stacking a contract discount over a commitment charge | R15 | Refused; owner question Q9 |
| Remainder billing of a partially covered row | R8 | Holds; Q6 |
| Issuing prepaid recovery charges | Follow-up (§10) | Not billed; recovery is external evidence in the ledger; Q15 |
| Purchase-dated FX for recovery lines | HYB-209 (U2) | Only with the recovery follow-up; Q11 |
| Customer prepaid cash balances | W-22 `modules/balances` | Out of scope |
| Commitment events of OCI, Alibaba and on-premises | SP-02 "support only after per-product verification" | Recorded unsupported with reason in AUD-DB-09 |
| SQL constraints | Storage decision (U3) | Journal with restore invariants |

**Split.** Steps 1 to 12 come to about 17,800 lines in fifteen PRs. If the owner prefers smaller tickets, steps 1 to 6 (module) split cleanly from 7 to 12 (server, billing and screens).

# 10. Risks

| Risk | Effect | Handling |
| --- | --- | --- |
| Holds everywhere (R4, R11, R13, R14) | Months never become billable with imperfect provider data | Every hold is listed at once with its fix; two-person dismissals for linkage; QA measures hold rates on synthetic data |
| Union scope in a month with a scope change within one payer (R5) | An attribution outside the narrower scope passes for that month | Marked `version_changed_in_month`; a payer move holds instead; Q4 |
| Covered-row claims depend on HYB-215 fingerprints across scopes (C6) | A restated covered row billed again under a usage scope | 10a waits for the cross-scope comparison |
| Provider fields unknown (U1) | Derivation mapping may not exist for a provider | Synthetic only (R2); A1 is checked in step 8 |
| Covered-row exclusion depends on usage keys (A2) | A key mismatch double-bills or holds | Holds `usage_unlinked`; claims refuse a second source claim (R19) |
| Per-customer recovery (R12) | A customer wrongly listed is under-charged | Two-person versions; the unrecovered balance is shown |
| Stale snapshots after release | Approved charges must be re-approved | Intended (no silent change); the read shows the cause |
| Lock change in step 1 | A concurrency bug in money checks | Step 1 alone, race tests, property equivalence, financial review |
| Journal read whole at start | Start-up time | Measured in step 7 (as HYB-215) |
| Many prerequisite tickets | Steps 10a to 12 wait long | Steps 1 to 9 and 11a do not wait for billing tickets |

**Proposed follow-up: issuing prepaid recovery charges (Q15).** Outline from the review: one claims source per (commitment, customer); the customer must be in `RecoveredCustomers`; issuance writes the recovery ledger entry; `fx_purchase_rate_unavailable` stays for lines in another currency until HYB-209 can date a need at the purchase date. Not created; filed when the owner answers Q15.

# 11. Residuals and owner questions

**Residuals.**

- The COM case texts (**U**).
- Real samples (U1).
- Purchase-dated FX (U2).
- Billing beyond the sample boot workspace (R24).
- Stacking groups (R15).
- Partial coverage (R8).
- Unattributed credits (R10).
- SQL constraints (U3).
- Lock narrowing beyond per workspace (U4).
- Operating systems other than macOS for tests.

**Owner questions.**

| No. | Question | Root default in force |
| --- | --- | --- |
| Q1 | Who bears unused cost, and is it the same for all contracts? | Each allocation policy names it; seed `msp` (R1) |
| Q2 | Which benefit rate is passed on under savings share? | No default; each policy states it (R1) |
| Q3 | Negative savings: hold, floor at list, or MSP bears it? | `savings_share` holds; `cost_plus` loss released only with acknowledgement (R1, R20) |
| Q4 | A month with a scope change or a payer move: union of scopes, or hold? | Scope change within one payer: union, marked; payer move: holds `payer_moved_in_month` until two people assign the month to one payer (R5) |
| Q5 | May the purchase be recovered from only some customers, and how is the unrecovered rest treated? | Per-customer list and ledger; the rest is shown, not billed (R12) |
| Q6 | How is the uncovered part of a partially covered usage row billed? | Holds `partial_coverage` (R8) |
| Q7 | Who bears a provider credit that names no line? | `unattributed` until a policy names a bearer (R10) |
| Q8 | Must every commitment month be reconciled with the provider invoice? | Required (R13) |
| Q9 | May a contract discount stack on a commitment charge? | No; exclusive (R15) |
| Q9a | When a rule with a minimum, maximum, flat inclusion or basis fee would have matched a covered row, should the rule be recomputed without the row, or the capture refused? | Refused `commitment_stacking_not_supported` (R15) |
| Q10 | Should provider attribution of usage to commitments be trusted without the linkage check? | Linkage checked; two-person dismissal (R14) |
| Q11 | Which FX rate applies to recovery of a prepaid purchase billed in another currency? | Purchase-date rate only; holds until HYB-209 supports it (R17) |
| Q12 | Provide real commitment samples per provider (AWS RI and SP, Azure, Google CUD) | Synthetic only (R2) |
| Q13 | Confirm the HB-210 provisional choices | All kept (R1) |
| Q14 | Who may release a monthly result? | A holder of `approve_commitment_changes` who is not the preparer and not an author or approver of any cited version, input, recovery entry or dismissal (R20, R25) |
| Q15 | Should the platform issue prepaid recovery charges? | No; recovery is external evidence in the ledger; follow-up outlined in §10 (R17) |

# 12. Review classes and what the design review must check

**Review classes.** One independent read-only reviewer may cover all five.

- **Financial:** P1 to P6, credits and refunds, recovery, rounding difference, exclusion of covered rows, `below_cost` acknowledgement, R2 gate.
- **Tenant and permission:** per-workspace indexes, ports, `not_found`, two-person table, customer view.
- **Public contract:** module API, v2 labels with v1 pins, commands and refusals, reads, candidate v12, claimable rows.
- **DBA:** journal, recorded port answers, restore invariants, limits.
- **Security:** no network calls, human-only writes, synthetic gate.

**The review should check in particular:**

1. Whether P1a and P1b are correct with credits, the split's rounding part and unattributed parts together.
2. Whether union scope in a changed month (R5) is acceptable, or should hold.
3. Whether recording port answers in the snapshot op (4.9) is enough for replay, given that ports are not re-asked at restore.
4. Whether exclusion of covered rows at capture (R15) and claims of the same rows (R19) can disagree after a restatement (HYB-215 fingerprint).
5. Whether the step 1 lock change preserves the HB-210 concurrency guarantee for `prepaid_exceeded`.
6. Whether the snapshot release separation (not the preparer, not an input approver of the month) is enough two-person control.
7. Whether 10a's gates are complete and no billing step can land before HYB-199 11, HYB-205 8b, HYB-209 8/9 and HYB-215 6a to 6c.
8. Whether the AUD-DB-09 matrix needs any event this design does not reach.

# 13. Verification of this document

Run on 2026-12-05 in `/private/tmp/hyb211d` on macOS (MacBook Pro):

| Check | Result |
| --- | --- |
| Front matter present, `status: draft`, every `sources` path resolves | PASS (shell loop over the `sources` paths from the document's folder) |
| `git diff --check` | PASS |
| Only `docs/features/HYB-211/design.md` and `review.md` changed | PASS (`git diff --name-only origin/main HEAD`) |
| `python3 -m unittest discover -s tests/docs_format -v` | FAIL, not from this document: files under `docs/features/HYB-341/` on main carry `implemented`; no HYB-211 file is listed |

Cited line numbers were read at main `44c32515`; the HYB-203 design was read at main `5b2ed0f5`. This is source inspection only; no product test ran for this document.

# 14. Design review outcome

Round 1 (2026-12-05, independent read-only reviewer, revision `bba5e7f7`): CHANGES REQUIRED. Corrections C1 to C12 are folded in; a bounded re-review of them is required before step 1 starts. The per-step conditions are in `docs/features/HYB-211/review.md`.

| Finding | Resolution | Sections |
| --- | --- | --- |
| C1 payer moved within a month | `payer_moved_in_month` hold in both payers, cleared only by a two-person assignment to one payer; P4 extended; union scope only within one payer | R5, 4.2, 4.6, 4.8, 10, 11 |
| C2 P1 mixed terms | P1a and P1b, each side from the facts; sale rounding only in P6; unattributed cost defined and held; `prepaid` credits refused | 4.7, 4.8 |
| C3 usage answer not replayable or rechecked | Full usage answer and usage run recorded in op parts; replay re-judges holds; capture and executions re-ask ports; hooks are an optimisation | 4.6, 4.9, 4.10, 4.11 |
| C4 release race and duplicates | Release compares every cited item under the lock; one released, non-stale snapshot per payer-month | 4.6 |
| C5 release separation | `operate_commitments` only preparer; releaser not preparer nor author or approver of anything cited | R20, 4.6, 5 |
| C6 covered-row claims | Rating line ID before exclusion; `Result.CommitmentCovered`; exclusion before netting with `partial_coverage`; HYB-215 cross-scope fingerprints as a dependency | R19, 4.11, 8, 10 |
| C7 stacking through rule bounds | Refusal for minimum, maximum, flat inclusion and basis fee; Q9a | R15, 4.11, 11 |
| C8 independent prices | Root decision: rate every row, no exclusion, no commitment charge, cost `undetermined` | R21, 4.11, 8.1 |
| C9 prepaid recovery billing | Root decision: none in 10a; Q15 and follow-up outline | R17, 4.11, 9, 10, 11 |
| C10 AUD-DB-09 cases | Late credit as correction revision; 0% utilisation and refund-after-cancellation cells; P2 at the cancellation end month | 4.8, 4.11, 8.1 |
| C11 HYB-203 citation and schema | HYB-203 cited on main; v12 accumulates v11 and `Commitment`; `candidateSchema` v12 first with every binding kept; FX needs for commitment charges | header, A5, 4.11, 13 |
| C12 steps | Step 5 split into 5a and 5b; 10a allowed files extended; approval refuses commitment-bound candidates until 10b; same-workspace rule | 4.2, 5, 8 |
