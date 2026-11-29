---
title: HYB-448 step 5, M04 toolbar buttons and narrow tabs
status: stable
ticket: HYB-448
updated: 2026-11-29
---

# Finding #6

At 390 px, "Create service account" and Reload stacked at about 210 px: neither natural width nor full width. The Credentials Reload button behaved differently again.

The M04 toolbars used `.live-buttons`, the form-action group, which carries a 24 px top margin and does not stretch. They now use `.live-tools`, the toolbar group used by M01 and M03. Below the narrow breakpoint it stacks full width, with the primary action first. The Credentials Reload button is wrapped in the same group.

# Narrow tabs (found in the re-capture)

The KO capture at 390 px showed "책임자 이관" alone on a second tab row. The reviewer's "tabs fit one row" holds only for EN. M04 now uses the two-column tab grid already used by P01–P03 and M02, giving a 2×2 grid.

# Verification

- `tsc` is clean.
- The rendered checks ran with the HYB-384 setup and fonts served: `service-accounts-qa` 128/0, `m04-state-matrix` passes, `m04-lists-qa` 109/0 and `views-qa --screens M04` 146/0.
- The KO capture at 390 px shows full-width buttons and the 2×2 tabs.

Still open: #5 and #7 to #10, plus the pattern questions A, B and C.
