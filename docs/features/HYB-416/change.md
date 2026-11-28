---
title: HYB-416 O02 shows when its data was read
status: stable
ticket: HYB-416
updated: 2026-11-29
---

# Problem

The as-of trace of 2026-11-29 found that O02 organization changes showed no time the data was read: not in its scope bar, its plan detail or its approval view. People approve or discard plans there that change amounts, publication and ERP.

The plan requires two things:
- the scope bar shows the as-of time and freshness (HB-72 scope rule);
- a kept value is never presented as current (ui-design.md, stale value).

# Change

**Server.** In `apps/api/server/relplans.go`, the open-plans page gains `server_time`.
- It is taken from the same single clock reading that the page uses for its effective-date checks.
- It has the same name and format as the existing `closedPlansPage.server_time`.
- The field is additive. Under the owner's rule of 2026-11-24, an additive read field proceeds with independent review.

**Console parser.** `apps/console/src/service/admin.ts` keeps `server_time` only when it is a string.

**O02 scope bar.** It shows "Read at (UTC)" (`ReadAt`), or "Not available" when the time is absent. The bar sits above every view, including plan detail and approval.
- For open plans, the detail comes from the same snapshot, so one read time is correct.
- After a failed reload, the old time stays alongside the existing kept-value alert.

**Binding record.** `docs/ui/screen-binding-fields/organizations.md` lists the field and the current lines.

# Verification

- Go: relplans and related tests pass, including a new check that the page carries `server_time`.
- Console:
  - `tsc` clean;
  - 1,547 tests, 1,542 pass, 0 fail;
  - new tests for the parser (string, and non-string falls back to "");
  - new render tests for `ReadAt` (time shown, or "Not available") in EN, KO and AR.
- Rendered:
  - `organization-changes-qa`: 313 passed, 0 failed;
  - `views-qa` for O02 in EN 1440, KO 1440 and AR 320: 98 passed, 0 failed.
- Independent review: pass, with C1 (binding record) and C2 (render tests). Both were taken.

# Follow-up

HYB-421: closed-plan detail and changed-member pages should show their own read time.
