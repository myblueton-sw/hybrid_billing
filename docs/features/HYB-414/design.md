---
title: HYB-414 back to a list restores its place
status: stable
ticket: HYB-414
updated: 2026-11-29
---

# Basis

The page header contract is in [screen-structure.md](../HB-72/screen-structure.md) line 86: "Back restores allowed filters, snapshot and scroll."

HYB-413's independent design review split this out and set seven conditions, recorded on the ticket:
1. A restored address is re-resolved through `resolveRoute`/`visibleTo`, and the server rechecks it.
2. Only an allowlist of list-state keys is stored, capped in size, and never intent or selection keys.
3. Stored places are keyed by user and workspace, and cleared on sign-out, session expiry, revocation and workspace switch.
4. Scope changes drop the place. A change of `lang` does not.
5. Scroll is restored only after the list's ready signal, in the real scroll container, with a timeout, and cancelled on user scroll or input. Anchoring to a row ID is preferred.
6. Browser Back is decided as well as the breadcrumb.
7. The checks that scan sessionStorage still pass.

# Inventory (main, 2026-11-29)

This is a read-only inventory of the live list screens. Inferred items are marked.

| Screen | List → object | Filters on return | Loaded pages | Scroll | Browser Back closes the object |
| --- | --- | --- | --- | --- | --- |
| M01 users | in-page panel (`users/Live.tsx:696`) | address, replaced | kept in state | wide kept; narrow lost, because the list unmounts (inferred) | no |
| M03 access | in-page panel (`access/Live.tsx:438`) | address, pushed | cursor in the address; narrow loses the list read and the Previous trail | narrow lost (inferred) | no, it steps through filter history |
| M04 service accounts | `svc_a_selected`, pushed (`service-accounts/Live.tsx:337`) | address | cursor in the address; the list is only hidden | kept (inferred) | yes |
| O01 organizations | in-page panel, `sel` replaced (`organizations/Live.tsx:392`) | address and state | kept in state | narrow lost (inferred) | no |
| O02 changes | `plan` replaced (`changes/Live.tsx:823`) | the closed-history search is state only (`:480`) | kept in state | inferred | no |
| O03 contracts | `contract` replaced (`contracts/Live.tsx:148`) | address | one read | narrow lost (inferred) | no |
| B09, B10, B11 | in-page split; any address change remounts (`App.tsx:218`) | address | cursor and snapshot in the address | lost after a remount | no |
| P02–P05 | plain link push (`integrations/live-format.tsx:61`) | links keep only `lang` and `view`; P05 closing drops `from`/`to` (`LiveRequirements.tsx:369`) | kept in state | the selected row is scrolled into view the first time only | yes |
| S04 local | own path, then `?row=` pushed (`source-data/Screen.tsx:317`, `:424`) | address | refetched | focus returns to the row (`:122-134`) | yes |
| S04 collected | in-page (`Screen.tsx:142`); any address change remounts | address | refetched | inferred | no |

No screen saves or restores a scroll offset. No source file uses sessionStorage. `receipt-reader-qa` requires it to stay empty.

# Decisions

**D1. Filters live in the address.**
- A list's allowed filters, page size, cursor or snapshot, and view are address parameters. Each screen's record names them; that record is the allowlist (condition 2).
- Each screen keeps its existing history rule for filter, page-size, cursor and view changes:
  - The identity lists push one entry per apply, clear, page-size change and page step, so that Back and Forward restore the list exactly. This is the HYB-304 plan's common contract item 6, applied in [HYB-379](../HYB-379/design.md) decision 1. M03 is one of these screens.
  - B08 also pushes (`billing-runs/Screen.tsx:155`).
  - Screens that replace today keep replacing.
- This corrects the first version of D1, which moved M03 and B08 to replace. That would have contradicted the contract above. The design review took the first version's wording at face value, so the conflict was missed then.
- O02's closed-history search moves into the address.
- The P02–P05 link helper keeps each screen's allowlisted parameters, instead of keeping only `lang` and `view`.

**D2. Opening an object pushes; closing it goes back.**
History entries follow these rules (condition 6):
- **First open.** Opening the first object from the bare list pushes one history entry. The entry carries the object parameter and an app marker in `history.state` (`{ hb: "object", screen }`).
- **Switching objects.** Moving to another object while one is open replaces that entry. In the wide split layouts this covers each row click (M01, the O03 rail at `contracts/Live.tsx:162`, B09 and others). Back therefore goes to the list, not through every object viewed.
- **Resizing.** A wide-to-narrow resize, or the reverse, never pushes.
- **Closing.** The screen's close control calls `history.back()` only when the current entry carries the app marker. Otherwise, for example after a deep link or in a new tab, it replaces the entry with the list address. Back never leaves the app or loops.
- **Browser Back.** Browser Back from an object entry closes the object and returns to the list entry with its filters intact.
- The screens that replace today move to push for the object step only: M01, O01, O02 and O03.
- B09, B10, B11 and S04 collected are left unchanged; see [step 4](step-4-workbenches.md). Their lists stay mounted, and the screen key remounts them on any address change, so moving the selection into the address would refetch on every selection.
- The page-header breadcrumb stays section → page. It is not an object-level back control.

**D3. Scroll and loaded pages live in memory, not in browser storage.**
- A shared place store (`shared/list-place.ts`) is a module-level map held in memory only. Nothing is written to sessionStorage or localStorage (condition 7).
- **Key** (conditions 3 and 4):
  - workspace and user;
  - audience, preview mode, scenario and persona, which `App.tsx:218` already treats as separate contexts, so that a customer-portal place is never reachable from an admin context or the reverse;
  - screen ID;
  - the HYB-415 scope signature;
  - the screen's allowlisted list parameters, so that a place saved under one set of filters is never applied under another.
- **Value:** the anchor row ID, its offset from the scroll container's top, and the count of loaded pages.
- **Cap:** 20 entries, and the oldest is dropped first. No filter values, selections or intents are stored; the address already holds the filters (condition 2).
- **Clearing:** the store is cleared on sign-out, session expiry, revocation, workspace switch, user change, and an audience or persona switch (condition 3). Step 2 names the exact signals in `App.tsx` and tests each one. A scope-signature change, other than `lang`, gives a different key, so the old place is not used (condition 4).
- A full page reload clears memory. That is accepted: after a reload the address still restores the filters.

**D4. Restoring scroll.**
- **When.** A place is restored only on a return: browser Back to the list entry, or the screen's close control. A fresh visit from the menu never restores one.
- **Ready signal.** The list calls `restorePlace` once its ready signal holds, meaning the first page is rendered with data.
- **Restored.** The real scroll container scrolls instantly, with no animation, so that the anchor row sits at its saved offset. Focus goes to the anchor row, as M01's close does (`users/Live.tsx:697`).
- **Anchor gone.** Nothing scrolls. Focus goes to the list heading, and a polite status says that the earlier position is no longer in the list.
- **Abandoned.** The restore is given up after 1,500 ms. Any user scroll, key or pointer input before it runs cancels it, and focus stays where it is (condition 5).
- **Anchor beyond the loaded pages.** Pages beyond the first are not refetched automatically. If the anchor sits on a later page, a polite status says that the earlier position is further down, and focus goes to the list's existing "Show more" control.

**D5. Server recheck.**
- A restored address goes through the same `resolveRoute`/`visibleTo` path as any address. The object read is made again and the server rechecks it (condition 1).
- A place never carries data rows.

# Limitations

- **Reload.** A full reload loses the scroll place, because it lives in memory only. Filters, the snapshot and the selection survive in the address. This is the accepted reading of `screen-structure.md:86` under condition 7.
- **bfcache and tab restore.** Their behaviour is tested in step 6.

# Review

Independent design review, 2026-11-29: approved with conditions, then approved on re-review. Its last note put the M03 and B08 move into step 5. The first review was, from reading the code, with no tests run. Its spot checks of M01, O03, App.tsx:218 and P02 passed. B09/B08 had a push that the inventory missed, which is now recorded in D1.

| Finding | Status |
| --- | --- |
| 1: filter push | taken in D1 |
| 2: switch, close and resize history | taken in D2 |
| 3: when to restore, and the key including filters | taken in D3 and D4 |
| 4: audience, mode and persona | taken in D3 |
| 5: focus and announcements | taken in D4 |
| 7: reload limitation | recorded above |
| 8: exact clear signals | assigned to step 2 |

# Steps

1. This design and its independent review.
2. `shared/list-place.ts` with unit tests: key, cap, clear events, ready-gated restore, cancel and timeout. App wiring for the clear events.
3. Push-on-open (D2) and adoption of the place store (D3, D4) on M01, O01, O02 and O03.
4. B09, B10, B11 and S04 collected: a trace that confirms no place is lost, and an amendment of D2 ([step 4](step-4-workbenches.md)).
5. Under D1:
   - the P02–P05 link helper;
   - the O02 history search.
6. Browser checks per screen, in EN, KO and AR: open an object, go back by the control and by browser Back, and confirm that filters, scroll anchor and focus are restored. `receipt-reader-qa`, `entry-qa` and `service-accounts-qa` must still pass.

Each step merges on its own. The steps after 2 may be split into follow-up tickets if they grow.
