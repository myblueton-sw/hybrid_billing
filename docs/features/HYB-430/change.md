---
title: HYB-430 a language change replaces the current entry
status: stable
ticket: HYB-430
updated: 2026-11-29
---

# Problem

The HYB-414 step 3a review found a history problem with the language switch in the App shell, which runs through `changeScope({ lang })`. The switch pushed a plain entry with `location.hash =`.

When an object was open (an O03 contract, or O01, O02 or M01 on narrow screens), that plain entry sat on top of the object's marked entry. Closing the object then replaced the plain entry, and browser Back reopened the object.

Language is not part of the scope signature (`shared/scope-signature.ts` drops `lang`), so it should not create history.

# Change

In `app/App.tsx`, `changeScope` handles a change whose only key is `lang` differently:
- it replaces the current entry with `history.replaceState(history.state, "", url)`;
- it then dispatches `hashchange`.

This keeps the object marker, so closing and Back still work. Every other scope change still pushes. The dirty guard (`canLeave`) still runs first.

One behaviour changes, and the review accepted it: on list screens, Back no longer steps back to the previous language.

# Verification

- `tsc` clean. Console suite: 1,598 tests, 1,593 pass, 0 fail.
- `tools/list-return-qa.mjs`: 162 passed, 0 failed. The new O03 case runs at 1440 px:
  1. Open a contract.
  2. Switch to 한국어 with `#language`.
  3. The contract stays open and the entry keeps its marker.
  4. Close it.
  5. Back does not reopen the contract.
- Planting the old push failed two checks; Back reopened `contract=sample-contract-02`.
- `browser-qa` and `planning-qa` time out at their first step on main and on this branch alike. That is filed as HYB-431, so neither check verified this change.
- Independent review: pass, with no blocking findings. Its note on an empty `changes` object was taken: an empty change no longer takes the replace path.
