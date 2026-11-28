---
title: HYB-421 O02 closed-plan detail shows its own read time
status: stable
ticket: HYB-421
updated: 2026-11-29
---

# Problem

The HYB-416 review found that a closed plan opened from the loaded history (`history.rows`, read later through `api.closedPlans`) showed only the scope bar's read time. That is the time of the plans page, not the time the closed plan was read.

# Change

- `admin.ts`: `ClosedPlansPage.server_time`, kept only when a string. The server already returned it.
- `changes/Live.tsx`:
  - remembers each closed-plans fetch's read time per plan;
  - when the selected plan came from that history rather than the plans page, both detail panels show "Read at (UTC)" from that fetch (`ReadAt`), or "Not available".
- Open plans and first-page closed plans come from the plans page, so they keep the scope bar's time alone.

# Not in this change

The further changed-member pages (`planMembers`) also return a read time. Those members belong to a sealed plan. Whether a per-page time is still required is left to HYB-422.

# Verification

- `tsc` clean. Console tests: 1,548 total, 1,543 pass, 0 fail. The parser test checks the string case and the non-string fallback.
- `organization-changes-qa`: 313 passed, 0 failed.
- `views-qa` for O02 in EN 1440 and AR 320: 66 passed, 0 failed.
- The sample data has too few closed plans to need a later history fetch. So the new line was not rendered with data in the browser.
