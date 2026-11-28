---
title: HYB-78 step 4 shared preview scope
status: stable
ticket: HYB-78
updated: 2026-11-29
---

# Basis

The bulk-table contract has a preview row: [ui-design.md](../../planning/v1.16/ui-design.md), lines 410–432. A person reviews a summary and a permitted sample or page, and the server checks every item. A pass on a 50-row sample is never shown as a pass on all 100,000 rows. The [foundation trace](../HB-72/foundation-trace.md) recorded this clause as "not verified".

# Change

The new shared part `apps/console/src/shared/preview-scope/` displays three things:
- how many items the sample shows, and of what total, or that the total is not known yet;
- a note that reviewing the shown items does not check the rest;
- the result of the server's full check.

The full-check result is one of these:

| Result | Shown when |
| --- | --- |
| Not run | The check has not started. |
| Running | The check has started; shows the number checked so far. |
| Failed | Some checked items failed; shows how many of those checked. |
| Stopped | The check stopped before the end; shows checked of total and says the rest are not checked. |
| Passed for all items | Every item of a known total was checked and none failed. |

"Passed" is shown only in that last case. A check with an unknown total, or counts that do not fit (for example, shown above the total, checked above the total, or failed above checked), shows no result and says why.

No screen adopts the part yet.

# Verification

- `tsc` clean. Console suite: 1,574 tests, 1,569 pass, 0 fail.
- 4 preview-scope tests, including EN, KO and AR rendering.
- With the "stopped" case removed, so that a sample pass would read as a full pass, 2 tests failed.
- Not independently reviewed: display copy only, with no amount, tenant, permission or contract change. The KO and AR wording awaits terminology review.
