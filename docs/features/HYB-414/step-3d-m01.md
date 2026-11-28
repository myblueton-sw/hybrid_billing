---
title: HYB-414 step 3d, M01 narrow screens return to their list place
status: stable
ticket: HYB-414
updated: 2026-11-29
---

# Change

This step applies D2 to D4 of the [design](design.md) to M01 Users on narrow screens. Wide layouts keep the list mounted and are unchanged.

**Opening a user.** When the list is visible, opening a user does two things:
- saves the place of `.live-open[data-user-id]`, keyed by M01's `filterKeys`;
- pushes a marked entry that carries `m01-step=detail`.

**Leaving the detail.**
- The close control uses `closeObject` when that parameter is present.
- Browser Back is handled when the parameter disappears while the panel is open. The panel closes and the row gets focus.

**Cleanup and restore.**
- A leftover `m01-step` is removed on arrival and on every view change.
- After a return, the row is scrolled back to its place and focused.

Loaded "show more" pages and the bulk selection stay in the screen's state, so they survive the round trip.

# Verification

- `tsc` is clean. Console suite: 1,596 tests, 1,591 pass, 0 fail.
- `list-return-qa`: 152 passed, 0 failed.
  - M01 at 390×360 in EN, KO and AR checks the marked entry, the back control and browser Back with the detail scrolled to the top first, focus, and position.
  - A leftover-parameter case runs in EN and AR.
- Other M01 checks, all with 0 failures:
  - `users-qa`: 164 passed;
  - `members-qa`: 73 passed;
  - M01 `views-qa`: 98 passed.
- A no-op scroll was planted. It failed the M01 browser-Back position checks.
- Independent review: pass, with no blocking findings.

# Limitations

These come from the review. None is blocking.

- **Back from a form.** Browser Back from a form inside the panel, such as Confirm, a period form or a one-time-link pickup, closes the whole panel. Any typed reason, and the one-time link, are dropped. M01 reports no unsaved state, so no prompt appears. Before this change, Back left M01 altogether.
- **Dead Back steps.** Each of these leaves the marker behind, so the next Back needs one extra step:
  - the "user no longer present" path;
  - leaving through a job or a tab.
- **No marker.** A detail reached through Create and then Pickup has no marker, and neither has one reached after a wide-to-narrow resize. Browser Back from there leaves M01.
