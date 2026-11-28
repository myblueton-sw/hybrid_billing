---
title: HYB-78 step 2 shared job progress for bulk changes
status: stable
ticket: HYB-78
updated: 2026-11-29
---

# Basis

This step implements three rows of the bulk-table contract: [ui-design.md](../../planning/v1.16/ui-design.md), lines 410–432.

| Row | Requires |
| --- | --- |
| 일괄 변경 | Job ID, current stage, fixed denominator, count per state and resumable range. |
| 진행률 | While the received total is unknown, only processed count, file count and watermark. No unfounded percentage or ETA. |
| 취소 | Cancelling before start, stopping unconfirmed execution and items already applied externally are kept apart. Cancellation accepted does not mean every item is cancelled. |

The model is the M01 revocation job display (`users/RevocationJobs.tsx`). The part reuses the shared state view's `JobState`, `Counts`, `partialBalanced` and count words.

# Change

New shared part: `apps/console/src/shared/job-progress/`. It is display only.

**Fixed denominator.**
- Shows "{done} of {total} processed", where done is targets minus unprocessed. It also shows the targets, succeeded, held, failed and unprocessed counts.
- Only whole, non-negative counts that balance are shown. Otherwise the shared "do not add up" text replaces them.
- No percentage or finish time is computed. A source test guards this.

**Open denominator.**
- Says the total is not yet known. Shows the processed count, the file count and the watermark.
- Invalid counts say so instead of disappearing.

**Cancellation.**
- A request is shown as requested and not yet accepted.
- Accepted cancellation says that this does not mean every item was cancelled. Three counts are shown apart:
  - cancelled before running;
  - still stopping;
  - already applied externally, which cancellation cannot undo.
- The cancel counts must fit the job counts, or they are withheld with a reason:
  - cancelled + stopping ≤ unprocessed;
  - applied ≤ processed;
  - the progress itself must be valid.

No screen adopts the part yet.

# Verification

- `tsc` clean. Nine job progress tests pass. Console suite: 1,568 tests, 1,563 pass, 0 fail.
- A planted percentage failed two tests, and so did removing the balance check.
- Independent review first failed, with two blocking findings:
  - cancel counts were shown beside unbalanced counts;
  - `applied` had no bound.
- Both were fixed, together with findings 3, 5 and 6, and the re-review passed. Its two notes were taken:
  - broader wording for withheld cancel counts;
  - no nested live region.
