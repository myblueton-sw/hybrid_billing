---
title: HYB-423 object tab applicability decision
status: stable
ticket: HYB-423
updated: 2026-11-29
---

# Decision

The [inventory](inventory.md) found three kinds of tabs that are not plainly applicable. On 2026-11-29 the owner chose "show, with the not-connected state" for the first kind.

| Kind | Example | Rule |
| --- | --- | --- |
| The service is not connected yet | U01 tasks, S04 history, B01/B05 approvals, B07 seller, B08 recognition, M03 roles and support | The tab stays visible and shows the shared not-connected state. It is not omitted. |
| The tab needs a selected object or a prior run | B04 formula, inheritance, adjustments and impact; B08 trace; B03 simulation and comparison | The tab stays visible and says how to select or run. B04's tabs carry the source-row picker itself, so hiding them would remove the way to select. |
| The tab does not apply to the screen at all | none found | Omitted, with the reason in the screen spec. |

`screen-structure.md` line 88 is updated to this rule. The spec boilerplate "Hide inapplicable views or explain nonapplicability" (B09, B10, B11, I04 and M02) now agrees with it.

# Consequence

No tab is hidden by this ticket, and no code change is needed.

Whole screens without a data source (I01–I04, R01, R02, B02, U03, U04, A01, P06, P07 and C01–C03) are unbuilt bodies, not a tab rule. They are outside this ticket.
