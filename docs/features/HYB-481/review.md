---
type: Review
title: HYB-481 reviews
description: Records the independent reviews of HYB-481 first-goal steps, with scope, outcome and remaining conditions.
status: stable
ticket: HYB-481
updated: 2026-12-06
tags: [HYB-481, review]
sources:
  - resource: step3-design.md
---

# HYB-481 reviews

## Step 2a: customer, billing-profile and attribution commands

- **Scope:** the first review covered the step 2a commit. The bounded re-review covered commit d48f577d (C1 and the P3 corrections) on base 99a3e791, before the rebase onto 9186ddef.
- **Class:** independent tenant and data-integrity review.
- **Outcome:** PASS. C1 (journal-first writes with a clean oversize refusal) is fixed, and all four P3 items are fixed. The first review's findings table is in `design.md` section 6.
- **Verified:**
  - Every write path appends before it applies.
  - `Admissible` and `Activate` run under the same domain lock.
  - The oversize and full-journal paths do not mark the journal failed.
  - Replay is keyed to the boot workspace.
  - The test changes only add tests. The single exception is the expected hold-table count.
- **Notes:**
  - **N1 (fixed):** `Admissible` updates diagnostic violations, and the design wording now says so.
  - **N2 (residual):** replay does not re-check name and currency form.
  - **N3 (residual):** replay depends on the same start mode.
  - **N4 (residual):** view-group draft labels are not journaled.

## Step 3: input review over counted normalize runs

- **Scope:** commit 36a9a8cd on base 99a3e791, plus the R1 documentation fix.
- **Class:** independent financial, tenant and public-contract review.
- **Outcome:** PASS, no blocking findings.
- **Verified:** counted-path recheck at use; the synthetic comparison unchanged; workspace scoping, the `run_reconciliation` permission and the preparer rule; exact amounts under the FOCUS profile; no test or guard removed. HYB-189 conditions C1, C2 and C3 are met.
- **Tests run by the reviewer:** targeted server tests and the guard set passed. The full suite and `-race` were not run by the reviewer.

### Conditions

- **R1 (fixed):** the `input.prepare` row was added to the command contract, and the design statement on pins was corrected.
- **R2 (residual):** a mistyped entered total locks that provider document revision. A correction path for entered documents is still open.
- **R3 (residual):** unexpected reconcile errors on prepare map to the retryable `dependency_unavailable`.
- **R4 (carried to steps 4 and 5):** `costField` relies on capture re-running `fields(b)` and the target check. Allowing FOCUS targets in capture must apply class, SKU and quantity validation to the FOCUS target, and that change needs a re-review. A preparer confirming their own review is refused with `permission_denied`.

## Step 5a: FOCUS capture and rating

- **Scope:**
  - Review of commit f69ac8bd on base 9186ddef.
  - Bounded re-review of the corrections in commit 688a6b0d on base 9d2e1c64.
- **Class:** independent financial and tenant review.
- **Outcome:** PASS after the corrections.
- **Verified:**
  - Full binding field validation runs against the FOCUS target. This closes the open item step 3 R4.
  - The run target and the binding target must match.
  - The FOCUS source comes from the published intake manifest and is rechecked under the domain lock.
  - HYB-189 C2, C3 and C4 hold. C4 is proven by the rating test that uses 18-digit amounts and by an 18-digit row in the end-to-end capture.
  - The synthetic path is unchanged.
- **Conditions:**
  - **R1 (fixed):** a refund row with positive units could add billable units through usage netting. `focusUnitsFollowCost` now refuses any row whose quantity sign disagrees with its cost sign. The reference binding uses `pricing_quantity`.
  - **R2 (fixed):** an 18-digit row reaches the candidate exactly. The design states that rounding happens once per rule and per sign.
  - **R3 (fixed):** the rebuild assertion is exact.
  - **R4 (fixed):** the change was rebased, and the Hold test passes.
  - **R5 (residual):** `comparisonSnapshotLocked` and the seed basis path stay synthetic-only and fail closed for FOCUS runs.
- **Note:** a binding whose usage field is `sku_price_id` merges a credit with its usage before rating, so a markup also applies to the credit. That is a pricing decision governed by four-eyes binding approval.
- **Not run:** the full server suite and `-race`.

## Step 6: pre-issuance invoice preview

- **Scope:**
  - Review of commit c4815029 on base 9186ddef.
  - Bounded re-review of the corrections, commit bf5cd78c on base 9d2e1c64.
- **Class:** independent financial, tenant/permission and public-contract review.
- **Outcome:** FAIL on the first review with two blocking findings, then PASS after the corrections.
- **Blocking findings (fixed):**
  - **B1:** the preview showed line amounts, some of them provider cost, without `view_cost`. The preview now needs both the approval view right and `view_cost`, checked before the request lookup. Its 403 is byte-identical for existing and missing requests.
  - **B2:** per-line FX facts collided across rule-level charges. They are now keyed by charge order. The ERP document context keeps its bytes.
- **Other conditions:**
  - **R3 (fixed):** a second charge on the same line is refused.
  - **R4 (fixed):** the reason is renamed `charge_not_current`.
  - **R5 (fixed):** the buyer legal entity is listed in the design.
  - **N1 (fixed by root):** `self_approval_denied` is restored to the preview's 403 codes, because the current-charge check can still return it.
  - **R1 (residual):** every preview read takes the domain write lock.
  - **R2 (residual):** like `financial_charge.review`, the preview skips the hold table and step-up.
  - **R6 (residual):** the gate resource carries only the workspace, the same as `financial_charge.review`.
- **Verified:**
  - The preview writes nothing.
  - Issuance still requires the ERP final and an applied ERP result.
  - v7, v8, v9 and v10 previews work.
  - H1 and H2 from HYB-209 9d are applied through the shared document code.
- **Not run:** the full server suite.

## Step 5c: capture refusal reasons

- **Scope:** review of commit 7db4190c on base 842165a5: declared `prerequisite_failed` reasons for `pricing_policy.capture` ([design](step5c-design.md)).
- **Class:** independent public-contract, permission and tenant review.
- **Outcome:** PASS, with no blocking findings.
- **Verified:**
  - Commands that declare no reasons send the same bytes as before, and the module golden OpenAPI document is unchanged.
  - Reasons are fixed codes and carry no values.
  - Reasons are produced only after the console, human and `Use pricing policy` checks.
  - Missing and foreign records stay `permission_denied` with no fields.
  - The guard withholds the whole list if any reason is undeclared.
  - The declared list is pinned in the catalogue and the OpenAPI document.
- **Conditions:**
  - **R1 (recorded):** the convention is an operation-level `x-reasons` member keyed by code. The step 6 preview's `x-fields` moves to it in a pin-only follow-up (open).
  - **R2 (recorded):** the remaining reasonless `prerequisite_failed` paths are listed in the design. `errFormulaUnbound` and `pricingpolicy.ErrNotRecorded` are candidates for reasons later (open).
  - **R3 (recorded):** `cost_not_known` and `input_review_mismatch` disclose cost-data structure, not values, to a holder without `view_cost`. This is accepted as an explicit decision.
  - **R4 (recorded):** console copy for `input_review_not_eligible` must say "not usable". The copy is open for 5b-3.
  - **R5 (fixed):** rebased onto 78f2d004, and the targeted tests were re-run.
  - **R6 (fixed):** `TestEveryRatingExclusionIsADeclaredCaptureReason` requires every rating exclusion reason to be declared.
- **Not run:** the full server suite and `-race`.

## Step 5d: target field read

- **Scope:** review of commit 4cacb1bf on base 78f2d004: `GET /normalization/targets/{target}/fields` and the shared binding role check ([design](step5d-design.md)).
- **Class:** independent public-contract, permission and financial-input review.
- **Outcome:** PASS, with R1 fixed in the same step.
- **Verified:**
  - Capture's field check and the read call the same `fillsRole`, and there is no second list of kinds per role.
  - Capture's decisions were unchanged by the refactor, including refusing two cost fields of one cost kind.
  - The read uses the binding inspect permission (`view_cost` on the pricing evidence field) with session and CSRF, refuses query parameters, answers one 404 body for unknown targets, returns deterministic bytes and has no effects.
  - The `x-reads` entry pins its codes.
- **Conditions:**
  - **R1 (fixed):** the FOCUS quantity role is limited to `consumed_quantity` and `pricing_quantity` by a declared allow-list, so `list_unit_price` and `contracted_unit_price` are refused by capture and not offered by the read. The synthetic target has no quantity field.
  - **R2 (fixed):** a test pins `bindingSourceVersions` to the `mapping_declare` enum plus `synthetic-source-v1`, sorted.
  - **R3 (recorded):** `targetFor` falls back to the synthetic target for any unknown source version. This is existing behaviour, bounded by the run match.
  - **R4 (recorded):** design and implementation were done in one pass; root accepts this for a small read.
  - **R5 (fixed):** the tests use `p.focus.target.ID`.
- **Not run:** the full server suite and `-race`.

## Step 8: demo user grants

- **Scope:** review of commit 8b4ff6ba on base d39846f8: sample-only provisioning of demo capabilities through the existing two-person commands ([design](step8-design.md)).
- **Class:** independent permission and tenant review.
- **Outcome:** PASS. The `-race` run of the broad test set was clean.
- **Verified:**
  - Demo grants are provisioned only on a sample start with `DemoGrants`, and `New` refuses the flag on any other seed.
  - Every capability goes through the real commands and `execute`, with a different proposer and approver for each proposal.
  - No guard list changed (corrected by HYB-482: the session guard did change, and the step left it failing). `commands.Execute` stays in `execute`, and `approvals.Confirm` stays in `seedApprovals`.
  - No new users or secrets. Passwords still come from the single-use set links.
- **Conditions:**
  - **R1 (fixed):** the seven direct `s.execute` calls in tests use `lockedExecute`. None of them held the domain lock.
  - **R2 (fixed):** the design states that the approver is not the recipient per grant.
  - **R3 (fixed):** a successful provisioning logs `demo grants active for sample users` with `hours=24`, with no login or secret.
  - **R4 (fixed):** `TestARestartWithDemoGrantsProvisionsTheSameRightsAgain` restarts after the validity has passed and finds the same rights.
  - **R5 (fixed):** the design is `stable`, records root's 10000 USD sample-only limit, and defines the surviving mutants M6 and M7.
- **Open:** approving and previewing a FOCUS charge stop at sealing, a product gap outside step 8.

## Step 5f: input review list and candidate binding read

- **Scope:** review of commit e63da7ad on base 6c488b98: `GET /api/v1/input-reviews` and `provenance.recorded_binding` on the charge candidate detail read ([design](step5f-design.md)).
- **Class:** independent tenant, permission and public-contract review.
- **Outcome:** PASS (independent review).
- **Verified:**
  - The list uses the `input.inspect` terms (`view_cost` on the input evidence field) with the candidate read's lock and its session, CSRF, access, gate and query order. Pinned codes are 401, 403, 422 and 503.
  - Only the session workspace's bindings are read, and a binding without a registry record is skipped.
  - The order is newest first with ties broken by review ID. The state filter and the limit are checked, and repeated reads are byte-identical.
  - `recorded_binding` is copied from the binding stored at capture, equals the capture receipt, and leaves the stored candidate bytes unchanged.
  - No console, command, money, sealing or preservation file changed.
- **Conditions:**
  - **R1 (recorded):** root keeps `prepared_by` and `run`. Inspect already shows `decided_by` under the same right, and the console needs `run` to pick a review.
  - **R2 (recorded):** an HTTP test from a second workspace is not possible in this harness, because a session opened for another workspace answers 401 at access. Isolation stays covered by the unit-level injection test, and the design's test list says so.
  - **R3 (fixed):** the bound is declared as the newest 100 per filter with no cursor, and an older review stays readable by ID through inspect. OpenAPI carries `x-list-bound` and `x-list-bound-rule`.
  - **R4 (fixed):** `compared_at`, `decided_at` and the other shared members come from `inputReviewFields`, and a test checks them against inspect.
  - **R5 (fixed):** the OpenAPI body lists all top-level members as required.

## Step 5e: FOCUS sealing and preservation

- **Scope:** review of commit 21afed60 on base 6c488b98: sealing an approved FOCUS charge from the preserved uploaded original, and declaring its reproduction ([design](step5e-design.md)).
- **Class:** independent financial and tenant review.
- **Outcome:** PASS. `TestASealedChargeBundleKeepsItsBytesAndReproducesAfterTheTargetChange` (HYB-477) fails identically on the base.
- **Verified:**
  - Non-FOCUS runs still read source packets through the unchanged `sources`, and the `Linked` condition is unchanged for them, so synthetic seal and bundle bytes are identical.
  - FOCUS sources come from the published manifest through `focusSource`, scoped to the command's workspace; nothing is re-encoded and no amount is parsed or rounded.
  - A FOCUS bundle carries no `Linked` proof, so reproduction answers `not_reproducible` with reason `not_linked`.
- **Conditions:**
  - **R1 (fixed):** `focusSources` also requires the registry artifact's kind `source_original` and version `r<revision>`, like the other upload-original readers, and fails with `errSealDigest`.
  - **R2 (fixed):** an upload original missing from the registry maps to `errSealDigest`, so `evidence_stale`, not `dependency_unavailable`; a test covers it.
  - **R3 (fixed):** tests cover approval by the requester (`permission_denied`) and a manifest republished between request and approval (`evidence_stale`, no bundle).
  - **R4 (recorded):** the workspace refusal test passes a workspace string with the sample run's view.
  - **R5 (recorded):** a future `focus_unsupported` reproduction reason or a FOCUS reproducer.
- **Not run:** the full server suite and `-race`.
