---
type: Design
title: Billing application ledger in use from billing, with pinned reservations, partial external orders, unknown-route holds, restatement holds, cancellable reversals, a claims journal and commands for W-21
description: Records what of W-21 exists after HB-214 and the later billing chain, corrects the out-of-date ticket text, and designs the use of modules/claims from charge approval and ERP result application, pinned reservations, partial external orders and unknown-route holds (AUD-DB-03), eligibility derived from approved contract terms (AR-01), restatement holds, cancellable pending reversals, a journal with replay, rights, commands and reads, as seven steps with root defaults for the HB-214 owner decisions; shared pools, lock narrowing, SQL constraints and screens are deferred or proposed as follow-up tickets.
status: draft
ticket: HYB-215
updated: 2026-12-04
tags: [HYB-215, W-21, claims]
sources:
  - resource: ../HB-214/plan.md
  - resource: ../HB-214/verification.md
  - resource: ../HYB-205/design.md
  - resource: ../HYB-207/design.md
  - resource: ../HYB-209/design.md
  - resource: ../HYB-179/design.md
  - resource: ../HB-226/plan.md
  - resource: ../HB-202/plan.md
  - resource: ../../contracts/billing/claim-and-numeric.md
  - resource: ../../contracts/billing/source-pricing-and-cost-obligations.md
  - resource: ../../handoff/2026-12-02-build-out-handoff.md
---

# HYB-215 design

Written on 2026-12-04 in `/private/tmp/hyb215d` (branch `docs/HYB-215-design`, main `d8ee51e2`). Design and step plan only; no product code. Marks: **F** fact read in code or records at that revision, **A** assumption, **U** unknown, **D** decision proposed here, **R** root default under the owner's delegation (section 3). Every **R** is "root default, changeable", is recorded as an owner question in section 11, and is provisional for the register HYB-453 (`docs/handoff/2026-12-02-build-out-handoff.md:14`). Format, step structure and review classes follow [the HYB-209 design](../HYB-209/design.md) and [the HYB-205 design](../HYB-205/design.md).

# 1. Goal and acceptance

**Goal.** Make the W-21 billing application ledger decide, on the real billing path, that one contract scope is billed once:

- a confirmed scope is never billed again under a new request key, client, candidate or calculation revision;
- a scope already billed by an existing ERP order, in whole or in part, is billed on the platform only for the remainder;
- an unknown external route holds with a record;
- a usage line the provider restates under a new line holds until it is corrected;
- normal recurring service of the next period, and of another declared instance, is still billed.

Every unresolved input holds or refuses. Nothing is billed by a guess and nothing is written off.

**Acceptance criteria (ticket level).**

1. **Reservation from charge approval.** Approving a charge reserves one application per claimable row of the candidate (usage lines and every rule-level charge), all or none. The reservation is pinned (it never expires) in the same critical section as the evidence seal. A candidate whose rows are refused cannot be approved. A pinned reservation is released only when its charge request is rejected, withdrawn, superseded or reset after restart without re-approval, never while the request is approved, and ERP preparation refuses unless every application of the candidate is pinned and active for it.
2. **Confirmation at ERP result application.** Applying the ERP result of that charge confirms its pinned applications without judging eligibility again. A restart, a timeout or a lost lease never releases a pinned reservation. If confirmation is impossible, the receipt is still written and a two-person `claim_conflict` hold blocks issuance; a real ERP effect is never dropped.
3. **No billing twice.** A second candidate, request key, client or calculation revision for a confirmed scope is refused `already_claimed` or `capacity_exceeded`. Through the server, a second candidate for the same contract and period is already refused by HYB-205 R23; candidates that differ in account scope or window are shown at module level and through `Check` (step 6a), and at system level they stay NOT_RUN until HYB-205 F5 lifts R23. The next month and another declared instance are accepted.
4. **AUD-AR-01 at system level.**
   - Under a direct contract, the same CSP input yields only the service fee as an application; the CSP basis lines are not claimed.
   - Under resale, only components that the approved contract terms make billable by the issuer are claimed.
5. **AUD-DB-03 at system level.**
   - A scope covered by an approved external order (an `erpledger` anchor) is refused under a new submission.
   - A partial external order makes a candidate that claims the whole line refuse `claim_capacity_exceeded`; billing the remainder waits for HYB-205 F1 (AR-07 adjustments), because a capture always claims whole lines (Q12). The module accepts the remainder (step 2).
   - An unknown route refuses and stores a hold record, which reads `resolved` once an approved revision names the route.
6. **Restatements.** A new source line with the restatement fingerprint of an active application holds `usage_restated`. It is accepted only with `corrects` naming an effective reversal of that application, or after a two-person dismissal.
7. **Pending reversals.** A pending reversal can be cancelled by its author or by an eligible approver. A cancelled reversal never takes effect.
8. **Journal.** Every claims write survives restart through one journal. Replay re-judges every invariant and refuses start-up on a violation.
9. **Commands and rights.** Rights, commands and reads exist. Another workspace's application, reversal, hold, eligibility revision or external order is indistinguishable from a missing one.
10. **Independent verification.** A DBA and QA, separate from the author, verify the above at system level.

# 2. Facts

## 2.1 The ticket text is partly out of date (F)

The ticket (migrated from HB-215, read 2026-12-04 with `scripts/linear_workspace.py show HYB-215`) says:

- nothing calls `modules/claims`;
- the work is blocked on owner decisions;
- the work is not started, with no machine claimed.

**What is still true.** Nothing imports `modules/claims` (a search for its import path outside the package finds nothing).

**What has changed.**

- **State.** The ticket is In Progress with label `machine:macbook_pro`. Under the owner's delegation of 2026-11-29 (`docs/handoff/2026-12-02-build-out-handoff.md:14`), the HB-214 owner decisions become root defaults (section 3). They no longer block the work.
- **HTTP idempotency layer.** It already exists in `modules/commands`:
  - a mutating command requires `idempotency_key` (`modules/commands/execute.go:64-65`);
  - the key is scoped by installation, client, command and key (`modules/commands/registry.go:13-18`);
  - a request digest is compared (`execute.go:342-358`, `store.go:387-407`);
  - the outcomes are `idempotency_conflict` 409, `idempotency_key_expired`, in flight, and replay of the stored result (`modules/commands/types.go:23`, `:33`, `:65`, `:75`);
  - the replay window is 1 hour in the server (`apps/api/server/server.go:278`), bounded 1 minute to 30 days (`types.go:267-268`);
  - the store is in memory (`registry.go:42`).

  What is missing is only the mapping from a key to application identifiers. Section 4.2 makes that mapping unnecessary.
- **Locks.** A mutating command already takes a per-object lock under a workspace read lock (`modules/commands/store.go:329-385`). The claims registry has one mutex (`modules/claims/registry.go:70`, `:86-95`).
- **Payment responsibility per item (AR-01).** This is modelled in `modules/organizations`:
  - `Component.ProviderPaymentResponsibleID` and `SellerBillable` (`modules/organizations/types.go:83-99`);
  - `SellingEligibility` (`modules/organizations/rules.go:13-55`).

  It is governed by the HYB-179 two-person terms commands (`apps/api/server/contractterms.go:18`; [HYB-179 design](../HYB-179/design.md) 5.4). The claims eligibility revision duplicates path, kind and billability (`modules/claims/types.go:74-88`).
- **DB-03 at ERP level.** `modules/erpledger` (HB-226) already refuses a submission in four cases:
  - without a complete survey of the external ledger: `not_surveyed`, `ledger_unknown` (`modules/erpledger/preparecheck.go:36-42`);
  - with an unknown anchor: `unknown_anchor` (`:47-52`);
  - for a source an anchor covers: `already_reflected` (`:53-59`);
  - for a source already submitted for the purpose: `already_submitted` (`:60-66`).

  Anchors (`sales_order`, `contract`, `prepaid`, `ap_document`) cover whole sources (`modules/erpledger/types.go:67-70`, `:194-201`). The server submits on the `direct` path only, with a synthetic survey (`apps/api/server/financialdocument.go:78-83`, `:94`; `apps/api/server/financialerpseed.go:38`).
- **A partial once-only guard already exists at the seal.** The charge subject's target is a digest of workspace, customer, entity, contract, billing profile, provider, account scope, period, from and to (`apps/api/server/financialsubject.go:208-213`). The final evidence bundle is sealed on target `ft-` + target (`apps/api/server/preservationseal.go:163-172`). The evidence registry refuses a second current bundle for the target (`current_exists`) unless a correction supersedes it (`modules/evidence/tx.go:120-124`).

  So two candidates with the same target cannot both be approved. Candidates that differ in account scope or window, or that bill a flat fee through two bindings, are not caught. Nothing records the scope at the level of contract component and instance.
- **`modules/sharedpool` is not a contract pool.** It is the W-14 cost-allocation pool (HB-202: `docs/features/HB-202/plan.md:3`). It is not imported by the server. Contract pools with shared allowances (SP-07, `docs/contracts/billing/source-pricing-and-cost-obligations.md:108-119`) are delivered nowhere, a HYB-205 residual (`docs/features/HYB-205/design.md:340`).

## 2.2 The billing chain at `d8ee51e2` (F)

1. **Capture.** A capture builds one `rating.Line` per normalized row. The line ID is a digest of workspace, provider, account scope, period and the normalize row key (`apps/api/server/approvalnormalized.go:384-399`), so it is the provider's stable line key that HB-214 F1 requires. `Line.Usage` carries the usage key used for netting (`modules/rating/types.go:182`).
2. **Candidates.** At most 1,000 per process, in memory (`apps/api/server/approvalproducer.go:184`). An identical repeat of an ID returns the stored candidate (`:178-182`).
3. **Charge approval.**
   - `financial_charge.request` creates the approvals request (`apps/api/server/financialcharge.go:62-99`).
   - `approve` seals the evidence and decides inside the seal (`:101-146`).
   - The chain is sample-only and boot-workspace-only for a human session (`apps/api/server/financialcurrent.go:12-15`).
4. **ERP preparation.** It prepares an `erpledger` submission, the dispatch intent (`apps/api/server/financialerpprepare.go:146`).
5. **ERP result application.** It records the receipt of the ERP result (`apps/api/server/financialerpresultapplication.go:140-275`).
6. **Issuance.** The issuance source requires that receipt (`apps/api/server/financialissuancesource.go:49`).

**Downstream changes in flight.**

- HYB-205 R15 adds a read-only `claimable[]` to the candidate detail. Each row carries contract, rule, source, period, amount, quantity and currency per rule total. It is provisional until this ticket (`docs/features/HYB-205/design.md:128`, `:187`, step 8b at `:244`).
- HYB-209 step 9 adds posting intents after ERP final execution ([HYB-209 design](../HYB-209/design.md) 7.5).

## 2.3 The module (F)

`modules/claims` (HB-214, 3,306 lines with tests):

- **Eligibility revisions.** Two-person, with path, components, kind, billability, route (`platform`, `external_order`, `unknown`) and declared instances (`modules/claims/registry.go:194-300`).
- **Applications.** Identified by contract, component and instance in `interval` or `source` mode (`types.go:102-125`).
  - `Reserve` has eleven refusal reasons (`reserve.go:159`).
  - The reservation lifetime is 1 to 86,400 seconds (`types.go:19`).
- **Batches and reversals.**
  - `Confirm` takes a batch, all or none (`ledger.go:8`). `Release` is at `ledger.go:64`.
  - Reversals take two people (`ledger.go:98`, `:130`).
- **Reads.** `Application`, `Coverage`, `Source` and `Reversals` (`read.go`).
- **Locks and storage.** One registry mutex; in memory; no `Op`/`Restore`.

**Stated gaps** (all at `docs/features/HB-214/plan.md`):

- `route_unknown` stores nothing, and an external order covers a whole scope (F12, `:122`);
- nothing cancels a pending reversal (N4, `:132`);
- restatements under a new source line are not detected (M4, `:144`).

**Provisional choices awaiting the owner.** These are listed in `docs/features/HB-214/verification.md:133-146`.

## 2.4 Assumptions and unknowns

- **A1.** The rating rule of a claimable row is enough to map it to one contract component and instance, through a mapping approved with the claims revision (R4).
- **A2.** The ERP result application is the first authoritative evidence of an economic effect on the platform path. Issuance depends on it (`financialissuancesource.go:49`).
- **U1.** Normalize carries no provider "restates line X" reference. Restatement detection therefore uses a fingerprint (R8). Whether real provider exports carry a resource identifier that makes the fingerprint precise is unknown.
- **U2.** The product's durable store. Every server registry persists through `modules/appendjournal` journals (`apps/api/server/*journal.go`). SQL appears only in the FOCUS import migrations (`migrations/focus_import`, `migrations/local_focus`).
- **U3.** The real contention between concurrent billing runs. No measurement exists.

# 3. Root defaults

Each default is changeable and is listed as an owner question in section 11.

| No. | Decision | Root default | Evidence | Changes when |
| --- | --- | --- | --- | --- |
| R1 | Scope, modes and the HB-214 provisional choices | **Keep every HB-214 provisional choice.** These are: the scope (contract, component and declared instance); two modes; one mode per active scope; a source under one scope; capacity fixed from the first confirmation; whole reversals only in `interval` mode; two-person reversals; supersession only by a later from date; no uncovered tail; and a service interval within one revision | Reviewed three times (`HB-214/plan.md:111-146`) | Owner changes a choice |
| R2 | Claim keys and units (HYB-205 R15) | **Usage lines** (classes `csp_usage` and `licence`) that carry a line-level charge are `source` mode. The source is the rating line ID. Capacity and application are the line's net quantity and net cost in the cost currency (what was consumed, not the sale price). **Rule-level claims** are one `interval` application per rule, over the candidate's billing period, on the rule's **rule-level scope**: the mapped component with the declared instance `<instance>.rule` (a distinct scope from the rule's usage scope, so the one-mode-per-scope rule holds). A rule has a rule-level application when its policy terms include `flat`, `basis_fee`, a minimum, a maximum or a discount, or when it is a fee rule (classes `service_fee`, `other`). Quantity is 1. Amount is the magnitude of the signed sum of the rule's rule-level charges plus, for a fee rule, its fee lines' line-level charges; `Credit` is set when that sum is negative. The application is written even when the sum is 0, so a second candidate for the period cannot add a charge for that rule. Two rules mapped to the same rule-level scope are refused at claims-revision approval. **Credit usage rows** (a usage line whose net cost is negative) refuse `claim_unmapped` (Q13); this differs from a rule-level row, whose negative signed sum is carried as `Credit`, because a source capacity cannot be negative while a rule-level row only occupies its period scope. Treatment of absorbed, covered, basis and not-sold lines is in 4.2 | A sale amount with markup would exceed a cost capacity (`HB-214` test 100 / 50); the line ID is the stable row key (`approvalnormalized.go:384-399`); charge kinds at `modules/rating/types.go:197-204`, `:243-248` | Owner names other units |
| R3 | Where billing uses claims | **Judge** (`Check`; it stores nothing except a journaled hold record when asked to hold) at `financial_charge.request`. **Reserve pinned**, all or none, at `financial_charge.approve` inside the seal. **ERP preparation** refuses `prerequisite_failed` unless every application of the candidate is pinned and active for that candidate. **Confirm** at ERP result application, without re-judging eligibility or terms. **Release** of a pinned reservation only when its charge request is rejected, withdrawn, superseded by a correction, or reset after restart without re-approval; never while the request is approved. After preparation nothing releases it; it reads `outcome_unknown` until the ERP result is applied | `claim-and-numeric.md:27`, `:37`; seal at `financialcharge.go:101-146`; dispatch at `financialerpprepare.go:146` | Owner chooses confirmation at approval or at issuance |
| R4 | Eligibility source of truth (AR-01) | Path, kind and billability come from the approved `organizations` terms revision in force, through `SellingEligibility` for the billing profile's issuer. The claims revision is the record of the following, approved by two people: route, external reference, instances, the rule-to-component map and the effective interval. At claims-revision record, at its approval and at every reserve and check, the server re-derives billability; when the terms revision has moved, these refuse `evidence_stale` until a new claims revision is approved. Confirmation of an existing pinned reservation does not re-derive it (R3) | `organizations/rules.go:13-55`, HYB-179 5.4; avoids two truths for AR-01 | Owner moves routes into contract terms |
| R5 | Default route | A contract component without an approved claims revision, or with route `unknown`, holds (`route_unknown` with a hold record). The sample seed approves a `platform` revision for the sample contracts through the same two-person path | Conservative (DB-03: an unknown external ledger holds) | Owner allows a default route |
| R6 | Partial external orders (AUD-DB-03) | An external order is recorded as an **external application**: a confirmed application with origin `external`, an `erpledger` anchor reference of the same customer and connection, and a quantity and amount (`source` mode) or a sub-interval (`interval` mode). It is two-person. It consumes coverage like a platform application, so only the remainder is billable in the module. Through billing, a capture claims whole lines, so a candidate over a partly ordered line is refused `claim_capacity_exceeded`; billing the remainder waits for HYB-205 F1 (AR-07), and how it is priced is Q12. Route `external_order` without an external application keeps refusing the whole scope (`routed_externally`). A partial amount within one interval-mode period cannot be expressed | Reuses the ledger's overlap and capacity rules; anchors at `erpledger/types.go:194-201` | Owner defines partial prepayment of a fee |
| R7 | Unknown-route hold record | A `route_unknown` refusal stores or updates one hold for (scope, interval), as a journaled write. A second kind, `claim_conflict`, is stored when ERP result application cannot confirm (R3, 4.2); it blocks issuance of the candidate and is resolved only by two people. The hold records first and last time seen, count and the last candidate. It is listed by a read and reads `resolved` when an approved revision gives the scope a known route. Holds are bounded by `claims_holds` and refuse new candidates (`prerequisite_failed`) when full | F12 gap; fail toward holding | — |
| R8 | Restatements under a new source line | Each `source` application carries a **fingerprint**: a digest of provider, account scope, period, class, SKU, service and usage key. A new source whose fingerprint equals that of an active application of another source in the same scope is refused `usage_restated`. It is accepted when `corrects` names an effective reversal of that application, or after a two-person `claim.restatement_dismiss` for that pair. Same-key restatements stay `capacity_mismatch` | M4 gap; U1; false holds are preferred to double billing | Owner supplies a provider restatement reference |
| R9 | Cancelling pending reversals | `claim.reversal_cancel` is allowed for the reversal's author, or for a holder of `approve_claim_changes` who is not its author. A cancelled reversal never takes effect and stays in history. It counts toward the 1,000 reversals per application | N4 gap | — |
| R10 | Application identifiers and keys | Application ID = `ca-` + 40 hex of a digest of (workspace, candidate, candidate digest, claimable row key). Reversal and external IDs are derived the same way from the command target and the idempotency-protected request. No key-to-application table is kept | `modules/commands` scopes keys and replays (`execute.go:342-358`); deterministic IDs make a replay after restart an identical repeat | — |
| R11 | Locks | Keep one registry mutex. Every batch is judged in canonical order (contract, component, instance, start, ID), so a later split into per-contract or per-pool locks cannot deadlock. Lock narrowing waits for a measured need | Correct and short; U3; `design-first.md` forbids abstractions for future consumers | Measured contention |
| R12 | Shared pools | **Deferred.** A source stays under one scope. Pools arrive with the SP-07 contract-pool ticket, which also defines the pool record | No pool definition exists (2.1); `design-first.md` | SP-07 ticket |
| R13 | Persistence | `<data>/claims/journal.jsonl` through `modules/appendjournal`. Constraints are enforced by the module on write and re-judged on restore (overlap, capacity, reversal sums, unique identifiers), and any violation is `ErrConfig`. SQL constraints follow the product storage decision (U2) | Pattern of `fxjournal.go`, `contractsjournal.go` | Owner names a database |
| R14 | Installation gate | Claims use from billing follows the financial chain: sample installation, boot workspace, human session (`financialcurrent.go:12-15`). Claims commands and reads are workspace-bound and are not limited to the boot workspace | Fact of the chain | Chain opens beyond the sample |

# 4. Model

## 4.1 Module additions (D, steps 1 to 3)

**Reservations and checks.**

- **Pinned reservations.** `Application.Pinned bool`. When it is true, `Lifetime` must be 0, the reservation never expires, and it is released only by `Release`. `Application.Credit bool` marks an interval application of a negative rule-level charge (amount is the magnitude); it is printed in the digest. When it is false, the lifetime stays 1 to 86,400. Pinned is printed in the digest as a new last field. The label stays `billing_application_v1`, with absent printed as empty, so existing digests are unchanged.
- **Batch reservation and checks.**
  - `ReserveBatch(workspace, []Application, actor)` is all or none. It is judged in canonical order, and each later member sees the earlier ones.
  - `Check` judges a batch the same way. It stores no application; with `hold: true` it may store or update a hold record, which is a journaled write.
  - A refusal returns the first refused member and its reason.
- **Confirming pinned reservations.** `ConfirmPinned(workspace, ids, actor)` confirms pinned reservations all or none without the N6 eligibility re-judgement; it is rejected only when a member is not a pinned, active reservation (released, replaced or unknown). Unpinned `Confirm` keeps N6.
- **Rule-level-scope uniqueness.** Approving a claims revision whose rule map sends two rules to the same rule-level scope (component and `<instance>.rule`) is rejected.

**External applications and holds.**

- **External applications (R6).** `RecordExternal(workspace, application, reference, author)` records a pending external application. `ApproveExternal(..., approver)` makes it confirmed by another actor. The route of the covering revision must be `external_order` with the same reference. An external application is judged by the same overlap, capacity and source rules. A new reason `external_partial` lets a platform application through route `external_order` **only** when it fits beside external applications under the rules of R6; otherwise `routed_externally` as today. Origin is printed in the digest.
- **Holds (R7).** `Hold` is keyed by (scope, start, end). `Holds(workspace, contract)` and `Hold(workspace, id)` read them. A `route_unknown` hold is written only by `Reserve`, `ReserveBatch` or `Check` with `hold: true`. A `claim_conflict` hold is written by `RecordConflict(workspace, candidate, ids, reason, actor)` and resolved by `ResolveConflict` with a second actor's `ApproveResolution`.

**Restatements and reversals.**

- **Restatement (R8).** `Application.Fingerprint` (64 hex, required in `source` mode) is printed in the digest. A new reason `usage_restated` sits after `source_in_other_scope` and before `capacity_exceeded`. `DismissRestatement(workspace, source, other, author)` and its approval by another actor record a dismissal pair.
- **Cancellation (R9).** `CancelReversal(workspace, id, actor)` takes a pending reversal to `cancelled`. An approval after cancellation is rejected, and a repeat returns it.

**Persistence and limits.**

- **`Op` and `Restore` (R13).** One `Op` per successful write. Fields: kind, workspace, actor, time, and the request (eligibility, application batch, confirm batch, release, reversal, approval, cancellation, external, hold, dismissal). `Restore` replays through the same judgement and then re-checks the four invariants of the HB-214 property test over every workspace. Format pins are in `modules/claims/format_test.go`. New members are `omitzero`.
- **Limits.** `Holds` (default 100,000) and `Dismissals` (default 100,000) are added to `Limits`. The existing bounds are unchanged. A per-workspace share (`Workspaces`, with applications, sources and holds each bounded per workspace at total divided by workspaces) keeps one workspace from filling the registry.

## 4.2 Billing use (D, step 6)

**Claimable rows.** HYB-215 fixes the `claimable[]` members that HYB-205 8b emits (R15 there):

- `row`, `contract`, `rule`, `component`, `instance`, `mode`, `start`, `end`;
- `source`, `fingerprint`, `cap_quantity`, `cap_amount`;
- `quantity`, `amount` (signed for rule-level rows), `credit`, `currency`;
- `state` (`mapped` or `unmapped`).

The component and instance come from the approved claims revision's rule map (R4). A rule mapped by none or by two components is `unmapped`.

**Which rating results produce rows** (`modules/rating/types.go:243-264`, `:288-310`):

- **Usage rows.** One per line of class `csp_usage` or `licence` that carries a line-level charge (`rated`, `passed_at_cost`), `source` mode on the rule's usage scope. Their `cap_amount` and `amount` sum to the net costs of the claimed lines.
- **Rule-level rows.** One per rule as defined in R2, `interval` mode on the rule's rule-level scope; its signed amount equals the rule's rule-level charges plus, for a fee rule, its fee lines' charges. Fee lines produce no usage row.
- **Netted absorbed lines** (`Result.Netted`, a member whose `Into` is another line) are not claimed; the representative line claims the net quantity and net cost.
- **Covered lines** under a flat fee's inclusion (`Result.Covered`) are not claimed as sources; the flat rule's interval application claims the period (residual: a covered line billed again in another candidate is caught only by R23 and the seal target).
- **Basis lines** of a basis fee (`Result.Basis`) are not claimed (AR-01); only the fee is.
- **Not-sold lines** (`Result.NotSold`, HYB-205 5a) are not charged and not claimed, so a later sale of them is not blocked by claims.
- **Credit usage rows** (negative net cost after netting) are `unmapped` and refuse `claim_unmapped` (R2, Q13). A rule-level row with a negative signed sum is not a credit usage row; it carries `Credit`.

1. **`financial_charge.request`.**
   - It refuses `prerequisite_failed` with finding `claim_unmapped` when any row is unmapped.
   - It calls `Check` with `hold: true`. A refusal answers `prerequisite_failed` with finding `claim_<reason>` and the first refused row. Only a `route_unknown` hold is stored (journaled).
2. **`financial_charge.approve`.**
   - Inside `preserve.seal(plan.spec, decide)`, before `decide`, it calls `ReserveBatch` with `Pinned: true`. This is journaled before memory changes.
   - If the seal or the decision fails afterwards, the same critical section calls `Release` for the batch.
   - Application IDs are deterministic (R10). After a restart resets the approval (approvals are in memory, HB-221), a re-request and re-approval of the same candidate reach an identical `ReserveBatch` repeat and reuse the stored pinned applications.
   - A refusal answers `prerequisite_failed` with `claim_<reason>`. This is the concurrent-approval case: of two candidates for one scope, at most one is approved.
3. **ERP preparation.** `prepareLocked` (`financialerpprepare.go:146`) refuses `prerequisite_failed` with finding `claim_not_pinned` unless every application of the candidate is pinned, active and reserved for that candidate.
4. **ERP result application.** `applyResultLocked` calls `ConfirmPinned` for the candidate's applications before writing the receipt. Eligibility and terms are not judged again. If confirmation is impossible, the receipt is still written, a `claim_conflict` hold is recorded for the candidate in the same critical section, and the answer carries finding `claim_conflict`; it never answers only `evidence_stale`. An identical repeat is a repeat.
5. **Issuance.** The issuance source (`financialissuancesource.go:49`) refuses `prerequisite_failed` with finding `claim_conflict` while the candidate has an unresolved `claim_conflict` hold; two people resolve it (`claim.conflict_resolve|resolve_approve`).
6. **Release.** A pinned reservation is released only when its charge request is rejected, withdrawn, superseded by a correction, or reset after restart without re-approval. While the request is approved, `claim.release` is refused `invalid_stage`, and after ERP preparation nothing releases it.
7. **Corrections.**
   - **Not yet confirmed.** A correction candidate (`correction` field) whose original applications are still pinned reserves with `replaces`. Replacement is allowed for pinned reservations of the same scope.
   - **Already confirmed.** When the originals are confirmed, the correction needs an effective reversal and `corrects` naming it. Otherwise it is refused `claim_already_claimed`.
8. **AR-01.** Under a direct contract, the basis lines of a basis fee (HYB-205 `Result.Basis`) produce no claimable rows. Only the fee does, in `interval` mode.

## 4.3 Server registry, journal and settings (D, step 4)

- **Construction.** A `claims.Registry` is constructed at start with the settings' limits and restored from `<data>/claims/journal.jsonl`.
  - A `settings` record comes first and again on any change; then one `command` record per write `{actor, reason, op}`.
  - A failed append fails the registry (503). A corrupt or settings-less journal gives `ErrConfig`.
- **Settings.** Bounded, and 0 means the default. They map to the module limits:
  - `claims_contracts`, `claims_applications`, `claims_sources`, `claims_reversals`, `claims_batch`, `claims_holds`, `claims_dismissals`, `claims_workspaces` (per-workspace share);
  - `claims_journal_mib` (default 256) and `claims_journal_reserve_mib` (default 8).

  Releases, cancellations and confirmations may use the reserve.
- **Record sizes.** The maximum encoded size per record is measured and pinned in step 4. Applications are written in parts of at most 250.

## 4.4 Commands, rights and reads (D, steps 4 and 5)

**Rights.** These are new `auth` actions with gate aliases and `ClaimRights()`, following the FX pattern (`modules/auth/types.go:146-150`):

- `author_claim_routes`: record or withdraw claims revisions, external applications and restatement dismissals;
- `approve_claim_changes`: approve those, approve reversals, and cancel others' pending reversals;
- `operate_claims`: record reversals and release pinned reservations in the states of R3;
- `view_claims`.

The seed grants follow the FX seed. Assistants and API clients are refused on every write.

**Commands.** These are mutating with an idempotency key, and the target is the contract or application:

- `claim.revision_record|approve|withdraw`;
- `claim.external_record|approve`;
- `claim.reversal_record|approve|cancel`;
- `claim.release`;
- `claim.restatement_dismiss|dismiss_approve`;
- `claim.conflict_resolve|resolve_approve`.

**Refusals.**

- Shape: `invalid_request`.
- Missing, or another workspace: `not_found`, with a byte-identical body.
- Author approving: `self_approval_denied`.
- Stored state: `invalid_stage`.
- Moved terms: `evidence_stale`.
- Room: `prerequisite_failed`.
- Journal failure: `dependency_unavailable`.

**Trust hold.** The trust-hold table gains one row per command. Approvals and releases are allowed during a hold. The total is 380 on main plus the new rows, recomputed at merge.

**Reads.** All reads take `view_claims` and are workspace-bound:

- `GET /api/v1/claims/contracts/{id}`: revisions, the effective end, and the derived billability per component;
- `/claims/applications/{id}`, including reversals;
- `/claims/coverage?contract&component&instance`;
- `/claims/sources/{id}`;
- `/claims/holds?contract`;
- `/claims/externals?contract`.

The OpenAPI `x-reads` are pinned.

# 5. Tenant boundaries and permissions (D)

- **Workspace from the session.** The workspace comes only from the session. The module keys every record by workspace (`registry.go:102-109`).
- **Indistinguishable refusals.** Another workspace's contract, application, reversal, external application, hold, source or dismissal answers the same `not_found` body as a missing one, on every command and read.
- **External references.** The `erpledger` anchor named by an external application must exist in the same workspace, with the same customer and connection as the contract's billing profile. Otherwise `not_found`, with no detail.
- **Billing use (R14).** It runs only in the boot workspace of a sample installation, inherited from `financialcurrent.go:12-15`. That is a residual, not a safety claim.
- **Two-person rules.**
  - The revision author, the external recorder, the reversal recorder and the dismissal author cannot approve their own act.
  - Approvers are rechecked for their right at approval time, not by a recorded flag.
  - A reversal approver must also not be the charge approver of the application's candidate (R1 extension, conservative).
- **Human-only writes.** System writes are limited to the billing-use calls of 4.2, recorded with the session's human actor.

# 6. Public contract (D)

- **`modules/claims` API.**
  - New: `Pinned`, `Credit`, `Fingerprint`, `ReserveBatch`, `ConfirmPinned`, `RecordConflict`, `ResolveConflict`, `ApproveResolution`, `Check`, `RecordExternal`, `ApproveExternal`, `CancelReversal`, `DismissRestatement`, `ApproveDismissal`, `Holds`, `Hold`, `Op`, `Restore`, limits.
  - New reasons: `external_partial`, `usage_restated`; new reversal state `cancelled`; hold kinds `route_unknown` and `claim_conflict` with states `held` and `resolved`; revision approval rejects two rules on one rule-level scope.
  - Digests of existing applications are unchanged (pinned by test).
- **Server.**
  - New `auth` and gate actions; thirteen new commands; six reads; ten settings; the claims journal format.
  - New findings `claim_<reason>` and `claim_unmapped` on `financial_charge.request` and `approve`.
  - ERP preparation refuses `prerequisite_failed` with `claim_not_pinned` (B1).
  - ERP result application writes the receipt and records a `claim_conflict` hold when confirmation is impossible; issuance refuses `claim_conflict` while it is unresolved (B2).
  - One rule-level row per rule on its `<instance>.rule` scope (B3), with `Credit` for a negative signed sum; credit usage rows refuse `claim_unmapped`.
  - The `claimable[]` members fixed in 4.2.
- **Unchanged.** Candidate envelopes and their digests (claimable is a read projection, not an envelope member), approvals stages, and `erpledger` refusals.

# 7. Steps

Each step is one branch and one PR from `origin/main`. Every step:

- keeps `gofmt -l`, `go vet ./...` and `go test -race -count=1 ./...` green, with the server suite alone under `-timeout 40m`;
- keeps files under 1,500 lines;
- records its review in `docs/features/HYB-215/review.md`;
- is merged after its review passes and blocking findings are re-reviewed.

Module steps extend the HB-214 property test and its `math/big.Rat` reference model, and run a hand-mutation pass summarised in `review.md`.

| Step | Content | Size | Review class | Depends on |
| --- | --- | --- | --- | --- |
| 1 | Module: pinned reservations, `ReserveBatch`, `Check`, canonical batch order, `CancelReversal`, `ConfirmPinned`, `Credit` | ~1,200 | financial, public contract | — |
| 2 | Module: external applications and `external_partial`, hold records, fingerprints, `usage_restated`, dismissals, `claim_conflict` holds, rule-level-scope uniqueness at revision approval | ~1,400 | financial, public contract | 1 |
| 3 | Module: `Op`, `Restore` with invariant re-check, format pins | ~1,000 | DBA | 2 |
| 4 | Server: rights, settings, claims journal and replay, workspace bound, reads, trust-hold rows, seed grants | ~1,300 | tenant, DBA, public contract, security | 3; HYB-205 7b merged |
| 5 | Server: revision commands with terms derivation (R4), external commands with anchor check, reversal, cancel, release and dismissal commands, seed revisions | ~1,400 | financial, tenant, public contract | 4 |
| 6a | Billing use: `claimable[]` members (usage, rule-level and credit rows), judge at request, pinned reserve inside the seal, deterministic IDs across restart | ~700 | financial, tenant, public contract | 5; HYB-205 8b and HYB-209 8 merged |
| 6b | ERP preparation guard, release states, restart before re-approval | ~500 | financial, tenant, public contract | 6a; HYB-209 9 merged |
| 6c | `ConfirmPinned` at ERP result application, `claim_conflict` hold and its two-person resolution, issuance block, corrections | ~800 | financial, tenant, public contract, DBA | 6b |
| 7 | Independent QA and DBA verification; AUD-AR-01 and AUD-DB-03 at system level | ~500 of records | QA, DBA (read-only, separate from author) | 6c |

No step needs the `ui-designer` role. Screens are the proposed follow-up ticket (section 9).

## 7.1 Step 1. Pinned reservations, batches, checks and cancellation (financial, public contract)

**Allowed files.**

- `modules/claims/{types.go, reserve.go, ledger.go, digest.go, read.go}`;
- new `modules/claims/batch.go` (created by this step);
- tests `modules/claims/{batch_test.go, ledger_test.go, refusal_test.go, property_test.go, bounds_test.go, helpers_test.go}`;
- `docs/features/HYB-215/review.md`.

**Acceptance.**

- **Pinned reservations.** A pinned reservation is active after any clock move. A pinned reservation with a lifetime, or an unpinned one with lifetime 0, is invalid.
- **Batches.**
  - A batch of three, where the third overlaps the first, refuses the whole batch with the third's index and `already_claimed`, and stores nothing.
  - Canonical order is independent of input order (property).
  - `Check` equals `ReserveBatch` on reasons and stores nothing (property).
- **Replacement.** `replaces` of a pinned reservation of the same scope is accepted; across scopes it is rejected.
- **Cancellation.**
  - Cancel by the author is accepted; by an approver other than the author it is accepted.
  - Approval after cancellation is rejected; a repeat cancellation returns the cancelled reversal.
  - A cancelled whole reversal frees nothing.
- **Digests.** Every HB-214 digest pin is unchanged.
- **Mutation run.**

## 7.2 Step 2. External orders, holds, restatements (financial, public contract)

**Allowed files.**

- `modules/claims/*` (new `external.go`, `hold.go`, `restate.go` with tests);
- `docs/features/HYB-215/review.md`.

**Acceptance.**

- **Partial external orders, source mode.** On a source of 100 / 50 with an approved external application of 40 / 20, a platform 60 / 30 is accepted and 61 / 30 is refused `capacity_exceeded`.
- **Conflict holds.** `RecordConflict` stores a hold; resolution by one person is rejected; two people resolve it.
- **Revision approval.** Two rules mapped to one rule-level scope are rejected.
- **Partial external orders, interval mode.** An external sub-interval January to March leaves April billable and refuses February `already_claimed`.
- **External applications.**
  - An external application under route `platform` is rejected.
  - Self-approval is rejected.
  - An unapproved external application frees nothing and blocks nothing.
- **Holds.**
  - A `route_unknown` with `hold` creates one hold, and a repeat increments its count.
  - A new approved `platform` revision makes the hold read `resolved`.
  - Holds at their limit give `ErrLimit` from `Check`.
- **Restatements.**
  - The same fingerprint under a new source is refused `usage_restated`.
  - With `corrects` naming an effective reversal of the original it is accepted.
  - After a two-person dismissal it is accepted, and dismissal by one person is rejected.
  - The order of the new reason against `source_in_other_scope` and `capacity_exceeded` is tested pairwise.
- **Properties.** The property model gains external applications, holds and fingerprints.

## 7.3 Step 3. Format and restore (DBA)

**Allowed files.**

- new `modules/claims/{journal.go, format_test.go, restore_test.go}`;
- `modules/claims/registry.go` (note hook);
- `docs/features/HYB-215/review.md`.

**Acceptance.**

- Every `Op` kind restores to equal reads.
- Restore of a sequence that would overlap, exceed a capacity or over-reverse fails with `ErrConfig`.
- A truncated last record is handled the way `appendjournal` handles one.
- Encodings are pinned.
- A property test: a random sequence restored equals the live registry on every read.

## 7.4 Step 4. Server registry (tenant, DBA, public contract, security)

**Allowed files.**

- new `apps/api/server/{claimsjournal.go, claimssettings.go, claimsauthority.go, claimsreads.go}` and their tests;
- `apps/api/server/{server.go, settings.go, trusthold.go, trust_hold_test.go, approvalseed.go}`;
- `modules/auth/types.go`, `modules/gate/types.go` and their tests;
- `docs/features/HYB-215/review.md`.

**Acceptance.**

- **Settings.** Settings at bounds, out of range and 0.
- **Restart and journal.**
  - Restart with every record kind.
  - An over-maximum record is refused before append.
  - The reserve admits a release and refuses a revision record.
  - A journal violation gives `ErrConfig`.
- **Tenant and rights.**
  - Another workspace gets a byte-identical `not_found` on every read.
  - `sample-admin-3` and non-grantees are refused.
  - Assistants and API clients are refused.
- **Trust-hold total.** The total is recomputed.
- **OpenAPI.** `x-reads` are pinned.

## 7.5 Step 5. Claims commands (financial, tenant, public contract)

**Allowed files.**

- new `apps/api/server/{claimscommands.go, claimsterms.go, claimsexternal.go}` and their tests;
- `apps/api/server/{claimsauthority.go, claimsreads.go, trusthold.go, trust_hold_test.go, approvalseed.go}`;
- `docs/features/HYB-215/review.md`.

**Acceptance.**

- **Revisions and terms (R4).**
  - A revision whose path or billability disagrees with `SellingEligibility` is refused `evidence_stale`.
  - A terms revision approved after the claims revision makes reserve and confirm refuse `evidence_stale` until a new claims revision is approved.
  - Under a direct contract, a CSP component marked billable is refused.
  - The rule map: an unknown rule is refused, and a rule mapped twice is refused.
- **External applications.**
  - An anchor of another customer or connection gets `not_found`.
  - An anchor of another workspace gets an identical `not_found`.
- **Reversals and releases.**
  - Two-person reversal and dismissal.
  - Cancellation by author and approver.
  - Release of a pinned reservation is refused once an `erpledger` submission of its candidate is live.
- **Seed.** The seed creates its revisions through the two-person path and boots identically twice.
- **Concurrency.** `-race` on concurrent revision approvals and releases.

## 7.6 Steps 6a, 6b and 6c. Billing use (financial, tenant, public contract; 6c also DBA)

**Allowed files (6a).** `apps/api/server/{financialcharge.go, candidateread.go}`, new `apps/api/server/{claimsbilling.go, claimsclaimable.go}` and their tests, `apps/api/server/{financialcharge_http_test.go, financialcharge_edges_test.go}`, `docs/features/HYB-215/review.md`.

**Acceptance (6a).**

- **Rows.** Usage rows sum to the net costs of the claimed lines; one rule-level row per rule, whose signed amount equals the rule's rule-level charges plus, for a fee rule, its fee lines' charges (a 0 sum still writes the row), and fee lines produce no usage row; netted absorbed, covered, basis and not-sold lines produce no rows; a credit usage row refuses `claim_unmapped` while a negative rule-level row carries `Credit`.
- **Usage and rule-level claims of one rule.** A flat rule with a discount, and a markup rule with a minimum, are each approved with one usage claim and one rule-level claim and no self-conflict (`mode_mismatch` or `already_claimed`).
- **Concurrency in the module through `Check`.** Two batches for one contract month that differ in account scope: the second is refused `already_claimed` by `Check` and by `ReserveBatch` after the first is pinned, under a new idempotency key, another client and a new pricing-policy version. Through the server this case stays NOT_RUN until HYB-205 F5, because R23 refuses the second capture first.
- **Recurring service.** The next month and another instance are approved.
- **AR-01.** A direct contract's basis fee claims only the fee.
- **DB-03.** An external order refuses a new candidate; a partial external order refuses the candidate `claim_capacity_exceeded`; an unknown route refuses at request and lists a hold.
- **Seal failure.** A seal failure after reservation releases the batch (fault injection).
- **Restart before re-approval.** After a restart resets the approval, a re-request and re-approval of the same candidate reuse the stored pinned applications (identical repeat of the deterministic IDs).
- **Unchanged pins.** Candidate envelope pins v5 to v10 are unchanged. Another workspace's candidate is not found.

**Allowed files (6b).** `apps/api/server/{financialerpprepare.go, claimsbilling.go, claimscommands.go}` and their tests, `docs/features/HYB-215/review.md`.

**Acceptance (6b).** Release while the request is approved is refused `invalid_stage`; preparation after a release is refused `claim_not_pinned`; a rejected, withdrawn or superseded request releases; a request reset after restart and not re-approved may be released; a restart after preparation never releases.

**Allowed files (6c).** `apps/api/server/{financialerpresultapplication.go, financialissuancesource.go, claimsbilling.go, claimscommands.go}` and their tests, `docs/features/HYB-215/review.md`.

**Acceptance (6c).** The ERP result application confirms pinned applications after a terms revision moved (no re-judgement); when confirmation is impossible (fault injection), the receipt is written, a `claim_conflict` hold is listed, issuance is refused `claim_conflict`, one person cannot resolve it and two can; a restart between approval and result application keeps the reservation pinned and the result application confirms it; a correction before preparation replaces; after confirmation it is refused without a reversal and accepted with an approved reversal and `corrects`.

## 7.7 Step 7. Independent verification (QA, DBA)

**QA** plans and runs the section 1 acceptance through commands:

- AUD-AR-01: the same CSP input under a direct and a resale contract;
- AUD-DB-03: an existing order, a partial order, duplicate purchase documents held by `erpledger` and an unknown external ledger;
- HB-21: new keys, another client, concurrent runs, partial billing and late corrections.

**The DBA** reviews the journal format, restore invariants, capacity arithmetic and limits. Both are separate from the author.

# 8. Sequencing against HYB-205 and HYB-209

| HYB-215 step | Files shared with | Rule |
| --- | --- | --- |
| 1 to 3 | None: `modules/claims/*` only | May start now, in parallel with HYB-205 6a to 8b and HYB-209 8 and 9 |
| 4 | HYB-205 7a and 7b: `settings.go`, `trusthold.go`, `trust_hold_test.go`, `server.go`, `approvalseed.go` | After HYB-205 7b merges. If the owner reorders, the later PR rebases, keeps both rows and recomputes the trust-hold total |
| 5 | `trusthold.go`, `trust_hold_test.go`, `approvalseed.go` | After step 4. Rebase rule as step 4 against any HYB-205 or HYB-209 step merged meanwhile |
| 6a | HYB-205 8b: `candidateread.go` (`claimable[]`), `financialsubject.go` read; HYB-209 8: `financialcurrent.go`, `approvalproducer.go` (read only here) | After HYB-205 8b and HYB-209 step 8. HYB-205 8b emits the 4.2 members and depends on this design's approval |
| 6b | HYB-209 9: ERP final and posting-intent paths beside `financialerpprepare.go` | After HYB-209 step 9, unconditionally |
| 6c | `financialerpresultapplication.go`, `financialissuancesource.go` (HYB-205 8b touches the issuance source) | After 6b |
| 7 | — | After 6c; may share QA sessions with HYB-205 step 10 and HYB-209 step 11 |

The chain is: HYB-207 step 9, then HYB-209 steps 8 and 9, and HYB-205 steps 6a to 8b. HYB-215 steps 1 to 3 do not wait. Steps 4 and 5 wait only for HYB-205 7b. Step 6a waits for HYB-205 8b and HYB-209 8; 6b waits for HYB-209 9; 6c follows 6b. HYB-205 F5 must not lift R23 before the rule-level and usage claims of 6a exist.

# 9. Covered elsewhere, deferred and proposed split

| Item in the ticket | Where | Status |
| --- | --- | --- |
| HTTP idempotency layer | `modules/commands` (2.1) plus R10 deterministic identifiers | Covered; no new layer |
| Locks per contract or pool in fixed order | R11 canonical order; one mutex | Narrowing deferred until measured (Q10) |
| Shared pools as a scope | SP-07 contract-pool ticket (to be filed with HYB-205 residuals) | Deferred (R12, Q9) |
| Persistence with database constraints | Journal and restore invariants (R13) | SQL constraints deferred to the storage decision (U2, Q11) |
| QA-09 opening and prepaid balances | W-22, W-37 | Out of scope (ticket) |
| ERP recognition cadence | W-24 and ERP work items | Out of scope (ticket) |
| Purchase-document reconciliation (DB-03) | `erpledger` (HB-226) | Covered at ERP level |
| Screens | **Proposed follow-up ticket "W-21 claims screens"**: holds, coverage, external orders, reversals with cancel, revisions with the derived billability; `ui-designer` review; owner screen verification | Not created |

**Split.** Steps 1 to 7 fit one ticket of about 8,300 lines in nine PRs. Only screens are split out. If the owner prefers smaller tickets, steps 1 to 3 (module) and 4 to 7 (server and use) split cleanly at step 3.

# 10. Risks

| Risk | Effect | Handling |
| --- | --- | --- |
| Pinned reservations never expire (R3) | An abandoned approved charge blocks its scope | Release before dispatch; after dispatch, reversal; a holds and coverage read shows it |
| Fingerprint false positives (R8) | Genuine distinct lines hold | Two-person dismissal; owner question Q6 |
| Fingerprint false negatives (R8) | A restatement that changes SKU, service, class or usage key is not detected and is billed on top | Stays visible as a residual; Q6 |
| Terms and claims revisions must agree (R4) | Every terms change needs a new claims revision before billing | Intended (fail toward holding); the read shows derived billability |
| One mutex (R11) | Throughput at scale | Short critical sections; measured in step 7 (U3) |
| Approvals are not persisted (HB-221) | After restart a charge request resets, but its pinned applications persist | Conservative: the scope stays blocked; release before dispatch or reversal after |
| Journal read whole at start | Start-up time at large sizes | Measured in step 4 (residual, as HYB-209 4.9) |

# 11. Residuals and owner questions

**Residuals (not done by HYB-215).**

- Shared pools (SP-07).
- Lock narrowing.
- SQL constraints.
- Screens (follow-up).
- Claims use outside the sample boot workspace (R14).
- A provider restatement reference (U1).
- Restatements whose fingerprint differs from the original (false negatives of R8).
- Billing the remainder of a partial external order (waits for HYB-205 F1, Q12).
- Covered lines under a flat fee are not claimed as sources (4.2).
- Credit usage rows refuse (Q13).
- A partial prepayment within one interval-mode period (R6).
- Monetary-only credits as distinct from quantity reversals (`claim-and-numeric.md:39`).
- Coverage universes with typed coordinates beyond the interval and source modes (`claim-and-numeric.md:12-20`).
- Operating systems other than macOS.

**Owner questions.**

| No. | Question | Default in force |
| --- | --- | --- |
| Q1 | Confirm the HB-214 provisional choices (scope, modes, source under one scope, capacity, lifetime bound, reversals, supersession) | All kept (R1) |
| Q2 | Units: may a source be consumed by the sale amount instead of the cost? | Cost and quantity of the line; fees by period (R2) |
| Q3 | At which step is a scope consumed: charge approval, ERP result application or issuance? | Pinned at approval, confirmed at ERP result application (R3) |
| Q4 | Should routes and instances live in the contract terms instead of a claims revision? | Separate two-person claims revision, billability derived from terms (R4) |
| Q5 | How is a partial prepayment of a fee within one period expressed? | Not expressible; sub-intervals and source quantities only (R6) |
| Q6 | Which provider field identifies a restated line; which fingerprint members, and is the false-negative residual accepted? | Provider, account, period, class, SKU, service, usage key; two-person dismissal (R8) |
| Q7 | Who may cancel a pending reversal, and do cancelled ones count toward the limit? | Author or another approver; they count (R9) |
| Q8 | May a sample default route be `platform` for contracts without a revision? | No; hold (R5) |
| Q9 | Contract pools: definition, members, and whether a source may be shared across member contracts | Deferred to SP-07 (R12) |
| Q10 | Throughput target for concurrent billing runs | None; one mutex (R11) |
| Q11 | Product database and its constraints | Journal with restore invariants (R13) |
| Q12 | How is the remainder of a partially ordered line priced and billed (whole-line capture cannot bill it)? | Refused `claim_capacity_exceeded`; remainder waits for HYB-205 F1 (R6) |
| Q13 | How are credit usage rows (negative net cost) claimed? | Refused `claim_unmapped` (R2) |

# 12. Review classes for the design review

The design review covers five classes:

- **Financial:** consumption units, the billing points, external remainders, restatements, reversals.
- **Tenant and permission:** rights, two-person rules, confinement, `not_found`.
- **Public contract:** module API, commands, reads, findings, `claimable[]`.
- **DBA:** journal, restore invariants, limits.
- **Security:** no network, human-only writes.

One independent read-only reviewer may cover all five.

# 13. Verification of this document

Run on 2026-12-04 in `/private/tmp/hyb215d` on macOS (MacBook Pro):

| Check | Result |
| --- | --- |
| Front matter present, `status: draft`, every `sources` path resolves | PASS (script over the front matter) |
| Backtick paths under `docs/`, `modules/`, `apps/`, `migrations/` exist | PASS, except files that steps create (`docs/features/HYB-215/review.md`, `modules/claims/{batch,external,hold,restate,journal}.go`, `modules/claims/format_test.go`, `apps/api/server/claims*.go`) and the branch name |
| `git diff --check` and a single newline at end of file | PASS |
| `python3 -m unittest discover -s tests/docs_format -v` | FAIL, not from this document: seven files under `docs/features/HYB-341/` on main carry `active`, `implemented` or `verified`; this document is not listed |

Cited line numbers were read at main `d8ee51e2`. This was source inspection only; no product test ran for this document.

# 14. Design review outcome

Round 1 (2026-12-04, independent read-only reviewer, revision `05ff2499`): CHANGES REQUIRED with five blocking findings and several non-blocking ones, all taken. Corrections are folded into the sections named; a bounded re-review of them is required before step 1 starts.

| Finding | Resolution | Sections |
| --- | --- | --- |
| B1 single-person release opened a double-billing window | Release only when the charge request is rejected, withdrawn, superseded or reset after restart without re-approval, never while approved; ERP preparation refuses `claim_not_pinned` unless every application is pinned and active for the candidate; `financialerpprepare.go` in 6b with tests | 1, R3, 4.2, 6, 7.6 |
| B2 a rejected confirmation dropped a real ERP effect | `ConfirmPinned` does not re-judge eligibility or terms; when confirmation is impossible the receipt is written and a two-person `claim_conflict` hold blocks issuance | 1, R3, R4, R7, 4.1, 4.2, 6, 7.6 |
| B3 rule-level charges were not claimed | Round 1 correction: interval applications for rule-level charges. Re-review: still blocking (one application per charge collided with the usage scope and left zero sums unclaimed). Corrected with the reviewer's exact text: one rule-level row per rule on the distinct scope `<instance>.rule`, the signed sum of the rule's rule-level charges and fee-line charges with `Credit`, written even at 0; two rules on one rule-level scope refused at revision approval; a 6a test for a flat rule with a discount and a markup rule with a minimum; F5 must not lift R23 before these claims exist (recorded here and in the HYB-205 design); the cross-account-scope case is tested in the module and through `Check`, NOT_RUN through the server until F5 | 1, R2, 4.1, 4.2, 7.6, 8 |
| B4 the partial external remainder was unreachable | A partial order refuses the candidate `claim_capacity_exceeded`; the remainder waits for HYB-205 F1; owner question Q12; the module test stays | 1, R6, 7.6, 11 |
| B5 HYB-205 `claimable[]` was not aligned | HYB-205 R15, 4.7 and the 8b acceptance amended in the same commit to the 4.2 members and row rules; 8b depends on this design's approval | 4.2, 8; HYB-205 design |
| Non-blocking | Credit rows refuse `claim_unmapped` (Q13); `Check` and hold writes reworded as journaled; per-workspace share of limits; restart before re-approval reuses deterministic IDs (6a test); fingerprint false negatives kept as a residual and in Q6; 6a waits for HYB-209 8, 6b for HYB-209 9 unconditionally, step 6 split into three PRs; public-contract list extended | 3, 4.1, 4.3, 6, 7, 8, 10, 11 |

Round 2 (2026-12-04, bounded re-review of revision `85231149`): B1, B2, B4 and B5 and every non-blocking item resolved; B3 still blocking and corrected with the reviewer's exact text (R2, 4.2, 6, 7.6; HYB-205 4.7 and 8b). Q2, Q3, Q4 and Q8 stay with the root defaults.
