---
type: Review
title: HYB-203 review and verification record
description: Records the independent design review of the HYB-203 design, round 1 approved with conditions C1 to C5 that are folded into the design together with the per-step conditions, and later the change review and verification of each step.
status: draft
ticket: HYB-203
updated: 2026-12-05
tags: [HYB-203, W-14, sharedpool]
sources:
  - resource: design.md
---

# HYB-203 review record

# Design review

Required before step 1, read-only and independent of the author, covering the classes in [design.md](design.md) section 12: financial, tenant and permission, public contract, and DBA.

# Design review outcome

**Round 1.** An independent read-only reviewer covered the financial, tenant and permission, public contract and DBA classes, reviewing revision `1877aa2e`. Outcome: **APPROVE WITH CONDITIONS**, as relayed by the coordinator on 2026-12-05. The author folded conditions C1 to C5 and findings F2 and F5 to F7 into [design.md](design.md); its section 14 maps each finding to the sections it changed. No separate reviewer has yet read the corrected revision.

| Condition | Content | Folded into |
| --- | --- | --- |
| C1 | A negative line holds `cost_negative`, with no netting (Q14); a zero step is omitted; `cost_negative` is in the finding list | 4.2, 4.3, 4.8 |
| C2 | `Spec.Amount` is the exact classified sum, and a differing stated amount is `steps_do_not_add_up`; I7 (target totals and bearer sums from the stored shares) and I8 (per-step line digest) are added and re-checked on restore | 4.2, 4.3, 4.7 |
| C3 | Normalize cost precision is 12.4; the quantum must be no coarser than the finest line precision, otherwise `amount_not_quantized` (Q15) | R8, 4.3 |
| C4 | The reviewer may publish; the reviewer and the publisher each differ from the opener and the starter, so a chargeback needs at least two people (Q16) | 1, R11, 4.4 |
| C5 | `LargestRemainderV1` is retired in sharedpool only, and rating and commitment keep it; `modules/reconcile/retention_test.go` is in the step 1 allowed files | 1, R2, 8.1, 9 |

**Per-step conditions** (to be checked by each step's change review):

| Step | Condition |
| --- | --- |
| 1 | Retirement only in sharedpool. The allowed files include `modules/reconcile/pools_test.go` and `retention_test.go`. The HB-202 expected values are rewritten by hand arithmetic (C5) |
| 2 | I1 to I8 hold, and zero steps are omitted. `Spec.Amount` is derived for classified versions (C1, C2) |
| 3 | Review and publication follow C4: at least two people, the reviewer may publish |
| 4 | `shareuse` has separate judge and apply calls. The costpool types `Use`, `Consumer`, `Stranded`, `Release`, `ErrShareInUse` and `ErrNotStranded` remain as aliases with the same JSON tags. The costpool format, journal and property tests are unchanged. The step waits for any HYB-199 step touching `uses.go` or `op.go` (F2) |
| 5 | Decide and test whether a `pool_balance` use and a `charge_basis` use may share a key. `evidence_stale` blocks only new uses (F5) |
| 6 | Restore checks: at most one published, non-withdrawn chargeback per (pool, period); each superseded run is named by exactly one `Supersedes` in the same period; staged chunk count equals declared count; review digest equals run digest; the run behind each use is not withdrawn; I7 and I8 (F6, C2) |
| 7 | `cost_negative` and `amount_not_quantized` by line precision; per-step line digest (C1, C2, C3) |
| 10a | The refusal mapping rows of 4.8: `ErrNotRecorded` gives `limit_exceeded` (nothing written), `ErrJournal` gives `dependency_unavailable` (outcome unknown), `review_stale` gives `evidence_stale`, `run_unreviewed` gives `prerequisite_failed`, and publishing or sealing a held run gives `invalid_stage` with the hold reason (F7) |
| 12, 13a, 13b | Moved to follow-up tickets, which the coordinator creates (root default R17). The screens show the stuck-period state (F5) |

| Round | Date | Reviewer role | Revision | Outcome |
| --- | --- | --- | --- | --- |
| 1 | 2026-12-05 | Independent read-only reviewer: financial, tenant, public contract, DBA | `1877aa2e` | APPROVE WITH CONDITIONS; corrections folded in, not yet re-read by a separate reviewer |

# Step records

Each step appends its own section here: the change, the verification commands with their results (PASS, FAIL or UNVERIFIED), the mutation summary for module steps, and the outcome of its change review and any bounded re-review.

## Step 1. Floor-and-residual rule (financial, public contract)

Author's verification on 2026-12-05, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2031`, branch `feat/HYB-203-step1` from main `94e5e8b5`. Design: [design.md](design.md) 4.1 and 8.1. The independent financial and public-contract change review is pending.

### Change

- `modules/sharedpool/types.go`: `Denominator` (`capacity`, `amount`, `weights`) on `Spec`; hold `attribution_mismatch`; residual reason `rounding`; `Algorithm` on `RunView` and `VersionRow`.
- `modules/sharedpool/registry.go`: `OpenPool` requires a known denominator and a residual bearer of `msp` or `unattributed` in every case. A capacity is required exactly for `capacity`. The denominator is part of the version print, and the version records `floor_residual_v1`.
- `modules/sharedpool/seal.go`: `Seal` judges `weight_not_known`, `zero_denominator`, `over_capacity` and `attribution_mismatch` in that order. It then calls `allocation.FloorResidualV1` with `:residual` always present (weight = unused capacity, or 0). It self-checks the algorithm, residual name, denominator and rounding component. The reason is `below_capacity` when capacity is unused, otherwise `rounding`. `LargestRemainderV1` is no longer called in sharedpool; rating and commitment are untouched.
- Tests:
  - HB-202 expectations rewritten by hand arithmetic in `run_test.go` and `stage_test.go`. For example, 1,000,000 over 60, 25, 10, 3 and 1 normalised gives 606060, 252525, 101010, 30303, 10101 and a residual of 1.
  - New `residual_test.go`.
  - The property model in `property_test.go`.
  - `modules/reconcile/pools_test.go` (spec fields; the normalised run now has six shares and a residual of 1). `retention_test.go` needed no change.

### Conditions

| Condition | How it is met |
| --- | --- |
| Literal I5 test at the bound (leftover of n−1 units) | `residual_test.go:33-41`: three equal weights and 2 units give a residual of 2 = n−1 with an exact residual of 0; four weights and 0.03 give 0.03 = (n−1) quanta. `:43-51`: four weights under capacity 5 give a residual of 4 against an exact 0.8, so the excess is 3.2 < n |
| P3 against a `math/big.Rat` model | `property_test.go:233-237` (`floorShare`), `:458-462`: every organisation share equals q·floor(A·w/(D·q)) and never exceeds its exact proportion. `:449-457`: I5 for every residual (0 ≤ residual − exact < n·q) |
| P9 against the model | `property_test.go:492-497`: when the organisation weights sum to 0, or the run was settled, no organisation receives anything and the residual is the whole amount. The common-cost key itself arrives in step 2; this is its step-1 form |
| Hand-worked design case | `residual_test.go:29-31`: 1,000 over 3 and 3 with capacity 7 gives 428, 428 and a residual of 144 |
| Retirement scope (C5) | Only `modules/sharedpool` changed. `modules/rating/rate.go:68` and `modules/commitment/allocate.go:287` still call `LargestRemainderV1` |

### Verification

| Check | Result |
| --- | --- |
| `gofmt -l modules/` | PASS (empty) |
| `go vet ./modules/sharedpool ./modules/reconcile ./modules/allocation` | PASS |
| `GOOS=linux GOARCH=386 go vet` on the same packages | PASS |
| `go build ./...` | PASS |
| `go test -race -count=1 ./modules/sharedpool ./modules/reconcile ./modules/allocation` | PASS |
| `go test -count=40 ./modules/sharedpool` | PASS |
| Property test: 300 fixed seeds × 180 steps | PASS. New minimums: `residual/rounding` 60, `hold/attribution_mismatch` 20, `leftover` 40, `p9` 30. `shuffled` lowered from 300 to 250, because `amount` versions now hold more runs; observed 297 |
| No comments; files under 1,500 lines (largest `property_test.go`, 950) | PASS (the package's own source scan; `wc -l`) |
| `git diff --check`; scope limited to the step 1 files and this record | PASS |

### Mutants

28 hand mutants of the changed code, each run against `go test ./modules/sharedpool ./modules/reconcile`. The script is kept outside the repository.

- **23 caught.** Among them:
  - any or no amount denominator;
  - no residual bearer required;
  - a capacity with other denominators;
  - the denominator left out of the print;
  - the largest-remainder label;
  - each denominator replaced by the weight sum;
  - each hold removed or weakened, including above and below the amount;
  - the residual present only below capacity, not marked, or always borne by the MSP;
  - either reason;
  - the leftover given to the first target;
  - unused capacity forced to zero;
  - the algorithm missing from either read;
  - the denominator shown as the weight sum.
- **1 does not compile** (a duplicate field); it is not counted.
- **4 not caught**, all defensive self-checks that cannot fail with a correct `FloorResidualV1` and the holds before it:
  - the algorithm name;
  - the residual name;
  - the denominator echo;
  - a negative unused capacity, which the `over_capacity` and `attribution_mismatch` holds already exclude.

  As in HB-202, no test produces a failed self-check.

## Design re-review outcome

Bounded re-review of 1877aa2e..36b907c1: PASS after RC1. C1, C2 and C5, F2, F5, F6, F7 and the root decisions on C3 (quantum no coarser than the finest line), C4 (the reviewer may publish; at least two people) and R17 (step 12 and the screen steps move to follow-up tickets) are applied consistently. RC1, the step 14 verification scope, was applied by root with the reviewer's exact text. Optional note for step 7: measure a line's precision by its value, ignoring trailing zeros.

## Step 1 review outcome

Independent financial and public-contract review of a8d03b26: APPROVE, no pre-merge change. The denominator per mode, the hold order (weight unknown, `zero_denominator`, `over_capacity`, `attribution_mismatch`), the always-present `:residual` and the `FloorResidualV1` self-check are correct, and I3 to I5 hold. `amount` and `weights` match R1; `attribution_mismatch` is the conservative R1 behaviour. Lowering the shuffled re-run minimum from 300 to 250 is accepted: the seeds are fixed, 297 is observed, and the floor is a reach guard that the new rule legitimately moves. The four survivors are equivalent defensive self-checks. The P9 surrogate is confirmed for step 1. Behaviour changes: a sealed run always lists a `:residual` share, possibly 0, and `ResidualReason` is never empty after a computed seal; the reconcile adapter treats a zero residual share as a residual row.

Conditions:

1. Step 2: per-step residuals are `:residual:<kind>`, the single `:residual` stays only for versions without steps; real P9 (no organisation receives any common amount under `common` to residual); the hold order per step with a literal I5 bound test per step kind; the always-present residual and the algorithm label are part of the run digest.
2. Step 3: the two-person settlement either requires the spec's residual bearer or records a different bearer as an explicit approved deviation.

## Step 2. Ordered steps (financial, public contract)

Author's verification on 2026-12-05, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2032`, branch `feat/HYB-203-step2` from main `5b2ed0f5`. Design: [design.md](design.md) 4.2 and 8.2. The independent financial and public-contract change review is pending.

### Change

- `modules/sharedpool/types.go`:
  - `StepKind` in the fixed order `direct`, `tag`, `ratio`, `usage`, `reservation`, `common`;
  - `CommonKey` (`residual`, `proportional_to_prior`), `Step`, and `Spec.Steps`;
  - `StepChunks` and `RunSpec.Steps`;
  - `ErrStepsDoNotAddUp`, which wraps `ErrInvalid` with the text `steps_do_not_add_up`;
  - `Share.Step`;
  - `Total` and `TotalPage`;
  - `StepView`, plus `RunView.Digest`, `HoldStep` and `Steps`;
  - the residual reasons `common_cost` and `per_step`.
- `modules/sharedpool/steps.go` (new):
  - version step validation;
  - run shape checks;
  - the multi-step seal;
  - per-target totals with the I7 self-check;
  - the run digest;
  - `Share.Key`, the share cursor `<rank>:<target>`.
- `modules/sharedpool/registry.go`:
  - `OpenPool` takes either the HB-202 single basis or `Steps`. The kept steps are part of the version print.
  - `StartRun` takes a per-step chunk count and must match the version's kept steps.
  - `StageStep` stages a chunk for one step. A target may appear once per step and in several steps, always with the same bearer.
- `modules/sharedpool/seal.go`:
  - The judgement and allocation of one basis moved into `allocate`, which both paths share.
  - `store` sums every residual and stores the totals.
  - A single-basis run also gets a digest.
  - `Settle` applies only to versions without steps.
- `modules/sharedpool/read.go`:
  - `Run` shows the digest, the held step and a row per step.
  - `Shares` pages by `Share.Key`.
  - `Totals` is new, and `StepChunk` reads a step's chunk.
- Tests:
  - new `steps_test.go`;
  - `property_test.go` renamed to `property_model_test.go` (one `RunSpec` comparison changed);
  - new `property_steps_test.go`;
  - `helpers_test.go` (step-aware share text, cursor and dump);
  - `stage_test.go` (the source scan now counts five files).
- `modules/reconcile` is unchanged and passes.

### Conditions

| Condition | How it is met |
| --- | --- |
| Per-step residual `:residual:<kind>`, single `:residual` only without steps | `steps.go:20-25` (`residualOf`); `seal.go:164` (each step's `FloorResidualV1` names its own residual); `steps.go:196-201` (`common` under `residual`). Literal: `steps_test.go:127-147`. Model: `property_steps_test.go:170-230`. Single-basis runs keep `:residual` (`residual_test.go` unchanged and passing) |
| Real P9 | `steps.go:196-201`: under `residual` the whole `common` amount is `:residual:common` and no target is allocated. Literal: `steps_test.go:191-203` (organisations keep exactly their direct shares). Model: `property_steps_test.go:413-416` checks no organisation share in `common` and a residual equal to the step amount, reached 289 times against a floor of 200 |
| `proportional_to_prior` uses the earlier shares | `steps.go:204-209` (weights are each organisation's sum of earlier shares) and `:222` (only `organization` bearers count). `steps_test.go:204-212`: 33, 66 and a residual of 1 from earlier shares of 100 and 200, with the MSP's 300 excluded. `:213-222`: without an earlier organisation share, the run holds `zero_denominator` in `common` |
| Hold order per step; a hold holds the run and names the step | `seal.go:124-160` keeps `weight_not_known`, `zero_denominator`, `over_capacity`, `attribution_mismatch` within a step. `steps.go:188-217` judges the steps in the fixed order and stores `holdStep`. `steps_test.go:224-259`: five cases, including an earlier step judged before a later one. Model: every hold and its step match (`property_steps_test.go:301-308`) |
| Literal I5 bound test per step kind | `steps_test.go:261-316`: for each of the five weighed kinds and `common` under `proportional_to_prior`, three equal targets over 2 units give a residual of 2 = n−1 with an exact residual of 0, below n·q, and no organisation unit. For `common` under `residual`, n = 0 and the residual equals the step amount. Model: `property_steps_test.go:402-412` checks I5 for every step, with the n−1 bound reached 556 times (floor 300) |
| Digest includes the residual and the algorithm label | `steps.go:293-315`: SHA-256 over the length-prefixed listing of the algorithm, version print, step order, each step's residual name, sorted targets and weights, and every share, including each residual. `steps_test.go:177-188` shows that changing the label or the residual amount changes the digest. `steps_test.go:155-158`: single-basis runs have one too |
| P5 | `steps_test.go:159-176` (re-cut and reordered chunks give the same digest; other weights give another). Model: `property_steps_test.go:316-323`, which re-stages every sealed case with fresh shuffles and cuts (1,013 cases, floor 800) |
| P3 and P9 against a `big.Rat` model | `property_steps_test.go:170-230` (`modelSteps`, exact floor per target and step) and `:341-389`: every share equals the model (`:357`), and every share is at most its exact proportion and within q of it (I4/P3, reached 6,175 times) |
| C1: zero steps omitted | `steps.go:65-67` drops a zero step from the version spec and print; `:77-79` refuses a version with no step left. `steps_test.go:88-95`. Negative amounts are refused by the number parser (`registry.go:138`) |
| C2: `steps_do_not_add_up`; I7 | `steps.go:74-76`; `steps_test.go:64-65,83-85`. I7: `steps.go:252-291` builds the per-target totals from the same stored shares and checks them against the per-bearer sums (`seal.go:75`). `steps_test.go:143-147`, and the model at `property_steps_test.go:422-437` |
| I1, I2, I3, I6 | `property_steps_test.go:360-362,391-399,430-437`; `seal.go:201` (per-step sum self-check) and `store` (pool total) |

**Deferred to step 7, where `Classify` arrives:**

- I8, the per-step line digest;
- `cost_negative`;
- the derivation of `Spec.Amount` from classified lines;
- the rule that a version without `Steps` serves only `simulation` runs. Enforcing it now would break every HB-202 caller and the reconcile adapter.

In step 2, step amounts are stated, and the only C2 check is that they add up to `Spec.Amount`.

**Re-judging on restore** belongs to step 6.

**Settlement of a step-level `zero_denominator`** is not offered. It belongs to step 3, which reworks settlement.

**I5's n.** I5 counts every non-residual target of the step as n, not only organisation targets, because the floor applies to MSP- and unattributed-borne targets too. This is the bound the allocator actually guarantees.

### Verification

| Check | Result |
| --- | --- |
| `gofmt -l modules/` | PASS (empty) |
| `go vet ./modules/sharedpool ./modules/reconcile ./modules/allocation` | PASS |
| `GOOS=linux GOARCH=386 go vet` on the same packages | PASS |
| `go build ./...` | PASS |
| `go test -race -count=1 ./modules/sharedpool ./modules/reconcile ./modules/allocation` | PASS |
| `go test -count=20 ./modules/sharedpool` | PASS |
| HB-202 property model, 300 seeds × 180 steps | PASS, unchanged minimums |
| Step property model, 300 fixed seeds × 6 versions | PASS. Minimums: `sealed` 800, `p5` 800, `p3/leftover` 3000, `p9` 200, `prior` 180, `i5/bound` 300; per hold 100 to 200; each step kind 400; a hold in `common` 10 |
| No comments; files under 1,500 lines (largest `property_model_test.go`, 950) | PASS (the source scan; `wc -l`) |
| `git diff --check`; scope limited to the 8.2 files and this record | PASS |

### Mutants

57 hand mutants of the changed code, each run against `go test ./modules/sharedpool ./modules/reconcile`. The script is kept outside the repository.

- **3 removed as equivalent.** The code they changed was deleted:
  - the six-step count is implied by the strict order;
  - the negative-amount sign check repeats the parser's refusal;
  - the prior-weight residual exclusion repeats the organisation-bearer test.
- **6 did not compile** in their first form. Rewritten mutants for each are caught.
- **Further tests added for survivors:** for 4 survivors, tests now kill them:
  - an extra run step;
  - a bearer change across steps;
  - the kind left out of the print;
  - a single-basis run without a digest.
- **49 caught in the final count.** Among them:
  - order, repeats and adding up;
  - the error identity;
  - zero-step omission;
  - every shape check;
  - each hold and the held step;
  - the common key, its bearer and the prior weights;
  - a single residual name;
  - the algorithm, residual and order in the digest;
  - the share cursor;
  - the declared count;
  - totals before publication.
- **5 not caught.** Four are defensive self-checks that cannot fail with a correct `FloorResidualV1` and staging rules:
  - the totals' bearer consistency (staging already enforces it);
  - the class count;
  - the class comparison;
  - the per-step sum.

  The fifth, the key left out of the version print, is equivalent: the `common` denominator is fixed by the key, and the denominator is in the print. No test produces a failed self-check.

## Step 2 review outcome

Independent financial and public-contract review of the step 2 wip commit: **APPROVE WITH CONDITIONS**.

- **Coherence.** The reviewer verified that the worktree is coherent. The interrupted interactive checkout during the author's mutation work left no trace.
- **I5 deviation confirmed.** `n` counts the non-residual targets of the step. design.md 4.2 I5 now says so.
- **Digest.** The run digest excludes the run ID and purpose. Step 3 binds the (run ID, digest) pair.
- **Survivors.** All five surviving mutants are equivalent.
- **Public contract added in step 2:**
  - `StageStep` and `RunSpec.Steps`;
  - `Totals`, `StepChunk`, and `RunView.Steps`, `HoldStep` and `Digest`;
  - `Shares` paging by `<rank>:<target>`.
- **P1, applied before merge.** `steps_test.go` `TestSharesPageAcrossStepsOneAtATime` publishes a three-step run and pages `Shares` with limit 1. Each page passes the returned `Key()` as the next `after`. The concatenated pages equal the stored shares exactly, with no skip and no duplicate, across both step boundaries and the `:residual:usage` and `:residual:common` rows.

Conditions for step 3:

1. S1: the review records (run ID, digest), and publish compares both, answering `review_stale` on mismatch.
2. S2: until step 7 derives the amounts, a version with stated `Steps` amounts may serve only `simulation` runs. Approving or publishing `showback` or `chargeback` from it is refused with `prerequisite_failed`.
3. S3: two-person settlement covers step versions for a `zero_denominator` in any step, including `common`, using that step's own residual bearer.
4. S4: self-approval follows design C4, and the review view shows the hold step and the digest.

Optional for step 3: refuse `proportional_to_prior` at open when no earlier non-zero step exists.

## Step 3. Actors, approval, review and publication (financial, tenant)

Author's verification on 2026-12-05, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2033`, branch `feat/HYB-203-step3` from main `404c626a`. Design: [design.md](design.md) 4.4, the module part of 4.5, and 8.3. The independent financial and tenant change review is pending.

### Change

- **Actors on every write.**
  - `OpenPool`, `StartRun`, `StageChunk`, `StageStep`, `Seal`, `ProposeSettle`, `ApproveSettle`, `Review` and `Withdraw` take an `actor`. `Publish` takes it as `Approval.Approver`.
  - The opener, version approver, starter, proposer, settlement approver, reviewer, publisher and withdrawer are recorded and shown.
  - Repeating `OpenPool` or `StartRun` by another actor is `ErrConflict`.
- **Reasons.** New reasons wrap `ErrRejected`: `self_approval`, `prerequisite_failed`, `run_unreviewed`, `review_stale`, `chargeback_overlap`, `share_in_use`. `Withdraw` takes the reasons `entered_in_error` and `operator`. `superseded` is written only by `Publish`.
- **Pinned input references (module part of 4.5).**
  - `Spec.Inputs` holds opaque identifiers (count key, normalize run, manifest, relationships revision, pool target) and is part of the version print.
  - `RunSpec.Statements` holds the usage statement IDs. They are stored sorted, are unique, are bounded by the target limit, and are part of the run identity.
  - Staleness is judged by the server in step 10b.
- **Settlement.** `Settle` is removed. It is replaced by `ProposeSettle(Settlement{Step, Bearer, Reference, Deviation})` and `ApproveSettle`.
- **Review.** `Review` records the review. `ReviewView` is an internal paged read showing the shares, the digest, the hold step, the settlements, the review, the current same-period chargeback and the per-target differences from it.
- **Publication.** `Publish` checks the chargeback rules and performs a supersede.
- **Version approval.** `ApproveVersion` is new.
- **Seal code moved.** The step-2 seal now lives in `seal.go` as `judge`, which also applies the approved settlements step by step. It replaces `sealSteps` in `steps.go`.
- **Tests and test adapter.**
  - New `approve_test.go`.
  - The property model in `property_model_test.go` gained version approval, the two-person settlement, review, the C4 and S1 checks, overlap and supersede.
  - `property_steps_test.go` now settles zero denominators in any step and re-checks P5 after settlement.
  - Existing tests were moved to the new signatures.
  - `modules/reconcile/pools_test.go` (the test adapter named in design 6) changed only its call signatures.

**Scope deviation.** `steps.go` is not in the 8.3 list. It changed in three places, each required by a step-3 condition:

- `sealSteps` was removed, because the seal moved to `seal.go` for S3.
- `RunSpec.same` compares the pinned statements.
- `openSteps` takes the optional refusal of `proportional_to_prior`.

### Conditions

| Condition | How it is met |
| --- | --- |
| Version approval (two people), R16 | `approve.go:3-27`: the opener cannot approve (`self_approval`), a second approver is a conflict, and a repeat is idempotent. `registry.go:267` with `:376-378`: `showback` and `chargeback` runs need an approved version (`prerequisite_failed`). `simulation` runs are free. Tests: `approve_test.go:16-73` |
| S1 | `approve.go:98-119`: `Review` records (run ID, digest, reviewer). `approve.go:150-155`: publish answers `run_unreviewed` without a review. It answers `review_stale` when the review names another run, the approval's digest differs, or the run's digest moved. Tests: `approve_test.go:109-169`, including tampered review-run and moved-digest cases. Model: `publish/review_stale` and `run_unreviewed` floors |
| S2 | `approve.go:21-23`: a version with stated `Steps` is not approved (`prerequisite_failed`). `registry.go:376-378` (`serves`): such a version serves `simulation` only, even if an approval were present. This is checked at `StartRun` (`registry.go:267`) and `Publish` (`approve.go:141`). Tests: `approve_test.go:56-72`. **Reading for versions without steps:** they keep their behaviour except for R16 (design 4.4 and R16 require an approved version for `showback` and `chargeback`). This is recorded as a design deviation in the step 3 review outcome (P2) |
| S3 | `approve.go:38-96`, `seal.go:179-194,221-226`: a settlement names the held step (`""` for single basis). It is accepted only on a `zero_denominator` hold in that step, including `common`. The bearer must be the step's own residual bearer, or `Deviation: true` must state a different one, explicitly; the approver confirms it. The approver must not be the proposer (`self_approval`). After approval, the run is judged again, so a later step can hold and be settled in turn. Tests: `approve_test.go:232-280`, `steps_test.go:212-224` (`common`), `run_test.go:62-117`. Model: `property_steps_test.go` settles zero denominators in every step kind (deviation reached 44 times), and P5 holds after settlement |
| S4 (C4) | `approve.go:110-112`: the reviewer is neither the opener nor the starter. `approve.go:147-149`: the chargeback publisher is neither the opener nor the starter. The reviewer may publish (`approve_test.go:162-164`). `ReviewView` shows the hold step and the digest (`read.go:215-252`) |
| Supersede | `approve.go:156-184`. Every overlapping published chargeback must be exactly the named run (version and run) of the same period, otherwise the answer is `chargeback_overlap`. A named run that is not found is refused. A named run with an active use is refused `share_in_use`. The replaced run is withdrawn as `superseded`, with `SupersededBy` and the withdrawer, in the same write. `Withdraw` is refused `share_in_use` while a use is active (`approve.go:211-213`). The use counter `run.active` stays 0 until step 5 maintains it; tests set it directly. Tests: `approve_test.go:171-230` |
| Optional: prior key needs an earlier non-zero step | `steps.go:49`; `steps_test.go:72` |

### Verification

| Check | Result |
| --- | --- |
| `gofmt -l modules/` | PASS (empty) |
| `go vet ./modules/sharedpool ./modules/reconcile` | PASS |
| `GOOS=linux GOARCH=386 go vet` on the same packages | PASS |
| `go build ./...` | PASS |
| `go test -race -count=1 ./modules/sharedpool/... ./modules/reconcile/...` | PASS |
| `go test -count=20 ./modules/sharedpool` | PASS |
| History model, 300 seeds × 180 steps | PASS. New floors: `approve/ok` 100, `review/ok` 100, each new refusal 15, `chargeback_overlap` 3, `superseded` 1, `propose/ok` 10, `settle/self_approval` 4. These lowered floors reflect the two-person and R16 gates: `shuffled` 250→180, `published/showback` 60→40, `published/simulation` 60→50, `residual/rounding` 60→40, `recorded_alternative` 15→3, `settle/ok` 30→15, `leftover` 40→30. Supersede is exercised mainly by the literal tests |
| Step model, 300 seeds × 6 versions | PASS. `hold/zero_denominator` lowered from 120 to 30 and `hold/step/common` from 10 to 5, because most zero denominators are now settled. New floors: `settled/<kind>` 15, `settled/common` 10, `settled/deviation` 30 |
| No comments; files under 1,500 lines (largest `property_model_test.go`, 1,140) | PASS |
| `git diff --check`; scope check | PASS; the scope deviation is recorded above |

### Mutants

59 hand mutants of the step-3 code, each run against `go test ./modules/sharedpool ./modules/reconcile`. The script is kept outside the repository.

- **53 caught on the first pass.**
- **2 did not compile**: the inputs check and the pending view. Rewritten forms of both are caught.
- **4 not caught, then killed by added tests:**
  - S2 on a forced-approved stated-steps version;
  - the weight sum of a settled single-basis run;
  - the current chargeback of another period in `ReviewView`;
  - targets only in the current run in the differences.
- **Final: all 59 caught.**

`run.active` is maintained from step 5. Its checks are killed here only by tests that set it directly.

## Step 3 review outcome

Independent financial and tenant review of `1bacdf56`: **CHANGES REQUIRED**. P1 and P2 are applied in the amended commit.

- **P1, role separation.**
  - Each newly stored chunk records its sender as a stager (`registry.go:353`).
  - A run's opener, starter, stagers and the proposers of its approved settlements may not review it, nor publish it as a chargeback. Both answer `self_approval` (`approve.go:187-197`, used at `:110` and `:147`).
  - A repeated chunk writes nothing, so its sender is not recorded as a stager. The settlement approver may still review and publish.
  - Literal tests: `approve_test.go:281-322`.
  - Property P12: the history model stages as `starter`, `stager` or `reviewer`, and reviews or publishes as `stager` or `proposer`. It reaches `p12/stager-reviews` 37 times and `p12/stager-publishes` 46 times, against floors of 25 (`property_model_test.go:312-321,793,841,853`).
  - Four further hand mutants are all caught: stagers not recorded, stagers not refused, proposers not refused, and a stager recorded as the starter.
- **P2, recorded design deviation.** Versions without `Steps` may serve showback and chargeback once approved; until step 7 these carry caller-stated amounts and weights. design.md 4.2 is amended to match.
- **F3.** The `Deviation` settlement is correct: the bearer is always `msp` or `unattributed`.
- **F4.** Supersede is atomic.
- **F6.** The lowered floors are accepted. `settle/ok` moved from 15 to 12 because the stager actors shift the random stream. The supersede and in-use floors are raised in step 5.
- **F7.** The scope deviations are accepted: `judge` moved to `seal.go`, and the reconcile test signatures changed.

Conditions:

1. **Step 4:**
   - judge and apply are separate calls;
   - the costpool aliases keep the same JSON tags;
   - costpool's format, journal and property tests are unchanged and pass;
   - the step waits for any HYB-199 step that touches `uses.go` or `op.go`.
2. **Step 5:**
   - `active` is maintained by `shareuse` uses, and is released only by consumer events or a two-person stranded release;
   - raise the floors;
   - prove, with real uses, that withdraw and supersede are refused while a share is in use;
   - decide `pool_balance` against `charge_basis` per key;
   - a use requires that `Chargeback(period)` returns this run, published and not stale; staleness is a fact the caller states.
3. **S6, the step 6 journal:**
   - record the stagers, the review (run, digest, reviewer), the settlements with their deviation flag, and the supersede links;
   - restore re-checks every role separation, including stagers.
4. **S7, steps 9 and 10a:** until step 7 classification exists, the server does one of two things for versions without steps:
   - it does not offer chargeback publication for them; or
   - it marks them, in the command and on the screen, as operator-stated amounts.

   This is an owner decision. The root default is not to offer it.
