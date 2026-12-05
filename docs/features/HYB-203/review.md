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
