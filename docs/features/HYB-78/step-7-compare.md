---
title: HYB-78 step 7 shared compare
status: stable
ticket: HYB-78
updated: 2026-11-29
---

# Basis

[screen-structure.md](../HB-72/screen-structure.md) sets the rule: a comparison is before/after or side-by-side, with a fixed revision on both sides. B08's source-read comparison (`billing-runs/ViewPanels.tsx` `Comparison`) is the existing local model. It already refuses incompatible baselines and stale reads.

# Change

New shared part `apps/console/src/shared/compare/`.

**Both sides.** Each side shows its label, fixed revision and read time.

**When no comparison is shown.** The part shows no rows and names the reason when:
- either side has no revision;
- both sides have the same revision;
- the two sides cover different scopes.

**Rows.** Each row is supplied by the adopting screen and shows the item, the before value, the after value and the change. The part computes no differences; a source test guards this. A value absent on one side is named as such, and an unstated change says "Not stated".

No screen adopts the part yet. B08 keeps its own comparison until it is migrated.

# Verification

- `tsc` is clean.
- Console suite: 1,583 tests, 1,578 pass, 0 fail.
- Three render tests:
  - both sides and absent values, in EN, KO and AR;
  - every refusal, with no table shown;
  - no arithmetic.
- Removing the same-revision check failed a test.
- Not independently reviewed: this is a display frame, with no amount arithmetic, tenant, permission or contract change. The KO and AR wording awaits terminology review.
