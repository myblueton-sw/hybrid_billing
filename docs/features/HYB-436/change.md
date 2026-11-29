---
title: HYB-436, a read of the caller's own open target lists
status: stable
ticket: HYB-436
updated: 2026-11-29
---

# Problem

The HYB-426 step 2 review found a gap. A caller who loses a target list's ID cannot reach that list again, for example after closing the tab between fixing a list and staging it. The list keeps one of the caller's open-list slots (`target_list_open_per_owner`, 3 by default) until it expires, which takes 30 minutes by default.

# Change

**Module.** `Registry.Open(area, workspace, owner)` (`modules/targetlists`) returns that owner's open lists for the area in that workspace, oldest first. Expired, used and discarded lists are not included.

**Server.** `GET /api/v1/target-lists?area=<area>` (`apps/api/server/targetlistread.go`) returns `{revision, area, lists}`:

- Each list is the same summary as the single-list read, including `visible_now` and `excluded_visible`, which count only the targets the caller can see now. The summary building is now shared between the two reads.
- Admission and the area permission run first, as for the other target-list reads. An unknown area or parameter is refused.
- Another caller's lists are never listed.
- The read is recorded in OpenAPI `x-reads`.

**Console.**

- `targetListClient.open()` reads the caller's open lists. `discard` now needs only the list ID.
- M01's `fixThroughList` uses this read. If `target_list.fix` is refused, it reads the caller's open lists for the users area and keeps only the leftovers. A leftover is a list fixed at least 60 seconds before the server's time (`leftoverAfterSeconds`).
  - If there are no leftovers, or the read fails, the original refusal is passed on unchanged.
  - Otherwise it discards each leftover, ignoring failed discards. It then tries the fix once more as a new attempt, and passes a second refusal on.
- **Why only old lists.** M01 normally stages a list within seconds of fixing it, so a list older than a minute is almost certainly abandoned. A newer list may still be in use by another M01 tab, and is never touched.
- **Unneeded discards.** The server answers several different refusals with the same `prerequisite_failed`: nothing matches, too many match, open-list limit, and capacity. So the cleanup can also run when the refusal was not caused by open lists. It then discards only lists that are already abandoned, and the second refusal is passed on.
- **The read.** A list that closes during the read is left out. Lists fixed at the same moment are ordered by their number.

# Limits

- The open-list slot count covers every area, while this read and M01's cleanup see only the users area. When a second area produces lists, its leftovers will not be cleaned up by M01.
- A list fixed less than a minute ago and then abandoned still holds its slot until it expires.
- The 60-second cutoff is a constant in the console, not an installation setting. If an M01 tab stalls for more than a minute between fixing and staging, another tab could discard its list. The stalled tab's staging then fails with the usual refusal, and the user can select again.

# Review

An independent review found one blocking problem. The first version discarded every open users-area list on any refusal, including another tab's list that was still in use. M01 now discards only lists older than a minute, and the record states the behaviour accurately. The fix and its tests passed re-review.

# Verification

- **Go:** the full API suite and the module pass.
  - Module test: the owner's lists come back oldest first. Another owner, another workspace and another area each see only their own. Discarded and expired lists are not included.
  - Server test: the owner sees both of their open lists in order, with visible counts, and another holder of the bulk right sees none. A discarded list disappears, and bad parameters are refused.
- **Console:** `tsc` is clean, and the full suite passes (1,624 tests, 0 failed).
  - Leftovers are discarded and the fix is retried with a new key.
  - With no leftovers, the refusal is passed on with nothing discarded, and a second refusal is passed on too.
  - The open-lists read path and strict parsing are covered.
  - Only lists older than a minute are discarded, and a fresh list is never discarded. A failed read keeps the refusal, and a failed discard still allows the retry.
- **More server tests:** a holder who lost the installation right is refused on the list read, and a repeated `area` is refused. A module test checks that tl-9 is ordered before tl-10.
- **Rendered:** `bulk-removal-qa` passed 53 of 53.
