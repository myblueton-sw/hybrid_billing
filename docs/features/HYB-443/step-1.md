---
title: HYB-443 step 1, M01 selection wording, invitation order and sign-in column
status: stable
ticket: HYB-443
updated: 2026-11-29
---

# Fixed

This step fixes three of the findings that the HYB-442 design review left open.

| # | Finding | Fix |
| --- | --- | --- |
| 7 | The selection line said "select everyone who matches" while the button said "Select everyone in the list" | `m.none(l, filtered)` now matches the button. With filters applied it says "…everyone who matches these filters"; with none, "…everyone in the list". `SelectionBar` takes `filtered` from the applied filter count. |
| 8 (part) | The invitations tab said "Departed people last", which cannot apply to invitations | The invitations tab says only "By login." (`fc.orderLogin`). |
| 4 | Sign-in setup wrapped to three lines | At desktop width, with checkboxes shown, the users tab gives the sign-in setup column 24%. It is the second-last column, because the last one is a column hidden at narrow widths. The value now fits in two lines, and the date stays whole. |

# Still open in HYB-443

- #5 filter grid;
- #6 sign-in method note placement;
- #8 the "Invitation expires —" pairing;
- #9 selection controls at 390 px;
- #10 revocation tab layout;
- #11 list header lines;
- #12 the "You" marker;
- the spec mismatches.

# Verification

- `tsc` is clean, and the console suite passes (1625/0). A new render test checks both sentence variants in EN, KO and AR.
- `users-qa` passes 164/0, `bulk-removal-qa` 53/0 and `views-qa --screens M01` 130/0.
- New EN and KO captures of the users tab show the agreeing sentence and the two-line sign-in setup.
- The owner has not yet accepted the screen.
