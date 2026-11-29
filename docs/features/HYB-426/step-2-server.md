---
title: HYB-426 step 2, the target list commands, reads and users area
status: stable
ticket: HYB-426
updated: 2026-11-29
---

# Scope

This step implements section 2 of the [design](design.md) on the server, with M01 users (`identity.users`) as the only area. It changes no console code. It uses the module from [step 1](step-1-module.md).

# What was built

**The users area** (`apps/api/server/targetlist.go`) has five parts:

| Part | How it works |
| --- | --- |
| Filter | Reuses the users list parser and the same filter fields as `bulk_revocation.add_matching` |
| Matcher | Walks the whole directory with the caller's identity and returns every visible human that matches. It is bounded by `bulk_revocation_max_matching`, which is also the list's area bound |
| Fix permission | Both `administer_installation` and `revoke_access_in_bulk` on the installation, the same pair `add_matching` needs today (`bulkstage.go:58-62`). It is checked by the commands layer and again in the handler, and the reads check it too |
| Basis | The users `list_version` |
| Per-target visibility | Asks the identity module which of the targets the caller can see now, in batches of `identity.PeopleLimit`, and keeps only humans |

**Commands.** These are registered through the shared commands layer, with a rationale (as for M01):

| Command | Target | Fields |
| --- | --- | --- |
| `target_list.fix` | `target-lists` | `area`, the users filter fields, `seen_basis`, `seen_count` |
| `target_list.exclude` / `target_list.include` | the list ID | `area`, `digest`, `ids` |
| `target_list.discard` | the list ID | `area` |

`fix` returns the list ID, digest, `matched`, `basis`, `basis_changed`, `count_changed`, the filter terms, `fixed_at` and `expires_at`. It never refuses for a changed basis or count. The trust-hold table allows all four commands, because none of them changes access.

**Reads.** Both take `area` and are recorded in OpenAPI under `x-reads`:

- `GET /api/v1/target-lists/{id}`. The counts `visible_now` and `excluded_visible` include only targets the caller can see now. `matched_at_fix` is the count when the list was fixed.
- `GET /api/v1/target-lists/{id}/targets`. Rows are in ID order, with `after` as the last listed ID and a `limit` of at most 100. A target the caller can no longer see is left out entirely.

**Settings.** These are installation defaults that an operator can change, with flags generated from the settings list:

| Setting | Default |
| --- | --- |
| `target_list_max_targets` | 100000 |
| `target_list_change_ids` | 500 |
| `target_list_open_per_owner` | 3 |
| `target_list_capacity` | 1000000; must not be below the target limit |
| `target_list_minutes` | 30 |

**Logs.** Fixing and discarding a list are logged with its ID, area, count and filter keys. Target IDs and filter values are never logged.

# Departures from the design

1. **No new error codes.** The commands layer has a closed set of codes, and it passes field names only for `invalid_request` and only when the field is declared (`modules/commands/execute.go:405-421`). Adding five codes would change that shared contract and every console mapping of it. The refusals therefore use existing codes:

   | Case | Answer |
   | --- | --- |
   | Unknown, expired, used or discarded list, or another owner's list | `invalid_stage` on commands, 404 `unsupported_command` on reads |
   | Stale digest | `revision_conflict` |
   | Nothing matched, too many, open-list limit, capacity | `prerequisite_failed` |
   | Malformed IDs or an ID outside the list | `invalid_request` on `ids` |

   The answer is the same for every unknown list, so it still discloses nothing. The cost is that the console cannot tell the `prerequisite_failed` cases apart. It shows one message for them, and the step-3 copy names the possible causes.
2. **Admission comes first.** A caller without the area permission, including one who has lost it since fixing a list, gets `permission_denied` before any list is looked up. That answer depends only on the caller's own permission and discloses no one's list.
3. **No separate scan-stopped refusal.** The users matcher walks the whole directory with no scan budget, so it stops early only when it has passed the area bound. That case is answered as "too many". A scan-stopped refusal belongs to HYB-428, once a matcher has a scan budget.
4. **The summary walks every target.** `visible_now` is computed on each summary read, by checking every target in batches. For the users area that is bounded by `bulk_revocation_max_matching`.

# Follow-up

There is no "my open lists" read. A user who loses a list's ID, for example by closing the tab, cannot reach that list and must wait for it to expire (30 minutes by default) before the open-list limit frees a slot. Filed as a follow-up ticket.

# Verification

- **Go.** The full API suite passes, with `go vet` clean. The new tests (`targetlist_test.go`) cover:
  - fixing for several filters, with the targets equal to the users walk, listed by keyset with no gaps;
  - a summary whose counts match;
  - discard, after which the list reads as not found;
  - `basis_changed` and `count_changed` without refusal, refused `seen_count` forms, and nothing matched;
  - exclude and include with digest checks, an outside ID refused, rows carrying their reason, and the original digest restored by an include;
  - a member refused at fix and read;
  - unknown and malformed lists, bad read parameters, and a fix aimed at a list;
  - a second holder of the bulk right getting the same not-found answer for the owner's list as for an unknown one, and being unable to change it;
  - visibility: a target the caller cannot see is left out of counts and pages, and paging resumes after the last listed row.
  - refusals for more matches than the area bound, and for a fourth open list;
  - a holder of the bulk right who lost `administer_installation` being refused at fix and read. A planted fault that dropped the installation check made this test fail.
- **Independent review.** It found one blocking issue: the fix permission did not require `administer_installation` the way `add_matching` does. That is fixed and re-reviewed. Its non-blocking findings were taken: the unreachable scan branch was removed, unused refusal field names were dropped, the OpenAPI schemas were completed with no undocumented cursor conflict, and the refusal tests were added.
- **Updated tables.** The trust-hold table test now expects 202 rows, and the proposal-store test exempts `target_list`, because these lists await no approval.
