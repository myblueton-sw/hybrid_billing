---
title: HYB-414 step 3c, O02 narrow screens return to their list place
status: stable
ticket: HYB-414
updated: 2026-11-29
---

# Change

This step applies D2 to D4 of the [design](design.md) to O02 Organization changes on narrow screens. Split layouts keep the list mounted and are unchanged.

**Opening a plan on a narrow screen**
- Opening a plan while the list is visible saves the place of `.live-list [data-plan]`.
- A plan left in the address is first removed from the current entry. It can be left by a wide selection followed by a resize, or by arriving after a proposal.
- `openObject("O02", {plan})` then pushes a marked entry.

**Leaving the plan**
- The back control closes through `closeObject` with `plan` removed.
- Browser Back is handled when `plan` goes from set to unset while the detail is shown.
- After a return, the plan is scrolled back to its place and focused.

**Behaviour changes**
- After Back, the list row no longer shows "Selected".
- Widening the window after Back no longer reopens the plan in split view.
- The reviewer accepted both.

# Verification

- `tsc` is clean. The console suite runs 1,596 tests: 1,591 pass and 0 fail.
- `list-return-qa`: 121 passed, 0 failed.
  - **O02 at 390×360 in EN, KO and AR.** It adds six synthetic sealed plans to the plans response through a routed handler, because the sample has no plans. It checks:
    - a marked entry;
    - the back control and browser Back, with the detail scrolled to the top first;
    - focus and position.
  - **Wide-to-narrow case in EN and AR.** It checks that browser Back returns to the list, not to the earlier plan.
- `organization-changes-qa`: 313 passed. O02 `views-qa`: 98 passed. Both had 0 failures.
- **Planted defects:**
  - A no-op scroll failed the browser-Back position checks.
  - Removing the leftover-plan strip failed the wide-to-narrow checks.
- **Independent review:** failed with one blocking finding, the leftover `plan`, which is now fixed. Its finding 3 also led to removing a dirty-state guard that never took effect. The re-review passed.

# Limitations

- The not-found path still leaves its marker entry, so Back needs one extra step there.
- A marker entry that is replaced keeps its earlier list hash. This is shared-helper behaviour.
