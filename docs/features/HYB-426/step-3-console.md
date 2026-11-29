---
title: HYB-426 step 3, the console target list service and shared selection
status: stable
ticket: HYB-426
updated: 2026-11-29
---

# Scope

This step builds section 3 of the [design](design.md): a console service for the [step 2](step-2-server.md) contract, and a shared selection part. No screen uses them yet; M01 adopts them in step 4.

# What was built

**`apps/console/src/service/target-lists.ts`.** `targetListClient(api, area)` provides six calls:

| Call | What it does |
| --- | --- |
| `fix` | Sends the screen's filter fields with `area`, and the basis and count the user saw |
| `exclude` / `include` | Send the list's current digest and up to the given IDs |
| `discard` | Discards the list |
| `summary` | Reads the list's summary |
| `targets` | Reads one page of targets, keyed by the last ID |

Answers are parsed strictly. A malformed digest, count, flag, list ID or read shape becomes an `invalid` read. The four `target_list.*` commands are added to the console's command list.

**`apps/console/src/shared/selection`.**

- **`selection-model.ts`** is a pure state model:
  - Page ticks are held in the client. `selectionView` counts the ticks on the current page apart from ticks the current filters hide.
  - A fixed list replaces the ticks. Rows cannot be ticked while a list is fixed. `fixAsksFirst` tells the screen to ask before fixing when pages were ticked.
  - `fixRequest` records the scope and filter a fix was sent with. A fix answered after the scope changed, or while another list is already fixed, is handed back to discard. The list keeps the filter it was sent with.
  - A filter change keeps the fixed list, and the view says it keeps its own filters.
  - A workspace or period change clears the ticks and hands the fixed list back, so the screen can discard it. The selection is never carried into the new scope, and a notice says so.
  - A list fixed with `count_changed` cannot be used until the user confirms the new number.
  - A lost list, whether expired or discarded, clears the fixed list and states why.
- **`SelectionBar.tsx`** renders the two modes.
  - **Page mode:** the count on this page, ticks the filters hide, *Select this page (n)*, *Clear selection*, and *Select all matching (N)*. The last is shown only when the count is known and above zero. When pages were ticked, *Select all matching* first asks inline, with no browser dialog.
  - **Fixed mode:** the fixed count and time, the user's exclusions, the fixed filter chips, "keeps its own filters", "the data changed after the screen was loaded", the expiry, *Review list* and *Discard list*. A changed count shows "N match now; M were shown before" with a confirm button, and *Review list* stays disabled until then. M is the count the user saw and sent, which the fixed list stores as `seen`. When the filters on screen differ from the list's, *Discard and fix a new list with the current filters* is offered. After an expiry the main action reads *Fix a new list*.
  - **Refusal:** one message names the possible causes, in either mode. Step 2 answers them all with `prerequisite_failed`. The inline confirm is disabled while a command runs, and it is not shown once nothing can be fixed.
- **`copy.ts`** gives every string in English, Korean and Arabic. The terms follow the existing M01 wording: 고정 목록, 고정한 필터, 자체 필터를 유지, 목록 버리기, and "조건에 맞는 전체" from `shared/totals`. Numbers use Latin digits in all three languages, as the other shared parts do. Counted phrases go through the shared `counted` plural helper, which covers all six Arabic forms. Arabic *discard* keeps M01's تجاهل for consistency, although it reads closer to "ignore". A terminology follow-up would change it on both screens at once.
- **`selection.css`** uses the console tokens (`--line`, `--c-subtle`, `--muted`, `--hb-danger`) and the existing button classes. It has no decorative borders or accent strips.

# Verification

- `tsc --noEmit` is clean.
- The full console suite passes: 1,612 tests, 0 failures. Its new tests are in three files:
  - `selection.test.ts`: ticks on and off the page, fix-asks-first, a filter change keeping the list, a scope change clearing it and handing it back, count confirmation, and exclusion updates and loss reasons;
  - `selection-render.test.tsx`: both modes and the notices in EN, KO and AR, no whole selection before the count is known or when nothing matches, and *Review* disabled until a changed count is confirmed;
  - `target-lists.test.ts`: outcome parsing and refusals of malformed fields, the exact command fields and read paths, and malformed reads becoming invalid.
- **Independent review.** It found two blocking issues: the seen count came from the live count, and the fix-again actions were not rendered. Both are fixed, along with its non-blocking findings: the scope race, the busy confirm, the refusal slot in fixed mode, plurals, the wording for "everything in the list", and tests for include, discard and summary. A bounded re-review passed. Its two notes were also taken: the request a fix was sent with is now a required argument, and *Fix a new list* shows the count.
- Rendered screen checks belong to step 4, when M01 shows the part.
