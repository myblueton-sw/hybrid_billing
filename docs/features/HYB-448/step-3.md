---
title: HYB-448 step 3, M04 heading rhythm
status: stable
ticket: HYB-448
updated: 2026-11-29
---

# Finding #3

A browser probe on main measured the space between the M04 section heading and the filters. Three sources stacked:

| Source | Space |
| --- | --- |
| The heading's bottom margin inside the toolbar | 16 px |
| The toolbar's bottom margin | 16 px |
| The `.live-sections` grid gap | 40 px |

Together they left about 100 px of empty space under the heading.

# Change

On M04 only (`[data-security-screen="M04"]`):
- the toolbar's and the heading's bottom margins are removed;
- the toolbar centres its items.

The 40 px section gap remains as the single rhythm between the heading row and the content. That matches the 40 px the reviewer asked for between sections in #5. The same rule covers the Credentials toolbar.

# Verification

- The rendered checks ran with the HYB-384 setup and fonts served: `service-accounts-qa` 128/0, `m04-lists-qa` 109/0 and `views-qa --screens M04` 146/0.
- The EN capture at 1440 px shows 40 px from the buttons to "Filters".

Still open: #2, #5, #6 and #7 to #10, plus the pattern questions A, B and C.
