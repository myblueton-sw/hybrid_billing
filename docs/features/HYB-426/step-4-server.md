---
title: HYB-426 step 4 server, bulk revocation takes a fixed target list
status: stable
ticket: HYB-426
updated: 2026-11-29
---

# Scope

This is the server half of step 4 in the [design](design.md). M01 bulk revocation becomes the first consumer of a target list. The console change is a separate PR.

# What was built

`bulk_revocation.add_target_list` is defined in `apps/api/server/bulkstage.go`. It takes `target_list` (an ID) and `digest`, and it targets the same `bulk-revocations` collection as `add_matching`. It runs under the commands layer's workspace lock and follows the design's use steps:

1. **Area permission.** The caller needs both `administer_installation` and `revoke_access_in_bulk`. The command definition checks the bulk right, and the bulk handler checks the installation right again.
2. **Resolve the list.** `Effective` resolves the list for the same owner, workspace and area, checks the digest, and returns the targets the owner did not exclude. Any unknown list answers `invalid_stage`, and a stale digest answers `revision_conflict`.
3. **Check each target.** A target the caller can no longer see is left out and counted as `not_available`, with no ID. A visible target whose role the caller may no longer change is held back and counted as `permission_changed`. If nothing is left, the command answers `prerequisite_failed` and the list stays open.
4. **Stage the draft.** The targets that are left are staged with `AddMatching`, using the list's filter terms, fixed time and revision. Prepare therefore re-matches them against the same filters, exactly as for `add_matching`.
5. **Use the list.** `Use` closes the list. If it fails, for example because the list expired in between, the staged draft is discarded and the command fails. A replay of the same idempotency key returns the stored result without using the list again.

**Outcome fields:** `draft`, `count`, `matched`, `fixed_at`, `fixed_revision`, `target_list`, `excluded_by_you`, `not_available`, `permission_changed` and the filter terms. The log line carries the counts and list ID, never target IDs.

The area table is now built once when the server starts (`s.areas`), instead of on every call.

`add_matching` stays for compatibility. Moving the console to `add_target_list` is the console half of step 4.

# Not in this step

M01's own `prepare` and `execute` work as they did before. `prepare` refuses the whole list when one role cannot be changed, and neither step checks each target's visibility again. This applies equally to `add_matching` and `add_targets`. It is filed as HYB-437, which needs its own permission review.

Until HYB-437 lands, a target's visibility can still narrow between staging and execute. In the users area the right to change a role is checked per caller (`bulkimpact.go:169-171`), so in practice holding back is all or nothing. A partial hold-back with `permission_changed` above zero is therefore not tested.

# Verification

- **Go.** The full API suite passes. The new tests in `bulk_targetlist_test.go` cover:
  - a draft equal to the list's targets, after which the list reads as not found and cannot be taken twice;
  - the owner's exclusions staying out, and a stale digest being refused;
  - another holder of the bulk right, unknown and malformed lists, and a caller who lost the installation right between fix and use;
  - a caller who is no longer an installation holder: every target is held back, and the list stays open;
  - an open revocation draft refusing the use while the list stays usable;
  - a target the caller can no longer see being counted in `not_available`, never named, and never staged;
  - a list that expires between reading and using it, which discards the staged draft.
- **Expiry test.** It relies on the registry reading its clock three times: fix, read, use. A change to that count would need the test adjusted.
- **Planted fault.** Removing that discard made the last test fail. The code was restored afterwards.
- **Independent review.** It found two blocking issues: no per-target hold-back at use, and missing tests. Both are fixed here, and a bounded re-review passed. Its note on the existing `prepare` and `execute` behaviour is filed as HYB-437.
