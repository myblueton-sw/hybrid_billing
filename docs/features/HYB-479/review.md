---
type: VerificationRecord
title: HYB-479 review record
description: Records why four structural guard tests failed on main, how each was fixed with an existing precedent, and the checks executed.
status: draft
ticket: HYB-479
updated: 2026-12-05
tags: [HYB-479, guards, bulk-revocation, clock, approvals]
sources:
  - resource: ../../../apps/api/server/bulk_cover_test.go
  - resource: ../../../apps/api/server/clock_source_test.go
  - resource: ../../../apps/api/server/integration_edges_test.go
  - resource: ../../../apps/api/server/revocations_test.go
---

# HYB-479 review record

Built on branch `fix/HYB-479-guards` from main `dfa852fa`, on a MacBook Pro.

## Problem

Four structural guard tests in `apps/api/server` failed on main `dfa852fa`:

- `TestProposalStoresCoverEveryProposingNamespace` (`bulk_cover_test.go:193`)
- `TestOneServerClock` (`clock_source_test.go:27`)
- `TestIntegrationActorsAndEffectsAreConfined` (`integration_edges_test.go:573`)
- `TestGrantChangesHaveFixedCallSites` (`revocations_test.go:185`)

## Root cause

The formula, FX and pricing template and binding steps merged after running targeted test sets only. None of these sets included the structural guards. The new code therefore crossed four guards without anyone seeing it.

## Fixes

### Proposal stores (`TestProposalStoresCoverEveryProposingNamespace`)

The guard listed these namespaces as able to create or withdraw proposals with no bulk-revocation store:

- `formula_policy`, `formula_authority` and `formula` (approval requests and withdrawal);
- `fx_policy_approval_policy`, `fx_snapshot_approval_policy`, `fx_policy_approval_authority`, `fx_snapshot_approval_authority` and `fx` (policy and snapshot approval requests);
- `pricing_template` and `charge_binding`.

`apps/api/server/stageproposalimpact.go` adds ten fallible stores, appended to `fallibleProposalStores`. They follow the existing tallies in `inputauthorityimpact.go`.

| Store | Prefix | Rechecked | Precedent |
| --- | --- | --- | --- |
| `pricing_template_proposals`, `charge_binding_proposals` | `pricing_template`, `charge_binding` | yes | `pricing_policy_proposals` (same registry and approve path) |
| `formula_policy_proposals`, `fx_policy_approval_policy_proposals`, `fx_snapshot_approval_policy_proposals` | the stage prefix | yes | `financial_policy_proposals`, `erp_final_policy_proposals` |
| `formula_authority_proposals`, `fx_policy_approval_authority_proposals`, `fx_snapshot_approval_authority_proposals` | the stage prefix | yes | `financial_authority_proposals`, `erp_final_authority_proposals` |
| `formula_approval_requests`, `fx_approval_requests` | `formula`, `fx` | yes | the stage policy and authority rows above; see Review outcome P1 |

- **Pricing records split by kind.** `pricingPolicyTally` used to count every pending pricing record, including templates and bindings. It now counts kind `policy` only, and templates and bindings each have their own row. The total across rows is unchanged.
- **Stage policies and authorities.** These use `financialPolicyDomain` and `financialAuthorityDomain` together with the existing `...ForStage` record reads, in the same way as the charge and ERP-final tallies.
- **Requests.** The formula and FX request tallies page through formula sets and revisions, and through FX policies and snapshots, using the configured page sizes. They count pending approval requests by requester.
- **Faults.** Each store has its own fault point. A failed tally makes bulk preparation return `dependency_unavailable`, as the existing fallible stores do.

**What revocation does to these proposals.** As for every existing store, bulk revocation does not delete pending proposals. It counts them in the impact the operator confirms. For the rechecked stores, confirmation re-checks the proposer: `financialGovernor` at `financialpolicy.go:173` and `financialauthority.go:187`. A revoked proposer's pending policy or authority proposal therefore cannot take effect.

Since the review, requests are rechecked too: approving or executing a revoked requester's formula or FX request is refused (Review outcome, P1).

**Public contract.** The bulk-revocation impact read gains ten `pending` rows, and `pricing_policy_proposals` now counts policies only. This needs the security and tenant review.

### Server clock (`TestOneServerClock`)

`drainFXFetch` paced provider calls with `time.After`. The pacing now uses `sleepFor` (`clock.go:111`), bound to a context that `s.stop` cancels, so the guard's existing timer site is reused.

The provider call keeps one `context.WithTimeout` at `fxfetch.go:110`. It is a real outbound-call deadline, and `fx.FailureKind` maps `context.DeadlineExceeded` to `FailureTimeout`.

It is registered as `"fxfetch.go": 1` (`clock_source_test.go:16`). The precedent is `"webhooksender.go": 2`, whose outbound-call deadlines are at `webhooksender.go:89` and `:101`. A new pin fails if that exact deadline expression moves.

### Report confinement (`TestIntegrationActorsAndEffectsAreConfined`)

These calls are outcome reports to the internal `approvals` registry. They are not integration webhooks:

- `s.approvals.Report` in formula activation, for success at `formulaactivate.go:100` and in `formulaActivationFailed` at `formulaactivate.go:112`;
- `s.approvals.Report` in FX execution, at `fxapproval.go:251`.

`apps/api/server/approvalreport_guard_test.go` adds `sourceApprovalReport`. It is an exact exception keyed on file, function name, receiver type, the `approvals` owner, base `s` and method `Report`.

`TestApprovalReportExceptionIsExact` refuses ten near-misses: another owner, another base, another method, a pointer receiver, another function, another file, and a swapped receiver.

The precedent is `sourceFinancialConfirmation` (`financialpolicy_guard_test.go:10`), with its exactness test at `financialpolicy_guard_test.go:34`. The guard call site is `integration_edges_test.go:568`.

### Grant call sites (`TestGrantChangesHaveFixedCallSites`)

`grantFormulas` (`formulacommands.go:235`) and `grantFX` (`fxcommands.go:392`) are registered at `revocations_test.go:158-159`.

The precedent is `grantVMHistory` (`vmhistorycmds.go:130`, registered at `revocations_test.go:157`). Its only non-test callers are the seed for the two seeded administrators (`vmhistorycmds.go:149`). The new helpers have exactly that shape: their seeds are at `formulacommands.go:254` and `fxcommands.go:411`, and every other caller is a test.

## Tests added

| Test | What it shows |
| --- | --- |
| `TestARevokedActorsStageProposalsAndRequestsAreCounted` | One pending proposal in each formula and FX policy and authority store, plus a pending FX request. The impact for `SampleAdmin2` counts each as 1. Another proposer's proposal is not counted. Each of the ten fault points refuses preparation with 503 `dependency_unavailable`. |
| `TestARevokedActorsFormulaRequestIsCounted` | A pending formula request counts for its requester and for no one else. After rejection it is not counted. |
| `TestPricingTemplateProposalsAreCountedApartFromPolicies` | A pending policy and a pending template are each counted once, in their own rows. |
| `TestARevokedProposersPendingStageProposalsCannotTakeEffect` | After bulk revocation of the proposer, confirmation of a pending formula policy and a pending FX authority is refused with 403 `permission_denied`. Control proposals confirmed before revocation succeed, and they are not counted as pending. With execution disabled, both confirmations returned 200, so the test is not vacuous. |
| `TestApprovalReportExceptionIsExact` | Exactness of the Report exception. |
| `TestFXFetchDrainPacesBetweenCalls` | `drainFXFetch` with a positive pace waits between calls after the move to `sleepFor`. |

## Evidence

All checks ran on the MacBook Pro against this branch.

- **Formatting and vet.** `gofmt -l` is clean, `go vet` is clean, `GOOS=linux GOARCH=386 go vet` is clean, and `git diff --check` is clean.
- **Guards.** The four guards, `TestSourceRules`, `TestApprovalReportExceptionIsExact` and `TestFinancialConfirmationExceptionIsExact` pass.
- **Race, broad set.** `go test -race -count=1 -timeout 60m -run 'FX|Formula|Pricing|Binding|Revocation|Bulk|ARevoked'` passed in 272 s. It started only after `pgrep -x server.test` returned nothing.
- **Race, after test changes.** The new tests, `FXFetch`, the guards and the exactness tests were run again under `-race` after the last test edits. They passed in 21 s.
- **Pacing test.** `TestFXFetchDrainPacesBetweenCalls` was added so that the moved pacing is covered. Before it existed, a mutant that removed pacing survived.
- **Mutants** (`-timeout 60s -p 1`). There were 15 valid mutants: 14 killed and 1 survivor. Mutants that failed to build were rewritten to build and run again.

| Mutant | Result |
| --- | --- |
| Pricing kind filter dropped | killed |
| Stage policy pending check forced true | killed |
| Stage authority proposer replaced | killed |
| Stage policy fault ignored | killed |
| Request pending check dropped | killed |
| Requester replaced | killed |
| FX request fault ignored | killed |
| FX policy-version requests not collected | killed |
| FX snapshot requests not collected | **survived** |
| New stores not appended | killed |
| Report exception: any base | killed |
| Report exception: any receiver | killed |
| Report exception: any owner | killed |
| Fetch deadline expression changed | killed |
| Pacing removed | killed |

The survivor exists because no test creates a pending FX snapshot approval request. Snapshot requests are collected the same way as policy-version requests, which are covered.

## Review outcome

**Verdict.** The independent review returned APPROVE WITH CONDITIONS. All conditions are applied in the amended commit.

### P1: revocation stops a revoked requester's request (root decision)

The requester's right is re-checked with `holdsRight` before the approval registry records an approval or an execution. A failure is refused as `prerequisite_failed` with field `requester_revoked` (`formulaapproval.go:23`).

| Path | Right | Check |
| --- | --- | --- |
| Formula approve | `run_formula_impact` | `formulaapproval.go:225-226`, before `Decide` |
| Formula activate | `run_formula_impact` | `formulaactivate.go:71-72`, before `Execute` |
| FX approve (policy and snapshot) | `author_fx_policies` | `fxapproval.go:214-215`, before `Decide` |
| FX execute (policy and snapshot) | `author_fx_policies` | `fxapproval.go:236-237`, before `Execute` |

- **Rejection is still allowed.** The check guards approve verdicts only, so an approver can still end a revoked requester's request. A check before every `Decide` would leave such a request pending with no way to end it.
- **Recheck flag.** `formula_approval_requests` and `fx_approval_requests` are now `rechecked: true` (`stageproposalimpact.go:20-21`).
- **Pinned reasons.** No refusal-field pin exists. Command refusal fields are free-form and are not serialised in the HTTP reply, so the tests read the field from the handler's `commands.Failure`.

Tests in `apps/api/server/requesterrevoked_test.go`:

- `TestARevokedFormulaRequesterCannotBeApproved`: the approval is refused with `requester_revoked`, the request stays pending, and a rejection still ends it.
- `TestARevokedFormulaRequesterCannotBeActivated`: the activation is refused with `requester_revoked`, and no execution is recorded.
- `TestACurrentFormulaRequesterIsActivated`: the control case, in which a current requester's request is activated.
- `TestARequesterWithoutTheRequestRightIsRefused`: the requester still administers the installation but has lost only the request right (`run_formula_impact` or `author_fx_policies`). Formula approve, formula activate, FX approve and FX execute are each refused with `requester_revoked`. This pins the specific right that is checked.
- `TestARevokedFXRequesterCannotBeApprovedOrExecuted`: a current requester's request is approved, and after revocation the activation is refused with `requester_revoked`.
- `TestARevokedFXRequesterIsNotApproved`: the approval is refused with `requester_revoked`, and a rejection still ends the request.

### P2: request tally errors

`pendingRequestTally` now skips only `approvals.ErrNotFound` and returns every other error (`stageproposalimpact.go:126-131`). Bulk preparation maps any impact error to `dependency_unavailable` (`bulk.go:77-79`).

`TestPendingRequestTallySkipsOnlyMissingRequests` shows that a missing request is skipped and an unreadable identifier returns `ErrInvalid`.

### Charge binding

`TestARevokedBindingProposerIsNotApproved` (`requesterrevoked_test.go:139`) shows that after bulk revocation of the proposer, approval of the pending binding is refused with 403 `permission_denied`, and the binding stays pending. The refusal comes from the proposer re-check in `modules/pricingpolicy/registry.go:141`.

It is a separate test, not a row in `TestARevokedProposersPendingStageProposalsCannotTakeEffect`, because bindings need the pricing world that `bindingWorld` builds.

### Public contract: the bulk-revocation impact read

The `impact.pending` rows gain these pinned store names:

- `pricing_template_proposals`
- `charge_binding_proposals`
- `formula_policy_proposals`
- `formula_authority_proposals`
- `fx_policy_approval_policy_proposals`
- `fx_snapshot_approval_policy_proposals`
- `fx_policy_approval_authority_proposals`
- `fx_snapshot_approval_authority_proposals`
- `formula_approval_requests`
- `fx_approval_requests`

Every new row reports `rechecked: true`. `pricing_policy_proposals` now counts kind `policy` only; the total across rows is unchanged.

### Review-correction evidence

These checks ran on the amended commit, rebased on main `7af37a57`. After a further rebase onto main `5b89d5cb`, vet, linux/386 vet, the guard set and the new tests passed again.

- **Formatting and vet.** `gofmt`, `go vet`, linux/386 vet and `git diff --check` are clean.
- **Guards.** The HYB-479 guard set, `TestSourceRules`, `TestExplainInstallationHasOnlyGovernanceCallers` and the exactness tests pass.
- **Race, broad set.** `go test -race -count=1 -timeout 60m -run 'FX|Formula|Pricing|Binding|Revocation|Bulk|ARevoked|Approval'` passed in 576 s. It started only after `pgrep -x server.test` returned nothing.
- **Race, after the last test edits.** The requester tests, tally tests, guards and exactness tests were run again under `-race` and passed in 25 s.
- **Mutants** (`-timeout 60s -p 1`). There were 14 mutants on the review corrections, and all 14 were killed. Mutants that failed to build, and mutants that survived before `TestARequesterWithoutTheRequestRightIsRefused` was added, were rewritten or re-run.

| Mutant | Result |
| --- | --- |
| Formula approve check removed | killed |
| Formula approve check on the approver instead of the requester | killed |
| Formula approve check applied to rejections too | killed |
| Formula approve check on the wrong right | killed |
| Formula activate check removed | killed |
| Formula activate check on the wrong right | killed |
| FX approve check removed | killed |
| FX approve check applied to rejections too | killed |
| FX approve check on the wrong right | killed |
| FX execute check removed | killed |
| FX execute check on the wrong right | killed |
| Formula request store not rechecked | killed |
| Tally error swallowed | killed |
| Tally error path removed | killed |

## Residuals

- **Charge binding impact count.** No test counts a pending charge binding in the impact. Bindings share `pricingKindTally` with templates, and the template test covers the kind filter. The refusal at approval is tested (Review outcome).
- **FX snapshot requests.** The snapshot request collection has no dedicated test. Its mutant survived, as shown above.
- **Guards in merge checks.** Making these guards run in every later merge check is a process step outside this change.

## Root acceptance of the correction

Root verified the reviewer's corrections by inspection: the requester right check precedes approve verdicts and execution in the formula and FX paths, the two request stores are marked rechecked, and the request tally skips only a missing request. Root accepts the deviation that a reject verdict is not blocked: refusing it would leave a revoked requester's request pending with no way to end it, while a reject cannot cause an effect.
