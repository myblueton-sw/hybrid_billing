---
title: HYB-69 entry screen columns
status: stable
ticket: HYB-69
updated: 2026-11-28
---

# Decision

The owner decided on 2026-11-28 how the entry screen's columns are laid out, answering the HB-67 review item for HYB-69:
- an action column of 440 px;
- a context column of 400 px, side by side;
- stacked on narrow screens;
- the same frame for sign-in and invitation.

The earlier 40/60 split had been rejected.

# What was found

- The planning app no longer mounts the old `EntryShell` and `entry-start` screen named in this ticket.
- `#entry-start`, `#/login`, `#/activate` and `#/recover` all render the shared access entry, `identity/pages/access-entry/Screen.tsx`.
- Its layout was `0.85fr / 1.15fr`, about 42/58, which is effectively the rejected split. Context came first and the action form second.

# Change

| Item | Before | After |
| --- | --- | --- |
| Layout (`screen-ui/security.css`) | `0.85fr / 1.15fr` | `minmax(0, 440px) minmax(0, 400px)`, aligned to the start with a 48 px gap |
| Source order | Context first | Action section first, then context |
| Narrow screens | Single column | Unchanged: single column below 1,024 px |

Putting the action section first in the source keeps the reading order and keyboard order the same as the visual order. The decision's illustration places the action on the left. This one component serves L01, L02 and L03, so sign-in and invitation get the same frame.

# Verification

- `tsc` clean. Console tests: 1,517 total, 1,512 pass, 0 fail, 5 skipped.
- Rendered, with no horizontal overflow in any case:

| Screen | Language, width | Action column | Context column |
| --- | --- | --- | --- |
| `/login`, `/activate`, `/recover` | English 1440 | 440 px at x=101 | 400 px at x=589 |
| `/login` | Arabic 1440 | Mirrored: 440 px on the right | 400 px on its left |
| `/login` | Korean 1024 | 433 px | 400 px |
| `/login` | English 390 | Single column | Single column |

- `entry-qa` and `remaining-qa` fail on main as well, before this change. `entry-qa` waits for the unmounted old entry shell, and `remaining-qa` hits a screenshot timeout. Both are recorded in a separate ticket.

# Limits

The owner's screen review of L01–L03 is still required. The field-error items of HYB-70 and HYB-71 are not part of this change.
