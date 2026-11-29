---
title: HYB-426 design, page selection versus a server-fixed target list
status: stable
ticket: HYB-426
updated: 2026-11-29
---

# Rule

These rows of the bulk-table contract govern this design ([ui-design.md](../../planning/v1.16/ui-design.md), lines 410-432):

- **선택 (selection).** Selecting the current page and selecting everything matching the filter are different actions. A whole-filter selection is a server manifest that fixes its targets, its exclusions and its base revision. The client never carries 100,000 IDs.
- **선택 변경 (selection change).** A change of filter, workspace or period states whether the selection is kept. It never widens the selection to another scope silently. The revision and the caller's permission are checked again just before execution.
- **집계 (totals).** Rows the caller may not see are never counted first and hidden later. The same holds for logs and error text.

# What exists

**M01 (users).** Bulk revocation is the only server-fixed list. Its parts are the `bulk_revocation.add_matching`, `remove_targets`, `prepare` and `execute` commands, and `modules/bulkrevoke`.

- `add_matching` re-runs the users filter on the server (`bulkstage.go:102-134`).
- `Prepare` fixes the sorted targets, the exclusions and a digest (`manifest.go:31-118`).
- `Execute` checks three things: the digest, the server revision with a permission recheck (`modules/commands/execute.go:358-369`), and each target's version (`bulk.go:79-127`).
- The list is specific to revocation, and its `FixedRevision` is shown but never compared.

**M05 (sessions)** has a second, purpose-built selection (`sessionselection.go`).

**Elsewhere.** O01 view-group drafts and B01 cost items keep ticked IDs in the client. There is no shared console selection part.

**Specs.** Many specs require bulk actions that bind a server target list. Examples are B09 line 174 (repeated in B10, B11, I04, M02, S02, S03, S06, U01 and U02), C02 line 70, I04 line 110 and R01 line 88. The screens behind most of them are not yet served by the API.

# Decision

Build one generic fixed target list, and let each screen plug in through an adapter. M01 users is the first adapter and the first adopter. HYB-427 (export) is the next consumer.

It is called a *target list* (`target_list`), because `selection` is already taken: M01 bulk drafts have a `Selection` field (`modules/bulkrevoke/registry.go:178`), and M05 serves `/api/v1/me/sessions/selections` (`boundary.go:107-108`).

## 1. Module `modules/targetlists`

A target list holds the following fields.

| Field | Meaning |
| --- | --- |
| `id` | Opaque reference `tl-<n>` |
| `area` | The list it was made from, for example `identity.users` |
| `workspace`, `owner` | Bound at creation. Any other caller gets *not found*, never *forbidden*, so its existence is not disclosed |
| `filter` | Canonical sorted filter terms, as the area parsed them |
| `basis` | The area's list basis when the targets were fixed (for users, `list_version`) |
| `revision` | The server revision when the targets were fixed |
| `matched` | The number of targets the filter matched |
| `targets` | Sorted, unique IDs; never sent whole to the client |
| `excluded` | A subset of `targets`, each with a reason: `user` (removed by the caller) or an area reason given at use |
| `digest` | SHA-256 over the canonical ID, area, workspace, owner, filter, basis, revision, targets, and each exclusion with its reason |
| `fixed_at`, `expires_at` | Creation time and expiry |
| `state` | `open`, `used` or `discarded`. An expired list reads as *not found* |

**Invariants.**
- Targets never change after the list is fixed. Nothing re-matches and nothing widens.
- `excluded ⊆ targets`. Each exclude or include changes the digest.
- A used or discarded list cannot change.

**Limits.** These are installation defaults that an operator can change (settings, as for `bulkrevoke`):

| Limit | Default |
| --- | --- |
| Targets per list | 100,000 |
| IDs per exclude or include call | 500 |
| Open lists per owner | 3 |
| Target IDs held across the installation | 1,000,000, reserved at fix time and released at use, discard or expiry |
| Lifetime | 30 minutes |

The target limit can never exceed the area's own matching bound. For users, that is `BulkMaxMatching` (`settings.go:233`). A fix that would exceed it is refused with `target_list_too_many`.

The store is in memory, like `bulkrevoke` and the M05 selections. A list is 30-minute working state, not a ledger. A restart drops it, and the screen then says the fixed list expired.

What must last is kept elsewhere:
- The consumer's own record copies the effective targets it acted on.
- Fix, use and discard are written to the existing operation record. Only counts and filter keys go there, never target IDs.

## 2. Server area registry and wire contract

An area adapter supplies five things. The first four are:

1. a filter parser from query fields, which reuses the screen's own list parser;
2. a matcher that returns every visible target ID within the area's scan bounds, with the current basis;
3. the permission needed to make a selection;
4. a current basis function.

A matcher that stops on its scan budget refuses with `target_list_scan_stopped` rather than fix a partial list (HYB-428 hands this case to a job later).

An adapter also supplies a fifth part: **a per-target permission check**. It tells, for one caller and one target, whether the caller may currently see the target and whether the caller may act on it. Area reads and consumers use it for every target. A workspace-level gate alone is not enough, because the same caller may be allowed to change customer A's rows and only to view customer B's (ui-design.md line 430).

**Commands** go through the shared commands layer, so the expected revision, idempotency and permission recheck apply:

| Command | Input | Output |
| --- | --- | --- |
| `target_list.fix` | `area`, filter fields, `seen_basis`, `seen_count` | `target_list`, `digest`, `matched`, `basis`, `basis_changed`, `count_changed`, `fixed_at`, `expires_at` |
| `target_list.exclude` / `target_list.include` | `target_list`, `digest`, `ids` (≤ 500) | new `digest`, `excluded` |
| `target_list.discard` | `target_list` | - |

**The fix never refuses for a changed basis.** `list_version` moves on any directory write (`users.go:177-179`), so a refusal would make fixing nearly impossible on a busy installation. Instead, the fix runs the same filter at the current basis; the same filter cannot widen the scope. It returns `basis_changed` when the basis differs from `seen_basis`, and `count_changed` when `matched` differs from `seen_count`. The screen asks the user to confirm the fixed count before anything uses the list when `count_changed` is true.

The `digest` given to exclude and include must match the current one; otherwise the call is refused with `target_list_changed`. Commands within one workspace are already serialised by the workspace lock (`modules/commands/execute.go:298-305`).

**One refusal for every unknown list.** Every command and read answers the same way, with `target_list_not_found`, when the list belongs to another owner, workspace or area, has expired, or never existed. The commands layer otherwise turns an unresolved target into `permission_denied` (`execute.go:333-334`). The handler resolves the list before that layer can tell these cases apart, so the answer never discloses that someone else's list exists.

In practice:
1. The command's target resolver always reports the list as found. A not-found answer from the resolver would become `permission_denied` (`execute.go:333-334`).
2. The command's apply step looks the list up and refuses with `target_list_not_found`.
3. The workspace-level permission gate still runs before the apply step (`execute.go:330-337`), so a caller without the area permission gets `permission_denied`. That answer depends only on the caller's own permission, so it discloses no one's list.
4. Step 2 adds `target_list_not_found`, `target_list_changed`, `target_list_too_many`, `target_list_scan_stopped` and `target_list_basis_changed` to the commands error-code registry and to OpenAPI.

**Reads** (owner only):

Every read first rechecks the caller's permission for the area. If the permission is gone, the read answers `target_list_not_found`.

- `GET /api/v1/target-lists/{id}` returns a summary:
  - `area`, filter terms, `digest`, `basis`, `revision`, `fixed_at`, `expires_at` and `state`;
  - `matched_at_fix`, labelled as the count when the list was fixed;
  - `visible_now` and `excluded_visible`, counted only over targets the caller can see now;
  - `current_basis` and `basis_changed`, so a screen can say its list is older than the data.
- `GET /api/v1/target-lists/{id}/targets?after=<id>&limit=<n>` returns targets in ID order:
  - the page uses a keyset cursor and a limit of at most 100;
  - it lists only targets the caller can see now, each with `excluded` (and its reason) and the area's display fields;
  - a target the caller can no longer see is left out entirely, with no ID and no placeholder.

The summary's `matched_at_fix` is a number the caller was allowed to see when the list was fixed. It is never broken down by target.

**Use by a consumer command.** A consumer command (for example a future `bulk_revocation.add_target_list`, or HYB-427's export) takes `target_list` and `digest`. The server then:

1. resolves the list for the same owner, workspace and area, and refuses if it is expired, used or discarded;
2. checks that the digest matches;
3. compares the area's basis now with the fixed basis:
   - if they differ, the consumer decides from its own rules whether to hold back changed targets (as M01 does per target version) or to refuse its own use with `target_list_basis_changed`. This refusal belongs to the consumer at use; the fix itself never refuses for a changed basis;
   - it never re-matches;
4. lets the commands layer recheck the workspace-level permission just before execution;
5. **checks each non-excluded target** with the area's per-target permission check, just before execution. A target the caller may no longer act on is held back with the reason `permission_changed`. A target the caller may no longer see is held back as well and counted only as "not available", with no ID;
6. marks the list `used` in the same step that commits the consumer's result. A replay of the same idempotency key returns the stored result and does not use the list again.

## 3. Shared console part `shared/selection`

The console part keeps the plain word *selection*, because it covers both page ticks and a fixed target list.

**The selection bar** shows two distinct actions and states:

- *Select this page (n)* ticks the visible rows. These are client-held, bounded by the page size, and always shown as "n on this page".
- *Select all matching (N)* calls `target_list.fix` with the count the user saw. It then shows the fixed list: its filter chips, "N fixed at <time>", the excluded count, and *Review* and *Discard*. If `count_changed` is true, the bar first says "N matched now, M shown before" and asks the user to confirm.
- The two never merge silently. Fixing a whole selection while page rows are ticked asks first, as M01 does today.

**Scope change:**
- A workspace or period change clears page ticks. A fixed list from another scope is discarded and the screen says so.
- A filter change keeps the fixed list with its own filter, labelled "keeps its filter", and offers *Discard and fix again*.
- Page ticks that the new filter hides are counted as "n selected, m not shown".

**Expiry, a changed basis or `not found`** each show a stated outcome and the *fix again* action. The screen never keeps a stale count.

## 4. Steps

Each step is its own PR, with an independent review because each changes a public contract or tenant boundary.

1. `modules/targetlists` with unit and property tests for the invariants and limits.
2. The server area registry, the users adapter, the commands, the reads, OpenAPI and server tests (owner isolation, not-found for other callers, the `basis_changed` and `count_changed` flags, scan-stopped refusal, keyset targets).
3. The console service and `shared/selection`, with model tests.
4. M01 adoption. The *select all matching* flow fixes a target list, and the new `bulk_revocation.add_target_list` command consumes it. `add_matching` stays for compatibility, with a deprecation follow-up ticket. An end-to-end test narrows a permission between the fix and the execution. Then the rendered check runs in EN, KO and AR.

Step 2 also registers the new routes in the step-up and trust-hold route tables (`stepup.go:33`, `trusthold.go:237`).

# Review

An independent architect and tenant-security review approved this design with conditions on 2026-11-29. All of its findings were taken, and a bounded re-review approved the corrections. The leftover wording that re-review found was corrected too:

- **Blocking.** Per-target permission at use. Reads and counts limited to what the caller can see now, with no `not_visible` IDs.
- **Non-blocking.** One `target_list_not_found` answer. The fix runs at the current basis, with `basis_changed` and `count_changed` in place of a refusal. An installation-wide reservation of target IDs. A digest over ID, owner and reasons. `used` marked at commit. The target limit capped at the area's own matching bound. New names to avoid the M01 and M05 `selection` names.

# Limits of this design

- Only the users area is built here. Other screens adopt the selection as they gain live API reads, under their own tickets.
- M05 sessions keep their purpose-built selection for now. Moving them is a follow-up.
- A list larger than the scan bounds cannot be fixed until HYB-428 adds the job hand-off.
