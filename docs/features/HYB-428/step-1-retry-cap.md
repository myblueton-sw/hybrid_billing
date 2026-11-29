---
title: HYB-428 step 1, M01 staging retries a batch a bounded number of times
status: stable
ticket: HYB-428
updated: 2026-11-29
---

# Problem

Under the bulk-table rule, a long or failing operation must not retry without limit ([ui-design.md](../../planning/v1.16/ui-design.md), lines 410-432, row 성능 실패). The HYB-428 inventory found that M01's staging loop broke this rule (`apps/console/src/service/identity-bulk.ts`, `stage`):

- On every revision conflict it reloaded the revision and resent the batch.
- On every rate limit it waited and resent the batch.

Neither path had a cap. A server that kept refusing would keep the screen sending forever.

# Change

Each batch now retries at most a fixed number of times (`stageRetries`):

| Failure | Retries per batch |
| --- | --- |
| Revision conflict | 3 resends |
| Rate limit | 5 waits |

Every resend uses the batch's same idempotency key. Once the limit is passed, staging stops with the existing `StageError`, which carries the draft, the staged count and the revision. The screen already offers to resume from that point, so the user decides whether to try again.

# Inventory, for the next steps

The inventory found other gaps, which the next steps cover:

- **No other unbounded retry.** The console has no `setInterval`, and every paging hook continues only on a click. The sessions operation poll is capped at 30 seconds.
- **Supported range not stated.** The organization lists parse `scan_budget` but never show it. My sessions does not say how many sessions were examined. M01 hides *Clear filters* while a search is stopped. Each screen has its own copy of "Searched up to… / Continue searching". This is step 2: one shared scan-stopped part that states the range, continues only on a click, and offers to narrow the filters.
- **A read with no scan budget.** The contracts list (`apps/api/server/contracts.go:148-176`) returns every contract of the workspace in one read. Filed separately as a candidate for paging or a job hand-off.

# Verification

- `tsc` is clean, and the full console suite passes.
- A new test sends one batch against a server that always answers a conflict, then one that always answers a rate limit. Each test asserts three things:
  - the batch is sent once and retried exactly up to its limit, with the same key;
  - staging then stops with a resumable `StageError`;
  - a rate limit waits once per retry.
