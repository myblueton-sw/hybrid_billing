---
title: HYB-429 a restored list place survives the browser's own scroll restoration
status: stable
ticket: HYB-429
updated: 2026-11-29
---

# Problem

The browser check `tools/list-return-qa.mjs` sometimes failed the O01 EN position checks. Forced cold starts (`vite --force`) reproduced it in about one run in three. The values were always 378 → 159, which is where the row sits with the page scrolled to the top.

To find the cause, the restore path was instrumented temporarily: the popstate return detection, the arm, the place lookup and the outcome. In a failing run every step succeeded:
- the return was detected;
- the place was found;
- `armRestore.run` returned "restored".

So something scrolled the page back to the top *after* the restore. That fits Chrome's own scroll restoration for same-document history traversal (`history.scrollRestoration = "auto"`). It applies the scroll stored for the entry asynchronously, and its timing varies on a cold start. Earlier, while closing, the list entry had been replaced with `replaceState`, so the scroll Chrome stored for it is the top of the page.

The cause is inferred from this trace. The browser's internal timing was not observed directly.

# Change

`shared/list-place.ts`: after a successful restore, `armRestore` applies the place again twice more:
- on the next animation frame;
- after 120 ms.

The same interrupts still apply: wheel, key, pointer or touch input stops the reapplication, so the restore never fights the user. The listeners are removed after the last reapplication. Schedulers are injectable for tests and are skipped where `requestAnimationFrame` does not exist.

No screen code changed, so O03, O01, O02 and M01 all pick up the change.

# Verification

- `tsc` clean. Console suite: 1,598 tests, 1,593 pass, 0 fail.
- New unit test: a place reset after the restore is applied again by a scheduled step, and a wheel event in between stops it.
- Forced cold runs of `list-return-qa`:

| | Failing runs |
| --- | --- |
| Before the fix (this session) | 2 of 11, plus 2 earlier warm-start failures |
| After the fix | 0 of 6, each 158 of 158 |

- Because the failure is intermittent, it cannot be made to fail on demand. The mechanism is covered by the unit test instead.
- Not independently reviewed. The change adds timed reapplication to an already reviewed shared part, behind the existing input interrupts.
