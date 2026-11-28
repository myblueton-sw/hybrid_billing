---
title: HYB-410 repaired entry and remaining-screen checks
status: stable
ticket: HYB-410
updated: 2026-11-28
---

# Problem

Both checks failed on main before any change.

| Check | Failure |
| --- | --- |
| `entry-qa` | Drove the old entry shell (`.entry-main-action`, workspace scope, bootstrap and verification screens). The planning app no longer mounts it, so the check failed at its first step. |
| `remaining-qa` | Ended in a full-page screenshot timeout, and required `dist/build-manifest.json` to exist. |

# Change

**`tools/entry-qa.mjs`** is rewritten for the shared access entry that now renders L01–L03 (`#/login` method and multi-factor views, `#/activate`, `#/recover`). It runs in English, Korean and Arabic at 1440 and checks that:
- the action column is 440 px, placed before a 400 px context column (mirrored in Arabic), with no overflow (HYB-69);
- an empty check marks the fields, describes each one, focuses the first and states the problem (HYB-70);
- typing clears the marks;
- entered values that look sensitive are not stored in `localStorage` or `sessionStorage`;
- Clear empties every field;
- at 390 px the columns stack, and at 1,024 px (Korean) they fit;
- no request other than a read of this origin is sent, and no page error occurs.

**`tools/remaining-qa.mjs`:**
- Screenshots are taken of the viewport with a 15 s limit. A timeout is recorded as a finding instead of aborting the run.
- A missing build manifest is recorded as "not built".
- It is meant to run against the built preview (`npm run build`, then `vite preview --port 8807`). Against the development server, its font check reports every view.

# Verification

| Check | Server | Result |
| --- | --- | --- |
| `entry-qa` | Development | 64 passed, 0 failed |
| `entry-qa` | Built preview | 64 passed, 0 failed |
| `remaining-qa` | Built preview | 876 checks, 876 passed, no findings |
