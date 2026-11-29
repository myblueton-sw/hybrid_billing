---
title: HYB-447 step 2, M03 Effects form alignment
status: stable
ticket: HYB-447
updated: 2026-11-29
---

# Findings handled

- **#4:** the person hint sat between the label and the input, so the Person input started about 44 px below the Data and Customer inputs.
  - `PersonPicker` now puts the hint after the search row, following list-pattern decision L2 (label, then input, then hint). It keeps its `id` and the `aria-describedby` link.
  - The same picker also serves the M03 access request form.
  - "Show effect" now sits in its own full-row container, `.live-effects-run`, below the fields at natural width. The dead `> button` margin rule was removed.
- **#5: no change.** The captured button was the shared disabled primary style, because no person had been chosen.

# Verification

- `tsc` is clean, and the console suite passes 1623 passing tests out of 1628, with 0 failures.
- `m03-permissions-qa` 116/0, `m03-requests-qa` 90/0, `m03-person-picker-qa` 66/0, `m03-catalog-qa` 32/0 and `views-qa --screens M03` 146/0.
- `access-approval-qa` 3/0 with no errors.
  - In the worktree it first failed with "keyboard approval (AssertionError)". The cause was Vite refusing the @fontsource files from the symlinked `node_modules`, which made `failedFonts` non-empty.
  - It also passes on main from the main checkout, and on this branch once Vite was allowed to serve the main checkout's dependency path.
- The EN capture at 1440 px shows the aligned inputs and the button on its own row.

Still open: #6, #7, #9 and #10, the spec mismatches and the pattern questions.
