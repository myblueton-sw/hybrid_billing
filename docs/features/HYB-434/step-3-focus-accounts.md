---
title: HYB-434 step 3, FOCUS overview accounts end their order with the account ID
status: stable
ticket: HYB-434
updated: 2026-11-29
---

# Problem

The [HYB-425 trace](../HYB-425/trace.md) found that the FOCUS overview's account order did not end with a unique ID. That order is provider, billing account, sub-account, tenant.

A missing sub-account sorts as `''`, the same as an empty one. Two accounts can therefore share one sort key even though their account IDs differ. When that happens, their order depends on the order of the input rows.

# Change

In `modules/focus_import/overview.py`, the account sort adds the account ID as its last key.

The detail rows did not need this change. Their order, by window, batch, ordinal and tenant, is already the full identity that each detail ID is hashed from. Both lists are still offset-paged, but every page must match the query snapshot (`query_snapshot_changed`), so the offset cannot shift between pages.

# Verification

- I added a test with two accounts that differ only in a missing sub-account versus an empty one. Given in either input order, they list in account-ID order.
  - Without the fix, the test fails.
  - With the fix, all 52 overview tests pass.
- The tests ran in a temporary uv environment with psycopg, pyarrow, clickhouse-connect, boto3 and pytest, because none of the local interpreters has these packages.
- I checked this change directly, without an independent review. It adds a single last sort key, and no fields or values change.
