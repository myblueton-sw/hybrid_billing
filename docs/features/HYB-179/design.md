---
type: Design
title: Contract lifecycle and settlement commands, rights, bindings and the remaining W-15 scope
description: Records what of W-15 exists after HB-178 and HB-280 and designs dedicated contract rights, a workspace bound, an effective-dated per-contract policy with fixed terms, a final grace period and the suspended-day rule, binding of contracts to modules/organizations, evidence and owner checks rechecked at settlement, two-person terms, start, change, policy and settlement flows, an atomic bounded journal, a contract reference port for payment terms and recognition, and the O03 update, as ten mergeable steps with root decisions taken under the owner's delegation; revised after design review round 1.
status: draft
ticket: HYB-179
updated: 2026-12-03
tags: [HYB-179, W-15, contracts]
sources:
  - resource: ../HB-178/plan.md
  - resource: ../HB-178/verification.md
  - resource: ../HB-280/plan.md
  - resource: ../HB-280/verification.md
  - resource: ../HYB-193/design.md
  - resource: ../HYB-201/design.md
  - resource: ../../contracts/billing/payment-and-recognition.md
  - resource: ../../contracts/billing/source-pricing-and-cost-obligations.md
  - resource: ../../contracts/billing/claim-and-numeric.md
  - resource: ../../planning/v1.16/planning-reconciliation.json
  - resource: ../../planning/v1.16/planning-decisions.md
  - resource: ../../handoff/2026-12-02-build-out-handoff.md
---

# HYB-179 design

Written on 2026-12-03 in `/private/tmp/hyb179` (branch `feat/HYB-179-design`, main `2c75915f`) and revised the same day after design review round 1 (section 17). Design and step plan only; no product code. Marks: **F** fact read in code or records, **A** assumption, **U** unknown, **D** decision proposed here, **P** provisional default under the owner's 2026-11-29 direction (`docs/handoff/2026-12-02-build-out-handoff.md` section 1), recorded for the provisional-decisions register HYB-453, and **R** a decision taken by root under the owner's delegation of 2026-12-03, listed with its rationale in section 3.

# 1. Goal

Make the contract lifecycle and settlement of W-15 operable by the right people only, bound to the contract terms in `modules/organizations`, with checked references, a bounded number of workspaces, durable facts, and the open W-15 policy questions answered by changeable, conservative defaults. Close the W-15 parts that belong to the contract itself and hand the rest of AR-01, AR-10, PT and ERPC to the tickets that own those modules, through one contract reference port.

# 2. Facts

## 2.1 The ticket text is partly out of date (F)

The ticket (migrated from HB-179, created 2026-11-12) says nothing calls `modules/contracts`. That was true after HB-178. HB-280 (pre-launch phase 4d) later wired it:

- `apps/api/server/contracts.go` has list and detail reads (`GET /api/v1/contracts`, `GET /api/v1/contracts/{id}`, `boundary.go:101`, `:104`) and eight mutating commands `contract.suspend`, `contract.resume`, `contract.renew`, `contract.end`, `contract.withdraw`, `contract.evidence`, `contract.settle`, `contract.reopen` (`contracts.go:729-753`), with dry-run action hints (`contracts.go:464-508`). The detail read reports nine hint keys because `contract.evidence` has two, `contract.evidence.secured` and `contract.evidence.missing`.
- `apps/api/server/contractseed.go` seeds five sample contracts in the boot workspace, each with `organizations.ContractRevision` rows and real `Amend` calls (`contractseed.go:80-158`). The seed runs after the organizations seed and before the charge-candidate seed (`seed.go:107-109`).
- The O03 console screen reads and drives them (`apps/console/src/modules/organizations/pages/contracts/`, `apps/console/src/service/contracts.ts`).
- `candidatelifecycle.go:24-77` and `candidatepricing.go:33-98` read `SegmentsAt` for charge candidates and require every day of the period to be `active` under one revision (`candidatelifecycle.go:67`); a partial period is refused. `servicedeclaration.go:149-156` requires the contract to be `active` today. `Prorate` and `Correction` have no caller outside the module (repository grep, 2026-12-03).

## 2.2 What HB-280 left open (F)

- **One blanket right.** Every contract command uses `gate.AdministerInstallation` on `gate.InstallationKind` (`contracts.go:730`). Reads admit the same right (`users.go:112`). There are no dedicated contract actions; the installation action set has 31 members (`modules/auth/types.go:156-167`, pinned by `modules/auth/explain_test.go:38`).
- **Boot workspace only.** `Resolve` answers not found unless the session workspace is the boot workspace (`contracts.go:515-521`). The module bounds contracts per workspace (`Limits.Contracts`) but not workspaces (`HB-178/plan.md:250`, `HB-178/verification.md:493`).
- **No creation, no change.** There is no command for `start` or `change`, and none that appends a `ContractRevision`; revisions exist only through the seed (`contractseed.go:140`, `HB-280/plan.md` "Out of scope").
- **Single person.** Lifecycle, evidence, settle and reopen are single-administrator with a reason; ADM06 separates operator and reviewer, recorded as an owner residual (`HB-280/verification.md:52-60`).
- **References unchecked.** The module does not check that a revision, owner or evidence reference exists (`HB-178/verification.md:488`). The server sets the gap owner to the acting user (`contracts.go:642`) and checks only the identifier alphabet of `reference` and `follow_up` (`contracts.go:639`, `:650`). Nothing checks that the event's revision exists in `modules/organizations` or that the contract's billing profile matches its revision's parties.
- **In memory.** The registry, the server's contract metadata (`contractMeta`: name, profile, `timezone: "UTC"`, `cycle: "monthly"`, `contractseed.go:14-21`, `:149`) and the actor and reason of each write (`contractStore.writes`) are lost at restart. The module has no serialized format. `modules/organizations` is also in memory and filled only by the seed (`orgseed.go:34`, `:85`, `:92`).
- **Limits are constants.** `Contracts 200, Writes 200, Reserve 20, Batch 8` (`contractseed.go:49-51`).
- **Dates.** Lifecycle commands accept only days from today to 3,660 days ahead (`contracts.go:580`); "today" is UTC (`contracts.go:37-40`).
- **Grants.** Installation grants are re-seeded at every boot of a sample installation (`seed.go:116-122`, `:240-244`); the grant call sites are pinned by an allowlist (`revocations_test.go:140-157`).
- **Pins.** 290 registered commands and 290 trust-hold rows (`trust_hold_test.go:129`); the eight contract commands are `holdRefuse` (`trusthold.go:231-238`) and step-up applies to the `contract` family (`stepup_test.go:93`, `:130`).

## 2.3 The module (F)

`modules/contracts` (HB-178, extended with `CurrentPosition` and `QueryVersion` in `query.go`) keeps one append-only log and one sequence per (workspace, contract) for lifecycle batches, evidence, settlement and reopening; settlement state is stored independently and guarded (`HB-178/plan.md:34-108`). `Settle` refuses an ended contract unless the last evidence is secured, newer than the last batch and reopening, covers the end, and `asOf` is not before the end (`registry.go:300-337`); there is no grace period (`HB-178/plan.md:102`) and an open gap blocks settlement for good (`:104`). A contract without `end` stays `active` forever, labelled "not conservative" (`HB-178/plan.md:74`). Backdating is the correction path QA-02 asks for (`HB-178/plan.md:77`). `Prorate` takes the day basis and suspended-day rule from its caller (`prorate.go:21-36`); `actual_days` is the only basis (`HB-178/plan.md:143`). `Correction` refuses two results with different suspended-day rules (`HB-178/plan.md:149`).

## 2.4 Planning sources for the remaining W-15 scope (F)

- W-15 (HB-15) carries AR-01, AR-10 and QA-02, acceptance GH05, GH06, REV01, AUD-AR-01, AUD-AR-10, AUD-QA-02, PT-01 to PT-08 and ERPC-01 to ERPC-08; remaining decisions "proration, period transitions, termination remainder/grace and customer-specific terms/cadences"; packets D-03 and D-07; screens include O03 (`planning-reconciliation.json:410-434`, work item at `:422`, remaining at `:427`).
- SP-08: start, change, renewal, suspension, termination with "late-source grace", cycle change; "Without a declared policy, proration is not finalized by any arbitrary method"; case H22-P19 "Contract without a proration policy: period remains unfinalized with a blocking reason" (`source-pricing-and-cost-obligations.md:121-134`, `:181`).
- Numeric contract: rounding scale and mode come from the approved policy; "Rounding to a currency quantum uses exact integer quotient/remainder against that quantum, not an assumed power-of-ten currency" (`claim-and-numeric.md:47-49`).
- Payment terms: contract-specific net days from the issue date; terms are a contract revision attribute; issued snapshots never recalculate (`payment-and-recognition.md:12-24`). Recognition: billing cadence and monthly recognition cadence are separate axes and part of the proposed contract configuration (`payment-and-recognition.md:34-46`).
- Sales eligibility: AR-01 direct or resale and payment responsibility; AR-10 independent data-centre products and SLA approval (`domain-contracts.md:101`).
- D-03 and D-07 are OPEN (`planning-decisions.md:34`, `:38`).
- Rating: `rating.Policy.Quantum` is a string (`modules/rating/types.go:125`) accepted only as `1`, `0.1`, `0.01`, `0.001` or `0.0001` (`validQuantum`, `types.go:33-35`); the compiled policy parses it and keeps its scale (`compile.go:200-204`).

## 2.5 Where the rest of AR-01, AR-10, PT and ERPC already lives (F)

| Item | Package-level delivery | Server caller today | Follow-up that owns the rest |
| --- | --- | --- | --- |
| AR-01 contract terms (path, payment responsibility, eligible scope) | `modules/organizations` `ContractRevision`, `AppendContractRevision`, `SellingEligibility` (HB-168; `registry.go:289-360`, `rules.go:13-55`) | Seed only; candidate pricing reads `contract.Path` (`candidatepricing.go:58`) | This ticket (terms commands and approval) |
| AR-01 billing applications and rebilling block | `modules/claims` (HB-214) | None | HYB-215 (payment responsibility per item, AUD-AR-01); HYB-205 (direct contract fee as a rate of a basis) |
| AR-10 components, inclusions, SLA credits | `modules/components` (HB-219); AUD-AR-10 at package level (`HB-219/verification.md:76-82`) | None | HYB-220 (integration), HYB-199 (pool components) |
| PT-01 to 04, 06, 07 | `modules/receivables` (HB-218; `HB-218/verification.md:77`) | Issuance setup `record_term`, `approve_term`, `bind_term`, `approve_term_binding` (`financialissuancetermwrites.go:27`, `:141`, `:213-215`) | HYB-220 (PT-05 portal boundary, PT-08 projection) |
| ERPC-01 to 08 | `modules/recognition` (HB-224; `HB-224/verification.md:50-57`) | None | HYB-225 (integration layer, recognition batches from attributed charges) |

Every one of these takes the contract as an opaque identifier (`modules/components/types.go:81`, `modules/recognition/types.go:147`, `modules/receivables/types.go:109`).

# 3. Decisions made by root

**Delegation (F).** On 2026-12-03 the owner answered the pending build-out decisions with "진행해 결정이 필요한건 하면 되" ("go ahead; make the decisions that are needed"): root decides and reports. The decisions below answer the open items of `HB-178/verification.md:483` and of the ticket under that delegation. They are provisional (recorded for HYB-453), changeable without a data migration, and they do not close the owner decision packet D-03 (`planning-decisions.md:34`), which stays OPEN. "Conservative" follows the repository's own reading in HB-178: a rule that bills more than the evidence supports is "not conservative" (`HB-178/plan.md:74`, `:143`, `:163`).

| No. | Decision | Rationale | Evidence | How to change it |
| --- | --- | --- | --- | --- |
| R1 | **Proration basis `actual_days`**, the only value of the policy's `day_basis` | Implemented and tested; exact; a full period bills exactly the price; SP-08 lists actual calendar days first. The 30-day convention is ambiguous for 28- and 31-day periods. Neither basis bills less in every month, so neither is uniformly conservative | `HB-178/plan.md:143`; `source-pricing-and-cost-obligations.md:134` | Add an enum value with its own tests; existing policy versions keep their recorded value |
| R2 | **Suspended days are not billed by default** (`skip_suspended`); `bill_suspended` is a policy value per contract | Bills less without a declared basis. SP-08 makes "whether fixed and reserved fees continue" a contract policy, so the value is per contract, never global | `source-pricing-and-cost-obligations.md:130`; `HB-178/plan.md:120` | A two-person policy version from a future period start; installation default `contract_default_suspended` |
| R3 | **Continuation is declared at start.** `until_ended` or `fixed_term` with a term end; days on or after the term end that no later term covers are `lapsed`: never billed, also under `bill_suspended`, and the settlement state stays none. A lapsed contract shows the hint `end_or_extend_needed` | HB-178 labels "continues without an end" as not conservative because it bills more than a lapsed term. A declared choice removes the silent assumption; `lapsed` bills less and is visible | `HB-178/plan.md:74`; `HB-178/verification.md:483` | Extend the term through `contract.change_propose` (R19); shorten it through `contract.renew` |
| R4 | **No automatic refund of an advance-billed remainder.** The policy records `remainder` = `credit_on_approval` (default) or `no_refund`; this ticket computes no money. A credit for a remainder exists only as an approved adjustment drafted by the rating and adjustment work | `Correction` already gives the arithmetic; issuing a credit is money out and needs an approved adjustment (AR-07, HB-222). `credit_on_approval` keeps the customer-protective path open without issuing anything | `HB-178/plan.md:147-155`; `docs/features/HB-222/plan.md` | Policy version; installation default `contract_default_remainder` |
| R5 | **Final grace period of 60 days** after the end's `From` before `Settle` is accepted (policy `grace_days`, 0 to 366) | SP-08 requires a late-source grace for termination; QA-02 keeps the correction path open after the end. A longer grace settles later, which keeps corrections possible; 60 days covers two monthly provider invoice cycles (A, not verified against a provider). Reopening still exists after it | `source-pricing-and-cost-obligations.md:131`; `HB-178/plan.md:19` | Policy version; installation default `contract_default_grace_days` (0 means the default 60) |
| R6 | **No settlement with an accepted evidence gap.** `Settle` stays refused while any gap is unresolved; a two-person gap-acceptance flow is designed only on a later owner request | AUD-QA-02 requires a gap to keep its reason, owner and follow-up; accepting it is a financial approval the planning does not define. An unsettled contract does not bill: the end already stopped billing | `HB-178/plan.md:104`; `HB-178/verification.md:483` | A later two-person `gap_accept` flow |
| R7 | **Formal identifiers.** Keep the eight public `contract.*` IDs; add the IDs of 5.4 and `contract.void`; replace `administer_installation` with three installation actions `operate_contract_lifecycle`, `record_contract_evidence`, `approve_contract_changes` | The IDs are already public, pinned and used by O03; renaming breaks clients for no gain. Dedicated actions follow the HYB-189 and HYB-193 precedent (`HYB-193/design.md` 11.2) | `contracts.go:729-753`; `trusthold.go:231-238`; `modules/auth/types.go:108-167` | Rights are a closed map; adding or splitting an action is an additive public-contract change |
| R8 | **Two-person** for terms (contract revisions), start, change (including any extension or first setting of a term end, R19), policy and settlement; **single person with a reason** for suspend, resume, renew that keeps or shortens the term, end, withdraw of a future event (including a future end), void of a not-yet-effective contract, evidence and reopen | Terms, start, change and policy set what is billed and to whom (AR-01 approval); settlement closes the final basis. The single-person commands either stop billing, keep a gap visible, or move only future days; resume and withdrawing a future end stay single-person as in HB-280. ADM06 separates operator and reviewer | `HB-280/verification.md:55`; `HB-280/plan.md` "Rules"; `contracts.go:580` | Moving a command between the two sets is a public-contract change |
| R9 | **Workspace bound.** Contract rights are installation actions, so contract commands run only in the boot workspace; the module gains `Limits.Workspaces`, default 1 | Same confinement as intake, normalize and reconcile (`HYB-193/design.md` 11.2 Q2); closes the HB-178 limit | `HB-178/plan.md:250`; `contracts.go:517` | Setting `contract_workspaces` (1 to 4,096); per-workspace rights stay a residual with HYB-193 Q2 |
| R10 | **Evidence references must resolve in the session workspace.** A secured `reference` is `bundle:<id>` or `artifact:<id>` of `modules/evidence` in that workspace and currently held, checked when recorded and again at settlement proposal and approval | The only evidence store with a workspace boundary; checks existence and ownership without claiming coverage, which HYB-191 step 8 leaves blocked. Interim: `coverage: not_checked` until HYB-459 | `modules/evidence/read.go:144`; `modules/evidence/artifact.go:537`; `HYB-191/design.md:107-116` | Add another prefix with its own port; coverage checking waits for HYB-459 |
| R11 | **The gap owner is always the acting member**; reads recheck that the owner is still an effective member of the workspace | Already the server's rule; no assignment field means no unchecked person reference | `contracts.go:642`; `integrationrights.go:101` | An `owner` field checked against membership, if the owner asks for assignment |
| R12 | **Binding rule to `modules/organizations`** (section 6.1), checked at proposal, at approval, before every lifecycle write except an end, and at settlement | The ticket asks for it; the issuance path already compares contract and profile parties | `financialissuanceconfigurationhistory.go:14` | A rule change is a server change with its tests; recorded rules are rechecked live |
| R13 | **Proration rounding comes from the charge's pricing policy**, not from the contract. `ProrateAt` takes a scale and a mode only; the caller (HYB-205) passes the scale that `modules/rating` derives from `Policy.Quantum` (`compile.go:200-204`). A quantum that is not a power of ten is refused today by `rating.validQuantum` (`types.go:33-35`), before any contract code runs | One rounding rule per charge; the contract module never parses a quantum, so it never assumes a power-of-ten currency itself | `claim-and-numeric.md:49`; `modules/rating/types.go:125` | When rating admits other quanta, `Prorate` needs an exact-quantum variant (HYB-205) |
| R14 | **No backdating, interim.** Start, change and every lifecycle event take a day from today (UTC) to 3,660 days ahead, as HB-280 does. Labelled **not conservative for missed stops**: an end or suspension that happened in the past can only be recorded from today, so the days between bill; HB-178 designed backdating as the QA-02 correction path. A start that has not yet taken effect can be voided (`contract.void`) | A backdated event moves periods already billed, which nothing yet checks against issued documents | `contracts.go:580`; `HB-178/plan.md:77` | Waits for the owner with W-37 migration (question Q1); a backdating command needs the issued-document check of HYB-205 |
| R15 | **Persistence by one contracts journal**, one record per command carrying effect, metadata and decision; replay re-appends command-made revisions into `modules/organizations` and fails start if a named party or profile is missing | Billing facts must survive restart; organizations are seed-only, so the journal carries what commands add and refuses to replay against parties that do not exist | `HB-280/verification.md:58`; `reconcilejournal.go` pattern | Organizations persistence, when built, takes over the revision records; the record kind stays readable |
| R16 | **Contract days stay UTC**; payment-term due dates use the zone of the term binding (HB-218) | Changing the contract zone changes every segment; the contract zone is an O03 decision not made (`HB-178/plan.md:32`) | `contracts.go:37-40`; `financialissuancetermbinding.go:120` | A per-contract zone in the policy, with a migration of days; residual |
| R17 | **Billing cycle in the policy** (`monthly` default, `quarterly`); billing periods start on the first day of a month, or of January, April, July and October; recognition cadence is not a contract field here | The cadence is a contract term (`payment-and-recognition.md:44`); the recognition profile belongs to `modules/recognition` (HYB-225). Calendar anchors are the simplest declared anchor; billing anchors per customer are undecided (`planning-decisions.md:47`) | `contractseed.go:149`; `modules/recognition/types.go:142-153` | Policy version; an `anchor` field when the owner decides billing anchors |
| R18 | **Reads keep their admission** (`administer_installation`); the detail read reports the reader's own contract rights and, per proposal, whether the reader may approve it | Widening who reads contract data is a tenant decision with no request behind it. An approver therefore needs `administer_installation` and `approve_contract_changes`; the seed grants both | `users.go:112` | Add the three contract rights to the read admission |
| R19 | **A renewal that sets or extends a term end is two-person**, made through `contract.change_propose` (with or without a new revision). `contract.renew` alone may only keep or shorten the term in force. Every term end is at most 3,660 days after today | Extending a term extends billing, like a new revision; shortening bills less | `contracts.go:22`, `:580` | Moving term extension back to a single-person command is a public-contract change |

Every **R** is also **P** for HYB-453.

# 4. Scope and non-goals

**In scope.** Dedicated rights and the move of the eight commands onto them; the workspace bound and limits as settings; the effective-dated contract policy (R1 to R5, R17) and fixed terms (R3, R19) in the module; the grace rule in `Settle`; `ProrateAt`; the contracts journal; binding to organizations and the evidence and owner checks; two-person terms, start, change, policy and settlement; voiding a not-yet-effective contract; the contract reference port and its first consumer (payment-term binding); the O03 update; QA of AUD-QA-02 and of the lifecycle parts of REV01 through the commands.

**Non-goals.**
- Money: no amount is computed, shown or passed to billing. `impact` stays `not_computed` (`contracts.go:25-26`). Prorated fixed fees, the remainder credit and partial periods in charge candidates belong to HYB-205.
- AR-10, PT-05, PT-08 and ERPC integration (section 8).
- Accepting an evidence gap (R6), backdating (R14), per-workspace rights (R9), contract time zones (R16), evidence coverage (HYB-459).
- Creating parties, billing profiles or workspaces (W-01, W-02 follow-ups).
- Re-subscription under the same contract identifier (`HB-178/plan.md:75`), several events on one day (`:73`).

# 5. Commands

## 5.1 Rights (D)

| Action (installation kind) | Commands |
| --- | --- |
| `operate_contract_lifecycle` | `contract.suspend`, `contract.resume`, `contract.renew`, `contract.end`, `contract.withdraw`, `contract.void`, `contract.reopen`, `contract.settle` (now a proposal), every `*_propose` and `*_withdraw` of 5.4 |
| `record_contract_evidence` | `contract.evidence` |
| `approve_contract_changes` | every `*_approve` of 5.4 |

- Appended to the closed action map and to `InstallationAction`, exported as `ContractRights()` and re-exported in `modules/gate`, as `ReconcileRights()` is (`modules/auth/types.go:108-110`). The installation action count becomes 34.
- No built-in role holds them. The sample seed grants all three to `sample-admin` and `sample-admin-2` as a person grant and a console-client grant through a new `grantContracts` in `contractcmds.go`, following `grantReconcile`; `sample-admin-3` holds none. Grants are re-seeded at every boot of a sample installation (`seed.go:116-122`), so no stored grant needs conversion.
- **Residual (N7).** Outside the sample seed nobody can be granted installation actions through a command, and organizations are seed-only; contracts are therefore operable only in sample installations until W-01, W-02 and W-03 follow-ups exist.
- `entitled(actor, right)` = `holdsRight(actor, right)` in the boot workspace (`trustevidence.go:234`).

## 5.2 Common rules (D)

- The workspace is `ctx.Workspace` and the actor `ctx.User`; no command has a workspace, actor or owner field. `Mutating`, `Rationale` (at most `maxRationale`, 256 bytes), step-up for the `contract` family, and `holdRefuse` with `reasonChange` in the trust-hold table, except `*_withdraw` of a proposal, which is `holdAllow` with `reasonPending` (`trusthold.go:320` precedent).
- **Targets.** `contracts` (the collection) for `contract.terms_*` of a contract that has no lifecycle yet and for `contract.start_*`; otherwise the contract ID. The contract ID `contracts` is reserved: refused with `invalid_request` (`contract`) at terms and start proposals. `Resolve`: a session outside the boot workspace or an unknown contract answers `NotFound` (403, identical for another workspace's ID and a missing one); a stopped journal answers `Unavailable` (503, before the right check); `Target.Revision` stays the server revision (`contracts.go:520`).
- **Refusal order** is the executor's, as written in `HYB-193/design.md` 11.3 (session, trust hold, step-up, gate, unsupported, shape, `Resolve`, right, command store, `revision_conflict`, right recheck, handler). Refusals carry only the bare `commands.Code`; `invalid_request` names a declared field (`modules/commands/execute.go:405-424`).
- An API client or a non-human answer is refused with `permission_denied` in the handler, for every mutating contract command (HYB-189 precedent).
- **Two-person rules** (`HYB-193/design.md` 11.4): one pending proposal per contract and kind; the approver is not the proposer (`self_approval_denied`); a proposer who lost the right makes the approval succeed and close the proposal with `business_state` `closed` and field `reason: requester_lost_right`; an approval states the proposal's `digest` (SHA-256 of its canonical resolved content) and a different digest answers `approval_stale`; a proposal records the contract sequence it saw and the approval passes it as the module's expected sequence, so a contract that moved answers `approval_stale` (module `ErrConflict`); `approval_stale` closes nothing; only the proposer withdraws; there is no expiry.
- **Proposal store.** Server-side, journaled, at most `contract_proposals` records per contract (pending, approved, withdrawn and closed together); at the cap `prerequisite_failed`. Pending proposals are listed in the bulk-impact store like `reconciliation_proposals` (`bulkimpact.go:36`).
- **Write identifiers.** Generated server-side (`cw-`, `ev-`), as now (`contracts.go:523-525`). The actor, reason, effect and proposal decision are journaled in one record (section 9).

## 5.3 Single-person commands (D)

| Command | Right | Fields | Change from HB-280 | Refusals (bare codes) | Outcome |
| --- | --- | --- | --- | --- | --- |
| `contract.suspend` | operate | `from` | Right; binding recheck (6.1); refused while `lapsed` | `invalid_request` (`from`); `invalid_stage` (lifecycle order, settled, lapsed); `prerequisite_failed` (write or journal limit, binding broken); `dependency_unavailable` | `business_state` = settlement state; `write`, `sequence`, `event` |
| `contract.resume` | operate | `from` | Right; binding recheck; refused while `lapsed` | as suspend | as suspend |
| `contract.renew` | operate | `from`, `term_end` (optional) | `term_end` added (R19): on a fixed term, absent keeps the term end in force, present must be after `from` and not after the term end in force; on `until_ended`, present is refused (setting a term is two-person) | as suspend; `invalid_request` (`term_end`) | as suspend, plus `term_end` |
| `contract.end` | operate | `from` | Right; allowed while `lapsed`; never refused for a broken binding (6.1); admitted to the write and journal reserves | as suspend, without the binding refusal | as suspend; `pending_final` in the same write |
| `contract.withdraw` | operate | `event`, `cancel` | Right; unchanged rules (future events only, so a future end stays withdrawable by one person) | `invalid_request` (`event`, `cancel`); `invalid_stage`; `prerequisite_failed` | as suspend |
| `contract.void` (new) | operate | none | Module `Void(workspace, contract, expected, write, today)`, its own write kind `void`: a constant-size record that withdraws every event held at that point by definition and lists no event IDs, so it is independent of `contract_batch`; the lifecycle becomes voided and the settlement `pending_final` in the same write, as after a batch that empties it (`HB-178/plan.md:69`, `:87`). Preconditions: the start's `From` is after `today`, the contract is not settled, and the write limit plus reserve has room (the reserve admits it) | `invalid_stage` (start today or earlier, settled); `prerequisite_failed` (write limit and reserve used up) | `pending_final` |
| `contract.evidence` | evidence | `kind`, `reference`, `covered_until`, `resolves`, `reason`, `follow_up` | `reference` must resolve (6.2) | `invalid_request` (`reference` shape, `covered_until`, `resolves`, fields of the other kind); `prerequisite_failed` (reference not found or not held in this workspace); `invalid_stage`; `dependency_unavailable` (no evidence registry) | as suspend |
| `contract.reopen` | operate | `reason` | Right | `invalid_stage`; `prerequisite_failed` | `pending_final` |

Action hints (`actionsFor`) gain `lapsed` as a blocker of suspend and resume, `end_or_extend_needed` on a lapsed contract, the grace day for settle (`grace_until`), `reference_not_held` and `binding_broken` for settle, and `not_voidable` for void. The HB-280 property "allowed implies not refused with `invalid_stage` or `prerequisite_failed`" stays and covers the new rules.

## 5.4 Two-person commands (D)

| Kinds | Target | Fields of the proposal | Call at approval | Command refusals |
| --- | --- | --- | --- | --- |
| `contract.terms_propose\|approve\|withdraw` | collection (`contract` field) for revision 1, else the contract | `contract`, `provider_ref`, `customer`, `seller` (optional), `path` (`direct`, `resale`), `components` (at most 32 tuples `id,kind,responsible,billable` separated by `;`, IDs at most 128 bytes) | `organizations.AppendContractRevision` with the next number | `invalid_request` (shape, a tuple, more than 32, reserved ID); `invalid_stage` (organizations refuses the content: path, responsibility, seller-billable, customer change, `ErrSuspended`); `approval_stale` (revision number moved, digest differs); `self_approval_denied`; `prerequisite_failed` (`contract_revisions` reached) |
| `contract.start_propose\|approve\|withdraw` | collection | `contract`, `name` (at most 120 bytes), `profile`, `from`, `continuation` (`until_ended`, `fixed_term`), `term_end` (exactly when `fixed_term`, at most 3,660 days ahead), policy fields (5.5, each optional; an absent field takes the installation default and the resolved value is stored in the proposal and covered by its digest) | `Amend` of the first batch with the `start` event and the first policy (step 2); contract metadata | `invalid_request` (shape, reserved ID); `revision_conflict` (contract ID already held or proposed); `prerequisite_failed` (revision 1 missing, binding rule 6.1, contracts or workspaces at their limit); `invalid_stage`; `approval_stale`; `self_approval_denied` |
| `contract.change_propose\|approve\|withdraw` | contract | `from`, `revision` (optional), `term_end` (optional, at most 3,660 days ahead); at least one of the two | With `revision`: `Amend` with a `change` event carrying `term_end` (or the term end in force when absent). Without: a `renew` event carrying the new `term_end` (R19) | `invalid_request`; `invalid_stage` (same revision, ended, settled, a `term_end` not after `from`); `prerequisite_failed` (revision missing, binding rule, write limit); `approval_stale`; `self_approval_denied` |
| `contract.policy_propose\|approve\|withdraw` | contract | `from` and the policy fields (5.5), all stated | `Amend` writing a policy version (step 2) | `invalid_request` (`from` not a period start, before today, after the horizon); `invalid_stage` (settled, ended before `from`); `prerequisite_failed` (write limit); `approval_stale`; `self_approval_denied` |
| `contract.settle` (now the proposal), `contract.settle_approve`, `contract.settle_withdraw` | contract | `as_of` | `Settle(expected = proposal sequence, asOf)` | At proposal and again at approval, before the module call: `prerequisite_failed` unless the dry-run settle rule holds (grace included), the latest secured record's reference is held in the session workspace at that moment (6.2) and the binding is bound (6.1). At approval also `approval_stale` (contract moved), `self_approval_denied`; a module refusal at that moment is `prerequisite_failed` |

- `contract.settle` keeps its ID but records a proposal: `business_state` stays `pending_final` with field `proposal`. This is a behaviour change of a public command (5.6); O03's minimal handling ships with it in step 7.
- A voided contract (empty lifecycle) settles through the same two-person flow without evidence and without grace (`HB-178/plan.md:100`); the reference and binding rechecks do not apply to it, because it has no secured record and never started.
- **AR-01 at approval.** The terms read shows the proposed revision against the one in force: path, seller, and per component the kind, the responsible party, `seller_billable` and the `SellingEligibility` decision for the seller, with the components whose eligibility changes marked.
- **Lost-right closing.** Journal kinds `terms_close`, `start_close`, `change_close`, `policy_close`, `settle_close`, with `reason` `requester_lost_right` only; replay refuses another reason or a close without a pending proposal (`HYB-193/design.md` 11.11 C2).

- **Step 5 terms (D).** `contract.terms_propose` takes `contract`, `provider_ref`, `customer`, `seller` (optional), `path`, `components`; `terms_approve` and `terms_withdraw` take `contract` and `digest`. The target is `contracts` exactly when the contract has no lifecycle, otherwise the contract ID, and `contract` must name it (`invalid_request` `contract`). Proposal checks in order: shape (`invalid_request`), a pending terms proposal (`invalid_stage`), room for the proposal and its decision or a new contract over `contract_contracts` (`prerequisite_failed`), organizations refusing the content (`invalid_stage`), `contract_revisions` (`prerequisite_failed`), binding rules 3 and 4 against the contract's profile when it has a lifecycle (`prerequisite_failed`). Approval: no pending proposal (`invalid_stage`), the proposer (`self_approval_denied`), another digest (`approval_stale`), a proposer without `operate_contract_lifecycle` (closes, `requester_lost_right`), a revision number that moved (`approval_stale`), then the proposal checks again live. Withdrawal: only the proposer (`invalid_stage` otherwise), another digest `revision_conflict`. The detail read gains `proposals`: the pending proposals with `digest`, `proposer`, `viewer_may_approve` and the eligibility view against the previous revision (each component's `SellingEligibility` for the seller, marked `gained` or `lost`); the full proposal history read stays in step 8. Pending proposals are counted in the bulk-impact store `contract_proposals`.
- **Step 5 binding exemption (R, root decision of 2026-12-03).** A suspend and the withdrawal of a future resume are not refused for a broken binding, like an end; resume, renew, and the withdrawal of a future end, suspend or renew stay refused. The lifecycle stage is checked before the binding, so refusal codes follow the hint order. The shortening renew is exempt once `contract.renew` gains `term_end` (step 6); the withdrawal of a future start is `contract.void` (step 6).

## 5.5 Policy and fixed terms (D)

**Policy versions.** Each contract holds a list of policy versions in its own log, each with an effective day `from`:

| Field | Values | Default (installation setting) | Decision |
| --- | --- | --- | --- |
| `from` | the first version: stored with an empty `from` and in force from the beginning, which for billing is the same as the first day of the billing period that contains the start's `From` because earlier days are `not_started`, so a period in which the contract starts mid-period prorates under it; later versions: today or later, at most 3,660 days ahead, and the first day of a billing period under both the policy in force on that day and the new one | none | B1 |
| `day_basis` | `actual_days` | `actual_days` | R1 |
| `suspended` | `skip_suspended`, `bill_suspended` | `skip_suspended` (`contract_default_suspended`) | R2 |
| `remainder` | `credit_on_approval`, `no_refund` | `credit_on_approval` (`contract_default_remainder`) | R4 |
| `grace_days` | 0 to 366 | 60 (`contract_default_grace_days`) | R5 |
| `billing_cycle` | `monthly`, `quarterly` | `monthly` (`contract_default_cycle`) | R17 |

- The policy in force on a day is the version with the latest `from` on or before that day, among versions held at the knowledge point read. A new version supersedes every held version whose `from` is on or after its own (none of them has taken effect, because `from` is never before today).
- **First policy.** `Amend` takes an optional `*Policy`; it is required exactly when the batch is the contract's first write and contains its `start`, and refused otherwise (a later policy is its own write kind, `policy`). A contract therefore never exists without a policy.
- **Seed.** Each seeded contract's first batch carries the installation defaults. Sample-contract-04 settles `as_of` 2026-10-01 instead of the end day 2026-08-01, so that the 60-day grace (to 2026-09-30) is met.
- **Fixed terms.** `Event.TermEnd` (start, change, renew only) is the first day the term no longer covers. The term in force on a day is the `TermEnd` of the latest held `start`, or of a later held `change` or `renew` on or before that day that states one; a `change` or `renew` without a `TermEnd` keeps the term in force, and a `start` without one means `until_ended`. A day on or after the term end in force is `lapsed`, whatever the underlying state is: `lapsed` outranks `suspended`, and `bill_suspended` never bills a lapsed day. `ended` outranks `lapsed`.
- **Transitions while lapsed.** `end`: allowed. `suspend`, `resume`: refused. `change` with a new revision: allowed only through `change_propose` with a `term_end` after its `from`; the days from its `from` are covered again, with the underlying state (active or suspended) unchanged. `renew`: as a single-person command it cannot extend, so it is refused while lapsed (`invalid_stage`); the extension is a `change_propose` without `revision`.

# 6. Workspace and reference checks

## 6.1 Binding a contract to `modules/organizations` (D, R12)

A contract is bound when all hold, read live:
1. its billing profile exists in the contract's workspace and is `active`;
2. every revision referenced by a held `start` or `change` event exists for (workspace, contract);
3. for a profile with path `external_invoice`: the profile's buyer is the revision's customer, and, when the revision has a seller, the profile's issuer is that seller;
4. for a profile with path `internal_chargeback`: the profile's issuer is the revision's customer, and the buyer is an internal unit whose legal entity is that customer (`organizations.LegalEntityOf`);
5. the workspace is not suspended.

Checked at terms, start and change proposals and approvals, before every lifecycle write except an end, and at settlement proposal and approval. A broken binding refuses with `prerequisite_failed` and appears in the reads as `binding: broken` with the first failing rule. An end is not refused, because refusing an end fails toward billing (`HB-178/plan.md:163`). **A** that the seeded contracts satisfy rules 3 and 4 (sample-contract-05 uses the chargeback profile with buyer `sample-unit-north-data`, which the relationship seed places under `sample-le-north`, `orgseed.go:54`, `:107`); verified in step 4.

## 6.2 Evidence references and owners (D, R10, R11)

- `reference` must be `bundle:<id>` or `artifact:<id>`; the server resolves it through a port over `modules/evidence` (`Bundle`, `Artifact`) in the session workspace. Not found and another workspace's ID give the same `prerequisite_failed`. A purged or deleted item is `not_held`. No preservation registry gives `dependency_unavailable`. Coverage of the contract's days up to `covered_until` is not checked (HYB-191 step 8, HYB-459); reads say `coverage: not_checked`.
- **At settlement (B2).** `contract.settle` and `contract.settle_approve` resolve the reference of the latest secured record again and refuse `prerequisite_failed` unless it is held in the session workspace at that moment. A reference that was valid when recorded and was purged since never settles.
- **Seed (N12).** The seed keeps `sample-final-04` for sample-contract-04, written directly through the module; the read shows `reference_standing: not_found`, which demonstrates the flag. That contract is already settled by the seed and the recheck applies only to later settlement commands; if it is reopened, it cannot settle again until a resolving reference is recorded.
- Gap owner: the acting member, as now. Reads recheck membership through `identity.Installation().Member` and show `owner_standing`; a lost owner does not resolve or hide the gap.
- `follow_up` stays an opaque identifier (`modules/cases` has no server caller) and is labelled `unverified`.

## 6.3 Workspace bound (D, R9)

- Module: `Limits.Workspaces`; the first write of a contract in a workspace beyond the bound is refused with `ErrLimit`, nothing created. Voided contracts count.
- Server: installation-kind rights confine commands to the boot workspace; `Resolve` keeps its boot-workspace test (`contracts.go:517`). Reads answer only the session workspace (`contracts.go:277`).
- Tests set `contract_workspaces` to 2 and write a second workspace through the registry and organizations directly: its IDs answer 403 on commands and 404 on reads, byte-identical to a missing ID; a session in it is refused by the gate.

# 7. Money, proration and exact-amount invariants

No amount is computed or shown by this ticket. The module work fixes the rules HYB-205 will consume.

- **`ProrateAt(profile, workspace, contract, at, charge, period, amounts, scale, mode)`** (D). Reads the events and the policy versions held at knowledge point `at`. It uses the policy in force on the period's first day, builds the `Basis` from it, and calls `Prorate`. It refuses `policy_missing` when no policy holds, `ErrNotPeriod` when the interval is not a billing period of the cycle in force on its first day (it starts on a period start of that cycle and ends on the next one; step 2b), and `policy_changes_within_period` when a later held version (not the first) has a `from` strictly inside the period (the H22-P19 blocking reason). The first version is in force from the start of the billing period containing the start, so the start's own period is never refused for it. Because every later `from` is a period start under the cycle in force on it, `policy_changes_within_period` cannot arise from the write rules once periods are aligned; it stays as a defensive refusal. The caller cannot choose the suspended rule or pair segments of one point with a policy of another. `scale` and `mode` come from the caller's pricing policy (R13).
- **Lapsed days** are never billable, like `not_started` and `ended`. `Segments` cuts at a term end strictly inside the period.
- **Invariants kept from HB-178** (`HB-178/plan.md:130-135`): lines sum exactly to the rounded exact total; a line differs from its exact share by at most one unit for amounts of one sign; refining segments never changes the total; a full billable period under one revision bills exactly the price; corrections across knowledge points add up to the correction across the span.
- **New invariants.**
  - For every knowledge point and period, `ProrateAt` equals `Prorate` with the basis built from the policy in force on the period's first day at that point, or refuses.
  - **A policy change never changes an earlier answer, in points and in days.** A version written at point `k` with effective day `d` never changes `ProrateAt` at any point before `k`, and never changes it at any point for a period whose first day is before `d`. Because `d` is today or later and a period start, no period that had begun when the version was written is affected, and two results for one period always share a suspended-day rule, so `Correction` between them is never refused for that reason.
  - A day on or after the term end in force is never billed, under either suspended rule.
  - Extending a term (a later `TermEnd` on a later event) never lowers the billable days of any period; shortening never raises them. A single-person `renew` can only shorten or keep.
  - `skip_suspended` never bills more than `bill_suspended` for the same lifecycle, amounts of one non-negative sign, and the same rounding.
  - `Settle` of an ended contract is refused while `asOf` is before `end.From + grace_days` of the policy in force on the end's `From`.
- **Charge candidates** keep their whole-period rule (`candidatelifecycle.go:67`); a `lapsed` day refuses the candidate as a `suspended` day does. `servicedeclaration.go:156` refuses a `lapsed` contract because it is not `active`.

## W-15 items, one by one

| Item | This ticket | Elsewhere, with reason |
| --- | --- | --- |
| HB-15 lifecycle distinctions, usage versus billing period | Start, change and void commands; fixed term and `lapsed`; policy versions | Billing period of a charge: HYB-205 |
| Proration basis, suspended days | Policy fields R1, R2; `ProrateAt` | Prorated fees in rating: HYB-205 |
| Termination remainder | Policy field R4; no money | Credit drafting: HYB-205 and HYB-207 (AR-07) |
| Final grace | R5 in `Settle` | none |
| QA-02 and AUD-QA-02 | Commands with checked references, two-person settlement with rechecks; the three situations run through the API in step 10 | Contract-to-evidence coverage: HYB-459 |
| REV01 | Lifecycle side only: no day is both billed and not billed across mid-month change, end, suspension and lapse at the segment level (step 10) | Missed or doubled billing of money: HYB-205, HYB-215; NOT_RUN |
| GH05, GH06 | none beyond the lifecycle | Source cases not available here; NOT_RUN |
| AR-01 | Terms commands with two-person approval and the eligibility view (5.4); binding (6.1) | Rebilling block and payment responsibility per item: HYB-215; direct fee on a basis: HYB-205; AUD-AR-01 at system level NOT_RUN |
| AR-10, AUD-AR-10 | The contract reference port answers for components | Component registry integration: HYB-220, HYB-199 |
| PT-01, 02, 03, 04, 06, 07 | `bind_term` and `approve_term_binding` refuse a contract the lifecycle registry does not hold in the workspace or that is voided (step 8) | Package level in HB-218 and wired through issuance setup; system-level runs stay NOT_RUN |
| PT-05, PT-08 | none | HYB-220 |
| ERPC-01 to 08 | `billing_cycle` in the policy; the port returns it | Recognition integration: HYB-225; package level in HB-224 |

# 8. The contract reference port (D)

`contractRefs` on the server, one method under the domain read lock: `Ref(workspace, contract, day) (ContractRef, error)` with `ContractRef{Known, Voided, State, Revision, Bound, Policy, Sequence}` read at the current knowledge point. Another workspace's contract is `Known: false`, the same as a missing one. Consumers:
- step 8: the issuance `bind_term` write refuses `prerequisite_failed` when the contract is not known or is voided, and `approve_term_binding` rechecks the same before approving (`financialissuancetermwrites.go:141`, `:213-215`). This is a public behaviour change of issuance setup (5.6). **A** that the sample seed binds terms only to seeded contracts; verified in step 8;
- later: HYB-220 (components), HYB-225 (recognition profiles), HYB-205 (rating periods). They read; none writes through the port.

# 9. Data, journal and replay (D, R15)

- **First serialized format.** The module has none today (2.2), so nothing existing is pinned; this design defines the first format and pins it from step 2. `Day` gains `MarshalText` and `UnmarshalText` (`YYYY-MM-DD`; the zero day encodes as empty). `Event` gains `TermEnd Day`; `Record` gains `Policy *Policy` (first batch and `policy` writes). Optional members use `omitzero`. A module `Op` with `Restore(ops, recorder)` replays every record with its recorded time and sequence, as `modules/reconcile` does (`modules/reconcile/journal.go:77-89`).
- **Step 2b format (D).** `Op` is `{workspace, contract, record}` and the record is the stored `Record` with its sequence, time and settlement state. Tags: `Event` `id`, `kind`, `from`, `revision` and `term_end` (both `omitzero`); `Evidence` `kind` and the optional `reference`, `covered_until`, `resolves`, `reason`, `owner`, `follow_up`; `Policy` `from` (`omitzero`, empty for the first version), `day_basis`, `suspended`, `remainder`, `grace_days` (always written, so a stored 0 is explicit and decodes as 0; the 0-means-default rule is for settings only) and `billing_cycle`; `Record` `sequence`, `at`, `write`, `kind`, `state` and the optional `withdrawals`, `events`, `cancel`, `evidence`, `as_of`, `reopen`, `policy`, `today`. A nil policy is omitted and a zero policy is written, so the two stay distinct. Policy supersession, positions and lapsed points are derived on replay, never stored. The records are pinned literally in `modules/contracts/encoding_pin_test.go`.
- **Recorder and restore (D).** Each successful write hands its `Op` to the recorder after every check and before any change to memory; a recorder error marks the registry failed, the write answers `ErrJournal` and changes nothing, and every later write answers `ErrJournal` while reads stay available. Refusals and idempotent repeats are not recorded. `Restore` takes a fresh registry, calls the write for each record with `expected` = sequence - 1, the recorded `Today`, `AsOf` and policy, and the recorded time as the clock, and requires the write to be new, to land on the recorded sequence and to store a record equal to the recorded one (state included). Limits are not checked record by record during replay, because each record was admitted under the limits of its time; after the last record the registry's limits must hold what is stored (workspaces, contracts per workspace, writes per contract within writes plus reserve, and batch size), or `Restore` fails. Any failure wraps `ErrJournal` and leaves the registry failed. The size maxima below are enforced before append in step 3.
- **One record per command (B3).** Under `<data>/contracts/`, one `appendjournal` journal. A settings record comes first. After that, each successful command appends exactly one record: the module op (if any), the `revision_append` (the full `ContractRevision`, for a terms approval), the contract metadata (start approval), the write's actor and reason, and the proposal decision, together. Replay applies a record whole or stops start with `ErrConfig`; there is no partial command to recover. The command applies its effect to memory only after the append succeeds.
- **Maximum encoded size per record kind (B3)**, enforced before append; a larger record is refused with `invalid_request` and nothing is written:

| Record kind | Largest content | Maximum |
| --- | --- | --- |
| Lifecycle batch | `contract_batch` events × (event ID 128 B + kind + two days) + withdrawals × 128 B + write ID, actor 128 B, reason 256 B | 1 KiB + `contract_batch` × 512 B (5 KiB at 8) |
| Void | write ID, actor 128 B, reason 256 B; no event IDs | 1 KiB, constant |
| Evidence | reference 128 B, `resolves` 8 × 128 B, owner, follow-up, actor, reason | 4 KiB |
| Settle, reopen, policy version, proposal decision without content | a few fields, actor, reason | 2 KiB |
| Start proposal and approval | name 120 B, profile, policy, term, metadata, actor, reason | 4 KiB |
| Terms proposal and approval with `revision_append` | 32 tuples × (3 × 128 B + kind + flag), provider reference, customer, seller, actor, reason | 24 KiB |

- **Capacity formula.** Let `B` = 1 KiB + `contract_batch` × 512 B, the per-batch record maximum (5 KiB at the default 8, 33 KiB at 64); it bounds every module record kind at the defaults. Per contract at most `(contract_writes + contract_reserve)` module records of at most `B`, plus `contract_proposals` proposal records of at most 24 KiB (each proposal and each decision count against the cap), plus one metadata record within the start approval. Start-up check: `contract_workspaces × contract_contracts × ((writes + reserve) × B + proposals × 24 KiB) + contract_journal_reserve_mib ≤ contract_journal_mib`, else `ErrConfig`. Defaults (section 10): 1 × 200 × (220 × 5 + 20 × 24) KiB = 316,000 KiB ≈ 309 MiB, plus a 24 MiB reserve ≈ 333 MiB ≤ 512 MiB.
- **Byte reserve (B3).** Ordinary records are refused with `prerequisite_failed` when appending would leave less than `contract_journal_reserve_mib` before `contract_journal_mib`. Ends, suspensions, voids, missing-evidence records and reopenings may use the reserve, so a stopping write never reaches `appendjournal` `MaxBytes` and never answers 503 for lack of space. Start-up check: the reserve is at least `workspaces × contracts × contract_reserve × B` (1 × 200 × 20 × 5 KiB ≈ 19.5 MiB at defaults, within the 24 MiB default).
- **Failure.** A failed append marks the registry failed; writes answer 503 and `Resolve` answers `Unavailable`. Corrupt, truncated and settings-less journals give `ErrConfig`.
- **Step 3 envelope (D).** `<data>/contracts/journal.jsonl` holds two record kinds. `settings` (`workspaces`, `contracts`, `writes`, `reserve`, `batch`, `proposals`, `journal_mib`, `journal_reserve_mib`) is the first record and is appended again whenever the configured values differ from the last recorded ones. `command` is `{actor, reason, op, contract, revisions}`: `op` is the module `Op` (step 2b format), `contract` (`name`, `profile`) is allowed only with the contract's first write, and `revisions` holds full `ContractRevision` records (`contract`, `revision`, `workspace`, `provider_ref`, `customer`, `seller`, `path`, `components` of `id`, `kind`, `responsible`, `seller_billable`) of the op's contract. The proposal decision member is added with the proposals in step 5. Encodings are pinned in `contractsjournal_format_test.go`.
- **Step 3 enforcement (D).** The server recorder encodes the envelope inside the module write, after every module check and before any change to memory. A record over its maximum answers `invalid_request` and an ordinary record that would enter the byte reserve answers `prerequisite_failed`; both return `contracts.ErrNotRecorded`, which leaves the registry working and appends nothing. Any other recorder error, including a write without a server context (actor and reason), fails the registry; commands then answer 503. The maximum is measured on the encoded envelope as `appendjournal` writes it, so JSON escaping counts: a 256-byte reason of `<` or control characters encodes as 1,536 bytes and can refuse a void or a small `contract_batch` batch with `invalid_request`; the write succeeds with a plainer reason.
- **Measured sizes (step 3).** Largest content with 128-byte identifiers, a 128-byte actor and a 256-byte ASCII reason (`TestContractRecordMaximaHoldTheLargestContent`): batch of 8 events 2,840 B of 5,120; void 979 of 1,024; evidence with 8 resolves 2,507 of 4,096; settle 981 and reopen 983 of 2,048; policy version 1,145 of 2,048; start with metadata 1,647 of 4,096; a revision of 32 components 11,792 of 24,576. Each journal line adds at most 256 bytes of framing, which the reserve check counts. The sample seed's first record per contract carries its revisions and metadata and is held to the 24 KiB class.
- **Step 5 envelope (D).** `command` gains the additive member `proposal` (`omitzero`): `{kind, decision, workspace, contract, digest, reason, terms}`. `kind` is `terms`; `decision` is `proposed` (carries `terms`, the full proposed revision), `approved` (carries the `revision_append` in `revisions`, not `terms`), `withdrawn` or `closed` (`reason` `requester_lost_right` only). The proposer is the `actor` of the `proposed` record and the decider the `actor` of the decision. `digest` is the SHA-256 of `{"kind":"terms","terms":<revision>}`. A record with a proposal carries no `op` and no `contract`. Replay refuses with `ErrConfig`: a proposal outside the boot workspace, an unknown kind, a second pending proposal, a digest that does not match the terms, a decision without its pending proposal, an approval by the proposer or whose revision differs from the proposed terms, a withdrawal by another member, another closing reason, a reason on another decision, a revision without an `op` or an approval, and a command with neither an `op` nor a proposal. Encodings and the digest are pinned in `contractterms_journal_test.go`; entries without a proposal keep their bytes.
- **Step 5 prechecks (D).** Before any module write or append, the server checks the entry's revisions with `organizations.CheckContractRevisions` (the same rules as `AppendContractRevision`, chained in order, nothing stored) and the metadata's billing profile, so the apply after a successful append cannot fail under the domain lock. If it does fail, or an op-less append fails, the contracts journal is marked failed: every later contract write answers 503 and the appended record replays on restart. The sample seed checks each contract's binding against its own revisions before its first write.
- **Step 5 capacity (D), superseding the formula above.** Each module record counts as `max(B, 4 KiB) + 256 B` and each proposal or decision record as `24 KiB + 256 B`; settings and seed records have a fixed 1 MiB allowance: at most 1,024 settings records (start refuses another beyond that) of at most 512 B plus framing, and five seed first records of at most 24 KiB + 256 B. Start-up checks: `contract_journal_reserve_mib ≥ workspaces × contracts × contract_reserve × (max(B, 4 KiB) + 256)` and `workspaces × contracts × ((writes + reserve) × (max(B, 4 KiB) + 256) + proposals × (24 KiB + 256)) + 1 MiB + contract_journal_reserve_mib ≤ contract_journal_mib`. Defaults: reserve need 21,504,000 B ≈ 20.5 MiB within 24 MiB; total 335,872,000 B ≈ 320.3 MiB + 1 + 24 ≈ 345.3 MiB within 512 MiB. `contract_proposals` counts proposal and decision records per contract, and a proposal needs room for itself and its decision, so a decision is never refused for capacity. Contracts with terms but no lifecycle count against `contract_contracts` with those that have one. Lowering `contract_proposals` or `contract_contracts` below what is stored refuses start, naming the setting. Measured (128-byte identifiers, 32 components, 256-byte reason): proposal 12,197 B and approval 12,235 B of 24,576; closing 849 B and withdrawal 852 B of 2,048. The command value limit (4,096 bytes) bounds the `components` text well below 32 tuples of 128-byte identifiers.
- **Replay** applies revisions to organizations with `AppendContractRevision` in journal order. A revision naming a party or profile that does not exist, or a number that does not follow, stops start with `ErrConfig` naming the contract. Replay never rechecks the binding or evidence ports; reads and settlement recheck live.
- **Opening order.** The contracts journal opens in the seed step `contracts`, after `organizations` and before `charge-candidates` (`seed.go:107-109`), and in the same position on a non-seed start. With an empty journal the sample seed writes its contracts through journaled operations; with a non-empty journal the seed's contract writes are skipped and the journal is replayed (A: the seed is deterministic).

# 10. Capacity (D, P)

| Setting | Range | Default |
| --- | --- | --- |
| `contract_workspaces` | 1 to 4,096 | 1 |
| `contract_contracts` (per workspace) | 1 to 100,000 | 200 |
| `contract_writes`, `contract_reserve` (per contract) | 10 to 100,000; 1 to 1,000 | 200; 20 |
| `contract_batch` | 1 to 64 | 8 |
| `contract_revisions` (per contract) | 1 to 1,000 | 20 |
| `contract_proposals` (per contract) | 1 to 1,000 | 20 |
| `contract_journal_mib` | 1 to 4,096 | 512 |
| `contract_journal_reserve_mib` | 1 to 1,024 | 24 |

- The start-up checks of section 9 refuse a configuration whose maxima do not fit. Measured record sizes are recorded in step 3; the maxima stay the bound.
- Memory: the journal is read whole at start (`appendjournal` `load`), so memory is up to the journal size plus the registry.
- Settings use `AccessSetting`; 0 means the conservative default. Reads stay bounded: the list pages (HYB-439), the detail shows at most 100 records (`contracts.go:18`), proposals page at most 100.

# 11. Screens

- **Step 7 (minimal, with the behaviour change).** O03 labels `contract.settle` "propose settlement", shows a pending settlement proposal with its proposer, and offers approve or withdraw to the right person; logic tests only.
- **Step 9 (full).** With the `ui-designer` role under `.agents/rules/service-screen-style.md`: policy versions and the term end beside the terms; `lapsed` segments labelled as not billed and the `end_or_extend_needed` hint; proposals of every kind with digest and state; the terms proposal with its eligibility difference; `binding: broken`, `reference_standing`, `coverage: not_checked`, `owner_standing` and `follow_up: unverified`; void for a not-yet-started contract; the reader's own rights from the detail read; the shared `CommandPanel` refusal behaviour; English, Korean and Arabic through the terminology guide; full-width layout, no accent strips.
- The owner performs screen acceptance (HYB-451). No O03 spec exists under `docs/ui/screens/` (U; the screen was built from ADM06 per `HB-280/plan.md`).

# 12. Tests and properties

- **Module (step 2).** Literal tables: workspace bound at and over the limit with nothing created; first batch without a policy refused and a later batch with one refused; policy versions with `from` on and off period starts, before today, superseding an unstarted version, a cycle change aligned to both cycles; `ProrateAt` with the policy in force on the first day and refused across a version boundary and without a policy; `term_end` on the wrong kind, not after `From`, beyond the horizon; `lapsed` from the term end, outranking `suspended` under `bill_suspended`, cut strictly inside a period, ended from `lapsed`, suspend, resume and renew refused while lapsed, a change with a new term lifting it; void before start, refused on the start day and when settled, admitted from the reserve, and replayed to the same lifecycle; a future contract holding more than `contract_batch` events, including several `change` events, voided by one constant-size record; `Settle` before, on and after the grace day; voided contracts without grace; `Day` text round trip; replay equals live state; encoding pins.
- **Properties (fixed seeds, the HB-178 day-by-day reference model extended with terms and policy versions).** The new invariants of section 7; the HB-178 properties re-run with lapsed days; random histories with policy versions keep the settlement invariant and every earlier knowledge point's answers.
- **Server.** Refusal order and bare codes; every command against a second existing workspace (403, byte-identical); rights per seeded actor and `sample-admin-3` refused; API client and assistant refused; two-person: self-approval, lost right closing (live and after restart), stale digest, moved contract, withdraw by another person refused; the reserved ID `contracts`; binding rules 1 to 5 each broken alone; reference prefixes, another workspace's bundle, purged item, no registry; settlement refused at proposal and at approval after the reference is purged or the binding broken between them; owner standing after a membership loss; `bind_term` and `approve_term_binding` with an unknown, another workspace's and a voided contract; the extended hint property; journal: restart with every record kind, a record over its maximum refused before append, the byte reserve admitting an end and refusing an ordinary write, a crash simulated by truncating the last record and by stopping between two commands (start reproduces the state after the last whole record), a revision naming a missing party; settings at minimum, maximum, out of range and 0; `-race` on concurrent proposals and approvals.
- **Fixtures and tests that change (N2).** `contracts_test.go:258` and `:343` settle on the end day and need a policy with `grace_days` 0 or a later `as_of`; `contracts_test.go:267`, `:340` and `:344` use bare references (`final-02b`, `final-03c`, `r`) and need `bundle:` or `artifact:` references held in the fixture's preservation registry; tests that call `Amend` for a first batch without a policy gain one: in `modules/contracts` `registry_test.go`, `property_test.go` and `query_test.go`, and in the server `candidatelifecycle_test.go`, `candidatelifecycle_capture_test.go`, `candidatepricing_test.go`, `contractlist_test.go`, `contracts_edges_test.go`, `service_reference_contracts_test.go`, `servicedeclaration_eligibility_test.go` and `servicequery_choices_test.go`; the seed's settle date for sample-contract-04.
- **Pins (N6).** Installation actions 31 → 34 (`modules/auth/explain_test.go:38`); registered commands and trust-hold rows 290 → 306 (`trust_hold_test.go:129`); the grant call-site allowlist gains `contractcmds.go grantContracts AddGrant` (`revocations_test.go:140-157`); the result-authority golden snapshots change only through the seeded grants; the separation sweep and trust-hold tables gain the new rows; the step-up family list is unchanged.
- **Mutation runs** per step, as in HB-178 (`HB-178/verification.md:307-472`).
- **Not tested.** Real providers, real evidence coverage, operating systems other than macOS.

# 13. Public contract (D)

- **New commands (16).** `contract.terms_propose|approve|withdraw`, `contract.start_propose|approve|withdraw`, `contract.change_propose|approve|withdraw`, `contract.policy_propose|approve|withdraw`, `contract.settle_approve`, `contract.settle_withdraw`, `contract.void`. Registered commands 290 → 306 with matching trust-hold rows.
- **Changed contract commands.** The eight existing commands change their right; `contract.renew` gains `term_end` and cannot extend; `contract.suspend` and `contract.resume` refuse while lapsed; `contract.evidence` refuses unresolvable references; `contract.settle` becomes a proposal with rechecks; settlement needs the grace day.
- **Changed issuance commands (N9).** `issuance_setup.bind_term` and `issuance_setup.approve_term_binding` refuse `prerequisite_failed` for a contract unknown to the lifecycle registry in the workspace or voided.
- **Reads**, additive: `GET /api/v1/contracts/{id}/proposals`, `GET /api/v1/contracts/{id}/policy?at=` in `x-reads`; detail members `policy` (versions), `term_end`, `lapsed` segments, `binding`, per evidence row `reference_standing` and `coverage`, per gap `owner_standing`, `follow_up` label, `viewer_rights` (the reader's three contract rights) and per proposal `viewer_may_approve` (N8).
- **Auth.** Three actions; installation action count 34.
- **Unchanged.** Every read member HB-280 published keeps its name and meaning; the module's first serialized format is new (section 9) and pinned from step 2.

# 14. Risks

| Risk | Effect | Handling |
| --- | --- | --- |
| `contract.settle` changes meaning | An old O03 build shows the old flow | Minimal O03 handling ships in step 7; `business_state` stays `pending_final`, so no client reads it as settled |
| The right move removes access from administrators without the new grants | Existing operators lose the buttons | Seed grants at every boot; read admission unchanged (R18) |
| Organizations are seed-only | Journaled revisions replay only where the same parties exist | `ErrConfig` naming the contract (R15); residual N7 |
| No backdating | A past stop bills until it is recorded (R14, not conservative) | Labelled; owner question Q1; HYB-205 check needed first |
| Policy versions only at period starts | A mid-period policy change is impossible | Intended: it keeps one rule per billed period and keeps `Correction` usable |
| `lapsed` surprises a consumer that reads only `active` | Misread state | Consumers that require `active` already refuse it; the port returns the state |
| Grace delays settlement | Contracts stay `pending_final` 60 days | Intended (R5); settlement does not affect billing |
| Evidence references cannot resolve where preservation holds nothing | Secured evidence and settlement are impossible | Stated; the alternative accepts unverifiable references |
| Journal maxima are pessimistic | Larger journal setting than measured use | The maxima are the bound; step 3 records measured sizes |

# 15. Steps

Each step is one branch and one PR from `origin/main`, keeps `gofmt -l`, `go vet ./...` and `go test -race -count=1 ./...` green (the server suite alone with `-timeout 40m`), keeps files under 1,500 lines, and records its review in `docs/features/HYB-179/review.md`. A step is merged only after its review passes and blocking findings are re-reviewed.

## Step 1. Rights, settings and the workspace bound in the server (~600; tenant and public-contract review)

- Three actions, `ContractRights()`, `grantContracts` and seed grants; the eight commands on their new rights; `viewer_rights` in the detail read; settings of section 10 with `AccessSetting` (journal settings read in step 3); `ContractLimits()` from settings.
- Acceptance: `sample-admin-3` and an administrator without grants are refused every contract command with `permission_denied`; seeded admins pass; the pins of section 12 for actions and grant call sites; every setting at its bounds and 0.

## Step 2. Module: workspace bound, policy versions, fixed terms, grace, `ProrateAt`, first serialized format (~1,200, split 2a rules and 2b format and restore; financial and DBA review)

- `Limits.Workspaces`; `Policy` versions and the first-batch policy; the write kind `void` (`Void`), replayed as "withdraw every event held at this point", admitted to the write reserve because voiding never extends billing; `stopping()` (`registry.go:128-138`) is unchanged, so batches with a withdrawal stay outside the reserve; `Event.TermEnd`, `lapsed`; grace in `Settle`; `ProrateAt`; `Day` text encoding; `Op`, `Restore`, pins; fixtures of section 12.
- Acceptance: every rule of 5.5, 6.3 and 7 in literal tables; the new properties; HB-178 tests changed only where a rule changes, each listed in the PR.

## Step 3. Contracts journal and replay (~850; DBA and financial review)

- `apps/api/server/contractsjournal.go`; one record per command; a terms approval record carries the `revision_append` and references its proposal by digest without repeating the proposal's content, so it stays within the 24 KiB cap; maxima before append; capacity and reserve checks; opening order; seed through the journal; measured sizes recorded.
- Acceptance: restart reproduces every read byte for byte; the crash, reserve and maximum tests of section 12; corrupt, truncated and settings-less journals give `ErrConfig`.

## Step 4. Binding and reference checks (~700; tenant and financial review)

- `contractBinding` (6.1), the evidence port (6.2), owner standing; checks in the existing commands; read members; fixture references; seed check of rules 3 and 4.
- Acceptance: each binding rule broken alone refuses as stated; an end is still written with a broken binding; another workspace's bundle refused like a missing one.

## Step 5. Terms proposals with AR-01 approval (~800; financial, tenant and public-contract review)

- `contract.terms_*`, the eligibility view, journal records, lost-right closing, the reserved ID.
- Acceptance: a direct revision with a seller-billable provider charge refused; a resale revision that adds a seller-billable component shows it as gained; self-approval and stale digests refused; restart keeps pending and decided proposals.

## Step 6. Start, change, policy proposals, renew limits and void (~1,000, split 6a start and void, 6b change and policy if review asks; financial, tenant and public-contract review)

- `contract.start_*`, `contract.change_*` (with term extension), `contract.policy_*`, `contract.renew` keep-or-shorten, `contract.void`, defaults resolved into proposals.
- Acceptance: a contract created, changed, extended and voided through the API alone; a future contract holding more than `contract_batch` events, including several changes, voided through `contract.void`; `fixed_term` without an extension shows `lapsed`; a policy version off a period start refused; refusals of 5.3 and 5.4.

### Step 6a implementation (start and void)

Step 6 is split: 6a lands start proposals, `contract.void`, the renew limits of R19 and the step 3 C2 encoding fix; 6b lands change and policy proposals.

- **Start (D).** `contract.start_propose`, `start_approve` and `start_withdraw` target `contracts` only (another target answers `NotFound`, 403, as a missing contract). Proposal fields: `contract`, `name` (1 to 120 bytes, no control characters), `profile`, `from`, `continuation` (`until_ended`, `fixed_term`), `term_end` (exactly with `fixed_term`), and the optional policy fields `day_basis`, `suspended`, `remainder`, `grace_days` (0 to 366) and `billing_cycle`; absent fields take the defaults of 5.5 and the resolved policy is stored in the proposal and covered by its digest. The start binds the latest terms revision held at proposal (revision 1 for a contract with one revision). Proposal checks in order: shape (`invalid_request` naming `contract`, `name`, `from` before today or after today + 3,660 days, `term_end` not after `from` or after the horizon or given with `until_ended`, `grace_days`); a held contract ID (metadata or lifecycle, including a voided one) or a pending start (`revision_conflict`); room for the proposal and its decision and, for a contract unknown to the store, `contract_contracts` (`prerequisite_failed`); no terms revision or a binding rule broken for the start against the stated profile (`prerequisite_failed`). Approval: no pending start (`invalid_stage`), the proposer (`self_approval_denied`), another digest (`approval_stale`), a proposer without `operate_contract_lifecycle` (closes, `requester_lost_right`), a contract held since or a terms revision approved since (`approval_stale`), a start day now in the past (`invalid_stage`), the binding (`prerequisite_failed`), then the module write `Amend` of the first batch with the start event and the resolved policy; module limits answer `prerequisite_failed`. Withdrawal: only the proposer (`invalid_stage`), another digest `revision_conflict`. The approval record is one journal `command` carrying the module op, the contract metadata and the proposal decision `{kind: start, decision: approved}`; replay accepts an op with a proposal only for that decision and refuses an approval by the proposer, metadata, start day, revision, term end or policy other than proposed, a start proposal of a held contract or of a revision that is not the latest, and a second pending start. `startDigest` is the SHA-256 of `{"kind":"start","start":<start record>}`; pinned in `contractvoid_test.go`.
- **Approver view (step 5 condition).** Each pending start row shows the start content and, under `terms`, the eligibility of the bound revision against no revision in force: every eligible component is `gained`. `GET /api/v1/contracts/{id}/proposals` (admission `administer_installation`, R18) answers the pending proposals of any contract the store knows in the session workspace, with or without a lifecycle, with `lifecycle`, `viewer_rights` and `viewer_may_approve`; another workspace's ID and an unknown one answer the same as the detail read. The OpenAPI `x-reads` entry stays with step 8.
- **Contract limit (step 5 condition).** A contract with only terms already counts against `contract_contracts`, so its start needs no new slot; a contract whose terms proposal was withdrawn or closed keeps its slot (setting note).
- **Void (D).** `contract.void` (operate right, no fields, trust hold refused) calls `Void(today)`; no binding check (root decision of 2026-12-03). Refusals: settled, already voided, or a start today or earlier `invalid_stage`; the write limit plus reserve used up `prerequisite_failed`. Hint `contract.void` with `settled`, `not_voidable` or `write_limit`. A voided contract stays readable: list and detail rows gain `voided` (true with an empty lifecycle), `start` and `end` are empty, every lifecycle and evidence hint is `voided`, settlement is allowed without evidence or grace, evidence is refused `invalid_stage`, and a start proposal for the ID is `revision_conflict`. Before 6a a contract with an empty lifecycle failed the whole list read with 503; it now reads as voided.
- **Renew (R19, D).** `contract.renew` gains optional `term_end`: refused `invalid_request` (`term_end`) when the term in force on `from` is `until_ended`, when it is not after `from`, after the term in force or after the horizon. A renew whose `from` is lapsed is `invalid_stage` with or without `term_end`. A renew with `term_end` keeps or shortens and is exempt from the binding check; a renew without it and the withdrawal of a shortening renew stay refused under a broken binding. Hints for suspend, resume and renew report `lapsed` when the earliest day is lapsed. The module exports `TermOn(events, day)`.
- **Journal encoding (step 3 C2, D).** Command records are encoded with HTML escaping off and appended through the new `appendjournal.AppendPlain`, which compacts the body and writes the line without HTML escaping; existing escaped lines still load. Every contract rationale (and the start `name`) must be valid UTF-8 without control characters, U+2028 or U+2029 (`invalid_request`, bare), so the only expansion left is `"` and `\` at two bytes. The void maximum rises from 1 KiB to 2 KiB because a 256-byte reason of `"` makes a void record 1,235 bytes; the capacity formula already counts module records as `max(B, 4 KiB) + 256`, so capacity is unchanged. Measured with 128-byte identifiers and a 256-byte reason of `"`: void 1,235 of 2,048; start approval with metadata, its decision and a 120-byte name of `"` 2,434 of 4,096; start proposal 2,030 of 4,096; closing 1,105 of 2,048; batch of 8 3,096 of 5,120; terms of 32 components 12,048 of 24,576. A reason of `<` now encodes at its own size (void 979 bytes).
- **Byte reserve and decisions (step 5 C2, decided).** Proposal decisions stay outside the byte reserve. Near the reserve an approval is refused as well, so a pending proposal never raises billing; admitting withdrawals would need `contract_proposals` decision records per contract in the reserve check and would make the 24 MiB default fail its own start-up check.
- **Capacity.** The start proposal (at most 4 KiB) is counted as a proposal record (24 KiB + 256) and the start approval both as a module record and as a decision, so the step 5 formula and its defaults (≈345.3 MiB of 512) are unchanged.
- **Deviations.** (1) The installation default settings `contract_default_*` are not added; defaults are the fixed values of 5.5 (R2, R4, R5, R17), resolved into each proposal. (2) The start binds the latest revision rather than always revision 1. (3) The void record maximum is 2 KiB. (4) A start day that passed before approval is `invalid_stage`, not `approval_stale`. (5) Evidence on a voided contract is refused.
- **Other public changes.** Issuance setup on a voided contract now answers `prerequisite_failed` (not started) instead of 503, because the contract read no longer fails on an empty lifecycle. `TestAContractRecordOverItsMaximumIsRefusedBeforeAppend` no longer relies on escaped `<`; it forces a smaller maximum and shows a 256-byte `<` rationale is admitted.
- **Verification (6a, macbook_pro).** Property tests: renew never raises running days (400 seeds, at least 100 accepted and 100 refused); start and void two-person, void-stays-empty and restart equality (6 seeds × 30 steps); capacity classes for batch 1 to 64. Hand mutants: 15 of 17 killed; the two survivors are redundant layers (`contractHeld` checks the metadata and the lifecycle; the explicit lapsed check on renew is also enforced by the lifecycle check, because the event is validated before its term end is set).
- **Left for 6b.** `contract.change_*` with term extension and eligibility against the revision in force on its `from`; `contract.policy_*` with `from` after the last billed or issued period and the 3,660-day horizon; the `end_or_extend_needed` hint; the extension of a lapsed term.

## Step 7. Two-person settlement with rechecks and minimal O03 handling (~750; financial and public-contract review)

- `contract.settle` as a proposal, `settle_approve`, `settle_withdraw`; reference and binding rechecks; grace in the hints; O03 propose, approve and withdraw wording and actions with logic tests.
- Acceptance: settlement by one person impossible; a lifecycle write between proposal and approval gives `approval_stale`; a reference purged or a binding broken between them gives `prerequisite_failed`; before the grace day the proposal is refused.

## Step 8. Contract reference port, payment-term binding check and reads (~650; financial and public-contract review). Depends on steps 4 and 5

- `contractRefs`; checks in `bind_term` and `approve_term_binding`; `/contracts/{id}/proposals`, `/contracts/{id}/policy`; OpenAPI `x-reads`.
- Acceptance: both issuance commands refuse an unknown, foreign or voided contract and accept a seeded one; reads paged with `limit` 0, 100 and 101.

## Step 9. O03 full update (~900; ui-designer design review; owner screen verification)

- Section 11; console logic tests by root; rendered checks on the temporary ports of the handoff procedure.
- Acceptance: design review passed; logic tests green; owner verification recorded in HYB-451, never claimed by root.

## Step 10. QA and domain verification (~400 of records; QA and a domain reviewer separate from the author, read-only)

- AUD-QA-02's three situations through the API; the lifecycle side of REV01; the two-person flows; the decisions of section 3 against their evidence. Results in `docs/features/HYB-179/verification.md`; GH05, GH06, AUD-AR-01, AUD-AR-10, PT and ERPC system runs stay NOT_RUN with the owning ticket named.

Order: 1 → 2 → 3 → 4 → 5 → 6 → 7 → 8 → 9 → 10. Step 8 needs steps 4 and 5; it may run in a parallel worktree with 6 or 7 if files do not overlap.

# 16. Owner questions and unverified

**Waiting for the owner.**
1. **Backdating (R14).** Waits for the owner together with W-37 migration: is backdated entry of existing contracts and past stops needed, and under which check against issued documents? Interim: no backdating, labelled not conservative for missed stops.
2. **Evidence coverage (R10).** Waits on HYB-459: which preserved bundles make up a contract's coverage up to `covered_until`? Interim: `coverage: not_checked`.

Decided by root, no longer open: settlement with an accepted gap is refused (R6); a two-person gap-acceptance flow is designed only on a later owner request.

**Unverified.**
- Nothing here was executed. Design review round 1 is recorded in section 17; the revision needs a bounded re-review before step 1.
- **A:** the seeded contracts satisfy binding rules 3 and 4; the issuance seed binds terms only to seeded contracts; the seed is deterministic for journal replay; 60 days covering two provider invoice cycles. Record maxima are computed, not measured.
- **U:** an O03 screen spec under `docs/ui/screens/`; real provider late-source timing; customer policies for suspended days, remainders, terms and billing anchors.
- The ticket's statement that nothing calls `modules/contracts` is superseded by HB-280 (section 2.1); its scope is otherwise kept.

# 17. Design review round 1

The independent financial, tenant and public-contract design review of 2026-12-03 (read-only) returned CHANGES REQUIRED on the design text. Every finding was adopted.

| Finding | Resolution |
| --- | --- |
| B1 policy without an effective day | Policy versions with `from` (today or later, a period start under both cycles); `ProrateAt` uses the policy in force on the period's first day and refuses a period straddling a version (`policy_changes_within_period`); the no-earlier-change invariant stated in points and days, with the `Correction` consequence (5.5, 7) |
| B2 settlement not rechecked at use | Settlement proposal and approval refuse unless the latest secured reference is held now and the binding is bound (5.4, 6.2) |
| B3 journal atomicity and capacity | One record per command; maximum encoded size per kind before append; capacity formula from the maxima; byte reserve for stopping writes; crash tests; opening order after organizations and before charge candidates (9, 10, 12) |
| B4 renew extending a term was single-person | R19: setting or extending a term end is two-person through `change_propose`; `renew` keeps or shortens; horizon bound; resume and withdrawing a future end stay single-person per HB-280 (R8, 5.3) |
| R3 lapsed semantics | `lapsed` outranks `suspended`; transitions while lapsed defined; the renewal invariant restated as extend and shorten; `end_or_extend_needed` hint (5.5, 7) |
| R13 where the quantum is converted | Conversion and the non-power-of-ten refusal live in `modules/rating` (`types.go:33-35`, `compile.go:200-204`); `ProrateAt` takes a scale (R13) |
| R14 backdating | Kept as the interim default, labelled not conservative for missed stops with HB-178's correction-path note; `contract.void` added for a not-yet-effective start (R14, 5.3) |
| Owner questions | Q3 decided by root (R6); Q1 waits with W-37; Q2 waits on HYB-459 (16) |
| N1 command count | Eight mutating commands, nine hint keys (2.1, R7, 13) |
| N2 first policy and fixtures | Carried by the first batch; `Amend` refuses a first batch without one; seed sample-contract-04 settles 2026-10-01; changed tests listed (5.5, 12) |
| N3 serialized format | First format defined: `Day` text encoding, `omitzero`; "unchanged and pinned" corrected (9, 13) |
| N4 step dependency | Step 8 depends on steps 4 and 5 (15) |
| N5 settle screen handling | Minimal O03 handling moved into step 7 (11, 15) |
| N6 pins | Grant allowlist, golden snapshots, action count, `contract_workspaces` 2 in tests (6.3, 12) |
| N7 grants | Re-seeded at boot, no conversion; residual for non-sample installations (5.1) |
| N8 reading proposals | Approvers also need `administer_installation`; `viewer_rights` and `viewer_may_approve` in the detail read (R18, 13) |
| N9 issuance change | `bind_term` and `approve_term_binding` listed as public changes; recheck at approval (8, 13) |
| N10 reserved ID | `contracts` refused as a contract ID (5.2) |
| N11 delegation | Owner's words and date recorded; R decisions provisional and D-03 stays open (3) |
| N12 seed reference | The seed keeps `sample-final-04`, shown as `not_found` (6.2) |

# 18. Design review round 2

The bounded re-review of the round 1 revision returned two blocking text findings and two notes; all were adopted.

| Finding | Resolution |
| --- | --- |
| The reserve default failed its own start-up check | Both formulas use the per-batch maximum `B` = 1 KiB + `contract_batch` × 512 B; the required reserve at defaults is about 19.5 MiB, so `contract_journal_reserve_mib` defaults to 24 MiB; main ≈ 309 MiB plus reserve ≈ 333 MiB within 512 MiB (9, 10) |
| A mid-period start had no policy for its first period | The first version is in force from the first day of the billing period containing the start; the straddle refusal applies only to later versions (5.5, 7) |
| A void is a batch with withdrawals, outside the write reserve | Step 2 changes `stopping()` to admit a batch that leaves the lifecycle empty (15) |
| Terms approval record size | The approval record references its proposal by digest and does not repeat its content (15, step 3) |

# 19. Design review round 3

One item, decided by root by adopting the reviewer's recommended alternative: a void is its own module write kind `void`, a constant-size record (1 KiB) that withdraws every event held at that point without listing event IDs and is replayed as "withdraw all held at this point". Its preconditions are a start after today, a contract that is not settled, and room within the write limit, with the reserve admitting it; it leads to `pending_final` like a batch that empties the lifecycle. The `contract_batch` refusal on `contract.void` is dropped, `stopping()` stays unchanged (superseding the round 2 resolution for voids), the record-size table lists `void` separately, and steps 2 and 6 test voiding a future contract that holds more than `contract_batch` events, including several changes (5.3, 9, 12, 15). The capacity formula is unaffected, because the void record is smaller than `B`.

Round 3 outcome: APPROVE. Step 2 also states that voiding an already voided contract is refused with `invalid_stage` because no `start` is held, and that voiding a future contract already in `pending_final` keeps that state and needs no cancel reason.
