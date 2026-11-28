---
title: HYB-77 page frame completion and split
status: stable
ticket: HYB-77
updated: 2026-11-29
---

# Basis

The trace recorded what HYB-77 still lacked on `main` at c35bf1ac: [foundation trace](../HB-72/foundation-trace.md). The owner made two decisions on 2026-11-28:
- Claude implements HYB-77 and HYB-78 step by step.
- The placeholder clause is dropped, because every screen now has a body.

For the scope bar, the owner chose "Shared base, keep screen controls".

# Built

| Scope item | Ticket | PR |
| --- | --- | --- |
| Shared state view with the common vocabulary, including revoked and session expired | HYB-411 | 554 |
| Amount display with meaning, basis, rate and rounding | HYB-412 | 555 |
| Shared page header with breadcrumb and an object-unavailable view | HYB-413 | 556 |
| Scope signature: a scope change resets screen state, including selection and previews, for every declared key | HYB-415 | 557 |
| Read time and kept-value notes on the scope bar and on detail views | HYB-416 to HYB-421, HYB-419 | 558 to 563 |

The unsaved-input prompt on leaving existed before this ticket (`canLeave`, `beforeunload`).

# Split out

These parts are per-screen work, not a shared frame:

| Part | Ticket | Status |
| --- | --- | --- |
| Object tabs: only applicable tabs, each omitted tab with its reason in the screen spec | HYB-423 | open |
| Scope options limited to permitted targets, checked screen by screen | HYB-424 | open |
| Back to a list restores its allowed filters, snapshot and scroll | HYB-414 | open, with seven review conditions |
| Changed-member pages: whether each needs its own read time | HYB-422 | open |

# Required tests

| Test | Covered by |
| --- | --- |
| Scope change clears selection and previews | HYB-415 tests |
| Each state renders its text | HYB-411 tests, in KO, EN and AR |
| Neutral borders | The views checks run with each change |

The placeholder test is moot, because the clause was dropped.

HYB-77 closes with this record. The open parts continue in the tickets above.
