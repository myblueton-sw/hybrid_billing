---
title: HYB-439 design, the O03 contracts list pages on the server
status: stable
ticket: HYB-439
updated: 2026-11-29
---

# Problem

`GET /api/v1/contracts` (`apps/api/server/contracts.go`, `listContracts`) returns a row for every contract in the workspace in one read, with no paging and no scan budget. The O03 contracts screen (`modules/organizations/pages/contracts`) then filters those rows in the browser (`live-model.ts` `filtered`). It also builds its buyer choices from the loaded rows (`legalEntities`) and counts the loaded rows as the contract count (`Live.tsx:184`, `:205`).

Two sources ask for something else:

- The O03 spec (`docs/ui/screens/O03/spec.md`) requires server search with a stable order, a fixed snapshot or revision with a cursor, and no full data set held in browser memory.
- The bulk-table rule, [ui-design.md](../../planning/v1.16/ui-design.md) lines 410-432, says the same in its rows 정렬, 커서, 합계 and 성능 실패. Its 합계 row adds that a count must not pretend to be a total.

# Decision

## The read

Query parameters:

| Parameter | Values | Notes |
| --- | --- | --- |
| `on` | a day | Optional; defaults to today, as now |
| `state` | `not_started`, `active`, `suspended`, `ended` | Optional |
| `settlement` | `none`, `pending_final`, `settled` | Optional |
| `path` | `external_invoice`, `internal_chargeback` | Optional |
| `buyer` | an ID | Optional |
| `after` | a cursor | Optional |
| `limit` | 1–100 | Default 50 |

An unknown name, a value outside these sets, or a repeated parameter is refused with 422 `invalid_request`.

**Order.** Rows are ordered by contract ID, which `workspaceContracts` already sorts.

**Where each scan starts.** The scan budget, `contract_list_scan`, bounds every read. Reads differ in where they start and what they return:

| Read | Starts at | Returns |
| --- | --- | --- |
| First page (no `after`) | The first contract | `count` of every match, `buyers` (the distinct buyer IDs of every examined contract, ignoring the filters, for the filter choices), and up to `limit` matching rows |
| Continued page (with `after`) | Just after the cursor's contract | Up to `limit` matching rows only; `count` and `buyers` are `null` |

A continued page never rescans what came before it, so *Continue searching* always moves forward.

The cursor's fingerprint (below) ties every continued page to the scope of the first page. The first page's `count` and `buyers` therefore stay true for the pages that follow, and the console keeps them.

**When the budget runs out first:**

- The read stops, sets `scan_stopped` to true, and sets `next` to after the last examined contract.
- On a first page, `count` becomes `lower_bound`, and `buyers` covers only the examined contracts. The console then adds the buyer IDs of rows from later pages to the choices, so every loaded buyer can be chosen. A buyer that appears only in contracts the user has not yet reached is not offered until those rows load. This is stated as a limit.
- When the console has paged to the end, so that `next` is empty, the number of rows it loaded is the exact count. The console then shows that number as exact.

The pre-launch cap is 200 contracts per workspace (HYB-305), against a default budget of 1000, so in practice the first page's count is exact. The stopped and continued states are tested with a lowered budget of 100.

**The cursor is bound to its query.** `next` and `after` have the form `<fingerprint>.<contract ID>`. The fingerprint is the first 16 hex characters of SHA-256 over:

- the resolved `on` day;
- the four filters;
- the server revision (`s.Revision()`).

An `after` whose fingerprint differs from the current request's answers 409 `revision_conflict` on the field `after`. That happens when the day, a filter or the revision changed. The console then says the list changed, and reads from the start. This follows the users read's `list_version` and 409 precedent (`users.go:164`).

The server revision moves on any write in the installation, so a write unrelated to contracts also makes the console reload from the first page. There is no revision scoped to a workspace's contracts. Building one would mean rescanning every contract on each continued page, which this design avoids. This is a stated limit: the reload is correct, only more frequent than necessary.

**Additive response fields:**

| Field | Meaning |
| --- | --- |
| `next` | The next-page cursor, or empty |
| `count` | `{value, certainty}`, where `certainty` is `exact` or `lower_bound`; `null` on continued pages |
| `buyers` | Sorted buyer IDs for the filter choices; `null` on continued pages |
| `scan_stopped` | True when the scan budget ran out first |
| `scan_budget` | The budget used |
| `order` | Always `"id"` |
| `filters` | The filters as the server applied them |

`revision`, `on`, `today`, `impact` and `contracts` stay as they are.

**Setting.** `contract_list_scan` counts contracts examined per read. Its default is 1000, its range is 100 to 10000, and it must be at least the page maximum of 100, as with `org_filter_scan` (`orgsettings.go:27`, `:60`). It belongs to the organization settings group.

**OpenAPI.** `x-reads` gains `/contracts`, with:

- its parameters;
- `x-order: id`;
- the cursor binding;
- the 409 and 422 codes;
- the count certainty.

**Permission and scope** do not change. Admission and the workspace filter run first, so contracts outside the workspace are never examined, counted or listed among the buyers.

## The console, O03

`api.contracts` sends `on`, the filters, `after` and `limit`. The rest of the screen changes as follows:

- **Filtering and buyer choices.** O03 drops `filtered`, and takes the buyer choices from `buyers`. Buyer names still come from the parties read.
- **Paging.** The first page is read whenever the day or the filters change. *Show more* appends the next page. A stopped scan shows the shared `ScanRange` line from HYB-428 with *Continue searching*.
- **Counts.** The heading and summary show `count`. A lower bound is marked "at least N", and the number of loaded rows is never presented as the total.
- **A changed list.** A 409 on a next page says the list changed and reloads from the first page.
- **The selected contract** still opens when it is not on a loaded page, because the detail read is separate.

# Breaking change and consumers

The first read now returns at most 50 rows. The consumers are O03 (`admin.ts`), the server tests (`contracts_test.go`, `issuancesetupstepholderaccess_test.go`) and `tools/o03-setup-live-qa.mjs`. They all change in the same PR.

# Verification plan

**Go:**

- each filter, alone and combined, against the old client filter over the same rows;
- the exact count, and the buyer facet ignoring the filters;
- keyset pages with no gaps or repeats;
- 409 when the day, a filter or the revision changes between pages;
- the limit bounds, and refused names and values;
- a lowered budget of 100 over more than 100 contracts:
  - the first page stops with a lower-bound count and a partial `buyers`;
  - each continued page moves forward and returns null counts;
  - paging to the end lists every match exactly once;
- workspace isolation;
- the OpenAPI entry.

**Console:** model tests for the query and the count wording, the rendered O03 checks in EN, KO and AR, and `o03-setup-live-qa`.

**Review:** an independent review is required, because a public read contract changes.

# Review

An independent design review found four blocking problems in the first draft, and all four are taken here:

1. The screen is O03, not O02.
2. The counts would have shown the loaded rows as a total.
3. The buyer choices came from the loaded rows.
4. The cursor was not bound to the day, the filters or the revision.

Its non-blocking notes are also taken: the setting range and group, the OpenAPI entry, and the full list of consumers.

A re-review found that the design never said where each read's scan starts. That is now specified: the first page counts from the start, and continued pages start after the cursor and carry no count. Its note on the installation-wide revision is recorded as a limit. A second re-review passed; its note about buyers missing after a stopped scan is taken as above.
