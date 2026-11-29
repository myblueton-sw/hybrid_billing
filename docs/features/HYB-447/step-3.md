---
title: HYB-447 step 3, remaining M03 findings and owner questions
status: stable
ticket: HYB-447
updated: 2026-11-29
---

# Not changed, with reasons

- **#6:** the Effects labels use 16/600, the console's standard form-label style. The 14/600 labels belong to the shared filter panel, and Effects is a query form, not a filter panel.
- **#7:** the gap above "Choose a person…" comes from the preview note's separator padding plus the shared `.live-empty` padding. Changing the shared padding would move empty states on every M-screen, and the gain is small.
- **#9:** Support keeps "Go to Grants", matching the M02 Recovery and Sync states, which point to the place where the related task lives.
- **#10:** the grey Grants tab in the 390 px capture is the pointer-hover state left over from the capture run.

# For the owner's screen review

**Spec mismatches**

- Effects shows one data kind at a time, not a view, export, calculation, approval and issuance matrix.
- No list-detail split is visible at desktop width.
- The Roles and Support tabs are truthful pre-launch blocks.
- The reference time and the main action sit per list, not fixed under the title.

**Pattern questions**

- Grant cards at 390 px are about 600 px tall. The reviewer suggests a two-column label/value grid for short fields.
- The 20rem cap on filter fields leaves about 30% of the width empty at 1440 px.

All four of these need an owner decision or a revision of the list pattern.

# Status

Steps 1 and 2 are merged (PRs 623 and 624). M03 awaits owner screen acceptance.
