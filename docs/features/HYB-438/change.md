---
title: HYB-438, retire bulk_revocation.add_matching
status: stable
ticket: HYB-438
updated: 2026-11-29
---

# Why

Since HYB-426 step 4 (PR 605), M01 fixes a target list with `target_list.fix` and stages it with `bulk_revocation.add_target_list`. No console code or tool sends `bulk_revocation.add_matching` any more. The only remaining mention was the console's command-ID type, `apps/console/src/service/admin.ts`, and this change removes it too.

Keeping `add_matching` would leave two paths to the same draft. The old one skips the target list's per-target checks at use, which are visibility and role right, and its owner-only list.

# Change

**Removed from `apps/api/server`:**

- the `addMatching` handler and its definition in `bulkstage.go`;
- its trust-hold row in `trusthold.go`.

`matchingFields` and `matchingDefinition` stay, because `target_list.fix` uses them.

**Tests now cover the same behaviour through the new path:**

- The server test helper `match` now runs `target_list.fix`, then `bulk_revocation.add_target_list`. Every earlier matching test therefore exercises the new path.
- Field refusals and fault cases now call `target_list.fix` directly.
- The log test expects the `target_list_fixed` and `bulk_revocation_from_target_list` lines. It still checks that the search text and logins are never logged.
- The OpenAPI test checks that `add_matching` is gone, and that both new commands carry `x-step-up`.
- The trust-hold table test expects 202 rows.

**Docs updated:** the M01 binding entries in `docs/ui/screen-binding-fields/identity.md` and `docs/ui/screen-binding-register.md`, and the select-matching glossary entry.

Historical feature records keep their mention of `add_matching` as history.

# Verification

- The full API suite passes. The console typecheck passes after the command-ID removal.
- The tests named `TestAddMatching*` were renamed `TestSelectAllMatching*`.
- **Independent review:** pass, with no blocking findings; its two notes were taken. The ledger replay rebuilds executed jobs only, and records the origin as `command`, not as a command ID, so no replay needs the retired ID.
