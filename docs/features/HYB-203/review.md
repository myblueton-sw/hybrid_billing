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

## Step 4. Extract `shareuse` (financial, DBA)

Author's verification on 2026-12-05, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2034`, branch `feat/HYB-203-step4` from main `bcad401b`. Design: [design.md](design.md) 4.6 and 8.4. No HYB-199 step on `modules/costpool/uses.go` or `op.go` was in progress. The independent financial and DBA change review is pending.

### Change

- **New `modules/shareuse`.** It has no journal, no clock, no lock and no identifier rules of its own.
  - `types.go`: `Kind` with `ChargeBasis`, `CostOfSale` and `PoolBalance`; `Consumer`, `Use`, `Stranded` and `Release`; the reasons `consumer_event` and `consumer_missing`; `Key` and `KeyOf`; the errors `ErrShareInUse` (`share_in_use`), `ErrNotStranded` (`invalid_stage`) and `ErrSelfApproval` (`self_approval`), all wrapping `ErrRejected`, plus `ErrInvalid`, `ErrNotFound` and `ErrConflict`.
  - `book.go`: `Book[K]` holds the keys, the consumers' uses and the release proposals, with the key function. Each write is a judge call that changes nothing and an apply call that cannot fail: `JudgeUse`/`ApplyUse`, `JudgeRelease`/`ApplyRelease`, `JudgePropose`/`ApplyPropose`, `JudgeCancel`/`ApplyCancel` and `JudgeApprove`/`ApplyApprove`. `Repeat`, `At` and `Of` are reads. `Audit` checks the book's own structure.
  - `JudgeUse` also refuses a take that is empty, spans consumers, pools, versions or periods, or is not in strict target order (`ErrInvalid`), and a consumer that already holds uses (`ErrConflict`). costpool never reaches these refusals, because it checks first.
- **costpool.**
  - `uses.go`: the public types, kinds, `ConsumerMissing`, `ErrShareInUse` and `ErrNotStranded` are aliases of the `shareuse` ones. Each write runs judge, `note`, apply in one function under the registry lock. `inUse`, `Uses`, `UseOf` and `auditUses` read through the book.
  - `types.go`: `ErrRejected` is `shareuse.ErrRejected`, with the same text, so `share_in_use` and `invalid_stage` still wrap costpool's `ErrRejected`.
  - `op.go`: `ConsumerEvent` is `shareuse.ConsumerEvent`, with the same value. `Op` is unchanged.
- **Deviation: costpool keeps its storage struct.** The unchanged costpool tests reach `book.keys`, `book.consumers`, `book.proposals`, `shareKey{target: ...}`, `keyOf` and `Registry.uses` directly (`uses_test.go:240-338`, `helpers_test.go:323-335`). So costpool keeps `book` and `shareKey`, and `book.shares()` passes the same maps to `shareuse.Book[shareKey]` with `keyOf` (`uses.go:32-54`). All logic over those maps is in `shareuse`. This is why `Book` takes its key type as a parameter. Sharedpool can use `shareuse.New(shareuse.KeyOf)` in step 5.
- **Refusal mapping.** `refused` (`uses.go:56-63`) maps `shareuse`'s `ErrNotFound`, `ErrConflict` and `ErrSelfApproval` to costpool's own errors. `ErrRejected`, `share_in_use` and `invalid_stage` are the same values. A `shareuse.ErrInvalid` would mean costpool built a malformed take, so it maps to `ErrSelfCheck`.
- Sharedpool does not use `shareuse` yet (step 5).

### Conditions

| Condition | How it is met |
| --- | --- |
| Separate judge and apply; costpool notes in between under its lock | `shareuse/book.go:31-57,70-143`. costpool: `UseShares` `uses.go:136-143`, `ReleaseShares` `:165-172`, `ProposeRelease` `:194-201`, `CancelRelease` `:214-221`, `ApproveRelease` `:234-240`. Each holds the registry lock from `r.enter()` to `r.leave()` |
| Aliases with the same JSON tags | `uses.go:12-30`. The tags are in `shareuse/types.go:37-40,54-57`, pinned by `book_test.go:71-86`. costpool's `format_test.go` passes unchanged |
| costpool format, journal and property tests unchanged and passing | `git diff --stat origin/main -- 'modules/costpool/*_test.go'` is empty. `go test -race ./modules/costpool/` passes. The source scan still counts 10 costpool source files |
| Bearer and current-version checks, `counting` and `inUse` stay in costpool | `uses.go:69-80` (`inUse`), `:123-131` (current version, `counting`, bearer), `:147-154` (`counting`), and the version facts of `auditUses` at `:281-302` |
| Each module keeps its own journal | `shareuse` has no `Op` and no recorder. Only costpool's `note` writes |
| Sharedpool does not use `shareuse` | No import in `modules/sharedpool` |
| `shareuse` literal and property tests | Literal: `book_test.go:104` (one use per key), `:124` (all or none), `:138` (take form), `:159` (repeats), `:180` (consumer event), `:208` (two-person stranded release), `:240` (cancel), `:263` (copies), `:282` (audit). Property: `book_property_test.go:78` |

### Verification

| Check | Result |
| --- | --- |
| `gofmt -l modules/shareuse modules/costpool` | PASS (empty) |
| `go vet` on shareuse, costpool, sharedpool and reconcile | PASS |
| `GOOS=linux GOARCH=386 go vet` on the same packages | PASS |
| `go build ./...` | PASS |
| `go test -race -count=1` on shareuse, costpool, sharedpool and reconcile | PASS |
| `shareuse` model, 300 seeds × 40 steps, against a model of keys, takes and proposals, with a failed note one time in six | PASS. After every step the audit passes and the book equals the model. Reached: `use` 1929, `share_in_use` 529, `not_noted` 441, `repeat` 577, `repeat/conflict` 531, `release` 1107, `propose` 625, `propose/repeat` 67, `cancel` 95, `approve` 141, `self_approval` 65, `invalid_stage` 358. Floors are asserted for each |
| No comments; files under 1,500 lines (largest `book_test.go`, 331) | PASS |
| `git diff --check`; scope check | PASS. Changed: `modules/shareuse/*` (new), `modules/costpool/{uses.go, op.go, types.go}` and this file |

### Mutants

The script is kept outside the repository. A mutant that does not compile is rewritten (for example `&& false`) and run again.

**costpool rerun.** 74 mutants of the HYB-199 step 5 list, at the code's new place in `costpool/uses.go` or `shareuse`, plus the new refusal mapping and `ErrRejected` identity. Each was run against `go test ./modules/costpool/` only.

- First pass: 54 caught, 15 did not compile, 5 not caught.
- The 15 rewrites: 13 caught, 2 not caught.
- **Final: 68 caught and 6 not caught.**
  - **Targets on a balance**: not caught at first, because `JudgeUse` refused the duplicate take with `ErrInvalid`, which costpool returned as `ErrInvalid`. The fix maps that refusal to `ErrSelfCheck`, and the mutant is now caught.
  - **Not caught on main `bcad401b` either**, rechecked there: the copy of the caller's targets; the audit's unknown-share check (`bearer == ""`); the audit's target order (`<=` removed); the audit's repeat (`<=` to `<`). They are not regressions. The two book-audit checks are caught by `shareuse`'s own tests.
  - **Equivalent:**
    - unknown target (`!found` dropped): an unknown target has no bearer, so a non-balance use is still refused, and a balance takes only the version's targets;
    - `shareuse.ErrInvalid` not mapped: unreachable unless costpool builds a malformed take.
  - The earlier HYB-199 runs may have counted mutants that did not compile as killed. This rerun counts them only after a rewrite.

**`shareuse` own.** 68 mutants run against `go test ./modules/shareuse/` only: the book parts of the rerun list, each `JudgeUse` form check, keys, kinds, error wrapping and names, reasons, JSON tags, reads and repeats.

- 67 caught (2 after a rewrite).
- One is equivalent: the audit's repeat (`<=` to `<`). Two uses of one target share a key, so the key check already fails.

## Step 4 review outcome

Independent financial and DBA review of 51549ee0: APPROVE, no pre-merge change. Costpool journal and format bytes are unchanged: `Op` is unchanged, `Consumer` and `Stranded` are aliases with identical tags, and no costpool test changed. Every costpool use write keeps judge, note, apply under its lock, and the book is attached only after the note. Sharing the `ErrRejected` sentinel carries no data across tenants. Mapping `shareuse.ErrInvalid` to `ErrSelfCheck` is fail-closed and unreachable. Keeping costpool's storage struct behind `shareuse.Book[shareKey]` is accepted. The four survivors that also survive on main need no costpool test in this step; two now live in `shareuse.Audit` and are killed there, and tests for the target copy and the audit unknown-share check are added in the next costpool-touching step (HYB-199 8a or a costpool hardening ticket).

Conditions for step 5:

1. Sharedpool uses `shareuse.Book` under its own lock with the same order (repeat, version, chargeback and bearer checks, `JudgeUse`, then from step 6 the note, then `ApplyUse`); `run.active` is derived from or kept in step with the book, never maintained separately.
2. One book per registry and workspace, never shared; the sharedpool key includes the pool name and the Unix-second period, matching `KeyOf`.
3. Sharedpool keeps its own `ErrRejected` and maps shareuse refusals as costpool's `refused` does, or the shared sentinel is documented and the server maps per call site.
4. Decide `pool_balance` against `charge_basis` per key; a use rechecks that `Chargeback(period)` returns this run, published and not stale.
5. A property test with real uses shows withdraw and supersede refused while uses exist, with raised supersede and in-use floors.
6. The step 3 stager separation is on main before step 5 builds on publication (met by bcad401b).

## Step 5. Share uses (financial, DBA)

Author's verification on 2026-12-05, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2035`, branch `feat/HYB-203-step5` from main `bed7336c`. Design: [design.md](design.md) 4.6 and 8.5, and the step 4 review outcome. The independent financial and DBA change review is pending.

### Change

- **`modules/sharedpool/uses.go` (new).**
  - `UseShares(workspace, pool, RunRef, targets, Consumer, stale, actor)` returns `Taken{Version, Run, Sequence}`.
  - `ReleaseShares`, `ProposeRelease`, `CancelRelease` and `ApproveRelease` behave as in costpool.
  - The reads are `Uses(workspace, pool, version, run)` and `UseOf(workspace, consumer)`.
  - `auditUses` is the use audit.
  - The aliases `UseKind`, `Consumer`, `Use`, `Stranded` and `Release`, the kinds, and the reasons `consumer_event` and `consumer_missing` come from `shareuse`.
  - The new refusals are `ErrEvidenceStale` (`evidence_stale`) and `ErrNotStranded` (`invalid_stage`). Both wrap sharedpool's own `ErrRejected`.
- **`registry.go`.** The registry holds one `shareuse.Book[shareuse.Key]` per workspace (`registry.go:99,110`). A book is stored only when a use is applied.
- **Tests.**
  - New files: `uses_test.go` and `property_uses_test.go`.
  - `property_model_test.go`: the history model takes real uses, and its `publish` and `withdraw` refuse `share_in_use`.
  - `helpers_test.go`: `dump` includes the book.
  - `stage_test.go`: the source scan now expects 7 source files.
- `read.go` is unchanged. The run page reads its uses through `Uses`, and the server combines that read with its own staleness judgement to show a stuck period (design 7).

### Conditions

| Condition | How it is met |
| --- | --- |
| 1. Order; `run.active` | `UseShares` runs under the registry lock, from `r.enter()` to `r.leave()`: repeat (`uses.go:142-150`), then the chargeback recheck (`:151`), then staleness (`:154`), then the bearer checks (`:158-164`), then `JudgeUse` (`:165`), then the book is stored and `ApplyUse` runs (`:168-169`). Step 6 puts its note between `:167` and `:168`. `run.active` is never counted separately. `recount` (`:82-93`) sets it from the book after every apply, for the run that holds the version's uses. `auditUses` (`:268-309`) checks that every run's `active` equals the book's count. `approve.go` still reads `active` to refuse withdraw and supersede |
| 2. One book per registry and workspace; key | `registry.go:99,110`. The key is `shareuse.KeyOf`: pool name, Unix-second period start and end, and target. Another pool's use of the same target is a different key (`uses_test.go:423`) |
| 3. Errors | Sharedpool keeps its own `ErrRejected`. `refused` (`uses.go:39-50`) maps every `shareuse` refusal to sharedpool's own error. `shareuse.ErrInvalid` maps to `ErrSelfCheck`, and any unknown error is also `ErrSelfCheck`. Test: `uses_test.go:63` |
| 4. One use per key; `Chargeback` recheck | **Root default: a `pool_balance` use and a `charge_basis` (or `cost_of_sale`) use exclude each other on a key, as in HYB-199 R10.** A balance takes every share of the run, including msp, unattributed and residual shares. Owner question Q17 below. The recheck (`uses.go:72-80,151`) refuses a run that is not the published chargeback its period's `Chargeback` returns (`ErrRejected`). Staleness is a caller-stated fact: `stale` is refused `evidence_stale`. Tests: `uses_test.go:80,175` |
| 5. Property test with real uses | `property_uses_test.go:264`, 300 seeds × 40 steps over two versions of one period and one of another. It runs real uses, releases, two-person releases, publications with and without `Supersedes`, and withdrawals, checked against a model after every step. Reached: `superseded` 188 (floor 150), `publish/share_in_use` 422 (150), `withdraw/share_in_use` 383 (150), `use/ok` 781 (500), `use/share_in_use` 475 (100), `use/evidence_stale` 198 (30), `in-use` 6313 (1000). The history model (`property_model_test.go`, 300 seeds × 300 steps, up from 180) also takes real uses: `use/ok` 675 (300), `in-use` 130 (60), `withdraw/share_in_use` 7 (3), `publish/share_in_use` 2 (1). Its `superseded` floor stays at 1, because the dedicated test above carries the supersede reach |
| 6. Release | `active` falls only through `ReleaseShares` (a consumer event) or `ApproveRelease` (the two-person stranded release). Both recount from the book (`uses.go:174-179`). Staleness, withdraw and supersede never release a use. Test: `uses_test.go:261` |
| 7. Stuck period | The repeat comes before the staleness check, so a stale run's existing consumers repeat successfully and only new uses are refused (`uses_test.go:175`). While a use is held, the period is stuck: withdraw and supersede are refused `share_in_use`, and `Chargeback` keeps returning the used run. After the release, the replacement publishes, and the superseded run is refused for new uses (`uses_test.go:212`) |
| P11 under race | `uses_test.go:379`: eight concurrent uses of one key race a concurrent supersede, 20 rounds under `-race`. Either exactly one use wins and the supersede is refused `share_in_use`, or the supersede wins and every use is refused |

**Recorded decision (root default, Q17).** One active use per key, of any kind. A read-only reconcile balance (`pool_balance`) and a billing use (`charge_basis`, `cost_of_sale`) cannot share a key.

**Q17 (owner):** May a read-only reconcile check share a key with a billing use? Until the owner answers, they may not.

**Not in this step.** The journal note between judge and apply (step 6). The server's staleness judgement (step 10b). Restore (step 6).

### Verification

| Check | Result |
| --- | --- |
| `gofmt -l modules/` | PASS (empty) |
| `go vet` on sharedpool, shareuse, costpool and reconcile | PASS |
| `GOOS=linux GOARCH=386 go vet` on the same packages | PASS |
| `go build ./...` | PASS |
| `go test -race -count=1` on sharedpool, shareuse, costpool and reconcile | PASS |
| `go test -count=3 ./modules/sharedpool` | PASS |
| No comments; files under 1,500 lines (largest `property_model_test.go`, 1,178) | PASS |
| `git diff --check`; scope check | PASS. Changed: `modules/sharedpool/{uses.go (new), registry.go}`, sharedpool tests, and this file. `approve.go`, `types.go`, shareuse and costpool are unchanged |

### Mutants

70 hand mutants of `uses.go`, each run against `go test ./modules/sharedpool/`. The script was kept outside the repository and deleted after the run.

- **First pass:**
  - 49 caught;
  - 7 did not compile and were rewritten;
  - 14 not caught.
- **Tests added:**
  - the per-pool count and the caller's targets (`uses_test.go:423`);
  - the balance target set taken once and in order (`:463`);
  - audit cases that rekey the use, so the version-fact checks are reached, not the book audit.
- **Dead code removed:**
  - `held.state != Published` (a chargeback run is always published);
  - `len(targets) == 0` (`JudgeUse` refuses an empty take);
  - `home == nil` in `recount`;
  - the version filter in `Uses` (one charged run per period).
- **Final: 69 mutants, 63 caught, 6 equivalent:**
  - `shareuse.ErrInvalid` not mapped: the default is also `ErrSelfCheck`;
  - unknown target, with `!found` dropped: an unknown target has no bearer;
  - the recheck comparing only the period start, or only the end: two published chargebacks of a pool never overlap;
  - a repeated proposal written again: it writes the same proposer;
  - a cancel without a proposal applied: it deletes nothing.
  - The last two matter from step 6, when the note is skipped for them.

## Step 5 review outcome

Independent financial and DBA review of 7410f829: APPROVE, no pre-merge change. A share cannot be used twice (one use per pool, Unix-second period and target in a workspace, across versions and kinds) and no use comes from a run that is not the period's published chargeback; supersede and withdraw are refused while uses are held, and the race test shows exactly one side winning. The root default Q17 (one use per key, a balance blocks billing until released) is conservative. The four removed checks are unreachable and the six survivors are equivalent in memory. Tenant isolation holds through one book per workspace.

Conditions for step 6:

1. The note is written after `JudgeUse` and before both storing a new book and `ApplyUse`; on a note failure nothing changes, including no new empty book (tested with a failing recorder).
2. No op is written when nothing changes: a proposal repeated by the same proposer, a cancel with no proposal, a release for a consumer with no uses; a test that counts recorded ops kills the two equivalent survivors.
3. The use op carries the recorded sequence, taken time, actor, consumer, pool, version, period and sorted targets; replay applies these, not the current clock or sequence, then recounts the version.
4. Restore replays release ops (`consumer_event`, and two-person `consumer_missing` with proposer and approver) through the same judgement and ends with `auditUses`, including the `active` cross-check; any audit failure is `ErrConfig`.
5. Restore refuses with `ErrConfig` a history that supersedes or withdraws a run while the book still holds one of its uses.
6. A format test pins the op and the `Consumer` and `Use` members, and the taken sequence is stable across a restart.

For later steps: step 10b derives `stale` from the server's staleness judgement and never accepts it from a request. Q17 stays open.

## Step 6. Journal and restore (DBA)

Author's verification on 2026-12-05, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2036`, branch `feat/HYB-203-step6` from main `7061a592`. Design: [design.md](design.md) 4.7 and 8.6, the step 3 outcome S6, the design review F6, and the step 5 outcome conditions 1-6. The independent DBA change review is pending.

### Change

- **`modules/sharedpool/op.go` (new).**
  - Contents: `Op`, the 15 op kinds of 4.7, `Recorder`, `DecodeOp`, `Failed`, and the errors `ErrJournal`, `ErrNotRecorded` and `ErrConfig`.
  - `note` follows costpool:
    - while replaying, it compares the recomputed op with the recorded one;
    - `ErrNotRecorded` is a clean refusal;
    - any other recorder error sets the failed state, and every later write answers `ErrJournal`.
- **`modules/sharedpool/restore.go` (new).**
  - `Restore(ops, recorder)` needs a fresh registry. It replays each op through the public write path, then runs the restore audit, and attaches the recorder last.
  - Any refusal, mismatch or audit failure is `ErrConfig` and leaves the registry failed.
- **Scope deviation, recorded here.** 8.6 lists only `op.go`, `restore.go` and tests, but a note has to sit inside each write between its judgement and its first change, so these files also changed:
  - `registry.go`: the journal fields, `enter` reading the replayed time instead of the clock, and the notes in open, start and stage;
  - `approve.go`, `seal.go` and `uses.go`: notes in every write;
  - `types.go`: JSON tags only, on the journaled `Spec`, `Step`, `Inputs`, `RunSpec`, `StepChunks`, `Weight`, `Settlement`, `RunRef` and `Approval`.
- **Seal and settlement approval** judge on a copy of the run (`seal.go:105` `trial`). The copy is adopted, and the pool sequence advanced, only after the note (`seal.go:113` `adopt`). A refused note leaves the run unchanged.
- **Removed.** `trial.judged = false` in `ApproveSettle`. `judge` always sets `judged`, so the reset was dead code.
- **Tests.**
  - New files: `journal_test.go`, `journal_property_test.go` and `format_test.go`.
  - `stage_test.go`: the source scan now expects 9 files.

### Conditions

| Condition | How it is met |
| --- | --- |
| 1. Note after `JudgeUse`, before the book is stored and `ApplyUse` runs | `uses.go:165` judge, `:168` note, `:171` store, `:172` apply. A failing recorder (both `ErrNotRecorded` and a hard error) leaves no book, `active` 0 and an unchanged dump (`journal_test.go:274`). Every other write is covered too (`journal_test.go:182`) |
| 2. No op when nothing changes | Notes are only on writing paths. A release with no uses (`uses.go:191-194`), a proposal repeated by its proposer (`:207-210`) and a cancel with no proposal (`:224-227`) write nothing, and neither do the idempotent repeats of open, approve, start, stage, seal, settle, withdraw and use. The recorded ops are counted in `journal_test.go:298` |
| 3. The use op carries the use | The op holds the sequence, taken time (`at`), actor, consumer, pool, version, run, period and sorted targets (`uses.go:168`). Replay recomputes the use through `UseShares` under the recorded time, and `note` refuses any field that differs. The recorded values are therefore the ones applied, and `recount` follows. A balance use is replayed without stated targets and must recompute the same target list. Pins: `format_test.go:62`. A sequence, period, target, balance-target or time change is refused (`journal_test.go:357`) |
| 4. Releases through the same judgement; `auditUses` | `dispatch` (`restore.go:70`) sends release, proposal, approval and cancel ops through the public methods. The audit begins with `auditUses` (`restore.go:144`), including the `active` cross-check. Any failure is `ErrConfig` (`restore.go:24,32`). A release approved by its proposer, or one that changes nothing, is refused |
| 5. Supersede or withdraw while a use is held | Replay runs the live refusal `share_in_use`. Cases: "a withdrawal while used" and "a supersede while used" (the release removed) in `journal_test.go:357` both end in `ErrConfig` |
| 6. Format pins; sequence stable | `format_test.go:45` pins all 32 ops of a history covering every kind byte for byte, and each decodes back. `:62` pins the `Consumer` and `Stranded` members and the `Use` field set. `journal_test.go:126` shows the taken sequence (and the whole `Use`) equal after a restart, and the restored registry records new writes |
| 7. S6 | Stagers come from the stage op's actor. The review op records run, digest and reviewer. Proposals carry the settlement with `deviation`, and approvals carry the approver. Publish carries `Approval` with `Supersedes`. The restore audit re-checks every role separation (`restore.go:162,212,215,219`), with the stagers included through `involves`. Replay also re-judges them: "a review by a stager" and "a publisher who staged" are refused |
| 8. F6 | At most one published chargeback per period and no overlap (`restore.go:176`). The charged list agrees with the runs (`:196`). Each superseded run is named by exactly one same-period `Supersedes` (`:167,199`). Staged chunks equal the declared count (`:209`), and a target is staged once per step (`:206`). The review digest equals the run digest (`:212`). No used run is withdrawn (`auditUses`). I7 (`restore.go:228-247`) recomputes the totals and bearer sums from the stored shares. Each rule is broken in turn in `journal_test.go:437` |
| 9. Fail closed | Judge, then note, then apply in every write. `op.go:80` handles `ErrNotRecorded` and failure as described above, and `Failed()` reports it. While replaying, `enter` reads the recorded time (`registry.go:126`). The restore test registry fails if its clock is read (`journal_test.go`, `restored`). Restore calls no port: the sharedpool registry has none |
| 10. Stage records bounded by Limits | A stage op carries at most `ChunkWeights` weights (`registry.go:368`, after the existing limit checks). A journal staged under larger limits is `ErrConfig` under smaller ones (`journal_test.go:503`, "a stage beyond the limits") |

**Journal size (condition 10).** `journal_test.go:503` builds the largest run allowed under `Chunks` 8, `ChunkWeights` 500 and `Targets` 4,000. Targets have 128-byte identifiers (the maximum). The weights are `99999999.9999`, the largest that still seal: 4,000 maximum weights overflow the 12-digit test profile at seal. The run takes 14 ops and 766,414 bytes of JSON in all. The largest stage record is 95,646 bytes, at 191 bytes per weight. The bound is asserted as 512 + `ChunkWeights` × 191 bytes per stage record, so a record grows linearly with `ChunkWeights` and the journal with `Targets`.

**Not in this step.**
- The stage op's source digest (4.7) comes with the chunk source digests in step 8.
- I8, the line digests, comes in step 7.
- The server's journal file and replay at start come in step 9.

### Verification

| Check | Result |
| --- | --- |
| `gofmt -l modules/` | PASS (empty) |
| `go vet` on sharedpool, shareuse, costpool and reconcile | PASS |
| `GOOS=linux GOARCH=386 go vet` on the same packages | PASS |
| `go build ./...` | PASS |
| `go test -race -count=1` on sharedpool, shareuse, costpool and reconcile | PASS |
| `go test -count=3 ./modules/sharedpool` | PASS |
| Journal property (`journal_property_test.go:10`), 300 seeds × 300 steps of the history model with a recorder attached | PASS. Replay equals live (dump) for every seed. Prefix restore: every cut for seeds 1-10 and two random cuts for the rest, 1,100 cuts in all. Each restore then re-dispatches the remaining ops and must record identical ops and reach the live dump. One corruption per seed is refused `ErrConfig`: duplicate 123, digest 84, time 74, sequence 19. Reached: 16,828 ops, including stage 4,992, use 320, release 160, release approval 59, publish 370, withdraw 875 and settle approval 33. `release_cancel` is not produced by the model; `journal_test.go:126` replays it |
| No comments; files under 1,500 lines (largest `property_model_test.go`, 1,178) | PASS |
| `git diff --check`; scope check | PASS. Changed: `modules/sharedpool/{op.go, restore.go (new), registry.go, approve.go, seal.go, uses.go, types.go}`, sharedpool tests, and this file. shareuse and costpool are unchanged |

### Mutants

Hand mutants of `op.go`, `restore.go` and the changed lines of `registry.go`, `approve.go`, `seal.go` and `uses.go`, each run against `go test ./modules/sharedpool/`. The mutations are operator flips, boolean flips, removed `!`, skipped error returns and deleted assignments. The script was kept outside the repository and deleted after the run.

- **First pass: 156 mutants, 14 not caught.** The pass exposed a test bug: one corruption case changed the shared `*Approval` of the base history, so every other case failed early at that publish. The case now copies the approval, and every case first checks that the untouched history still restores.
- **Tests added:**
  - the restore preconditions: a registry that was not built, one that already has a recorder, one whose restore failed, and `Failed` on a nil registry;
  - an extra stored total (I7);
  - a stager review of a chargeback run.
- **Dead code removed:**
  - the `len(r.uses)` precondition (uses imply a pool);
  - the UTC and order checks in `replay` (the note comparison refuses both: a test case covers each);
  - `held.published` in the supersede count (only a publication sets `Supersedes`);
  - the charged-list state check in `auditPool` (`auditRun` checks the list against each run);
  - `trial.judged = false` in `ApproveSettle`.
- **Final: 144 mutants, 142 caught, 2 equivalent:**
  - `halt` leaving `replaying` true: a failed registry refuses every write with `ErrJournal` either way;
  - clearing `pending` after a replayed op: the next op overwrites it and `halt` clears it.

## Step 6 review outcome

Independent DBA review with a financial-integrity check of e349159f: APPROVE, no pre-merge change. Every write judges, notes and then applies, including the trial and adopt of `Seal` and `ApproveSettle`, which leave the run untouched on a refused judgement or a failed note. The encoding is stable (no maps, UTC times, strict decoding, all 32 ops pinned). Replay re-runs each op through the public write at its recorded time and compares the recomputed op byte for byte. Fail-closed behaviour matches costpool. The F6 and S6 restore checks are complete for this step; I8 and the stage source digest are deferred to steps 7 and 8. The removed checks are unreachable, the two survivors are equivalent, and the scope deviation (notes inside each write, JSON tags in `types.go`) is accepted.

Conditions for step 9:

1. `Restore` completes before the registry reaches any handler; on failure start-up refuses with `ErrConfig` and the half-restored registry is never served, reads included.
2. The record size bound is computed from the limits (maximum target identifier, bearer and the profile's maximum weight digits), not from a measurement; settings are refused at start-up when 512 + `ChunkWeights` × the per-weight maximum exceeds the journal's maximum record size; an oversized record is refused before the append as `ErrNotRecorded`; a test pins the computed bound.
3. The settings record comes first and holds the limits and the profile; replay runs under the recorded settings, and a journal that does not replay under the current limits is `ErrConfig`.
4. A use op is written under the domain lock, ordered with the claims and costpool journals that release share uses; `stale` comes from the server's staleness judgement, never from the request.
5. One trust-hold row per write command, with approvals, releases and withdrawals allowed during a hold, as in HYB-199 step 9a.

## Step 7. `poolinputs` classification and boundaries (financial, tenant)

Author's verification on 2026-12-05, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2037`, branch `feat/HYB-203-step7` from main `d9f69a12`. Design: [design.md](design.md) 4.3 and 8.7, R3, R4, R5 and R8, and C1 to C3. The independent financial and tenant change review is pending.

### Change

`modules/poolinputs` is a new pure package. Its source imports neither normalize, vmhistory, relationships nor sharedpool, and it reads no clock. The source scan test asserts this.

- **`types.go`:**
  - `Inputs` (count key, run, manifest, revision, pool, currency, quantum, an optional stated amount, field names, and the direct and tag maps);
  - the three selectors;
  - `Line`, `Cell`, `Page`, `Segment`, `Span`, `Batch` and `Result`;
  - the ports `LineSource` and `MemberSource`;
  - `Limits` (lines, page, map entries);
  - the reasons and errors.
- **`load.go`:** `Load(workspace, inputs, lines, members, limits)` reads every page of the pinned count key. It then asks membership once for each distinct (account, charge-start day, last day + 1) span and checks that the answer covers the span exactly.
- **`classify.go`:** `Classify(profile, inputs, batch, limits)` is the pure classification.

**Port shape, a reading of 4.3.** 4.3 names `Member(workspace, revision, account, day)`. One day's membership cannot show whether a line crosses a change, so the port is `Segments(workspace, revision, account, from, until)`, which mirrors `relationships.Segments` for the `allocation_pool` kind. The server adapter in step 9 maps it.

### Conditions

| Condition | How it is met |
| --- | --- |
| C1: no netting; zero step omitted | A negative in-pool line holds the version as `cost_negative` (`classify.go:95`), and a +5 and a -5 line both stay visible (`classify_test.go:83`). A step whose exact sum is 0 is omitted, and so are its direct or tag weights (`classify.go:218`; `classify_test.go:68`) |
| C2: derived amount | `Result.Amount` is the exact sum of the step amounts, computed by `Classify`. A stated `Inputs.Amount` that differs in value, or does not parse, is `steps_do_not_add_up` (`classify.go:232`); `12.50` equals `12.5` (`classify_test.go:191`) |
| I8: per-step line digest | Each `StepAmount` carries `Lines` and a SHA-256 `Digest` over a domain tag, the step kind, and each claimed line's ID and canonical amount in ID order, length-prefixed (`classify.go:101`). The digest is pinned against an independent computation (`classify_test.go:203`). Trailing zeros do not change it, while a different amount, line or step does. **Not wired into sharedpool:** 8.7 allows only `modules/poolinputs/*`. Step 8 (or step 9, if 8.8 is the first step allowed to touch sharedpool) must add `Lines` and `Digest` to sharedpool's `Step`, include them in the version print, journal them in the open op, and have restore re-check that every classified step carries a digest. The server must re-run `Classify` on the pinned inputs at open and compare (I8 proper) |
| C3: quantum by line precision | Each line's precision is its canonical scale, so `1.50` counts as one decimal place (`decimal.Parse` strips trailing zeros). The quantum is refused `amount_not_quantized` unless the finest line unit (10^-s) is a whole multiple of it (`classify.go:132`). The quantum is therefore no coarser than the finest line, and every line and step amount is a multiple of it. Cases: `0.1` over `1.50` passes, `0.1` over `1.25` fails, `0.05` over `0.1` passes, `0.5` over `1.5` fails, and `0.0003` over `0.01` fails (`classify_test.go:148`) |
| Pure and independent of order (P6) | `Classify` reads no port or clock. It judges each line on its own (`classify.go:59`) and sorts findings, step lines and weights. Order independence and conservation are tested by `property_test.go:124`: 300 seeds, up to 64 lines, three pools, three shuffles each, against an exact `big.Rat` model. Each step equals the model's sum and the steps come in the fixed order. The steps add up to the amount, which equals the model's in-pool sum. Direct and tag weights add up to their step |
| Boundaries (R3) | Under the pinned revision, a line belongs to the pool only when the pool holds over the line's whole span: from its UTC charge-start day (`load.go:34`) through the day of its charge end minus 1 ns (exclusive end) (`load.go:37`), as judged in `classify.go:74-77`. A line whose span holds this pool and also something else is `membership_split`. A move between two other pools does not hold this pool (`classify_test.go:83`, `elsewhere`). Day edges and offsets are tested in `classify_test.go:114`. A different currency on an in-pool line refuses the version as `currency_mismatch`, with the finding listed (`classify.go:84,198`; `classify_test.go:137`). Out-of-pool lines in another currency or with a negative cost are ignored. P7: the classified amounts of three exclusive pools add up to exactly the members' lines (`property_test.go`, `p7` 200). View groups are not an input of `poolinputs` at all |
| Claiming (R4, R5) | `claim` (`classify.go:41`) tries the direct map (exact value of one named field), then the tag map, then the ratio, usage and reservation selectors (equality on one field), and otherwise `common`. A null cell never matches. Matching is exact and case-sensitive, with no wildcard (`classify_test.go:26`) |
| Ports carry the workspace | Both ports take the workspace first. The fakes fail the test when any call carries a workspace or revision other than the one given (`helpers_test.go`, `world`). `load_test.go:19` loads the same lines under `ws2` |
| A missing statement is never 0 | Statements are step 8. In step 7 a null or absent cost is `cost_missing` (`classify.go:88`), never zero. An unparseable cost, account, time or currency is `line_unreadable` |
| Stepless versions | See the reading below |

**New reason `line_unreadable` (hold).** It covers a line whose membership or amount cannot be decided: a null or invalid account, a charge start or end missing or not RFC 3339, an end before the start, a null currency, or a cost that does not parse under the profile. The line is held rather than dropped, because it may belong to the pool. The step 10a refusal mapping should list it with `cost_missing` (`prerequisite_failed` at opening).

**Stale inputs at load.** A page whose run or manifest differs from the pinned one, or whose standing is not `counted`, is refused `evidence_stale` (`load.go:71`). A port failure, a page over the page limit, a duplicate or invalid line ID, more pages than the line limit allows, or a membership answer that does not exactly cover the span is `ErrPort`. More lines than `Limits.Lines` is `ErrLimit`.

**Reading for versions without steps (step 3 P2 deviation).** The deviation stays. Classification exists now, but the 4.3 rule that a caller cannot state step amounts for showback or chargeback is enforced in sharedpool's `OpenPool` and `serves`, and those are outside 8.7's allowed files. A version without `Steps` does not go through `Classify`: it is the HB-202 single-basis model with caller-stated amount and weights. The natural place for the step 7 rule is the server (steps 9 and 10a, S7): open classified versions only from `Classify`, and, as the root default of S7, do not offer chargeback publication for stepless versions. Changing sharedpool's `serves` would also break the reconcile adapter and every HB-202 caller.

**Signature, a reading of 4.3.** `Classify(inputs, lines) → StepAmounts, DirectWeights, TagWeights, Findings` becomes `Classify(profile, inputs, batch, limits) → Result`. The profile is needed for exact parsing, and the batch carries the membership segments that `Load` read, so `Classify` stays pure. `Result` holds the step amounts, the direct and tag weights, the sorted findings, `Held` and the count of outside lines.

### Verification

| Check | Result |
| --- | --- |
| `gofmt -l modules/poolinputs` | PASS (empty) |
| `go vet` on poolinputs, sharedpool and normalize | PASS |
| `GOOS=linux GOARCH=386 go vet` on the same packages | PASS |
| `go build ./...` | PASS |
| `go test -race -count=1` on poolinputs, sharedpool and normalize | PASS |
| `go test -count=3 ./modules/poolinputs` | PASS |
| Property test (`property_test.go:124`): 300 seeds × 3 pools, 3 shuffles each | PASS. Reached: classified 816 (floor 600), held 84 (60), p7 200 (190), and steps direct 610, tag 300, ratio 240, usage 237, reservation 111, common 127 |
| No comments; files under 1,500 lines (largest `classify_test.go`, 359; package 1,476 lines) | PASS |
| `git diff --check`; scope check | PASS. Changed: `modules/poolinputs/*` (new) and this file |

### Mutants

Hand mutants of `types.go`, `load.go` and `classify.go`, each run against `go test ./modules/poolinputs/`. The mutations are operator, boundary and boolean flips, removed `!`, skipped error returns and deleted assignments. The script was kept outside the repository and deleted after the run.

- **First pass: 200 mutants, 20 not caught.**
- **Tests added:**
  - every limit tested on its own (the map limit had masked the line and page limits);
  - exact boundaries: map size, selector length, the Classify line limit, and a trailing empty page at the line limit;
  - a null start, an absent end, and a null account cell that still carries text.
- **Redundant checks removed:**
  - the found flags beside the zero cell;
  - `len(segments) > 0` (an empty cover never reaches `until`);
  - the page-progress check (the page bound and duplicate detection end every loop);
  - the quantum sign in `quantized` (refused earlier as `ErrInvalid`);
  - the profile validity check (`decimal.Parse` refuses an invalid profile).
- **Final: 184 mutants, 182 caught, 2 equivalent.** Both skip the error return of `perTarget` for the direct and tag weights. Those weights add up a subset of the same non-negative lines as their step, so they cannot overflow when the step sum did not.

## Step 7 review outcome

Independent financial and tenant review of `5c37fb3c`: **APPROVE** with one correction and one wording fix, both applied in the amended commit.

- **Correction:** `judge` takes `from` and `until` from `spanOf` and refuses with `ErrInvalid` a membership answer that is missing or does not cover the line's span exactly (`classify.go:60-65`). Before, a batch with an empty segment list would panic, and a batch with a gap would be judged on a partial answer. Tests: `classify_test.go:243` (empty list) and `:246` (gap), both `ErrInvalid`. Four mutants of the new condition are all caught.
- **Wording:** membership is not judged on the charge-start day alone. A line is in the pool only when the pool holds over its whole span, from the UTC charge-start day through the day of the charge end minus 1 ns. The Boundaries row above is corrected.

**Accepted decisions:**
- the `Segments` port;
- the `Classify(profile, inputs, batch, limits)` signature;
- `line_unreadable` mapped to `prerequisite_failed` in step 10a;
- the load mappings (`evidence_stale`, `ErrPort`, `ErrLimit`);
- the stepless deviation, enforced at the server.

**Conditions for steps 8 and 9:**

1. Store I8 in sharedpool `Step` (`Lines`, `Digest`), in the version print and in the open op. Print the count key, run, manifest, membership revision, pool and currency beside them. Restore refuses a classified step without a digest.
2. The server re-runs `Load` and `Classify` on the pinned inputs at open, seal and publish, and compares amount, lines and digest per step. A difference is `evidence_stale`. A held result is `prerequisite_failed`, with the reasons and the first 20 line IDs.
3. Cross-pool exclusivity: either pin one membership revision per (workspace, period) for every pool version, or refuse `membership_conflict` at publish when another published chargeback of the period has the same line ID in a step. Test it with two pools on different revisions.
4. Classified versions open only from `Classify` output, and chargeback publication of a stepless version is refused (S7 root default). Both are in place before step 10a bills.
5. The count key and the membership revision must belong to the session workspace; otherwise the answer is `not_found`.
6. `Lines`, `Page` and `Map` become bounded settings, and the open op, including the digests, stays within the journal record bound.

## Step 8. Weights, line digests and stage sources (financial)

Author's verification on 2026-12-05, macOS (MacBook Pro), `go1.26.4 darwin/arm64`, worktree `/private/tmp/hyb2038`, branch `feat/HYB-203-step8` from main `1336d168`. Design: [design.md](design.md) 4.3 (weights), 4.7 (stage source digest) and 8.7 (step 8), with step 7 review-outcome conditions 1 and 6. The independent financial and tenant change review is pending.

### Change

- **`modules/poolinputs/weights.go` (new).**
  - `Weights(profile, workspace, inputs, basis, result, statements, limits) → Plan` (`weights.go:192`).
  - `Basis` holds the version period, the targets with their intervals, the vmhistory source, the usage measure, the stated ratios and reservations, the statement IDs a run pinned, and the chunk size.
  - `Plan` holds the findings, the declared chunks per step, the chunks with their source digests, and the statement pins.
  - The statement port is `StatementSource.Statement(workspace, source, organization, from, until)`. It answers a `Statement`, or one of the sentinel errors `ErrStatementMissing` and `ErrMemberUnmapped`.
- **`modules/sharedpool` (scope deviation, accepted by the coordinator).** 8.7 lists only `modules/poolinputs/*`. However, 8.13 says steps 7 and 8 "touch only `modules/sharedpool` and `modules/poolinputs`", and step 9's file list has no sharedpool files, so step 8 is the last step that may carry the I8 and stage-source changes.
  - `types.go`: `Step.Lines` and `Step.Digest` (`omitzero`).
  - `steps.go:42`: a version with a count key and steps (a classified version) requires, on every step, a lowercase 64-hex digest, `Lines ≥ 1` and a positive amount. A version without a count key may carry neither field.
  - `registry.go:219`: `lines=N` and the digest join the step's print only when a digest is present. The version print already carries the count key, run, manifest, membership revision, pool target and currency.
  - `registry.go:311`: new `StageFrom(…, step, position, weights, source, actor)`. `StageChunk` and `StageStep` call it without a source.
    - A chunk of a classified version must carry a source, and a chunk of any other version must not (`registry.go:356`).
    - The source is in the chunk print (`registry.go:349`), so the same chunk from another source is `ErrConflict`.
  - `op.go`:
    - `Op.Source` (`omitzero`);
    - `RecordBound = 1 << 19` (`op.go:16`), following vmhistory, under appendjournal's 1 MiB `MaxLine`;
    - an op whose JSON exceeds the bound is `ErrLimit` before the recorder is called (`op.go:96`). Nothing changes, the journal does not fail, and the bound is inclusive.
  - `restore.go`:
    - stage ops replay through `StageFrom` with their recorded source (`:86`);
    - the audit refuses a classified step without a valid digest and line count, and a digest on an unclassified step (`:161`);
    - it also refuses a chunk whose source presence or form disagrees with its version (`:205`).
- **Tests:**
  - `poolinputs`: `weights_test.go` and `weights_property_test.go`;
  - `sharedpool`: `classified_test.go`;
  - the poolinputs scan now expects 4 source files.

Existing ops, prints and pins are byte-stable: all earlier format pins and run digests pass unchanged, and the new members appear only when present.

### Conditions

| Condition | How it is met |
| --- | --- |
| Usage covers exactly each target's interval | The statement is asked for the target's interval clipped to the version period (`weights.go:154,246-250`). The answer must echo exactly that interval (`weights.go:260`). A target outside the period gets no weight and no call. P8 (`weights_property_test.go:47`, 300 seeds): every usage weight equals its own clipped interval, and no weight is outside a target's interval. An interval change confined to July never changes June's plan (join 93, leave 126, active 862, outside 439) |
| A missing statement is never 0 | `ErrStatementMissing` holds as `statement_missing` (`weights.go:253`) and `ErrMemberUnmapped` as `member_unmapped` (`:256`). A held plan has no chunks (`weights_test.go:139`) |
| Another workspace, revision or period is refused | A statement whose workspace, source, organisation or interval differs, or that has no ID, is `ErrPort` (`weights.go:260`; `weights_test.go:163`). A statement ID other than the run's pin is `evidence_stale` (`weights.go:264`; `weights_test.go:88`) |
| A negative or inexact weight holds | Stated ratios and reservations (`weights.go:236`) and usage measures (`:269`) must parse exactly under the profile and be non-negative; otherwise `weight_not_known`. The same holds for a missing stated value or an empty measure (`weights_test.go:139`) |
| Chunks carry source digests; a re-cut does not change the seal | Each chunk's source is SHA-256 over a domain tag, the step, the step's line digest, and each weight's target, value and origin (`lines`, `stated`, or statement ID and measure) (`weights.go:165,287`). It is pinned against an independent computation (`weights_test.go:88`). `weights_test.go:307` stages the same plan cut at 1, 2, 3 and 100 into sharedpool through `StageFrom`, then seals and publishes: the weights and the run digest are identical |
| Step 7 outcome 1: I8 in sharedpool | `Step.Lines`/`Digest` are in the version print and the open op (pinned in `classified_test.go:66`), beside the count key, run, manifest, revision, pool target and currency. Restore refuses a classified step without a digest, a dropped line count, or a moved digest (`classified_test.go:66`). The audit cases are in `classified_test.go:166` |
| Step 7 outcome 6: record bound | The largest possible open op is 2,856 bytes (six steps, 128-byte identifiers, maximum amounts, digests) against `RecordBound` 524,288 (`classified_test.go:208`). A stage op over the bound is refused `ErrLimit` with nothing written, and the boundary is inclusive (`classified_test.go:243`). `Lines`, `Page` and `Map` become server settings in step 9 |
| Step 6 deferral: stage source digest in the restore audit | `restore.go:86,205`. Restore refuses a missing, malformed or stray source (`classified_test.go:66,166`) |

### Decisions for the reviewer

1. **What restore can verify.** Restore checks that each source is present, well formed and consistent with its version's classification. It cannot detect a different well-formed source. Re-deriving it is the server's re-run at open, seal and publish (step 7 outcome condition 2).
2. **Measure precision.** Weights must parse under the registry's decimal profile; otherwise they hold as `weight_not_known`. Byte-second measures exceed the 12.4 cost profile, so step 9 must choose a wide enough weight profile.
3. **S2 is unchanged.** Versions with steps remain simulation-only. Lifting S2 for classified versions is a one-line change to `serves`, and it should land with the server's re-run check.
4. **"Revision" for statements** is read as the statement ID the run pinned (4.5). The vmhistory source is also checked.

### Verification

| Check | Result |
| --- | --- |
| `gofmt -l` on poolinputs and sharedpool | PASS (empty) |
| `go vet` on poolinputs, sharedpool and vmhistory | PASS |
| `GOOS=linux GOARCH=386 go vet` on the same packages | PASS |
| `go build ./...` | PASS |
| `go test -race -count=1 -p 1` on poolinputs, sharedpool and vmhistory | PASS |
| `go test ./modules/reconcile` (a `StageChunk` caller) | PASS |
| No comments; files under 1,500 lines (largest `property_model_test.go`, 1,178) | PASS |
| `git diff --check`; scope check | PASS. Changed: `modules/poolinputs/{weights.go (new), tests}`, `modules/sharedpool/{types.go, steps.go, registry.go, op.go, restore.go, classified_test.go (new)}`, and this file |

### Mutants

All of `weights.go`, and the changed lines of sharedpool's `registry.go`, `steps.go`, `restore.go` and `op.go`. Each mutant was run with `go test -timeout 30s -p 1 ./modules/poolinputs ./modules/sharedpool`, and a timeout counts as caught. The script was kept outside the repository and deleted after the run. Every file was compared with its backup afterwards, and none was left mutated.

- **An earlier, unguarded attempt** was stopped by the system for low memory. A mutant that sets the chunk size to 0 loops forever while appending. The guards above make that mutant time out instead.
- **First guarded pass: 162 mutants, 13 not caught.**
- **Tests added:**
  - the memory and disk measures;
  - basis refusals run without a direct step, so each refusal is reached on its own;
  - the inclusive record bound.
- **Removed:** the three map-size checks on ratios, reservations and pins. Every key must be a known target, and the targets are already bounded by `Map`.
- **Re-run of the survivors: 2 equivalent.** These are the `continue` after a hold in the stated and usage loops: a held plan returns before any weight or pin is used.

## Step 8 review outcome

Independent financial and tenant review of `60f9edf9`: **APPROVE WITH CONDITIONS**. F1 and F2 are fixed in the amended commit.

- **F1:** Direct and Tag weights skipped the interval check. A Direct or Tag sum that names a target without an active interval in the period is now `ErrInvalid`, the same as an unknown target (`weights.go:219-221`). Tests: `weights_test.go`, "a direct target outside the period" and "a tag target outside the period".
- **F2 (root decision: fixed now):** the usage origin now binds the clipped interval as well as the statement ID and measure: `<id>/<measure>/<from>/<until>`, in RFC 3339 UTC (`weights.go:274`). A usage chunk is pinned against an independent Python computation (`weights_test.go`, `TestWeightsComeFromLinesStatedValuesAndStatements`).
- **Added test:** a version with a count key but no steps is unclassified, consistent with `classified()`. A source is refused, a plain chunk stages and seals, the audit passes, and the history restores (`classified_test.go`, `TestACountKeyWithoutStepsIsNotClassified`).
- **Accepted:** decisions 1 to 4 above. The three removed map-size checks are confirmed redundant.

**Conditions for step 9:**

- **C2:** a weighted step whose weights sum to zero holds. It never splits evenly and never divides by zero.
- **C3:** a weight decimal profile wide enough for byte-second measures. Bound the server's `ChunkWeights` and the basis `Size` so that the largest valid stage op fits `RecordBound`, and refuse configurations that cannot.
- **C4:** the `Statement` adapter maps a target to its organisation within the membership revision, answers `ErrMemberUnmapped` when it cannot, and never falls back to the raw ID.
- **C5:** every re-run passes a non-nil `Basis.Pinned`.
- **C6:** Direct and Tag lines are checked by date against their target's interval.

**Condition for step 10a:**

- **C1:** before S2 is lifted, the server recomputes `Weights` at open, seal and publish, and byte-compares each chunk source with the staged one. A mismatch is `evidence_stale`, and nothing is written. S2 is lifted in the same change. Seal and publish also re-check the statement pins.
