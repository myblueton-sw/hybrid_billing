---
type: Design
title: HYB-481 step 5a, FOCUS capture and rating
description: Designs how an eligible, counted FOCUS 1.2 normalize run reaches a priced charge candidate through the billing capture with exact amounts, applying the binding field checks to the FOCUS target (R4) and proving one final rounding under 18 fractional digits (HYB-189 C4).
status: draft
ticket: HYB-481
updated: 2026-12-06
tags: [HYB-481, HYB-189, capture, rating, focus]
sources:
  - resource: step3-design.md
  - resource: review.md
  - resource: ../HYB-189/review.md
---

# 1. Facts

Read on 2026-12-06 on `feat/HYB-481-step5a` from main `9186ddef`.

- **Capture checks the binding against the synthetic target only.** `fields(b)` (`approvalnormalized.go:225-280`) reads `p.target.Fields` for the cost field, the class, SKU, service, group, usage and outcome text fields, the quantity field and the cost currency.
- **Capture accepts only runs on the synthetic target.** `prepareEvidenceInputLocked` (`approvalnormalized.go:304-317`) requires `run.Spec.Mapping.Target == p.target.ID`. The billing capture reaches it through `captureBillingLocked` (`candidatepricing.go:150`); the approval-time rebuild reaches it through `financialEvidenceLocked` (`financialsubject.go:205`).
- **Capture needs a source packet.** `sourceForRun` (`candidatesourceflow.go:281-313`) reads `p.sources`, which only the synthetic source-packet assembly fills. Uploaded runs, including FOCUS runs, have none.
- **The capture records the synthetic target.** `origin.TargetDigest` is the digest of `p.target` (`approvalnormalized.go:354`), and each line reads the currency from `p.target.CostCurrency` (`approvalnormalized.go:390`).
- **The single-run guard looks at the synthetic target only** (`candidatecapture.go:376`). A second counted FOCUS run in the link window would not be seen.
- **The counted input review (step 3) already selects the target by source version** (`inputreviewcounted.go:45`, `targetFor` in `normalizefocus.go:44`). Its `costField` (`inputreviewcounted.go:171-189`) checks only that the document field is the target's cost field for the basis, and relies on capture to re-run the full field check (review R4, `review.md`).
- **Rating takes its profile from the pricing policy** (`candidatepricing.go:147-149`, `rating.Compile` in `modules/rating/compile.go:260`). Cost and quantity are parsed under that profile (`modules/rating/rate.go:368-374`). A rule rounds once, at the quantum, after summing exactly (`modules/rating/rate.go:179` for cost rules, `:268` for quantity rules).
- **Policy profiles are bounded to 80 digits per dimension** (`modules/pricingpolicy/shape.go:87-91`, `approvalproducer.go:155-159`). `focus-exact` has 90 intermediate digits (`normalizefocus.go:19`), so a policy that rates FOCUS amounts names its own profile with input scale 18 and at most 80 intermediate digits.
- **HYB-189 conditions** (`../HYB-189/review.md:101-105`): C2 at `candidatebasis.go:68` and `reconciledocs.go:149`; C3 at `candidatesourcecheck.go:54` and `approvalnormalized.go:427` (`sourceAmount`); C4 for this step.

# 2. Decision

## Mapping from FOCUS columns to binding fields

The charge binding names normalized field names of the target of its source version. For `focus-1.2-export` the target is `focus-1.2-subset`.

| Binding field | FOCUS target field | Kind required |
| --- | --- | --- |
| class | `charge_category` (values `Usage`, `Purchase`, ...) mapped by `classes` | Text |
| sku | `sku_price_id` | Text |
| service | `service_name` | Text |
| quantity | `pricing_quantity`; `consumed_quantity` only while no row's units disagree in sign with its cost (see units and cost sign) | Quantity |
| cost basis | the one `Cost` field whose cost kind equals the policy basis: `billed_cost` for `billed` | Cost |
| currency | `billing_currency` (the target's `CostCurrency`) | Currency |

No column is hard-coded. The checks read the kinds from the FOCUS target, so a binding that names a cost, time or unknown column for class, SKU or quantity is refused.

## Functions that change

1. **`fields(b)`** uses `p.targetFor(b.SourceVersion)` instead of `p.target`. For the synthetic source version this returns `p.target`, so the synthetic path is unchanged. This applies R4: the class, SKU, service, group, usage, outcome, quantity and currency checks run against the FOCUS target's columns.
2. **`prepareEvidenceInputLocked`** selects `target := p.targetFor(b.SourceVersion)` and uses it for the run target check, the line currency field and `TargetDigest`. It takes the source provenance from `runSource`, and every normalized row key must be a row of that source.
3. **`runSource`** (new): the synthetic source version keeps `sourceForRun`. A FOCUS run uses **`focusSource`** (new), which builds the same `candidateSource` from the run's published intake manifest:
   - the run's profile must be `focus-exact`;
   - the intake status must still be the run's manifest with no staging, blockers, behind revisions or same-bytes signals (`sourceObserve`), and the manifest must be published as-is and hold its originals;
   - the manifest's subject, number and record count must equal the run's;
   - every record's artifact must name `focus-exact` (`artifactProfile`), and the record amounts are kept as the artifact recorded them, so no amount is re-parsed under `sourceProfile`;
   - `CostField` and `Currency` record the binding's cost field and the target's currency field.
4. **`focusUnitsFollowCost`** (new), called for every row in `prepareEvidenceInputLocked`, refuses a FOCUS row whose quantity disagrees in sign with its cost (see below).
5. **`singleRun`** compares runs with `p.targetFor(m.SourceVersion).ID`, so a second counted run on the FOCUS target in the link window is refused as for the synthetic target.

## Units and cost sign (review R1)

- **Risk.** Rating nets lines that share a usage value by adding both cost and quantity (`modules/rating/net.go:13-50`). A FOCUS refund row can carry a negative cost with a positive `ConsumedQuantity` (the fixture's second row: cost `-0.100001`, `ConsumedQuantity` 3, `PricingQuantity` -1). Netted under a quantity rule, it would add 3 billable units for a refund.
- **Decision: a sign guard only.** For a FOCUS binding with a quantity field, capture refuses (`invalid_request`, no candidate) any row whose non-zero quantity has a sign other than its cost's sign: a negative cost with a positive quantity, or a zero or positive cost with a negative quantity. A negative cost with zero units is a credit without units and passes.
- **Why not also require `pricing_quantity`.** The guard alone closes the risk for any quantity column: a credit can only take units away, never add them. Requiring `pricing_quantity` would add no protection when a provider writes a positive `PricingQuantity` on a credit, and would refuse safe `consumed_quantity` bindings over runs without credits. The reference binding uses `pricing_quantity`, whose sign follows the cost in FOCUS; a `consumed_quantity` binding over the fixture is refused.
- **Scope.** The guard applies only to the FOCUS source version, so synthetic capture is unchanged. It runs in `prepareEvidenceInputLocked`, so both capture and the approval-time rebuild apply it.

## Profile flow

- Upload and normalize parse FOCUS amounts under `focus-exact` (step 1 and 2, unchanged).
- The counted input review parses the entered total and parts under `focus-exact` (step 3, unchanged).
- Capture copies the normalized cell text into rating lines without parsing it. The source rows keep the artifact's canonical amounts.
- Rating parses lines under the policy profile. A policy whose profile cannot hold the FOCUS amounts is refused by rating (`invalid_request`), never rounded. Rating rounds once per rule and per sign at the quantum: the rule's net amount above zero at `modules/rating/rate.go:179`, and the amount passed at cost below zero at `:191`. "One final rounding" in this document means that, never a rounding per line.

## Refusal codes

Unchanged codes; the FOCUS path reuses them.

- A binding field that is unknown on the FOCUS target or of the wrong kind: `invalid_request` from capture (`errCandidateInvalid`).
- A run on another target, an uncounted or replaced run: `invalid_request` or `evidence_stale`, as on the synthetic path.
- A manifest that changed or has originals unavailable: the existing source condition, as on the synthetic path.
- A policy profile that cannot parse the amounts: `invalid_request`.
- A second counted run in the link window: `prerequisite_failed several_runs`.
- A FOCUS row whose units disagree in sign with its cost: `invalid_request`.

## HYB-189 and step 3 conditions

- **R4.** `fields(b)` runs on the FOCUS target inside `prepareEvidenceInputLocked`, which every capture and the approval-time rebuild call. The run target must equal the binding's source-version target.
- **C2.** Unchanged: `candidatebasis.go:68` and `reconciledocs.go:149` select their registry by profile.
- **C3.** `candidatesource.go:169` still refuses FOCUS packets. The FOCUS capture never calls `sourceForRun`, `sourceRun` or `sourceAmount`; its amounts come from the artifact (`artifactProfile`) and the normalized run.
- **C4.** A rating test under `focus-exact` with 20 integer and 18 fractional digits proves one final rounding. The end-to-end test carries the FOCUS fixture to a sealed candidate whose total is exact.

## Tenant and permission

- The workspace comes from the command context. `focusSource` reads the intake subject of that workspace only; another workspace's run is not found.
- No permission, command or field is added. The capture keeps `pricing_policy.capture` and the link keeps `charge_link.record`.

# 3. Pins and compatibility

- No encoded type changes. A synthetic capture computes the same `TargetDigest`, source and lines, so seed digests and candidate pins are unchanged.

# 4. Tests

- **Fixture period.** Pricing versions and bindings must start after the current day (`modules/pricingpolicy/version.go:150`), and the test clock is 2026-11-16. The test therefore shifts the fixture's dates from October to December 2026 in memory; columns, rows and amounts are unchanged.
- **Netting.** The fixture's second row is a credit. A billing capture refuses a credit without a usage field (`approvalproducer.go:435`), so the FOCUS binding names `sku_price_id` as its usage field and `pricing_quantity` as its quantity, and the two rows net to 2 units.
- **Eighteen fractional digits (review R2).** The test appends, in memory, a third row on its own SKU with cost, list and contracted amounts and unit prices of `0.000000000000000001`. The stated, expected and entered totals become `0.200000000000000001`.
- **End to end** (`candidatefocus_test.go`): the FOCUS fixture is uploaded, published and normalized into a counted run; `input.prepare` and confirmation by a second person make it eligible; a FOCUS charge binding is approved and linked; capture yields a v10 candidate whose total is the exact fixture total `0.2`, whose lines carry the six-digit amounts and the 18-digit amount `0.000000000000000001` exactly, and whose source rows come from the FOCUS artifact. Without a confirmed charge policy the subject answers `prerequisite_failed`; with one, the approval-time rebuild returns subject amount `0.2` USD and `financial_charge.request` records a pending request. A unit price of 0.1 over the candidate's lines totals `0.3` (2 netted units and 1 fine unit), not `0.6`, so the refund unit is netted out, not billed.
- **Refusals:** through the capture command, a class on a cost column (`invalid_request`, no candidate); through `fields`, a class on a cost or time column, a quantity on a text or cost column, a SKU on a quantity column, an unknown or synthetic column, a basis with no cost column and the synthetic source version; a policy profile narrower than the amounts; another workspace, another profile, another row count and another manifest in `focusSource`; a FOCUS run under a synthetic binding; a second counted FOCUS run in the link window (`several_runs`).
- **R1 refusals:** a `consumed_quantity` binding is refused through the capture command (`invalid_request`, no candidate) and directly in `prepareEvidenceInputLocked`; `TestFocusUnitsMustFollowTheCostSign` covers each sign pair, zero units, empty quantity and the synthetic source version.
- **C4** (`modules/rating/exact_test.go`): 18-digit amounts under `focus-exact` sum before one rounding; per-line rounding would give another total.

# 5. Size and review

- **Size:** about 510 changed lines including tests and this document.
- **Review:** financial and tenant (capture input and amounts). No public contract change. This design was written and implemented in one delegated pass, so its independent review happens after implementation; that is a departure from `design-first.md` and is recorded here.
- **Residuals:**
  - the HYB-193 operational counted side still uses the synthetic target;
  - FOCUS currency for FX capture (`scopeSourceCurrency`) reads only source packets; FX with v10 is refused anyway;
  - `comparisonSnapshotLocked` and the seed basis path (`prepareBindingLocked`) remain synthetic-only; they need a source packet and refuse FOCUS runs (fail closed) (review R5);
  - screens.

# 6. Implementation record

Implemented on `feat/HYB-481-step5a` from `9186ddef`, rebased onto `9d2e1c64` with the review corrections R1 to R5.

- **R4, field checks on the FOCUS target:** `fields` selects the target at `approvalnormalized.go:229` and reads its fields and currency at `:232` and `:241`.
- **Capture input** (`prepareEvidenceInputLocked`): the target at `approvalnormalized.go:310`, the run target check at `:317`, the source at `:338`, `TargetDigest` at `:356`, the source-row binding at `:366-369` and `:379`, the line currency at `:396`, the R1 units and cost sign guard at `:403`.
- **FOCUS source:** `runSource` (`candidatefocussource.go:10`) and `focusSource` (`candidatefocussource.go:17`).
- **R1 guard:** `focusUnitsFollowCost` (`candidatefocussource.go:68`).
- **Single-run guard:** `candidatecapture.go:376`.
- **C4 test:** `modules/rating/exact_test.go`.

## Verification

- **Static checks** (macOS): `gofmt -l` is clean; `go build ./...`, `go vet ./apps/api/...` and `GOOS=linux GOARCH=386 go vet ./apps/api/...` pass. `GOARCH=386 go vet` without `GOOS=linux` cannot link on darwin (PIE needs cgo).
- **New tests:** the five `candidatefocus_test.go` tests and the rating C4 test pass; the existing FOCUS and counted input tests pass; `go test ./modules/rating/...` passes.
- **Hand mutants:** 13 run on the FOCUS tests, each restored.
  - Killed: the field target, the run target, `TargetDigest`, the single-run target, the run profile, the row count, the workspace, the artifact profile (rerun in a form that builds), the source selection and the line currency.
  - Survived: removing the source-row binding check. Normalized FOCUS rows are built from the same manifest records that `focusSource` lists, and `Recheck` holds that link, so no test input reaches it; it is kept as a cross-module guard.
  - Survived and removed: a duplicate-key check over manifest records, which intake already keys uniquely.
- **R1 guard mutants:** 7 run on `Focus|Refund`, each restored. Killed: removing the guard call, passing the cost as the quantity, dropping the source-version scope, dropping the zero-units exception, inverting the sign comparison, and accepting every sign. Survived and removed: an empty-quantity clause that the zero-units check already covers.
- **Docs format:** `tests/docs_format` fails on documents already on main (`HYB-341` contracts and `HYB-481/review.md` status `current`); this document passes.
- **Server regression after the rebase onto `9d2e1c64`** (macOS, macbook_pro): `go test ./apps/api/server -run 'Focus|Refund|Hold|Billing|Capture|Candidate|InputReview|Counted|Binding|PricingPolicy|Seed|Pin|Financial|Charge|Normaliz|TestProposalStoresCoverEveryProposingNamespace|TestOneServerClock|TestIntegrationActorsAndEffectsAreConfined|TestGrantChangesHaveFixedCallSites|SourceRules'` fails only on the known `TestASealedChargeBundleKeepsItsBytesAndReproducesAfterTheTargetChange` (HYB-477, FAIL on main too). The full server suite was started with a 45-minute timeout and reached it before finishing (FAIL by timeout; the only test failure before then was the same HYB-477 test). The full suite is UNVERIFIED.
- **Not verified:** the full server suite, `-race`, other operating systems, screens, independent review.
