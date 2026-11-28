---
title: HYB-78 step 6 shared timeline
status: stable
ticket: HYB-78
updated: 2026-11-29
---

# Basis

The timeline rule is in [screen-structure.md](../HB-72/screen-structure.md): each event carries its actual time, received time, actor type (person, AI or automation), revision and reason. The [foundation trace](../HB-72/foundation-trace.md) pointed to `shared/KeptHistory.tsx` (P01–P05) as the nearest local equivalent. That component pages older kept rows. It is not an event timeline, so it stays as it is.

# Change

New shared part: `apps/console/src/shared/timeline/`. It lists events in the order the service recorded them, and the screen says so.

Each event shows:
- its title;
- the time it occurred and the time it was received, both in UTC, with a mark when it was received later than it occurred;
- the actor type and the actor;
- the revision;
- the reason.

Missing facts say "Not recorded". An actor type the part does not know is named as not recorded. An empty range says it has no events. The heading level and the region label come from the adopting screen.

No screen adopts the part yet.

# Verification

- `tsc` clean. Console suite: 1,580 tests, 1,575 pass, 0 fail.
- Three render tests cover:
  - every fact and actor type, in EN, KO and AR;
  - the received-late mark;
  - missing facts and an unknown actor;
  - an empty range;
  - comparison of real instants.
- Removing the revision row failed two tests.
- Not independently reviewed: this is a display part, with no amount, tenant, permission or contract change. The KO and AR wording awaits terminology review.
