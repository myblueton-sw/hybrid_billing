---
title: HYB-414 step 4, B09 to B11 and S04 collected keep their lists mounted
status: stable
ticket: HYB-414
updated: 2026-11-29
---

# Finding

Read on main on 2026-11-29. The [design](design.md) planned to move the selection of B09, B10, B11 and S04 collected into the address. The code shows that this would do harm and that these screens lose no list place.

**The list stays mounted.**
- B09 approval inbox (`issuance/pages/approval-inbox/Inbox.tsx`): on narrow screens the selected request expands inside its own list item (`b09-mobile-detail`). On wide screens it shows beside the list (`b09-desktop-detail`).
- B10 claim history (`calculation/pages/claim-history/Inbox.tsx`) and B11 credits and cases (`history/pages/credits-cases/Inbox.tsx`) use the same inline and side detail.
- S04 collected (`sources/pages/collected-source-data/Screen.tsx`) renders the row detail (`RowDetail`) alongside the table.

So opening or closing an item never unmounts the list, and its scroll position stays where it was.

**The screen key remounts on any address change.** `App.tsx` includes `params.toString()` in the screen key for these screens (`liveReadWorkbench`, `liveCollectedSource`). Putting the selection in the address would remount the screen and refetch its read on every selection.

**Clearing the selection is intended.** Each address change already clears the selection: a filter, a page or a scope change. That is the HB-72 scope rule enforced by HYB-415.

# Decision

- No code change for these four screens.
- D2 of the design is amended to match.
- Opening an item there adds no history entry. Browser Back leaves the screen, as it did before.

# Not done here

A language change also remounts these screens and clears the selection, because the whole parameter string is in the key. Narrowing their screen key to the scope signature is a separate change. It belongs with the screen-key owner (HYB-415 and HB-72) and is not part of this ticket.
