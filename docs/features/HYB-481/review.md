---
type: Review
title: HYB-481 reviews
description: Records the independent reviews of HYB-481 first-goal steps, with scope, outcome and remaining conditions.
status: stable
ticket: HYB-481
updated: 2026-12-06
tags: [HYB-481, review]
sources:
  - resource: step3-design.md
---

# HYB-481 reviews

## Step 2a: customer, billing-profile and attribution commands

- **Scope:** the first review covered the step 2a commit. The bounded re-review covered commit d48f577d (C1 and the P3 corrections) on base 99a3e791, before the rebase onto 9186ddef.
- **Class:** independent tenant and data-integrity review.
- **Outcome:** PASS. C1 (journal-first writes with a clean oversize refusal) is fixed, and all four P3 items are fixed. The first review's findings table is in `design.md` section 6.
- **Verified:**
  - Every write path appends before it applies.
  - `Admissible` and `Activate` run under the same domain lock.
  - The oversize and full-journal paths do not mark the journal failed.
  - Replay is keyed to the boot workspace.
  - The test changes only add tests. The single exception is the expected hold-table count.
- **Notes:**
  - **N1 (fixed):** `Admissible` updates diagnostic violations, and the design wording now says so.
  - **N2 (residual):** replay does not re-check name and currency form.
  - **N3 (residual):** replay depends on the same start mode.
  - **N4 (residual):** view-group draft labels are not journaled.

## Step 3: input review over counted normalize runs

- **Scope:** commit 36a9a8cd on base 99a3e791, plus the R1 documentation fix.
- **Class:** independent financial, tenant and public-contract review.
- **Outcome:** PASS, no blocking findings.
- **Verified:** counted-path recheck at use; the synthetic comparison unchanged; workspace scoping, the `run_reconciliation` permission and the preparer rule; exact amounts under the FOCUS profile; no test or guard removed. HYB-189 conditions C1, C2 and C3 are met.
- **Tests run by the reviewer:** targeted server tests and the guard set passed. The full suite and `-race` were not run by the reviewer.

### Conditions

- **R1 (fixed):** the `input.prepare` row was added to the command contract, and the design statement on pins was corrected.
- **R2 (residual):** a mistyped entered total locks that provider document revision. A correction path for entered documents is still open.
- **R3 (residual):** unexpected reconcile errors on prepare map to the retryable `dependency_unavailable`.
- **R4 (carried to steps 4 and 5):** `costField` relies on capture re-running `fields(b)` and the target check. Allowing FOCUS targets in capture must apply class, SKU and quantity validation to the FOCUS target, and that change needs a re-review. A preparer confirming their own review is refused with `permission_denied`.
