---
title: HYB-433 the reader's scope_denied is an integrity failure, not a permission answer
status: stable
ticket: HYB-433
updated: 2026-11-29
---

# Question

The HYB-424 trace noted that rows outside the caller's tenants raise `scope_denied` inside the FOCUS reader (`modules/focus_import/overview.py:84`, `commitments.py:76`, `marketplace.py:70`). This error reaches the console as 503 `collected_unavailable`, not 403 (`overview_http.py:153`). The ticket asked which of the two is correct.

# Finding

`all_rows` is built only from the tenants the caller is permitted to read:
- `collection.py` iterates `members` and the scopes that come from the same context;
- it appends rows under `props['key']` (`collection.py:225-245`);
- it already refuses a slice whose rows belong to another tenant, with `slice_scope` (`collection.py:230`).

The reader's own tenant set comes from the same context (`overview.py:60-73`).

So a row whose tenant is outside that set cannot arise from a normal request. It can arise only if an internal invariant is broken. The check at `overview.py:84` is a defence-in-depth assertion, not a decision about what the caller may see.

# Decision

No change. The current answer is correct:
- **It fails closed.** No rows and no partial result are returned.
- **It reveals nothing.** 503 `collected_unavailable` gives no detail. A 403 `scope_denied` would tell the caller that data exists which they may not see. That is the leak the HB-72 scope rule forbids.
- **It matches neighbouring checks.** It is handled like `slice_scope` and the other integrity failures, which also return 503.

Real permission refusals already return 403 `scope_denied` through the HTTP layer (`overview_http.py:151-152`): `reader_revoked`, `permission`, `view_unavailable` and `view_member_denied`.

# Not done

- No test produces this branch. Producing it would need corrupted store data.
- Whether the server should log this branch as an integrity alarm is a separate operational question.

Both points were found by reading the code only. Nothing was run.
