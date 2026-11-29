---
title: HYB-425 list sort order trace
status: stable
ticket: HYB-425
updated: 2026-11-29
---

# Rule

The bulk-table contract has a sort row: [ui-design.md](../../planning/v1.16/ui-design.md), lines 410–432, row 목록 정렬. The rule is:
- after the user's chosen key, the server orders by a stable ID tie-breaker;
- an unsupported sort is not offered;
- a result is never presented as a whole result sorted another way.

# Finding

This was traced on main on 2026-11-29 by a delegated reader. Paths are relative to `apps/api/server` unless they name a module.

**No list breaks the rule.** Every list read has a fixed server order that ends in a unique key, and the console offers no sort control: a grep found no sort select, column sort or `aria-sort`.

| Read | Order | Last key |
| --- | --- | --- |
| M01 users (`users.go:144`) | login, then departed | user ID |
| M03 subjects, requests, revocations, permissions | user ID; number descending; recorded; source then ID | ID or number |
| M04 accounts, credentials | service ID; service ID then credential ID | ID |
| O01 members (`organizations.go:218`) | member ID, pinned to a revision | member ID |
| O02 plans, closed plans | newest first by `seq` | `seq` |
| O03 contracts | contract ID, one list | ID |
| B09 approvals | ID, with an offset checked against the snapshot | ID |
| FOCUS receipts, commitments, marketplace | window or batch, ordinal, then ID | ID |
| P01–P05 kept history | newest first by a unique sequence; cursor "before number" | sequence |

**The console does not re-sort into a different order.** No list sorts one page differently and presents it as the whole result.
- The kept-history lists re-sort loaded rows by `number`, which is the server's own order.
- M02 sorts by state only when the whole result is on one page.

**Cursors are stable.**
- M01, M03 and M04 cursors are tied to source versions, and return 409 when those change.
- FOCUS and approval offsets require a matching snapshot.

# Gaps, filed as HYB-434

1. **Offset paging without a snapshot.** P02 deliveries (`integrationdeliveries.go:93`) and the P03 recovery rows (`recoveryrows.go:106-162`) page by offset with no snapshot. They report `RowsCanMove`, so their order across pages is not guaranteed. Status: P02 deliveries were fixed in HYB-434 step 1, and P03 open calls and pending events in step 2. P03 unknown targets stay offset-paged, because that list is append-only during a recovery ([step 2](../HYB-434/step-2-recovery.md)).
2. **No explicit ID as the last key.** The FOCUS overview detail order (`overview.py:111`, `:118`) ends without an explicit unique ID. A missing sub-account maps to `''`, so two accounts could share a key. This is inferred.

# Not covered

- Access history, sessions, and the other retention and evidence lists were not traced.
- User-chosen sort keys do not exist. That complies with "not offered". If the product wants them, they are new work.
