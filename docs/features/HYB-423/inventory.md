---
title: HYB-423 object tab applicability inventory
status: stable
ticket: HYB-423
updated: 2026-11-29
---

# Rule

[screen-structure.md](../HB-72/screen-structure.md), line 88: "Only applicable tabs render; an inapplicable tab is omitted with its reason in the screen spec, never shown empty."

Several screen specs carry this sentence: "Hide inapplicable views or explain nonapplicability without fabricated values." Examples are B09 `spec.md`, line 164, and the same line in B10, B11, I04 and M02. That sentence allows a tab to be explained instead of omitted, which differs from line 88.

No spec records an omitted tab.

# Facts

Read from main on 2026-11-29 by a delegated reader. File and line references are relative to `apps/console/src`. Inferred items are marked.

- Tab keys come from `modules/*/screens.json` through `planning/registry.ts`, not from `docs/features/HB-72/screen-registry.json`.
- B09's module list has two keys that are not in the registry: `drafts` and `results`.
- The App tab bar's only applicability rule cuts U02 to two tabs (`app/App.tsx:219-220`).

## Kind 1: the service behind the tab is not connected

These tabs render a "not connected" or "unavailable" notice. The tab itself applies to the screen.

| Screen | Tabs | Where |
| --- | --- | --- |
| U01 | tasks, changes, payment-terms | `operations/pages/overview/Screen.tsx`, the same unconnected panel |
| S04 | history | `collected-source-data/Screen.tsx:560` |
| B01 | approvals | `infrastructure-cost/Screen.tsx:704` |
| B05 | approvals | `fx-rounding/Screen.tsx:727` |
| B07 | seller | `marketplace/SourceViews.tsx:818` |
| B08 | recognition | `billing-runs/ViewPanels.tsx:579`, fixed text only |
| S01 inspection | security, diagnostics | `retained-connections` |
| M03 | roles, support | `access/Live.tsx:414-415` |
| O03 | recognition | `contracts/LiveDetail.tsx` |
| B09 | delegation, and every tab while the service is unconnected | `approval-inbox/Screen.tsx` |

## Kind 2: the tab needs an object or a prior run

| Screen | Tabs | Needs |
| --- | --- | --- |
| B04 | formula, inheritance, adjustments, impact | a selected source row |
| B08 | trace | an inspected source row |
| O03 | every tab | a selected contract |
| B03 | simulation, comparison | a preview run, and a baseline for comparison |
| B05 | comparison | a result |

## Kind 3: whole screens without a data source

These screens render labelled fields marked unknown, or empty or unconnected notices, on every tab:
- I01–I04, R01, R02 and B02, through `shared/domain-screen-ui/finance/ui.tsx:92`;
- U03, U04, A01, P06, P07 and C01–C03.

## Applicable

Every other tab of U01, S04, B01, B03–B08, S01 and M03 renders real content. O01, O02, P01–P05, M01, M02, M04, M05 and S03 branch on every tab key. Their per-tab bodies were not read; they are inferred to be applicable.

# Decision needed

Kind 1 is a product choice. A tab whose service is not built yet could be omitted, as line 88 reads. Or it could stay visible with its "not connected" state, as the spec boilerplate and the shared state vocabulary allow; that state is not an empty tab.

Kind 2 and kind 3 follow from that choice. Once it is made, each screen spec records its omitted tabs with the reason, and the App tab bar applies one shared rule.
