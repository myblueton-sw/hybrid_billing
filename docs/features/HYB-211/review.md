---
type: VerificationRecord
title: HYB-211 review record
description: Records the independent design review of the HYB-211 design and, per step, the change reviews, findings, resolutions and re-reviews; design review round 1 returned CHANGES REQUIRED and its corrections are folded in.
status: draft
ticket: HYB-211
updated: 2026-12-05
tags: [HYB-211, W-19, commitment]
sources:
  - resource: design.md
---

# HYB-211 review record

## Design review outcome (round 1)

Round 1 was held on 2026-12-05 by an independent read-only reviewer on revision `bba5e7f7`, covering financial, tenant and permission, public contract, DBA and security ([design](design.md) section 12). Outcome: **CHANGES REQUIRED**, with corrections C1 to C12. All are folded into the design (section 14 there). A bounded re-review of C1 to C12 is required before step 1 starts. The reviewer's full text was relayed by root; the conditions below restate it per step.

| Round | Revision | Reviewer role | Outcome | Findings | Resolution |
| --- | --- | --- | --- | --- | --- |
| 1 | `bba5e7f7` | Independent read-only design reviewer | CHANGES REQUIRED | C1 to C12 | Folded in; re-review pending |
| 2 | `5eb01206` | Bounded re-review of C1 to C12 | PASS | design.md resolves C1 to C12 with the root decisions on C8 and C9; per-step rows completed by root with the reviewer's exact text | Step 1 may start |

**Per-step conditions.**

| Step | Condition from round 1 |
| --- | --- |
| 1 | The per-workspace lock keeps the HB-210 `prepaid_exceeded` guarantee under concurrency; the race test also covers an exchange pair and a payer move within one workspace; an exchange counterpart or move payer in another workspace is `not_found`; the registry-wide clock maximum is updated by a compare-and-swap loop; `Restore` and audit hold every space lock or run before the registry is shared; the indexed duplicate check equals the scan (P8) |
| 2 | Move payers and exchange counterparts are in the same workspace (`not_found` otherwise); the union scope applies only within one payer; a payer move produces `payer_moved_in_month`, tested alone and in order with the other reasons (C1, C12) |
| 3 | Credits never carry part `prepaid` (`ErrInvalid`); P2 equality holds at the last term month and at a cancellation end month (C2, C10) |
| 4 | P1a and P1b replace P1, each side computed from the facts against `big.Rat`; sale rounding is only in P6; unattributed cost is a used line without approved attribution and holds; a customer in `RecoveredCustomers` whose ledger total is below its share reads as an unrecovered balance, never as zero (C2) |
| 5a | Inputs and ports only, split from the snapshot (C12) |
| 5b | `payer_moved_in_month` in both payers, cleared only by a two-person assignment; each line allocated in at most one released snapshot (P4); release compares every cited item under the lock; one released, non-stale snapshot per payer-month; releaser is neither the preparer nor an author or approver of anything cited; only `operate_commitments` prepares (C1, C4, C5); P10 includes an older released snapshot marked `stale` when a newer one is released |
| 6 | The `snapshot_prepare` op records the full usage answer (keys, list cost, commitment reference) in parts, with the usage count key, run and manifest; replay re-judges holds from recorded answers (C3); allocation, sale and snapshot labels are pinned per algorithm version, so replay recomputes with the recorded label's algorithm; a journal holding two released, non-stale snapshots for one payer-month fails `ErrConfig` |
| 7 | Trust-hold rows rebase with HYB-203 steps 9 and 10a and the total is recomputed; another workspace gets a byte-identical `not_found` on every read and command |
| 8 | Restale hooks cover both the commitment-target and the usage-target count keys and are an optimisation only; a test changes a cited count key while the server is stopped and shows the change caught at use (`evidence_stale`) (C3) |
| 9 | Release separation and release check as 5b, enforced at the command; the actor and time of `acknowledge_loss` are recorded in the release op (C4, C5) |
| 10a | Re-ask completeness and reconciliation ports and compare the usage run (`evidence_stale`); covered-row claim source is the rating line ID before exclusion, recorded in `Result.CommitmentCovered`; exclusion per usage key before netting, mixed netted groups hold `partial_coverage`; stacking refusal for minimum, maximum, flat inclusion and basis fee; independently priced components rate every row; no prepaid recovery; v12 accumulates v11 and `Commitment`, `candidateSchema` tests v12 first and keeps the v8 to v11 bindings; commitment charges derive FX needs; charge approval refuses commitment-bound candidates until 10b; allowed files include `evidencerestrict.go`, `formulaimpactrun.go`, `preservationseal.go`, `candidatecapture.go`; waits for HYB-215 cross-scope fingerprint comparison (C3, C6, C7, C8, C9, C11, C12); a v12 candidate carrying formula v8, FX v9, pricing v10 and pool v11 members round-trips through every re-rating path with those bindings unchanged; end to end, a covered row restated so that it is no longer covered is refused `usage_restated` |
| 10b | Every execution re-asks the ports; a late credit is a correction revision (stale snapshot, `would_differ`, reversal); a correction reverses both the `cmc-` charge application and the covered-row applications; the customer read is tested against R26: no other customer, customer count, MSP result, `below_cost` or unattributed part appears (C3, C10) |
| 11a, 11b | No additional condition beyond the design |
| 12 | The AUD-DB-09 matrix has explicit cells for 0% utilisation, a late credit as a correction revision and a refund after cancellation against P2 at the cancellation end month (C10); the DBA checks the size of `snapshot_prepare` op parts at `commitment_usage_rows` = 100,000 against `commitment_journal_mib` and its reserve |

## Step reviews

Each step adds its own section with the reviewed revision, review class, outcome, findings, re-review and the mutation-pass summary for module steps.

### Step 1. Per-workspace lock and source index

Branch `feat/HYB-211-step1` from main `a15257da`. Review class: financial, DBA. Change review: not yet held.

**Delivered.**

- One lock per workspace under a short top lock for the workspace map (`modules/commitment/registry.go:82-100`).
- A registry-wide clock maximum, advanced by a compare-and-swap loop and read inside the workspace lock (`registry.go:69-80`, `:99`).
- A per-workspace source index keyed by provider, payer account and source, holding each period's highest and last sealed revision (`modules/commitment/index.go`). It is updated at `registry.go:259` and `:349` and replaces the HB-210 scan at `registry.go:321`.
- `Limits.Workspaces`: 0 means 1,000, bounded at 100,000 (`types.go`). A lookup never creates a workspace.

**Conditions of the step 1 row.**

| Condition | How it is met | Status |
| --- | --- | --- |
| `prepaid_exceeded` under concurrency | The prepaid sum at `registry.go:331-344` runs under the workspace lock. `TestConcurrentSealsAgainstThePrepaidAmount` (unchanged) and `TestPrepaidHoldsUnderConcurrencyBesideAnotherWorkspace` (`concurrency_test.go:67`) cover all written, 140 of 150 and 170 of 150, with another workspace active | Met |
| Exchange pair and payer move in one workspace under race | `TestAnExchangePairInOneWorkspaceIsLinearizable` (`concurrency_test.go:150`) and `TestAPayerMoveInOneWorkspaceIsLinearizable` (`:166`): every concurrent outcome equals one of the two sequential orders. Versions do not exist until step 2, so the shapes HB-210 already has are used: a line moved from c1 to c2 of one payer, and the same source under two payers | Met with HB-210 shapes; with versions in step 2 |
| Counterpart or move payer in another workspace is `not_found` | Every operation against a commitment of another workspace, or a missing workspace, answers `not_found` (`concurrency_test.go:193`); the index is per workspace. The version API that names counterparts and payers is step 2, which carries this test for those fields | Structural here; explicit test in step 2 |
| Clock maximum by compare-and-swap | `registry.go:69-80`; `TestTheClockMaximumUnderContention` (`concurrency_test.go:310`) and `TestTheClockMaximumAcrossWorkspaces` (`:227`); `TestWriteTimesFollowTheLockOrderInAWorkspace` (`:354`) shows the clock is read inside the lock | Met |
| `Restore` and audit hold every space lock or run before sharing | No `Restore` or audit exists in step 1, and no step-1 code reads across workspaces. Carried to step 6 | Carried to step 6 |
| Indexed duplicate check equals the scan (P8) | `TestIndexedDuplicateEqualsTheScan` (`index_test.go:83`): 1,500 random histories over two providers and two payers. Before every seal the scan copied from HB-210 is compared with the seal's `duplicate_source`, and after every operation the index equals one rebuilt from scratch, with no empty holder sets. Both outcomes are reached | Met |

**Deviation for the reviewer.** Design 4.1 lists usage-key and payer-month indexes. They have no consumer until steps 3 and 5 (`design-first.md`: no extension without a consumer), so each is built in the step that first reads it.

**Checks** (2026-12-05, macOS arm64, `/private/tmp/hyb2111`):

| Check | Result |
| --- | --- |
| `gofmt -l modules/commitment` | PASS (no output) |
| `go vet ./modules/commitment`; `GOOS=linux GOARCH=386 go vet ./modules/commitment`; `GOOS=linux GOARCH=386 go test -c ./modules/commitment` | PASS; builds only, nothing run on 386 |
| `go build ./...` | PASS |
| `go test -race -count=1 ./modules/commitment` | PASS |
| `go test -race -count=10` on the concurrency, limit and tenant tests | PASS |
| `go test -count=3` on the property tests | PASS |
| Files at or under 1,500 lines; no comments or floating point in `index.go` (`TestTheIndexHasNoFloatingPointOrComments`) and the HB-210 scan list | PASS |

**Mutation pass.** 21 hand mutants were run with `go test -race -count=1`, each file restored and read back. 21 were killed.

- In the first pass, four survived:
  - the cleanup of empty holder sets;
  - locking the space while still holding the top lock;
  - `Store` in place of compare-and-swap;
  - reading the clock before the workspace lock.
- Tests were added for each: the empty-set check, `TestAWaitingWorkspaceDoesNotHoldTheOthers`, the publish-and-compare clock test, and the seal-versus-write time order. All four are now killed.
- The other 17 mutants were killed in both passes: inverted and dropped holder checks, highest-only and last-sealed-only indexes, keys without payer or provider, missing reindex at record or seal, no space lock, the workspace limit at `>` or skipped, lookups creating workspaces, a never-advancing clock, a wrong default, and the bounds of `Workspaces`.

## Design re-review outcome

Round 2 on 5eb01206: `design.md` PASS. The per-step condition rows for steps 1, 2, 4, 5b, 6, 7, 8, 9, 10a, 10b and 12 were completed by root with the reviewer's exact text. Optional for the step 5b PR: drop the duplicate acceptance line "Release by the preparer is refused". The prepare-time `evidence_stale` check compares revisions only; the release check, which compares every cited item, stays the gate.

## Step 1 review outcome

Independent financial and DBA review of c07d84cd: APPROVE. The top lock is held only to find or create a space and is released before the space lock is taken, so no path holds two locks and a busy workspace never blocks another; the registry-wide clock never goes backwards. The source index equals the HB-210 scan and is rebuilt after the only two writes that change it. The `Workspaces` limit refuses a new workspace with `ErrLimit` and never leaves an empty space behind. The deferrals of conditions 2, 3 and 5 and of the usage-key and payer-month indexes are accepted.

Carried forward:

1. Step 2: explicit tests that an exchange counterpart and a move payer in another workspace answer `not_found`, and the exchange and move race repeated with real versions. Decide the source-index key: either narrow P4 to "(provider, payer account)" or key the index on (provider, source); if it stays per payer, it uses the commitment's identity payer (`st.c.PayerAccount`), not the payer of the version in force, so a moved commitment keeps one key.
2. Step 3: the usage-key index with an equivalence test against a scan.
3. Step 5b: the payer-month index with an equivalence test against a scan.
4. Step 6: `Restore` and audit hold every space lock or run before the registry is shared.

### Step 2

Branch `feat/HYB-211-step2` from main `01c5de84`. Review class: financial, public contract. Change review: not yet held.

Root decision on the source-index key: the index stays keyed on (provider, identity payer account, source), and the identity payer is `Commitment.PayerAccount` (`modules/commitment/index.go:9`), never the payer of the version in force. A moved commitment therefore keeps one key across the move. P4 in `design.md` is narrowed to "per (provider, identity payer account)". `TestAMovedCommitmentKeepsOneSourceKey` (`version_test.go:481`) shows a source written before a move and repeated after it holds `duplicate_source`, while the same source under another identity payer does not.

| Condition | Evidence | Status |
| --- | --- | --- |
| Versions are two-person (R5) | `ApproveVersion` refuses the author as approver with `rejected` (`version.go:240`). Number n + 1 needs an effective n, `From` is after the previous `From`, and one proposal is pending at a time. An identical repeat writes nothing; anything else is `conflict` (`version_test.go:41`, `:124`) | Met |
| Move payer and exchange counterpart in the same workspace, `not_found` otherwise | A new payer must already be a payer of a commitment of the same provider in the workspace (`version.go:191`); the counterpart is looked up in the workspace (`version.go:195`). A payer or counterpart known only in another workspace, or a payer under another provider, answers `not_found` (`version_test.go:220`) | Met |
| Exchange and move race with real versions | Approving an exchange races a seal of either commitment and a record after the exchange day; approving a move races a seal of the move month and a version of another commitment. Every concurrent outcome equals one of the two sequential orders (`version_test.go:519`, `:553`) | Met |
| Union scope only within one payer | Used lines are checked against the union of the scopes in force per payer, and each payer's union must cover the account (`version.go:334`). A narrowed scope within one payer accepts the month of the change, and a move with a narrowed scope holds `scope_mismatch` (`version_test.go:332`) | Met |
| `payer_moved_in_month` alone and in order | Two payers in force in a month add the reason (`version.go:359`). It is tested alone, with moves on the first and last day of a month (`version_test.go:176`), and in order after the existing four and `scope_mismatch` (`version_test.go:362`) | Met |
| Cancellation 2027-03-14 refuses April and accepts a March correction | `RecordPeriod` refuses months after the end month of the version in force (`registry.go:236`). A month written before the cancellation holds `outside_term` at seal (`version_test.go:251`) | Met |
| Exchange links both commitments | On approval the counterpart lists the old commitment in `ExchangedFrom` (`version.go:240`). Another provider or currency is `rejected` (`version_test.go:290`) | Met |
| v1 bytes pinned and v2 changes with every field | `TestVersionDigestsAndThePeriodPrint` (`version_test.go:396`) pins the main `01c5de84` digest `6481800782eb...eaed1` of the example period, computed from a copy of main's code. The v2 label is used only for a version above 1 (`period.go:71`, `:84`), and every version field changes the version digest | Met |

Deviations, for the change review:

- Only the version members that step 2 needs are present: `Number`, `From`, `Payer`, `Scope`, `Accounts`, `End`, `State`, `Exchange` and `Author`. `Start`, `RecoveredCustomers` and `Purchase` are left to the steps that read them; new members are added with `omitzero` encodings in step 6.
- The v2 print carries the version number and version digest. Usage keys, adjustments, `Remaining` and source references join it in the steps that add them (3 and later), so the v2 label is now set only by a version above 1.
- The payer-month index stays deferred to step 5b (step 1 outcome, carried item 3). "A move puts the month into both payers' indexes" is shown through the versions in force per month (`version.go:295`, `version_test.go:176`), which the index will be checked against.
- The two-person assignment that clears `payer_moved_in_month` belongs to dismissals (4.6). The `exchange_out` and `exchange_in` adjustments belong to step 3. `source_incomplete` and `prepaid_balance_differs` belong to their own steps.
- `WithdrawVersion` lets the author withdraw a pending proposal so a refused or mistaken proposal does not block the commitment. The withdrawn number may be proposed again, and withdrawals count against the 1,000-version bound.

Mutation pass by hand (`go test -race -count=1` per mutant), 44 mutants:

- The first pass killed 41 of 45. Three survivors needed tests:
  - accepting a version after a cancellation whose `End` is after its `From`;
  - an active version that shortens `End`;
  - `From` equal to the last day of a month in `inForce`.
- The fourth survivor, `From > last.End`, was redundant with the form check and `End <= last.End`, so the clause was removed and its mutant dropped.
- A second pass of the five changed points killed all five.
- The killed mutants cover:
  - self approval;
  - number, gap and `From` order;
  - the same-workspace payer and counterpart;
  - provider and currency of the counterpart;
  - the exchange link;
  - author-only withdrawal;
  - identical-repeat checks;
  - every form rule;
  - the end month at record;
  - seal reasons dropped;
  - grouping of scopes per payer;
  - shared-scope coverage;
  - unused lines;
  - the v2 label, number and digest;
  - version digest fields;
  - the month's last day;
  - the version bound.

## Step 2 review outcome

Independent financial and public-contract review of the step 2 wip commit: CHANGES REQUIRED. In both findings (B1, B2), a sealed month stayed billable after a version changed what governs it. Corrections 1 to 3 are applied:

1. **The versions in force are stamped.** `RecordPeriod` stores on each revision the number and digest of every version in force in the month (`registry.go:261`, `version.go:310`). The v2 period print ends with the count, then each version's number and digest (`period.go:84`). `commitment_period_v2` is used whenever the set is not exactly version 1 (`version.go:332`, `period.go:71`), so the v1 pin holds. Test: `TestVersionDigestsAndThePeriodPrint` (`version_test.go:396`) checks a month with versions 1 and 2, a month with version 2 alone, a version 1 month in v1 bytes, and that every count, number, digest and byte boundary changes the print.
2. **A version change re-opens the month.** `Seal` refuses with `ErrConflict` when the versions in force differ from the revision's stamp (`registry.go:319`); the caller records revision n + 1. A sealed revision is still returned unchanged on a repeated seal. `Current` reads `version_changed` when the highest revision's stamp differs (`registry.go:384`). Test: `TestAChangedVersionReopensASealedMonth` (`version_test.go:610`):
   - It seals March 2027, then approves either a scope narrowed from 2027-03-10 or a payer move from 2027-03-10.
   - March and an unsealed April read `version_changed`. Sealing April's revision 1 is a `conflict`. February is unchanged and seals.
   - Revision 2 of the move holds `payer_moved_in_month` in March.
   - Revision 2 of the narrowed scope holds `scope_mismatch` in April. In March it seals, because the union within one payer still covers the month.
3. **Months outside the term read `outside_term`.** `Current` reads `outside_term` when the month is before `First` or after the end month of the version in force, whatever the revision says (`registry.go:382`, `version.go:330`). `inForce` skips a version whose `End` is before the first day of the month (`version.go:299`). A revision outside the term is still judged at `Seal` and holds `outside_term`, without the stamp conflict, so the reason stays reachable. Test: `TestAMonthAfterACancellationReadsOutsideTerm` (`version_test.go:653`) seals May, approves a cancellation ending 2027-03-14, and reads May `outside_term` and March `version_changed`; a March correction then seals.

Public contract additions:

- `Current` states `version_changed` and `outside_term`.
- `ProposeVersion`, `ApproveVersion`, `WithdrawVersion`, and the `Versions` read with `VersionsView`, `VersionView` and `VersionStamp`.
- `PeriodView.Versions`, which replaces the single version number and digest.

Deviations accepted: 1, 2 (replaced by correction 1), 3, 4 and 5. Deviation 6 (`knownPayer`) stands for now. Step 8 replaces it with the relationships payer check through the Accounts port (`not_found` otherwise), with a test that a new payer in the workspace with no commitment yet is accepted.

Mutation pass on the corrected points, 17 mutants, 16 killed. The killed mutants cover:

- the `End` skip in `inForce`;
- the stamp length check;
- `onlyFirst` loosened two ways;
- `outsideTerm` on `Last`;
- the seal conflict dropped or applied outside the term;
- either `Current` state dropped;
- a stamp taken from another month;
- the view's versions dropped;
- the label, count, number and digest of the v2 print.

The survivor compares stamps by number only. It is equivalent: stamps are taken only from effective versions, which never change, so one number always has one digest in a commitment.

Carried forward:

1. Step 3: an exchange counterpart must be `active` when the exchange is approved and must not exchange back into its source, so no cycles. P5 pairs per source.
2. Step 5b:
   - Consumers read only revisions whose `Current` is `sealed`, never `version_changed` or `outside_term`.
   - An approved version marks stale the released snapshots of every month whose in-force set it changes.
   - Clearing `payer_moved_in_month` assigns the month to one payer, after which `scope_mismatch` is judged against that payer's versions only.

### Step 2 re-review outcome

Bounded re-review of 2ce5f1a8..4a6bbab4: PASS. Corrections 1 to 3 close B1 and B2. The narrowed-scope behaviour (March seals under the union of versions 1 and 2 of one payer, April holds `scope_mismatch`) is correct under R5 and accepted as a root default with the risk recorded in Q4. Judging and holding a month outside the term is accepted. The stamp-by-number survivor is equivalent.

Addition to carried-forward item 2 (step 5b): the payer-month read and the snapshot mark a month `version_changed_in_month` when more than one version of one payer is in force in it (R5 union, Q4); the marker is part of the snapshot digest.

### Step 3

Branch `feat/HYB-211-step3` from main `97615d4b`. Review class: financial, public contract. Change review: not yet held.

| Condition | Evidence | Status |
| --- | --- | --- |
| A credit never carries part `prepaid` | Allowed parts per kind: credits `recurring` or `amortized`; refunds and exchanges `prepaid` only (`modules/commitment/facts.go:22`). Any other pair is `ErrInvalid` (`facts_test.go:37`) | Met |
| P2 equality at the last term month and at a cancellation end month | `PrepaidBalance` returns the end month of the version in force, whether every term month has a sealed highest revision (`Complete`), and the closing computed balance (`prepaid.go:81`). Closing is 0 at 2026-12 over a full term (`facts_test.go:145`) and at the end month 2027-03 of a cancellation on 2027-03-14; it is 10 when March is short (`exchange_test.go:156`) | Met |
| `exchange_in` and `exchange_out` pair only within one workspace | At record, a counterpart missing from the workspace or only in another workspace is `not_found`; a counterpart the commitment is not linked to by an effective exchange version (out) or `ExchangedFrom` (in) is `rejected`; the commitment itself is `invalid` (`facts.go:154`, `registry.go:204`, `exchange_test.go:21`) | Met |
| Exchange counterpart `active` at approval, no cycles, P5 per source | Propose and approve refuse a counterpart whose version in force is not `active` (`version.go:199`, `:235`). An exchanged commitment is never active, so a back-exchange and a cycle of three are refused (`exchange_test.go:117`). `exchange_unpaired` holds each side whose exchange source has no partner of the opposite kind with the same source and amount that names it back (`facts.go:177`, `exchange_test.go:67`, `:89`) | Met |
| The usage-key index equals a scan | `usages` is rebuilt with the source index in the same critical section (`index.go:72`). `TestTheUsageIndexEqualsTheScan` (`prepaid_property_test.go:194`, 800 rounds, seed 2114) compares it after every step with a scan of the highest and last sealed revisions, including revisions without keys. The P8 test (`index_test.go:97`) now covers adjustment sources too | Met |
| A missing provider statement is never 0 (R11) | An absent `Remaining` reads `not_provided_by_source` with an empty stated value and no difference; a stated 0 reads `provided` (`prepaid.go:108`, `:111`, `facts_test.go:145`). The v2 print keeps absent and 0 apart (`exchange_test.go:192`) | Met |
| Adjustment sources unique in the workspace (R9) | Adjustment keys are (provider, role, source) with no payer, so a credit or refund source repeated in any period of the workspace holds `duplicate_source`, across identity payers too. Exchange out and exchange in are their own roles, so a pair shares a source (`index.go:20`, `facts_test.go:217`) | Met |

Root decisions in this step, for the change review:

1. **Adjustment key.** Adjustment sources are unique per provider in the workspace, which is stricter than P4's per (provider, identity payer) for lines. A line and an adjustment may share a source string, because they are different provider documents.
2. **Usage key index.** Keyed by (provider, month, usage key), not by payer. One key in used lines of several commitments under distinct sources is accepted at seal (`facts_test.go:253`); `over_covered` is judged at snapshot (step 5).
3. **When usage keys are required.** `Line.Usage` is required on used lines when the facts carry adjustments, `Remaining`, a source reference or any usage key (`facts.go:52`). v1 facts without them stay valid, and they keep v1 bytes unless the version set says otherwise.
4. **Credits.** A credit may name a used line of the same revision (`Line`); refunds and exchanges name no line. Credits are stored, indexed and printed only. Allocation (R10, P1b) is step 4.
5. **Prepaid terms.** `prepaid_exceeded` sums, per month, the larger net of the highest and last sealed revisions, where net = amortized + refunds + exchange out − exchange in. This extends the HB-210 rule; months outside the term are not counted, so a month recorded before a cancellation cannot block the months that are still in the term (`prepaid.go:56`). `prepaid_balance_differs` compares the stated `Remaining` with purchase − Σ net up to the month, using the last sealed revision of earlier months, or the highest when none is sealed (`prepaid.go:68`). `PrepaidBalance` uses the same current revision and marks each month `Sealed`.
6. **v2 print.** After the version stamps, the v2 print adds:
   - the source reference;
   - one usage key per line;
   - the adjustments, in source order;
   - the stated state, then the value.

   The step 2 v2 test pin was updated to this layout. v1 bytes are unchanged.
7. **`Facts.Source` is recorded, but not yet checked.** `source_incomplete` (R4) needs the completeness port and comes with it.

Public contract additions:

- `Line.Usage`.
- `Facts.Adjustments`, `Facts.Remaining` and `Facts.Source`.
- `Adjustment` and `SourceRef`.
- The kind and part constants.
- The seal reasons `exchange_unpaired` and `prepaid_balance_differs`, which come after `payer_moved_in_month` in that order.
- `PrepaidBalance`, with `PrepaidView` and `PrepaidMonth`.

Mutation pass by hand (`go test -race -count=1` per mutant):

- **First pass:** 83 mutants, 72 killed.
- **Simplified code (4 survivors):** these four were equivalent, so I removed the redundant code and the mutants no longer apply:
  - the usage check on non-extended facts;
  - the state test beside the exchange link;
  - the exchange-in kind test;
  - the line role, since lines carry a payer and adjustments do not.
- **New tests (the other 7 survivors):**
  - each of the three extended triggers on its own;
  - the run of a source reference;
  - the counterpart named back by the partner;
  - lines without usage keys in the usage index;
  - a term that crosses a year.
- **Second pass:** 10 mutants (the seven above plus three on the simplified code), all killed.
- **Final result:** 79 of 79 applicable mutants killed.

Property tests:

- `TestPrepaidJudgementsEqualTheReference` (`prepaid_property_test.go:73`, 400 rounds, seed 2113) checks `prepaid_exceeded`, `prepaid_balance_differs` and every computed month against a `math/big.Rat` reference. The histories cover refunds, an exchange pair and stated balances, and every outcome is reached.

## Step 3 review outcome

Independent financial and public-contract review of 67863518: APPROVE with two corrections, both applied.

1. **A stated balance needs every earlier month sealed.** `balanceDiffers` returns true when `Remaining` is stated and any in-term month from `First` to the month before is missing or has no sealed revision; otherwise it compares against the last sealed revisions (`modules/commitment/prepaid.go:68`, `:85`). `PrepaidBalance` still shows unsealed figures, marked `Sealed: false`. Test: `TestAStatedBalanceNeedsEverySealedEarlierMonth` (`facts_test.go:201`). Month 2 states `Remaining` while month 1 is written and not sealed, and it holds `prepaid_balance_differs`; a missing earlier month holds too. Once month 1 is sealed, revision 2 of month 2 seals. The property reference (`prepaid_property_test.go:73`) applies the same rule.
2. **`Sealed` in `PrepaidBalance` needs the stamped versions to match.** It is true only when the current revision is the highest, is sealed, and its stamped versions equal the versions in force now (`prepaid.go:115`). Test: `TestASealedMonthUnderChangedVersionsIsNotSealedInTheBalance` (`facts_test.go:226`). A scope change approved after month 1 is sealed makes month 1 read `Sealed: false` and the term `Complete: false`; a version from a later month leaves it sealed.

Decisions 1 to 5, 7 and 8 are accepted. Decision 6 is replaced by correction 1.

Mutation pass on the corrected points: 9 of 9 killed. The mutants covered:

- falling back to the highest revision;
- counting the month itself;
- dropping the count of earlier months, or loosening it;
- skipping that count;
- the highest revision used for the balance;
- each of the three `Sealed` conditions.

Carried forward:

1. Step 5b:
   - The snapshot re-judges `prepaid_balance_differs` and `exchange_unpaired` against current revisions. A correction of an earlier month, or a change to the counterpart's revision, does not re-open a later month that is already sealed.
   - Usage-index holders are filtered to the snapshot's payer-month before `over_covered` is judged.
2. Step 6: the v2 period print (source reference, usage keys, adjustments, stated value) is frozen and pinned. Any later change needs a new label.

### Step 4

Branch `feat/HYB-211-step4` from main `e840408d`. Review class: financial, public contract. Change review: not yet held.

**Scope deviation, for root.** The §8 list for step 4 is `allocate.go`, `sell.go`, `types.go`, new `recovery.go`, tests and `review.md`. The step also asks for recovered customers per version, and those cannot reach `Allocate` or the ledger without three small edits outside that list:

- `version.go`: the `RecoveredCustomers` member, its form and repeat check, and the version print.
- `period.go`: one unexported `Period.recovered` field.
- `registry.go`: `Revision` passes the recovered customers of the revision's stamped versions; `stored` holds the ledger entries.

No other behaviour in those files changes.

| Condition | Evidence | Status |
| --- | --- | --- |
| P1a and P1b replace P1, each side from the facts against `big.Rat` | `Allocate` refuses `ErrSelfCheck` unless Σ customers (used − applied credits + unused) + MSP + rounding + unattributed = cost − applied credits, and applied + unattributed credits = Σ credits (`modules/commitment/allocate.go:330`). `TestCreditsAndRecoveryAgainstAReference` (`credit_property_test.go:18`, 2,000 rounds, seed 2115) computes the facts side, the applied credits and the holds from the lines, the attribution and the policy in `big.Rat`, and checks both equations and each customer's credits from the view | Met |
| Sale rounding only in P6 | P1a and P1b use allocation parts only. The same property checks P6: each charge is less than one quantum from its exact value, `ExactTotal`, `RoundedTotal` and `RoundingDifference` equal the reference, and the difference is within priced customers × quantum | Met |
| Unattributed cost is a used line without approved attribution, and it holds | A used line whose account has no mapping holds the allocation `account_not_attributed`, with no customers or credits (`credit_test.go:87`, and the property test) | Met |
| A credit naming no line stays `unattributed` until a policy names its bearer (R10) | An unlined credit goes to `AllocationPolicy.CreditCustomer`, or else is listed with no customer and counted in `UnattributedCreditRec/Am` (`allocate.go:344`, `:352`). It is not passed on, but it lowers the MSP's compared cost (`sell.go:199`). A named bearer receives it, and the policy print becomes `commitment_allocation_policy_v2` (`credit_test.go:48`). A credit above its customer's use of that part, or a bearer with no use, holds `credit_exceeds_use` (`allocate.go:357`, `:367`, `credit_test.go:87`) | Met |
| A recovered customer below its share reads an unrecovered balance, never 0 | `RecoveryLedger.Balances(allocations...)` returns per recovered customer the share (amortized parts left out in the given allocations, net of amortized credits), the ledger total and their difference (`recovery.go:305`, `:335`). No entries reads the full share; 100 of 140 reads 40; 0 only when fully recovered; a month before the version adds nothing (`recovery_test.go:176`) | Met |
| Ledger is two-person and never exceeds the purchase (R12) | `ApproveRecovery` refuses its author (`recovery.go:187`). It refuses `customer_not_recovered` for a customer not in the version in force (`:195`), and `recovery_exceeds_purchase` above purchase + `exchange_in` of in-term current revisions (`:198`, `:110`); refusals are `Refusal` errors that match `ErrRejected`. A reversal is proposed and then approved by someone else (`:223`); a pending reversal still counts. Tests: `recovery_test.go:27`, `:120`, `:160` | Met |
| Each charge rounded once with the difference recorded (R17); no monthly FX on recovery | `Sell` rounds each charge once and records `ExactTotal`, `RoundedTotal` and `RoundingDifference`, refusing `ErrSelfCheck` beyond the bound (`sell.go:200`, `:202`). Three customers at 0.005 with quantum 0.01 record −0.015 within 0.03 (`credit_test.go:193`). The commitment module converts nothing; amounts stay in the commitment currency, and billing issues no recovery (R17, C9) | Met |
| v1 allocation and sale bytes pinned; v2 only with new members | The allocation digests and sale digests of the source example under three policies equal those computed from main's code and are pinned (`credit_test.go:215`). `commitment_allocation_v2` is used only with credits, recovered customers or a credit bearer (`allocate.go:192`); `commitment_sale_v2` only from a v2 allocation (`sell.go:134`); `commitment_version_v2` only with recovered customers (`version.go:99`). Every new member changes the v2 prints | Met |

Root decisions in this step:

1. **Recovered customers per month.** They are the union of the `RecoveredCustomers` of the revision's stamped versions (`version.go:173`). With none, the HB-210 `Recovery` keeps its "all customers" meaning (`allocate.go:194`).
2. **Unused split weights.** The split uses used cost before credits, so the split does not change when a credit arrives. Savings and charges use cost net of credits.
3. **Credit bearer.** A credit bearer is a customer only. A credit that is not passed on stays unattributed and lowers the MSP's compared cost.
4. **The compared cost** is the period cost − every credit − the amortized parts left out for recovered customers (net of their amortized credits) (`sell.go:199`). For v1 data this is the HB-210 value.
5. **Customer share for `Balances`.** The registry stores no allocations before step 5, so the share is taken from allocations the caller passes. It refuses `ErrInvalid` for a held allocation, another commitment, or a month given twice.
6. **Recoverable customers.** `customer_not_recovered` is judged against the version in force at approval, which is the latest effective version.

Public contract additions:

- `Version.RecoveredCustomers` and `AllocationPolicy.CreditCustomer`.
- Credit members on `CustomerPart` and `AllocationView` (credits, recovered customers, unattributed credit totals), and the `CreditPart` type.
- `Charge.Recovered`, and on `Sale`: `ExactTotal`, `RoundedTotal` and `RoundingDifference`.
- The hold `credit_exceeds_use`.
- The labels `commitment_allocation_v2`, `commitment_sale_v2`, `commitment_allocation_policy_v2` and `commitment_version_v2`.
- The ledger:
  - calls: `RecordRecovery`, `ApproveRecovery`, `ReverseRecovery`, `ApproveReversal`, `Recovery` and `RecoveryLedger.Balances`;
  - types: `RecoveryEntry`, `Evidence`, `RecoveryView`, `RecoveryLedger`, `CustomerLedger`, `CustomerRecovery` and `Refusal`, with its reasons.

Mutation pass by hand (`go test -race -count=1` per mutant), with a passing baseline:

- **First pass:** 76 mutants, 70 killed.
- **Four survivors needed tests:**
  - a policy that names only a credit bearer;
  - exchange and refund adjustments are not credits;
  - the view copy of recovered customers;
  - a month before the version adds nothing to a share.

  A second pass killed all four.
- **Two survivors are equivalent:** they drop one of the two P1a/P1b self-checks. Those checks hold by construction for every valid input and stay as defensive refusals.
- **Final result:** 74 of 76 killed; the two remaining are equivalent.

## Step 4 review outcome

Independent financial and public-contract review of 2db8c814: CHANGES REQUIRED. Corrections 1 to 4 are applied.

1. **A month under more than one version.**
   - What changed: when the commitment's `Recovery` is `recovered` and any stamped version of the revision lists no recovered customers, the month recovers every customer (`modules/commitment/version.go:188`, `registry.go:396`, `allocate.go:195`, flag `Period.allRecover`).
   - Test: `TestAMonthWithAllCustomersAndAListRecoversEveryone` (`recovery_test.go:215`). March, under version 1 ("all") and version 2 ({A}), does not charge B's amortized part; April, under version 2 alone, does.
2. **One recovery rule for both modes.**
   - What changed: under "all customers" the recovered amount is the amortized cost less every amortized credit, unattributed included (`sell.go:192`, `:196`).
   - Test: `TestBothRecoveryModesAgree` (`recovery_test.go:233`). With no unused cost borne by the MSP and lined credits only, "all customers" and an explicit list of every customer give equal `CostCompared`, `Recovered` and `BelowCost` (15, 120, false).
   - The property reference (`credit_property_test.go:18`) applies the same rule, and now also draws months that carry both "all" and a list.
3. **The recovery basis is the P2 net.**
   - What changed: basis = purchase + Σ `exchange_in` − Σ refunds − Σ `exchange_out` over the current in-term revisions (`recovery.go:110`, `:120`). P3 in `design.md` now states that net.
   - Test: `TestTheRecoveryBasisIsNetOfRefunds` (`recovery_test.go:260`). After a purchase of 1,200 and a refund of 300, 900.01 is refused `recovery_exceeds_purchase` and 900 is approved; an exchange out of 200 gives a basis of 1,000.
4. **`balances` is unexported.**
   - What changed: `RecoveryLedger.balances` (`recovery.go:308`) stays internal until step 5b supplies stored allocations. It is removed from the public contract.
   - Carried to step 5b: expose a registry read that checks each allocation's `PeriodDigest` against the month's current sealed revision, and reports `Complete: false` unless every sealed in-term month is supplied.

Decisions 2, 3, 5 and 6 are accepted. Decision 1 is corrected by fix 1, and decision 4 by fix 2. The scope deviation (`version.go`, `period.go`, `registry.go`) is accepted. Both P1a/P1b self-checks stay as defensive refusals.

Mutation pass on the corrected points, with a passing baseline: 13 of 13 killed. The mutants covered:

- the `recovered` test and the stamped version of the "all" flag;
- dropping the flag;
- each half of the allocation's "all" rule;
- the unattributed amortized credit dropped, or taken from the recurring part;
- the "all" amount without credits;
- both modes counted at once;
- each adjustment kind in the basis, and the sign of the basis.

Residual: under the HB-210 "all customers" default, no version lists a customer, so `ApproveRecovery` refuses every entry `customer_not_recovered`; the ledger needs an explicit list. Owner question Q16: "Should 'all customers' commitments use the recovery ledger?"

### Step 5a

Branch `feat/HYB-211-step5a` from main `481c0a8c`. Review class: financial, tenant, public contract. Change review: not yet held.

**Scope.** Every change is under `modules/commitment/*`, which the §8 list for step 5a allows. Besides the new `inputs.go` and `ports.go`, four existing files change:

- `allocate.go` and `sell.go`: the attribution, allocation policy and sale policy checks move into shared functions in `inputs.go`, so that `ProposeInput` and `Allocate`/`Sell` apply one rule. Behaviour is unchanged; every earlier test and pin passes.
- `types.go` and `registry.go`: the limit `Limits.UsageRows` (`commitment_usage_rows`, default 100,000), and the per-workspace input store.

Kept out, as carried to later steps: the snapshot and its holds, the `version_changed_in_month` marker, payer-month re-judging, stored allocations and the `RecoveryBalances` read (5b); the v2 print freeze, `Op` and `Restore` (6); replacing `knownPayer` (8). The design places none of these in 5a.

| Condition | Evidence | Status |
| --- | --- | --- |
| Input versions are two-person; self-approval refused | `ApproveInput` refuses the author with `ErrRejected` (`modules/commitment/inputs.go:292`). A second approver after approval is a conflict; an identical repeat writes nothing (`inputs_test.go:104`) | Met |
| Overlap refused `input_overlap` | Two approved versions of one kind for one (workspace, provider, payer) may not share a month (`inputs.go:321`). Adjacent months and another kind are accepted (`inputs_test.go:139`). `TestApprovedInputsNeverOverlapAndReadAsAScan` (`inputs_property_test.go:9`, 60 rounds, seed 211) checks that no month has two approved versions of a kind, and that the in-force read equals a scan | Met |
| A right revoked before approval is refused | Approval asks `Rights.Holds(workspace, approver, approve_commitment_changes)` at approval time, and proposal asks for `author_commitments` (`inputs.go:303`, `:232`). A revoked right, or a right held only in another workspace, refuses `right_missing`. A port error or a missing port refuses `ErrUnavailable` and writes nothing (`inputs_test.go:171`) | Met |
| `attribution_mismatch` on the first and last day of each month (R18) | Attribution approval asks `Accounts.Customer(workspace, account, day)` for every mapping on the first and last day of every month in the interval, outside the lock. A different customer or no relationship refuses `attribution_mismatch` (`inputs.go:340`). Tests: a February 28 move, a missing March 1 relationship, and the exact set of 12 asks (`inputs_test.go:213`) | Met |
| Ports carry the workspace | Every port method takes the workspace first (`ports.go:16`–`:34`). Fakes key their answers on it. A relationship, right or completeness answer held only in another workspace is not used (`inputs_test.go:254`, `ports_test.go:55`). Another workspace's input read and approval are `not_found` | Met |
| A missing input is never treated as 0 | `Inputs` lists every kind with no approved version in force under `Missing`; no zero or default policy is supplied (`inputs.go:397`). A usage row with no list cost is kept with an empty cost and listed under `NotProvided` (`ports.go:191`); a row with cost `0` stays 0 (`ports_test.go:151`). An unknown count key answers `Found: false`, and a malformed answer is `ErrUnavailable` | Met |
| Stale pinned inputs are refused | `CheckInputs` refuses `evidence_stale` unless the pins equal the set of approved inputs in force for the month, by kind, number and digest (`inputs.go:420`). `ApproveInput` takes the digest the approver saw and refuses `evidence_stale` on a difference (`:294`), or when the version left `pending` while the ports were asked (`:316`). Tests: `inputs_test.go:371`, `:459` | Met |
| Port interfaces with fakes; no snapshot yet | `Rights`, `Accounts`, `Completeness`, `Reconciliation` and `Usage` (`ports.go:16`–`:34`), with unexported forms and asks that step 5b will use (`ports.go:106`–`:176`). The usage port receives the row limit and an over-limit or truncated answer is `ErrLimit` (`ports.go:177`, `ports_test.go:215`). Fakes cover changed runs, manifests, reconcile verdicts and usage rows | Met |
| v1 and v2 bytes stay pinned; a new label only with new members | No existing print changes; every earlier pin passes. Inputs print under the new label `commitment_input_v1`, pinned (`inputs_test.go:449`), and reuse the existing attribution and policy digests | Met |

Root decisions in this step:

1. **A `Rights` port.** The design asks approval to recheck the approver's right. The module asks `Rights.Holds(workspace, actor, right)` instead of trusting the caller. The server backs it in step 8.
2. **Ports are asked outside the lock.** Approval checks the stored version under the lock, asks the rights and accounts ports without it, then re-enters and refuses `evidence_stale` if the version left `pending`. The overlap check runs under that second lock, so two approvals cannot both pass it (`inputs_test.go:425`).
3. **One pending version per kind.** A new version may be proposed only when the last one is approved or withdrawn, and only the author withdraws a pending version.
4. **Approved versions are final.** An approved version cannot be withdrawn or replaced in its months, because the design forbids overlap; a correction uses later months only. Root asks whether the owner wants supersession (Q17 below).
5. **Bounds.** At most 120 months per version and 1,000 versions per key; mappings and sale policies are bounded by `Limits.Customers`.
6. **The new error `ErrUnavailable`** stands for a port error, a missing port or a malformed answer. The server maps it to `dependency_unavailable`.
7. **The payer must be known.** Inputs exist only for a provider and payer that have a commitment in the workspace (`knownPayer`, replaced in step 8).

Public contract additions:

- Calls: `ProposeInput`, `ApproveInput`, `WithdrawInput`, `InputVersions`, `Inputs` and `CheckInputs`.
- Types:
  - inputs: `Input`, `InputView`, `InputPin` and `ApprovedInputs`;
  - ports: `Ports`, `Rights`, `Accounts`, `Completeness`, `Reconciliation` and `Usage`;
  - answers: `CompletenessAnswer`, `ReconcileAnswer`, `ReconcileRun`, `PurchaseLine`, `UsageAnswer`, `UsageRow` and `UsageRows`.
- Rights names: `author_commitments`, `approve_commitment_changes` and `operate_commitments`.
- Reasons: `right_missing`, `input_overlap`, `attribution_mismatch` and `evidence_stale`.
- Other: `Limits.UsageRows`, `ErrUnavailable` and the label `commitment_input_v1`.

Mutation pass by hand (`go test -count=1` per mutant), with a passing baseline:

- **First pass:** 66 mutants on `inputs.go`, `ports.go` and `types.go`, 60 killed.
- **Two survivors were equivalent re-checks, and the code was removed:** the digest and the record identity checked again after the ports were asked. Neither can change, because records are never replaced. With them gone, the first digest check is observable and killed.
- **Three survivors needed tests:**
  - sale policies over the customer limit;
  - a completeness answer without a manifest;
  - the workspace passed to the completeness port.
- **Second pass:** 65 mutants, one survivor: the `pending` re-check after the ports were asked. A deterministic test now withdraws the version during the rights call (`inputs_test.go:459`).
- **Third pass:** 65 of 65 killed.
- **Shared validation:** 9 of 9 mutants on the checks moved out of `allocate.go` and `sell.go` were killed by the full suite.

Open question for the owner: **Q17.** Should an approved input version be replaceable for its remaining months (supersession), or is a correction limited to months after its `To`?

## Step 5a review outcome

Independent financial, tenant and public-contract review of b33df7a5: APPROVE, no pre-merge change. Inputs are two-person, non-overlapping, workspace-scoped and pinned; the port answers are asked outside the lock and the approval re-checks under the lock that the same record is still `pending`; a port error writes nothing. Decisions 1, 2, 3, 5, 6 and 7 are accepted. Decision 4 (no correction of an approved input) is a gap closed by condition 1, which is the root default for Q17.

Conditions:

1. Before step 5b releases anything: a two-person supersede of an approved input. `Input.Supersedes` names the approved version of the same key, is printed in the input digest only when non-zero, and the new version has exactly that version's `From` and `To`. Approval re-checks under the lock that the superseded version is still approved and not already superseded; it becomes `superseded`, stays readable, and the overlap check skips it. Every pin of it then answers `evidence_stale`; issued months are corrected only through the step 10b path. Tests: a superseded attribution changes the in-force input, a prior pin is `evidence_stale`, self-approval and superseding a superseded version are refused.
2. Step 5b: `RejectInput` lets a holder of `approve_commitment_changes` other than the author withdraw a pending version with a recorded reason.
3. Step 5b: snapshot prepare re-runs the attribution check through the Accounts port for the month under prepare and holds `attribution_mismatch` on a mismatch.
4. Step 8: the server backs Rights with session rights and Accounts with `relationships` in the session workspace; another workspace's account or count key answers `ok:false` or `Found:false`; `ErrUnavailable` maps to `dependency_unavailable` and `right_missing` to `permission_denied`.

### Step 5b

Branch `feat/HYB-211-step5b` from main `193e5832`. Review class: financial, tenant, public contract. Change review: not yet held.

**Scope.** Every change is under `modules/commitment/*`, which the §8 list for step 5b allows. The snapshot is split by responsibility into `snapshot.go` (types, payer-month index, citation), `prepare.go` (port asks, holds, allocation, digest), `release.go` (release, withdraw, stale marks, reads) and `dismissal.go`. Existing files change only to wire the new state:

- `registry.go`: the new space maps; `RecordPeriod` and `Seal` mark citing snapshots stale; `Current` and `Revision` reuse the shared helpers.
- `version.go`: an approved version updates the payer index and marks stale the provider's released snapshots whose citation changed.
- `recovery.go`: approval, reversal and reversal approval mark citing snapshots stale; the ledger body moves into `ledger(st)`.
- `inputs.go`: supersede and `RejectInput`; an input approval marks stale.
- `prepaid.go`: `balanceDiffers` counts an earlier month held only for a payer move (see decision 6).
- `types.go`: `Limits.Snapshots` (`commitment_snapshots`, default 10,000).

| Condition | Evidence | Status |
| --- | --- | --- |
| Every 4.6 hold alone and all together, in order | `judge` emits the holds in a fixed order (`modules/commitment/prepare.go:128`–`:186`, usage holds `:268`–`:272`). Each hold alone: `snapshot_test.go:92`, `:145`, `:165`, `snapshot_gaps_test.go:7`, `:23`. All sixteen together, in order, with their keys: `snapshot_holds_test.go:8` | Met |
| `payer_moved_in_month` in both payers; cleared only by a two-person assignment; P4 | A revision held only for the move (and `scope_mismatch`) holds `payer_moved_in_month` in both payers (`snapshot.go:156`, `:208`). `DismissFinding` with `assign_to_payer` names one payer in force; approval refuses the author (`dismissal.go:183`). The other payer then excludes the commitment-month, and the assigned payer judges scope against its own versions only (`snapshot.go:170`). Tests: `snapshot_holds_test.go:73` (both payers held, one-person refused, released once), `snapshot_gaps_test.go:143`, `:178`; P4 property `snapshot_property_test.go:126` | Met |
| Release separation and release check | `ReleaseSnapshot` needs `approve_commitment_changes`, a complete `prepared` snapshot and the digest the releaser saw; it refuses the preparer and every author or approver of a cited version, input, recovery entry or dismissal (`release.go:82`), a loss without `acknowledge_loss` (`:84`), and any change to the citation under the lock (`:86`). Tests: `snapshot_test.go:8`, `snapshot_gaps_test.go:118`, `:103`, `snapshot_stale_test.go:92`, `:152`, `:229` | Met |
| One released, non-stale snapshot per payer-month; the older one marked `stale` | `release.go:89`; `snapshot_test.go:8`; P10 property (`snapshot_property_test.go:126`) counts at most one released snapshot per payer-month | Met |
| Only `operate_commitments` prepares | `prepare.go:336`; `snapshot_stale_test.go:184` | Met |
| A new revision, input approval, version, dismissal or recovery marks stale in the same call | Each write re-derives the citation of the matching released snapshots under the same lock and marks them `stale` with a cause (`release.go:101`; calls at `registry.go:243`, `:333`, `version.go:297`, `inputs.go:360`, `dismissal.go`, `recovery.go:204`, `:217`, `:240`). `Restale(workspace, portKey, cause)` marks snapshots citing a count key, usage run or reconcile run (`release.go:121`). Tests: `snapshot_stale_test.go:30`, `:92`; P10 property | Met |
| Prepare-time `evidence_stale` | Prepare compares the citation before and after the port asks (`prepare.go:361`); a revision written while the usage port answered refuses and writes nothing (`snapshot_stale_test.go:152`) | Met |
| Fake ports cover changed runs, manifests, verdicts and usage rows | `snapshot_gaps_test.go:7` (every completeness field), `snapshot_test.go:92` (reconcile, rows), `snapshot_stale_test.go:184` (each port down gives `ErrUnavailable` and writes nothing) | Met |
| The trace names every digest | `TraceStep{Name, Commitment, InputDigests, OutputDigest}` for `facts`, `seal`, `snapshot`, `allocation` and `sale` (`prepare.go`, `snapshotView`); `snapshot_test.go:63` | Met |
| `version_changed_in_month` marker, printed | `snapshot.go:217`; part of the content digest (`snapshotDigest`) and of the `PayerMonth` read; `snapshot_property_test.go:80` | Met |
| Re-judging and filtering at the payer-month | `exchange_unpaired`, `prepaid_balance_differs` and `amortization_incomplete` are judged again against current revisions (`prepare.go:167`–`:169`); usage coverage counts only the snapshot's included commitments (`prepare.go:205`). Tests: `snapshot_test.go:165`. The payer-month index equals a scan on random histories (`snapshot_property_test.go:28`) | Met |
| Stored allocations and `RecoveryBalances` | A complete snapshot stores its `Allocation` values (`SnapshotView.StoredAllocations`). `RecoveryBalances(workspace, id, allocations...)` refuses `ErrConflict` unless each allocation's `PeriodDigest` is the month's current settled revision, and reports `Complete: false` unless every settled month is supplied (`release.go:239`, `:259`, `:270`); `snapshot_stale_test.go:92`, `snapshot_gaps_test.go:208` | Met |
| 5a C1: two-person supersede | `Input.Supersedes` is printed only when non-zero (`inputs.go:231`); the new version has the same `From` and `To` and the target must be approved (`:279`); approval marks it `superseded`, skips it in the overlap check, and pins of it answer `evidence_stale` (`:345`–`:357`). `inputs_supersede_test.go:8` | Met |
| 5a C2: `RejectInput` | An approver other than the author withdraws a pending version with a recorded reason (`inputs.go:401`); `inputs_supersede_test.go:73` | Met |
| 5a C3: attribution re-checked at prepare | Prepare asks the Accounts port for the month and holds `attribution_mismatch` (`prepare.go:80`, `:131`); `snapshot_test.go:92` | Met |
| Ports carry the workspace; a missing input is never 0 | Every ask passes the workspace (`snapshot_stale_test.go:184`, `snapshot_property_test.go:261`). A missing period holds `commitment_not_sealed`, a missing row `benefit_without_usage`, a missing list cost `partial_coverage`, a missing purchase line `purchase_unreconciled`, a missing month `amortization_incomplete`, and no allocation gives `Complete: false` | Met |
| v1 and v2 prints pinned | No existing print changes; every earlier pin passes. New labels: `commitment_snapshot_v1`, `commitment_citation_v1` (internal), `commitment_dismissal_v1` | Met |

Root decisions in this step:

1. **Two extra holds in the 4.6 order.** `attribution_mismatch` (5a C3) follows `no_approved_input`; `prepaid_balance_differs` (re-judged) follows `exchange_unpaired`. Allocation and sale holds (`account_not_attributed`, `no_basis`, `credit_exceeds_use`, `no_sale_policy`, `recovered_with_savings_share`) follow `credit_unattributed`. `negative_savings` and `below_cost` do not hold; they require `acknowledge_loss`.
2. **`credit_unattributed`** is judged from the facts: a credit without a line holds unless the allocation policy in force names a credit bearer.
3. **Usage findings.** A used line without a usage key uses its source as the key of `benefit_without_usage`. A row naming a commitment of the payer-month that is not sealed or is held for the move adds no finding (its commitment already holds). A row naming a commitment assigned to the other payer holds `usage_unlinked`, which can be dismissed. A row without a list cost holds `partial_coverage`.
4. **The citation.** Release and stale marks compare one digest over: the payer-month members; each member's current state, top revision, stamped versions, move and assignment; the current revisions of earlier in-term months; counted recovery entries; the inputs in force; and approved dismissals. Earlier months are included because they decide `prepaid_balance_differs` and `amortization_incomplete`. Prepare compares the whole citation, which is stricter than the design's "revisions only".
5. **The payer index** is (provider, payer) → commitments, with the month filtered by the versions in force. It is not a (provider, payer, month) index, because terms have no month bound. It equals a scan.
6. **A month held only for a payer move counts toward later prepaid balances** (`prepaid.go:46`). Otherwise every later month with a stated `Remaining` would hold `prepaid_balance_differs` for good. The move does not change the facts.
7. **Content digest.** `commitment_snapshot_v1` prints the citation digest instead of repeating each revision, version, input and dismissal digest. It adds the port answers, the holds, the markers and the allocation and sale digests. The snapshot number is not printed, so equal content has an equal digest.
8. **Stale marking re-derives the citation.** A write marks a released snapshot `stale` only when its citation changed, so P10 ("no released snapshot cites a non-current input") holds by construction. The match functions only narrow the candidates.
9. **Dismissals.** There is one record per (provider, payer, month, finding, key), and per commitment-month for an assignment. There is no withdrawal. A pending record blocks a different one with `ErrConflict`. The workspace cap is 1,000,000 records.
10. **Other.** A prepare that finds no commitment in the payer-month is `ErrNotFound`. An unreleased prepared snapshot is `replaced` by a newer prepare. Withdrawal takes a prepared or released snapshot to `withdrawn`.

Public contract additions:

- **Calls:** `PrepareSnapshot`, `ReleaseSnapshot`, `WithdrawSnapshot`, `Snapshot`, `Snapshots`, `Restale`, `PayerMonth`, `RecoveryBalances`, `DismissFinding`, `ApproveDismissal`, `Dismissals` and `RejectInput`.
- **Types:**
  - snapshot: `SnapshotKey`, `SnapshotView` (with `StoredAllocations`), `SnapshotHold`, `SnapshotCommitment`, `CountAnswer`, `CurrencyAnswer`, `Trace` and `TraceStep`;
  - dismissals: `Dismissal` and `DismissalView`;
  - reads: `PayerMonthView`, `PayerMonthCommitment` and `RecoveryBalancesView`.
- **Members:** `Input.Supersedes` and `InputView.RejectedBy`/`Rejection`.
- **Constants:**
  - holds;
  - dismissal codes;
  - snapshot states and stale causes;
  - `self_approval_denied` and `acknowledge_loss`;
  - `InputSuperseded`, `CurrentNotRecorded` and `PurchaseCategory`.
- **Limit:** `Limits.Snapshots`.

Mutation pass by hand (`go test -timeout 30s -p 1 -count=1` per mutant), with a passing baseline:

- **First pass:** 135 mutants, 87 killed.
- **48 survivors:**
  - Equivalent code was removed: the outer payer-count guard, the term check in the payer index and in `RecoveryBalances`, the derived citation fields (top state, payers, marker, input kind and number), the payment check for purchases, the empty-usage and line-kind checks, the `held` check in `settledFacts`, the second assignment check at dismissal approval (payers in force for a month only grow, because versions are ordered), and `!Found` (a not-found answer is never counted).
  - The rest needed tests. Those tests are now in `snapshot_gaps_test.go`, and one approver check was added to `snapshot_holds_test.go:73`.
- **Second pass:** 125 mutants, 116 killed.
  - Four survivors were removed as equivalent code: `!Found`, the second assignment check, the top revision number and the input status in the citation.
  - The assignment approver got a test.
  - A third, targeted pass of 5 mutants killed 4.
- **Five survivors remain, all equivalent:**
  - The candidate filters for stale marking (`release.go:101`, `inputs.go:360`). They narrow the candidates only, and the citation comparison decides.
  - The dismissal digest print. Approved dismissals are append-only and immutable, and their count is printed.
  - `balance.Sign() != 0` against `> 0`. A negative balance cannot be sealed because of `prepaid_exceeded`.
  - The top revision digest print. Every change of the top revision also changes the current state or the earlier-month history, or keeps the snapshot held.

Residuals carried forward:

- **Step 6:** journal ops for prepare, release, withdraw, dismissal and restale, with the recorded port answers.
- **Step 9:** `operate_commitments`, the commands and the `not_required` reconcile setting at the server.
- **Step 10a:** usage rows under a moved commitment assigned to the other payer stay `usage_unlinked` until dismissed. Owner question: should the platform split such rows by the move day?

## Step 5b review outcome

Independent financial, tenant and public-contract review of 46fdbd1d: REQUEST CHANGES. All four corrections are applied in the amended commit.

1. **B1. A new commitment marks stale.**
   - What changed: `RecordCommitment` re-derives the citation of the provider's released snapshots and marks changed ones `stale` with the cause `commitment` (`modules/commitment/registry.go:173`).
   - Tests: `TestReviewCorrections` (`snapshot_gaps_test.go:255`). A commitment of another provider leaves the release alone; `c9` on the same payer marks it stale. The P10 property (`snapshot_property_test.go:145`) now also records a commitment after releases.
2. **B2. `Restale` reaches prepared snapshots.**
   - What changed: released and prepared snapshots citing the port key become `stale` and their keys are returned. Replaced and withdrawn snapshots keep their state, and a restaled release leaves the released slot (`release.go:134`).
   - Tests: a prepared snapshot restaled is refused at release. A later release does not overwrite the restale cause (`snapshot_gaps_test.go:255`).
3. **F3. Usage lookup by the benefit key.**
   - What changed: a used line is looked up by its usage key, or by its source when it has none, in both coverage and linkage. An unused line never links a row (`prepare.go:225`, `:284`).
   - Tests: a line with an empty usage key is found by its source; a missing source row holds `benefit_without_usage`; an unused line with the row's key leaves the row `usage_unlinked` (`snapshot_gaps_test.go:255`).
4. **D6. A moved month counts toward later balances only inside the scopes.**
   - What changed: a month held only for a payer move counts only when every used line fits the union of that month's version scopes (`prepaid.go:46`), consistent with `s.settled`.
   - Test: `TestAMovedMonthOutsideEveryScopeDoesNotCount` (`snapshot_gaps_test.go:315`). With narrowed scopes, February outside every scope leaves March held `prepaid_balance_differs`; February inside one payer's scope does not.

Decisions 1 to 5 and 7 to 10 are accepted. Decision 6 is corrected by fix 4.

Mutation pass on the fixes (`go test -timeout 30s -p 1`), with a passing baseline: 11 of 11 killed. One more mutant, the provider filter of the commitment stale mark, is equivalent, because the citation comparison decides.

**Owner question Q18.** Should usage rows of a commitment moved within a month be split by the move day?
- The reviewer recommends a split.
- Until the owner decides, the month stays held without an assignment. With an assignment, rows naming the commitment under the other payer hold `usage_unlinked` until dismissed.

Conditions for step 6:

1. Every port-answer change calls `Restale` with the exact port key in the same transaction: normalize supersession, a change of reconcile verdict, and a change of usage run.
2. These ops are journaled: prepare, release, stale, withdrawal and dismissal.
3. Restore replays the ops through the public writes and byte-compares the views.
4. `RecoveryBalances` takes only `StoredAllocations()` of currently released snapshots. Add that check in the module if feasible.

Conditions for step 9:

1. Invoicing reads only `released` snapshots and re-checks the citation and the port keys at issue.
2. The `Snapshots` and dismissal limits become server settings.
3. `LossToAcknowledge` and the person who acknowledged it are shown.

## Step 5b correction re-review outcome

Bounded independent re-review of 335e8206 against 46fdbd1d: APPROVE, no pre-merge change. Both reproductions from the first review now fail as expected (a new commitment marks the release stale; `Restale` marks a prepared snapshot and its release is refused). B1 matches an unconditional restale whenever the new commitment is in force for the billed payer-month, so no billed amount can change under an unchanged citation. B2, F3 (stricter: only used lines link a usage row) and D6 are sound.

Residuals and conditions:

1. B1 edge (step 6): a released snapshot completed after dismissing an `unknown_commitment` usage row is not marked stale when that commitment is later recorded under another payer, although a fresh judgement would hold `usage_unlinked`. Amounts are unaffected. Step 6 either restales unconditionally by provider in `RecordCommitment` or adds each usage-row commitment's known state to the citation.
2. Step 6 port contract: usage-row keys never collide with line `Source` identifiers.
3. Step 6 or 9: for payer-shared scopes, verify each account belongs to its payer; today `covers` treats a payer-shared scope as covering every account, so the D6 and `scopeFits` checks are vacuous there.

### Step 6

Branch `feat/HYB-211-step6` from main `5c6991e1`. Review class: financial, tenant, public contract, DBA. Change review: not yet held.

**Scope.** The §8 list allows the new `journal.go`, `format_test.go` and `restore_test.go`, the `registry.go` note hook and this record. Journaling every write needs one `note` call per write between its judgement and its first change, so the other write files change minimally:

- `registry.go`: the journal state on `Registry`; `enter` returns the recorded time during replay; `RecordCommitment`, `RecordPeriod` and `Seal` note; `RecordCommitment` marks snapshots citing the new identifier as an unknown commitment (5b residual 1).
- `version.go`, `recovery.go`, `inputs.go`, `dismissal.go`: one `note` per write and a `writable` check. `WithdrawInput` on an already withdrawn version now returns it without a write; the result is unchanged.
- `prepare.go`: the port tape, the note, the unknown-commitment set and the usage-key collision check.
- `release.go`: the notes; `Restale` is split into `citing` and `markCiting` so that it is judged, noted and applied; `RecoveryBalances` takes only allocations of currently released snapshots.

| Condition | Evidence | Status |
| --- | --- | --- |
| Every op kind restores to equal reads (§8 step 6) | Kinds: `commitment`, `version`, `version_approval`, `version_withdrawal`, `period`, `seal`, `input`, `input_approval`, `input_rejection`, `input_withdrawal`, `recovery`, `recovery_approval`, `recovery_reversal`, `reversal_approval`, `dismissal`, `dismissal_approval`, `snapshot_prepare`, `snapshot_release`, `snapshot_withdraw`, `restale` and `part` (`journal.go`). `restore_test.go` `TestEveryOpKindRestoresToEqualReads` writes each kind and compares every read of every workspace (commitments, versions, revisions and their facts, current states, prepaid, recovery, input logs, dismissals, snapshots with stored allocations, payer-months, and the internal port keys, unknown commitments and release index) byte for byte | Met |
| Judge, note, apply; `ErrNotRecorded` is a clean refusal; any other recorder error closes the registry with `ErrJournal` | Each write calls `note` after its last refusal and before its first change. `note` (`journal.go:359`) returns `ErrNotRecorded` unchanged and otherwise sets `failed` (`:390`). `writable` (`:396`) refuses every later write. `TestARecorderRefusalIsCleanAndAFailureCloses` checks that a refused write changes no read and that all eighteen writes return `ErrJournal` after a failure without calling the recorder. The random history test refuses one write in twelve and checks that a write without a record changes no read | Met |
| Restore replays through the public writes at the recorded time and compares ops byte for byte | `Restore` (`journal.go:660`) groups a header with its parts, sets the recorded time (`registry.go` `enter`) and calls the public write (`dispatch`, `:774`); the write builds its own batch, and `note` compares it byte for byte with the recorded batch (`:365`). A record that is refused, changes nothing, differs, or is left unused fails | Met |
| Restore requires a fresh registry, runs the audit and returns `ErrConfig` on any failure | A registry with a workspace, a recorder, a failure or an earlier restore is `ErrConflict`; a nil recorder is `ErrInvalid` (`TestRestoreNeedsAFreshRegistryAndARecorder`). Any replay or audit failure returns `ErrConfig` and leaves the registry failed (`TestACorruptJournalFailsWithErrConfig`, 32 corruptions) | Met |
| Recorded port answers are replayed, never asked again | Every write that takes `Ports` wraps them in a tape (`journal.go:478`) that records each answer of the rights, accounts, completeness, reconciliation and usage ports as part lines. Replay serves the recorded answers (`replayedPorts`, `:573`) and refuses another question, another workspace, or an answer left over. The restore test counts the fake ports' calls before and after restore | Met |
| The prepare op records the full usage answer in parts of at most 250 rows, with the count key, run and manifest (§4.9, step 6 row) | The usage answer is one `answer` line with the count key, run, manifest and truncation flag, followed by one `row` line per row. All lines are cut into parts of 250 (`split`, `:349`). Replay re-judges the holds from the recorded answers and recomputes allocations and sales; the snapshot digest is in the op's result, so a different hold set or digest fails | Met |
| A journal that exceeds the prepaid amount, over-recovers or unpairs an exchange fails with `ErrConfig`; a recomputed allocation digest that differs fails (§8 step 6) | `TestAForgedSequenceFailsWithErrConfig`: a seal recorded `sealed` that replays `held` for `prepaid_exceeded`; a recovery whose approval replays past the basis; an exchange pair with the counterpart's period removed; a prepare op whose snapshot digest the recomputed allocation does not give | Met |
| Two released, non-stale snapshots for one payer-month fail `ErrConfig` (step 6 row) | The audit (`auditReleases`, `journal.go:911`) refuses a released snapshot that is not the payer-month's release index entry (so two released snapshots for one payer-month fail), a release index that names another snapshot or key, a released allocation whose recomputed digest differs, and one commitment-month allocated in two released snapshots (P4). `TestTheAuditRefusesBrokenInvariants` breaks each in turn | Met |
| The audit re-checks P2, P3, P4 and P5 and rebuilds the indexes (§4.9) | P2: the sealed in-term amortized cost does not exceed the prepaid amount (`auditPrepaid`, `:893`). P3: each counted recovery entry has the commitment's currency and an approver other than its author. P4: as above. P5: every exchange adjustment is linked. The source and usage indexes are rebuilt from the periods and compared (`auditIndexes`, `:945`). Each check is broken in the audit test. The audit holds every space lock (`audit`, `:826`) | Met, with the limits in decision 3 |
| `Restore` and audit hold every space lock or run before sharing (step 1 carry-forward) | `Restore` requires a fresh registry and is documented to run before the registry is shared; the audit takes every space lock in name order | Met |
| Encodings are pinned; new members are `omitzero` | `format_test.go`: the journal of the journey is pinned by SHA-256, six records are pinned byte for byte, every optional member is omitted when zero, and the record bound is pinned | Met |
| P12 on random histories, with prefix restores and corruption cases | `TestReplayEqualsLiveOnRandomHistories`: 30 histories of 45 random steps over every write, with port answers and rights changing between steps. Each full journal restores to the live reads, and two record boundaries per history restore to the live reads at that point. `TestConcurrentWritersReplayToEqualReads` restores a journal written by four goroutines under `-race` | Met |
| 5b: restale on every port-answer change, with the exact port key in the same transaction | The module hook is `Restale(workspace, portKey, cause)`, now judged, noted (`restale` op with the marked keys) and applied. It marks released and prepared snapshots that cite the key. The server must call it in step 9 in the same transaction as: a normalize supersession, with the superseded count key and cause `normalize_superseded`; a reconcile verdict change, with the reconcile run identifier; and a usage run change, with the usage count key and the previous usage run identifier | Hook met; server call in step 9 |
| 5b: prepare, release, stale, withdrawal and dismissal ops are journaled; restore byte-compares the views | `snapshot_prepare`, `snapshot_release`, `restale`, `snapshot_withdraw`, `dismissal` and `dismissal_approval`; stale marks that follow from a write replay with that write. The restore tests compare every snapshot view, including stored allocations | Met |
| 5b: `RecoveryBalances` takes only `StoredAllocations()` of currently released snapshots | `release.go:308`, `:326`: each allocation must carry the digest of an allocation held by a currently released snapshot, or `ErrConflict`. The digest prints the commitment, month and period digest, so the earlier settled-revision check is implied and was removed (a changed revision marks the release stale). `TestRecoveryBalancesTakeOnlyReleasedAllocations` refuses a prepared, a stale and a changed allocation | Met |
| 5b residual 1: B1 edge | A prepared snapshot records the commitments its usage rows name that are unknown at prepare. `RecordCommitment` marks every prepared or released snapshot naming the new identifier `stale` with cause `commitment`, whatever its payer (`registry.go:196`, `release.go:130`, set at `prepare.go:386`). `TestAnUnknownCommitmentMarksItsCitersStale`: a commitment that no row names leaves the release standing; the named one marks both the release and a prepared snapshot, and a fresh judgement holds `usage_unlinked` | Met |
| 5b residual 2: usage-row keys never collide with line `Source` identifiers | A line with a usage key is linked by that key, and a line without one by its source. Prepare refuses `ErrUnavailable` when a usage row's key equals the source of a line that is linked by a different usage key (`prepare.go:365`, `:481`), and stores nothing. `TestAUsageKeyNamingALinkedSourceIsRefused` | Met |
| 5b residual 3: in a payer-shared scope, each account belongs to its payer | The Accounts port answers `Customer(workspace, account, day)` only; it cannot say which payer an account belongs to. Carried to step 9 | Carried to step 9 |
| Record size bound computed from the limits; an oversized record is refused before the append as `ErrNotRecorded` | `boundOf` (`journal.go:279`) builds the largest header (every member at its limit: identifiers 128 bytes, a 512-byte reason in its worst JSON escape, 16 seal reasons, integers at the 32-bit minimum, the latest time) and the largest part (250 copies of the widest single line, with 4 port arguments), and takes the larger: 333,246 bytes, the same on every platform. `note` refuses a larger record before calling the recorder, with or without one (`:379`). `TestAnOversizedRecordIsRefusedBeforeTheAppend` checks the bound is inclusive; `TestTheLargestRecordsFitTheBound` builds the largest real period and rejection records | Met |
| Step 3 carry-forward: the v2 period print is frozen and pinned | `TestThePeriodPrintsAreFrozen` pins the SHA-256 of the v2 print with a source reference, usage keys, adjustments and a stated value, and of the v1 print. Any later change needs a new label | Met |
| Existing prints and pins stay byte-stable | No label or printer changes; every earlier pin test passes | Met |

Root decisions in this step:

1. **One batch per write.** The recorder takes `Record(ops []Op)`: a header and its parts in one call, as in `formula`. A part is a list of up to 250 lines, each holding one list element: a fact line, an adjustment, a version account or recovered customer, a mapping, a sale policy, a port answer, a reconcile run, a purchase line, a usage row or a stale key. Every list goes into parts, not only usage rows, so no header grows with `Limits` and the bound is a constant.
2. **Record types are owned by the journal.** `Op` carries tagged record types (`CommitmentRecord`, `LineRecord` and so on) converted from the domain types, so a later member of a domain type does not change old records. The op result carries the digest, state and reasons the write produced, so replay compares outcomes as well as inputs.
3. **What the audit does not re-check.** Σ counted recovery ≤ basis and the pairing of exchanges depend on later facts: a later refund lowers the basis, and a counterpart correction can unpair a sealed month. Both are reachable through the public writes. Replay re-judges each approval and seal at its recorded time, so a journal that over-recovers or unpairs at write time fails, but the audit does not hold the final state to these sums.
4. **Accounts answers.** The tape stores a customer that is not a valid identifier as empty. It can never equal a mapping's customer, so the judgement is the same, and every recorded string stays within the bound.
5. **A refused first commitment leaves an empty workspace.** As before step 6, `RecordCommitment` creates the workspace before its checks. An empty workspace has no records, so a restored registry lacks it; reads of an empty workspace show no commitment either way.

Public contract additions:

- **Calls:** `Restore`, `Failed`, `RecordBound`, `DecodeOp`.
- **Types:** `Op`, `Part`, `PartLine`, `Recorder`, and the record types (`CommitmentRecord`, `VersionRecord`, `FactsRecord`, `SourceRecord`, `LineRecord`, `AdjustmentRecord`, `InputRecord`, `AttributionRecord`, `AllocationRecord`, `MappingRecord`, `SaleRecord`, `EntryRecord`, `EvidenceRecord`, `DismissalRecord`, `KeyRecord`, `AnswerRecord`, `RunRecord`, `PurchaseRecord`, `RowRecord`, `ResultRecord`).
- **Errors:** `ErrJournal`, `ErrNotRecorded`, `ErrConfig`.
- **Constants:** the op kinds and `PartSize`.
- **Behaviour:** `RecoveryBalances` refuses an allocation that no currently released snapshot holds; prepare refuses a usage key equal to a linked line's source; `RecordCommitment` marks snapshots naming it `stale`.

Mutation pass (`go test -timeout 30s -p 1 -count=1` per mutant, through `-overlay`, on every added or changed line of `journal.go` and the write files):

- **First full pass:** 281 mutants, 254 killed, 27 survivors.
  - Tests added: purchase lines on replay, a missing answer, a payload line after an answer, a missing payload for each payload kind, a time going back on a record without parts, a repeat of a whole batch, extra index keys, a held seal with other reasons, the restored clock, the exact unknown-commitment set, and an allocation no release holds.
  - Equivalent code removed: the monotonic-reading test on replay times (decoded times never carry one), the count of released snapshots per payer-month (the index check already refuses a second), the settled-revision check and the commitment and month comparison in `RecoveryBalances` (implied by the allocation digest of a current release), and the length test in the batch comparison (one comparison of the whole batch encoding).
- **Second full pass:** 269 mutants, 262 killed; a targeted re-run killed the seal-reasons mutant. **Six survivors remain, all equivalent:**
  - `>` against `>=` when choosing the widest line for the bound (a tie keeps a line of the same size);
  - `true` for the held value returned with `ErrUnavailable` by a missing rights or reconciliation port (`holds` and `ask` ignore the value on error);
  - the port and argument check in `replayed.next` and `equalStrings` (a different question is also refused by the byte comparison of the re-recorded tape);
  - the part-as-header guard in `replayAll` (such a record is refused by `dispatch` or by the byte comparison).

Validation: `gofmt`, `go vet`, `GOOS=linux GOARCH=386 go vet`, `go test -race -p 1` on `modules/commitment`, `git diff --check`; every file is under 1,500 lines; no comments.

Residuals carried forward:

- **Step 9:** the server calls `Restale` in the same transaction as a normalize supersession, a reconcile verdict change and a usage run change, with the exact port key; it supplies a `Recorder` and calls `Restore` with the stored journal at start.
- **Step 9:** payer-shared scopes: verify each account belongs to its payer once a port can answer it.
- **Step 9:** the recorder stores records of up to `RecordBound()` bytes (333,246).

## Step 6 review outcome

An independent DBA and financial review of `80f801da` returned **APPROVE WITH CONDITIONS**.

Condition before merge: a newer sealed revision makes `RecoveryBalances` refuse the old allocation with `ErrConflict`. An existing test already covers it, so no test was added: `snapshot_stale_test.go:140`–`:142` writes and seals revision 2 of the month (`world.period` seals), then refuses the stored allocations of the earlier release with `conflict`.

Decisions accepted:

- **Audit scope.** Replay re-judges each write at its recorded time and compares the ops byte for byte, so not re-checking the final Σ recovery ≤ basis and exchange pairing is safe.
- **`RecoveryBalances`.** The removed settled-revision check is implied by the allocation digest of a current release together with restale.
- **Accounts answers.** A customer that is not a valid identifier is recorded as empty.
- **Withdraw repeat.** Withdrawing an already withdrawn input writes nothing.
- **Public additions** as listed in the step 6 section.

**P1 (step 9 condition).** A write cut off between its header and its parts blocks a restart. `replayAll` refuses a header whose parts are missing (`journal.go:690`), and `DropTorn` drops only one torn line. The server recorder must therefore:

- write a batch as one unit, or drop an unfinished trailing batch at start (safe, because it was never confirmed);
- serialize batches across workspaces;
- size `MaxBytes` and the reserve for the largest whole batch, not only `RecordBound`.

**P2 (pre-existing residual, root decision: residual).** `enter(workspace, true)` creates the space before the write is judged (`registry.go:121`–`:130`). A refused first write therefore leaves an empty space that counts toward `limits.Workspaces` until restart. Replay never creates it, so the deviation is harmless. Fix it when the workspace lifecycle is next touched.

Conditions for step 9:

1. P1.
2. `Restore` runs at start, before any read or write, even for an empty journal, with a non-nil recorder. After `ErrConfig` or `Failed()`, reads and writes answer 503, including `RecoveryBalances` and `Current`.
3. `Restale` runs in the same transaction as the normalize, reconcile and usage changes. If `Restale` returns `ErrJournal` after the other journal has committed, the server fails closed with 503.
4. Payer-shared account ownership is checked once a port can answer it.
5. `ErrJournal` maps to "outcome unknown".
6. The commitment journal runs under `s.domain`, in one order with the other journals.
