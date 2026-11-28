---
title: Trace of the HB-72 foundation tickets against main
status: stable
ticket: HYB-77, HYB-78, HYB-79
updated: 2026-11-28
---

# Purpose

This record establishes what remains of HYB-77 (page frame), HYB-78 (data components) and HYB-79 (migrate implemented bodies) on `main` at c35bf1ac, before anyone is assigned to them. It is a read-only trace; nothing was changed.

Sources:
- Scope: [screen structure](screen-structure.md) (frame contracts at lines 84–99; tickets 0c, 0d and 0e at lines 259–261).
- Bulk-table contract: `docs/planning/v1.16/ui-design.md` lines 410–430.

Implementer is Codex in all three tickets; Claude may review read-only.

Starting point that shapes every verdict:
- All 49 planning screens now render purpose-built bodies:
  - the screen-group bodies of `app/RemainingScreens.tsx` (32 IDs);
  - the live screens wired in `app/App.tsx`.
- `planning/CandidateWorkbench.tsx` remains only as a fallback.
- The frame pieces that exist sit inline in `App.tsx`, not as shared components.

# HYB-77 page frame — partly done, largely superseded in form

| Clause | State | Evidence | Difference |
| --- | --- | --- | --- |
| Page header, breadcrumb, cannot-restore fallback | partly | `App.tsx` crumb and h1 (around lines 823–863); candidate "Object unavailable"; `planning/routing.ts` sends unknown routes home by audience | No list → object → sub-view breadcrumb, status tag, action slot or back-restore. The fallback has no link and exists only in the candidate. |
| Scope bar, invalidation, unsaved-input prompt | partly | `App.tsx` scope fields with a fixed as-of; `canLeave` with `window.confirm`; `beforeunload`; scope-keyed remounts | Hidden on U01, U02 and every live screen. Not driven by each screen's `scopeKeys`. No permitted-scope filter and no freshness. |
| Object tabs, inapplicable omitted | partly | Tabs come from the registry; the only applicability rule cuts U02 to two tabs | No per-object or per-state applicability with a reason. |
| State view with the full vocabulary | partly | Candidate covers unconnected, empty, loading, revoked, partial and error. Service mode unmounts on session loss. | No shared state view. Verified zero, not received, unsupported, insufficient permission, stale, blocked and outcome unknown are missing, as is the job-state set. Screens use their own wording. |
| Amount-meaning label | partly | Field labels in planning fields and finance views | No component carrying meaning, currency, rate, date and rounding. |
| Placeholder page for unimplemented screens | missing, moot | No "not implemented" page. The candidate fallback shows `DEMO-<ID>-n` fixture rows. | Every screen has a body, so no real route needs the placeholder. |

Remaining, if the ticket is kept:
- a shared page header and a registry-driven scope bar, applied to all screens;
- tab applicability with reasons;
- a shared state view with the full vocabulary;
- an amount component.

Decision needed: drop the placeholder clause, or turn the candidate fixture fallback into that placeholder.

# HYB-78 data components — not started as specified

Shared list parts exist (`shared/list/ListParts.tsx`: summary, pager, filter chips), but only the identity screens use them. None of the seven shared components exists. Screen-local equivalents:

| Component | Where it exists locally |
| --- | --- |
| Bulk job with a filter manifest, recheck and fixed counts | M01 (`service/identity-bulk.ts`, `users/BulkPrepare.tsx`, `users/Matching.tsx`) |
| Compare | B08 |
| Approval card | B09 |
| Kept history (timeline) | P01–P05 (`shared/KeptHistory.tsx`) |
| Secret-reference field | M04 |

The evidence-link pieces are placeholders.

Bulk-table contract (ui-design.md lines 410–430), clause by clause:

| Clause | State |
| --- | --- |
| Stable sort with tie-breaker | missing |
| Filter chips and clear-all | built, identity screens only |
| Snapshot or as-of | partly |
| Cursor paging with an expiry message and regeneration | partly |
| Totals per currency, showing "waiting" instead of 0 | missing |
| Page versus all-matching manifest | M01 only |
| Keep or discard the selection on scope change, and recheck before execution | partly. Discard is implicit through remounts; recheck exists in M01 only. |
| Sample preview not presented as full validation | not verified |
| Fixed denominator and progress without invented percentages | M01 |
| Cancel distinct from completion | not verified |
| Export manifest | missing |
| Long query converted to a job | missing |

Remaining: the whole ticket as a shared layer, with M01 as the model to extract.

# HYB-79 migrate bodies — largely superseded

| Clause | State | Evidence |
| --- | --- | --- |
| HB-67 bodies at planning routes; interim S02 routes | built differently | The redirect table (`planning/legacy.json`, `planning/routing.ts`) and the interim `/onboarding/<step>` routes resolve. Only U02 `core-index-close` and S02 render HB-67-derived bodies. S02 is now a 5-stage wizard. The other HB-67 bodies (`operations`, `my-tasks`, `customer-detail`, `review-issue`, `index-intake`, `entry-*`) are imported only by `modules/*/module.ts`, and no file imports those (checked). |
| Legacy item IDs kept | partly | U02 keeps one legacy ID. The rebuilt bodies use planning prefixes. |
| Review panel shows planning and legacy screen IDs | partly | `ReviewPanel` shows only the planning screen. The legacy mapping is a developer-only paragraph outside the panel. |

Remaining, if the ticket is kept. Each needs a decision:
- whether the eight-step interim S02 wizard is still wanted;
- whether to show the legacy screen ID inside the review panel;
- whether to delete the orphaned HB-67 bodies and `modules/*/module.ts`, or to close the legacy-ID clause as obsolete.

# Not verified

- Rendered behaviour (no browser run).
- The test suites against these clauses.
