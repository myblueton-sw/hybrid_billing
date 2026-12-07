---
type: Design
title: HYB-481 step 5f, input review list and candidate binding reads
description: Designs a read-only GET that lists the workspace's input reviews newest first with a state filter and a declared limit, and adds the binding reference recorded at capture to the charge candidate detail read, so the B08 Charges screen can pick a review and show a candidate's binding without a typed ID or a same-session receipt.
status: draft
ticket: HYB-481
updated: 2026-12-06
tags: [HYB-481, console, input-review, charge-candidate, openapi]
sources:
  - resource: step5d-design.md
---

# 1. Facts

Read on 2026-12-06 on `feat/HYB-481-step5f` from main `6c488b98`.

- **No read lists input reviews.** The only input review read is the `input.inspect` command (`apps/api/server/inputreviewcommands.go:84`, defined at `:170-187`). It takes one review ID. The B08 screen asks the operator to type that ID (`apps/console/src/modules/calculation/pages/charge-capture/Capture.tsx:78-84`).
- **Inspect permission.** `input.inspect` requires `view_cost` on the input authority resource kind with the evidence field (`inputreviewcommands.go:181-182`), with session and CSRF through the command boundary. Its `Resolve` answers `not_found` for a workspace other than the boot workspace (`inputreviewcommands.go:50-55`).
- **Where reviews live.** `candidateInputReviews` (`candidatebasis.go:60-68`) holds one prepared binding per `[workspace, review ID]` in `bindings`, capped at 1,000 (`candidatebasis.go:227`). `openLocked` stores the binding and then creates the registry record with `registry.Compare(workspace, id, id)` (`candidatebasis.go:275`), so `Evidence.Run` equals the review ID. The registry has no list method; `Record(workspace, id)` reads one (`modules/inputreview/registry.go:239`). A binding can exist without a record if opening failed after it was stored.
- **Recorded facts per review.** `inputreview.Record` carries `ID`, `State` (`awaiting_confirmation`, `blocked`, `eligible`, `rejected`; `modules/inputreview/types.go:16-22`), `Evidence` (scope, digest, method, verdict), `Compared` (the prepare time, set once at `registry.go:148`) and an optional `Decision` (actor, time, scope revision). The prepared binding carries `SourceRun`, the document ID and revision, and `Preparer` (set only by `input.prepare`, `inputreviewcounted.go:217`; empty for seeded and directly prepared reviews).
- **Capture accepts only `eligible`.** Capture refuses a review whose state is not `eligible` (`candidatecapture.go:139-141`). There is no state named `confirmed`; a confirmed review is recorded as `eligible`.
- **The candidate already stores the binding.** Billing capture builds `chargeBindingUse{Binding: link.Binding, Run, Account, From, To}` (`candidatecapture.go:370`) and stores it in the candidate input (`financialsubject.go:57`, field `chargeInput.Binding` at `approvalproducer.go:61-69`). The capture receipt returns `binding`, `binding_version` and `binding_digest` from the same value (`candidatecapture.go:284-285`), and the preview reads it back the same way (`financialpreview.go:264`). The candidate detail read omits it (`candidateread.go:363-395`). The legacy capture path does not store a `chargeBindingUse`.
- **Read conventions** (`candidateread.go:397-464`): domain read lock, session (401 `unauthenticated`), CSRF (403 `csrf_refused`), access, gate decision (403 `permission_denied`, 503 `authority_unavailable`), query validation (422 `invalid_request`), then data (503 `dependency_unavailable`); an `x-reads` entry with pinned `x-codes` per status (`openapi.go:48`). `docs/contracts` does not list the candidate reads, so no contract document changes.

# 2. Decision

## A. Input review list

`GET /api/v1/input-reviews`.

- **Admission.** Same order and lock as the candidate read: domain read lock, session, CSRF, access, then the gate with the `input.inspect` terms: `view_cost`, kind `synthetic_input_evidence`, field `input_review_evidence`, resource workspace from the session.
- **Query.** Optional `state`, one of the four recorded states. Optional `limit`, a decimal integer from 1 to 100, default 100. Any other parameter, a repeated parameter, an unknown state or a malformed limit answers 422 `invalid_request`.
- **Rows.** For each binding key in the session workspace, read the registry record. A binding without a record is skipped; any other registry error answers 503. Rows filtered by state, ordered by `compared_at` descending then `review` ascending, cut at `limit`.
- **Bound.** At most the newest 100 matching reviews per filter, declared in OpenAPI as `x-list-bound: 100` with `x-list-bound-rule`, the way the candidate read declares `x-complete-list-bound`. There is no cursor. An older review stays readable by ID through `input.inspect`. `total` and `truncated` show when the cut applied.
- **Row members.** `review`, `mode`, `recorded_state`, `digest`, `provider`, `account`, `period`, `run`, `document`, `document_revision`, `prepared_by`, `compared_at`, and, only when decided, `decided_by`, `decided_at`, `recorded_scope_revision`. These are recorded facts; the list does not compute current eligibility. `input.inspect` remains the current check. `compared_at`, `decided_at`, `decided_by`, `recorded_scope_revision` and `mode` come from the same `inputReviewFields` that `input.inspect` uses (`inputreviewcommands.go:72-81`), so one review shows one string in both reads.
- **Preparer and run (root decision, step 5f review R1).** `prepared_by` and `run` stay in the row. `input.inspect` already shows `decided_by` under the same right, so the preparer is the same class of data; the console needs `run` to pick a review for capture.
- **Body.** All top-level members are required in the OpenAPI schema: `schema: 1`, `read_only: true`, `state` (the filter or empty), `limit`, `total` (matching rows before the cut), `count`, `truncated`, `records`.
- **Tenant scope.** Only the session workspace's keys are read. A workspace with no reviews answers an empty list. There are no IDs in the request, so there is nothing to tell apart.

## B. Candidate binding

The candidate detail adds `provenance.recorded_binding` when the stored input has `Binding`: `binding`, `binding_version`, `binding_digest`, `run`, `account`, `from`, `to_exclusive`. Values are copied from the stored `chargeBindingUse`; nothing is derived. Legacy-path candidates have no stored binding reference and omit the member. The stored candidate bytes do not change.

## Not changed

No console, command, money, sealing or preservation file changes.

# 3. Owned files

- `apps/api/server/inputreviewlist.go` (new): handler and OpenAPI entry.
- `apps/api/server/inputreviewlist_test.go` (new).
- `apps/api/server/candidateread.go`: `recorded_binding` and its description.
- `apps/api/server/boundary.go`, `apps/api/server/openapi.go`: route and `x-reads` entry.

# 4. Tests

- Ordering: newest first, ties by review ID.
- Limit: default, `limit=2` and one over the limit with `truncated`, an exact limit without it, out-of-range and malformed limits refused.
- State filter: `eligible` and `awaiting_confirmation`, unknown state refused, unknown parameter refused.
- Tenant isolation: a unit-level test inserts foreign-workspace and uncompared bindings; the sample session's list is byte-identical and `listLocked` for the foreign workspace is empty. An HTTP test from a second workspace's session is not possible in this harness: a session opened for another workspace answers 401 at `access`, because the identity boundary admits the sample users only in the installation's one workspace, and the grant store refuses the console client grant for another workspace (probe run on 2026-12-06, not committed).
- Denied: an admin without the inspect right gets 403; no session 401; missing CSRF 403.
- Repeats: two reads are byte-identical.
- Binding: a billing-captured candidate's detail carries the recorded binding equal to the capture receipt; the seed candidate omits it.
- Inspect agreement: for an eligible and an awaiting review, the list's `compared_at`, `decided_at`, `decided_by`, `recorded_scope_revision`, `digest`, `mode` and state equal the `input.inspect` fields, including absence.
- OpenAPI pin: the `x-reads` entry, its codes per status, the list bound, the required top-level members and the documented members match the served structs.

# 5. Review

Public read contract change. The independent change review of `e63da7ad` passed; corrections R1-R5 are recorded in [the review record](review.md), section "Step 5f".

# 6. Verification

On macOS (macbook_pro), first from main `6c488b98`, then again after the R1-R5 corrections, rebased onto `0d6b5e0c`:

- PASS: `gofmt -l` clean; `go build ./...`; `go vet ./apps/api/...`; `GOOS=linux GOARCH=386 go vet ./apps/api/...`.
- PASS: `go test ./apps/api/server -count=1 -run 'Input|Candidate|Capture|OpenAPI|Hold|TestProposalStoresCoverEveryProposingNamespace|TestOneServerClock|TestIntegrationActorsAndEffectsAreConfined|TestGrantChangesHaveFixedCallSites|SourceRules'`.
- Mutants, each restored after its run, 10 of 10 killed by the new tests: sort direction, tie order, the limit cut (killed after adding the one-over-the-limit case), the state filter, the workspace key check, the gate check, the limit maximum, repeated parameters, `to_exclusive` source, and dropping `recorded_binding`.
- FAIL, not from this change: `tests/docs_format` reports seven `docs/features/HYB-341` files with non-OKF status values on main.
