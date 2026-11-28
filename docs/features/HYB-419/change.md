---
title: HYB-419 P02 and P05 say the page is not current after a failed reload
status: stable
ticket: HYB-419
updated: 2026-11-29
---

# Problem

The as-of trace of 2026-11-29 found the following:
- P02 and P05 label their time "Now (UTC)".
- After a failed reload, both keep the earlier page. The old time stays labelled "Now", and the data is not marked as not current.
- P01, P03 and P04 already show the shared stale note (`diagnosticCopy.stale`), which says everything on the screen, including the time, is from the last successful load.

The plan's stale-value rule requires that a kept value is never presented as current.

# Change

P02 (`integrations/Live.tsx`) and P05 (`release-evidence/Live.tsx`) now show the same note as P01:
- It appears whenever a reload has failed while the earlier page is kept (`#p02-stale`, `#p05-stale`, `role="status"`).
- Commands were already disabled in that state: P02 shows its read-only-after-failure note, and P05 disables its commands.

# Verification

- Rendered: after a successful load, the next reload was answered with a routed 503.
  - P02, P05 and P01 each showed the stale note in English, Korean and Arabic.
  - Each kept the earlier page.
- `tsc` is clean, and the console tests pass with 0 failures.
