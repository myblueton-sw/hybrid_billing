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

# Step 2. External orders, holds, restatements

Built on branch `feat/HYB-215-step2` from main `607a2d3b`, on a MacBook Pro. Only `modules/claims` and this record changed. The journal is left for step 3.

## What was built

- **External applications (R6).** `RecordExternal(workspace, application, reference, term, author)` records a pending application with origin `external`. In interval mode it takes a bounded `Term{Start, End}`: both ends are dates, the term contains the application's interval, and it must lie inside the covering revision's validity. Source mode takes no term. It must have no lifetime, pin, replacement or correction, and the covering revision must route the scope `external_order` with the same reference on a billable component and declared instance. `ApproveExternal(workspace, id, approver)` confirms it by a second actor. Both judge the scope with the same overlap, mode, currency, capacity and source rules. A pending external application is not active: it consumes, frees and blocks nothing, and `Confirm` and `Release` reject it.
- **Platform applications under `external_order`.** A platform application passes the route only when an active external application of the same reference stands in its scope. In interval mode the platform application must lie entirely inside that application's approved term. The normal overlap check still refuses any overlap with the external interval itself. In source mode, that application must be on the same source. It is then judged beside the external applications, so a source of 100 / 50 with 40 / 20 external takes 60 / 30 and refuses 61 / 30 `capacity_exceeded`. Without such an application the reason stays `routed_externally`. Revision approval keeps an active external application only under `external_order` with its reference, and a platform application only under `platform` or an opened `external_order`.
- **Holds (R7).**
  - **`route_unknown`:** `Check(workspace, apps, actor, hold)` with `hold` true stores or updates one hold per (scope, start, end) when the first refused member is `route_unknown`. It records the count, first and last seen and the last calculation. The batch is still rolled back.
  - **`claim_conflict`:** `RecordConflict` stores a hold keyed by candidate over existing applications. `ResolveConflict` records one proposer, and `ApproveResolution` by a different actor resolves it.
  - **Reads:** `Hold`, `Holds(workspace, contract)` and `ConflictHold` read holds. A `route_unknown` hold reads `resolved` once an approved revision gives the scope a known route.
  - **No change to capacity:** holds never change applications or sources.
- **Restatements (R8).** `Application.Fingerprint` is 64 lowercase hex and allowed only in source mode. `usage_restated` is judged after `source_in_other_scope` and before `capacity_exceeded`, on both new and bound sources. It refuses when an active application of another source in the same scope has the same fingerprint, unless `corrects` names an effective reversal of an application of that other source, or an effective dismissal covers the pair. `DismissRestatement` and `ApproveDismissal` (a second actor) record an unordered pair; `Dismissal` reads it.
- **Rule-level-scope uniqueness.** `Component.Rules` (`RuleBinding{Rule, Instance}`) is the rule map. Its instance must be declared and its rule unique. It is sorted and compared in identical repeats. `ApproveEligibility` rejects a revision whose component maps two rules to one instance.
- **Limits.**
  - `Holds` and `Dismissals` default to 100,000 when 0.
  - `Workspaces` set to N bounds the number of workspaces at N and each workspace's applications, sources and holds at the total divided by N. A share of 0 is invalid.
- **Digests.**
  - Application digest: origin, reference and fingerprint follow the step 1 flags only when origin or fingerprint is set, and the term follows them only when set.
  - Eligibility digest: rules are appended only when any component has rules.
  - HB-214 and step 1 digests are unchanged (`TestDigests` unchanged and passing).

## Public contract of step 2

New: `RecordExternal` (with `reference` and `term`), `Term`, `Application.Term`, `ApproveExternal`, `RecordConflict`, `ResolveConflict`, `ApproveResolution`, `ConflictHold`, `ConflictHoldID`, `Hold`, `Holds`, `DismissRestatement`, `ApproveDismissal`, `Dismissal`, `HoldView`, `DismissalView`, `RuleBinding`, `Component.Rules`, `Application.Origin`, `Application.Reference`, `Application.Fingerprint`, `Limits.Holds`, `Limits.Dismissals`, `Limits.Workspaces`, `ReasonUsageRestated`, `StatePending`, `OriginExternal`, `HoldRouteUnknown`, `HoldClaimConflict`, `HoldHeld`, `HoldResolved`, `DismissalPending`, `DismissalEffective`. Changed: `Check` gains a `hold bool` parameter.

## Deviations from the design

- **E1 `external_partial`:** no reason value is emitted. Passing an `external_order` route beside an external application is the accepting path, and refusals keep their existing reasons (`routed_externally`, `already_claimed`, `capacity_exceeded`), as the 7.2 acceptance expects.
- **E2 hold writes:** only `Check` with `hold: true` writes a `route_unknown` hold. `Reserve` and `ReserveBatch` keep their signatures and store none. Billing uses `Check` before reserving (4.2).
- **E3 fingerprints:** a fingerprint is optional in source mode in the module, so HB-214 and step 1 callers and digests are unchanged. Requiring it for billing source rows is left to the billing use in step 6.
- **E4 holds when full:** a full hold store gives `ErrLimit` from `Check`. Mapping that to `prerequisite_failed` is the billing caller's (step 6).
- **E5 `Workspaces` default:** `Workspaces` 0 means no share, so the existing bounds are unchanged by default.
- **E6 dismissals:** a dismissal is recorded only when either source of the pair already exists in the workspace.
- **E7 dismissal share:** with `Workspaces` set, dismissals are also bounded per workspace at the total divided by N (review F2).

## Owner question

- **Q-T1:** does the external system or the platform bill the remainder of an external order's term? Root default: the platform bills only inside an approved term, and nothing outside it.

## Executed checks

- `gofmt -l modules/claims`: empty.
- `go vet ./modules/claims` and `GOOS=linux GOARCH=386 go vet ./modules/claims`: pass.
- `go test -race -count=1 ./modules/claims`, `go test -count=3 ./modules/claims`: pass. Coverage 99.2 %.
- `go build ./...` and `go test -count=1 ./...`: pass.
- `git diff --check`: clean. Changed paths are only under `modules/claims` and this record.

## Tests added

- `external_test.go`:
  - source mode 100 / 50 with 40 / 20 external (60 / 30 accepted, 61 / 30 `capacity_exceeded`);
  - interval mode (January to March external, April accepted, February `already_claimed`);
  - pending applications freeing and blocking nothing;
  - self-approval, a `platform` route, another reference, an undeclared instance and a non-billable component rejected;
  - forms, repeats, limits and digests;
  - revisions that would strand an external application;
  - rule bindings, the workspace limit and its share.
- `hold_test.go`: hold creation, count, last seen, ordering and `resolved` after a platform revision; `ErrLimit` at the limit; conflict holds with one-person resolution rejected and two-person resolution accepted; argument errors.
- `restate_test.go`:
  - a new line refused, then accepted with `corrects` naming an effective reversal (a pending reversal is rejected, and a reversal of another line does not count);
  - dismissal by one person rejected, by two accepted, and covering only its pair;
  - pairwise reason order against `source_in_other_scope` and `capacity_exceeded`;
  - fingerprint forms; released applications restating nothing.
- `property_ext_test.go` (seed 20261206, 120 rounds of 80 steps): random external records and approvals (including self-approval), platform reservations with fingerprints and corrections, holding checks at a hold limit of 1, confirms, releases, reversals and dismissals. After every step:
  - no interval overlap and one mode and currency per scope;
  - no source over capacity, summed over all active platform and external applications;
  - a check with a hold leaves applications and sources unchanged and raises the hold count by exactly one when it refuses `route_unknown`;
  - no pending external application is active;
  - no two active applications of different sources share a fingerprint without a dismissal or a correction.

  The test asserts that every outcome class is reached at least 5 times.

## Mutation check

51 hand mutants over the new and changed lines, with restores read back by hash. Results:

- **Killed: 50.** Five first-run survivors were killed by added tests: the external route check on revision approval (twice), the billable check, the in-application reference and the active check in restatements. Two mutants that did not build were rewritten to build and were then killed. One mutant matched no line; it was corrected and killed.
- **Survived: 1, equivalent.** It removes `Origin == external` from the scope-opening test in `externalOpens`. Only external applications can carry a reference, because the form forbids a reference without an origin, so the condition is defensive.

## Conditions for later steps

- **Journal (step 3):** it must record `RecordExternal`, `ApproveExternal`, hold writes from `Check`, conflict holds and their resolution, and dismissals.
- **Billing (step 6), set by the step 2 review:**
  - The fingerprint is required for billing source rows. The server computes it from normalized provider, account scope, period, class, SKU, service and usage key, and never takes it from input.
  - Billing calls `Check` with `hold: true` before every reserve.
  - `ErrLimit` maps to `prerequisite_failed`.
  - `usage_restated` and the hold kinds `route_unknown` and `claim_conflict` are added to the server code list.

## Not verified

- No independent review of step 2 yet. Financial and public-contract review is required.
- No real billing input was used.

# Step 2 review outcome

Independent read-only review of revision `795378cc` (2026-12-05): **CHANGES REQUIRED**, with F1 and F2. E1 to E6 are accepted. The surviving mutant in `externalOpens` is confirmed equivalent.

| Finding | Resolution |
| --- | --- |
| F1 in interval mode one external application opens the route for every interval | **Root decision, needs a bounded re-review.** A first attempt bounded the opening by the external application's own interval, and was withdrawn. Every application inside that interval overlaps it, so it would always be refused `already_claimed`, and design 7.2 (April billable) failed. Root then bounded the opening by a term recorded on the external order, approved by the same two people. A platform application opens only inside the term of an active external application of the same reference and scope. A term must be bounded, contain the application's interval and lie inside the revision's validity. Tests: `TestPartialExternalOrderInIntervalMode` (January to March with term January to June: April accepted, July and a June to July interval `routed_externally`, February `already_claimed`); `TestExternalTerms` (October with term October to December: November accepted, September and January refused; pending and reversed orders open nothing; non-containing, open, unbounded and out-of-validity terms refused; source-mode and platform terms invalid; digest). The property test asserts that every platform application accepted on the external component lies inside an approved active term |
| F2 dismissals not divided by the `Workspaces` share | Taken: dismissals use the share, and a share of zero dismissals is invalid; `TestWorkspaceLimit`, `TestWorkspaceShare` |
| Conditions for step 6 | Recorded under "Conditions for later steps" |

Mutation run after F1 and F2: 70 mutants, including 18 on the term lines and 3 on the F2 lines. 69 were killed. The one survivor is the equivalent mutant above. One term mutant first survived because a test mixed two faults, and the split test kills it. After the corrections: `gofmt -l`, `go vet` (also `GOOS=linux GOARCH=386`), `go test -race -count=1 ./modules/claims` and `git diff --check` pass.

## Step 2 re-review outcome

Bounded re-review of 487a018b: PASS, nothing blocking. F2 is fixed; F1 is closed by the root term rule: a platform application opens an `external_order` route in interval mode only inside the term of an active external application with the same reference, the term is approved by two people, and overlapping terms widen where a remainder may lie but never what can be claimed twice. Whole-date term ends and `rejected` for a term outside the revision are accepted.

Additional step 6 condition: the term comes from the `erpledger` anchor of the external order (its ordered period), never from free input.

# Step 3. Journal format and restore

Built on branch `feat/HYB-215-step3` from main `8875e39f`, on a MacBook Pro. Only `modules/claims` and this record changed. Server wiring (`<data>/claims/journal.jsonl`, settings, 503 on a failed append) is step 4.

## What was built

- **`Op` (R13).** One record per successful write that changes state, with kind, UTC time, workspace, actor and the request. The 17 kinds are:
  - eligibility and its approval;
  - batch (from `Reserve` and `ReserveBatch`, including pinned members);
  - hold (from `Check` with `hold: true`, when it stores or updates a hold);
  - confirm and confirm-pinned;
  - release;
  - reversal, its approval and its cancellation;
  - external application (with reference and term) and its approval;
  - conflict, its resolution and the approval of that resolution;
  - dismissal and its approval.

  Repeats, refusals, errors and `Check` without a stored hold write nothing.
- **Order of writing.** Each write is judged, then recorded through `Recorder.Record`, then applied. A batch is staged and rolled back if recording fails.
  - `ErrNotRecorded` from the recorder leaves the registry working and unchanged.
  - Any other recorder error fails the registry: later writes answer `ErrJournal`, and reads go on.
- **`Restore(ops, recorder)`.**
  - Only a fresh registry can be restored.
  - Each record replays through the same public write at its own time. The write it produces must equal the record byte for byte, after canonical form, so a record that is refused, changes nothing, differs from its canonical form, has no time, a time that is not UTC, or an earlier time is refused.
  - After replay, `verify` re-checks every workspace:
    - limits and shares;
    - identifiers (applications, scopes, reversals, holds, dismissals stored under their keys, without duplicates);
    - one mode and one currency per scope, and no interval overlap among active applications;
    - one scope and one capacity per source, and remaining claims within capacity;
    - effective reversals within their application, and only on a confirmed application.
  - Any failure wraps `ErrConfig`, fails the registry and leaves no recorder.
- **`DecodeOp`** decodes strictly: no unknown fields and no trailing data.
- **Encoding.**
  - JSON tags are added to `Application`, `Scope`, `Term`, `Revision`, `Component`, `RuleBinding` and `Reversal`.
  - Optional and new members are `omitzero`, so an application without step 1 or 2 members encodes without them.
  - The HB-214 and step 1 digests are unchanged; HB-214 had no journal encoding.

## Deviations from the design

- **J1 extra files.** The note hook sits in every write (`batch.go`, `external.go`, `hold.go`, `ledger.go`, `restate.go`, `registry.go`), not only `registry.go`. The invariant check is in `verify.go`. The file-journal test is in `journal_test.go`, and the journal property is in `property_journal_test.go`.
- **J2 errors.** `ErrJournal` (failed registry) and `ErrNotRecorded` (refused before recording) follow `modules/fx`. Restore failures wrap `ErrConfig`, as R13 says.
- **J3 duplicated hold records.** A repeated hold record replays as a further sighting (count + 1), so a duplicated hold record cannot be told from a real repeat. Every other duplicated record is refused.

## Executed checks

- `gofmt -l modules/claims`: empty.
- `go vet ./modules/claims` and `GOOS=linux GOARCH=386 go vet ./modules/claims`: pass.
- `go test -race -count=1 ./modules/claims` and `-count=2`: pass. Coverage is 99.3 %.
- `go build ./...`: pass.
- `git diff --check`: clean. Changed paths are only under `modules/claims` and this record.

## Tests added

- `format_test.go`:
  - the JSON of the first record of each of the 17 kinds is pinned, and round-trips through `DecodeOp`;
  - an HB-214-shaped application, an application with every member and a revision are pinned;
  - `DecodeOp` refuses unknown fields, trailing records and malformed input.
- `restore_test.go`:
  - **every kind:** a scenario writes every kind; restore gives equal reads, and repeats record nothing;
  - **broken journals:** each of these is refused with `ErrConfig` and fails the registry:
    - an overlapping batch, over capacity, over-reversal and a duplicate;
    - an unknown kind;
    - no time (also for the first record), local time and an earlier time;
    - a missing payload, a self-approval and a missing first record;
    - a hold record that stores no hold;
    - a non-canonical amount and unsorted instances;
    - smaller limits;
  - **preconditions:** Restore on a used, restored or failed registry is refused;
  - **recorder failures:** every write, made at the point of each record with a refusing recorder, changes nothing; `ErrNotRecorded` keeps the registry, and other errors fail it;
  - **corrupted state:** `verify` finds 18 kinds of corrupted state and 10 kinds of exceeded limits.
- `journal_test.go`: the scenario written through `modules/appendjournal` restores equal. A torn last line gives `ErrTruncated` without `DropTorn`. With `DropTorn` the line is dropped and the restored state is the state before it.
- **Properties.** `TestBatchProperties` and `TestExternalHoldAndRestatementProperties` now run on journaled registries. At the end of every round (450 histories):
  - the restored registry equals the live one;
  - a random prefix restores;
  - four corruptions are refused with `ErrConfig`: a duplicated record (not hold), an earlier time, another workspace and an unknown kind.

  The external property also exercises cancellation and conflict resolution.

## Mutation check

55 hand mutants over `journal.go`, `verify.go`, the note hooks and the encoding. Results:

- **Killed: 50.** Before that, 10 mutants did not build and were rewritten to build. Five survivors were killed by added tests: the restore precondition, a zero first time, a scope missing an application, a reversal unlisted on its application, and a source under two scopes. The external-input mutant was replaced because external applications always have lifetime 0.
- **Survived: 5.**
  - **Equivalent (4).** The earlier-time and non-UTC checks in `replay`, and the separate mismatch case: the byte comparison of the produced record already refuses these. The identifier check on applications: the scope check finds the same fault.
  - **Not reachable from a journal (1).** Skipping `verify` after replay. Replay judges every record under the same limits, so no accepted journal reaches a state that `verify` refuses. `verify` itself is tested directly on corrupted state.

## Conditions for later steps

- **Step 4:**
  - append through `modules/appendjournal` with `DropTorn: true`;
  - decode with `DecodeOp`;
  - answer 503 when `Failed()`;
  - map `ErrNotRecorded` to a refusal that leaves the registry working;
  - restore before serving.

## Not verified

- No DBA review of step 3 yet.
- No real billing input was used.

## Step 3 review outcome

Independent DBA and financial review of b256a114: APPROVE WITH CONDITIONS, no pre-merge change. Time handling, reversals and external terms replay correctly at the record time; failure is fail-closed; `verify` covers the money invariants and stays as a guard against future write-path regressions; J1 to J3 are accepted (a hold `Count` is a lower bound of sightings); the four survivors are equivalent and skipping `verify` is unreachable on any accepted journal. Replay compares canonical re-encodings, not stored bytes; the optional strict canonical check in `DecodeOp` moves to step 4 with the recorder.

Conditions for step 4:

1. Call `Restore(ops, recorder)` with a non-nil recorder before serving, even for an empty journal.
2. Nothing reads or writes the registry before or during `Restore`.
3. The recorder runs under the registry lock in apply order, appends and syncs synchronously, never calls back, stores exactly `json.Marshal(op)`, uses `appendjournal` with `DropTorn`, decodes with `DecodeOp` and checks the kind; `DecodeOp` gains the canonical re-encoding check.
4. After `ErrConfig` or while `Failed()`, reads and writes answer 503; partial state is never served.
5. `ErrJournal` maps to an unknown outcome; `ErrNotRecorded` is a clean refusal.
6. `Record` is never retried.
7. The recorder bound admits the largest op the limits permit, a full journal refuses before writing as `ErrNotRecorded`, and step 4 decides whether release and reversal cancellation need reserved room.
8. Settings refuse limits below what the journal holds.
9. A command writing claims and another journal keeps one order, records before applying and uses one clock.
10. The decimal profile and canonical forms are part of the journal format; changing either needs a versioned migration.

# Step 4. Server registry

Built on branch `feat/HYB-215-step4` from main `ad34c950`, on a MacBook Pro. No command is registered in this step. Every claims write goes through `claimsWrite`, which step 5 commands will call.

## What was built

- **Rights** (`modules/auth/types.go`, `modules/gate/types.go`). There are four new installation actions, `ClaimRights()`, and gate aliases:
  - `author_claim_routes`
  - `approve_claim_changes`
  - `operate_claims`
  - `view_claims`

  As installation actions, they are human-only and cannot be delegated. A service subject cannot hold them, and they need the console client grant. The installation-action catalogue grows from 45 to 49.
- **Settings** (`claimssettings.go`, plus three edits in `settings.go`).
  - There are 10 settings: `claims_contracts`, `claims_applications`, `claims_sources`, `claims_reversals`, `claims_batch`, `claims_holds`, `claims_dismissals`, `claims_workspaces`, `claims_journal_mib` and `claims_journal_reserve_mib`.
  - Each has a flag, a range and an operator note.
  - An all-zero group takes the defaults. A single 0 is out of range.
  - Start is refused when `claims_workspaces` exceeds the smallest shared limit, or when the journal cannot hold the reserve, one 1 MiB record and 1.25 MiB of settings records.
  - Revisions (100 per contract) and components (100 per revision) are server constants, not settings.
- **Journal** (`claimsjournal.go`). The journal is `<data>/claims/journal.jsonl` through `modules/appendjournal` with `DropTorn`.
  - A `settings` record comes first, and again on any change. It carries the limits, the journal sizes and the decimal profile `synthetic-charge@1`.
  - Each write is one `command` record `{actor, reason, op}`, where `op` is exactly `json.Marshal(op)`.
  - The recorder is `claimsHost.Record`, the claims `Recorder`. It refuses with `ErrNotRecorded`, before writing, in these cases:
    - the record has no attributed actor and workspace;
    - the record is over `claimsRecordMax`;
    - an ordinary record would enter the reserve.

    A failed append or the `claims-append` fault fails the host. The module then fails the registry.
- **Restore** (`openClaimsJournal`, a start step after `pricing-journal`). Restore runs before the host is published, also for an empty journal. Reads and writes see the registry only after it.
  - The journal is read strictly. Each record is decoded with `DecodeOp` and must re-encode to its stored bytes; the kind and actor are checked.
  - The stored profile must match.
  - Then `Registry.Restore(ops, host)` replays and verifies.
  - Any failure is `ErrConfig`, except a locked journal, which is `ErrStart` as in pricing.
- **Usable gate.** `claimsUsable()` requires a host, an unfailed host and an unfailed registry. Both consumers check it: `claimsWrite` and every read. Otherwise they answer `ErrJournal` or 503 `dependency_unavailable`.
- **Write boundary** (`claimsauthority.go`). `claimsWrite(workspace, actor, right, reason, call)` allows a write only when all of these hold:
  - the actor is a human on the console client;
  - the right is one of the three write rights;
  - the write's workspace is the boot workspace;
  - the actor holds that right at the time of the write, checked through `holdsRight`, the existing installation explanation path.

  It sets the attributed actor and workspace. The recorder refuses any operation in another workspace or by another actor.
- **Seed grants.** `seedApprovals` gives all four rights to `sample-admin` and `sample-admin-2` through `admin.AddGrant`, with FX-style terms, and adds the console client grant. The call stays at the existing `seedApprovals` grant site, so `TestGrantChangesHaveFixedCallSites` gains no site. `sample-admin-3` gets none.
- **Reads** (`claimsreads.go`). There are six `GET` reads under `/api/v1/claims`. Each needs a session, CSRF and `view_claims` in the session's workspace, and is pinned in `x-reads`:
  - `contracts/{id}`: revisions, `effective_to`, and per component `billing`, one of `platform`, `external_order`, `route_unknown`, `not_billable` or `pending_approval`;
  - `applications/{id}`: with its reversals;
  - `coverage?contract&component&instance`;
  - `sources/{id}`;
  - `holds?contract`;
  - `externals?contract`.

## Conditions

| Condition | Where |
| --- | --- |
| Coordinator 1: step 4 rows and earlier review conditions | This section and the step 3 conditions below |
| Coordinator 2: judge, record, apply; `ErrNotRecorded` is a clean refusal, any other recorder error fails the registry and answers 503 | `claimsjournal.go:63-93`; the module `note` hook; `TestClaimsWritesNeedARightAndAUsableJournal` (an unattributed write keeps the registry usable; a failed append fails it, and reads answer 503) |
| Coordinator 2: Restore before serving, any failure `ErrConfig`, settings first, limits below storage refuse start | `claimsjournal.go:154-212`, `seed.go:90`; `TestADamagedClaimsJournalStopsTheStart`, `TestClaimsSettingsAreRecordedAndLimitsBelowTheJournalRefuseStart` |
| Coordinator 3: usable gate on every consumer | `claimsjournal.go:95-98`, `claimsauthority.go:30`, `claimsreads.go:330`; `TestClaimsReadsRefuseWithoutTheRightAndOnAFailedJournal` |
| Coordinator 4: missing, wrong-kind and other-workspace records answer the same body | `claimsreads.go:298-346`. All are 404 `unsupported_command`, or the same empty list for `holds` and `externals`. `TestClaimsReadsAreBoundToTheSessionWorkspace` compares eight pairs byte for byte without `request_id` |
| Coordinator 5: trust-hold rows kept, total recomputed | Decision D1. 388 rows, unchanged |
| Coordinator 6: seed grants through the real authority path | `approvalseed.go:63-77` through `admin.AddGrant`; the rights loop in `TestClaimsWritesNeedARightAndAUsableJournal` |
| Step 3, 1: Restore with a non-nil recorder before serving, also for an empty journal | `claimsjournal.go:200` |
| Step 3, 2: nothing reads or writes before or during Restore | `s.claims` is set only after restore, at `claimsjournal.go:185`; every consumer reads through `s.claims` |
| Step 3, 3: recorder under the registry lock, synchronous, no callback, stores `json.Marshal(op)`, `DropTorn`, strict decode with a kind check and a canonical re-encoding check | `claimsjournal.go:55-61`, `:105-124`, `:168`; the torn-line case in `TestADamagedClaimsJournalStopsTheStart`. The canonical check is in the server decoder (D6) |
| Step 3, 4: 503 after `ErrConfig` or while `Failed()` | Start fails on `ErrConfig`, so the server does not serve. `claimsUsable` covers the failed case |
| Step 3, 5: `ErrJournal` maps to an unknown outcome; `ErrNotRecorded` is a clean refusal | `claimsWrite` returns the module errors unchanged. Step 5 maps `ErrJournal` to `dependency_unavailable` and `ErrNotRecorded` to `prerequisite_failed` (condition below) |
| Step 3, 6: `Record` never retried | No retry path exists |
| Step 3, 7: the bound admits the largest op the limits permit, a full journal refuses before writing, reserved room decided | `claimsRecordMax` is 1 MiB − 256 (`claimssettings.go:8-17`). The largest batch, confirmation, conflict, release, reversal, cancellation, external and dismissal records at `claims_batch` 250, with 128-byte identifiers and a 2,000-character rationale, are measured and pinned in `TestTheLargestClaimsRecordsArePinnedAndFit` (batch 488,261 bytes). Revisions: D4. Reserve: D5; `TestClaimsRecordBoundAndReserve` |
| Step 3, 8: settings refuse limits below the journal | Module replay and `verify` under the configured limits; `claimsjournal.go:200-202`; four lowered limits are refused |
| Step 3, 9: one order and one clock with another journal | No such command in step 4. The registry uses the server clock. Carried to steps 5 and 6 |
| Step 3, 10: the decimal profile is part of the format | The profile is in the settings record. Another stored profile refuses start (`claimsjournal.go:195-198`; "another decimal profile") |

## Decisions and deviations

- **D1 Trust hold.** `TestHoldTableIsExplicitAndComplete` requires every hold row to name a registered mutating command. Step 4 registers none, so it adds no row. The total stays 388, recomputed and unchanged. The rows arrive with the step 5 commands.
- **D2 Files outside the step 4 list.** These are one-line wiring edits in the pricing pattern:
  - `seed.go`: the start step and the release on start failure;
  - `ledger.go`: closing the journal in `Close`;
  - `openapi.go`: the `x-reads` loop;
  - `boundary.go`: the routes;
  - `resultauthorityreadsgolden_test.go`: three result-authority goldens are repinned, because the twelve seed grants move the authority read version. HYB-209 5b repinned them for the FX seed grants in the same way.

  The reads need routes and the journal needs a start step, and neither exists in the listed files.
- **D3 Refusal code.** The command layer has no `not_found` code. Reads answer 404 `unsupported_command`, as the pricing and FX reads do. `holds` and `externals` answer an empty list for both a missing contract and another workspace's contract.
- **D4 Revision size.** The module allows up to 1,000 instances and 1,000 rule bindings per component, so the limits cannot bound a revision record. A revision over `claimsRecordMax` is refused before append as `ErrNotRecorded`, and the registry stays usable (`TestClaimsRecordBoundAndReserve`, nine components of 1,000 instances). Step 5 must bound the revision shape at the command layer.
- **D5 Reserve.** Releases and reversal cancellations may use the reserve; every other kind, including confirmations, stops before it (narrowed by the step 4 review, P2). The reserve is a priority band, not a guarantee for every application. The capacity check only ensures the reserve, one maximum record and the settings records fit.
- **D6 Canonical check.** `modules/claims` is outside the step 4 list. The canonical re-encoding check is therefore in `decodeClaimsCommand`, not in `DecodeOp`. A record with an explicit zero member is refused.
- **D7 Profile.** Claims use the charge candidate profile `synthetic-charge@1`.
- **D8 Limit messages.** Stored usage is checked by the module's replay and `verify`. The start error carries the module's reason and "lowering a limit below what is stored refuses start", but not the setting name, unlike pricing.
- **D9 Defaults.** The design fixed only the journal defaults. Root chose these: contracts 1,000, applications and sources 100,000, reversals 10, batch 250 (also the maximum), holds and dismissals 10,000, workspaces 1, journal maximum 4,096 MiB.
- **D10 Workspace binding.** Claims writes run only in the boot workspace, as FX commands do. `claimsWrite` binds the recorder to the authorized workspace, so a write closure cannot record into another workspace. `claims_workspaces` stays the module's share and bound.

## Executed checks

- `gofmt -l`: empty.
- `go vet` and `GOOS=linux GOARCH=386 go vet` on `apps/api/...`, `modules/auth` and `modules/gate`: pass.
- `go build ./...`: pass.
- `go test -race -count=1` passes on:
  - `modules/auth`, `modules/gate` and `modules/claims`;
  - the claims tests in `apps/api/server`, run together with `TestHoldTableIsExplicitAndComplete`, `TestSourceRules`, `TestResultAuthorityReadSnapshotsAreUnchanged`, `TestExplainInstallationHasOnlyGovernanceCallers`, the pricing settings tests and the FX tests.
- `go test ./apps/api/cmd/...`: pass.
- `git diff --check`: clean. Every file is under 1,500 lines.
- **Whole server suite, without `-race`.** It was run once, before three fixes:
  - grants moved into `seedApprovals`;
  - writes allowed through `holdsRight` in the boot workspace only;
  - the decimal import moved to `approvalseed.go`.

  Three failures came from this change, and the fixes removed them: `TestSourceRules`, `TestExplainInstallationHasOnlyGovernanceCallers` and the golden pins. Five other failures also occur on `origin/main` `ad34c950` without this change, confirmed by running them there:
  - `TestProposalStoresCoverEveryProposingNamespace`;
  - `TestOneServerClock`;
  - `TestIntegrationActorsAndEffectsAreConfined`;
  - `TestASealedChargeBundleKeepsItsBytesAndReproducesAfterTheTargetChange`, which is HYB-477;
  - `TestGrantChangesHaveFixedCallSites`, which fails for the formula and FX sites only.

  The whole suite was not run again after the fixes.

## Mutation check

There were 42 hand mutants over the journal, recorder, usable gate, write boundary, seed grants, settings and reads. Each ran with `-timeout 60s -p 1`. Results:

- **Killed: 41.** Two mutants did not build at first and were rewritten to build. Four first-run survivors were killed by added tests:
  - a failed append fails the host (`TestAFailedClaimsAppendAndAMissingHostRefuseWrites`);
  - the reserve size (the bound check in `TestClaimsRecordBoundAndReserve`);
  - a write without a host;
  - a non-billable component (contracts `c3` and `c4` in the read world).
- **Survived: 1, equivalent.** Removing `!h.registry.Failed()` from `claimsUsable`. The registry fails only through a recorder error other than `ErrNotRecorded`, and every such return fails the host first. A registry that fails in `Restore` is never published.

## Not verified

- No independent tenant, DBA, public-contract or security review of step 4 yet.
- No real billing input was used. Every fixture is synthetic.

## Conditions for step 5

- Bound the revision shape (components × instances and rule bindings) so the record fits `claimsRecordMax`; answer `invalid_request` otherwise.
- Map the claims errors:
  - `ErrNotRecorded` and `ErrLimit` to `prerequisite_failed`;
  - `ErrJournal` and an unusable registry to `dependency_unavailable`;
  - `errClaimsDenied` to `permission_denied`.
- Add one trust-hold row per command and recompute the total.
- Pass the call's workspace, client and actor kind to `claimsWrite`.
- Keep one order and one clock with any other journal a command writes (step 3, condition 9).

## Step 4 review outcome

Independent tenant, DBA, public-contract and security review of the step 4 commit: **APPROVE WITH CONDITIONS**.

- **P2, option (a), root decision (taken).** Only reducing writes may use the journal reserve. `claimsReserveKinds` now holds release and reversal cancellation only; confirmations and pinned confirmations stop before the reserve. `TestClaimsRecordBoundAndReserve` shows a confirmation and a pinned confirmation refused inside the reserve with `ErrNotRecorded`, the registry still usable, a release admitted into the reserve, and both states after restart. The `claims_journal_reserve_mib` note says the same.
- **P3 residual (accepted).** The room for a changed settings record is not held back: a settings change on a full journal refuses start. The pricing and formula journals behave the same way. Recover by raising `claims_journal_mib`.
- **Decisions.** D1 and D3 to D10 are accepted.
- **Seed grants.** The grants stay at the existing `seedApprovals` grant site, so no new grant call site is added. `sample-admin` and `sample-admin-2` both hold every claims right, so rights alone never separate author and approver.

Conditions for step 5:

1. Every claims command writes through `claimsWrite`.
2. Add one trust-hold row per command. Release and reversal cancellation are allowed during a hold as reductions.
3. Bound the revision shape at the command layer, with a size test that keeps the largest permitted revision record below `claimsRecordMax`.
4. Size the reserve from the settings, at least the holds share times the largest release record, or refuse start.
5. Check that the author or opener is not the approver against the stored author, because both seeded administrators hold every right.
6. Map `ErrJournal` to an unknown outcome (503 `dependency_unavailable`) and `ErrNotRecorded` to `prerequisite_failed`.
7. Bound or page the holds, externals and coverage reads before production limits.

Corrections after the review: gofmt, `go vet` (also `GOOS=linux GOARCH=386`), `git diff --check`, the mutants on the changed reserve lines and `go test -race` on the claims and hold tests all pass. Three mutants on the reserve set (confirmation added, pinned confirmation added, release removed) were all killed. `go test -race -count=1 -run 'Claims|Hold' ./apps/api/server` passes.

# Step 5. Claims revision commands (5a)

## Step 5 split

Step 5 exceeded the 1,500-line gate, so root approved a split into 5a and 5b. 5a holds the revision commands, the terms derivation, the seed and the reserve sizing. 5b holds the remaining operating commands and the bounded holds, externals and coverage reads (step 4 outcome condition 7).

Root decisions:

1. **Option (a), withdrawal in the module.** `WithdrawEligibility` is added to `modules/claims` with the op kind `eligibility_withdrawal` and a format pin, as a scoped exception. It is author-only, pending-only and single-person. A withdrawn revision keeps its number and can never be approved. Journal replay handles it. Existing pins are unchanged.
2. **The live erpledger submission guard moves to 6b.** In step 5, `claim.release` is `operate_claims` only, two-person-free and reserve-eligible. No candidate linkage exists before 6a, so no submission can be live. Step 6b must add the guard before release becomes reachable from any billing path.
3. **`claim.conflict_resolve` and `claim.resolve_approve` move to 6c.**
4. **The `claimssettings.go` exception is accepted** for step 4 outcome condition 4.

## What was built

- `modules/claims/withdraw.go`: `WithdrawEligibility`. `registry.go:302` refuses approval of a withdrawn revision; `verify.go:54` rejects a revision both withdrawn and approved; `journal.go:183` replays the withdrawal.
- `apps/api/server/claimscommands.go`: `claim.revision_record`, `claim.revision_approve` and `claim.revision_withdraw`, the error map, the pending-revision proposal store and the seed.
- `apps/api/server/claimsterms.go`: the derivation from the contract terms through `organizations.SellingEligibility`, the agreement check, the current-terms check for 6a (`claimsTermsCurrent`), the rule map check and the revision shape bound.
- `claimsreads.go`: a `withdrawn` state with `withdrawn_by` and `withdrawn_at`.
- `approvalseed.go:121`: the seed records and approves one derived revision per sample contract through `claimsWrite`, author `sample-admin`, approver `sample-admin-2`.

## Acceptance (design §7.5, 5a part)

- A revision whose path, kind or billability disagrees with `SellingEligibility`, or that names a component the terms lack, is refused `evidence_stale` (`claimsterms.go:77`, `claimsterms.go:101`). Test: `TestARevisionMustAgreeWithTheContractTerms`.
- A terms revision appended after the claims revision makes `claimsTermsCurrent` refuse `evidence_stale` until a new claims revision is approved; a pending revision does not help, and the old interval stays stale (`claimsterms.go:112`). Tests: `TestMovedTermsMakeTheCoveringRevisionStaleUntilANewOneIsApproved` and the approval half of `TestRevisionApprovalIsTwoPersonCurrentAndRecheckedAgainstTheAuthor`.
- Under a direct contract, a billable CSP usage component is refused (`evidence_stale` at the command layer; the module also refuses it as invalid).
- Rule map: a rule of no approved policy for the contract, or of a pending policy, is refused `invalid_request`; a rule mapped twice is refused `invalid_request` (`claimsterms.go:163`). Test: `TestTheRuleMapNamesKnownRulesOnce`.
- The seed creates its revisions through the two-person path and a second boot leaves the claims journal byte-identical with identical reads. Test: `TestTheSeedApprovesOneDerivedRevisionPerSampleContractAndBootsIdentically`.
- Concurrency: `TestConcurrentRevisionApprovalsKeepOneApproval` runs nine concurrent approvals over three revisions under `-race`; exactly three approval records are written.

## Step 4 outcome conditions

1. Every command writes through `claimsWrite` with the call's workspace, client and actor kind (`claimscommands.go:128`). The seed uses `claimsWrite` too.
2. Trust-hold rows (`trusthold.go:394`): record and approve are refused as changes; withdraw is allowed as a pending reduction. The total is 391 (`trust_hold_test.go:133`).
3. The revision text is bounded at 4,096 bytes, 100 components and 512 instance and rule entries (`claimsterms.go:148`). `TestTheRevisionShapeIsBoundedBelowTheRecordMaximum` encodes the widest accepted revision with 128-byte identifiers and a 2,000-byte rationale and shows it below 32 KiB, well under `claimsRecordMax`.
4. The reserve is the larger of `claims_journal_reserve_mib` and the holds share (`claims_holds / claims_workspaces`) times the largest reserve-eligible record (release or reversal cancellation, 12,640 bytes) plus line overhead (`claimssettings.go:81`); start is refused when it does not fit (`claimssettings.go:89`). At the defaults the reserve is about 129 MB within the 256 MiB journal. `claimsjournal.go:177` uses it. Test: `TestTheReserveIsSizedFromTheHoldsShare`.
5. Approval compares the approver with the stored author and answers `self_approval_denied` (`claimscommands.go:163`); the module refuses it again. The approval also rechecks that the author still holds `author_claim_routes` (`prerequisite_failed`, field `author_revoked`, `claimscommands.go:170`). Withdrawal compares with the stored author (`claimscommands.go:153`).
6. Error map (`claimscommands.go:76`): `ErrJournal`, an unusable registry and any unknown error give 503 `dependency_unavailable`; `ErrNotRecorded` and `ErrLimit` give `prerequisite_failed`; `errClaimsDenied` gives `permission_denied`; stored state gives `invalid_stage`. Tests: `TestClaimsErrorsMapToTheirRefusals`, `TestAFullJournalRefusesARevisionAsAPrerequisite`.
7. Deferred to 5b.

Step 4 "Conditions for step 5": the commands write only the claims journal and read the contract terms under the domain lock, so no second journal order or clock is involved.

## Decisions and deviations

- **Staleness by re-derivation.** The claims revision record does not carry the terms revision number, so staleness compares path, kind and billability per component with the latest terms. A terms change that alters nothing relevant to claims does not make a revision stale.
- **Trust hold.** Revision approval is refused during a hold because it adds billing capability, following step 4 outcome condition 2. This is narrower than design §4.4, which allows approvals.
- **Approval digest.** Approval requires the `digest` field; a mismatch is `evidence_stale`.
- **Not found.** The command framework answers an unknown contract and a contract outside the session workspace with the same `permission_denied` body.
- **Seed once.** The seed records and approves revision 1 only when the contract has none, and approves a recorded but unapproved one. A later boot after a terms change therefore leaves the journal unchanged instead of failing on a different derivation (`TestRestartKeepsPendingAndDecidedTermsProposals` found this).
- **Seed interval.** Seeded revisions cover 2026-01-01 to 2028-01-01, one instance `main` per component, all on the platform route.
- **Scoped exceptions.** `modules/claims` (decision 1); `claimssettings.go` (decision 4); `claimsjournal.go` (the op kind and the reserve line); `admin.go` (the registration line); `inputauthorityimpact.go` (the pending-revision proposal store, required by `TestProposalStoresCoverEveryProposingNamespace`; `stageProposalStores` is unchanged); `claimsjournal_test.go` (the seed adds records, so the every-kind world adds a withdrawal, damage cases skip seed records, and the workspace-limit case uses two workspaces).

## Executed checks

- gofmt, `go vet` and `GOOS=linux GOARCH=386 go vet` on `apps/api/server` and `modules/claims`: clean.
- `go test -race -count=1 ./modules/claims/...`: pass.
- `go test -race -count=1 -timeout 60m -run 'Claims|Hold|Seed|Explain|Golden|…'` with the new tests and the guard set (`ProposalStores`, `TestSourceRules`, `TestOneServerClock`, `TestIntegrationActorsAndEffectsAreConfined`, `TestGrantChangesHaveFixedCallSites`, `TestExplainInstallation`): pass. The new tests, the claims journal tests and the contract terms restart tests were run again under `-race` after the last corrections: pass.
- Full `go test ./apps/api/server` (no `-race`): only `TestASealedChargeBundleKeepsItsBytesAndReproducesAfterTheTargetChange` fails, and it fails the same way on `origin/main` a252f1a2 without this change. The two contract terms restart tests failed before the seed-once correction and pass after it.
- `git diff --check`: clean. No source file exceeds 1,500 lines; the largest touched is `claimsjournal_test.go` at 671.

## Mutation check

25 mutants, run with `-timeout 60s -p 1`.

- **Killed: 24.** The author, digest, revoked-author and terms checks of approval; the withdrawal author check; the record-time agreement check; the seed approval; the error map for `ErrNotRecorded`; the pending tally; the path, kind-presence and billability parts of agreement; the rule-twice, approved-policy and entry-count bounds; the approved-only and latest-terms parts of the current-terms check; both parts of the reserve sizing; the trust-hold row for approval; the withdrawn read state; the module author check, the withdrawn-approval refusal and the withdrawn-and-approved verification.
- Three were killed only after the tests were strengthened: path disagreement alone (the "another path" case no longer also changes billability), a pending revision covering an otherwise uncovered interval, and a corrupted state both withdrawn and approved (new `restore_test.go` case).
- **Survived: 1, equivalent.** Removing the seed's skip of an approved revision 1: the seed then approves it again, which returns the stored view and writes nothing.

## Not verified

- No independent financial, tenant or public-contract review of 5a yet.
- Billing use of `claimsTermsCurrent` is step 6a; only its unit behaviour is tested here.
- No real billing input was used. Every fixture is synthetic.

## Step 5a review outcome

Independent financial, tenant and public-contract review of 08b673b4: **APPROVE WITH CONDITIONS**. Root decided to apply every finding before the step closes.

- **P2-1 (fixed).** The rule lookup read the pricing registry without its usable gate. `claimsKnownRules` now refuses when `!s.pricingUsable()` (`claimsterms.go:130`), so the command answers 503 `dependency_unavailable`. `TestTheRuleMapNamesKnownRulesOnce` fails the pricing journal and records a revision with a rule.
- **P2-2 (fixed).** Approval did not recheck the rule map. Approval of a pending revision now runs `claimsRulesKnown` against the stored revision (`claimscommands.go:176`). The same test revokes the policy after recording and shows approval refused `invalid_request` with field `rules`.
- **P3-1 (fixed).** The reserve is sized from the largest reserve-eligible record, `claimsReserveRecord` = 12,640 bytes (the reversal cancellation; `claimssettings.go:17`, `claimssettings.go:82`). `TestTheLargestClaimsRecordsArePinnedAndFit` asserts the constant equals the largest of the release and reversal cancellation records.
- **P3-2 (fixed).** Approval checks `WithdrawnBy` before the terms check, so a withdrawn revision under moved terms answers `invalid_stage` (`claimscommands.go:167`). Test: `TestOnlyTheAuthorWithdrawsAPendingRevision`.
- **P3-3 (fixed).** The seed leaves an approved or withdrawn revision 1 alone (`claimscommands.go:218`). It approves a pending revision 1 only when it still agrees with the terms; otherwise it leaves it pending (`claimscommands.go:220`). The boot succeeds in each case. `TestTheSeedLeavesAWithdrawnOrStaleFirstRevisionAlone` boots from forged journals with a withdrawn, a stale pending and a pending revision 1. In live operation both states need a boot that recorded revision 1 but did not approve it, then a terms change or a withdrawal by the author.
- **Checked items.** The review result handed to root named the findings above and no other blocking items; the reviewer's full list of checked items was not passed to this record and is not restated here.

Corrections after the review: gofmt, `go vet` (also `GOOS=linux GOARCH=386`) and `git diff --check` are clean. Six mutants on the new checks were all killed: the pricing gate, the approval rule recheck, the withdrawn-first order, the seed's withdrawn skip, the seed's stale skip, and the reserve record size. The targeted `-race` run with the guard set passes.

Conditions:

1. **6a.** `claimsTermsCurrent` does not recheck the rule map. A policy revoked after approval is not caught by the P2-2 approval check, so 6a must recheck the rule map on the billing path (in `claimsTermsCurrent` or beside it) before a mapped rule prices a claim.
2. **6b.** The erpledger live-submission guard is in place before release is reachable from any billing path.
3. **Multi-workspace.** Before `claims_workspaces > 1` is served, size the reserve across all workspaces rather than per workspace share.
4. **5b.** Bound or page the holds, externals and coverage reads.

## Step 5a root acceptance

Root verified P2-1 (`pricingUsable` gate in `claimsKnownRules`) and P2-2 (rule-map recheck at approval) against the reviewer's exact corrections and accepted P3. The reviewer's checked items: staleness by re-derivation is conservative (an added component is unclaimable, a removed component or a seller, customer, issuer or payment-responsibility change re-derives); trust-hold rows; identical not-found for unknown and foreign contracts; the two-person rule against the stored author with the `author_revoked` recheck; author-only, pending-only, idempotent withdrawal verified and replayed; the shape bound and error map; the pending-revision proposal store; the reserve as a priority band.

# Step 5b. Claims operating commands and bounded reads

## What was built

- `apps/api/server/claimsoperate.go`: the commands `claim.external_record`, `claim.external_approve`, `claim.reversal_record`, `claim.reversal_approve`, `claim.reversal_cancel`, `claim.release`, `claim.restatement_dismiss` and `claim.dismiss_approve`. One definition table gives each command its right, target kind (contract, application or source), fields and declared refusals (`claimsoperate.go:32`). Resolution answers the framework's not-found for another workspace or a missing target (`claimsoperate.go:75`).
- `apps/api/server/claimsexternal.go`: the application shape bound (2,048 bytes, strict decoding, the application's contract equals the target) and the anchor check (`claimsexternal.go:19`): the `erpledger` anchor must exist in the session workspace, name the contract's customer, and belong to a connection whose legal entity is the issuer of the contract's billing profile.
- `modules/erpledger/evidence.go:29`: `AnchorOf`, a copying read of one anchor, added to `financialERPLedger` (`financialerpprepare.go:22`). This is a scoped module exception: the ledger had no anchor read.
- `claimsreads.go:128`: coverage, holds and externals are paged at 100 rows with an optional `after` cursor and a `next` field; the OpenAPI `x-reads` say so.
- Trust-hold rows (`trusthold.go:397`): release and reversal cancellation are allowed as pending reductions; the other six are refused as changes. The total is 399 (`trust_hold_test.go:133`).

## Acceptance (design §7.5, 5b part)

- An anchor of another customer, of another connection, of another workspace, or no anchor at all answers the same body as an unknown contract (`claimsexternal.go:43`; `TestAnExternalApplicationNamesAnAnchorOfTheContractCustomerAndConnection`). Approval rechecks the anchor (`claimsexternal.go:64`).
- Two-person reversal (`claimsoperate.go:187`) and dismissal (`claimsoperate.go:216`) against the stored author, with the author's right rechecked at approval (`author_revoked`); the same for external applications against the stored recorder (`claimsexternal.go:59`, `claimsexternal.go:66`). Tests: `TestReversalsAreTwoPersonAndCancelledByTheAuthorOrAnApprover`, `TestARestatementDismissalIsTwoPerson`.
- Cancellation (R9) by the author with `operate_claims`, or by a non-author with `approve_claim_changes` (`claimsoperate.go:178`); a non-author without it is refused, and an approval after cancellation is `invalid_stage`.
- Release is `operate_claims` only and two-person-free; it releases reservations only and is admitted inside the journal reserve while a reversal is refused there (`TestReleaseIsSingleOperatorAndOnlyForReservations`).
- `-race`: `TestConcurrentReleasesReleaseEachReservationOnce` runs nine concurrent releases over three reservations; exactly three release records are written.
- The release guard for a live `erpledger` submission is deferred to 6b (step 5 split, decision 2).

## Conditions applied

- Step 4 outcome 1: every command writes through `claimsWrite` with the call's workspace, client and actor kind (`claimsoperate.go:118`).
- Step 4 outcome 2: one trust-hold row per command; release and reversal cancellation allowed.
- Step 4 outcome 5: author or recorder is compared with the stored record, not the right.
- Step 4 outcome 6: the 5a error map is reused (`claimscommands.go:76`). A scope refusal from the module (`Decision.Reason`) answers `invalid_stage` with the reason as its field (`claimsexternal.go:79`).
- Step 4 outcome 7: the holds, externals and coverage reads are paged.
- Step 5a multi-workspace condition: unchanged here; the commands, like the reads, serve the boot workspace only.

## Decisions and deviations

- **Targets.** Reversal commands target the application and name the reversal in a field, because the module reads reversals by application. Dismissals target one source and name the other in a field.
- **Not found.** The command framework answers a missing or foreign target with `permission_denied`; a misfitting anchor answers the same refusal, so the bodies are identical.
- **Cancellation permission.** `claim.reversal_cancel` is declared with `view_claims`; the handler then requires `operate_claims` for the author and `approve_claim_changes` for anyone else through `claimsWrite`.
- **Trust hold.** External, reversal and dismissal writes are refused during a hold: each changes what can be billed. This keeps step 4 condition 2 and is narrower than design §4.4.
- **Interval-mode external orders.** Superseded by the review outcome below: external orders are source mode only.
- **Paging cursor.** `after` names the last row of the previous page in the read's order. For holds, which are in identifier order, the next page starts after that identifier even when the row has left the list. For coverage and externals, a cursor row that has left the list is `invalid_request`, and the client restarts from the first page.
- **Scoped exceptions.** `modules/erpledger/evidence.go` and its test (`AnchorOf`); `financialerpprepare.go` (one interface line); `admin.go` (registration); `claimsreads_test.go` (the paging test); `openapi.go` (the cancellation rule, added after the review).

## Conditions for later steps

- **6a.** A reversal approver must not be the charge approver of the application's candidate (design §5, R1 extension). No candidate linkage exists before 6a, so 6a adds this check at `claim.reversal_approve`.
- **6b.** The live-submission guard on `claim.release` (decision 2).

## Executed checks

- gofmt, `go vet` and `GOOS=linux GOARCH=386 go vet` on `apps/api/server` and `modules/erpledger`: clean.
- `go test -race ./modules/erpledger/... ./modules/claims/...`: pass.
- `go test -race -count=1 -timeout 60m -run 'Claims|Hold|Seed|Explain|Golden|…'` with every new test, the 5a tests and the guard set (`ProposalStores`, `TestSourceRules`, `TestOneServerClock`, `TestIntegrationActorsAndEffectsAreConfined`, `TestGrantChangesHaveFixedCallSites`, `TestExplainInstallation`, `Document`): pass. The new tests were run again under `-race` after the last test changes: pass.
- Full `go test ./apps/api/server`: only `TestASealedChargeBundleKeepsItsBytesAndReproducesAfterTheTargetChange` fails, as it does on `origin/main` before this change (recorded in step 5a).
- `git diff --check`: clean. No touched file exceeds 1,500 lines.

## Mutation check

23 mutants, run with `-timeout 60s -p 1`; all killed.

- Commands: the cancellation right for non-authors; the self-approval, digest and author-revoked checks of reversal approval; the self-approval and author-revoked checks of dismissal approval; target resolution for applications, sources and the session workspace.
- External: the anchor customer and connection checks; the anchor check at record time; the recorder self-approval, digest, recorder-revoked and origin checks of approval; the application's contract check; the scope-reason refusal.
- Reads: the unknown cursor, the empty cursor and the page cut.
- The trust-hold row for release; the copying anchor read.
- Three were killed only after test changes: the session-workspace check needed `TestClaimsOperationsNeverResolveAnotherWorkspace`, the scope-reason refusal needed an over-capacity second order, and two mutants were rewritten after they did not compile.

## Not verified

- No independent financial, tenant or public-contract review of 5b yet.
- Paging of more than 100 holds or externals is covered by the shared helper's coverage test only.
- Every fixture is synthetic, including the anchors and the second connection.

## Step 5b review outcome

Independent financial, tenant and public-contract review of 3e7bde2a: **APPROVE WITH CONDITIONS**. Root decided to apply P2 and every P3 item before the step closes.

- **P2 (fixed). No free term input.** `term_start` and `term_end` are removed from `claim.external_record`, and the command records external applications in source mode only, with an empty term. An interval-mode application is refused `invalid_request` with field `application` (`claimsexternal.go:16`), because the anchor carries no ordered period that could bound the term. Test: the interval case in `TestAnExternalApplicationNamesAnAnchorOfTheContractCustomerAndConnection`.
- **P3-1 (fixed). Cancellation rule documented.** The command document of `claim.reversal_cancel` carries `x-authorization` (`openapi.go:46`, text at `claimsoperate.go:24`): the author cancels with `operate_claims`; anyone else needs `approve_claim_changes` and must not be the author; the declared `view_claims` only admits the call. Test: `TestTheCancellationRuleIsDocumented`.
- **P3-2 (fixed). Anchor kind.** Only `sales_order`, `contract` and `prepaid` anchors fit (`claimsexternal.go:12`, `claimsexternal.go:29`). An `ap_document` anchor gets the same not-found body as an unknown contract; the three allowed kinds fit.
- **P3-3 (recorded). Anchor connection.** `BillingProfile` has no connection field. The check takes the anchor's connection and requires its legal entity to equal the billing profile's issuer; this stands in for "the same connection as the billing profile" until a profile names its connection.
- **P3-4 (fixed). Pinned reservations.** `claim.release` refuses a pinned reservation with `invalid_stage`, field `pinned` (`claimsoperate.go:140`), and leaves it reserved. This holds until 6b adds the live-submission guard, so 6a can link candidates without a release path open. Test: the pinned case in `TestReleaseIsSingleOperatorAndOnlyForReservations`.
- **P3-5 (fixed). Holds cursor.** The holds read pages by `identifier > after` (`claimsreads.go:137`, `claimsreads.go:142`), so a cursor hold that has left the list no longer answers 422. Coverage and externals keep the exact-row cursor, as documented. Tests: the holds and helper cases in `TestTheListReadsArePaged`.
- **Checked items.** The review result handed to root named the findings above; the reviewer's full list of checked items was not passed to this record and is not restated here.

Corrections after the review: gofmt, `go vet` (also `GOOS=linux GOARCH=386`) and `git diff --check` are clean, and the targeted `-race` set with the guard set passes. Eight mutants on the new checks were all killed: the source-mode bound, the anchor kind check, an `ap_document` anchor admitted, a `sales_order` anchor dropped, the pinned refusal, both parts of the holds cursor, and the documented cancellation rule. The last was rewritten once because it did not compile.

Conditions:

1. **6a.** A reversal approver must not be the charge approver of the application's candidate (design §5, R1 extension), checked at `claim.reversal_approve`.
2. **6b.** Add the live-submission guard on `claim.release`, then lift the pinned-reservation refusal.
3. **Interval-mode external orders.** Allow them only after the `erpledger` anchor carries an ordered period that bounds the term.

## Step 5b root acceptance

Root verified P2 and P3 1-5 against the reviewer's corrections. The reviewer's checked items: `reversal_cancel` is enforced in the handler through `claimsWrite` (author with `operate_claims`, non-author with `approve_claim_changes`, human console actor) and the module cancels only pending reversals; the external anchor fit is workspace-scoped, customer- and issuer-checked, rechecked at approval, and every miss is indistinguishable from an unknown contract; release frees only reserved applications and is idempotent; paging order is deterministic and session-workspace only; two-person checks use the stored author or recorder with `author_revoked` rechecks; trust-hold rows admit only release and cancel; `AnchorOf` is a copying read.
