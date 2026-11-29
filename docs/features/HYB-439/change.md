---
title: HYB-439 change, the O03 contracts list pages on the server
status: stable
ticket: HYB-439
updated: 2026-11-29
---

# What was built

This change follows the [design](design.md).

## Server

The read lives in `apps/api/server/contractlist.go`, `listContracts`:

- It takes `on`, `state`, `settlement`, `path`, `buyer`, `after` and `limit`, where `limit` is 1 to 100 and defaults to 50. It refuses unknown names, unknown values and repeated parameters with 422.
- It examines the workspace's contracts in ID order, up to `contract_list_scan`. That is a new organization setting, counted in contracts, with a default of 1000 and a range of 100 to 10000.
- A first page has no `after`. It returns:
  - `count`: exact, or `lower_bound` when the scan stopped;
  - `buyers`: every examined contract's buyer, ignoring the filters;
  - up to `limit` matching rows.
- A continued page starts just after the cursor's contract. It returns rows only, with `count` and `buyers` set to null.
- `next` is `<fingerprint>.<id>`. The fingerprint covers the resolved day, the four filters and the server revision. An `after` with another fingerprint answers 409 `revision_conflict` on `after`.
- `scan_stopped` and `scan_budget` say when the scan stopped, and `order` is `"id"`.
- OpenAPI `x-reads` gains `/contracts`. It records the parameters, the cursor binding, the count rule and the scan.

## Console (O03)

- `api.contracts(query)` sends the day, the filters and the cursor. The page parser reads the new fields.
- O03 no longer filters in the browser:
  - It reads the first page when the day or the filters change.
  - *Show more contracts* appends the next page.
  - A stopped scan shows the shared `ScanRange` line and *Continue searching*.
  - A 409 says the contracts changed and loads again from the start.
- Counts use the server's count, "Contracts: at least N" when it is a lower bound. Once the list is paged to the end, the loaded rows count as exact. "Showing N" appears while more pages remain.
- The buyer choices are the server's `buyers` merged with the buyers of loaded rows.

# Verification

**Go.** The full API suite passes. The new tests in `contractlist_test.go`:

- With 35 contracts and pages of 7, every contract is listed once, in ID order, with an exact count. Each of six filter combinations, paged in fours, equals the old client filter over the same rows. The buyer choices are the same under every filter.
- With 155 contracts and a budget of 100, the first read stops with a lower-bound count and a `next`. Continuing lists every active contract exactly once, the same as an unstopped read.
- The cursor is refused after a change of day, of filter, of revision, or a forged mark. The same query continues. Twelve malformed queries are refused with 422.

Two more server tests cover the review notes. In one, a continued page stops at its own budget: 150 contracts, a budget of 50 and the buyer filter. Paging through every stopped step still lists each match once. The other checks the OpenAPI `/contracts` entry. The settings tests count six organization settings.

**Console.** `tsc` is clean, and the full suite passes with 1,621 tests and 0 failures. The new and updated tests cover:

- `queryOf` and buyer merging;
- `merged`, which adds no repeats and keeps the count;
- `countText`, which is exact at the end of the list;
- the read path and the parsing of the paging fields.

**Rendered checks:** `list-return-qa` 162/0, `opened-states-qa` 254/0 and `views-qa` 1,986/0. The sample data has five contracts, so these rendered runs show the first page only. Paging and the stopped state are covered by the Go and console tests, not by a rendered run. The owner's screen acceptance is still to come.

# Review

The independent change review found no blocking issues. Its non-blocking notes were taken:

- *Show more* uses the filters its page was loaded with, and is disabled while a reload runs. The paging state resets on every reload.
- "At least N" never falls below the rows shown.
- The summary shows "At least N" without repeating its label.
- A buyer set in the address stays among the choices.
- The list-changed notice says "data" changed and that the list is being loaded again.
- The unused `countOf` copy was removed.
- The missing tests were added: the continued-page budget and the OpenAPI entry.

Left as they are:

- The empty text for a stopped scan with no rows yet. `ScanRange` and *Continue searching* explain that state.
- The order of the `on` check, which leaks nothing.

# Limits

The cursor is bound to the installation-wide revision, so any write makes a continued page reload from the start. This is correct, but happens more often than necessary; see the design.
