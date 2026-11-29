---
title: HYB-443 step 3, M01 list header on two lines
status: stable
ticket: HYB-443
updated: 2026-11-29
---

# Finding #11

The M01 list header put the title, count, order and loaded time on one flex row, so all four wrapped together.

# Change

- The count stays beside the title.
- The order and the loaded time now share one paragraph (`.m01-listmeta`), joined by " · ".
- That paragraph takes a full line of its own (`flex-basis: 100%`).

# Verification

- `tsc` is clean, and the console suite passes 1625/0.
- `users-qa` 164/0, `bulk-removal-qa` 53/0, `list-return-qa` 162/0 and `views-qa --screens M01` 146/0.
- The AR capture at 1440 px shows the count beside the title, with the order and time on the next line.
- The owner has not yet accepted the screen.
