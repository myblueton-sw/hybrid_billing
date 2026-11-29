---
title: HYB-434 step 1, P02 further deliveries page by a recorded-order keyset
status: stable
ticket: HYB-434
updated: 2026-11-29
---

# Problem

The [HYB-425 trace](../HYB-425/trace.md) found a cursor gap in `GET /api/v1/integrations/deliveries`. The read paged the deliveries that need no action by offset: `after` was a count.

It also took the webhooks module's state-grouped order, which is open, queue, dead, then cancelled (`modules/webhooks/deliveries.go:447-466`), yet it declared `order: "recorded"`.

So a row that arrived between pages could shift the offset, and the declared order was not the real one.

# Change

**Recorded order.** Deliveries are ordered by the pair (event sequence, delivery ID), in `apps/api/server/integrationdeliveries.go`. Redeliveries of one event share a sequence, so the delivery ID breaks ties.

**The cursor.** The cursor is now that pair, written as `<sequence>.<id>`:
- the sequence is canonical decimal, and the ID is checked with the same ID rule as elsewhere;
- a further page returns only the deliveries strictly after the mark;
- `next` is the last listed mark;
- `total` still counts every delivery that needs no action.

**The main read** (`integrations.go`) works as before:
- it scans in the same recorded order;
- it still lists every delivery that needs action, then the first 50 others;
- its `deliveries_next` is now the mark of the 50th other row.

**The console** passes the cursor through unchanged, so it needs no change. An old numeric cursor is refused with 422, and a reload starts a fresh main read.

# Verification

- **Go.** The full suite passes.
  - The fixtures now carry sequences, and the paging test uses marks.
  - Old numeric cursors (`after=5`) and non-canonical cursors (`01.d-1`) are refused.
  - A new test covers rows that arrive between pages: nothing repeats, nothing is skipped, and late rows come last. It also covers same-sequence redeliveries, which are ordered by ID.
- **Browser.**
  - `deliveries-qa`: 52 passed, 0 failed.
  - `channel-folds-qa`: 16 passed, 0 failed.
  - `capped-lists-qa`: 74 passed, 6 failed. The 6 failures are P05 checks that fail the same way on main; they are filed as HYB-435.
- **Independent review:** pass, with no blocking findings.

# Limitations

- **Approved redeliveries.** An approved redelivery reuses its event's sequence (`modules/webhooks/deliveries.go:518`). A client that has already paged past that sequence does not see it on later pages. A fresh main read does. The page states `rows_can_move: true`.
- **Text order of IDs.** IDs compare as text, so `delivery-10` sorts before `delivery-9` within one event's redeliveries. The order is stable, but not chronological.
- **Offset reads of the module.** `deliveriesFor` still pages the webhooks module by offset internally. That read happens within one request.
