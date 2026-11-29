---
title: HYB-435, the P05 cut-list check follows the proposal history
status: stable
ticket: HYB-435
updated: 2026-11-29
---

# Problem

`apps/console/tools/capped-lists-qa.mjs` failed 6 of 80 checks on main, once for each language (EN, KO, AR) at each of two widths (1440 and 390). The failing check was "P05 decisions with a cut list mark their counts as shown and say older proposals may be missing".

# Cause

The check was written for HYB-352 on 2026-11-24. HYB-305, on 2026-11-25, added `proposal_history` to the P05 decisions.

When the screen has that history, it knows the closed count. It no longer shows the line that says older waiting proposals may be missing. Only the closed heading says "shown", and only when the history total is larger than the list (`LiveDecisions.tsx:233-253`). `live-model.test.ts:893` asserts this.

The check cut every list but kept the history, so it expected behaviour that the screen had correctly dropped. The check was out of date; the screen was right.

# Change

The check now covers the two cases separately:

1. **The history is absent.** The check cuts every list and sets the history to null. Both counts say "shown", and the line about older proposals appears. This is the original intent of the check.
2. **The history total is larger than the list.** Only the closed count says "shown". The waiting count stays plain, and the line about older proposals does not appear. This case is new: one check for each language at each width.

# Verification

- `capped-lists-qa` passes all 86 checks.
- I made the closed heading ignore a cut history on purpose. The new case then failed 6 times, so it catches that fault. I restored the code afterwards.
- No product code changed.
