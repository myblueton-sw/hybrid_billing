---
title: HYB-434 step 2, P03 open calls and pending events page by keyset
status: stable
ticket: HYB-434
updated: 2026-11-29
---

# Problem

The [HYB-425 trace](../HYB-425/trace.md) found that `GET /api/v1/recovery/rows` paged its lists by offset with no snapshot. Every list except history also declared `order: "recorded"`.

During a recovery, open calls close and pending events are applied. Each removal before the offset shifted the next page, so a row could be skipped.

# Change

These changes are in `apps/api/server/recoveryrows.go` and `recovery.go`.

**Open calls**
- Rows are sorted by call ID.
- The cursor is the last listed call ID, checked with the same ID rule as elsewhere.
- The list declares `order: "id"`.

**Pending events**
- Rows are in event sequence order, which is the recovery module's window order.
- The cursor is the last listed sequence, written in canonical decimal.
- The list declares `order: "sequence"`.

**Unknown targets** stay offset-paged with `order: "recorded"`. The module only appends to this list during a recovery (`modules/recovery/recovery.go:86`) and never removes from it, so an offset does not shift. A new recovery starts a new list; `rows_can_move: true` states that.

**History** is unchanged: newest first, by offset.

**The main read** takes its `open_next` and `pending_next` from the same row functions. The console passes the cursors through unchanged and does not read `order`, so it needs no change.

# Verification

- **Go.** The full suite passes. The tests cover:
  - walking every page of open calls with no gaps or repeats;
  - applied events before a cursor shifting nothing after it;
  - the next call after a cursor;
  - refused cursors (`0`, `07` and an ID with a space).
- **Browser.** `recovery-rows-qa` 109 passed, 0 failed. `lock-log-qa` 53/0. `proposal-history-qa` 369/0.
- **Independent review.** Passed with no blocking findings.

# Limitations

- Call IDs compare as text, so `call-10` sorts before `call-9`. The order is stable, but not numeric.
- The server sorts open calls again, after the module has already sorted them. This is harmless.
