---
title: HYB-437, M01 bulk revocation rechecks each target at prepare and execute
status: stable
ticket: HYB-437
updated: 2026-11-29
---

# Problem

The bulk-table rule (ui-design.md line 430) requires each target to be checked just before a bulk action runs. The HYB-426 step 4 review found that M01 bulk revocation did not do this:

- **Prepare** refused the whole list when the caller could not change one target's role (`apps/api/server/bulk.go`).
- **Execute** held back only the targets that had changed since the preview (`changedSince`). It never asked whether the executor could still see each target.

# Change

`mayAct` (`apps/api/server/bulk.go`) gives each target one of three answers:

| Answer | When | Reason value | Login kept? |
| --- | --- | --- | --- |
| Can act | The caller can see the person now and may change the person's role | none | yes |
| Not available | The caller can no longer see the person. Visibility is checked through the users area, `s.targetAreas()[areaUsers].visible` | `not_available` | no |
| Permission changed | The caller can see the person but may no longer change their role (`mayChangeRole`) | `permission_changed` | yes |

**At prepare:**

- A target that is not available is excluded with `not_available` and no login, as `not_found` already is.
- A target whose role the caller may no longer change is excluded with `permission_changed`.
- The rest are prepared.
- If every target fails, prepare still answers `permission_denied`, as it did before when the caller lost the right to change roles.

**At execute:**

- A failing target is held back with the same reason. For `not_available`, the held item keeps only the user ID (`modules/bulkrevoke/manifest.go`), so its login is never read back. The targets read (`Registry.Targets`) returns a target held as `not_available` reduced to its user ID too. The stored targets and the digest are unchanged.
- Targets that changed since the preview are still held with `changed_since_preview`.
- The rest are revoked. The anchor check runs on the targets actually revoked.

`bulkrevoke` gains `ExcludedPermission`, `ExcludedNotAvailable`, `HeldPermission` and `HeldNotAvailable`. Reasons are free strings in the item and exclusion reads, so these are additive values.

**Console.** M01 labels both reasons in EN, KO and AR, and lists them in the prepare summary with the other reasons:

- *permission_changed*: "You may no longer change this person's role"
- *not_available*: "No longer available to you"

Both rows usually show 0. Showing them is a visible change for the owner to accept on screen. The glossary (`docs/ui/terminology/product-glossary.md`) records both terms.

# Verification

- **Go.** The full API suite and the `bulkrevoke` module pass. The new tests in `bulk_recheck_test.go`:
  1. A target hidden before prepare is excluded with `not_available`, and the others are prepared. Its login does not appear in the exclusions read.
  2. A target hidden between prepare and execute is held back with `not_available`. The others are not held, and neither hidden login appears in the items read, while a visible target keeps its login.
  3. A prepare where every target is hidden is refused with `permission_denied`, and so is a prepare by a caller who may change no role.

  The existing role-ceiling test still expects `permission_denied`, and still gets it.
- **Planted fault.** An always-false execute recheck made test 2 fail. The code was then restored.
- **Console.** `tsc` is clean, and the console suite passes.

# Review

The independent review found one blocking issue: hidden people were excluded with their logins, which the exclusion and item reads then returned. That is fixed: hidden targets now carry `not_available` with no login. The first re-review found that the targets read still named such a person after execute. That read now reduces those targets as well, and a planted fault in the mask was caught. A second re-review passed. The review's other notes were also taken: the glossary entries, the visible-row note, the `targetAreas()` accessor, and the extra test assertions.

# Limits

In the users area, visibility for an administrator does not narrow in practice. The right to change a role is checked per caller (`bulkimpact.go:169-171`), so hold-backs are all-or-nothing outside tests. The structure is in place for areas where it does vary.
