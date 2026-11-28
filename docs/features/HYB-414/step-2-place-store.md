---
title: HYB-414 step 2 shared place store
status: stable
ticket: HYB-414
updated: 2026-11-29
---

# Change

This step implements decisions D3 and D4 of the [design](design.md).

`apps/console/src/shared/list-place.ts` keeps places in memory only. Nothing is written to browser storage.

**Key.** A place is keyed by workspace, user, audience, mode, scenario, persona, screen, scope and list parameters.

**Size.** The store holds at most 20 places. When it is full, the oldest is dropped first.

**Using a place.** `takePlace` returns a place once and then deletes it.

**Restoring scroll.** `armRestore` starts listening when the user comes back to the list.
- It is cancelled by wheel, key, pointer or touch input.
- It expires after 1,500 ms.
- It returns one of five outcomes: restored, gone, beyond, cancelled or expired.

**When the store is cleared.**
- `Service.tsx` `setSession` calls `clearPlaces()` whenever `identityChanged` is true: a session end, a new sign-in, or a different user, workspace or CSRF value.
- The independent review traced every session change through `setSession`:
  - a revocation detected inside a screen, through `subscribeAuthenticationLoss` and `retireAuthentication`;
  - reauthentication sign-out;
  - sign-in;
  - `current()`.
- Sign-out also reloads the page. Step-up keeps the same identity.
- `App.tsx` also clears the store when the audience, persona, scenario or mode changes.

No screen uses the store yet.

# Obligations for an adopting screen (step 3 onwards)

From the review:
- **Save on open only.** Save a place when an object is opened, never in a mount effect. A child effect that runs in the same commit as an audience or persona change would be cleared by App.
- **Pass the real scroll element.** The scroll offset is computed from rectangles relative to the viewport. If `document.documentElement` were passed, the delta would always be 0.
- **Dispose on unmount.** Call `dispose` when the list unmounts. Expiry is checked only when `run` is called; there is no timer.

# Verification

- `tsc` clean.
- Six unit tests cover:
  - the exact-context key and one-time take;
  - the cap and clear;
  - refusal of invalid input;
  - the restore math;
  - each interrupt, and expiry;
  - the identity-change rule.
- Console suite: 1,596 tests, 1,591 pass, 0 fail.
- Rendered checks that scan storage or sessions, all with 0 failed:

| Check | Passed |
| --- | --- |
| `entry-qa` | 64 |
| `service-accounts-qa` | 128, including 21 storage checks |
| `m05-sessions-qa` | 91 |

- Independent review: pass, with no blocking findings.
  - Its finding 6 is still open: nothing tests that `setSession` and the App effect really clear the store. That test belongs to step 6, which is a browser check: save a place, sign out or switch persona, return, and confirm that nothing is restored.
