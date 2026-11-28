---
title: HYB-414 step 5a, P02–P05 links keep the list's address state
status: stable
ticket: HYB-414
updated: 2026-11-29
---

# Finding

Read on main, 2026-11-29. The inventory reported a problem in P02–P05: their links rebuild the address from `lang` and `view` only, through the `href` helpers in each `live-format.tsx`.

Most of what those links drop is an object selection: `path`, `artifact`, `proposal`, `requirement` and the installation `profile`. A link to another view or a close link should drop these. Only one link drops list state that should survive.

The P05 requirement detail closes to `href(l, "requirements")` (`release-evidence/LiveRequirements.tsx`). That discards the compared build pair (`from`, `to`) set in the compare block, so closing a requirement resets the comparison.

# Change

The P05 requirement detail now receives the current `from` and `to` from the selection, and its close link keeps them. The split and step layouts both pass them.

P02 to P04 keep no list filter in the address, so they need no change.

# Verification

- `tsc` clean. Console suite: 1,597 tests, 1,592 pass, 0 fail.
- New render test in `release-evidence/live-model.test.ts`. In split and step mode, every close link to the list carries `from=0.0.1` and `to=0.0.2`. Without a pair, none carries `from`.
- Planting the old close target failed that test.
- P05 `views-qa` in EN 1440, KO 1440 and AR 320: 122 passed, 0 failed.
- Not independently reviewed. The change is a navigation link with no amount, tenant, permission or contract change.
