---
title: HYB-426 step 4 console, M01 selects all matching through a target list
status: stable
ticket: HYB-426
updated: 2026-11-29
---

# Scope

This is the console half of step 4 in the [design](design.md). It moves M01's *Select everyone who matches* to the target list contract. The server half is [step 4 server](step-4-server.md).

# Change

The new helper `modules/identity/pages/users/match-fix.ts`, `fixThroughList`, runs two commands in order:

1. **`target_list.fix`.** It sends the screen's filter values with the `list_version` and count from M01's count read, as the seen basis and seen count.
2. **`bulk_revocation.add_target_list`.** It sends the list ID and digest.

Each command keeps one idempotency key and retries once on a revision conflict, as M01 did before. If staging fails after the list was fixed, the helper discards the list on a best-effort basis, so the list does not hold one of the owner's open-list slots. It then passes the original refusal on unchanged.

`Matching.tsx` calls the helper instead of `bulk_revocation.add_matching`. Its counting, refusal causes, re-authentication and rendering are unchanged. M01 already notes a fixed count that differs from the counted one (`countNote`), so it does not use the shared selection bar's count confirmation. The shared `SelectionBar` is first rendered by the next adopter, HYB-427 export.

`add_matching` stays on the server. No console code sends it any more.

# Verification

- `tsc` is clean, and the full console suite passes. `match-fix.test.ts` covers three behaviours:
  - the exact fields and targets of both commands;
  - one retry per command with the same key, and a second conflict passed on;
  - a staging refusal that discards the list and passes the refusal on, even when the discard fails; a fix refusal sends nothing else.
- **Rendered checks** run against the sample server:
  - `bulk-removal-qa`: 53 passed, 0 failed. The server log shows 4 `target_list_fixed` and 4 `bulk_revocation_from_target_list` entries, and no `add_matching`.
  - `users-qa`: 164 passed, 0 failed.
- The owner still has to accept the screen.

# Remaining

- **HYB-437:** M01 rechecks each target at prepare and execute.
- **HYB-436:** a read of the owner's open lists.
- **`add_matching`:** remove it once nothing calls it. Filed as a follow-up when this ticket closes.
