---
title: HYB-78 data components completion and split
status: stable
ticket: HYB-78
updated: 2026-11-29
---

# Basis

The [foundation trace](../HB-72/foundation-trace.md) recorded what HYB-78 still needed on main at c35bf1ac. On 2026-11-28 the owner decided that Claude implements the ticket step by step, using M01 as the model.

# Built

| Part | Contract | Step record | PR |
| --- | --- | --- | --- |
| Totals by currency and range, waiting instead of 0 | 합계 | [step 1](step-1-totals.md) | 565 |
| Job progress with a fixed denominator and separated cancellation | 일괄 변경, 진행률, 취소 | [step 2](step-2-job-progress.md) | 566 |
| List-restart notice that states what happens to the selection | 커서 | [step 3](step-3-list-restart.md) | 568 |
| Preview scope that never shows a sample pass as a full pass | 미리보기 | [step 4](step-4-preview-scope.md) | 569 |
| Secret reference that never reveals | Secret reference | [step 5](step-5-secret-reference.md) | 570 |
| Timeline with actual and received time | Timeline | [step 6](step-6-timeline.md) | 571 |
| Compare with fixed revisions on both sides | Compare | [step 7](step-7-compare.md) | 572 |
| Evidence link with separate view and export | Evidence link | [step 8](step-8-evidence-link.md) | 573 |
| Approval card with separate decisions | Approval card | [step 9](step-9-approval-card.md) | this change |

Filter chips with clear-all were already shared, in `shared/list` `AppliedFilters`, which serves 8 modules. The snapshot or as-of display was covered by HYB-416 to HYB-421.

# Split out

These contract clauses need a server contract first:

| Clause | Ticket |
| --- | --- |
| Supported sorts with a stable ID tie-breaker | HYB-425 |
| Page selection versus an all-matching server manifest; keep or discard on scope change | HYB-426 |
| Export scope and manifest, generated asynchronously | HYB-427 |
| Long queries become a job | HYB-428 |

# Not yet done

**Adoption.** No screen uses the new parts yet, except that M01 uses `ListRestart`. Each step record lists what an adopting screen must do. Adoption, and the browser checks for each part in place, happen screen by screen. Until then the parts are verified by unit and render tests only.

**Terminology.** The KO and AR wording of every new part awaits terminology review.

HYB-78 closes with this record. The open parts continue in the tickets above.
