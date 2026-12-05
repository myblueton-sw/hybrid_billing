---
type: VerificationRecord
title: HYB-215 review record
description: Records what each HYB-215 step built, the checks executed, the mutation results and the independent review outcomes, with deviations from the design and remaining limitations.
status: draft
ticket: HYB-215
updated: 2026-12-05
tags: [HYB-215, W-21, claims]
sources:
  - resource: design.md
---

# HYB-215 review record

# Step 1. Pinned reservations, batches, checks and cancellation

Built on branch `feat/HYB-215-step1` from main `f192a8f5`, on a MacBook Pro. Only `modules/claims` and this record changed.

## What was built

- **Pinned reservations.** `Application.Pinned` requires `Lifetime` 0 and never expires. Without it, the lifetime stays 1 to 86,400; a negative lifetime is invalid either way. `Release` releases a pinned reservation; `replaces` may replace one in the same scope.
- **Credit.** `Application.Credit` is allowed in `interval` mode only. It marks a rule-level application whose signed sum is negative; the amount is the magnitude.
- **Digests.** The two new members are printed after the existing fields as `credit` or empty, then `pinned` or empty, and only when either is set. An application without them prints exactly as before, so every HB-214 digest pin is unchanged.
- **`ReserveBatch(workspace, apps, actor)`.** All or none. Members are judged in canonical order (contract, component, instance, start, identifier), and each later member sees the earlier ones. Errors are judged in this order: batch size (`ErrLimit` over `Limits.Batch`), then form (including an identifier twice or an empty batch), then each member in canonical order. A refusal or error returns `BatchRefusal{Index, Application, Reason}`, where `Index` is the member's position in the caller's slice. Every write is staged with an undo step and rolled back on any refusal or error, including a workspace created by the batch. Views return in the caller's order. `Reserve` is now a batch of one, with unchanged behavior.
- **`Check(workspace, apps, actor)`.** It runs the same judgement and always rolls back, so it stores nothing.
- **`ConfirmPinned(workspace, ids, actor)`.** All or none, with no N6 eligibility or capacity re-judgement. It is rejected (`Refusal{Application}`) when a member is not pinned, or is not reserved, confirmed or reversed. Confirmed and reversed members are repeats. `Confirm` keeps N6 unchanged.
- **`CancelReversal(workspace, id, actor)`.** It takes a pending reversal to `cancelled` and records the actor and time. A repeat returns it, whoever repeats. An effective reversal cannot be cancelled. `ApproveReversal` rejects a cancelled reversal. Cancelled reversals stay in `Reversals`, count toward the limit and free nothing.
- **`ApplicationID(workspace, candidate, candidateDigest, row)`.** Returns `ca-` and 40 hex characters of a length-prefixed SHA-256 print labelled `billing_application_id_v1` (R10). A re-sent batch under these identifiers is an identical repeat.
- **Rule-level scope.** `<instance>.rule` is an ordinary declared instance, so it needs no new code. Tests show the following together in one batch:
  - a usage source on `main`, a rule-level application on `main.rule`, a credit discount on `fee-1.rule` and a fee with amount 0;
  - an `interval` application on `main` refused `mode_mismatch`;
  - a second rule-level application for the same period refused `already_claimed`.

## Public contract of step 1

- `Application.Pinned`, set exactly when `Lifetime` is 0, and `Application.Credit`, allowed in `interval` mode only. Both are printed in the digest only when one is set.
- `ReserveBatch`, `Check` and `BatchRefusal{Index, Application, Reason}`. `Index` is the member's position in the caller's input slice.
- `ConfirmPinned`, `CancelReversal` and the reversal state `ReversalCancelled` (`cancelled`).
- `ReversalView.CancelledBy` and `ReversalView.CancelledAt`.
- `ApplicationID`, printed under the label `billing_application_id_v1`.
- Two new refusals (C1, C2), both `ErrRejected`:
  - a pinned reservation can be replaced only by a pinned application;
  - an identical repeat of a pinned application that is released or replaced. An unpinned repeat still returns the stored state as in HB-214.

## Deviations from the design

- **D1. `Check` stores no hold in step 1.** The coordinator's brief asked for `Check` to store a journaled `route_unknown` hold when `hold` is true. The design places hold records in step 2 (7.2) and the journal in step 3, so in this step `Check` takes no `hold` argument and stores nothing. Step 2 adds the argument and the hold record; step 3 journals it.
- **D2. Digest of the new members.** Design 4.1 says the new members are printed with "absent printed as empty, so existing digests are unchanged". Printing an empty field always changes the hash, so both members are printed only when either is set. This keeps the stated goal, unchanged existing digests, and is pinned by `TestPinnedAndCreditDigests`.
- **D3. `ApplicationID` lives in the module.** R10 assigns the derivation to the server. The function is placed here so that step 6 uses one tested definition. Nothing calls it yet.
- **D4. Cancellation rights.** Who may cancel (the author, or an approver other than the author) is a server rule (step 5). The module accepts any valid actor and records it.

## Executed checks

Run on 2026-12-05 in `/private/tmp/hyb2151` (macOS, arm64):

| Check | Result |
| --- | --- |
| `gofmt -l modules/claims` | No output |
| `go vet ./modules/claims` and `GOOS=linux GOARCH=386 go vet ./modules/claims` | No output |
| `go test -race -count=1 ./modules/claims` | `ok` |
| `go test -count=3 ./modules/claims` | `ok` |
| Statement coverage | 99.5% |
| `git diff --check` | Clean |

## Tests added

Literal tests:

- pinned reservations after 400 days;
- invalid lifetime and credit forms;
- `ConfirmPinned`: no re-judgement after a superseding revision, an unpinned member, a released member, repeats including a reversed member, every error kind, and the tenant boundary;
- batches: a batch of three whose third member overlaps the first, refused with index 2 and nothing stored (no application, scope, source or workspace left behind); later members seeing earlier ones for capacity and capacity mismatch; errors rolling back earlier members and a replacement; room counting earlier members;
- canonical order across contract, component and instance in both input orders;
- replacement of a pinned reservation, within a scope and across scopes;
- the rule-level scope;
- digests;
- identifiers;
- cancellation, including history and the limit;
- concurrency: eight goroutines, 20 rounds, each reserving a month plus 40 units of one source in a batch. Exactly one whole batch wins, under the race detector.

**Property test `TestBatchProperties`** (seed 20261205, 150 rounds of 60 steps):

- **Steps.** Random batches of 1 to 5 members over fee, usage, rule-level, unknown-route and undeclared scopes, with pinned and unpinned members, credits, replacements, repeats and conflicts, mixed with releases, `ConfirmPinned` calls and clock moves.
- **Two registries in lockstep.** One receives each batch in the caller's order. The other receives a shuffled copy, first through `Check` and then through `ReserveBatch`.
- **Checked after every step:**
  - the outcome (error kind, refused application and reason) is equal across input order and between `Check` and `ReserveBatch`;
  - `Check` leaves the registry byte-identical;
  - a refused or erroneous batch leaves the registry identical, and an accepted batch stores every member;
  - the two registries stay identical;
  - no two active interval applications of a scope overlap; one mode and currency per scope; a source under one scope and never over capacity, checked with `math/big.Rat`.
- **Reach.** Each of these outcomes was reached at least five times: accepted batches; `already_claimed`, `capacity_exceeded`, `mode_mismatch`, `route_unknown`, `unknown_instance` and `capacity_mismatch`; conflict, rejected, invalid and limit errors; and accepted and rejected `ConfirmPinned` calls.

## Mutation check

A Python script in the session scratchpad (not committed) applied 34 hand mutants to the new and changed lines of `batch.go`, `reserve.go`, `ledger.go` and `digest.go`. It ran the package tests for each, read every restored file back, and used a separate build cache.

The first run killed 24, broke 5 builds (unused variables) and left 5 surviving:

- the negative-lifetime bound;
- three canonical-order comparisons (contract, component, instance);
- the reversed state in `ConfirmPinned`.

Tests were added for each survivor (`TestCanonicalOrderAcrossScopes`, `TestBoundsOfTheNewForms`). The five broken mutants were rewritten to build. The second run of all 34 killed all of them, with none surviving and none broken.

## Conditions for later steps

- **Step 6b (C4).** ERP preparation checks that every application passed to `ConfirmPinned` for the candidate is reserved, pinned and belongs to that candidate, and refuses `claim_not_pinned` otherwise.

## Not verified

- Hold records, the journal and every server use start in steps 2 to 6.
- No real billing input was used.

# Step 1 review outcome

Independent read-only review of revision `f2e20e64` (2026-12-05): **APPROVE WITH CONDITIONS**. D1 to D4 are accepted. Conditions C1 to C4 were taken in the amended commit:

| Condition | Resolution |
| --- | --- |
| C1 an unpinned application could replace a pinned reservation | `reserveLocked` rejects a replacement of a pinned target unless the new application is pinned; `TestPinnedReplacementAndRepeats` |
| C2 an identical repeat could return a released or replaced pinned reservation as if it stood | The repeat is rejected and the state is unchanged, through `ReserveBatch`, `Reserve` and `Check`; same test |
| C3 public-contract list incomplete | Section "Public contract of step 1" above |
| C4 ERP preparation guard | Recorded under "Conditions for later steps" for step 6b |

Mutation run on the C1 and C2 lines: 7 mutants, 7 killed, none surviving or broken. After the corrections: `gofmt -l`, `go vet` (also `GOOS=linux GOARCH=386`), `go test -race -count=1 ./modules/claims` and `git diff --check` all pass. These corrections were not reviewed again.
