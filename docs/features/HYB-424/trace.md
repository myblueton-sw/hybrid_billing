---
title: HYB-424 permitted-scope trace of each screen's scope options
status: stable
ticket: HYB-424
updated: 2026-11-29
---

# Rule

From [screen-structure.md](../HB-72/screen-structure.md), line 87: the scope bar "shows only scopes the user may select; never shows counts for hidden scopes."

# Server side

All collected FOCUS reads go through the Go reader proxy (`apps/api/server/readers.go:122-127`). It checks workspace-level `View` on `focus_data`, then forwards to the Python reader in `modules/focus_import`.

- The reader builds its provider, period and account options only from rows in the caller's tenants (`overview.py:87-89`).
- A selection outside those options raises `selection_unavailable` (`overview.py:93-94`, `commitments.py:109-110`, `marketplace.py:104-105`). It is returned as HTTP 400 (`overview_http.py:149-150`).
- A value the caller may not see therefore gets the same answer as one that does not exist. This is inferred from how the options are built.
- No screen shows counts for scopes the caller cannot select.

# Per screen

| Screen | Control | Option source | Address-only value shown | Hidden value at the server |
| --- | --- | --- | --- | --- |
| U01 | provider, period | `/api/focus-overview` options | no | 400 `selection_unavailable` |
| S04 | provider, period | same | no | 400 |
| B01, B05 | provider, period | same | **yes** | 400 |
| B03, B04 | provider (and period, currency on B03) | same | **provider while loading**; B04 falls back to a fixed "VMware" | 400 |
| B06 | provider, period | `/api/focus-commitments` | **yes** | 400 |
| B07 | provider, period | `/api/focus-marketplace` | **yes** | 400 |
| B08 | provider, period | `/api/focus-overview` | **yes** | 400 |
| B09 | approval type | fixed list | no | unlisted 422; three listed types always 501 |
| B10, B11 | source state; search | fixed list; none | no | no server handler yet (404) |
| O01 | legal entity; relation kind | workspace parties; fixed kinds | **yes**: raw unknown ID | 422 `invalid_request` |
| O02 | target picker | `/api/v1/organizations/targets` | no | not traced |
| O03 | state, settlement, path, buyer | fixed lists; buyer from returned rows | no | filtered in the browser only |
| M01 | state, method, role, period, sign-in | fixed lists | no | unlisted 422 |
| M03, M04 | free-text scope IDs | typed by the user | as a chip | format checked only; a hidden ID matches nothing |

# Gaps and their handling

1. **Fixed in step 2.** These screens offer an address value the server did not list:
   - B01 and B05 to B08 always add the address provider and period;
   - B03 and B04 add the address provider while loading, and B04 falls back to "VMware";
   - O01 adds an unknown legal-entity ID.
2. **Filed as HYB-432 HYB-433.** B09 offers three approval types that the service always refuses with 501.
3. **Filed as .** A tenant-scope refusal inside the reader (`scope_denied`) reaches the console as 503, not as a permission boundary.
4. **Recorded, no change.** M03 and M04 take free-text scope IDs. The service checks only the format and returns an empty result. A missing ID and a forbidden ID look the same, and neither reveals hidden data.
5. **Recorded, no change.** O03's filters run in the browser over rows the service already limited to the workspace.

The trace was delegated to a reader. Each table row cites file and line in the delegated report, and the items marked as inferred are stated as such above.
