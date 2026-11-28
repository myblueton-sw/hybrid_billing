---
title: HYB-414 step 3a, O03 returns to its list place
status: stable
ticket: HYB-414
updated: 2026-11-29
---

# Change

This step applies D2–D4 of the [design](design.md) to O03 Contracts, the first screen to adopt them.

## Shared history: `apps/console/src/shared/object-history.ts`

**Opening.** `openObject` pushes an entry marked `{hb, screen, list}`, where `list` is the hash of the list entry. If an object of the same screen is already open, it replaces the entry instead of pushing, as when switching contracts on the rail.

**Closing.** `closeObject` steps back to the list entry when the current entry is marked. If filters changed while the object was open, it then puts the current list address on that entry. Otherwise it replaces the current entry with the list address. A second close is ignored while one is in progress.

**What counts as a return.** A popstate counts only when it leaves a marked entry and lands exactly on that entry's list hash, or on the pending list address. Any other popstate clears the return. This excludes three cases:
- leaving for another screen, since Chrome fires popstate on a `location.hash` assignment;
- a language change while a contract is open;
- a fresh visit from the menu.

## Place context: `apps/console/src/shared/list-place.ts`

- `setPlaceFrame` is set during the App render, so children read the current audience, persona, scenario and mode.
- `placeContext` builds the place key.
- `pageScroller` scrolls the page instantly. The page itself is the scroll container; only the navigation scrolls on its own.

## O03 Contracts: `contracts/Live.tsx`

**Saving.** Rows carry `data-place`. When a contract is opened from the bare list, the row's place is saved, keyed by the list parameters `on`, `state`, `settlement`, `path` and `buyer`.

**Closing.** The back, show-all and not-found controls close through `closeObject`.

**Returning.** After a return, the restore is armed. It runs once the page data is present:
- **Restored:** the row's button gets focus.
- **Gone:** focus moves to the view title, and an always-mounted, visually hidden status announces that the contract is no longer in the list.

## Browser check: `tools/list-return-qa.mjs`

The new check covers:
- opening adds exactly one entry;
- the close control and browser Back return to the list;
- focus returns to the opened row, and the row sits within 2 px of its earlier position;
- the filter is kept;
- a fresh visit from another screen restores nothing;
- a language change while a contract is open is not taken for a return;
- a double close stays in the app;
- nothing reaches browser storage.

Each combination also confirms that the list has at least three rows.

# Verification

- `tsc` is clean. Console suite: 1,596 tests, 1,591 pass, 0 fail.
- `list-return-qa`: 53 passed, 0 failed, in EN and KO at 1440 px and AR and EN at 390 px.
- O03 `views-qa`: 170 passed. O03 explorer: 63 passed. `entry-qa`: 64 passed. All with 0 failed.
- Planted defects:
  - A no-op scroll failed the two position checks at 390 px.
  - Putting back the original sticky path-based return and removing the double-close guard failed 8 checks, the two new cases in all four combinations.
  - The first version of the check did not catch these defects, so it was changed before the final run.
- Independent review: fail, with two blocking findings, both fixed: the false return on a same-path push, and the double close. The re-review passed. Its two notes were taken: `pendingList` is cleared on every popstate, and the announcement is reset before it is set again.

# Left for later steps

- **Step 5.** The App language and view change still pushes a plain entry (`App.tsx` near line 266). With a contract open, a close then replaces that entry, so Back may reopen the contract.
- **Step 3b.** M01, O01 and O02 adopt the same pattern.
