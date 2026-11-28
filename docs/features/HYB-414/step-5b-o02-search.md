---
title: HYB-414 step 5b, O02 closed-history search lives in the address
status: stable
ticket: HYB-414
updated: 2026-11-29
---

# Change

This step applies D1 of the [design](design.md): list state that a user sets belongs in the address.

O02's closed-plan search was held in component state (`historyQ`), so it was lost when the screen was left and opened again.

- The search now lives in the `hq` parameter, trimmed and limited to 200 characters.
- Searching and clearing write it with replace, through the screen's `onParams`. That is the screen's existing rule for its filters.
- `hq` is part of O02's place key, so a place saved under one search is never applied under another.

# Verification

- `tsc` is clean. Console suite: 1,597 tests, 1,592 pass, 0 fail.
- `organization-changes-qa`: 313 passed, 0 failed. This includes its closed-search checks, served by the routed handler.
- `list-return-qa`, new checks in EN and KO:
  - an address with `hq=acct` fills the search field;
  - it shows the applied-search line;
  - clearing removes `hq`.
- `list-return-qa` overall:
  - Two later runs passed with 158 of 158, and three runs with temporary instrumentation also passed.
  - Two earlier runs each failed the same two O01 EN position checks, which this change does not touch. The restore did not happen in those runs. This is filed as [HYB-429](https://linear.app/myblueton/issue/HYB-429). The cause is not yet known.
- Not independently reviewed: the change moves an existing search from state into the address, and changes no amount, tenant, permission or contract.
