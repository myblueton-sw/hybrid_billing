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
