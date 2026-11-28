---
title: HYB-78 step 3 shared list-restart notice
status: stable
ticket: HYB-78
updated: 2026-11-29
---

# Basis

The bulk-table contract has a cursor row: [ui-design.md](../../planning/v1.16/ui-design.md), lines 410–432. When paging can no longer continue, the user must be told that the selection and its basis need to be made again. The [foundation trace](../HB-72/foundation-trace.md) rated this clause "partly".

M01 was the model. Its paging restart said "The list changed while you were paging. Start again from the first page." It said nothing about the selection.

Trace correction: filter chips with clear-all are no longer limited to the identity screens. `shared/list` `AppliedFilters` already serves 8 modules.

# Change

`shared/list` gains `ListRestart`, with copy in EN, KO and AR. It states the list change and offers "Start again". It also says what happens to the selection, in one of three variants:

| Variant | Says |
| --- | --- |
| `none` | Start again from the first page. |
| `kept` | Selected items stay selected and are checked again before any action runs. |
| `rebuild` | The selection and its basis no longer apply and must be made again. |

**Adopters must choose the variant that is true for them.** M01 uses `kept` when rows are picked. Its picks persist across a restart, and the bulk flow rechecks before execution. With no picks it uses `none`. M01's own restart copy was removed.

# Verification

- `tsc` clean. Console suite: 1,570 tests, 1,565 pass, 0 fail.
- The new shared test renders every variant in EN, KO and AR. The M01 paging test checks both `none` and `kept`.
- Rendered M01 checks:
  - `users-qa`: 164 passed;
  - `members-qa`: 73 passed;
  - `views-qa` for M01 in EN 1440, KO 1440 and AR 320: 98 passed;
  - 0 failed in all three.
- No browser check triggers the restart path. It is covered by the render tests only.
- Not independently reviewed: this is shared copy and a small component, with no amount, tenant, permission or contract change. The KO and AR wording awaits terminology review.
