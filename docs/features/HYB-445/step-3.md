---
title: HYB-445 step 3, M02 narrow tabs and the empty-list finding
status: stable
ticket: HYB-445
updated: 2026-11-29
---

# Finding #7

At 390 px the six M02 tabs wrapped onto two uneven rows, and the last tab sat alone. Below 768 px they now form a two-column grid with 44 px targets. This is the override P01, P02 and P03 already use, applied with `.planning-main:has([data-security-screen="M02"])`. The reviewer suggested a horizontal scroll instead; the existing console pattern was kept for consistency.

# Finding #3: no change

The reviewer suggested hiding the reference time and the pager on empty lists. `docs/ui/design-system/list-pattern.md` requires a summary line with a reference time on every list (item 4), and a pager (item 7). `m02-lists-qa` asserts the reference time on empty sections. Changing this would mean revising the shared list pattern, so it is left for the owner's screen review.

# Verification

- `authentication-qa` 56/0, `m02-lists-qa` 206/0, `m02-detail-qa` 100/0, `views-qa --screens M02` 218/0, and `--screens M01` 146/0 as a control.
- The KO capture at 390 px shows the 3×2 tab grid.

Still open: #8 to #12 and the spec mismatches.
