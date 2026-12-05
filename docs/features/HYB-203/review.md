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

No step has started.

## Design re-review outcome

Bounded re-review of 1877aa2e..36b907c1: PASS after RC1. C1, C2 and C5, F2, F5, F6, F7 and the root decisions on C3 (quantum no coarser than the finest line), C4 (the reviewer may publish; at least two people) and R17 (step 12 and the screen steps move to follow-up tickets) are applied consistently. RC1, the step 14 verification scope, was applied by root with the reviewer's exact text. Optional note for step 7: measure a line's precision by its value, ignoring trailing zeros.
