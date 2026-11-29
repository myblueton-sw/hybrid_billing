---
title: HYB-426 step 1, the target list module
status: stable
ticket: HYB-426
updated: 2026-11-29
---

# Scope

This step builds `modules/targetlists`, section 1 of the [design](design.md). It has no server wiring; that is step 2.

# What it does

**Fix.** `Fix` stores the targets once, sorted and unique. The number it may store is the smaller of the installation's `MaxTargets` and the area's required `Bound`. It refuses in these cases:
- the input is malformed, there are no targets, or there are too many;
- the owner already has the maximum number of open lists in the workspace;
- the installation-wide target capacity is already reserved.

**Lookups.** Every lookup is scoped to the area, workspace and owner. Each of these cases returns the same `ErrNotFound`:
- the list belongs to another owner, workspace or area;
- the list has expired, been used or been discarded;
- the list never existed, or the ID is malformed.

**Exclude and include.** `Exclude` and `Include` take the current digest and up to `MaxChange` IDs. They refuse an ID that is not in the list, so a list never widens.

**Digest.** The digest is SHA-256 over length-prefixed fields: a version tag, the ID, area, workspace, owner, basis, revision, filter terms, targets, and each target's exclusion reason. Excluding an ID that is already excluded leaves the digest unchanged, because the list did not change. "Each exclude changes the digest" in the design means each change to the exclusions.

**Page.** `Page` returns a copied page of up to `n` targets after a keyset mark; the mark need not be a target itself. The caller applies per-target permission outside the registry lock.

**Effective and use.** `Effective` returns the non-excluded targets for a matching digest. `Use` and `Discard` close the list and release its reservation; expiry releases it as well.

# Conditions carried to step 2

- Step 2 must always pass the area's own matching bound (for users, `BulkMaxMatching`).
- A consumer calls `Effective` and `Use` inside the same workspace-locked command. If `Use` fails, for example because the list expired between the two calls, the consumer aborts its commit.
- Area exclusion reasons at use (design section 1, `excluded`) belong to the consumer's result. This module records only the user's own exclusions.

# Verification

- `go test -race` passes, with 96.8% statement coverage. The tests cover:
  - fix and refusals, including a bound above the limit;
  - isolation in every not-found case;
  - exclude and include with digest checks;
  - keyset pages;
  - use, discard, capacity and expiry;
  - digest coverage of every fixed field, and of field boundaries;
  - a concurrent reservation check;
  - a random-operation property test against a model.
- I planted two faults on purpose, and the tests caught each one. I restored the code afterwards.
  1. Letting exclude accept an ID outside the list.
  2. Leaking the reservation on release.
- **Independent review:** pass, with no blocking findings. Its non-blocking findings were taken: `Walk` was replaced by copied pages, the bound is now required, and digest, bound and race tests were added. Its conditions are carried to step 2 above.
