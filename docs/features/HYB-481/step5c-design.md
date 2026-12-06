---
type: Design
title: HYB-481 step 5c, capture refusal reasons
description: Designs how pricing_policy.capture returns its refusal reasons to an authorized caller as a declared, bounded and pinned list of fixed codes in the prerequisite_failed body, so the console can map each one to a next action under HYB-205 condition D4, without changing the bytes of any command that does not declare reasons.
status: draft
ticket: HYB-481
updated: 2026-12-06
tags: [HYB-481, HYB-205, capture, public-contract, refusals]
sources:
  - resource: step5b-design.md
  - resource: step5a-design.md
  - resource: ../HYB-205/review.md
---

# 1. Facts

Read on 2026-12-06 on `feat/HYB-481-step5c` from main `842165a5`.

- **D4 is open.** `../HYB-205/review.md:1268` and `:1330` require that capture refusal reasons reach the screens through a prepare or the `prerequisite_failed` body. `step5b-design.md` section 7 records the missing server piece.
- **Handlers already attach reasons.** `refuse(code, fields...)` (`relplans.go:231`) is `commands.Fail(code, fields...)`. Capture passes reasons through it:
  - billing reasons through `billingError` (`candidatecapture.go:232-237`);
  - formula reasons at `candidatecapture.go:203`;
  - FX reasons at `candidatecapture.go:208`.
- **The command layer drops them.** `finish` (`modules/commands/execute.go:405-430` on main) keeps `Failure.Fields` only for `invalid_request`, and only the names of declared fields. Every other code is sent without `fields`.
- **The reasons exist only in the log.** `billing_capture_refused`, `formula_capture_refused` and `fx_capture_refused` (`candidatecapture.go`) log them. The billing HTTP tests read reasons from the log (`candidatebilling_http_test.go:120-131` on main).
- **Many other commands send `prerequisite_failed` with fields that are dropped today.** Examples are `fxposting.go:110-211`, `formulaapproval.go:140-226`, `formulaactivate.go:47-100` and `fxcorrection.go:86-99`. Those bodies must stay as they are.
- **A read already returns reasons in `fields`.** On main `78f2d004`, the `financial_charge` preview read writes `errorBody.Fields` with one reason (`financialpreview.go:156`) and documents each code's reasons as `x-fields` (`financialpreview.go:318-320`). It is an HTTP read, not a command, so it does not pass through `finish`.
- **Declared codes already follow a pattern.** `Definition.Refusals` lists declarable codes; `validDefinition` checks them (`registry.go:88-95`). An undeclared declarable code becomes `internal_error` (`execute.go:407`). OpenAPI lists declared codes per path (`openapi.go:80-90`).
- **Capture checks rights before any reason.** `pricingPolicyCommand.Apply` (`pricingpolicycommands.go:148-166`) requires the console client, a human, and `Use pricing policy` in the workspace before `capture` runs. The gate checks the definition permission before `Apply`. A missing or foreign policy or binding is `permission_denied` (`pricingPolicyError`).
- **Four input-review refusals carried no reason.** These are at `candidatecapture.go:128`, `:149`, `:154` and `:254` on main.

# 2. Options and decision

- **(a) Declared reasons in the `prerequisite_failed` body.** A definition opts in by listing its reasons. `finish` passes the handler's reasons only when every one is declared.
- **(b) A read-only capture dry run.** This would be a new command that repeats capture without storing. It would need its own permission, its own pins and a second copy of the capture path. It could also drift from the real capture, because the reasons would come from a different run than the refusal the user saw.

**Decision: (a).**
- It reuses the existing `fields` member of the `Error` body, which `invalid_request` already uses. The reasons come from the same call that refused, so they cannot drift from it.
- It adds one optional member to `Definition`.
- It needs no new permission, because a caller only sees reasons after it has passed the same checks as a successful capture.
- Commands that declare no reasons are unchanged byte for byte, because `declaredReasons(nil, given)` is empty.

## Guard

`declaredReasons` (`modules/commands/reasons.go:37-55`) is called from `finish` (`execute.go:420-422`). It runs only for `prerequisite_failed`.
- It keeps the handler's reasons only if every one is declared. If any reason is undeclared, it withholds the whole list, so a partial list never looks complete.
- It removes repeats and sorts.

`validReasons` (`reasons.go:23-35`), called from `validDefinition` (`registry.go:96-98`), admits at most 64 reasons. Each reason is unique and matches `^[a-z][a-z0-9_]{0,63}$`, so a declared reason cannot carry a value, a separator or free text.

The guard withholds rather than raising `internal_error`. Reasons are supplementary to an honest code. Turning a correct `prerequisite_failed` into `internal_error` would store a failed operation for the idempotency key and hide the real next action. The pin test (section 4) fails if a capture reason is emitted without being declared.

# 3. Reasons

All reasons are sent with `prerequisite_failed` (422, `correct_request`) on `pricing_policy.capture` only. Next actions are those in `step5b-design.md` section 6.

| Reason | Meaning |
| --- | --- |
| `input_review_not_eligible` | New. The input review is not confirmed and eligible, or it holds no binding for a counted run. |
| `input_review_mismatch` | New. The review's binding names another source run, scope or basis, another currency than the policy, or another cost column. |
| `link_missing` | No single link for this run and the policy scope. |
| `binding_not_in_force` | The linked binding version is not in force for the period. |
| `billing_period`, `quarterly_cycle` | The period is not exactly one billing period of the contract's cycle. |
| `several_runs` | Two counted runs overlap the link window. |
| `sellable_missing` | The binding names an outcome field, but the policy has no sellable outcomes. |
| `fx_currency_quanta` | The policy quantum differs from the currency quantum. |
| `template_revoked` | The policy's template is revoked or changed. |
| `binding_fields` | The binding's fields do not fit the capture. |
| `fx_with_v10`, `formula_with_v10` | A versioned capture would need FX or formulas. |
| `credit_without_usage` | A credit line, but the binding has no usage field. |
| `flat_without_lines` | A flat rule meets the period without lines. |
| `class_not_eligible`, `no_rule`, `cost_not_known`, `quantity_not_known`, `alias_not_effective`, `price_not_effective`, `rule_held` | Rating exclusions (`modules/rating/types.go:214-220`). |
| `formula_unavailable`, `formula_not_effective` | Legacy capture: the formula is not available or not effective. |
| `fx_unavailable`, `fx_with_formula`, `fx_snapshot_ambiguous`, `unapproved_feed_rate`, `fx_not_converted`, `fx_line_held` | Legacy capture: the FX conversion cannot be bound. |
| `fx_correction_unknown`, `fx_correction_unconverted`, `fx_correction_voided` | Legacy capture with `corrects`: the corrected charge is unknown (missing and foreign alike), was not converted, or uses a voided rate. |

The declared list is `captureReasons` (`candidatecapture.go:29-33`), built from the existing constants. It has 33 reasons.

## Not covered

- Some `prerequisite_failed` refusals still carry no reason:
  - from `pricingPolicyError` (`pricingpolicycommands.go:43`): store or journal limits, a suspended organization, `errFormulaUnbound`, `pricingpolicy.ErrNotRecorded` and `contracts.ErrRejected`;
  - from `inputReviewError` (`inputreviewcommands.go:66`): `inputreview.ErrLimit`.
  - For the limits, the suspension and `contracts.ErrRejected`, the next action is to ask the operator.
  - `errFormulaUnbound` and `pricingpolicy.ErrNotRecorded` are user-fixable. They are candidates for reasons in a later step.
- FX reasons sent with `evidence_stale` (`fx_snapshot_not_released`, `fx_snapshot`) are still dropped, because the guard covers only `prerequisite_failed`. The `evidence_stale` next action ("inspect again") covers them.

# 4. Disclosure, tenant and permission

- Reasons are fixed codes. They carry no amount, cost, customer, identifier or count. Rating exclusions send the reason, not the line count.
- Tenant scoping is unchanged. Every reason is computed inside the caller's workspace after `Use pricing policy` is checked. A foreign or missing policy or binding stays `permission_denied` with no fields.
- `fx_correction_unknown` is the same for a missing request and another workspace's request, so it does not reveal that a record exists.
- A caller without the use grant gets `permission_denied` with no fields, and no reason text appears anywhere in the body.
- **Decision: structure disclosure without `view_cost`.** `cost_not_known` and `input_review_mismatch` (the cost-column case) tell a `use_pricing_policy` holder without `view_cost` something about how the cost data is shaped: a cost was missing, or the review's cost column differs. They reveal no value. This is accepted because the caller already supplied the input review and its digest, and capture is the use that the grant allows.

# 5. Contract and pins

- `Definition.Reasons` and `Entry.Reasons` (`types.go:207`, `:327`) are copied on register and on catalogue (`registry.go:125`, `:159`).
- OpenAPI adds `x-reasons: {"prerequisite_failed": [...sorted]}` to a path only when its entry declares reasons (`openapi.go:104-115`). The module golden document is unchanged.
- **Convention (review R1):** reasons are documented by an operation-level `x-reasons` member, keyed by code. One command response (422) groups several codes, so the key must name the code. The step 6 preview's per-code `x-fields` moves to `x-reasons` in a pin-only follow-up.
- `pinnedCaptureReasons` (`capturereasons_test.go`) pins the sorted list. The test requires that only `pricing_policy.capture` declares reasons in the catalogue and in `/api/v1/openapi.json`, and that both equal the pin.

# 6. Tests

- **Module** (`modules/commands/reasons_test.go`):
  - declared reasons are sorted and deduplicated;
  - an undeclared, empty, valued, case-changed or joined reason withholds the list;
  - reasons on other codes are dropped;
  - `invalid_request` keeps only field names;
  - a non-declaring command sends no reasons;
  - registration refuses malformed, repeated or too many reasons and accepts the bounds;
  - the catalogue is copied and `x-reasons` appears only where declared.
- **Every capture refusal path** asserts its body reason:
  - the billing table and `binding_fields`: `refusal` now fails if the body reasons differ from the logged reasons, so all 13 billing cases and the rating cases check the body;
  - formula reasons in `captureRefusal`;
  - FX correction reasons in `fxcorrection_test.go`;
  - both input reasons through four existing tests and `TestACaptureNamesTheInputReviewItCannotUse`.
- **Rights:** `TestACaptureRefusalCarriesNoReasonsBeyondTheCallersRights`.
- **Other commands unchanged:** `financial_charge.request` refusing with `fx_correction_unrequested` still sends no `fields`. The module golden OpenAPI is byte-equal.

# 7. Size and review

- **Size:** about 450 changed lines including tests and this document.
- **Review:** public-contract and permission change; independent review required.

# 8. Verification

Run on macOS (macbook_pro) on `feat/HYB-481-step5c` from `842165a5`. After rebasing onto `78f2d004` (review R5), `go build`, `go vet` and `go test ./modules/commands/...` pass, and the server set `Hold|OpenAPI|Catalog|Capture|Reason|Preview|Focus|RatingExclusion` plus the guard set passes (`ok`, 177 s).

- **Rating exclusions (review R6):** `TestEveryRatingExclusionIsADeclaredCaptureReason` parses `modules/rating`. It collects every `exclude(...)` reason and every reason in the loop that builds `Exclusions`, and requires that each one is in `captureReasons`. Two mutants are killed: a new exclusion constant, and `no_rule` removed from the list.
- **Static checks:** `gofmt -l` is clean; `go build ./...` and `go vet ./apps/api/... ./modules/...` pass.
  - `GOOS=linux GOARCH=386 go vet` passes for every package except `modules/contracts`. That package fails on `lifecycle_test.go:106` (an int constant overflow), which this change does not touch.
- **Module tests:** `go test ./modules/commands/...` passes, and the golden OpenAPI document is byte-equal.
- **Server tests:** `go test ./apps/api/server -run 'Hold|OpenAPI|Catalog|Contract|Capture|Focus|Correction|Formula|Billing|R23|Reason|TestProposalStoresCoverEveryProposingNamespace|TestOneServerClock|TestIntegrationActorsAndEffectsAreConfined|TestGrantChangesHaveFixedCallSites|SourceRules'` passes (`ok`, 262 s).
  - The pattern does not select the known HYB-477 failure `TestASealedChargeBundleKeepsItsBytesAndReproducesAfterTheTargetChange`, which is FAIL on main.
- **Hand mutants:** 18 run, each restored and checked with `cmp`.
  - Module guard (12): undeclared reason passes, no deduplication, no sort, guard for every code, guard skipped, no reason validation, no count bound, off-by-one bound, upper case allowed, no duplicate check, `x-reasons` always, catalogue not copied. All 12 are killed. "Upper case allowed" first survived; it was killed after an inner-capital case was added.
  - Server (6): `link_missing` undeclared, capture declares nothing, every pricing-policy command declares, held binding without reason, currency mismatch without reason, `fx_correction_unknown` undeclared. All 6 are killed.
- **Not verified:** the full server suite, `-race`, other operating systems, screens, independent review.

# 9. Open items for 5b-3

- Map each reason in section 3 to its next-action sentence in the capture panel. Show the code-level sentence when `fields` is absent.
- Copy for the two new input reasons. `input_review_not_eligible` must say the review is "not usable", not "not confirmed": it also covers a confirmed review that holds no binding for a counted run (review R4).
- Decide whether `evidence_stale` FX reasons need their own sentences. That would need a second opt-in, keyed by code.
