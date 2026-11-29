---
title: HYB-428 step 2, a stopped scan states its supported range
status: stable
ticket: HYB-428
updated: 2026-11-29
---

# Rule

The bulk-table rule ([ui-design.md](../../planning/v1.16/ui-design.md), lines 410-432, row 성능 실패) says a long query either becomes a job or the screen explains the range it supports. The UI never freezes, never repeats full scans and never retries without limit.

# Decision

**Explain the range and continue on a click.** The reads that can run long already stop at a scan budget and return a cursor:

- users (M01)
- access lists and permissions (M02, M03)
- services
- organizations (O01)
- my sessions (M05)

No screen continues on its own; each continues only when the user clicks ([step 1 inventory](step-1-retry-cap.md)). That meets the rule's "or explain the supported range" branch. A job hand-off would add nothing for these reads: each step is bounded, and the user chooses whether to go on. A read without a scan budget, the contracts list, is filed as HYB-439.

# Change

**A new shared part.** `ScanRange` (`apps/console/src/shared/list/ListParts.tsx`) is a status line in English, Korean and Arabic. It says that the search checks up to N records per step, stopped before the end of the list, and may have more matches, and it tells the user to continue or change the filters. The count uses the shared plural helper, including all six Arabic forms. When the budget is unknown, it says only that the search stopped.

**Where it is used:**

| Screen | Range shown | Notes |
| --- | --- | --- |
| M01 users (`PagingArea`) | The page's `scan_budget` | Shown below "Searched up to …" |
| O01 organization member lists (`MoreBar`) | The org page's `scan_budget`, carried through the pages hook | Target and tree pages carry no budget, so they show the general sentence |
| M05 my sessions | The `session_query_scan` setting | Replaces the old wording, which never said how many sessions were examined |

The screens keep their own *Continue searching* buttons. *Clear filters* is still not offered while a scan is stopped, because clearing would widen the search rather than narrow it. The copy asks the user to change the filters instead.

# Verification

- `tsc` is clean. The full console suite passes: 1,619 tests, 0 failures. The new checks cover:
  - `ScanRange` in all three languages, the unknown-range case, and the plural forms (EN 1; AR 2 and 5; KO 1,000);
  - M01's paging area showing the range only when the search stopped;
  - O01's MoreBar showing a known range.
- Rendered regression checks against the sample server:
  - `users-qa`: 164 passed, 0 failed;
  - `organizations-qa`: 278 passed, 0 failed;
  - `m05-sessions-qa`: 91 passed, 0 failed.

  The sample data never reaches a scan budget, so the stopped state itself is covered only by the render tests.
- The owner has not yet accepted the screens.
