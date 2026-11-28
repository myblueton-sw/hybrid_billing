---
title: HYB-415 scope change resets for every declared scope key
status: stable
ticket: HYB-415
updated: 2026-11-29
---

# Decision

On 2026-11-29 the owner decided that each screen keeps its own scope controls, and that the common scope rules are added as a shared base. This change is step 1 of that base.

# Problem

`screenKey` in `App.tsx` reacts to scope changes:
- it clears the unsaved-input flag;
- it moves focus to the main region;
- it re-registers the navigation guard;
- for planning candidates and the overview, it remounts the screen.

It covered `scope`, `le`, `period` and `ccy`. It did not cover `customer`, `contract` or `asof`, even though 46 screens declare these as `scopeKeys`.

The change review corrected one premise. The remaining screens and screen groups already remount on these keys through their own keys (`RemainingScreens.tsx`, `screen-groups/*.tsx`). For them, the gap was the flag, focus and guard behaviour, not the remount.

# Change

`shared/scope-signature.ts` defines `scopeSignature(screen, declared, query)`.
- It canonicalises the query (U01 and U02 aliases).
- It keeps `scope`, `le`, `customer`, `contract`, `period`, `ccy` and `asof`, plus any key the screen declares.
- It drops `lang`; language never changes scope.
- It drops a key that a screen uses as its own row selection (`ownSelection`). Today that is O03 → `contract`.

`profile` and `mode` are not part of the signature:
- No screen declares `profile` as scope, and P05 uses it as its selected row.
- `mode` is already keyed separately.

`screenKey` uses the signature in place of the explicit `period`, `le` and `ccy`.

# Verification

- `tsc` is clean.
- Console tests: 1,545 total, 1,540 pass, 0 fail, 5 skipped. The signature tests cover:
  - every kept key;
  - `lang` ignored;
  - unrelated keys and aliases;
  - a declared extra key;
  - the O03 selection exclusion;
  - P05 `profile`;
  - `mode`.
- Rendered checks:
  - `views-qa`, EN 1440 and AR 320: 994 passed, 0 failed;
  - the O03 outcome explorer, which selects contract rows: 63 passed, 0 failed;
  - `entry-qa`: 64 passed;
  - `remaining-qa`: 876 passed.
- `billing-runs-qa`, `approval-inbox-qa`, `evidence-qa` and `collected-source-qa` fail identically on a build of main. They need their own service setup, so the failures pre-exist this change.
- Independent change review: pass, with the `profile` condition taken.

# Next steps of the shared base

- A display of the as-of time and freshness.
- A check that only permitted scopes are offered, per screen.
