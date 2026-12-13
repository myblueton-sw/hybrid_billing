---
type: Design
title: Ordered allocation steps, computed weights, pool boundaries, approvals, persistence and billing use of shared allocation pools for W-14
description: Records what of W-14 exists after HB-202 and HYB-199 steps 1 to 6, and designs ordered allocation steps with a fixed priority, weights computed from normalize lines, vmhistory quantity statements and stated rules, one floor-and-residual rule shared with costpool, pool boundaries from relationships allocation pools, two-person approval, review before publication, re-approval after retroactive changes, single use of published shares, a journal, commands, reads and screens, as thirteen steps in this ticket and three moved to follow-up tickets, with conservative root defaults and owner questions, revised after design review round 1 (conditions C1 to C5 and findings F2 and F5 to F7).
status: draft
ticket: HYB-203
updated: 2026-12-05
tags: [HYB-203, W-14, sharedpool]
sources:
  - resource: ../HB-202/plan.md
  - resource: ../HB-202/verification.md
  - resource: ../HYB-199/design.md
  - resource: ../HYB-215/design.md
  - resource: ../HYB-205/design.md
  - resource: ../HYB-209/design.md
  - resource: ../HB-170/plan.md
  - resource: ../../handoff/2026-12-02-build-out-handoff.md
  - resource: ../../planning/v1.16/planning-reconciliation.json
  - resource: ../../ui/terminology/product-glossary.md
  - resource: ../../ui/design-system/terminology.md
---

# HYB-203 design

Written on 2026-12-05 in `/private/tmp/hyb203d` (branch `feat/HYB-203-design`, main `2d14dc04`). Machine: macbook_pro. This is a design and step plan only; it contains no product code.

The marks follow [the HYB-199 design](../HYB-199/design.md) and [the HYB-215 design](../HYB-215/design.md):

- **F**: a fact read in code or records at main `2d14dc04`.
- **A**: an assumption, with what would confirm or refute it.
- **U**: an unknown.
- **D**: a decision proposed here.
- **R**: a root default under the owner's direction of 2026-11-29 (`docs/handoff/2026-12-02-build-out-handoff.md:14`). Every R is changeable, is listed as an owner question in section 11, and is provisional for the register HYB-453.

# 1. Goal and acceptance

**Goal.** Turn the in-memory arithmetic of HB-202 into shared allocation pools that can be operated and relied on:

- a pool's amount is split in ordered steps with a fixed priority, and each cost line is allocated by exactly one step;
- weights are computed from recorded inputs, not typed by hand, wherever a source exists;
- costpool and sharedpool follow one rule for unused capacity and rounding;
- money moves only after two people have acted, and a chargeback is reviewed before it is published;
- a retroactive change to an input makes the published result stale until it is re-approved;
- a published share reaches billing at most once;
- staging, holds and publications survive a restart;
- everything is reached through commands, rights, reads and screens.

**Acceptance criteria (ticket level).**

1. **Ordered steps.** A version has up to six steps in the fixed order direct attribution, tag, ratio, usage, reservation and common cost. Each cost line of the pool enters exactly one step. The step amounts add up to the pool amount, and each step's shares add up to its amount.
2. **Computed weights.** Direct and tag weights are the amounts of the lines a stated map assigns. Usage weights come from sealed vmhistory quantity statements. Ratio and reservation weights are stated in the approved version. A missing weight holds the run; it is never zero.
3. **One rule for unused capacity and rounding.** Every organisation receives the floor of its exact proportion in quanta. Unused capacity and every leftover unit go to the step's residual, borne by `msp` or `unattributed`, never by an organisation. Costpool already follows this rule (`modules/costpool/approve.go:172`). `LargestRemainderV1` is retired in sharedpool only; rating (`modules/rating/rate.go:68`) and commitment (`modules/commitment/allocate.go:287`) keep it.
4. **Boundaries.** A pool's cost lines are those of the accounts that are members of its `relationships` allocation pool on the line's charge day. An account is in at most one allocation pool at a time, so no line is counted in two pools (GH03).
5. **Group rules (allocation side of GH06).** A target that joins or leaves within the period is weighted only for its days. Joining or leaving never moves cost of another period and never raises the pool total.
6. **Approvals.** A version needs a second person to approve it. A chargeback needs at least two people: the reviewer may also publish, but neither the reviewer nor the publisher may be the version's opener or the run's starter.
7. **Review before publication.** A computed chargeback run can be reviewed internally, with its shares, its digest and the difference from the published run it would replace. Publication cites the reviewed digest.
8. **Re-approval after a retroactive change.** A published run whose pinned inputs are no longer current is marked stale. Billing use refuses it, and a replacement run is published through the same two-person path.
9. **Billing use.** A published chargeback share reaches billing only through a use keyed by (pool, period, target). Each key has at most one active use, and the use is rechecked against `Chargeback` at the time of use.
10. **Persistence.** Every write survives a restart through one journal. Replay re-judges every invariant.
11. **Commands, rights, reads, screens.** These exist. Another workspace's pool, version, run or use is indistinguishable from a missing one.
12. **Independent verification.** A DBA and QA, separate from the author, verify the above at system level. COM04, COM06 and GH03 are covered at pool level, and the allocation side of GH06 is covered.

# 2. Facts

## 2.1 Requirement sources (F)

- **HB-14 (W-14).** "Per currency, allocated amounts plus operator responsibility plus explicit residual equal the pool; showback, simulation and final chargeback differ" (`docs/planning/v1.16/planning-reconciliation.json:383-384`).
  - Acceptance: COM04, COM06, GH03, GH06 (`:402`).
  - Remaining decisions: "Full-pool denominators, residual recipient, boundaries and ordering policy" (`:403`).
  - Packet D-03; screens B01, B03, B06, C01, O01, O02, R01, S06 (`:404`, `:408`).
- **Proposed direction.** HB-202 recorded it as "a fixed priority of direct attribution, tag, ratio, usage, reservation and common cost" and "the assignment of a rounding remainder decided by a contractual rule that includes the order of stable identifiers" (`docs/features/HB-202/plan.md:16`).
- **Acceptance cases.**
  - COM04 (period cost = allocated use + unused cost, with a residual and its reason), COM06 (cost = organisations + MSP + explicitly unattributed) and GH03 (shares and residual of a shared source are conserved, and an overlapping group does not raise the charge) are listed in `docs/features/HB-202/plan.md:17`.
  - GH05 ("only the unissued effect is re-approved after a mid-month move or retroactive change") and GH06 ("group included quantity, discount and minimum are preserved by contract after joining and leaving") are worded in `docs/features/HB-170/plan.md:18`.
- **Open decisions.** HB-202 left open the denominator, the assignment of a residual and of a rounding unit, the boundaries of a pool, the order of steps, and who may publish and withdraw (`docs/features/HB-202/verification.md:280`).
- **Independent verification.** W-14 asks for verification by a DBA and by QA, not yet done (`docs/features/HB-202/verification.md:276`).

## 2.2 `modules/sharedpool` (F)

- **Versions.** `OpenPool(spec)` stores an immutable version with a currency, a period, an amount, a quantum from a closed list and either a stated capacity with a residual bearer or no capacity, which normalises (`registry.go:146-194`; `types.go:41-43`, `:57-68`).
- **Runs.** `StartRun` and `StageChunk` stage weights in declared chunks. A target appears in one chunk only (`registry.go:196-281`).
- **Seal.** It judges only when every chunk is staged (`seal.go:91`). It holds on `weight_not_known`, `zero_denominator` and `over_capacity` (`seal.go:95-128`). Otherwise it calls `allocation.LargestRemainderV1` once, adding a `:residual` target for unused capacity (`seal.go:129-146`). The residual competes for leftover units in bytewise identifier order, like any target.
- **Settle.** For a zero denominator only, this gives the whole amount to an `msp` or `unattributed` residual (`seal.go:170-212`).
- **Publication.** `Publish` needs an approver and a reference only for `chargeback`. These are two free identifiers checked for form (`seal.go:214-245`; `types.go:115-118`). No function takes an actor. Published chargeback runs of a pool may not overlap in period (`seal.go:234-241`).
- **Reads.** Shares are unreadable before publication (`read.go:81-83`).
  - `Chargeback(period)` returns the published chargeback run of exactly that period and the pool's `Sequence` (`read.go:145-160`).
  - Every write to any run of the pool raises the sequence (`registry.go:141-144`). So the sequence cannot show that a run was used, the same finding HYB-195 and HYB-199 made for their counters (`docs/features/HYB-199/design.md:71`).
- **Withdraw.** Any run can be withdrawn by anyone for one of two reasons, and the run leaves the chargeback set (`registry.go:283-308`). Nothing checks a use.
- **Callers.** No product code imports the package. Its only importer is a reconcile test adapter (`modules/reconcile/pools_test.go:8-42`).
- **Persistence.** There is none.

## 2.3 Neighbours (F)

- **costpool (HYB-199 steps 1 to 6, merged up to `be2f12fb`).**
  - One basis per version. Ordered multi-step allocation was left to this ticket (`docs/features/HYB-199/design.md:168`).
  - Rounding uses `allocation.FloorResidualV1`, and every leftover unit goes to the `msp` target (`modules/costpool/approve.go:172`; `basis.go:12`, `:17`).
  - Share uses are keyed by (pool, start, end, target) with consumers `charge_basis`, `cost_of_sale` and `pool_balance`, and are rechecked against `Counting` (`modules/costpool/uses.go:15-27`, `:55-59`, `:88-158`).
  - A stranded use is released by two persons (`uses.go:213-278`).
  - Journal ops and replay: `op.go:41-107`, `restore.go:9-36`.
- **allocation.** `FloorResidualV1` gives each target `floor(units × weight / sum)` and adds the leftover units, fewer than the number of targets, to the named residual target (`modules/allocation/residual.go:26`, `:107-115`).
- **reconcile.** `PoolKind` already has `shared_pool`, and a `shared_pool` reference carries a run (`modules/reconcile/pools.go:22-38`). Its `Pools` port returns shares with a `Residual` flag (`:41-60`). HYB-199 4.7 makes `shared_pool` answer `cost_pool_unavailable` until this ticket (`docs/features/HYB-199/design.md:348`).
- **relationships.**
  - Kinds include `allocation_pool`, which is exclusive (one target per member at a time), while `view_group` is not (`modules/relationships/types.go:26`, `:41`).
  - Reads are pinned to a revision: `Active`, `TargetOn`, `Segments`, `MembersOn` (`registry.go:103`, `:134`, `:148`, `:210`).
  - The server wires it (`apps/api/server/organizations.go:20`), and the sample seed places two accounts in `sample-pool-shared` (`apps/api/server/orgseed.go:71-72`).
- **normalize.**
  - Rows are cells by field name (`modules/normalize/types.go:183-192`).
  - The counted run of a key `(Provider, Scope, Period, Target)` is read by `Effective`, which returns run, manifest and standing (`counted.go:26-31`, `:52-58`, `:136`).
  - Rows are paged by `Rows` (`read.go:82`).
  - Normalize has no tag concept; a tag is a text field of a target.
- **vmhistory.**
  - A sealed quantity statement per organisation and interval carries CPU-seconds, memory and disk byte-seconds with citations (`modules/vmhistory/qstatement.go:64-74`, `:508`).
  - `QuantityStatementSuperseded` tells whether a statement was replaced (`:642`).
  - Organisation maps tie a VM key to an organisation over time (`orgmap.go:15-22`).
- **rating and billing.** HYB-199 R9 adds the basis-only class `pool_share`, a `pool_share_billing` profile that is `off` by default, two-person pool bindings and `charge_basis` uses. Shares are never charged as their own lines (`docs/features/HYB-199/design.md:175`; 4.9).
- **Rights.** `view_cost` exists (`modules/auth/types.go:44`). The costpool rights are designed but not yet built (HYB-199 step 9a).
- **Screens.** B03 "Allocation policies" was a live admin screen with a local preview store and no server data (`apps/console/src/app/live-screens.ts:59`; `apps/console/src/app/service-ia.ts:18`, `:116`). HYB-526 replaced the store with the live shared-pool reads ([B03 specification](../../ui/screens/B03/spec.md)). Glossary rows 34 to 39 define its terms. Row 997 defines idle as borne by the service provider (`docs/ui/terminology/product-glossary.md:34-39`, `:997`).

## 2.4 Assumptions and unknowns

- **A1.** The members of a `relationships` allocation pool are source accounts whose cost is shared. The targets that bear it are organisations named in the version. Seed evidence: members `sample-acct-03` and `sample-acct-06` (`orgseed.go:71-72`). Refuted if the owner means members to be the bearers; Q3 asks.
- **A2.** A normalize target used by a pool has a text field that identifies the account. The version names it. The step 9 adapter tests confirm it against the sample targets.
- **A3.** vmhistory quantity statements name the same organisation identifiers as the version's targets. Otherwise the weight is not known (`member_unmapped`) and the step holds.
- **U1.** No reservation source exists in the repository. Reservation weights are stated (R7).
- **U2.** Whether "chargeback" is meant to produce invoice lines or an internal transfer. The default follows HYB-199 R9 (R12).
- **U3.** The product database. Persistence is a journal (R14).

# 3. Root defaults

| No. | Decision | Root default | Evidence | Changes when |
| --- | --- | --- | --- | --- |
| R1 | **Denominator** (owner decision 1) | Explicit per step, never implied. `capacity`: a stated full capacity, and unused capacity is the residual. This is the default for usage and reservation steps. `amount`: weights must add up to exactly the step amount, which is fixed for direct and tag steps (otherwise the hold is `attribution_mismatch`). `weights`: normalise by the weight sum, only when the version says so and is approved. The empty-capacity-means-normalise rule of HB-202 is retired | "Full-pool denominators" (`planning-reconciliation.json:403`); HB-202 marked normalising "not conservative" (`HB-202/verification.md:280`) | Owner picks normalisation as default |
| R2 | **Residual and rounding unit** (owner decision 2) | One rule for both pool kinds. Each organisation gets the floor of its exact proportion in quanta. The step's `:residual` target always exists, with weight equal to the unused capacity or 0, and receives every leftover unit through `FloorResidualV1`. The bearer is `msp` by default, and `unattributed` when the version says so; it is never `organization`. The HB-202 tie rule (the residual competes bytewise) is retired. `LargestRemainderV1` is retired in sharedpool only; rating (`modules/rating/rate.go:68`) and commitment (`modules/commitment/allocate.go:287`) keep it | costpool R3 (`HYB-199/design.md:169`); `residual.go:107-115`; glossary `:997` | Owner assigns remainders to organisations |
| R3 | **Pool boundary** (owner decision 3) | A pool version names one `relationships` allocation-pool target, one normalize count key, one currency and one period, and pins the relationships revision. A line belongs to the pool when its account is a member on the line's charge-start day. A line whose charge period crosses a membership change holds the version (`membership_split`). A line in another currency is refused (`currency_mismatch`), with no FX. View groups never define a pool | `types.go:41` (exclusive); GH03; HYB-199 R11 | Owner defines pools otherwise |
| R4 | **Meaning of the order** (owner decision 4) | Precedence per line: each line goes to the first step whose rule claims it, in the order direct, tag, ratio, usage, reservation, common. Each step then allocates its own amount independently. Order changes only which step claims a line, and the input of `proportional_to_prior` | HB-202 direction (`plan.md:16`) | Owner means a waterfall of remainders |
| R5 | **Rules that claim a line** | Direct: an approved map from the value of a named field to a target. Tag: an approved map from a tag field's value to a target. Ratio, usage and reservation: a selector, an equality on one text field. Common: every line not claimed earlier. No wildcard or pattern | `design-first.md` (no extension without a consumer) | Owner asks for patterns |
| R6 | **Common cost key** | `residual` by default: the whole common amount goes to the residual bearer. `proportional_to_prior` (each organisation's sum of earlier-step shares) must be chosen in the version | COM06; fail toward not charging organisations | Owner chooses proportional |
| R7 | **Weights** | Direct and tag weights are the line amounts. Usage weights are one measure of sealed vmhistory quantity statements for each target's interval. Ratio and reservation weights are stated in the version (U1). A target without a statement is not known and holds the run | `qstatement.go:64-74`; DC01 principle in HYB-199 R8 | A reservation source exists |
| R8 | **Precision and quantisation** | Normalize cost is held at the provisional default precision 12.4, so a line can carry 0.0001 (`docs/handoff/2026-12-02-build-out-handoff.md:82`). The version quantum must be no coarser than the finest precision among its in-pool lines; otherwise the version is refused `amount_not_quantized`. Every step amount is then a whole multiple of the quantum. Source cost is never rounded | HB-202 rule (`plan.md:31`, `:43`); D03 open | D03 decided, or the owner answers Q15 |
| R9 | **Group rules and GH06** | Targets carry intervals within the period. A target's weights cover only its interval, so joining or leaving changes only that period's weights. Group included quantity, discount and minimum are contract terms (SP-07), not allocation, and are not applied here | `HB-170/plan.md:18`; SP-07 residual (`HYB-215/design.md:97`) | SP-07 ticket |
| R10 | **Rights** | `propose_allocation`: open versions, start, stage and seal runs, publish showback and simulation, propose settlement. `approve_allocation`: approve versions and settlements, record a review, publish chargeback. `withdraw_allocation`. Reads need `view_cost`. Two-person rules in section 5 | HB-03 author/approver separation; pattern of HYB-199 R5 | Owner names roles |
| R11 | **Review** | A computed chargeback run is reviewed by recording its share digest. Publication cites that digest. The reviewer may publish. The reviewer and the publisher must each differ from the version's opener and from the run's starter, so a chargeback needs at least two people | HB-202 cost "published without its shares having been read" (`verification.md:280`); design review C4 | Owner requires a third person (Q16) |
| R12 | **Billing use** | As HYB-199 R9: the report always; the basis of a `basis_fee` on class `pool_share` through a two-person binding, behind the shared `pool_share_billing` profile (`off`); and reconcile `shared_pool` allocations and `pool_balance`. Shares as their own invoice lines are not built (`pool_chargeback_not_supported`) | `HYB-199/design.md:175` | Owner asks for chargeback lines |
| R13 | **Single use** | A use key is (pool, period, target), independent of version and run. A use records the `Chargeback` sequence for audit only and is rechecked as "`Chargeback` of this period still returns this version and run, and the run is not stale". A used run cannot be withdrawn or superseded. Stranded uses are released by two persons | `uses.go:88-158`; `read.go:145-160` | Owner allows double use |
| R14 | **Persistence** | `<data>/sharedpool/journal.jsonl` through `modules/appendjournal`, with a `settings` record first. Staged chunks are journaled with their content and provenance. `sharedpool_workspaces` bounds the workspaces held | HYB-199 R12 | Owner names a database |
| R15 | **Re-approval** | A published chargeback run is stale when any pinned input is no longer current. Stale runs stay readable and are refused for new uses (`evidence_stale`). A replacement is a new run, reviewed and published by two persons with `Supersedes`, and is refused while the old run has an active use. A use whose consumer is already charge-approved is corrected outside this ticket | GH05; HYB-205 F1 (adjustments) | Owner defines post-issuance corrections |
| R16 | **Simulation before approval** | A `simulation` run may run on an unapproved version. `showback` and `chargeback` runs need an approved version | B03 preview use | Owner restricts previews |
| R17 | **Ticket split** | Step 12 (billing use) and the screen steps 13a and 13b move to separate follow-up tickets, created by the coordinator. HYB-203 keeps steps 1 to 11 and 14 | Design review outcome; step 12 waits on the whole capture chain (8.13) | Owner keeps them in HYB-203 |

# 4. Model

## 4.1 One floor-and-residual rule (D, step 1)

**What changes in sharedpool.**

- `Seal` calls `allocation.FloorResidualV1` instead of `LargestRemainderV1`.
- `:residual` is always a target, with weight `capacity − Σ weights` under `capacity` and `0` otherwise.
- The version records `Algorithm: floor_residual_v1`.
- The single-step `Spec` gains `Denominator` (`capacity`, `amount`, `weights`) and requires `ResidualBearer` in every case. The empty-capacity shortcut is refused `ErrInvalid`.
- Nothing has persisted sharedpool data and no product code calls it (2.2), so no old result needs replay. The HB-202 literal expectations that depend on largest remainder are rewritten against `math/big.Rat` arithmetic, not against output.

**Money rules (no floating point anywhere).**

- Amounts, weights and capacities are decimal texts read by the registry's `decimal.Profile`, never negative, and the pool amount has at most four places (`types.go:20`). Sums use `decimal.Add`, and comparisons use `decimal.Cmp`.
- For a step with amount `A`, quantum `q`, denominator `D` and organisation weights `w_i`:
  - the share of `i` is `q × floor(A × w_i / (D × q))`;
  - the residual is `A − Σ share_i`.
  - Under `capacity`, `D` is the capacity. Under `amount`, `D = A`. Under `weights`, `D = Σ w_i`, and the residual weight is 0.
- **Holds instead of division:** `weight_not_known`, `zero_denominator` (`D = 0`), `over_capacity` (`Σ w_i > capacity`) and `attribution_mismatch` (`amount` with `Σ w_i ≠ A`). They are judged in that order within each step.
- A bound of the profile or the allocation is `ErrLimit`, and the run stays staging. Any other inconsistency is `ErrSelfCheck`, and nothing is written.

## 4.2 Ordered steps (D, step 2)

**Version spec.**

- `Spec.Steps` is a list of at most six `Step{Kind, Amount, Denominator, Capacity, ResidualBearer, Key}`.
  - `Kind` is one of `direct`, `tag`, `ratio`, `usage`, `reservation`, `common`. Each kind appears at most once, and they are in the fixed order.
  - `Key` applies only to `common`: `residual` (the default) or `proportional_to_prior`.
- For a classified version, `Spec.Amount` is the exact sum of the in-pool line costs, computed by `Classify` (4.3). A stated `Amount` that differs is refused `steps_do_not_add_up` (`ErrInvalid`). The amounts of the steps add up to it exactly.
- A step whose classified amount is 0 is omitted.
- The version records, per step, a digest of the classified line IDs and their amounts (I8).
- A version without `Steps` keeps the HB-202 single-basis model, with weights staged by the caller. Recorded deviation (step 3 review, P2): versions without `Steps` may serve showback and chargeback once approved; until step 7 these carry caller-stated amounts and weights.

**Runs and seal.**

- A chunk is staged for one step: `StageChunk(…, step, position, weights)`. A run declares its chunk count per step. A target may appear once per step and in several steps.
- `Seal` needs every declared chunk of every step. It then judges the steps in the fixed order:
  - A hold in any step holds the whole run. The run view names the step and the reason.
  - Otherwise each step is allocated by 4.1.
  - `common` with `proportional_to_prior` takes as weights each organisation's sum of shares in the earlier steps. A `common` step with `residual` gives its whole amount to `:residual:common`.
- **Stored per run:**
  - shares per (step, target), with the residual of each step under `:residual:<kind>`;
  - the total per target over all steps;
  - sums per bearer class;
  - the run digest: SHA-256 over the canonical, length-prefixed listing of the version print, step order, targets, weights and shares.

**Invariants (checked by the seal's self-check, re-judged on restore, and properties in 4.10).**

- I1: Σ over steps of the step amounts = pool amount.
- I2: for each step, Σ shares including its residual = step amount.
- I3: every share is a non-negative multiple of `q`.
- I4: `0 ≤ exact_i − share_i < q` for every organisation share, where `exact_i = A × w_i / D`.
- I5: `residual − exact_residual < n × q`, where `n` is the number of non-residual targets of the step and `exact_residual = A × unused / D`; and `residual ≥ exact_residual`.
- I6: the per-bearer sums add up to the pool amount (COM06), and the residual equals the unused cost plus rounding (COM04).
- I7: each target's total equals the sum of its step shares, and the per-bearer sums are computed from the same stored shares.
- I8: each step's recorded line digest equals the digest of the line IDs and amounts that `Classify` assigned to it, and the step amount equals the sum of those amounts.

## 4.3 Pool boundaries and line classification (D, steps 7 and 8)

**Where it lives.** A new pure package, `modules/poolinputs`, imports neither normalize, vmhistory nor relationships. It reads through ports that the server implements in step 9, each taking the workspace explicitly:

- `Lines(workspace, countKey) → (run, manifest, standing, pages of rows)`;
- `Member(workspace, revision, account, day) → pool or none`;
- `Statement(workspace, organisation, from, to) → sealed statement id, measures` or not available.

**Version inputs.** `Inputs` is the pinned record, stored in the version as opaque identifiers and a digest:

- the normalize count key, run and manifest;
- the relationships revision and allocation-pool target;
- the field names for account, charge start, charge end and cost (one cost field, named by the version), and for direct and tag values;
- the maps and selectors of R5;
- the targets with their intervals and bearer `organization`.

**Classification.** `Classify(inputs, lines) → StepAmounts, DirectWeights, TagWeights, Findings` handles each line on its own, so the result does not depend on the order of lines:

1. **Membership.** The line's account is a member of the pool on its charge-start day, under the pinned revision. Otherwise the line is outside the pool and is not counted.
2. **Holds and refusals.**
   - A line whose charge end falls in another membership segment is `membership_split` (hold).
   - Another currency is `currency_mismatch` (refused).
   - A null cost is `cost_missing` (hold); it is never zero.
   - A negative cost is `cost_negative` (hold). Lines are not netted unless the owner decides otherwise (Q14).
3. **First claim.**
   - Direct map hit: step `direct`, weight to its target.
   - Else tag map hit: step `tag`.
   - Else the first selector among ratio, usage and reservation that matches.
   - Else `common`.
4. **Step amounts.** Each is the exact sum of its lines. A step whose amount is 0 is omitted. `Spec.Amount` is the sum of all step amounts.
5. **Precision.** The quantum must be no coarser than the finest precision among the in-pool lines (R8); otherwise `amount_not_quantized`. Each step amount is then a multiple of `q`.

The version's `Steps` amounts are taken from `Classify`. A caller cannot state them for a `showback` or `chargeback` version; a stated amount is allowed only for a version used by `simulation` runs, and that version cannot be approved.

**Weights (step 8).** `Weights(inputs, version) → chunks per step`:

- Direct and tag: the per-target line sums. These must add up to the step amount (`amount` denominator).
- Ratio and reservation: the stated values.
- Usage: one measure (`cpu_seconds`, `memory_byte_seconds` or `disk_byte_seconds`, named by the version) from the sealed statement for exactly the target's interval. Missing or unmapped is not known (`member_unmapped`, `statement_missing`).
- Chunks are cut by a stated size in target order, and every chunk carries the digest of its sources. Seal ignores the cut (HB-202 property).

## 4.4 Approvals, review, publication and withdrawal (D, step 3)

**Actors.** Every write takes an `actor`, an identifier the server fills from the session.

**Version approval.** `OpenPool` records the opener, and the version is `proposed`. `ApproveVersion(…, approver)` needs an approver who is not the opener (`self_approval`). The approver is rechecked for `approve_allocation` by the server at that time.

**Settlement.** `ProposeSettle` (propose right) and `ApproveSettle` (approve right, another person) replace the one-call `Settle`. The settlement is still only for `zero_denominator` holds, and gives the whole amount to the chosen residual bearer.

**Review.** `Review(…, run, reviewer)` is allowed on a `sealed` chargeback run. It records the reviewer and the run digest. `ReviewView` is an internal read for holders of `view_cost` and shows:

- shares per target and step;
- the digest;
- per target, the difference from the run that `Chargeback` returns for the same period, if any.

It is never a customer-facing read.

**Publish.**

- Showback and simulation: one holder of `propose_allocation`.
- Chargeback: `Publish(…, run, Approval{Approver, Digest, Supersedes})`.
  - The publisher is not the version's opener and not the run's starter (`self_approval`). The publisher may be the reviewer. The reviewer is also neither the opener nor the starter, checked at `Review`. So at least two people act on every chargeback (R11).
  - `Digest` equals the recorded review digest (`review_stale`), and a review exists (`run_unreviewed`).
  - The version is approved and not stale (`evidence_stale`, judged by the server, 4.5).
  - No other published chargeback run of the pool overlaps the period, unless it is exactly the named `Supersedes` run of the same period. That run is withdrawn with reason `superseded` in the same write, and the write is refused `share_in_use` while it has an active use.

**Withdraw.** `Withdraw(…, reason, actor)` with reasons `entered_in_error`, `operator`, `superseded`. It is one person (it reduces), and is refused `share_in_use` while the run has an active use.

## 4.5 Retroactive change and staleness (D, steps 3 and 10b)

**Pinned inputs.**

- A version pins:
  - the normalize run and manifest of its count key;
  - the relationships revision.
- A run pins:
  - the quantity statement IDs of its usage step.

**When a run is stale.** The server judges it at read time, at publication and at every use, through the ports. It never trusts a recorded flag. A run is stale when any of these holds:

- `Effective(countKey)` no longer returns the pinned run and manifest, or its standing is not `counted`;
- the relationships `Active` revision differs and its membership `Segments` differ for any member account in the period (a revision that changes nothing for the pool is not stale);
- `QuantityStatementSuperseded` is true for any pinned statement.

**What staleness does.**

- A stale run keeps its shares readable, labelled stale with the reasons.
- New uses are refused `evidence_stale`.
- Re-approval is a new version (when the lines or membership changed) or a new run (when only statements changed), then review and a two-person publish with `Supersedes`.
- Existing uses are not released by staleness. Their consumer's own events release them (4.6).
- Uses after charge approval stay, and the issued document stands (GH05 "confirmed documents stay"). The difference is a correction, outside this ticket (R15, Q8).

## 4.6 Extraction and share uses (D, steps 4 and 5)

**Extracted.** `modules/shareuse` is the in-memory use book of costpool (`uses.go:55-75`, `:161-278`): keys, consumers, take-all-or-none, release per consumer, stranded proposals and two-person approval.

- It has no journal and no clock of its own. The owning registry calls it under its own lock and writes its own ops.
- It exposes separate judge and apply calls for every write, so the owning registry can record its journal note between them and apply only after the note succeeds.
- costpool's public types `Use`, `Consumer`, `Stranded`, `Release`, `ErrShareInUse` and `ErrNotStranded` stay as aliases of the `shareuse` types, with the same JSON tags.
- costpool switches to it with no change of behaviour. Its `Op`, its format pins (`modules/costpool/format_test.go`), its journal tests and its property tests stay unchanged.

**Not extracted.**

- Identifier, currency and quantum checks stay as per-package copies compared by tests (HB-202 decision; a shallow module).
- The `note` and replay skeletons stay per module, because their `Op` types differ.
- The reconcile adapter is one server file for both pool kinds, written by HYB-199 8b and extended here (step 11).

**Taking a use in sharedpool.** `UseShares(workspace, pool, period, targets, consumer, actor)`:

- resolves `Chargeback(period)` to a version and run;
- refuses unless the run is published, not withdrawn and not stale;
- for kinds other than `pool_balance`, requires each target to be an `organization` share;
- takes all or none.

It records the version, the run and the `Chargeback` sequence (audit only). The key is (pool, start, end, target), so a replacement run of the same period cannot be used again for a target already used.

**Use conflicts.**

- Step 5 decides, with its financial review, whether a `pool_balance` use (reconcile) and a `charge_basis` use may share a key. Until that decision is recorded, the HYB-199 R10 rule holds: one active use per key, of any kind.
- `evidence_stale` blocks only new uses. A stale run whose shares are still used leaves the period stuck: no replacement can be published until those uses are released. The run page shows this state and its cause (section 7).

**Releasing.** `ReleaseShares(consumer)` on the consumer's events. Two-person `ProposeRelease` and `ApproveRelease` for stranded uses, under the same facts as HYB-199 4.5 (consumer missing, claims clear).

## 4.7 Journal and restore (D, step 6)

**Ops.** One `Op` per successful write, with kind, time, workspace, actor and request:

- `open`, `approve_version`;
- `start`, `stage` (with weights and source digest), `seal`;
- `settle_proposal`, `settle_approval`;
- `review`, `publish`, `withdraw`;
- `use`, `release`, `release_proposal`, `release_approval`, `release_cancel`.

New members are `omitzero`.

**Writing.** The recorder writes before memory changes. A recorder that refuses before writing returns `ErrNotRecorded`; nothing is written and the registry keeps taking writes. A failed append sets `failed`, and every later write is `ErrJournal`, which the server answers 503 `dependency_unavailable`. This follows `modules/costpool/op.go:82-107` and `modules/claims/journal.go:78-104`.

**Restore.** `Restore(ops, recorder)` replays through the same judgement on a fresh registry with the recorded times. Seals are recomputed, and a digest that differs from the recorded one is `ErrConfig`. Restore then re-checks:

- I1 to I8 for every sealed or published run;
- at most one published, non-withdrawn chargeback run per (pool, period);
- every run withdrawn as `superseded` is named by exactly one `Supersedes` of a published run of the same period;
- the staged chunk count of every judged run equals its declared count;
- every recorded review digest equals its run's digest;
- published chargeback runs of a pool do not overlap;
- a share key has at most one active use, and every active use cites a run that is published, not withdrawn and returned by `Chargeback`;
- a target is staged once per step and run;
- version approvers differ from openers, settlement approvers from proposers, and reviewers and chargeback publishers from openers and starters.

**Format pins.** Op JSON and the run digest are pinned in `modules/sharedpool/format_test.go`.

## 4.8 Server, commands, rights and reads (D, steps 9, 10a and 10b)

**Server foundation (step 9).**

- `sharedpoolsettings.go` exposes every `Limits` field, plus `sharedpool_workspaces` (1 to 4,096, default 1) and `sharedpool_journal_mib`.
- The ports of 4.3 are adapters over the server's normalize, relationships and vmhistory registries, each called with the session workspace.
- The builder runs `Classify` and `Weights` and stages chunks under the human actor of the command. A restart in the middle of staging leaves the run `staging` with its journaled chunks. Rerunning `allocation.stage` stages only the missing positions; identical repeats are no-ops (`registry.go:258-263`).

**Commands (steps 10a).** Every one is mutating, has an idempotency key, a rationale and step-up. Actor and workspace come from the session.

| Command | Right | Two-person | Trust hold |
| --- | --- | --- | --- |
| `allocation.open_version` | `propose_allocation` | — | refuse |
| `allocation.approve_version` | `approve_allocation`, not the opener | yes | refuse |
| `allocation.start_run`, `.stage`, `.seal` | `propose_allocation` | — | refuse |
| `allocation.propose_settlement` / `.approve_settlement` | `propose_allocation` / `approve_allocation`, not the proposer | yes | refuse |
| `allocation.review` | `approve_allocation`, not the opener or starter | — | refuse |
| `allocation.publish` (showback, simulation) | `propose_allocation` | — | refuse |
| `allocation.publish` (chargeback, optionally `supersedes`) | `approve_allocation`, not the opener or starter; may be the reviewer | yes (at least two people with the opener or starter) | refuse |
| `allocation.withdraw` | `withdraw_allocation` | — | allow (reduces) |
| `allocation.release_use` / `.approve_release` | `withdraw_allocation` / `approve_allocation`, not the proposer | yes | allow (reduces) |
| `allocation.bind_contract` / `.approve_binding` (step 12, follow-up ticket) | `propose_allocation` / `approve_allocation` | yes | refuse |

**Refusal codes.** These are the existing bare ones:

- `invalid_request`: shape;
- `not_found`: missing, or another workspace, with a byte-identical body;
- `permission_denied`;
- `self_approval_denied`;
- `evidence_stale`: stale inputs, or a review digest that moved;
- `revision_conflict`: a repeat that differs;
- `invalid_stage`: stored state;
- `prerequisite_failed`: a missing approval, review, binding or profile;
- `limit_exceeded`;
- `dependency_unavailable`: journal or port.

**Mapping of module outcomes.**

| Module outcome | Code | Meaning for the caller |
| --- | --- | --- |
| `ErrNotRecorded` | `limit_exceeded` | Nothing was written |
| `ErrJournal` | `dependency_unavailable` | Outcome unknown; reads show what was written |
| `review_stale` | `evidence_stale` | Review again |
| `run_unreviewed` | `prerequisite_failed` | Review first |
| Publish or seal of a held run | `invalid_stage` | The finding gives the hold reason and its step |
| `cost_negative`, `cost_missing`, `membership_split` at opening | `prerequisite_failed` | The finding names the line count per reason |

A finding names the module reason: `weight_not_known`, `zero_denominator`, `over_capacity`, `attribution_mismatch`, `amount_not_quantized`, `steps_do_not_add_up`, `membership_split`, `cost_missing`, `cost_negative`, `currency_mismatch`, `member_unmapped`, `statement_missing`, `run_unreviewed`, `review_stale`, `chargeback_overlap`, `share_in_use`, `self_approval`, `pool_chargeback_not_supported`, `pool_share_billing_off`, `pool_binding_missing`.

**Reads (step 10b).** All take `view_cost`, are workspace-bound, and have pinned `x-reads`:

- `GET /api/v1/allocation-pools` and `/{pool}/versions/{n}`: steps, amounts, rules, inputs, approval and staleness;
- `/{pool}/versions/{n}/runs` and `/runs/{id}`: state, progress per step, hold with step and reason, figures after publication;
- `/runs/{id}/review`: shares, digest and difference, for a sealed chargeback run;
- `/runs/{id}/shares`: published runs only;
- `/{pool}/chargeback?from&to` and `/{pool}/uses`.

## 4.9 Billing use (D, steps 11 and 12)

**Reconcile (step 11).**

- The shared server adapter answers `shared_pool` references from `Run` and `Shares`. `Final` means published, not withdrawn and not stale.
- `:residual:*` shares are reported as residuals, `msp` and `unattributed` apart.
- `BalancePool` takes a `pool_balance` use.

**Capture (step 12).** This reuses HYB-199 step 11:

- profile `pool_share_billing`;
- class `pool_share`;
- the two-person binding, here `allocation.bind_contract` with targets that are parties of the contract (`organizations.ContractParties`);
- `charge_basis` uses;
- candidate lines `Class pool_share`, `Service shared_pool`, `Cost` = the target's total share over the steps, `Usage` = the share key.

Capture refuses:

- `evidence_stale` for a stale run;
- `prerequisite_failed` with `pool_binding_missing` or `pool_share_billing_off`;
- `currency_mismatch`.

Re-rating answers a conflict when `Chargeback` of the period no longer returns the recorded version and run. A share charged as its own line is refused `pool_chargeback_not_supported` (R12).

## 4.10 Property tests (D, every module step)

The reference model is extended in `math/big.Rat`. The HB-202 model is split by responsibility before `property_test.go` (914 lines) passes 1,400. Fixed seeds, at least 300 histories, and named minimum counts as in HB-202.

| Property | Statement |
| --- | --- |
| P1 conservation | I1, I2 and I6 at every seal and publication |
| P2 floor | I3, I4 and I5 for every step |
| P3 no organisation remainder | No organisation share exceeds its exact proportion; every leftover unit is in `:residual:<kind>` |
| P4 monotonic | Within a step, a larger weight never has a smaller share; a zero weight has a zero share |
| P5 order and cut | Shuffling lines, targets and chunk cuts gives the same digest |
| P6 single claim | Each in-pool line is in exactly one step, and the sum of all step amounts equals the sum of in-pool lines |
| P7 boundary (GH03) | For lines spread over pools by exclusive membership, the sum over pools of the classified amounts equals the sum of the members' lines exactly once; overlapping view groups never change it |
| P8 join and leave (GH06 allocation side) | A target's usage weight is zero outside its interval; changing one target's interval does not change any amount of another period's run |
| P9 common key | With `residual`, no organisation receives any common amount |
| P10 holds | An unknown weight, zero denominator, over-capacity or mismatch holds, with no share readable |
| P11 single use | At most one active use per key; a replacement run of a used period cannot be used for the same target |
| P12 two-person | No version approval, settlement or release succeeds with the same actor as its opener or proposer; no review or chargeback publication succeeds with the version's opener or the run's starter; a reviewer who publishes succeeds |
| P13 replay | `Restore(journal)` gives the same views, digests, uses and sequences |
| P14 stale | A stale run is never used, whatever the order of input change and use |
| P15 derived totals | I7 and I8 after every seal and restore; a stated `Amount` that differs from the classified sum is refused |
| P16 signs | A negative line holds the version; no line is netted |

# 5. Tenant boundaries and permissions (D)

**Binding.**

- Every version, run, chunk, review, publication, use, binding and journal record carries the session workspace. No command takes a workspace or actor field.
- Ports take the workspace explicitly, and the server passes only the session's.
- Normalize rows, relationships revisions and quantity statements are read only within it.

**Indistinguishable refusals.**

- Another workspace's pool, version, run, review, use or binding gives the same `not_found` body as a missing one, compared as bytes in tests.
- A member account of another workspace's pool is never reported.

**Two-person where money moves.**

- Version approval.
- Settlement of a zero denominator.
- Chargeback publication, including supersession.
- Release of a stranded use.
- Contract binding.

In each case the second person is rechecked for the right at the time of acting, and the module rejects the same actor (`self_approval`). Withdrawal is one person because it reduces, and it is refused while a share is used.

**Exposure.**

- No customer-facing read shows a pool, share, review or difference. `customeraccess` gains nothing, and a test asserts its action list is unchanged.
- Within a workspace, a `view_cost` holder sees every target's share. This is the same recorded residual as HYB-199 R1.

**Data.** Identifiers, codes and amounts only. Targets and actors are pseudonymous references. Fixtures are synthetic.

**Installation gate.** Billing use runs only where the financial chain runs: the sample installation's boot workspace and a human session (HYB-215 R14). This is a residual, not a safety claim.

# 6. Public contract (D)

**`modules/sharedpool`.**

- `Spec.Denominator`, `Spec.Steps`, `Spec.Inputs`, `Spec.Algorithm`.
- `actor` on every write.
- `ApproveVersion`, `ProposeSettle`, `ApproveSettle`, `Review`, `ReviewView`.
- `Approval{Approver, Digest, Supersedes}`; reason `superseded`.
- `UseShares`, `ReleaseShares`, `ProposeRelease`, `ApproveRelease`, `CancelRelease`, `Uses`, `UseOf`.
- `Op`, `Restore`, `Failed`.
- The reasons listed in 4.8.

`Settle` with one actor is removed; its only callers are the package's tests and the reconcile test adapter.

**New modules.**

- `modules/poolinputs`: `Classify`, `Weights`, port interfaces, `Inputs`.
- `modules/shareuse`: the use book.

**Changed modules.**

- `modules/costpool` uses `shareuse` with no API or format change.
- `modules/reconcile` is unchanged (the `shared_pool` kind exists).

**Server.**

- Three rights with gate aliases and `AllocationRights()`.
- Commands and reads of 4.8.
- Settings and the journal format.
- The `shared_pool` half of the pools adapter.
- Pool bindings and `pool_share` lines from shared pools in candidate v11, as defined by HYB-199 step 11. The candidate gains `Pool.Kind` and `Pool.Run`, both `omitzero`, so cost-pool candidates keep their bytes.

**Unchanged.**

- Every rating result.
- Candidate envelopes v5 to v10.
- costpool results and journal.
- `customeraccess`.

# 7. Screens (D, steps 13a and 13b)

The owner's criterion: convenient, self-explaining and intuitive. The screens extend B03 "Allocation policies" (`service-ia.ts:116`) with live shared pools beside the existing local preview, under `service-screen-style.md`, `usability.md` and the glossary. Full viewport width, no decorative borders or accent strips. Visual design is led by the `ui-designer` role, and the owner performs screen acceptance. English labels below are proposals; Korean and Arabic are drafted in the screen step under terminology review.

**What the user sees first (usability rule 1).** One line states what this person can do, for example: "You can open versions and start runs. Publishing a chargeback needs a second person who can approve allocations."

**Pools tab.**

- One row per pool: pool, currency, latest version and period, and its state in words:
  - "Waiting for approval by another person";
  - "Approved";
  - "Inputs changed on {date}: needs a new version".
- The chargeback state for that period, in words.
- Counts read "{n} shown; more may exist".

**Version page.**

- **Steps** are shown in their fixed order as an equation row: "Direct 600,000 + Tag 250,000 + Usage 120,000 + Common 30,000 = Pool 1,000,000 KRW". The user sees at once that nothing is missing.
- Each step expands to its rule in words, for example "Lines whose cost-center field maps to an organisation" and "Spread by CPU time from approved VM usage statements". The denominator is spelled out: "Full capacity 1,000 vCPU-hours; unused capacity is borne by the service provider".
- **Inputs** show their source and freshness: "Billing data run {id}, current"; "Membership revision 12, current".
- **Approve** for the opener is visible but `aria-disabled`, with the reason beside it: "You opened this version. Another person must approve it."

**Run page.**

- **Progress** is a stepper in words: "Receiving weights (3 of 4 parts)", "Computed, not published", "Reviewed", "Published".
- **Holds** name the step, the reason and the next action. For example: "Usage step on hold: no approved VM usage statement for org-17 from 1 to 15 March. Approve the statement in VM history, then compute again."
- Unknown is never shown as 0 (usability rule 3).
- **Review table** (sealed chargeback runs only):
  - one row per organisation, with a column per step, the total, and the change from the currently published run;
  - residual rows apart, labelled "Borne by the service provider: unused capacity and rounding" and "Unattributed";
  - a footer equation that adds up to the pool amount.
  - Selections are keyed by target ID.
- **Publish** shows "You are publishing exactly what {reviewer} reviewed at {time} (total 1,000,000 KRW)". If the shares changed since the review, the action is blocked with "The run changed after review; review it again."
- **Use panel** shows which billing candidate or reconciliation run uses each share. **Withdraw** is blocked while a share is used, with the reason.
- **Stuck period.** When a published run is stale but its shares are still used, the page says: "Inputs changed on {date}. New uses are blocked. A replacement can be published after these uses are released." It lists the uses with their consumers.
- **Outcomes** are announced in a live region. A failed action stays visible and never reads as saved.

**Terms to add to the glossary** (screen step; AI drafts until native review):

| Concept | English proposal | Distinct from |
| --- | --- | --- |
| Step kinds | Direct attribution, Tag, Fixed ratio, Usage, Reservation, Common cost | — |
| Residual | Borne by the service provider (unused capacity and rounding) | Glossary "Unallocated amount" and "Calculation precision remainder" of the local preview (`product-glossary.md:38-39`), which are not assigned |
| `sealed` | Computed, not published | "Sealed" of intake artifacts (`:888`) |
| Stale | Inputs changed | Withdrawn |
| Purposes | Showback (information only), Simulation (what-if), Chargeback (basis for billing) | — |

# 8. Steps

Each step is one branch and one PR from `origin/main`, named `feat/HYB-203-step<N>`. Every step:

- keeps `gofmt -l`, `go vet ./...` and `go test -race -count=1 ./...` green, with the server suite alone under `-timeout 40m`, and the console tests for screen steps;
- keeps each file under 1,500 lines;
- records its review in `docs/features/HYB-203/review.md`;
- merges after its review passes and blocking findings are re-reviewed.

Module steps extend the `math/big.Rat` model and run a mutation pass summarised in `review.md`.

| Step | Content | Size | Review class | Depends on |
| --- | --- | --- | --- | --- |
| 1 | Floor-and-residual rule, explicit denominator, `:residual` always present, algorithm label (4.1) | ~900 | financial, public contract | — |
| 2 | Ordered steps in a version, per-step chunks, seal in fixed order, common key, invariants I1 to I6 (4.2) | ~1,400 | financial, public contract | 1 |
| 3 | Actors, version approval, two-person settlement, review digest, chargeback publish with `Supersedes`, withdraw reasons, pinned input references (4.4, 4.5 module part) | ~1,300 | financial, tenant | 2 |
| 4 | Extract `modules/shareuse` from costpool with costpool pins unchanged (4.6) | ~800 | financial, DBA | — |
| 5 | sharedpool share uses through `shareuse`, `Chargeback` recheck, blocks, stranded release (4.6) | ~900 | financial, DBA | 3, 4 |
| 6 | sharedpool `Op`, `Restore`, format pins, restore invariants (4.7) | ~1,200 | DBA | 5 |
| 7 | `modules/poolinputs` classification, boundaries, maps and selectors, holds, step amounts (4.3) | ~1,400 | financial, tenant | 2 |
| 8 | `modules/poolinputs` weights from statements, stated ratio and reservation, target intervals, chunk plan (4.3) | ~1,000 | financial | 7 |
| 9 | Server registry, settings, journal, workspace bound, ports, resumable builder (4.8) | ~1,400 | tenant, DBA, security, financial | 6, 8; HYB-199 8a merged |
| 10a | Rights and commands, trust-hold rows, seed grants (4.8) | ~1,300 | tenant, security, public contract, financial | 9; HYB-199 9a merged |
| 10b | Reads, review read, staleness judgement through ports (4.5, 4.8) | ~1,000 | tenant, public contract, financial | 10a |
| 11 | Reconcile `shared_pool` adapter and `pool_balance` uses (4.9) | ~700 | financial, tenant, public contract | 10b; HYB-199 8b merged |
| 12 (follow-up ticket) | Shared pool bindings, capture of `pool_share` lines, `charge_basis` uses, stale refusal, release hooks (4.9) | ~1,300 | financial, tenant, public contract, DBA | 10b; HYB-199 11 merged |
| 13a (follow-up ticket) | B03 live pools and version pages, approvals (7) | ~1,400 | `ui-designer`, tenant; tech-writer for copy | 10b |
| 13b (follow-up ticket) | Run page, review table, publish, use panel (7) | ~1,400 | `ui-designer`; tech-writer for copy | 13a |
| 14 | Independent QA and DBA verification | ~500 of records | QA, DBA (read-only, separate from author) | 11; the follow-up tickets verify 12, 13a and 13b on their own |

## 8.1 Step 1. Floor-and-residual rule (financial, public contract)

- **Allowed files:**
  - `modules/sharedpool/{types.go, registry.go, seal.go, read.go}`;
  - `modules/sharedpool/*_test.go`;
  - `modules/reconcile/pools_test.go` and `modules/reconcile/retention_test.go` (adapter compile only).
- **Acceptance:**
  - [ ] Every run uses `FloorResidualV1`, and every leftover unit is in `:residual`. A literal case worked by hand: 1,000 over weights 3 and 3 with capacity 7 and quantum 1 gives 428, 428 and a residual of 144 (142.857… of unused capacity plus two leftover units).
  - [ ] An empty `Denominator`, or a missing residual bearer, is `ErrInvalid`. `weights` normalises only when stated.
  - [ ] P1 to P4 hold over 300 fixed seeds, and HB-202 order and cut invariance is kept.
- **Verification:**
  - `go test -race -count=1 ./modules/sharedpool ./modules/reconcile`;
  - `go test -count=40 ./modules/sharedpool`.

## 8.2 Step 2. Ordered steps (financial, public contract)

- **Allowed files:**
  - `modules/sharedpool/{types.go, registry.go, seal.go, steps.go, read.go}`;
  - tests; `property_test.go` is split into `property_model_test.go` and `property_steps_test.go`.
- **Acceptance:**
  - [ ] Steps out of order, repeated kinds and amounts that do not add up are refused.
  - [ ] A hold in one step holds the run and names the step.
  - [ ] I1 to I6 hold in literal and property tests. `common` with `residual` gives no organisation anything, and `proportional_to_prior` uses the earlier shares.
  - [ ] The run digest is stable under shuffling and re-cutting (P5).

## 8.3 Step 3. Actors, approval, review and publication (financial, tenant)

- **Allowed files:** `modules/sharedpool/{types.go, registry.go, seal.go, approve.go, read.go}` and tests.
- **Acceptance:**
  - [ ] The same actor cannot approve a version they opened or a settlement they proposed. Neither the reviewer nor the publisher of a chargeback may be the version's opener or the run's starter (`self_approval`). A reviewer who publishes succeeds.
  - [ ] Publish refuses `run_unreviewed` and `review_stale`. `Supersedes` replaces exactly one same-period run atomically. Overlap without it is refused.
  - [ ] `showback` and `chargeback` runs refuse an unapproved version, while `simulation` runs are allowed (R16).

## 8.4 Step 4. Extract `shareuse` (financial, DBA)

- **Allowed files:** `modules/shareuse/*` (new) and `modules/costpool/uses.go`. costpool's format, journal and property tests are not edited.
- **Acceptance:**
  - [ ] Every existing costpool test and pin passes unchanged, including `format_test.go`, the journal tests and the property tests.
  - [ ] `shareuse` has separate judge and apply calls; costpool notes its op between them. `Use`, `Consumer`, `Stranded`, `Release`, `ErrShareInUse` and `ErrNotStranded` remain in costpool as aliases with the same JSON tags.
  - [ ] `shareuse` has its own literal and property tests for single use per key, all-or-none and the two-person stranded release.
- **Sequencing:** waits for any HYB-199 step in flight that touches `modules/costpool/uses.go` or `modules/costpool/op.go`.

## 8.5 Step 5. Share uses (financial, DBA)

- **Allowed files:** `modules/sharedpool/{uses.go, registry.go, read.go}` and tests.
- **Acceptance:**
  - [ ] A use is refused unless `Chargeback(period)` returns the run, which is published and not stale. A stale mark here is a caller-supplied fact; the server rechecks it in step 10b.
  - [ ] The step records its decision on whether a `pool_balance` use and a `charge_basis` use may share a key, with tests for the chosen rule.
  - [ ] A stale run's existing uses stay, new uses are refused, and a supersede is refused while those uses are active.
  - [ ] A replacement run cannot be used for a key already used. Withdraw and supersede are refused while a share is used.
  - [ ] P11 holds under the race detector with concurrent uses and publications.

## 8.6 Step 6. Journal and restore (DBA)

- **Allowed files:** `modules/sharedpool/{op.go, restore.go}`, `format_test.go` and journal property tests.
- **Acceptance:**
  - [ ] Every write is journaled before memory changes, and a failed append stops writes.
  - [ ] Restore recomputes seals and refuses a different digest. Every invariant of 4.7 is re-judged, and a violation is `ErrConfig`.
  - [ ] P13: a journal cut at every op and replayed gives the same views. A restart in the middle of staging resumes.

## 8.7 Steps 7 and 8. `poolinputs` (financial, tenant; 8 financial)

- **Allowed files:** `modules/poolinputs/*` (new).
- **Acceptance (step 7):**
  - [ ] Membership uses the pinned revision and the charge-start day.
  - [ ] `membership_split`, `currency_mismatch`, `cost_missing` and `amount_not_quantized` are reported.
  - [ ] P6 and P7 hold, and each port call carries the workspace it was given.
- **Acceptance (step 8):**
  - [ ] Usage weights cover exactly each target's interval, and a missing statement is not known.
  - [ ] P8 holds. Chunks carry source digests, and re-cutting does not change the seal.

## 8.8 Step 9. Server foundation (tenant, DBA, security, financial)

- **Allowed files:**
  - `apps/api/server/{sharedpool*.go}` (new);
  - `server.go`, `settings.go` (rows added).
- **Acceptance:**
  - [ ] The journal replays at start, and a broken journal refuses start with `ErrConfig`.
  - [ ] Ports are called only with the session workspace.
  - [ ] The builder resumes staging after a restart without duplicates.
- **Sequencing:** after HYB-199 8a, rebasing onto its rows in `server.go` and `settings.go`.

## 8.9 Steps 10a and 10b. Commands and reads (tenant, security, public contract, financial)

- **Allowed files:**
  - `modules/auth/types.go`, `modules/gate/types.go`;
  - `apps/api/server/{sharedpoolcmds.go, sharedpoolreads.go, trusthold.go, boundary.go}`;
  - command-count and OpenAPI pins.
- **Acceptance:**
  - [ ] Every command of 4.8, with each refusal code tested, including a byte-identical `not_found` for another workspace.
  - [ ] Two-person rules are rechecked at action time.
  - [ ] Staleness is judged through the ports at read, publish and use. A test changes each pinned input and expects `evidence_stale`.

## 8.10 Steps 11 and 12. Billing use (financial, tenant, public contract; 12 also DBA; 12 in a follow-up ticket)

- **Allowed files (step 11):** the pools adapter file created by HYB-199 8b and `reconcilejournal.go`.
- **Allowed files (step 12):** the capture files named in HYB-199 7.12, limited to the shared-pool branches.
- **Acceptance:**
  - [ ] Reconcile reports residuals apart.
  - [ ] A stale or replaced run is never captured.
  - [ ] Capture takes `charge_basis` uses for bound targets only.
  - [ ] Profile `off` refuses with `pool_share_billing_off`, never by silent omission.
  - [ ] Re-rating detects a changed `Chargeback` result.

## 8.11 Steps 13a and 13b. Screens (`ui-designer`; follow-up ticket)

- **Allowed files:**
  - `apps/console/src/modules/pricing/pages/allocation-policies/*`;
  - `apps/console/src/service/*` client additions;
  - `docs/ui/terminology/product-glossary.md` rows.
- **Acceptance:**
  - [ ] Every state of section 7 is rendered.
  - [ ] Blocked actions use `aria-disabled` with a reason, and unknown is never 0.
  - [ ] The equation rows add up.
  - [ ] `ui-designer` review passes. Owner screen acceptance is recorded as pending, never as done.

## 8.12 Step 14. Independent verification (QA, DBA)

- A read-only QA and a read-only DBA reviewer, separate from the author, verify:
  - acceptance 1 to 8 and 10; acceptance 9 for reconcile `pool_balance` uses only (`charge_basis` capture is verified by the follow-up ticket 'W-14 billing use of shared pool shares'); acceptance 11 for commands, rights and reads only (screens are verified by 'W-14 shared pool screens');
  - COM04, COM06 and GH03 at pool level;
  - the allocation side of GH06;
  - the journal and restore invariants on a synthetic installation.
- Results are recorded in `docs/features/HYB-203/verification.md`. GH06 contract terms stay NOT_RUN with SP-07 named.

## 8.13 Sequencing and parallelism

- Steps 1 to 3 and 7 and 8 touch only `modules/sharedpool` and `modules/poolinputs`, and may start now.
- Step 4 touches `modules/costpool/uses.go` and waits for any HYB-199 step in flight on `uses.go` or `op.go`.
- Step 9 waits for HYB-199 8a, and step 10a for HYB-199 9a (shared rights, gate, trust-hold and pins; pins move additively).
- Step 11 waits for HYB-199 8b.
- Step 12 waits for HYB-199 11, and so for the capture chain HYB-207 9b, HYB-209 8, HYB-205 8a and 8b, and HYB-215 6a and 6b.
- At most four agents are active including root, with one writer per file.

**Split proposal.**

- The steps add up to about 17,900 lines: about 13,800 in thirteen PRs of HYB-203, and about 4,100 in the follow-up tickets.
- Root default R17: HYB-203 keeps steps 1 to 11 and 14. Step 12 moves to "W-14 billing use of shared pool shares", and steps 13a and 13b to "W-14 shared pool screens". The coordinator creates both tickets. Their designs remain the sections of this document named in their steps.

# 9. Risks

| Risk | Effect | Handling |
| --- | --- | --- |
| Retiring largest remainder in sharedpool changes HB-202's reviewed arithmetic | Results differ from HB-202 tests | Sharedpool only; rating (`rate.go:68`) and commitment (`allocate.go:287`) keep `LargestRemainderV1`. Nothing persisted or called sharedpool (2.2). Expected values are rewritten by hand arithmetic. Financial review of step 1 |
| Floor rule leaves up to `n − 1` quanta per step with the MSP | MSP bears small amounts | Intended (R2); bounded by I5; shown as its own row |
| Precedence per line (R4) differs from the owner's meaning | Amounts move between steps | Q4; the classification is one pure function, so it changes in one place |
| Membership read on the charge-start day | A line near a move falls into the earlier pool | `membership_split` holds lines that cross; Q3 |
| One missing statement holds the whole run | Late usage data blocks chargeback | Visible hold with the next action; Q12 |
| Stale detection depends on three ports | A port failure could hide staleness | Port unavailable answers `dependency_unavailable`, never "current" |
| Uses after charge approval cannot be undone here | A retroactive change after issuance needs a correction | Residual; Q8; HYB-205 F1 |
| Approvals of candidates are not persisted (HB-221) while uses are | Stranded uses after restart | Two-person release (4.6) |
| Journal growth from staged chunks | Start-up time | Limits per run and workspace; measured in step 9 |
| Many dependencies for step 12 | Billing use comes late | Split option in 8.13 |

# 10. Covered elsewhere and deferred

| Item | Where | Status |
| --- | --- | --- |
| Group included quantity, discount, minimum (GH06 contract side) | SP-07 contract pools (`HYB-215/design.md:97`) | Not here; NOT_RUN |
| Shares as their own invoice lines | R12 | Not built; owner question |
| Billing use of published shares (step 12) | Follow-up ticket "W-14 billing use of shared pool shares" (R17) | Designed here |
| Screens (steps 13a, 13b) | Follow-up ticket "W-14 shared pool screens" (R17) | Designed here |
| A cost pool's shares as lines of a shared pool | — | Not built: a cost is in one pool kind |
| Reservation source | U1 | Stated weights |
| Patterns and wildcards in maps | R5 | Not built |
| Post-issuance corrections | HYB-205 F1 | Residual |

# 11. Residuals and owner questions

**Residuals (not done by HYB-203).**

- Contract-side GH06.
- Chargeback lines.
- A reservation source.
- Post-issuance corrections.
- Per-organisation visibility within a workspace.
- Billing use outside the sample boot workspace.
- SQL constraints (U3).
- Native-language review of screen terms.
- Operating systems other than macOS.

**Owner questions.**

| No. | Question | Default in force |
| --- | --- | --- |
| Q1 | What is the denominator: full capacity, the amount, or the weight sum? | Explicit per step; full capacity for usage and reservation; normalising only when stated (R1) |
| Q2 | Who receives the residual and each rounding unit? | Organisations get the floor; unused capacity and every unit go to the step's residual, `msp` by default, never an organisation (R2) |
| Q3 | What bounds a pool: the members of an allocation pool as source accounts, with organisations as bearers? | Yes, with the pinned revision and the charge-start day; crossing lines hold (R3, A1) |
| Q4 | Does the order mean precedence per line, or a waterfall of remainders? | Precedence per line (R4) |
| Q5 | Is common cost kept with the MSP or spread over organisations by default? | Kept as residual unless the version chooses `proportional_to_prior` (R6) |
| Q6 | Who may approve, publish and withdraw? | Three rights; two-person approval and chargeback publication; one-person withdrawal, refused while used (R10, R11) |
| Q7 | May chargeback shares become invoice lines? | No; fee basis, reconciliation and report only, behind `pool_share_billing` `off` (R12) |
| Q8 | How is a retroactive change after charge approval or issuance corrected? | Not here; uses stay and the issued document stands (R15) |
| Q9 | Confirm that group included quantity, discount and minimum belong to contract pools (SP-07), not allocation | Yes (R9) |
| Q10 | Where do reservation weights come from? | Stated in the approved version (R7) |
| Q11 | Which identifiers do targets use: organisations or accounts? | Organisations, matching vmhistory statements (A3) |
| Q12 | May a run proceed with a missing usage statement, the gap unattributed? | No; it holds (R7) |
| Q13 | May simulation runs use an unapproved version? | Yes; showback and chargeback may not (R16) |
| Q14 | May negative lines (credits) be netted inside a pool? | No; a negative line holds the version (`cost_negative`) |
| Q15 | May line costs finer than the quantum be pooled? | No; the quantum must be no coarser than the finest line precision (R8) |
| Q16 | Must publication be a third person, separate from the reviewer? | No; the reviewer may publish, and both differ from the opener and starter (R11) |

# 12. Review classes for the design review

This design changes billing amounts (rounding rule, ordered steps, classification, common cost, billing use), tenant boundaries (new registry, ports, reads), permissions (three rights, five two-person acts) and public contracts (module APIs, commands, reads, candidate members). Before step 1 it needs one independent read-only design review covering:

- **financial:** 4.1 to 4.5, 4.9 and the properties;
- **tenant and permission:** 4.4, 4.8 and 5;
- **public contract:** 4.8, 6 and 7;
- **DBA:** 4.6, 4.7 and the restore invariants.

One reviewer may cover all four classes. The screen proposals of section 7 also need a `ui-designer` reading before step 13a, not before step 1.

# 13. Verification of this document

Run on 2026-12-05 in `/private/tmp/hyb203d` on macOS (MacBook Pro):

| Check | Result |
| --- | --- |
| `git diff --check` (after the round 1 corrections) | PASS |
| Staged files are only `docs/features/HYB-203/design.md` and `docs/features/HYB-203/review.md` | PASS |
| Front matter present, `status: draft`, every `sources` path resolves from this folder | PASS (shell test of each path) |
| `python3 -m unittest discover -s tests/docs_format` | FAIL, not from this document: seven files under `docs/features/HYB-341/` on main carry `active`, `implemented` or `verified`; neither HYB-203 file is listed |

- Line references were read at main `2d14dc04` on 2026-12-05 on macOS (MacBook Pro). No code was run, and source inspection is not runtime verification.

# 14. Design review outcome

**Round 1** (independent read-only review covering financial, tenant and permission, public contract and DBA): APPROVE WITH CONDITIONS. C1 to C5 and findings F2 and F5 to F7 are folded in. The per-step conditions are recorded in [review.md](review.md).

| Finding | Resolution | Sections |
| --- | --- | --- |
| C1 signs and zero steps | Negative line holds `cost_negative`, no netting (Q14); a zero step is omitted | 4.2, 4.3, 4.8, P16, Q14 |
| C2 derived amount | `Spec.Amount` is the classified sum, a differing stated amount is `steps_do_not_add_up`; I7 and I8 added and re-checked on restore | 4.2, 4.3, 4.7, P15 |
| C3 precision | Normalize 12.4; quantum no coarser than the finest line precision, else `amount_not_quantized` (Q15) | R8, 4.3, Q15 |
| C4 number of people | Reviewer may publish; reviewer and publisher each differ from opener and starter (Q16) | 1 (6), R11, 4.4, 4.8, P12, 8.3, Q16 |
| C5 retirement scope | `LargestRemainderV1` retired in sharedpool only; `retention_test.go` in step 1 files | 1 (3), R2, 8.1, 9 |
| F2 step 4 seam | Judge and apply calls, costpool aliases, unchanged tests, waits on `uses.go` or `op.go` | 4.6, 8.4, 8.13 |
| F5 use conflicts | Step 5 decides `pool_balance` against `charge_basis`; stuck period on screen; stale blocks only new uses | 4.6, 7, 8.5 |
| F6 restore checks | Five restore checks added | 4.7 |
| F7 refusal rows | Mapping table of module outcomes to codes | 4.8 |
| Split | Step 12 and screens to follow-up tickets (R17) | R17, 8, 8.13, 10 |

These corrections were not re-reviewed by a separate reviewer before this record; a bounded re-review of them is the next review action if the coordinator requires it.
