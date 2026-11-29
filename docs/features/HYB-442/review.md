---
title: HYB-442, M01 users screen refinement, first pass
status: stable
ticket: HYB-442
updated: 2026-11-29
---

# Review

The ui-designer role reviewed rendered captures of all four M01 tabs: users, invitations, membership and revocation. The captures cover EN, KO and AR at 1440 px and EN and KO at 390 px, all from the sample server. The review reported 12 findings and some spec mismatches.

# Fixed in this pass (the three must findings)

| # | Finding | Fix |
| --- | --- | --- |
| 1 | In Arabic, the "loaded at" time was forced left to right and its parts rendered in the wrong order | The time is no longer forced left to right; its direction follows the locale |
| 2 | The revocation tab showed times in the browser's local zone and in a different format, unlike the users tab | Both tabs now use one UTC formatter (`serverStamp`, moved to `Stamp.tsx`). This covers "loaded at" and the line about lists not kept, which also gained its full stop |
| 3 | The Arabic title and the revocation tab used الإلغاء (cancel) instead of the glossary's الإبطال | Both use الإبطال (`src/planning/copy.ts`). The shared revocation tab label changes on every screen that uses it |

# Open

The remaining findings (#4 to #12) and the spec mismatches are filed as HYB-443.

# Verification

- `tsc` is clean.
- The console suite passes: 1625 tests, 0 failed.
- Rendered checks: `users-qa` 164/0, `bulk-removal-qa` 53/0, `views-qa --screens M01` 130/0.
- A new Arabic capture of the revocation tab shows الإبطال and the UTC time in the correct order.
- The owner has not yet accepted the screen.
