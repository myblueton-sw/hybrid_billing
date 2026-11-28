---
title: HYB-414 back to a list restores its place, completion
status: stable
ticket: HYB-414
updated: 2026-11-29
---

# Built

| Step | What | Record | PR |
| --- | --- | --- | --- |
| 1 | Inventory and design D1–D5 | [design](design.md) | 575 |
| 2 | In-memory place store and its clear points | [step 2](step-2-place-store.md) | 576 |
| 3a | O03 Contracts, with the shared object history and `tools/list-return-qa.mjs` | [step 3a](step-3a-o03.md) | 577 |
| 3b | O01 Organizations, narrow screens | [step 3b](step-3b-o01.md) | 578 |
| 3c | O02 Organization changes, narrow screens | [step 3c](step-3c-o02.md) | 579 |
| 3d | M01 Users, narrow screens | [step 3d](step-3d-m01.md) | 580 |
| 4 | B09–B11 and S04 collected: their lists stay mounted, so D2 was amended and no code changed | [step 4](step-4-workbenches.md) | 581 |
| — | D1 corrected to keep each list's contracted history rule (HYB-304 item 6, HYB-379) | [design](design.md) | 582 |
| 5a | The P05 requirement close link keeps the compared build pair | [step 5a](step-5a-admin-links.md) | 583 |
| 5b | O02 closed-history search moves into the address | [step 5b](step-5b-o02-search.md) | 584 |
| 6 | Browser checks per screen: `list-return-qa` for O03, O01, O02 and M01 in EN, KO and AR. The checks that scan storage passed at every step. | the step records | 577–584 |

# Seven conditions from the HYB-413 review

| Condition | Met by |
| --- | --- |
| 1. A restored address is re-resolved, and the server rechecks it | Places hold no data. The address goes through the normal route, and the server reads again (D5). |
| 2. Only an allowlist of list keys, capped in size | Places hold only an anchor ID, an offset and a page count, capped at 20. Filters stay in the address. |
| 3. Keyed by user and workspace, cleared on session changes | The key includes workspace, user, audience, mode, scenario and persona. `setSession` clears the store on any identity change, and App clears it on an audience, persona, scenario or mode change. |
| 4. Scope changes drop the place | The scope and list parameters are part of the key. |
| 5. Scroll is restored only when the list is ready, with a timeout, and cancelled by input | `armRestore` waits for the ready signal, gives up after 1,500 ms, and is cancelled by wheel, key, pointer or touch input. |
| 6. Browser Back is decided | D2: a marked push when an object opens. Close or Back returns to the list. |
| 7. Storage-scanning checks still pass | No browser storage is used. `entry-qa`, `service-accounts-qa` and `m05-sessions-qa` passed. |

# Open

- [HYB-429](https://linear.app/myblueton/issue/HYB-429): the first O01 run of `list-return-qa` sometimes skips the restore. It failed on 2 of about 6 runs, and the cause is not yet known.
- [HYB-430](https://linear.app/myblueton/issue/HYB-430): a language or view change from the App shell pushes a plain entry over an open object.
- Each step record lists its own limitations, such as dead Back steps on not-found paths and forms in the M01 panel.

The step 2 wiring test is still to be written. It would confirm that a session or persona change really clears the store. Sign-out already reloads the page, which wipes memory. A persona switch exists only in the developer preview.

HYB-414 closes with this record.
