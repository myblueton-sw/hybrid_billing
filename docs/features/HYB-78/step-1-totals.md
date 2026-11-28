---
title: HYB-78 step 1 shared totals for bulk tables
status: stable
ticket: HYB-78
updated: 2026-11-29
---

# Basis

The bulk-table contract has a totals row: [ui-design.md](../../planning/v1.16/ui-design.md), lines 410–432. It requires:
- a page total separate from the whole-selection total;
- aggregation only per original currency, in the same revision and the same disclosure scope;
- "waiting" instead of 0 while aggregation is not ready.

The [foundation trace](../HB-72/foundation-trace.md) recorded this clause as missing. The owner's decision of 2026-11-28 is that Claude implements HYB-78 step by step, with M01 as the model.

# Change

New shared part `apps/console/src/shared/totals/`. It displays totals only.

**Ranges.** Each range is `page`, `selection` or `matching`, and has one of two states.
- **ready** carries the revision, disclosure scope, counted rows and one line per currency. Amounts render through the shared `Amount`.
- **waiting** says "Waiting for aggregation" and shows no figure.

**Lines held back.** No amounts are shown for a range in these cases, and each case has its own explanation:
- a currency repeated within a range (codes compared trimmed and case-insensitively);
- a line whose amount currency differs from the line;
- a line with no currency;
- a range key that appears twice.

**Other display rules.**
- Ranges on different revisions or disclosure scopes are shown separately, with a note that they are not combined. They are never added together.
- The console does no amount arithmetic. A source test guards this.
- The heading level and region label come from the adopting table. Counts are grouped by locale.

**Caller responsibilities.**
- Totals come from the server, per currency, after its permission projection.
- Revision and disclosure scope are shown as given, as machine text. Adopting screens pass display text where a translation is needed.

No screen uses the part yet. Adoption follows screen by screen.

# Verification

- `tsc` clean. 11 totals tests pass. Console suite: 1,559 tests, 1,554 pass, 0 fail.
- Planting a `0` in the waiting state failed a test. Removing the duplicate-currency check failed two.
- Independent review: pass with conditions.
  - The one blocking finding: a currency mismatch was described as a duplicate. Fixed and re-reviewed.
  - Findings 3, 4, 6 and 7 were also taken.
  - Finding 5 is recorded above as a caller responsibility.
  - The re-review passed.
  - Its two notes were also taken: Arabic counts use Latin digits, matching the amounts, and refused ranges no longer count toward the "shown separately" note.
